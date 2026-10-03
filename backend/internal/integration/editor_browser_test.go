package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"infocraft.local/api/internal/editing"
	"infocraft.local/api/internal/platform/httpserver"
	"infocraft.local/api/internal/platform/identity"
	"infocraft.local/api/internal/platform/textprovider"
	"infocraft.local/api/internal/projects"
	"infocraft.local/api/internal/testutil"
)

// Test-only server: the deployed API never accepts a fake identity. This proves
// the TV2 browser->HTTP->PostgreSQL path while TV1 auth/canvas are unavailable.
func TestEditorBrowserIntegration(t *testing.T) {
	if os.Getenv("RUN_BROWSER_TESTS") != "1" {
		t.Skip("set RUN_BROWSER_TESTS=1 and TEST_DATABASE_URL to run the browser integration")
	}
	pool := testutil.Database(t)
	owner := testutil.Owner(t, pool)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	created, err := projects.NewService(pool).Create(ctx, owner, "Browser integration")
	if err != nil {
		t.Fatal(err)
	}
	initial, err := editing.Parse(created.Document)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("../../../docs/contracts/fixtures/document-example.json")
	if err != nil {
		t.Fatal(err)
	}
	spec, err := editing.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	spec.DocumentID = initial.DocumentID
	raw, err = json.Marshal(spec)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := editing.NewService(pool).Save(ctx, owner, created.Project.ID, 1, raw); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(httpserver.NewWithTextProvider(pool, func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(identity.WithUserID(r.Context(), owner)))
		})
	}, textprovider.LiteralMock{}))
	defer server.Close()
	frontend, err := filepath.Abs("../../../frontend")
	if err != nil {
		t.Fatal(err)
	}
	command := exec.CommandContext(ctx, "node", filepath.Join(frontend, "node_modules/@playwright/test/cli.js"), "test", "--config", "tests/browser/playwright.config.mts")
	command.Dir = frontend
	command.Env = append(os.Environ(), "TEST_API_URL="+server.URL, "TEST_PROJECT_ID="+testutil.ID(created.Project.ID))
	output, err := command.CombinedOutput()
	t.Log(string(output))
	if err != nil {
		t.Fatalf("browser integration failed: %v", err)
	}
	// The browser commits one full save and one confirmed scoped operation.
	var revision, count int
	if err := pool.QueryRow(ctx, `SELECT d.revision,(SELECT count(*) FROM document_versions v WHERE v.document_id=d.id)
		FROM documents d WHERE project_id=$1`, created.Project.ID).Scan(&revision, &count); err != nil || revision != 4 || count != 4 {
		t.Fatalf("browser save persistence: revision=%d snapshots=%d err=%v", revision, count, err)
	}
}
