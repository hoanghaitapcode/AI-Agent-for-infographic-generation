package agents

// The agent database is local to the Go process and outside the agent workspace.
// It stores app transcripts and durable runs; CLI-owned sessions remain on disk.
import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

const historySchema = `
CREATE TABLE IF NOT EXISTS agent_chats (
 user_id TEXT NOT NULL, chat_id TEXT NOT NULL, metadata TEXT NOT NULL,
 updated_at INTEGER NOT NULL, PRIMARY KEY(user_id,chat_id));
CREATE TABLE IF NOT EXISTS agent_messages (
 user_id TEXT NOT NULL, chat_id TEXT NOT NULL, position INTEGER NOT NULL, body TEXT NOT NULL,
 PRIMARY KEY(user_id,chat_id,position), FOREIGN KEY(user_id,chat_id) REFERENCES agent_chats(user_id,chat_id) ON DELETE CASCADE);
CREATE TABLE IF NOT EXISTS agent_history_active (user_id TEXT PRIMARY KEY, chat_id TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS agent_runs (
 user_id TEXT NOT NULL, run_id TEXT NOT NULL, chat_id TEXT NOT NULL, agent TEXT NOT NULL,
 prompt TEXT NOT NULL, status TEXT NOT NULL, result TEXT, error TEXT NOT NULL DEFAULT '', code TEXT NOT NULL DEFAULT '',
 created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL, PRIMARY KEY(user_id,run_id),
 FOREIGN KEY(user_id,chat_id) REFERENCES agent_chats(user_id,chat_id) ON DELETE CASCADE);
CREATE INDEX IF NOT EXISTS agent_runs_chat ON agent_runs(user_id,chat_id,created_at DESC);
CREATE TABLE IF NOT EXISTS agent_run_events (
 seq INTEGER PRIMARY KEY AUTOINCREMENT, user_id TEXT NOT NULL, run_id TEXT NOT NULL, payload TEXT NOT NULL,
 FOREIGN KEY(user_id,run_id) REFERENCES agent_runs(user_id,run_id) ON DELETE CASCADE);
CREATE INDEX IF NOT EXISTS agent_run_events_run ON agent_run_events(user_id,run_id,seq);
CREATE TABLE IF NOT EXISTS agent_sessions (
 session_key TEXT PRIMARY KEY, thread TEXT NOT NULL, history_hash TEXT NOT NULL,
 signature TEXT NOT NULL, pending INTEGER NOT NULL, updated_at INTEGER NOT NULL);
PRAGMA user_version = 2;
`

type historyMessage struct {
	Message
	Agent     string   `json:"agent,omitempty"`
	Artifacts []File   `json:"artifacts,omitempty"`
	Warnings  []string `json:"warnings,omitempty"`
}

type historyChat struct {
	ID                string           `json:"id"`
	Agent             string           `json:"agent"`
	Model             string           `json:"model"`
	Reasoning         string           `json:"reasoning"`
	Tier              string           `json:"tier"`
	Skill             string           `json:"skill"`
	OutputMode        string           `json:"outputMode,omitempty"`
	OAuthConnectionID string           `json:"oauthConnectionId,omitempty"`
	Messages          []historyMessage `json:"messages"`
	Draft             string           `json:"draft"`
	Attachments       []string         `json:"attachments"`
	WorkspaceOpen     bool             `json:"workspaceOpen"`
	UpdatedAt         int64            `json:"updatedAt"`
	ActiveRun         *historyRun      `json:"activeRun,omitempty"`
	LastRun           *historyRun      `json:"lastRun,omitempty"`
}

type historyRun struct {
	ID      string          `json:"id"`
	ChatID  string          `json:"chatId"`
	Agent   string          `json:"agent"`
	Prompt  string          `json:"prompt"`
	Status  string          `json:"status"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   string          `json:"error,omitempty"`
	Code    string          `json:"code,omitempty"`
	Partial string          `json:"partial,omitempty"`
}

type historyEvent struct {
	Seq      int64           `json:"seq"`
	Progress json.RawMessage `json:"progress"`
}

type historyRunRequest struct {
	ChatRequest
	RunID         string      `json:"runId"`
	ExpectedCount int         `json:"expectedCount"`
	Settings      historyChat `json:"settings"`
}

func nowMS() int64               { return time.Now().UnixMilli() }
func encodeHistory(v any) string { b, _ := json.Marshal(v); return string(b) }

func (s *Service) historyDatabase() (*sql.DB, error) {
	s.historyMu.Lock()
	defer s.historyMu.Unlock()
	if s.historyDB != nil {
		return s.historyDB, nil
	}
	if err := os.MkdirAll(s.root, 0700); err != nil {
		return nil, err
	}
	path := filepath.Join(s.root, "agent.sqlite")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	// Keep all PRAGMAs on this connection. WAL lets readers see committed runs
	// without sharing browser state. No external service or credentials needed.
	for _, q := range []string{"PRAGMA busy_timeout=5000", "PRAGMA journal_mode=WAL", "PRAGMA foreign_keys=ON", "PRAGMA synchronous=FULL"} {
		if _, err = db.Exec(q); err != nil {
			db.Close()
			return nil, err
		}
	}
	var version int
	if err = db.QueryRow("PRAGMA user_version").Scan(&version); err != nil || version > 2 {
		db.Close()
		return nil, errors.New("Unsupported agent history database version.")
	}
	tx, err := db.Begin()
	if err != nil {
		db.Close()
		return nil, err
	}
	if _, err = tx.Exec(historySchema); err == nil {
		// The process that owned these runs is gone. Preserve their prompt and
		// progress, but never replay side effects automatically after restart.
		_, err = tx.Exec(`UPDATE agent_runs SET status='interrupted', error='Backend restarted during the turn. Review the saved progress before retrying.', updated_at=? WHERE status='running'`, nowMS())
	}
	if err == nil {
		err = tx.Commit()
	} else {
		_ = tx.Rollback()
	}
	if err != nil {
		db.Close()
		return nil, err
	}
	_ = os.Chmod(path, 0600)
	s.historyDB = db
	return db, nil
}

func validHistoryChat(c historyChat) bool {
	if !idPattern.MatchString(c.ID) || !agentID(c.Agent) || len(c.Draft) > 500000 || len(c.Attachments) > 10 {
		return false
	}
	if c.OutputMode != "" && !contains([]string{outputAuto, outputVector, outputImagegen}, c.OutputMode) {
		return false
	}
	if c.OAuthConnectionID != "" && (len(c.OAuthConnectionID) != 64 || strings.Trim(c.OAuthConnectionID, "0123456789abcdef") != "") {
		return false
	}
	for _, p := range c.Attachments {
		if !validPath(p) {
			return false
		}
	}
	for _, m := range c.Messages {
		if m.Role != "user" && m.Role != "assistant" || len(m.Content) > 8<<20 || m.Agent != "" && !agentID(m.Agent) {
			return false
		}
		for _, f := range m.Artifacts {
			if !validPath(f.Path) || f.Size < 0 || !contains([]string{"file", "image", "html"}, f.Kind) {
				return false
			}
		}
	}
	return true
}
func metadata(c historyChat) string {
	c.Messages = nil
	c.ActiveRun = nil
	c.LastRun = nil
	return encodeHistory(c)
}
func setHistoryActive(tx *sql.Tx, user, id string) error {
	_, err := tx.Exec(`INSERT INTO agent_history_active(user_id,chat_id) VALUES(?,?) ON CONFLICT(user_id) DO UPDATE SET chat_id=excluded.chat_id`, user, id)
	return err
}
func insertHistoryChat(tx *sql.Tx, user string, c historyChat) (bool, error) {
	if c.UpdatedAt <= 0 {
		c.UpdatedAt = nowMS()
	}
	r, err := tx.Exec(`INSERT INTO agent_chats(user_id,chat_id,metadata,updated_at) VALUES(?,?,?,?) ON CONFLICT DO NOTHING`, user, c.ID, metadata(c), c.UpdatedAt)
	if err != nil {
		return false, err
	}
	n, err := r.RowsAffected()
	return n == 1, err
}
func insertHistoryMessage(tx *sql.Tx, user, id string, pos int, m historyMessage) error {
	_, err := tx.Exec(`INSERT INTO agent_messages(user_id,chat_id,position,body) VALUES(?,?,?,?)`, user, id, pos, encodeHistory(m))
	return err
}
func historyMessages(q interface {
	Query(string, ...any) (*sql.Rows, error)
}, user, id string) ([]historyMessage, error) {
	rows, err := q.Query(`SELECT body FROM agent_messages WHERE user_id=? AND chat_id=? ORDER BY position`, user, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []historyMessage{}
	for rows.Next() {
		var body string
		var m historyMessage
		if err = rows.Scan(&body); err != nil {
			return nil, err
		}
		if err = json.Unmarshal([]byte(body), &m); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}
func scanHistoryRun(row interface{ Scan(...any) error }) (historyRun, error) {
	var run historyRun
	var result sql.NullString
	err := row.Scan(&run.ID, &run.ChatID, &run.Agent, &run.Prompt, &run.Status, &result, &run.Error, &run.Code)
	if result.Valid {
		run.Result = json.RawMessage(result.String)
	}
	return run, err
}

const runColumns = "run_id,chat_id,agent,prompt,status,result,error,code"

func getHistoryRun(db *sql.DB, user, id string) (historyRun, error) {
	return scanHistoryRun(db.QueryRow(`SELECT `+runColumns+` FROM agent_runs WHERE user_id=? AND run_id=?`, user, id))
}

func importHistory(db *sql.DB, user string, c historyChat, active bool) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	created, err := insertHistoryChat(tx, user, c)
	if err != nil {
		return err
	}
	if created {
		for i, m := range c.Messages {
			if err = insertHistoryMessage(tx, user, c.ID, i, m); err != nil {
				return err
			}
		}
	}
	if active {
		if _, err = tx.Exec(`INSERT INTO agent_history_active(user_id,chat_id) VALUES(?,?) ON CONFLICT DO NOTHING`, user, c.ID); err != nil {
			return err
		}
	}
	return tx.Commit()
}
func saveHistoryMetadata(db *sql.DB, user string, c historyChat, count int) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	c.Messages = nil
	if _, err = insertHistoryChat(tx, user, c); err != nil {
		return err
	}
	var actual int
	if err = tx.QueryRow(`SELECT COUNT(*) FROM agent_messages WHERE user_id=? AND chat_id=?`, user, c.ID).Scan(&actual); err != nil {
		return err
	}
	if actual != count {
		return errHistoryConflict
	}
	// Only metadata may be updated from the browser, never existing messages.
	// Ignore old writes arriving after a more recent metadata update.
	if _, err = tx.Exec(`UPDATE agent_chats SET metadata=?,updated_at=? WHERE user_id=? AND chat_id=? AND updated_at<=?`, metadata(c), c.UpdatedAt, user, c.ID, c.UpdatedAt); err != nil {
		return err
	}
	if err = setHistoryActive(tx, user, c.ID); err != nil {
		return err
	}
	return tx.Commit()
}

var errHistoryConflict = errors.New("Conversation changed in another tab. Reopen it before sending again.")

func readHistoryDB(db *sql.DB, user string) (M, error) {
	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var active string
	if err = tx.QueryRow(`SELECT chat_id FROM agent_history_active WHERE user_id=?`, user).Scan(&active); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	rows, err := tx.Query(`SELECT metadata FROM agent_chats WHERE user_id=? ORDER BY updated_at DESC`, user)
	if err != nil {
		return nil, err
	}
	chats := []historyChat{}
	for rows.Next() {
		var raw string
		var c historyChat
		if err = rows.Scan(&raw); err == nil {
			err = json.Unmarshal([]byte(raw), &c)
		}
		if err != nil {
			rows.Close()
			return nil, err
		}
		chats = append(chats, c)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	for i := range chats {
		c := &chats[i]
		c.Messages, err = historyMessages(tx, user, c.ID)
		if err != nil {
			return nil, err
		}
		if c.Attachments == nil {
			c.Attachments = []string{}
		}
		run, e := scanHistoryRun(tx.QueryRow(`SELECT `+runColumns+` FROM agent_runs WHERE user_id=? AND chat_id=? ORDER BY created_at DESC,rowid DESC LIMIT 1`, user, c.ID))
		if e == nil {
			if run.Status == "running" {
				c.ActiveRun = &run
			} else if run.Status != "completed" {
				// Partial output is for inspection, not part of the canonical
				// transcript that will be sent to the native agent next time.
				_ = tx.QueryRow(`SELECT substr(COALESCE(group_concat(text,''),''),1,200000) FROM (SELECT json_extract(payload,'$.text') AS text FROM agent_run_events WHERE user_id=? AND run_id=? AND json_extract(payload,'$.type')='delta' ORDER BY seq)`, user, run.ID).Scan(&run.Partial)
				c.LastRun = &run
			}
		} else if !errors.Is(e, sql.ErrNoRows) {
			return nil, e
		}
	}
	if active == "" && len(chats) > 0 {
		active = chats[0].ID
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return M{"activeId": active, "chats": chats}, nil
}

func (s *Service) serveHistory(w http.ResponseWriter, r *http.Request, user, path string) {
	db, err := s.historyDatabase()
	if err != nil {
		log.Printf("agent history initialization failed: %v", err)
		failJSON(w, 500, errors.New("Unable to open local agent history database."))
		return
	}
	fail := func(err error) {
		status := 500
		if errors.Is(err, errHistoryConflict) {
			status = 409
		} else if errors.Is(err, sql.ErrNoRows) {
			status = 404
		}
		if status == 500 {
			log.Printf("agent history storage failed: %v", err)
			err = errors.New("Unable to save or read local agent history.")
		}
		failJSON(w, status, err)
	}
	switch r.Method + " " + path {
	case "GET /history":
		result, err := readHistoryDB(db, user)
		if err != nil {
			fail(err)
			return
		}
		jsonResponse(w, 200, result)
	case "POST /history/import":
		var input struct {
			Chat   historyChat `json:"chat"`
			Active bool        `json:"active"`
		}
		if err = decode(w, r, &input, 32<<20); err != nil || !validHistoryChat(input.Chat) {
			failJSON(w, 400, errors.New("Invalid history import."))
			return
		}
		if err = importHistory(db, user, input.Chat, input.Active); err != nil {
			fail(err)
			return
		}
		jsonResponse(w, 200, M{"ok": true})
	case "POST /history/save":
		var input struct {
			Chat          historyChat `json:"chat"`
			ExpectedCount int         `json:"expectedCount"`
		}
		if err = decode(w, r, &input, 1<<20); err != nil || !validHistoryChat(input.Chat) || input.ExpectedCount < 0 || len(input.Chat.Messages) > 0 {
			failJSON(w, 400, errors.New("Invalid history metadata."))
			return
		}
		if err = saveHistoryMetadata(db, user, input.Chat, input.ExpectedCount); err != nil {
			fail(err)
			return
		}
		jsonResponse(w, 200, M{"ok": true})
	case "POST /history/run":
		var input historyRunRequest
		if err = decode(w, r, &input, 1<<20); err != nil || !idPattern.MatchString(input.RunID) || input.ExpectedCount < 0 || len(input.Messages) != 1 || input.Settings.ID != input.ChatID || input.Settings.Agent != input.Agent || len(input.Settings.Messages) > 0 || !validHistoryChat(input.Settings) {
			failJSON(w, 400, errors.New("Invalid agent turn."))
			return
		}
		if err = input.ChatRequest.validate(); err != nil {
			failJSON(w, 400, err)
			return
		}
		if existing, e := getHistoryRun(db, user, input.RunID); e == nil {
			if existing.ChatID != input.ChatID || existing.Prompt != input.Messages[0].Content || existing.Agent != input.Agent {
				failJSON(w, 409, errHistoryConflict)
				return
			}
			jsonResponse(w, 200, existing)
			return
		} else if !errors.Is(e, sql.ErrNoRows) {
			fail(e)
			return
		}
		if err = s.startHistoryRun(db, user, input); err != nil {
			if errors.Is(err, errHistoryConflict) {
				fail(err)
			} else if err.Error() == "Another agent request is running." {
				failJSON(w, 409, err)
			} else {
				fail(err)
			}
			return
		}
		jsonResponse(w, 202, M{"id": input.RunID, "status": "running"})
	case "GET /history/run":
		id := r.URL.Query().Get("runId")
		after, _ := strconv.ParseInt(r.URL.Query().Get("after"), 10, 64)
		if !idPattern.MatchString(id) || after < 0 {
			failJSON(w, 400, errors.New("Invalid run ID."))
			return
		}
		run, err := getHistoryRun(db, user, id)
		if err != nil {
			fail(err)
			return
		}
		rows, err := db.Query(`SELECT seq,payload FROM agent_run_events WHERE user_id=? AND run_id=? AND seq>? ORDER BY seq LIMIT 501`, user, id, after)
		if err != nil {
			fail(err)
			return
		}
		events := []historyEvent{}
		bytes := 0
		more := false
		for rows.Next() {
			var ev historyEvent
			var raw string
			if err = rows.Scan(&ev.Seq, &raw); err != nil {
				break
			}
			// Bound one response even if a tool emits large event payloads.
			// The skipped row will be returned on the next cursor request.
			if len(events) >= 500 || bytes+len(raw) > 4<<20 {
				more = true
				break
			}
			bytes += len(raw)
			ev.Progress = json.RawMessage(raw)
			events = append(events, ev)
		}
		if err == nil {
			err = rows.Err()
		}
		rows.Close()
		if err != nil {
			fail(err)
			return
		}
		jsonResponse(w, 200, M{"run": run, "events": events, "more": more})
	}
}

func (s *Service) startHistoryRun(db *sql.DB, user string, input historyRunRequest) error {
	ctx, done, err := s.begin(context.Background(), user+":"+input.ChatID, 15*time.Minute)
	if err != nil {
		return err
	}
	started := false
	defer func() {
		if !started {
			done()
		}
	}()
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	c := input.Settings
	c.UpdatedAt = nowMS()
	if c.Draft == "" {
		c.Draft = input.Messages[0].Content
	}
	if _, err = insertHistoryChat(tx, user, c); err != nil {
		return err
	}
	old, err := historyMessages(tx, user, input.ChatID)
	if err != nil {
		return err
	}
	if len(old) != input.ExpectedCount {
		return errHistoryConflict
	}
	// The DB transcript is authoritative: never trust a browser's copy when
	// a native session is resumed. Keep the original full history in SQLite.
	latest := input.Messages[0]
	input.Messages = make([]Message, 0, len(old)+1)
	for _, m := range old {
		input.Messages = append(input.Messages, m.Message)
	}
	input.Messages = append(input.Messages, latest)
	if _, err = tx.Exec(`UPDATE agent_chats SET metadata=?,updated_at=? WHERE user_id=? AND chat_id=?`, metadata(c), c.UpdatedAt, user, c.ID); err != nil {
		return err
	}
	if err = setHistoryActive(tx, user, c.ID); err != nil {
		return err
	}
	if _, err = tx.Exec(`INSERT INTO agent_runs(user_id,run_id,chat_id,agent,prompt,status,created_at,updated_at) VALUES(?,?,?,?,?,'running',?,?)`, user, input.RunID, c.ID, input.Agent, latest.Content, c.UpdatedAt, c.UpdatedAt); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	started = true
	go func() {
		defer done()
		// Store events in bounded batches, including partial replies. A client
		// disconnect only stops polling; it cannot cancel the native run.
		var mu sync.Mutex
		var queue []string
		flush := func() {
			mu.Lock()
			defer mu.Unlock()
			if len(queue) == 0 {
				return
			}
			if e := writeHistoryEvents(db, user, input.RunID, queue); e != nil {
				log.Printf("agent run events could not be saved: %v", e)
				return
			}
			queue = nil
		}
		stop := make(chan struct{})
		flushed := make(chan struct{})
		go func() {
			defer close(flushed)
			ticker := time.NewTicker(250 * time.Millisecond)
			defer ticker.Stop()
			for {
				select {
				case <-stop:
					return
				case <-ticker.C:
					flush()
				}
			}
		}()
		progress := func(p M) {
			raw := encodeHistory(p)
			if len(raw) > 1<<20 {
				return
			}
			mu.Lock()
			queue = append(queue, raw)
			n := len(queue)
			mu.Unlock()
			if n >= 64 {
				flush()
			}
		}
		progress(M{"type": "status", "label": "connecting"})
		runner := s.historyRunner
		if runner == nil {
			runner = s.runChat
		}
		// net/http's panic recovery no longer owns this background goroutine.
		result, e := func() (result M, err error) {
			defer func() {
				if recover() != nil {
					log.Print("agent background run panicked")
					err = errors.New("Agent run failed unexpectedly. Review saved progress before retrying.")
				}
			}()
			return runner(ctx, user, input.ChatRequest, progress)
		}()
		close(stop)
		<-flushed
		flush()
		if e := finishHistoryRun(db, user, input, result, e, ctx.Err()); e != nil {
			log.Printf("agent run completion could not be stored: %v", e)
			_, _ = db.Exec(`UPDATE agent_runs SET status='failed',error='Unable to persist the completed turn. Check local storage before retrying.',updated_at=? WHERE user_id=? AND run_id=?`, nowMS(), user, input.RunID)
		}
	}()
	return nil
}
func writeHistoryEvents(db *sql.DB, user, id string, events []string) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, p := range events {
		if _, err = tx.Exec(`INSERT INTO agent_run_events(user_id,run_id,payload) VALUES(?,?,?)`, user, id, p); err != nil {
			return err
		}
	}
	return tx.Commit()
}
func finishHistoryRun(db *sql.DB, user string, input historyRunRequest, result M, runErr, contextErr error) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	status, detail, code := "completed", "", ""
	var resultJSON any
	if runErr != nil {
		status = "failed"
		detail = publicError(runErr)
		var failure *Failure
		if errors.As(runErr, &failure) {
			code = failure.kind
		}
		if errors.Is(contextErr, context.Canceled) {
			status = "canceled"
			detail = "Turn cancelled."
		}
	}
	if runErr == nil {
		var answer historyMessage
		raw := encodeHistory(result)
		var response struct {
			Answer    string
			Artifacts []File
			Warnings  []string
		}
		if err = json.Unmarshal([]byte(raw), &response); err != nil {
			return err
		}
		answer = historyMessage{Message: Message{"assistant", response.Answer}, Agent: input.Agent, Artifacts: response.Artifacts, Warnings: response.Warnings}
		if err = insertHistoryMessage(tx, user, input.ChatID, input.ExpectedCount, historyMessage{Message: input.Messages[len(input.Messages)-1]}); err != nil {
			return err
		}
		if err = insertHistoryMessage(tx, user, input.ChatID, input.ExpectedCount+1, answer); err != nil {
			return err
		}
		resultJSON = raw
	}
	// Read current metadata so settings aren't accidentally rolled back by a
	// late completion. Only clear draft/attachments after successful commit.
	var raw string
	var c historyChat
	if err = tx.QueryRow(`SELECT metadata FROM agent_chats WHERE user_id=? AND chat_id=?`, user, input.ChatID).Scan(&raw); err != nil {
		return err
	}
	if err = json.Unmarshal([]byte(raw), &c); err != nil {
		return err
	}
	if status == "completed" {
		c.Draft = ""
		c.Attachments = []string{}
		if input.ConnectionID != "" {
			c.OAuthConnectionID = input.ConnectionID
		}
	} else {
		c.Draft = input.Settings.Draft
		if c.Draft == "" {
			c.Draft = input.Messages[len(input.Messages)-1].Content
		}
	}
	c.UpdatedAt = nowMS()
	if _, err = tx.Exec(`UPDATE agent_chats SET metadata=?,updated_at=? WHERE user_id=? AND chat_id=?`, metadata(c), c.UpdatedAt, user, c.ID); err != nil {
		return err
	}
	if _, err = tx.Exec(`UPDATE agent_runs SET status=?,result=?,error=?,code=?,updated_at=? WHERE user_id=? AND run_id=?`, status, resultJSON, detail, code, c.UpdatedAt, user, input.RunID); err != nil {
		return fmt.Errorf("finish run: %w", err)
	}
	return tx.Commit()
}

// A browser/manual PNG export belongs to the message that produced the source.
// Do not let a client replace the transcript (or attach arbitrary paths).
func (s *Service) linkHistoryArtifact(user, chatID string, file File) {
	if file.SourcePath == "" {
		return
	}
	s.historyMu.Lock()
	db := s.historyDB
	s.historyMu.Unlock()
	if db == nil {
		return
	}
	tx, err := db.Begin()
	if err != nil {
		return
	}
	defer tx.Rollback()
	rows, err := tx.Query(`SELECT position,body FROM agent_messages WHERE user_id=? AND chat_id=? ORDER BY position DESC`, user, chatID)
	if err != nil {
		return
	}
	var match *historyMessage
	var pos int
	for rows.Next() {
		var i int
		var raw string
		var m historyMessage
		if rows.Scan(&i, &raw) != nil || json.Unmarshal([]byte(raw), &m) != nil {
			break
		}
		for _, a := range m.Artifacts {
			if a.Path == file.SourcePath {
				match = &m
				pos = i
				break
			}
		}
		if match != nil {
			break
		}
	}
	rows.Close()
	if match == nil {
		return
	}
	for _, a := range match.Artifacts {
		if a.Path == file.Path {
			return
		}
	}
	match.Artifacts = append(match.Artifacts, file)
	if _, err = tx.Exec(`UPDATE agent_messages SET body=? WHERE user_id=? AND chat_id=? AND position=?`, encodeHistory(match), user, chatID, pos); err == nil {
		_ = tx.Commit()
	}
}
