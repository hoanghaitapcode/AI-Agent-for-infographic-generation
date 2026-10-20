package versions

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/editing"
)

func TestDocumentScopesBindReadsAndRestoreWrites(t *testing.T) {
	id := pgtype.UUID{Bytes: [16]byte{1}, Valid: true}
	repo := NewRepository(nil)
	saver := editing.NewService(nil)
	restore := NewRestoreService(repo, saver)
	scoped := restore.ForDocument(id)
	if scoped.scopeErr != nil || scoped.getter.(*Repository).document != id || scoped.saver == saver || restore.getter != repo || repo.scoped {
		t.Fatal("restore failed to independently scope both dependencies")
	}
	invalid := repo.ForDocument(pgtype.UUID{})
	if !invalid.scoped || invalid.document.Valid {
		t.Fatal("invalid explicit scope fell back to legacy")
	}
	// Unsupported dependencies must fail before touching any legacy document.
	unsupported := NewRestoreService(nil, nil).ForDocument(id)
	if _, err := unsupported.Restore(context.Background(), id, id, 1, 1); err == nil {
		t.Fatal("unsupported scoping did not fail closed")
	}
}

func TestArtifactVersionRoutesRejectMalformedIDsBeforeAccess(t *testing.T) {
	router := chi.NewRouter()
	NewHandler(NewRepository(nil), NewRestoreService(nil, nil)).Routes(router)
	for _, test := range []struct{ method, suffix string }{
		{"GET", "/versions"}, {"GET", "/versions/1"}, {"POST", "/restore"},
	} {
		t.Run(test.method+test.suffix, func(t *testing.T) {
			request := httptest.NewRequest(test.method, "/projects/11111111-1111-1111-1111-111111111111/artifacts/invalid"+test.suffix, nil)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != 400 {
				t.Fatalf("status=%d body=%s", response.Code, response.Body)
			}
		})
	}
}
