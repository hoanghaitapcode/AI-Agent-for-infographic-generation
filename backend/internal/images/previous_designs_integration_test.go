package images_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/images"
	"infocraft.local/api/internal/platform/identity"
	"infocraft.local/api/internal/projects"
	"infocraft.local/api/internal/testutil"
)

func TestPreviousDesignsDatabaseIntegration(t *testing.T) {
	pool := testutil.Database(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	owner, other := testutil.Owner(t, pool), testutil.Owner(t, pool)
	create := func(user pgtype.UUID, name string, count int) {
		t.Helper()
		project, err := projects.NewService(pool).Create(ctx, user, name)
		if err != nil {
			t.Fatal(err)
		}
		var document struct {
			DocumentID string `json:"documentId"`
		}
		if err := json.Unmarshal(project.Document, &document); err != nil {
			t.Fatal(err)
		}
		var asset pgtype.UUID
		err = pool.QueryRow(ctx, `INSERT INTO assets(project_id, storage_path, mime_type, size_bytes, content_hash, source)
			VALUES ($1, gen_random_uuid()::text, 'image/png', 1, repeat('a',64), 'generated') RETURNING id`,
			project.Project.ID).Scan(&asset)
		if err != nil {
			t.Fatal(err)
		}
		for i := range count {
			payload := `{"layoutId":"linear-progression","variantId":"timeline","styleId":"chalkboard","prompt":"private"}`
			if i == 0 {
				payload = `{"prompt":"legacy"}`
			}
			_, err := pool.Exec(ctx, `INSERT INTO jobs(id, project_id, document_id, kind, status, idempotency_key,
					request_payload, target_id, base_revision, result_asset_id, execution_phase)
				VALUES (gen_random_uuid(), $1, $2, 'generate_image', 'succeeded', $3, $4, 'frame', 1, $5, 'completed')`,
				project.Project.ID, document.DocumentID, fmt.Sprintf("previous-%d", i), payload, asset)
			if err != nil {
				t.Fatal(err)
			}
		}
		// All timestamps tie so the cursor must also use the version ID.
		if _, err := pool.Exec(ctx, `UPDATE image_versions SET created_at='2026-01-01T00:00:00Z' WHERE document_id=$1`, document.DocumentID); err != nil {
			t.Fatal(err)
		}
	}
	create(owner, "First project", 7)
	create(owner, "Second project", 6)
	create(other, "Other account", 2)
	service := images.NewService(nil, nil, images.NewDBRepository(pool))
	handler := images.NewHandler(service)
	type entry struct {
		ID, AssetURL, ProjectName, LayoutID, VariantID, StyleID string
	}
	type page struct {
		Items      []entry `json:"items"`
		NextBefore *string `json:"nextBefore"`
	}
	get := func(user pgtype.UUID, query string, status int) page {
		t.Helper()
		request := httptest.NewRequest(http.MethodGet, "/api/v1/images/previous-designs"+query, nil)
		out := httptest.NewRecorder()
		handler.ListPreviousDesigns(out, request.WithContext(identity.WithUserID(ctx, user)))
		if out.Code != status {
			t.Fatalf("previous designs status %d: %s", out.Code, out.Body)
		}
		var response page
		if status == http.StatusOK && (json.Unmarshal(out.Body.Bytes(), &response) != nil || out.Header().Get("Cache-Control") != "no-store") {
			t.Fatalf("invalid previous designs response: %s", out.Body)
		}
		return response
	}

	first := get(owner, "", 200)
	if len(first.Items) != 12 || first.NextBefore == nil {
		t.Fatalf("unexpected first page: %+v", first)
	}
	next := "?before=" + url.QueryEscape(*first.NextBefore)
	second := get(owner, next, 200)
	if len(second.Items) != 1 || second.NextBefore != nil {
		t.Fatalf("unexpected second page: %+v", second)
	}
	seen := map[string]bool{}
	counts := map[string]int{}
	withoutDesign := 0
	for _, item := range append(first.Items, second.Items...) {
		if seen[item.ID] || item.ProjectName == "Other account" || item.AssetURL == "" {
			t.Fatalf("unexpected prior image: %+v", item)
		}
		seen[item.ID] = true
		counts[item.ProjectName]++
		if item.LayoutID == "" && item.StyleID == "" && item.VariantID == "" {
			withoutDesign++
		} else if item.LayoutID != "linear-progression" || item.VariantID != "timeline" || item.StyleID != "chalkboard" {
			t.Fatalf("wrong stored design: %+v", item)
		}
	}
	if counts["First project"] != 7 || counts["Second project"] != 6 || withoutDesign != 2 {
		t.Fatalf("incorrect project or legacy coverage: %v, %d", counts, withoutDesign)
	}
	for _, item := range get(other, next, 200).Items {
		if item.ProjectName != "Other account" {
			t.Fatalf("foreign cursor exposed another account: %+v", item)
		}
	}
	get(owner, "?before=invalid", 400)
	get(pgtype.UUID{}, "", 401)
}
