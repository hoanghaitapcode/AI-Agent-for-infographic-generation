package versions_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/editing"
	"infocraft.local/api/internal/platform/httpapi"
	"infocraft.local/api/internal/platform/identity"
	"infocraft.local/api/internal/versions"
)

type mockGetter struct {
	getFn func(ctx context.Context, owner, project pgtype.UUID, revision int32) (json.RawMessage, error)
}

func (m *mockGetter) Get(ctx context.Context, owner, project pgtype.UUID, revision int32) (json.RawMessage, error) {
	return m.getFn(ctx, owner, project, revision)
}

type mockSaver struct {
	getFn  func(ctx context.Context, owner, project pgtype.UUID) (json.RawMessage, error)
	saveFn func(ctx context.Context, owner, project pgtype.UUID, baseRevision int32, raw json.RawMessage) (json.RawMessage, error)
}

func (m *mockSaver) Get(ctx context.Context, owner, project pgtype.UUID) (json.RawMessage, error) {
	return m.getFn(ctx, owner, project)
}

func (m *mockSaver) Save(ctx context.Context, owner, project pgtype.UUID, baseRevision int32, raw json.RawMessage) (json.RawMessage, error) {
	return m.saveFn(ctx, owner, project, baseRevision, raw)
}

const sampleDocID = "11111111-1111-1111-1111-111111111111"

func sampleSpec(revision int32, headingText string) json.RawMessage {
	data := map[string]any{
		"schemaVersion": 1,
		"documentId":    sampleDocID,
		"revision":      revision,
		"canvas":        map[string]any{"width": 1080, "height": 1440, "backgroundColor": "#ffffff"},
		"theme":         map[string]any{"fontFamily": "Roboto", "primaryColor": "#059669"},
		"elements": []map[string]any{
			{
				"id":    "elem-1",
				"kind":  "text",
				"role":  "heading",
				"text":  headingText,
				"frame": map[string]any{"x": 10, "y": 10, "width": 200, "height": 40},
				"locks": map[string]any{"position": false, "size": false, "content": false},
				"style": map[string]any{"fontSize": 24, "fontWeight": "600", "color": "#111827", "textAlign": "left"},
			},
		},
	}
	raw, _ := json.Marshal(data)
	return raw
}

func parseUUID(s string) pgtype.UUID {
	var id pgtype.UUID
	_ = id.Scan(s)
	return id
}

func TestRestoreService(t *testing.T) {
	ctx := context.Background()
	owner := parseUUID("22222222-2222-2222-2222-222222222222")
	project := parseUUID("33333333-3333-3333-3333-333333333333")

	t.Run("Rejects non-positive revisions", func(t *testing.T) {
		svc := versions.NewRestoreService(&mockGetter{}, &mockSaver{})
		_, err := svc.Restore(ctx, owner, project, 0, 5)
		if err == nil {
			t.Fatal("expected error for sourceRevision 0")
		}
		_, err = svc.Restore(ctx, owner, project, 2, -1)
		if err == nil {
			t.Fatal("expected error for baseRevision -1")
		}
	})

	t.Run("Source not found or non-owner returns error", func(t *testing.T) {
		getter := &mockGetter{
			getFn: func(_ context.Context, _, _ pgtype.UUID, _ int32) (json.RawMessage, error) {
				return nil, pgx.ErrNoRows
			},
		}
		svc := versions.NewRestoreService(getter, &mockSaver{})
		_, err := svc.Restore(ctx, owner, project, 2, 5)
		if !errors.Is(err, pgx.ErrNoRows) {
			t.Fatalf("expected ErrNoRows, got %v", err)
		}
	})

	t.Run("Current r5 restore source r2 calls Save with candidate.revision=5 and creates r6", func(t *testing.T) {
		getter := &mockGetter{
			getFn: func(_ context.Context, _, _ pgtype.UUID, rev int32) (json.RawMessage, error) {
				if rev != 2 {
					t.Fatalf("expected sourceRevision 2, got %d", rev)
				}
				return sampleSpec(2, "Nội dung từ r2"), nil
			},
		}
		var savedBaseRev int32
		var savedCandidate editing.Spec
		saver := &mockSaver{
			getFn: func(_ context.Context, _, _ pgtype.UUID) (json.RawMessage, error) {
				return sampleSpec(5, "Nội dung hiện tại r5"), nil
			},
			saveFn: func(_ context.Context, _, _ pgtype.UUID, baseRevision int32, raw json.RawMessage) (json.RawMessage, error) {
				savedBaseRev = baseRevision
				parsed, err := editing.Parse(raw)
				if err != nil {
					return nil, err
				}
				savedCandidate = parsed
				// Giả lập Save trả về bản mới r6
				return sampleSpec(6, "Nội dung từ r2"), nil
			},
		}

		svc := versions.NewRestoreService(getter, saver)
		result, err := svc.Restore(ctx, owner, project, 2, 5)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if savedBaseRev != 5 {
			t.Errorf("expected Save called with baseRevision=5, got %d", savedBaseRev)
		}
		if savedCandidate.Revision != 5 {
			t.Errorf("expected candidate.Revision=5, got %d", savedCandidate.Revision)
		}
		if savedCandidate.Elements[0]["text"] != "Nội dung từ r2" {
			t.Errorf("expected candidate content restored from r2, got %v", savedCandidate.Elements[0]["text"])
		}

		parsedResult, _ := editing.Parse(result)
		if parsedResult.Revision != 6 {
			t.Errorf("expected restored revision 6, got %d", parsedResult.Revision)
		}
	})

	t.Run("Forwards Conflict when baseRevision is stale", func(t *testing.T) {
		getter := &mockGetter{
			getFn: func(_ context.Context, _, _ pgtype.UUID, _ int32) (json.RawMessage, error) {
				return sampleSpec(2, "r2"), nil
			},
		}
		saver := &mockSaver{
			getFn: func(_ context.Context, _, _ pgtype.UUID) (json.RawMessage, error) {
				return sampleSpec(7, "current is already 7"), nil
			},
			saveFn: func(_ context.Context, _, _ pgtype.UUID, baseRevision int32, _ json.RawMessage) (json.RawMessage, error) {
				return nil, &editing.Conflict{CurrentRevision: 7}
			},
		}

		svc := versions.NewRestoreService(getter, saver)
		_, err := svc.Restore(ctx, owner, project, 2, 5)
		var conflict *editing.Conflict
		if !errors.As(err, &conflict) || conflict.CurrentRevision != 7 {
			t.Fatalf("expected Conflict with CurrentRevision=7, got %v", err)
		}
	})

	t.Run("Forwards InvalidDocument when lock violation occurs", func(t *testing.T) {
		getter := &mockGetter{
			getFn: func(_ context.Context, _, _ pgtype.UUID, _ int32) (json.RawMessage, error) {
				return sampleSpec(2, "r2"), nil
			},
		}
		saver := &mockSaver{
			getFn: func(_ context.Context, _, _ pgtype.UUID) (json.RawMessage, error) {
				return sampleSpec(5, "current r5"), nil
			},
			saveFn: func(_ context.Context, _, _ pgtype.UUID, _ int32, _ json.RawMessage) (json.RawMessage, error) {
				return nil, &editing.InvalidDocument{Message: "Element is locked for content modification."}
			},
		}

		svc := versions.NewRestoreService(getter, saver)
		_, err := svc.Restore(ctx, owner, project, 2, 5)
		var invalid *editing.InvalidDocument
		if !errors.As(err, &invalid) {
			t.Fatalf("expected InvalidDocument, got %v", err)
		}
	})
}

func TestRestoreHandlerHTTP(t *testing.T) {
	owner := parseUUID("22222222-2222-2222-2222-222222222222")
	projStr := "33333333-3333-3333-3333-333333333333"
	url := "/projects/" + projStr + "/restore"

	setupRouter := func(svc *versions.RestoreService) *chi.Mux {
		r := chi.NewRouter()
		r.Use(httpapi.RequireUser)
		handler := versions.NewHandler(nil, svc)
		handler.Routes(r)
		return r
	}

	t.Run("401 when no authenticated user", func(t *testing.T) {
		router := setupRouter(versions.NewRestoreService(&mockGetter{}, &mockSaver{}))
		req := httptest.NewRequest("POST", url, bytes.NewBufferString(`{"sourceRevision":2,"baseRevision":5}`))
		req.Header.Set("Content-Type", "application/json")
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		if res.Code != 401 {
			t.Fatalf("expected 401, got %d", res.Code)
		}
	})

	t.Run("400 on invalid JSON or unknown fields", func(t *testing.T) {
		router := setupRouter(versions.NewRestoreService(&mockGetter{}, &mockSaver{}))
		req := httptest.NewRequest("POST", url, bytes.NewBufferString(`{"sourceRevision":2,"baseRevision":5,"extraField":"bad"}`))
		req.Header.Set("Content-Type", "application/json")
		req = req.WithContext(identity.WithUserID(req.Context(), owner))
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		if res.Code != 400 {
			t.Fatalf("expected 400, got %d body=%s", res.Code, res.Body.String())
		}
	})

	t.Run("409 on revision conflict", func(t *testing.T) {
		saver := &mockSaver{
			getFn: func(_ context.Context, _, _ pgtype.UUID) (json.RawMessage, error) {
				return sampleSpec(6, "current"), nil
			},
			saveFn: func(_ context.Context, _, _ pgtype.UUID, _ int32, _ json.RawMessage) (json.RawMessage, error) {
				return nil, &editing.Conflict{CurrentRevision: 6}
			},
		}
		getter := &mockGetter{
			getFn: func(_ context.Context, _, _ pgtype.UUID, _ int32) (json.RawMessage, error) {
				return sampleSpec(2, "r2"), nil
			},
		}
		router := setupRouter(versions.NewRestoreService(getter, saver))

		req := httptest.NewRequest("POST", url, bytes.NewBufferString(`{"sourceRevision":2,"baseRevision":5}`))
		req.Header.Set("Content-Type", "application/json")
		req = req.WithContext(identity.WithUserID(req.Context(), owner))
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)

		if res.Code != 409 {
			t.Fatalf("expected 409, got %d body=%s", res.Code, res.Body.String())
		}
		var errResp struct {
			Error struct {
				Code            string `json:"code"`
				CurrentRevision int32  `json:"currentRevision"`
			} `json:"error"`
		}
		_ = json.Unmarshal(res.Body.Bytes(), &errResp)
		if errResp.Error.Code != "revision_conflict" || errResp.Error.CurrentRevision != 6 {
			t.Errorf("unexpected error payload: %+v", errResp)
		}
	})

	t.Run("422 on lock violation", func(t *testing.T) {
		saver := &mockSaver{
			getFn: func(_ context.Context, _, _ pgtype.UUID) (json.RawMessage, error) {
				return sampleSpec(5, "current"), nil
			},
			saveFn: func(_ context.Context, _, _ pgtype.UUID, _ int32, _ json.RawMessage) (json.RawMessage, error) {
				return nil, &editing.InvalidDocument{Message: "Element is locked for content modification."}
			},
		}
		getter := &mockGetter{
			getFn: func(_ context.Context, _, _ pgtype.UUID, _ int32) (json.RawMessage, error) {
				return sampleSpec(2, "r2"), nil
			},
		}
		router := setupRouter(versions.NewRestoreService(getter, saver))

		req := httptest.NewRequest("POST", url, bytes.NewBufferString(`{"sourceRevision":2,"baseRevision":5}`))
		req.Header.Set("Content-Type", "application/json")
		req = req.WithContext(identity.WithUserID(req.Context(), owner))
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)

		if res.Code != 422 {
			t.Fatalf("expected 422, got %d body=%s", res.Code, res.Body.String())
		}
	})

	t.Run("404 when source not found", func(t *testing.T) {
		getter := &mockGetter{
			getFn: func(_ context.Context, _, _ pgtype.UUID, _ int32) (json.RawMessage, error) {
				return nil, pgx.ErrNoRows
			},
		}
		router := setupRouter(versions.NewRestoreService(getter, &mockSaver{}))

		req := httptest.NewRequest("POST", url, bytes.NewBufferString(`{"sourceRevision":999,"baseRevision":5}`))
		req.Header.Set("Content-Type", "application/json")
		req = req.WithContext(identity.WithUserID(req.Context(), owner))
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)

		if res.Code != 404 {
			t.Fatalf("expected 404, got %d body=%s", res.Code, res.Body.String())
		}
	})

	t.Run("200 OK on successful restore creating r6", func(t *testing.T) {
		getter := &mockGetter{
			getFn: func(_ context.Context, _, _ pgtype.UUID, _ int32) (json.RawMessage, error) {
				return sampleSpec(2, "Khôi phục r2"), nil
			},
		}
		saver := &mockSaver{
			getFn: func(_ context.Context, _, _ pgtype.UUID) (json.RawMessage, error) {
				return sampleSpec(5, "current r5"), nil
			},
			saveFn: func(_ context.Context, _, _ pgtype.UUID, _ int32, _ json.RawMessage) (json.RawMessage, error) {
				return sampleSpec(6, "Khôi phục r2"), nil
			},
		}
		router := setupRouter(versions.NewRestoreService(getter, saver))

		req := httptest.NewRequest("POST", url, bytes.NewBufferString(`{"sourceRevision":2,"baseRevision":5}`))
		req.Header.Set("Content-Type", "application/json")
		req = req.WithContext(identity.WithUserID(req.Context(), owner))
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)

		if res.Code != 200 {
			t.Fatalf("expected 200, got %d body=%s", res.Code, res.Body.String())
		}
		parsed, _ := editing.Parse(res.Body.Bytes())
		if parsed.Revision != 6 {
			t.Errorf("expected revision 6, got %d", parsed.Revision)
		}
	})
}
