package agents

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"
)

func TestConversationAcrossOAuthReconnectAndAccountSwitch(t *testing.T) {
	s := testService(t)
	bin, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("CODEX_BIN", bin)
	t.Setenv("CODEX_TRANSPORT", "app-server")
	t.Setenv("MINI_CODEX_SANDBOX", "workspace-write")
	t.Setenv("MINI_IMAGE_API_KEY", "")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	const user = "user"
	login := func(client, subject, token string) string {
		s.oauth.mu.Lock()
		defer s.oauth.mu.Unlock()
		a := s.oauth.account(user)
		a.Client, a.Subject = client, subject
		a.Credential = &Credential{Client: client, Subject: subject, Access: token, Scopes: []string{"resource.invoke", "chatgpt.tokens.use.direct"}, Expires: time.Now().Add(time.Hour)}
		a.Models = []M{{"id": "live-model"}}
		return a.Credential.connectionID()
	}
	d := ChatRequest{Agent: "codex", ChatID: "connection-handoff", OutputMode: outputAuto, Messages: []Message{{"user", "First turn"}}}
	result, err := s.runChat(ctx, user, d, func(M) {})
	if err != nil {
		t.Fatal(err)
	}
	cli, err := s.getSession(user + ":" + d.ChatID + ":codex")
	if err != nil || cli.Thread == "" {
		t.Fatalf("CLI mapping missing: %v", err)
	}
	appendTurn := func(prompt string) {
		d.Messages = append(d.Messages, Message{"assistant", str(result["answer"])}, Message{"user", prompt})
	}
	appendTurn("Continue with ChatGPT")
	d.Agent, d.Model = "openai-oauth", "live-model"
	d.ConnectionID = login("oaiapp_first", "account-one", "token-1")
	// Old clients still require explicit confirmation before moving history.
	_, err = s.runChat(ctx, user, d, func(M) {})
	var failure *Failure
	if !errors.As(err, &failure) || failure.kind != "resume_required" {
		t.Fatalf("unexpected unconfirmed transition: %v", err)
	}
	d.ContinueAcrossConnection = true
	var started bool
	result, err = s.runChat(ctx, user, d, func(m M) {
		if m["label"] == "connection_thread_started" {
			started = true
		}
	})
	if err != nil || !started {
		t.Fatalf("OAuth continuation failed: %v", err)
	}
	key := user + ":" + d.ChatID + ":openai-oauth"
	first, err := s.getSession(key)
	if err != nil || first.Thread == "" || first.Thread == cli.Thread {
		t.Fatalf("OAuth used wrong native thread: %v", err)
	}
	appendTurn("After disconnect and same account sign-in")
	oldID := d.ConnectionID
	s.oauth.disconnect(ctx, user)
	d.ConnectionID = login("oaiapp_first", "account-one", "token-2")
	if oldID != d.ConnectionID {
		t.Fatal("token renewal changed connection identity")
	}
	resumed := false
	result, err = s.runChat(ctx, user, d, func(m M) {
		if m["label"] == "resumed" {
			resumed = true
		}
	})
	after, _ := s.getSession(key)
	if err != nil || !resumed || after.Thread != first.Thread {
		t.Fatalf("same-account reconnect did not resume: %v", err)
	}
	appendTurn("Continue using a different authorized account")
	d.ConnectionID = login("oaiapp_second", "account-two", "token-3")
	started = false
	result, err = s.runChat(ctx, user, d, func(m M) {
		if m["label"] == "connection_thread_started" {
			started = true
		}
	})
	second, _ := s.getSession(key)
	if err != nil || !started || second.Thread == first.Thread {
		t.Fatalf("different account did not use separate thread: %v", err)
	}
	appendTurn("Switch back to original account")
	d.ConnectionID = login("oaiapp_first", "account-one", "token-4")
	resumed = false
	result, err = s.runChat(ctx, user, d, func(m M) {
		if m["label"] == "resumed" {
			resumed = true
		}
	})
	after, _ = s.getSession(key)
	if err != nil || !resumed || after.Thread != first.Thread {
		t.Fatalf("original mapping was overwritten: %v", err)
	}
	appendTurn("Reject stale account information")
	d.ConnectionID = "different-connection"
	_, err = s.runChat(ctx, user, d, func(M) {})
	if !errors.As(err, &failure) || failure.kind != "connection_changed" {
		t.Fatalf("stale identity not rejected: %v", err)
	}
}

func TestLegacyProviderPointerMigratesWithoutLosingOriginalThread(t *testing.T) {
	s := testService(t)
	key := "user:chat:openai-oauth"
	old := Session{Thread: "legacy-thread", Signature: "old-signature", History: "history"}
	if err := s.storeSession(key, old); err != nil {
		t.Fatal(err)
	}
	current, changed, err := s.connectionSession(key, "new-signature")
	if err != nil || !changed || current.Thread != "" {
		t.Fatalf("wrong transition resolution: %+v %v", current, err)
	}
	if err = s.storeConnectionSession(key, Session{Thread: "new-thread", Signature: "new-signature"}); err != nil {
		t.Fatal(err)
	}
	restored, _, err := s.connectionSession(key, old.Signature)
	if err != nil || restored != old {
		t.Fatalf("old connection lost: %+v %v", restored, err)
	}
}
