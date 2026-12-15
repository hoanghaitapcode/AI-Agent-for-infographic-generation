package artifacts

import (
	"context"
	"os"
	"strings"
	"testing"
)

func TestMigrationIntegration(t *testing.T) {
	pool := database(t)
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	// Execute the real migration against session-local tables, never migrating
	// the connected database or touching existing application records.
	if _, err := tx.Exec(ctx, `CREATE TEMP TABLE projects (id uuid PRIMARY KEY, name text NOT NULL);
		CREATE TEMP TABLE documents (id uuid PRIMARY KEY, project_id uuid NOT NULL UNIQUE REFERENCES projects(id), UNIQUE(project_id,id));
		INSERT INTO projects VALUES ('11111111-1111-4111-8111-111111111111','Legacy name');
		INSERT INTO documents VALUES ('22222222-2222-4222-8222-222222222222','11111111-1111-4111-8111-111111111111')`); err != nil {
		t.Fatal(err)
	}
	var schema string
	if err := tx.QueryRow(ctx, `SELECT nspname FROM pg_namespace WHERE oid=pg_my_temp_schema()`).Scan(&schema); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile("../../db/migrations/00003_artifacts.sql")
	if err != nil {
		t.Fatal(err)
	}
	sql := strings.ReplaceAll(string(content), "public.", "pg_temp.")
	sql = strings.ReplaceAll(sql, "table_schema = 'public'", "table_schema = '"+schema+"'")
	parts := strings.Split(sql, "-- +goose Down")
	if len(parts) != 2 {
		t.Fatal("missing migration sections")
	}
	up, down := parts[0], parts[1]
	if _, err := tx.Exec(ctx, up); err != nil {
		t.Fatal(err)
	}
	var name, prompt string
	if err := tx.QueryRow(ctx, `SELECT name,last_prompt FROM pg_temp.documents`).Scan(&name, &prompt); err != nil || name != "Legacy name" || prompt != "" {
		t.Fatalf("backfill: %q %q %v", name, prompt, err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO pg_temp.documents (id,project_id) VALUES ('33333333-3333-4333-8333-333333333333','11111111-1111-4111-8111-111111111111')`); err != nil {
		t.Fatal("single-project uniqueness not removed:", err)
	}
	if err := tx.QueryRow(ctx, `SELECT name,last_prompt FROM pg_temp.documents WHERE id='33333333-3333-4333-8333-333333333333'`).Scan(&name, &prompt); err != nil || name != "Artifact" || prompt != "" {
		t.Fatalf("defaults: %q %q %v", name, prompt, err)
	}
	for _, stmt := range []string{
		`UPDATE pg_temp.documents SET name=''`,
		`UPDATE pg_temp.documents SET name=repeat('x',121)`,
		`UPDATE pg_temp.documents SET last_prompt=repeat('x',2001)`,
	} {
		if _, err := tx.Exec(ctx, `SAVEPOINT invalid_metadata`); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx, stmt); err == nil {
			t.Fatal("invalid metadata accepted")
		}
		if _, err := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT invalid_metadata`); err != nil {
			t.Fatal(err)
		}
	}
	var composite bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_constraint WHERE conrelid='pg_temp.documents'::regclass AND contype='u' AND cardinality(conkey)=2)`).Scan(&composite); err != nil || !composite {
		t.Fatalf("composite unique lost: %v", err)
	}
	if _, err := tx.Exec(ctx, `SAVEPOINT before_down`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, down); err == nil || !strings.Contains(err.Error(), "multiple documents") {
		t.Fatalf("unsafe Down accepted: %v", err)
	}
	if _, err := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT before_down`); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM pg_temp.documents`).Scan(&count); err != nil || count != 2 {
		t.Fatalf("Down lost rows: %d %v", count, err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM pg_temp.documents WHERE id='33333333-3333-4333-8333-333333333333'; UPDATE pg_temp.documents SET name='Saved name',last_prompt='Saved prompt'`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, down); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, up); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, `SELECT name,last_prompt FROM pg_temp.documents`).Scan(&name, &prompt); err != nil || name != "Saved name" || prompt != "Saved prompt" {
		t.Fatalf("reapplying migration lost metadata: %q %q %v", name, prompt, err)
	}
}

func TestImagePromptMigration(t *testing.T) {
	ctx := context.Background()
	tx, err := database(t).Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	raw, err := os.ReadFile("../../db/migrations/00018_image_prompt.sql")
	if err != nil {
		t.Fatal(err)
	}
	up, down, ok := strings.Cut(strings.ReplaceAll(string(raw), "public.", "pg_temp."), "-- +goose Down")
	if !ok {
		t.Fatal("missing down migration")
	}
	run := func(sql string) {
		t.Helper()
		if _, err := tx.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	reject := func(sql string) {
		t.Helper()
		run("SAVEPOINT before_invalid")
		if _, err := tx.Exec(ctx, sql); err == nil {
			t.Fatal("unexpected success", sql)
		}
		run("ROLLBACK TO SAVEPOINT before_invalid")
	}
	run("CREATE TEMP TABLE documents(last_prompt text NOT NULL DEFAULT '' CONSTRAINT documents_last_prompt_check CHECK (char_length(last_prompt)<=2000)); INSERT INTO documents VALUES ('saved')")
	run(up)
	var saved string
	if err := tx.QueryRow(ctx, "SELECT last_prompt||last_layout_id||last_variant_id FROM pg_temp.documents").Scan(&saved); err != nil || saved != "saved" {
		t.Fatal(saved, err)
	}
	run("UPDATE pg_temp.documents SET last_prompt=repeat('ạ',10000)")
	reject("UPDATE pg_temp.documents SET last_prompt=repeat('ạ',10001)")
	reject(down)
	run("UPDATE pg_temp.documents SET last_prompt='saved', last_layout_id='hub-spoke'")
	reject(down)
	run("UPDATE pg_temp.documents SET last_layout_id=''")
	run(down)
	reject("UPDATE pg_temp.documents SET last_prompt=repeat('x',2001)")
	run(up)

	// An older layout deployment already has the same schema, without the
	// ownership marker. Reconcile without replacing constraints or dropping data.
	run("COMMENT ON CONSTRAINT documents_variant_requires_layout ON pg_temp.documents IS 'preexisting layout'")
	run("UPDATE pg_temp.documents SET last_prompt=repeat('x',2001), last_layout_id='hub-spoke', last_variant_id='radial'")
	run(up)
	run(down)
	var length int
	var layout, variant, comment string
	if err := tx.QueryRow(ctx, `SELECT char_length(last_prompt),last_layout_id,last_variant_id,
		(SELECT obj_description(oid, 'pg_constraint') FROM pg_constraint
			WHERE conrelid='pg_temp.documents'::regclass AND conname='documents_variant_requires_layout')
		FROM pg_temp.documents`).Scan(&length, &layout, &variant, &comment); err != nil ||
		length != 2001 || layout != "hub-spoke" || variant != "radial" || comment != "preexisting layout" {
		t.Fatalf("adopted schema or data changed: %d %q %q %q: %v", length, layout, variant, comment, err)
	}

	// A partially applied or differently configured layout is not safe to adopt.
	run("ALTER TABLE pg_temp.documents ALTER COLUMN last_variant_id DROP DEFAULT")
	reject(up)
	run("ALTER TABLE pg_temp.documents ALTER COLUMN last_variant_id SET DEFAULT ''")
	run("ALTER TABLE pg_temp.documents DROP CONSTRAINT documents_variant_requires_layout")
	reject(up)
}
