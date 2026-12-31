package agents

import (
	"context"
	"database/sql"
	"errors"
	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/platform/identity"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func fixtureHistory() historyChat {
	return historyChat{ID: "chat-a", Agent: "codex", Model: "default", Reasoning: "default", Tier: "default", Skill: "infographic", OutputMode: "auto", Attachments: []string{}, UpdatedAt: nowMS(), Messages: []historyMessage{{Message: Message{"user", "hello"}}, {Message: Message{"assistant", "hi"}, Agent: "codex"}}}
}
func TestSQLiteHistoryImportAndUserIsolation(t *testing.T) {
	s := &Service{root: t.TempDir()}
	db, err := s.historyDatabase()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	c := fixtureHistory()
	if err = importHistory(db, "alice", c, true); err != nil {
		t.Fatal(err)
	}
	// Old localStorage backup cannot overwrite messages already stored in DB.
	c.Messages[1].Content = "stale"
	if err = importHistory(db, "alice", c, true); err != nil {
		t.Fatal(err)
	}
	got, err := readHistoryDB(db, "alice")
	if err != nil {
		t.Fatal(err)
	}
	chats := got["chats"].([]historyChat)
	if len(chats) != 1 || chats[0].Messages[1].Content != "hi" || got["activeId"] != "chat-a" {
		t.Fatalf("unexpected history: %+v", got)
	}
	other, err := readHistoryDB(db, "bob")
	if err != nil || len(other["chats"].([]historyChat)) != 0 {
		t.Fatalf("other user sees history: %+v %v", other, err)
	}
	c.Messages = nil
	c.Draft = "draft"
	c.UpdatedAt = nowMS() + 1
	if err = saveHistoryMetadata(db, "alice", c, 0); !errors.Is(err, errHistoryConflict) {
		t.Fatalf("expected stale count conflict: %v", err)
	}
	if err = saveHistoryMetadata(db, "alice", c, 2); err != nil {
		t.Fatal(err)
	}
	// Reopen DB from disk; drafts and complete messages must survive restart.
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	otherService := &Service{root: s.root}
	reopened, err := otherService.historyDatabase()
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	got, err = readHistoryDB(reopened, "alice")
	if err != nil {
		t.Fatal(err)
	}
	chats = got["chats"].([]historyChat)
	if chats[0].Draft != "draft" || len(chats[0].Messages) != 2 {
		t.Fatalf("lost history: %+v", chats)
	}
}

func TestSQLiteDurableRunKeepsLongTranscriptAndPersistsEvents(t *testing.T) {
	s := &Service{root: t.TempDir()}
	db, err := s.historyDatabase()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	c := fixtureHistory()
	for i := 0; i < 30; i++ {
		c.Messages = append(c.Messages, historyMessage{Message: Message{"user", "more"}}, historyMessage{Message: Message{"assistant", "done"}})
	}
	count := len(c.Messages)
	if err = importHistory(db, "alice", c, true); err != nil {
		t.Fatal(err)
	}
	c.Messages = nil
	c.Draft = "make an infographic"
	entered := make(chan int, 1)
	release := make(chan struct{})
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	s.historyRunner = func(ctx context.Context, user string, d ChatRequest, p progress) (M, error) {
		entered <- len(d.Messages)
		p(M{"type": "delta", "text": "partial"})
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-release:
		}
		p(M{"type": "delta", "text": " answer"})
		return M{"answer": "partial answer", "artifacts": []File{{Path: "artifacts/result.svg", Kind: "image", Size: 42}}}, nil
	}
	input := historyRunRequest{ChatRequest: ChatRequest{Agent: "codex", ChatID: c.ID, Messages: []Message{{"user", c.Draft}}}, RunID: "run-a", ExpectedCount: count, Settings: c}
	if err = s.startHistoryRun(db, "alice", input); err != nil {
		t.Fatal(err)
	}
	select {
	case n := <-entered:
		if n != count+1 {
			t.Fatalf("expected %d messages, got %d", count+1, n)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("run not started")
	}
	r, err := getHistoryRun(db, "alice", "run-a")
	if err != nil || r.Status != "running" {
		t.Fatalf("run not persisted: %+v %v", r, err)
	}
	if _, err = getHistoryRun(db, "bob", "run-a"); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("run exposed to other user: %v", err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		var n int
		_ = db.QueryRow(`SELECT COUNT(*) FROM agent_run_events WHERE user_id='alice' AND run_id='run-a'`).Scan(&n)
		if n >= 2 {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	close(release)
	for time.Now().Before(deadline) {
		r, err = getHistoryRun(db, "alice", "run-a")
		if err == nil && r.Status != "running" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if r.Status != "completed" {
		t.Fatalf("run result not persisted: %+v %v", r, err)
	}
	for s.busy() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	got, err := readHistoryDB(db, "alice")
	if err != nil {
		t.Fatal(err)
	}
	chat := got["chats"].([]historyChat)[0]
	if len(chat.Messages) != count+2 || chat.Messages[count+1].Content != "partial answer" || chat.Draft != "" {
		t.Fatalf("unexpected completed transcript: %+v", chat)
	}
	s.linkHistoryArtifact("alice", c.ID, File{Path: "artifacts/result.png", SourcePath: "artifacts/result.svg", Kind: "image", Size: 100})
	got, err = readHistoryDB(db, "alice")
	if err != nil {
		t.Fatal(err)
	}
	chat = got["chats"].([]historyChat)[0]
	if len(chat.Messages[count+1].Artifacts) != 2 {
		t.Fatal("PNG link not stored")
	}
}

func TestSQLiteHistoryMarksUnfinishedRunInterrupted(t *testing.T) {
	root := t.TempDir()
	s := &Service{root: root}
	db, err := s.historyDatabase()
	if err != nil {
		t.Fatal(err)
	}
	c := fixtureHistory()
	c.Draft = "retry me"
	if err = importHistory(db, "alice", c, true); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO agent_runs(user_id,run_id,chat_id,agent,prompt,status,created_at,updated_at) VALUES('alice','interrupted','chat-a','codex','retry me','running',1,1)`); err != nil {
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	s2 := &Service{root: root}
	db, err = s2.historyDatabase()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	got, err := readHistoryDB(db, "alice")
	if err != nil {
		t.Fatal(err)
	}
	chat := got["chats"].([]historyChat)[0]
	if chat.ActiveRun != nil || chat.LastRun == nil || chat.LastRun.Status != "interrupted" || chat.Draft != "retry me" {
		t.Fatalf("bad restart recovery: %+v", chat)
	}
}

func TestSQLiteSessionMigratesLegacyWithoutChangingThread(t *testing.T) {
	s := &Service{root: t.TempDir()}
	key := "alice:chat-a:codex"
	legacy := Session{Thread: "original-thread", Signature: "original-connection", History: "old-history"}
	if err := writePrivateJSON(s.sessionPath(key), legacy); err != nil {
		t.Fatal(err)
	}
	got, err := s.getSession(key)
	if err != nil || got != legacy {
		t.Fatalf("legacy migration failed: %+v %v", got, err)
	}
	db, err := s.historyDatabase()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = s.storeConnectionSession(key, Session{Thread: "current-thread", Signature: "new-connection", Pending: true}); err != nil {
		t.Fatal(err)
	}
	got, err = s.getSession(key)
	if err != nil || got.Thread != "current-thread" || !got.Pending {
		t.Fatalf("DB session lost: %+v %v", got, err)
	}
	// The old file remains untouched, but SQLite takes precedence after import.
	if err = writePrivateJSON(s.sessionPath(key), legacy); err != nil {
		t.Fatal(err)
	}
	got, err = s.getSession(key)
	if err != nil || got.Thread != "current-thread" {
		t.Fatalf("stale JSON overwrote SQLite: %+v %v", got, err)
	}
}

func TestSQLiteRunHTTPEndpointsIdempotentAndAuthenticated(t *testing.T) {
	s := testService(t)
	var invocations atomic.Int32
	s.historyRunner = func(_ context.Context, _ string, d ChatRequest, p progress) (M, error) {
		invocations.Add(1)
		p(M{"type": "delta", "text": "answer"})
		return M{"answer": "answer"}, nil
	}
	call := func(method, path, body string, user byte) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://127.0.0.1:18080/api/agents"+path, strings.NewReader(body))
		r.RemoteAddr = "127.0.0.1:1234"
		r.Header.Set("Content-Type", "application/json")
		if user != 0 {
			r = r.WithContext(identity.WithUserID(r.Context(), pgtype.UUID{Bytes: [16]byte{user}, Valid: true}))
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w
	}
	if w := call("GET", "/history", "", 0); w.Code != 401 {
		t.Fatal(w.Code)
	}
	payload := `{"agent":"codex","chatId":"chat-http","messages":[{"role":"user","content":"hello"}],"runId":"run-http","expectedCount":0,"settings":{"id":"chat-http","agent":"codex","model":"default","reasoning":"default","tier":"default","skill":"infographic","outputMode":"auto","draft":"hello","attachments":[],"workspaceOpen":false,"updatedAt":1}}`
	if w := call("POST", "/history/run", payload, 1); w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := call("POST", "/history/run", payload, 1); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := call("GET", "/history/run?runId=run-http&after=0", "", 2); w.Code != 404 {
		t.Fatal(w.Code, w.Body.String())
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		w := call("GET", "/history/run?runId=run-http&after=0", "", 1)
		if w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
		if strings.Contains(w.Body.String(), `"status":"completed"`) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	for s.busy() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if w := call("GET", "/history", "", 1); w.Code != 200 || !strings.Contains(w.Body.String(), `"content":"answer"`) {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := call("POST", "/history/run", strings.ReplaceAll(payload, "run-http", "run-stale"), 1); w.Code != 409 {
		t.Fatal(w.Code, w.Body.String())
	}
	if invocations.Load() != 1 {
		t.Fatalf("run submitted %d times", invocations.Load())
	}
}
