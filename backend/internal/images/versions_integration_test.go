package images_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"infocraft.local/api/internal/artifacts"
	"infocraft.local/api/internal/editing"
	"infocraft.local/api/internal/images"
	"infocraft.local/api/internal/platform/identity"
	"infocraft.local/api/internal/projects"
	"infocraft.local/api/internal/testutil"
)

func TestImageVersionsBackfillIntegration(t *testing.T) {
	pool := testutil.Database(t)
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, `
		CREATE TEMP TABLE documents (id uuid PRIMARY KEY, project_id uuid);
		CREATE TEMP TABLE assets (id uuid PRIMARY KEY, project_id uuid);
		CREATE TEMP TABLE jobs (id uuid PRIMARY KEY, document_id uuid, project_id uuid,
			result_asset_id uuid, status text, kind text, updated_at timestamptz, request_payload jsonb);
		INSERT INTO documents VALUES ('00000000-0000-0000-0000-000000000001', '00000000-0000-0000-0000-000000000010');
		INSERT INTO assets VALUES
			('00000000-0000-0000-0000-000000000002', '00000000-0000-0000-0000-000000000010'),
			('00000000-0000-0000-0000-000000000003', '00000000-0000-0000-0000-000000000011');
		INSERT INTO jobs
		SELECT id::uuid, doc::uuid, '00000000-0000-0000-0000-000000000010', asset::uuid, status, 'generate_image', at::timestamptz, '{}'
		FROM (VALUES
			('00000000-0000-0000-0000-000000000102', '00000000-0000-0000-0000-000000000001', '00000000-0000-0000-0000-000000000002', 'succeeded', '2026-01-01'),
			('00000000-0000-0000-0000-000000000101', '00000000-0000-0000-0000-000000000001', '00000000-0000-0000-0000-000000000002', 'succeeded', '2026-01-01'),
			('00000000-0000-0000-0000-000000000103', '00000000-0000-0000-0000-000000000001', '00000000-0000-0000-0000-000000000002', 'failed', '2025-12-31'),
			('00000000-0000-0000-0000-000000000104', '00000000-0000-0000-0000-000000000001', '00000000-0000-0000-0000-000000000003', 'succeeded', '2025-12-31'),
			('00000000-0000-0000-0000-000000000105', NULL, '00000000-0000-0000-0000-000000000002', 'succeeded', '2025-12-31'),
			('00000000-0000-0000-0000-000000000106', '00000000-0000-0000-0000-000000000001', NULL, 'succeeded', '2025-12-31')
		) AS old(id, doc, asset, status, at)`)
	if err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile("../../db/migrations/00012_image_versions.sql")
	if err != nil {
		t.Fatal(err)
	}
	up, _, _ := strings.Cut(strings.ReplaceAll(string(content), "public.", "pg_temp."), "-- +goose Down")
	if _, err := tx.Exec(ctx, up); err != nil {
		t.Fatal(err)
	}
	state := func() (string, string) {
		t.Helper()
		var ids, numbered string
		err := tx.QueryRow(ctx, `SELECT string_agg(id::text, ',' ORDER BY version_number),
			string_agg(right(job_id::text, 3) || ':' || version_number, ',' ORDER BY version_number)
			FROM pg_temp.image_versions`).Scan(&ids, &numbered)
		if err != nil {
			t.Fatal(err)
		}
		return ids, numbered
	}
	before, numbered := state()
	if numbered != "101:1,102:2" {
		t.Fatalf("unexpected migrated jobs and numbers: %s", numbered)
	}
	_, afterMarker, found := strings.Cut(up, "-- +goose StatementBegin")
	if !found {
		t.Fatal("missing backfill block")
	}
	backfill, _, _ := strings.Cut(afterMarker, "-- +goose StatementEnd")
	if _, err := tx.Exec(ctx, backfill); err != nil {
		t.Fatal(err)
	}
	if after, numbers := state(); before != after || numbered != numbers {
		t.Fatal("re-running backfill changed IDs or version numbers")
	}
}

func TestImageVersionsDatabaseIntegration(t *testing.T) {
	pool := testutil.Database(t)
	t.Run("BYOKEditDurableBilling", func(t *testing.T) {
		testBYOKEditPostgresDurableBilling(t, pool)
	})
	t.Run("StandaloneEditVersionChain", func(t *testing.T) {
		testStandaloneImageVersionChain(t, pool)
	})
	t.Run("StandaloneEditMigrationRollback", func(t *testing.T) {
		testStandaloneEditMigrationRollback(t, pool)
	})
	t.Run("PlatformEditAndBYOKGenerateStaySeparate", func(t *testing.T) {
		testPlatformEditAndBYOKGenerateStaySeparate(t, pool)
	})
	owner := testutil.Owner(t, pool)
	otherOwner := testutil.Owner(t, pool)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	created, err := projects.NewService(pool).Create(ctx, owner, "Image versions")
	if err != nil {
		t.Fatal(err)
	}
	project := created.Project.ID
	editor := editing.NewService(pool)
	var document editing.Spec
	if err := json.Unmarshal(created.Document, &document); err != nil {
		t.Fatal(err)
	}
	artifact := document.DocumentID
	other, err := artifacts.NewService(pool).Create(ctx, owner, project, artifacts.Input{})
	if err != nil {
		t.Fatal(err)
	}
	document.Elements = []map[string]any{{
		"id": "frame", "kind": "image", "assetId": nil, "fit": "contain", "altText": "Image",
		"frame": map[string]any{"x": 0, "y": 0, "width": 100, "height": 100},
		"locks": map[string]any{"position": false, "size": false, "content": false},
	}}
	raw, _ := json.Marshal(document)
	if _, err := editor.ForDocument(artifact).Save(ctx, owner, project, document.Revision, raw); err != nil {
		t.Fatal(err)
	}
	repo := images.NewDBRepository(pool)
	store := images.NewFileStore(t.TempDir(), "/api/v1/assets/")
	service := images.NewService(store, nil, repo)
	prompt := "V1"
	asset1, _, err := service.UploadAssetWithSource(ctx, owner.String(), project.String(), pngBytes, "image/png", &prompt, "generated")
	if err != nil {
		t.Fatal(err)
	}
	var asset2 pgtype.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO assets(project_id, storage_path, mime_type, size_bytes, content_hash, source)
		VALUES ($1, gen_random_uuid()::text, 'image/png', 1, repeat('a',64), 'generated') RETURNING id`, project).Scan(&asset2); err != nil {
		t.Fatal(err)
	}
	prepare := func(doc pgtype.UUID, key, kind string, parent *string) string {
		t.Helper()
		var id pgtype.UUID
		payload, _ := json.Marshal(map[string]any{"prompt": key, "parentVersionId": parent, "sourceAssetId": asset1.ID})
		err := pool.QueryRow(ctx, `INSERT INTO jobs(project_id, document_id, kind, status, idempotency_key,
			request_payload, target_id, base_revision, lease_token, execution_phase)
			VALUES ($1, $2, $3, 'running', $4, $5, 'frame', 2, 'lease', 'finalizing') RETURNING id`,
			project, doc, kind, key, payload).Scan(&id)
		if err != nil {
			t.Fatal(err)
		}
		return id.String()
	}
	finish := func(job, asset string) error {
		ok, err := repo.FinalizeJobSuccess(ctx, job, "lease", asset)
		if err == nil && !ok {
			return errors.New("job completion was rejected")
		}
		return err
	}
	v1Job := prepare(artifact, "V1", "generate_image", nil)
	if err := finish(v1Job, asset1.ID); err != nil {
		t.Fatal(err)
	}
	first, _, err := service.GetJobStatus(ctx, owner.String(), v1Job)
	if err != nil || first.VersionID == "" {
		t.Fatalf("missing completed version: %+v %v", first, err)
	}
	v2Job := prepare(artifact, "V2", "edit_image", &first.VersionID)
	v3Job := prepare(artifact, "V3", "edit_image", &first.VersionID)
	results := make(chan error, 2)
	for _, id := range []string{v2Job, v3Job} {
		go func() { results <- finish(id, asset2.String()) }()
	}
	for range 2 {
		if err := <-results; err != nil {
			t.Fatal(err)
		}
	}
	if err := finish(v2Job, asset2.String()); err != nil {
		t.Fatal("repeating completion:", err)
	}

	wrong := prepare(other.Artifact.ID, "wrong-parent", "edit_image", &first.VersionID)
	if err := finish(wrong, asset1.ID); err == nil {
		t.Fatal("accepted parent from another artifact")
	}
	unchanged, err := repo.GetJobByID(ctx, wrong)
	if err != nil || unchanged.Status != "running" || unchanged.ResultAssetID != nil {
		t.Fatalf("failed version insert did not roll back job completion: %+v %v", unchanged, err)
	}
	var parent pgtype.UUID
	_ = parent.Scan(first.VersionID)
	if _, err := service.ResolveSourceVersion(ctx, owner, project, other.Artifact.ID, parent); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("source resolved across artifacts: %v", err)
	}

	router := chi.NewRouter()
	editorHandler := editing.NewHandler(editor)
	editorHandler.Routes(router)
	imageHandler := images.NewHandler(service)
	router.Get("/projects/{id}/artifacts/{artifactId}/image-versions", imageHandler.ListImageVersionsHandler)
	listPath := "/projects/" + project.String() + "/artifacts/" + artifact.String() + "/image-versions"
	request := func(caller pgtype.UUID, method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		out := httptest.NewRecorder()
		router.ServeHTTP(out, req.WithContext(identity.WithUserID(ctx, caller)))
		return out
	}
	type page struct {
		Items      []images.ImageVersion `json:"items"`
		NextBefore *int32                `json:"nextBefore"`
	}
	read := func(query string) page {
		t.Helper()
		out := request(owner, http.MethodGet, listPath+query, "")
		var got page
		if out.Code != 200 || json.Unmarshal(out.Body.Bytes(), &got) != nil {
			t.Fatalf("history request: %d %s", out.Code, out.Body)
		}
		return got
	}
	latest := read("?limit=2")
	if len(latest.Items) != 2 || latest.NextBefore == nil || *latest.NextBefore != 2 {
		t.Fatalf("unexpected latest page: %+v", latest)
	}
	for i, item := range latest.Items {
		if item.VersionNumber != int32(3-i) || item.Operation != "edit" || item.ParentVersionID == nil || *item.ParentVersionID != first.VersionID || item.AssetID != asset2.String() {
			t.Fatalf("unexpected branch: %+v", item)
		}
	}
	if err := finish(prepare(artifact, "V4", "generate_image", nil), asset2.String()); err != nil {
		t.Fatal(err)
	}
	older := read("?limit=2&before=2")
	if len(older.Items) != 1 || older.Items[0].VersionID != first.VersionID || older.NextBefore != nil {
		t.Fatalf("unexpected older page: %+v", older)
	}
	if out := request(otherOwner, http.MethodGet, listPath, ""); out.Code != 404 {
		t.Fatalf("history exposed across accounts: %d", out.Code)
	}
	if out := request(owner, http.MethodGet, listPath+"?before=0", ""); out.Code != 400 {
		t.Fatalf("invalid cursor accepted: %d", out.Code)
	}
	applyPath := listPath + "/" + first.VersionID + "/apply"
	if out := request(otherOwner, http.MethodPost, applyPath, `{"targetId":"frame","baseRevision":2}`); out.Code != 404 {
		t.Fatalf("cross-account apply allowed: %d", out.Code)
	}
	if out := request(owner, http.MethodPost, applyPath, `{"targetId":"frame","baseRevision":1}`); out.Code != 409 {
		t.Fatalf("stale revision accepted: %d %s", out.Code, out.Body)
	}
	out := request(owner, http.MethodPost, applyPath, `{"targetId":"frame","baseRevision":2}`)
	if out.Code != 200 || json.Unmarshal(out.Body.Bytes(), &document) != nil || document.Revision != 3 || document.Elements[0]["assetId"] != asset1.ID ||
		document.Elements[0]["imageVersionId"] != first.VersionID {
		t.Fatalf("failed to apply older image: %d %s", out.Code, out.Body)
	}
	for index, jobID := range []string{v2Job, v3Job} {
		job, _, err := service.GetJobStatus(ctx, owner.String(), jobID)
		if err != nil {
			t.Fatal(err)
		}
		path := listPath + "/" + job.VersionID + "/apply"
		body := fmt.Sprintf(`{"targetId":"frame","baseRevision":%d}`, 3+index)
		out := request(owner, http.MethodPost, path, body)
		if out.Code != 200 || json.Unmarshal(out.Body.Bytes(), &document) != nil ||
			document.Revision != int32(4+index) || document.Elements[0]["assetId"] != asset2.String() ||
			document.Elements[0]["imageVersionId"] != job.VersionID {
			t.Fatalf("failed to persist selected version with shared asset: %d %s", out.Code, out.Body)
		}
	}
}

func testStandaloneEditMigrationRollback(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(context.Background())
	exec := func(sql string) {
		t.Helper()
		if _, err := tx.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	// Verify the actual migration against temporary tables with the previous
	// constraints and the version-to-job link, not shared integration data.
	exec(`
		CREATE TEMP TABLE jobs (
			id text PRIMARY KEY,
			kind text NOT NULL,
			status text NOT NULL,
			target_id text NOT NULL CHECK (char_length(btrim(target_id)) > 0),
			base_revision integer NOT NULL CHECK (base_revision >= 1),
			result_asset_id text
		);
		CREATE TEMP TABLE image_versions (
			job_id text PRIMARY KEY REFERENCES pg_temp.jobs(id) ON DELETE CASCADE,
			asset_id text NOT NULL
		);
		INSERT INTO pg_temp.jobs VALUES
			('generate', 'generate_image', 'succeeded', 'frame', 7, 'original-asset'),
			('old-edit', 'edit_image', 'succeeded', 'other-frame', 8, 'legacy-asset');
	`)
	migration, err := os.ReadFile("../../db/migrations/00013_standalone_image_edits.sql")
	if err != nil {
		t.Fatal(err)
	}
	up, down, ok := strings.Cut(strings.ReplaceAll(string(migration), "public.jobs", "pg_temp.jobs"), "-- +goose Down")
	if !ok {
		t.Fatal("missing down migration")
	}
	exec(up)
	exec(`
		INSERT INTO pg_temp.jobs VALUES
			('finished', 'edit_image', 'succeeded', NULL, NULL, 'edited-asset'),
			('in-flight', 'edit_image', 'queued', NULL, NULL, NULL);
		INSERT INTO pg_temp.image_versions VALUES ('finished', 'edited-asset');
	`)

	savepoint, err := tx.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	_, downErr := savepoint.Exec(ctx, down)
	if err := savepoint.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	var pgErr *pgconn.PgError
	if !errors.As(downErr, &pgErr) || pgErr.Code != "55000" {
		t.Fatalf("rollback should refuse active edits: %v", downErr)
	}
	exec(`UPDATE pg_temp.jobs SET status = 'failed' WHERE id = 'in-flight'`)
	exec(down)

	var target, asset, versionAsset string
	var revision int
	if err := tx.QueryRow(ctx, `
		SELECT j.target_id, j.base_revision, j.result_asset_id, v.asset_id
		FROM pg_temp.jobs j JOIN pg_temp.image_versions v ON v.job_id = j.id
		WHERE j.id = 'finished' AND j.kind = 'edit_image' AND j.status = 'succeeded'
	`).Scan(&target, &revision, &asset, &versionAsset); err != nil ||
		target != "!standalone-image-edit" || revision != 1 || asset != "edited-asset" || versionAsset != "edited-asset" {
		t.Fatalf("rollback changed the edit result or lost its compatibility fields: %q %d %q %q (%v)", target, revision, asset, versionAsset, err)
	}
	var mandatoryColumns int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM pg_catalog.pg_attribute
		WHERE attrelid = 'pg_temp.jobs'::regclass AND attname IN ('target_id', 'base_revision') AND attnotnull`).Scan(&mandatoryColumns); err != nil || mandatoryColumns != 2 {
		t.Fatalf("rollback did not restore previous NOT NULL constraints: %d (%v)", mandatoryColumns, err)
	}

	exec(up)
	rows, err := tx.Query(ctx, "SELECT id, target_id, base_revision FROM pg_temp.jobs ORDER BY id")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	got := make(map[string]struct {
		target   pgtype.Text
		revision pgtype.Int4
	})
	for rows.Next() {
		var id string
		var target pgtype.Text
		var revision pgtype.Int4
		if err := rows.Scan(&id, &target, &revision); err != nil {
			t.Fatal(err)
		}
		got[id] = struct {
			target   pgtype.Text
			revision pgtype.Int4
		}{target, revision}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(got) != 4 || got["finished"].target.Valid || got["finished"].revision.Valid ||
		got["in-flight"].target.Valid || got["in-flight"].revision.Valid ||
		got["generate"].target.String != "frame" || got["generate"].revision.Int32 != 7 ||
		got["old-edit"].target.String != "other-frame" || got["old-edit"].revision.Int32 != 8 {
		t.Fatalf("reapplying did not recover standalone edits and preserve real frames: %+v", got)
	}
}
