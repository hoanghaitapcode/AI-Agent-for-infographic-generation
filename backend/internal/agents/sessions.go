package agents

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// Session metadata is app-owned and kept outside the agent's workspace. No
// prompts, OAuth tokens, or CLI credentials are written here.
type Session struct {
	Thread, History, Signature string
	Pending                    bool
}

func (s *Service) sessionPath(key string) string {
	return filepath.Join(s.root, "sessions", digest(key)+".json")
}

func (s *Service) getSession(key string) (Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var v Session
	db, e := s.historyDatabase()
	if e != nil {
		return v, errors.New("Unable to open agent session storage.")
	}
	e = db.QueryRow(`SELECT thread,history_hash,signature,pending FROM agent_sessions WHERE session_key=?`, digest(key)).Scan(&v.Thread, &v.History, &v.Signature, &v.Pending)
	if e == nil {
		if !idPattern.MatchString(v.Thread) || v.Signature == "" {
			return Session{}, errors.New("Saved agent session metadata is unreadable. No new thread was created.")
		}
		return v, nil
	}
	if !errors.Is(e, sql.ErrNoRows) {
		return Session{}, errors.New("Unable to read agent session storage.")
	}
	// Lazy, non-destructive migration: the old hashed file names cannot be
	// enumerated back to an identity. Import the exact mapping when first used.
	b, e := os.ReadFile(s.sessionPath(key))
	if errors.Is(e, fs.ErrNotExist) {
		return v, nil
	}
	if e != nil || len(b) > 4096 || json.Unmarshal(b, &v) != nil || !idPattern.MatchString(v.Thread) || v.Signature == "" {
		return Session{}, errors.New("Saved agent session metadata is unreadable. No new thread was created.")
	}
	if e = upsertSession(db, key, v); e != nil {
		return Session{}, errors.New("Unable to migrate saved agent session.")
	}
	return v, nil
}

func upsertSession(q interface {
	Exec(string, ...any) (sql.Result, error)
}, key string, v Session) error {
	_, e := q.Exec(`INSERT INTO agent_sessions(session_key,thread,history_hash,signature,pending,updated_at) VALUES(?,?,?,?,?,?) ON CONFLICT(session_key) DO UPDATE SET thread=excluded.thread,history_hash=excluded.history_hash,signature=excluded.signature,pending=excluded.pending,updated_at=excluded.updated_at`, digest(key), v.Thread, v.History, v.Signature, v.Pending, nowMS())
	return e
}

func (s *Service) storeSession(key string, v Session) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !idPattern.MatchString(v.Thread) || v.Signature == "" {
		return errors.New("Invalid agent session metadata.")
	}
	db, e := s.historyDatabase()
	if e != nil {
		return errors.New("Unable to open agent session storage.")
	}
	if e = upsertSession(db, key, v); e != nil {
		return errors.New("Unable to persist agent session.")
	}
	return nil
}

// A conversation belongs to InfoCraft; a native thread belongs to one agent
// connection. The original provider-only key remains a last-used pointer for
// compatibility, while the scoped key preserves each connection's thread.
func connectionSessionKey(key, signature string) string {
	return key + ":connection:" + signature
}

func (s *Service) connectionSession(key, signature string) (Session, bool, error) {
	last, err := s.getSession(key)
	if err != nil {
		return Session{}, false, err
	}
	if last.Thread != "" && last.Signature != signature {
		// Preserve old provider-only metadata before another registration uses
		// this conversation. No native data is copied between accounts.
		oldKey := connectionSessionKey(key, last.Signature)
		old, err := s.getSession(oldKey)
		if err != nil {
			return Session{}, false, err
		}
		if old.Thread == "" {
			if err := s.storeSession(oldKey, last); err != nil {
				return Session{}, false, err
			}
		}
	}
	current, err := s.getSession(connectionSessionKey(key, signature))
	if err != nil {
		return Session{}, false, err
	}
	if current.Thread != "" {
		if current.Signature != signature {
			return Session{}, false, errors.New("Invalid saved connection session.")
		}
		return current, false, nil
	}
	if last.Thread != "" && last.Signature == signature {
		return last, false, nil
	}
	if last.Thread != "" {
		return Session{}, true, nil
	}
	return Session{}, false, nil
}

func (s *Service) storeConnectionSession(key string, v Session) error {
	// Scoped mapping and last-used pointer are one transaction, so a crash
	// cannot leave them disagreeing. Legacy JSON is retained as a backup.
	if !idPattern.MatchString(v.Thread) || v.Signature == "" {
		return errors.New("Invalid agent session metadata.")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	db, e := s.historyDatabase()
	if e != nil {
		return errors.New("Unable to open agent session storage.")
	}
	tx, e := db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if e = upsertSession(tx, connectionSessionKey(key, v.Signature), v); e == nil {
		e = upsertSession(tx, key, v)
	}
	if e != nil {
		return errors.New("Unable to persist agent session.")
	}
	return tx.Commit()
}

func (s *Service) hasOtherAgentSession(user, chatID, agent string) (bool, error) {
	for _, other := range []string{"codex", "openai-oauth", "claude", "gemini", "antigravity"} {
		if other == agent {
			continue
		}
		v, err := s.getSession(user + ":" + chatID + ":" + other)
		if err != nil {
			return false, err
		}
		if v.Thread != "" {
			return true, nil
		}
	}
	return false, nil
}

func writePrivateJSON(path string, v any) error {
	dir := filepath.Dir(path)
	if e := os.MkdirAll(dir, 0700); e != nil {
		return errors.New("Unable to persist agent session.")
	}
	f, e := os.CreateTemp(dir, ".session-*")
	if e != nil {
		return errors.New("Unable to persist agent session.")
	}
	defer os.Remove(f.Name())
	e = json.NewEncoder(f).Encode(v)
	if e == nil {
		e = f.Sync()
	}
	if closeErr := f.Close(); e == nil {
		e = closeErr
	}
	if e == nil {
		e = os.Rename(f.Name(), path)
	}
	if e != nil {
		return errors.New("Unable to persist agent session.")
	}
	return nil
}
