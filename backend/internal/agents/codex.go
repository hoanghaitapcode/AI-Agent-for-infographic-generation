package agents

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync/atomic"
	"time"
)

type Failure struct {
	kind, message string
	before        bool
}

func (f *Failure) Error() string { return f.message }
func classify(t string) *Failure {
	t = strings.ToLower(t)
	if regexp.MustCompile("server[_ -]?overloaded|serveroverloaded|model.*overloaded|overload(?:ed)?|high demand|at capacity").MatchString(t) {
		return overloadedFailure()
	}
	patterns := []struct{ pattern, kind, msg string }{
		{"not logged in|not authenticated|authentication (failed|required)|unauthori[sz]ed|invalid[_ ]api[_ ]key|\\b401\\b|sign in|codex login", "auth_missing", "CLI authentication failed. Sign in with the official CLI and rescan."},
		{"usage limit|quota|insufficient_quota|billing", "quota", "Account quota or billing limit was reached."},
		{"rate limit|too many requests|\\b429\\b", "rate_limit", "Agent is rate limited. Try again later."},
		{"model.*(not found|not supported|unavailable|does not exist)|unsupported model", "model_unavailable", "Selected model or provider is unavailable. Reconnect the selected agent and retry."},
		{"provider.*(not configured|no longer configured|unavailable|not found)", "provider_unavailable", "The selected model provider is unavailable. Reconnect ChatGPT in InfoCraft."},
		{"network|connect|timed? out|\\b50[234]\\b|overloaded", "upstream_unavailable", "Agent could not reach its provider. Check network and retry."}}
	for _, p := range patterns {
		if regexp.MustCompile(p.pattern).MatchString(t) {
			return &Failure{p.kind, p.msg, false}
		}
	}
	return &Failure{"agent_failed", "CLI failed. Check installation and configuration in a terminal.", false}
}
func stale(t string) bool {
	return regexp.MustCompile("(?i)no rollout found for thread id|(?:thread|session)(?: [a-z0-9_-]+)? (?:not found|does not exist|is archived)|(?:unknown|missing) (?:thread|session)").MatchString(t)
}
func explicitResume(t string) bool {
	return stale(t) || regexp.MustCompile("(?i)thread/resume(?:\\s*:\\s*|\\s+)failed").MatchString(t)
}
func resumeFailure(t string) *Failure {
	f := classify(t)
	f.before = true
	if f.kind == "agent_failed" {
		f.kind = "resume_rejected"
		if stale(t) {
			f.kind = "stale_resume"
		}
		f.message = "Codex could not reopen its saved thread."
	}
	return f
}
func resumeRequired(message string) *Failure {
	return &Failure{"resume_required", message, true}
}

func sameWorkspace(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	a, b = filepath.Clean(a), filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}
func errorText(v any) string {
	return first(str(v), str(obj(v)["message"]), str(obj(obj(v)["error"])["message"]))
}

type progress func(M)
type projection struct {
	p            progress
	answer, last string
	items, tools map[string]string
}

func newProjection(p progress) *projection {
	return &projection{p: p, items: map[string]string{}, tools: map[string]string{}}
}
func (o *projection) append(id, text string) error {
	if text == "" {
		return nil
	}
	prev := o.items[id]
	o.items[id] = prev + text
	if o.answer != "" && o.last != id && prev == "" {
		text = "\n\n" + text
	}
	o.last = id
	o.answer += text
	if len(o.answer) > 4<<20 {
		return errors.New("Agent output too large.")
	}
	o.p(M{"type": "delta", "text": text})
	return nil
}
func (o *projection) snapshot(id, text string) error {
	previous := o.items[id]
	if strings.HasPrefix(text, previous) {
		return o.append(id, text[len(previous):])
	}
	return nil
}
func (o *projection) item(m M, done bool) error {
	id := first(str(m["id"]), "message")
	typ := str(m["type"])
	if typ == "agentMessage" || typ == "agent_message" {
		if done {
			return o.snapshot(id, str(m["text"]))
		}
		return nil
	}
	if typ == "reasoning" {
		o.p(M{"type": "status", "label": "thinking"})
		return nil
	}
	names := map[string]string{"commandExecution": "Shell", "command_execution": "Shell", "fileChange": "File change", "file_change": "File change", "mcpToolCall": "Tool", "mcp_tool_call": "Tool", "webSearch": "Web search", "web_search": "Web search", "dynamicToolCall": "Tool", "imageGeneration": "Image generation", "image_generation": "Image generation", "todo_list": "Plan", "plan": "Plan"}
	name := names[typ]
	if name == "" {
		return nil
	}
	state := "running"
	if done {
		state = "completed"
	}
	if m["status"] == "failed" || m["status"] == "declined" {
		state = "failed"
	}
	for _, key := range []string{"exitCode", "exit_code"} {
		if n, ok := m[key].(float64); ok && n != 0 {
			state = "failed"
		}
	}
	if o.tools[id] == state {
		return nil
	}
	o.tools[id] = state
	detail := ""
	if typ == "fileChange" || typ == "file_change" {
		var paths []string
		for _, raw := range arr(m["changes"]) {
			if path := str(obj(raw)["path"]); path != "" && len(paths) < 10 {
				paths = append(paths, path)
			}
		}
		detail = strings.Join(paths, ", ")
	}
	if len(detail) > 500 {
		detail = detail[:500]
	}
	o.p(M{"type": "tool", "id": id, "name": name, "state": state, "detail": detail})
	return nil
}

type Turn struct {
	Bin, Cwd, Sandbox, Transport, Prompt, Resume, Token, Home string
	Opts                                                      Options
	Images                                                    []string
	Progress                                                  progress
	ImageTool                                                 func(context.Context, M) (File, error)
	OutputMode                                                string
	NativeImage                                               func(string, M)
	ArtifactReady                                             func() bool
	Recover                                                   bool
	AllowEmptyRecovery                                        bool
	RecoverHistory                                            []Message
	ThreadReady                                               func(string) error
	// Testable bound for retry episodes; zero uses the production limit.
	reconnectTimeout time.Duration
}

// A legacy chat can have multiple rollouts after the old silent reseed logic.
// Match the most recent completed browser turn rather than picking by recency.
func matchesRecoveryHistory(thread M, history []Message) bool {
	if len(history) < 2 || history[len(history)-1].Role != "assistant" || history[len(history)-2].Role != "user" {
		return false
	}
	answer := strings.TrimSpace(history[len(history)-1].Content)
	user := strings.TrimSpace(history[len(history)-2].Content)
	if answer == "" || user == "" {
		return false
	}
	turns := arr(thread["turns"])
	if len(turns) == 0 {
		return false
	}
	last := obj(turns[len(turns)-1])
	if !contains([]string{"completed", "succeeded"}, str(last["status"])) {
		return false
	}
	var replies []string
	var inputs []string
	for _, raw := range arr(last["items"]) {
		item := obj(raw)
		switch str(item["type"]) {
		case "agentMessage":
			replies = append(replies, str(item["text"]))
		case "userMessage":
			for _, input := range arr(item["content"]) {
				inputs = append(inputs, str(obj(input)["text"]))
			}
		}
	}
	// The first turn may have the user request embedded as a JSON string
	// inside a bootstrap prompt rather than as a bare user message.
	text := strings.Join(inputs, "\n")
	return strings.TrimSpace(strings.Join(replies, "\n\n")) == answer &&
		(strings.Contains(text, user) || strings.Contains(text, jsonString(user)))
}

var completedSignal = errors.New("completed")
var artifactHandoffSignal = errors.New("artifact export handoff")
var rasterAttemptPattern = regexp.MustCompile("(?i)(screenshot|playwright|puppeteer|cairosvg|rsvg-convert|inkscape|imagemagick|\\bmagick\\b|\\bsharp\\b|--headless|chrome\\.exe|msedge\\.exe|chromium|svg2png)")

// Only stop repeated rasterization attempts after this turn produced a verified
// source. The host, not the model, is responsible for the PNG export.
func rasterAttempt(item M) bool {
	kind := strings.ToLower(str(item["type"]))
	if !contains([]string{"commandexecution", "command_execution", "mcptoolcall", "mcp_tool_call", "dynamictoolcall", "dynamic_tool_call", "customtoolcall", "custom_tool_call"}, kind) {
		return false
	}
	return rasterAttemptPattern.MatchString(str(item["command"]) + " " + str(item["tool"]) + " " + str(item["name"]) + " " + jsonString(item["arguments"]) + " " + str(item["input"]))
}

func runCodex(ctx context.Context, t Turn) (TurnResult, error) {
	if t.Transport == "exec-json" && t.Token == "" {
		return runExec(ctx, t)
	}
	return runApp(ctx, t)
}
func runApp(ctx context.Context, t Turn) (TurnResult, error) {
	// A stalled app-server must not hold an HTTP request until the full
	// fifteen-minute turn deadline. Live progress resets this watchdog.
	childCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	reconnect := newReconnectWindow(cancel, t.reconnectTimeout)
	defer reconnect.close()
	var idleExpired atomic.Bool
	idle := time.AfterFunc(120*time.Second, func() { idleExpired.Store(true); cancel() })
	defer idle.Stop()
	c, e := command(childCtx, t.Bin, "codex", t.Cwd, t.Token, appArgs(t.Sandbox, t.Token != "", t.OutputMode, t.NativeImage != nil))
	if e != nil {
		return TurnResult{}, e
	}
	if t.Home != "" {
		// Do not pollute the desktop's CODEX_HOME/session database with an
		// ephemeral OAuth provider configured only for this process.
		env := make([]string, 0, len(c.Env)+1)
		for _, v := range c.Env {
			key, _, _ := strings.Cut(v, "=")
			if !strings.EqualFold(key, "CODEX_HOME") {
				env = append(env, v)
			}
		}
		c.Env = append(env, "CODEX_HOME="+t.Home)
	}
	in, e := c.StdinPipe()
	if e != nil {
		return TurnResult{}, e
	}
	out, e := c.StdoutPipe()
	if e != nil {
		return TurnResult{}, e
	}
	stderr := &cappedBuffer{max: 64 << 10}
	c.Stderr = stderr
	if e = c.Start(); e != nil {
		return TurnResult{}, errors.New("Unable to start Codex app-server.")
	}
	// Always terminate the one-turn app-server and its children, including on
	// malformed protocol or cancellation. Its native thread is on disk.
	defer func() { in.Close(); _ = c.Cancel(); _ = c.Wait() }()
	// Close pipes when the per-turn context is cancelled, even if a CLI
	// descendant inherited a handle and keeps the scanner waiting.
	stopPipes := context.AfterFunc(childCtx, func() { _ = out.Close(); _ = in.Close() })
	defer stopPipes()
	thread, turn, serverError := "", "", ""
	var serverFailure *Failure
	submitted, terminal, success := false, false, false
	next := 0
	pending := map[float64]string{}
	o := newProjection(t.Progress)
	var recoveryIDs, recoveryMatches []string
	recoveryIndex := 0
	renderAttempts := 0
	markRecovered := func() {
		if reconnect.recovered() {
			t.Progress(M{"type": "status", "label": "running"})
		}
		serverFailure = nil
	}
	retry := func(raw any) error {
		serverFailure = classifyTurnError(raw)
		if definitiveProviderFailure(serverFailure) {
			return serverFailure
		}
		attempt, seconds, e := reconnect.retry()
		if e != nil {
			return e
		}
		t.Progress(M{"type": "status", "label": "reconnecting", "attempt": attempt, "maxAttempts": maxReconnectAttempts, "remainingSeconds": seconds})
		return nil
	}
	write := func(m M) error {
		b, e := json.Marshal(m)
		if e != nil {
			return e
		}
		_, e = in.Write(append(b, '\n'))
		return e
	}
	request := func(method string, params M) error {
		next++
		pending[float64(next)] = method
		return write(M{"jsonrpc": "2.0", "id": next, "method": method, "params": params})
	}
	t.Progress(M{"type": "status", "label": "starting"})
	if e = request("initialize", M{"clientInfo": M{"name": "mini-agent-chat", "title": "Mini Agent Chat", "version": "0.1.0"}, "capabilities": M{"experimentalApi": t.ImageTool != nil, "requestAttestation": false}}); e != nil {
		return TurnResult{}, e
	}
	startThread := func() error {
		p := M{"cwd": t.Cwd, "sandbox": t.Sandbox, "approvalPolicy": "never"}
		method := "thread/start"
		if t.Token != "" {
			p["modelProvider"] = "openai_chatgpt_plan"
			if v := choice(t.Opts.Model); v != "" {
				p["model"] = v
			}
		}
		if t.Resume != "" {
			p["threadId"] = t.Resume
			// We already persist the UI history. Avoid hydrating potentially
			// huge previous image results just to recover the thread ID.
			p["excludeTurns"] = true
			method = "thread/resume"
		}
		// App-server dynamic tools are local JSON-RPC callbacks, not MCP servers.
		if t.ImageTool != nil && t.Resume == "" {
			p["dynamicTools"] = dynamicImageTools()
		}
		return request(method, p)
	}
	startTurn := func() error {
		submitted = true
		input := []M{{"type": "text", "text": t.Prompt, "text_elements": []any{}}}
		for _, path := range t.Images {
			input = append(input, M{"type": "localImage", "path": path})
		}
		p := M{"threadId": thread, "input": input, "summary": "detailed"}
		if v := choice(t.Opts.Model); v != "" {
			p["model"] = v
		}
		if v := t.Opts.effort(); v != "" {
			p["effort"] = v
		}
		if v := choice(t.Opts.ServiceTier); v != "" {
			p["serviceTier"] = v
		}
		return request("turn/start", p)
	}
	recoveryError := func() error {
		return resumeRequired("Could not uniquely recover the original Codex thread for this chat. No new native thread was created. Use the original chat or explicitly start a new native thread with this history.")
	}
	nextRecoveryRead := func() error {
		if recoveryIndex < len(recoveryIDs) {
			id := recoveryIDs[recoveryIndex]
			recoveryIndex++
			return request("thread/read", M{"threadId": id, "includeTurns": true})
		}
		if len(recoveryMatches) != 1 {
			return recoveryError()
		}
		t.Resume = recoveryMatches[0]
		return startThread()
	}
	// Native image results can exceed the usual text-event limit. Keep the
	// exception bounded and local to the app-server image workflow.
	eventLimit := 4 << 20
	if t.OutputMode != "" || t.NativeImage != nil {
		eventLimit = 48 << 20
	}
	imageRunning := map[string]bool{}
	imageSeen := map[string]bool{}
	completedImage := func(item M) {
		if t.NativeImage == nil || !nativeImageItem(item) {
			return
		}
		id := str(item["id"])
		if id == "" || imageSeen[id] {
			return
		}
		imageSeen[id] = true
		delete(imageRunning, id)
		if item["failure"] != nil || contains([]string{"failed", "declined", "canceled", "cancelled", "interrupted"}, str(item["status"])) {
			return
		}
		t.NativeImage(thread, item)
	}
	e = scanJSONLimit(out, eventLimit, func(f M) error {
		if len(imageRunning) > 0 {
			idle.Reset(5 * time.Minute)
		} else {
			idle.Reset(120 * time.Second)
		}
		method := str(f["method"])
		p := obj(f["params"])
		if id, ok := f["id"].(float64); ok && method == "" {
			call := pending[id]
			delete(pending, id)
			if call == "" {
				return nil
			}
			if f["error"] != nil {
				msg := errorText(f["error"])
				if call == "thread/list" {
					return resumeRequired("Codex could not locate the original thread for this older chat. No new native thread was created.")
				}
				if call == "thread/read" {
					return recoveryError()
				}
				if call == "thread/resume" && !submitted {
					return resumeFailure(msg)
				}
				failure := classifyTurnError(f["error"])
				if failure.kind == "agent_failed" {
					failure.message = "Codex " + call + " failed. Check CLI version/configuration."
				}
				return failure
			}
			r := obj(f["result"])
			switch call {
			case "initialize":
				if e := write(M{"jsonrpc": "2.0", "method": "initialized", "params": M{}}); e != nil {
					return e
				}
				if t.Recover {
					t.Progress(M{"type": "status", "label": "recovering_thread"})
					params := M{"cwd": t.Cwd, "limit": 100, "archived": false, "sourceKinds": []string{"appServer", "exec", "cli"}}
					if t.Token != "" {
						params["modelProviders"] = []string{"openai_chatgpt_plan"}
					}
					return request("thread/list", params)
				}
				return startThread()
			case "thread/list":
				// Recover only a unique matching workspace in the selected native
				// connection. Do not use unrelated threads or guess between duplicates.
				candidates := map[string]bool{}
				for _, raw := range arr(r["data"]) {
					item := obj(raw)
					id, provider := str(item["id"]), str(item["modelProvider"])
					if sameWorkspace(str(item["cwd"]), t.Cwd) && idPattern.MatchString(id) &&
						((t.Token != "" && provider == "openai_chatgpt_plan") || (t.Token == "" && provider != "openai_chatgpt_plan")) {
						candidates[id] = true
					}
				}
				if rows, ok := r["data"].([]any); ok && len(candidates) == 0 && t.AllowEmptyRecovery && str(r["nextCursor"]) == "" && len(rows) < 100 {
					// Explicitly chosen new connection: no candidate exists in
					// this connection. Keep the InfoCraft ID and seed the visible
					// transcript, without borrowing the previous account's thread.
					t.Progress(M{"type": "status", "label": "connection_thread_started"})
					return startThread()
				}
				if len(candidates) == 0 || len(candidates) > 8 || str(r["nextCursor"]) != "" {
					return recoveryError()
				}
				if len(candidates) > 1 {
					for id := range candidates {
						recoveryIDs = append(recoveryIDs, id)
					}
					return nextRecoveryRead()
				}
				for id := range candidates {
					t.Resume = id
				}
				return startThread()
			case "thread/read":
				item := obj(r["thread"])
				if recoveryIndex == 0 || str(item["id"]) != recoveryIDs[recoveryIndex-1] || !sameWorkspace(str(item["cwd"]), t.Cwd) {
					return recoveryError()
				}
				if matchesRecoveryHistory(item, t.RecoverHistory) {
					recoveryMatches = append(recoveryMatches, str(item["id"]))
				}
				return nextRecoveryRead()
			case "thread/start", "thread/resume":
				id := str(obj(r["thread"])["id"])
				if !idPattern.MatchString(id) || (t.Resume != "" && id != t.Resume) {
					if t.Resume != "" {
						return resumeFailure("Invalid resumed thread ID")
					}
					return errors.New("Invalid Codex thread ID.")
				}
				thread = id
				if t.ThreadReady != nil {
					if e := t.ThreadReady(thread); e != nil {
						return e
					}
				}
				label := "thread_started"
				if t.Resume != "" {
					label = "resumed"
				}
				t.Progress(M{"type": "status", "label": label})
				return startTurn()
			case "turn/start":
				turn = str(obj(r["turn"])["id"])
			}
			return nil
		}
		if f["id"] != nil && method != "" {
			if method == "item/tool/call" && t.ImageTool != nil && submitted && str(p["threadId"]) == thread && (turn == "" || str(p["turnId"]) == turn) && contains([]string{"generate_image", "edit_image"}, str(p["tool"])) {
				args := obj(p["arguments"])
				if args == nil {
					args = M{}
				}
				var file File
				var err error
				if p["tool"] == "edit_image" && str(args["input"]) == "" {
					err = errors.New("Image edit requires a workspace input.")
				} else {
					markRecovered()
					file, err = t.ImageTool(childCtx, args)
				}
				message := "Saved " + file.Path
				if err != nil {
					message = err.Error()
				}
				return write(M{"jsonrpc": "2.0", "id": f["id"], "result": M{"success": err == nil, "contentItems": []M{{"type": "inputText", "text": message}}}})
			}
			return write(M{"jsonrpc": "2.0", "id": f["id"], "error": M{"code": -32601, "message": "Client does not support this request"}})
		}
		if thread != "" && str(p["threadId"]) != "" && p["threadId"] != thread {
			return nil
		}
		if turn != "" && str(p["turnId"]) != "" && p["turnId"] != turn {
			return nil
		}
		if !submitted {
			if method == "error" {
				if p["willRetry"] == true {
					return retry(p["error"])
				}
				serverError = errorText(p["error"])
				serverFailure = classifyTurnError(p["error"])
				if definitiveProviderFailure(serverFailure) {
					return serverFailure
				}
			}
			return nil
		}
		switch method {
		case "turn/started":
			turn = first(str(obj(p["turn"])["id"]), str(p["turnId"]))
			t.Progress(M{"type": "status", "label": "running"})
		case "item/agentMessage/delta":
			if str(p["delta"]) != "" {
				markRecovered()
			}
			return o.append(first(str(p["itemId"]), "message"), str(p["delta"]))
		case "item/reasoning/summaryTextDelta", "item/reasoning/textDelta", "item/reasoning/summaryPartAdded":
			if str(p["delta"]) != "" {
				markRecovered()
			}
			t.Progress(M{"type": "status", "label": "thinking"})
		case "item/started", "item/completed":
			item := obj(p["item"])
			if t.NativeImage != nil && nativeImageItem(item) && str(p["threadId"]) == thread && (turn == "" || str(p["turnId"]) == turn) {
				if method == "item/started" {
					imageRunning[str(item["id"])] = true
					idle.Reset(5 * time.Minute)
				} else {
					completedImage(item)
				}
			}
			if id := str(item["id"]); id != "" && (method == "item/completed" && o.tools[id] != "completed" || method == "item/started" && o.tools[id] == "") {
				markRecovered()
			}
			if e := o.item(item, method == "item/completed"); e != nil {
				return e
			}
			if method == "item/completed" && t.ArtifactReady != nil && rasterAttempt(item) {
				renderAttempts++
				if renderAttempts >= 2 && t.ArtifactReady() {
					return artifactHandoffSignal
				}
				if renderAttempts >= 4 {
					return &Failure{"artifact_render_loop", "Agent repeatedly attempted PNG conversion before a complete design was ready. The turn was stopped to avoid wasting tokens. Retry the design request in the same chat; InfoCraft handles PNG export.", false}
				}
			}
			return nil
		case "turn/plan/updated":
			t.Progress(M{"type": "plan", "steps": arr(p["plan"])})
		case "thread/tokenUsage/updated":
			u := obj(obj(p["tokenUsage"])["total"])
			t.Progress(M{"type": "usage", "inputTokens": u["inputTokens"], "outputTokens": u["outputTokens"], "cachedInputTokens": u["cachedInputTokens"], "scope": "sessionCumulative"})
		case "error":
			if p["willRetry"] == true {
				return retry(p["error"])
			} else {
				serverError = errorText(p["error"])
				// A definitive authentication/provider failure is terminal,
				// even if an older server never follows it with turn/completed.
				serverFailure = classifyTurnError(p["error"])
				if definitiveProviderFailure(serverFailure) || serverFailure.kind == "upstream_unavailable" {
					return serverFailure
				}
			}
		case "turn/completed":
			terminal = true
			r := obj(p["turn"])
			status := str(r["status"])
			success = status == "completed" || status == "succeeded"
			serverError = first(errorText(r["error"]), serverError)
			if r["error"] != nil {
				serverFailure = classifyTurnError(r["error"])
			}
			for _, raw := range arr(r["items"]) {
				m := obj(raw)
				if str(p["threadId"]) == thread && (turn == "" || str(r["id"]) == turn) {
					completedImage(m)
				}
				if m["type"] == "agentMessage" {
					if e := o.item(m, true); e != nil {
						return e
					}
				}
			}
			if status == "interrupted" || status == "canceled" {
				return context.Canceled
			}
			return completedSignal
		}
		return nil
	})
	if ctx.Err() != nil {
		return TurnResult{}, ctx.Err()
	}
	if e := reconnect.failure(); e != nil {
		return TurnResult{}, e
	}
	if idleExpired.Load() {
		return TurnResult{}, errors.New("Codex stopped sending progress within the time limit. The turn was stopped; existing workspace files are kept.")
	}
	if errors.Is(e, artifactHandoffSignal) {
		t.Progress(M{"type": "status", "label": "artifact_handoff"})
		// Keep the native thread association after an interrupted turn. The
		// next request attempts resume, reconciling the UI transcript.
		return TurnResult{Answer: strings.TrimSpace(o.answer), Thread: thread, Handoff: true}, nil
	}
	if e != nil && !errors.Is(e, completedSignal) {
		return TurnResult{}, e
	}
	details := serverError + "\n" + stderr.String()
	if !terminal && t.Resume != "" && !submitted && explicitResume(details) {
		return TurnResult{}, resumeFailure(details)
	}
	if !terminal || !success {
		if serverFailure != nil && serverFailure.kind != "agent_failed" {
			return TurnResult{}, serverFailure
		}
		f := classify(details)
		if f.kind == "agent_failed" {
			f.message = "Codex app-server exited before successful turn completion. Check CLI version/configuration."
		}
		return TurnResult{}, f
	}
	return TurnResult{Answer: strings.TrimSpace(o.answer), Thread: thread}, nil
}
func runExec(ctx context.Context, t Turn) (TurnResult, error) {
	childCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	reconnect := newReconnectWindow(cancel, t.reconnectTimeout)
	defer reconnect.close()
	var idleExpired atomic.Bool
	idle := time.AfterFunc(120*time.Second, func() { idleExpired.Store(true); cancel() })
	defer idle.Stop()
	args := execArgs(t.Sandbox, t.Cwd, t.Opts, t.Resume, t.Images)
	if t.OutputMode != "" {
		args = append(args, "-c", "features.image_generation=false")
	}
	c, e := command(childCtx, t.Bin, "codex", t.Cwd, "", args)
	if e != nil {
		return TurnResult{}, e
	}
	c.Stdin = strings.NewReader(t.Prompt)
	stdout, e := c.StdoutPipe()
	if e != nil {
		return TurnResult{}, e
	}
	stderr := &cappedBuffer{max: 64 << 10}
	c.Stderr = stderr
	if e = c.Start(); e != nil {
		return TurnResult{}, errors.New("Unable to launch Codex.")
	}
	stopPipe := context.AfterFunc(childCtx, func() { _ = stdout.Close() })
	defer stopPipe()
	thread, details := "", ""
	started, activity, terminal, failed := false, false, false, false
	o := newProjection(t.Progress)
	t.Progress(M{"type": "status", "label": "starting"})
	e = scanJSON(stdout, func(m M) error {
		idle.Reset(120 * time.Second)
		switch str(m["type"]) {
		case "thread.started":
			thread = str(m["thread_id"])
			if !idPattern.MatchString(thread) || (t.Resume != "" && t.Resume != thread) {
				return errors.New("Codex returned an unexpected native thread.")
			}
			if t.ThreadReady != nil {
				return t.ThreadReady(thread)
			}
		case "turn.started":
			started = true
			t.Progress(M{"type": "status", "label": "running"})
		case "item.started", "item.updated", "item.completed":
			activity = true
			if reconnect.recovered() {
				t.Progress(M{"type": "status", "label": "running"})
			}
			return o.item(obj(m["item"]), m["type"] == "item.completed")
		case "turn.completed":
			terminal = true
			u := obj(m["usage"])
			t.Progress(M{"type": "usage", "inputTokens": u["input_tokens"], "outputTokens": u["output_tokens"], "scope": "turn"})
		case "turn.failed":
			failed = true
			details = errorText(m["error"])
		case "error":
			details = errorText(m)
			f := classifyTurnError(m)
			if definitiveProviderFailure(f) {
				return f
			}
			if m["willRetry"] == true || strings.Contains(strings.ToLower(details), "reconnecting") {
				attempt, seconds, e := reconnect.retry()
				if e != nil {
					return e
				}
				t.Progress(M{"type": "status", "label": "reconnecting", "attempt": attempt, "maxAttempts": maxReconnectAttempts, "remainingSeconds": seconds})
			}
		}
		return nil
	})
	if e != nil {
		_ = c.Cancel()
	}
	wait := c.Wait()
	if ctx.Err() != nil {
		return TurnResult{}, ctx.Err()
	}
	if e := reconnect.failure(); e != nil {
		return TurnResult{}, e
	}
	if idleExpired.Load() {
		return TurnResult{}, errors.New("Codex stopped sending progress for 120 seconds. The turn was stopped; existing workspace files are kept.")
	}
	if e != nil {
		return TurnResult{}, e
	}
	details += "\n" + stderr.String()
	if t.Resume != "" && !started && !activity && !terminal && thread == "" && explicitResume(details) {
		return TurnResult{}, resumeFailure(details)
	}
	if wait != nil || failed || !terminal {
		f := classify(details)
		if f.kind == "agent_failed" {
			f.message = "Codex exec ended without a completed turn."
		}
		return TurnResult{}, f
	}
	if t.Resume != "" && thread != "" && thread != t.Resume {
		return TurnResult{}, errors.New("Codex resumed an unexpected thread.")
	}
	return TurnResult{Answer: strings.TrimSpace(o.answer), Thread: first(thread, t.Resume)}, nil
}
func continueCodex(ctx context.Context, t Turn, seed string) (TurnResult, error) {
	if t.Resume == "" && !t.Recover {
		t.Prompt = seed
		return runCodex(ctx, t)
	}
	for i := 0; i < 2; i++ {
		r, e := runCodex(ctx, t)
		if e == nil {
			return r, nil
		}
		var f *Failure
		if !errors.As(e, &f) || !f.before || !(f.kind == "resume_rejected" || f.kind == "stale_resume") {
			return r, e
		}
		if f.kind == "resume_rejected" && i == 0 {
			t.Progress(M{"type": "status", "label": "retrying_resume"})
			select {
			case <-ctx.Done():
				return r, ctx.Err()
			case <-time.After(250 * time.Millisecond):
			}
			continue
		}
		break
	}
	return TurnResult{}, resumeRequired("Codex could not reopen its saved thread. Your history and artifacts are intact. No new native thread was created.")
}
func validateTier(o Options, d detection) error {
	tier := choice(o.ServiceTier)
	if tier == "" {
		return nil
	}
	for _, m := range d.Models {
		if m["id"] == o.Model {
			if a, ok := m["serviceTierOptions"].([]M); ok {
				for _, t := range a {
					if t["id"] == tier {
						return nil
					}
				}
			}
		}
	}
	return fmt.Errorf("Selected service tier is not advertised for this model.")
}
