// A narrow, transactional migration runner for existing development databases.
// Default is read-only inspection. -apply runs only migration 00003 Up.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/joho/godotenv"
)

func main() {
	apply := flag.Bool("apply", false, "apply artifact migration while preserving existing documents")
	flag.Parse()
	if err := run(*apply); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(apply bool) error {
	if err := godotenv.Load(".env"); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("cannot read backend .env")
	}
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		return fmt.Errorf("DATABASE_URL must be configured")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		return fmt.Errorf("cannot connect to configured database (connection details omitted)")
	}
	defer conn.Close(context.Background())
	var count int
	var metadataReady, singleDocumentConstraint bool
	if err := conn.QueryRow(ctx, `SELECT count(*) FROM public.documents`).Scan(&count); err != nil {
		return fmt.Errorf("cannot inspect existing documents")
	}
	if err := conn.QueryRow(ctx, `SELECT (SELECT count(*) FROM information_schema.columns WHERE table_schema='public' AND table_name='documents' AND column_name IN ('name','last_prompt'))=2,
		EXISTS(SELECT 1 FROM pg_constraint WHERE conrelid='public.documents'::regclass AND conname='documents_project_id_key')`).Scan(&metadataReady, &singleDocumentConstraint); err != nil {
		return fmt.Errorf("cannot inspect artifact schema")
	}
	if metadataReady && !singleDocumentConstraint {
		fmt.Printf("Artifact schema is ready. Existing documents: %d.\n", count)
		return nil
	}
	if !apply {
		fmt.Printf("Artifact migration 00003 is pending. Existing documents to preserve: %d. Run with -apply to migrate.\n", count)
		return nil
	}
	content, err := os.ReadFile("db/migrations/00003_artifacts.sql")
	if err != nil {
		return fmt.Errorf("run this command from the backend directory")
	}
	up := strings.SplitN(string(content), "-- +goose Down", 2)[0]
	tx, err := conn.Begin(ctx)
	if err != nil {
		return fmt.Errorf("cannot begin migration transaction")
	}
	defer tx.Rollback(context.Background())
	if _, err := tx.Exec(ctx, `SET LOCAL lock_timeout='10s'; SELECT pg_advisory_xact_lock(734186003)`); err != nil {
		return fmt.Errorf("cannot acquire migration lock")
	}
	if _, err := tx.Exec(ctx, up); err != nil {
		return fmt.Errorf("artifact migration failed; transaction rolled back: %w", err)
	}
	var after int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM public.documents`).Scan(&after); err != nil || after != count {
		return fmt.Errorf("document preservation check failed; transaction rolled back")
	}
	var goose bool
	if err := tx.QueryRow(ctx, `SELECT to_regclass('public.goose_db_version') IS NOT NULL`).Scan(&goose); err != nil {
		return fmt.Errorf("cannot check migration tracking")
	}
	if goose {
		if _, err := tx.Exec(ctx, `INSERT INTO public.goose_db_version (version_id,is_applied) SELECT 3,true WHERE NOT EXISTS (SELECT 1 FROM public.goose_db_version WHERE version_id=3 AND is_applied=true)`); err != nil {
			return fmt.Errorf("cannot record migration version")
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("cannot commit migration")
	}
	fmt.Printf("Applied artifact migration 00003. Preserved all %d existing documents.\n", after)
	return nil
}
