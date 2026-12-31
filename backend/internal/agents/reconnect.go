package agents

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"
)

const (
	reconnectLimit       = 25 * time.Second
	maxReconnectAttempts = 3
)

// Use structured app-server error codes where possible. The display text of
// a retry notification can be only "Reconnecting... 1/5".
func classifyTurnError(raw any) *Failure {
	m := obj(raw)
	info := m["codexErrorInfo"]
	switch strings.ToLower(str(info)) {
	case "serveroverloaded", "server_overloaded", "flexunavailable", "policycapacityunavailable":
		return overloadedFailure()
	case "ratelimitexceeded":
		return &Failure{"rate_limit", "The model is rate limited. Wait before retrying in the same chat.", false}
	case "usagelimitexceeded", "sessionbudgetexceeded", "apikeyspendlimitexceeded", "projectspendlimitexceeded", "organizationspendlimitexceeded", "gatewayspendlimitexceeded":
		return &Failure{"quota", "Account quota or billing limit was reached.", false}
	case "contextwindowexceeded":
		return &Failure{"context_limit", "This conversation exceeds the selected model's context limit. Try a shorter request or a model with a larger context.", false}
	case "modelnotfound":
		return &Failure{"model_unavailable", "Selected model is unavailable. Select an available model and retry.", false}
	case "unauthorized":
		return &Failure{"auth_missing", "CLI authentication failed. Sign in with the official CLI and rescan.", false}
	}
	for _, key := range []string{"httpConnectionFailed", "responseStreamConnectionFailed", "responseStreamDisconnected", "responseTooManyFailedAttempts"} {
		if status := obj(obj(info)[key])["httpStatusCode"]; status != nil {
			f := classify(fmt.Sprint(status))
			if f.kind != "agent_failed" {
				return f
			}
		}
	}
	return classify(errorText(raw) + " " + str(m["additionalDetails"]) + " " + str(info))
}

func overloadedFailure() *Failure {
	return &Failure{"provider_overloaded", "The model provider is overloaded. Codex would retry after a long delay, so this turn was stopped. Wait a few minutes or select another available model, then send again in the same chat. Your files and history are kept.", false}
}

func definitiveProviderFailure(f *Failure) bool {
	return contains([]string{"auth_missing", "provider_unavailable", "model_unavailable", "quota", "rate_limit", "provider_overloaded", "context_limit"}, f.kind)
}

// A retry episode has a fixed time budget. Unrelated JSON frames, token
// counters, and repeated retry notifications do not extend it.
type reconnectWindow struct {
	mu       sync.Mutex
	timer    *time.Timer
	cancel   context.CancelFunc
	limit    time.Duration
	attempts int
	expired  bool
	epoch    uint64
	deadline time.Time
}

func newReconnectWindow(cancel context.CancelFunc, limit time.Duration) *reconnectWindow {
	if limit <= 0 {
		limit = reconnectLimit
	}
	return &reconnectWindow{cancel: cancel, limit: limit}
}

func (w *reconnectWindow) retry() (int, int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.expired {
		return w.attempts, 0, reconnectTimeoutFailure()
	}
	w.attempts++
	if w.attempts >= maxReconnectAttempts {
		return w.attempts, 0, &Failure{"reconnect_exhausted", "The model connection repeatedly failed. The turn was stopped without creating a new thread. Wait and send again in the same chat.", false}
	}
	if w.timer == nil {
		w.deadline = time.Now().Add(w.limit)
		w.epoch++
		epoch := w.epoch
		w.timer = time.AfterFunc(w.limit, func() {
			w.mu.Lock()
			defer w.mu.Unlock()
			if w.epoch == epoch && w.attempts > 0 {
				w.expired = true
				w.cancel()
			}
		})
	}
	remaining := int((time.Until(w.deadline) + time.Second - 1) / time.Second)
	return w.attempts, max(remaining, 0), nil
}

func (w *reconnectWindow) recovered() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.expired || w.attempts == 0 {
		return false
	}
	w.epoch++
	if w.timer != nil {
		w.timer.Stop()
		w.timer = nil
	}
	w.attempts = 0
	return true
}

func (w *reconnectWindow) close() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.epoch++
	if w.timer != nil {
		w.timer.Stop()
	}
}

func (w *reconnectWindow) failure() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.expired {
		return reconnectTimeoutFailure()
	}
	return nil
}

func reconnectTimeoutFailure() *Failure {
	return &Failure{"reconnect_timeout", "Codex did not recover its model connection within the reconnect time limit. The turn was stopped; send again in the same chat after the provider recovers.", false}
}
