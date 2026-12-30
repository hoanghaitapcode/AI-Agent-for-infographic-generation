package projects_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/artifacts"
	"infocraft.local/api/internal/billing"
	"infocraft.local/api/internal/billing/testkit"
	"infocraft.local/api/internal/platform/identity"
	"infocraft.local/api/internal/projects"
	"infocraft.local/api/internal/testutil"
)

func TestIntegrationDeletePendingPayment(t *testing.T) {
	pool := testutil.Database(t)
	service, docs := projects.NewService(pool), artifacts.NewService(pool)
	wallet := testkit.Service(pool)
	service.SetBilling(wallet)
	docs.SetBilling(wallet)
	router := chi.NewRouter()
	projects.NewHandler(service).Routes(router)
	artifacts.NewHandler(docs).Routes(router)
	for _, outcome := range []string{"released", "awaiting_cost"} {
		t.Run(outcome, func(t *testing.T) {
			ctx := t.Context()
			owner, other := testutil.Owner(t, pool), testutil.Owner(t, pool)
			testkit.Fund(t, pool, owner, 100)
			created, err := service.Create(ctx, owner, "Paid project")
			if err != nil {
				t.Fatal(err)
			}
			id := created.Project.ID
			target, err := docs.Create(ctx, owner, id, artifacts.Input{})
			if err != nil {
				t.Fatal(err)
			}
			items := []billing.Item{{Prompt: "Sunrise"}}
			q, err := wallet.Quote(ctx, owner.String(), id.String(), "generate", items)
			if err != nil {
				t.Fatal(err)
			}
			approval, err := wallet.Authorize(ctx, owner.String(), "generate", q.QuoteToken, items)
			if err != nil {
				t.Fatal(err)
			}
			approval.Key = "delete-test"
			job := approval.ID
			if err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
				_, err := wallet.Hold(ctx, tx, owner.String(), id.String(), target.Artifact.ID.String(), job, approval, nil)
				return err
			}); err != nil {
				t.Fatal(err)
			}
			remove := func(user pgtype.UUID, path string, status int) {
				t.Helper()
				req := httptest.NewRequestWithContext(identity.WithUserID(ctx, user), http.MethodDelete, path, nil)
				rec := httptest.NewRecorder()
				router.ServeHTTP(rec, req)
				var result struct{ Error struct{ Code string } }
				if rec.Code != status || status == 409 && (json.Unmarshal(rec.Body.Bytes(), &result) != nil || result.Error.Code != "billing_in_progress") {
					t.Fatalf("DELETE %s: expected %d, got %d %s", path, status, rec.Code, rec.Body)
				}
			}
			project := "/projects/" + id.String()
			artifact := project + "/artifacts/" + target.Artifact.ID.String()
			remove(other, project, 404)
			remove(other, artifact, 404)
			remove(owner, project, 409)
			remove(owner, artifact, 409)
			var initial struct{ DocumentID string }
			if err := json.Unmarshal(created.Document, &initial); err != nil {
				t.Fatal(err)
			}
			remove(owner, project+"/artifacts/"+initial.DocumentID, 204)
			if err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
				return wallet.Finish(ctx, tx, job, outcome == "awaiting_cost")
			}); err != nil {
				t.Fatal(err)
			}
			expected := 204
			if outcome == "awaiting_cost" {
				expected = 409
			}
			remove(owner, artifact, expected)
			remove(owner, project, expected)
			if charge, err := wallet.Charge(ctx, job); err != nil || charge == nil || charge.State != outcome {
				t.Fatalf("lost payment history: charge=%+v err=%v", charge, err)
			}
		})
	}
}
