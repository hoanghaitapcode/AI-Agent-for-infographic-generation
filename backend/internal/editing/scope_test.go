package editing

import (
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func TestDocumentScopesAreIndependent(t *testing.T) {
	base := NewService(nil)
	id := pgtype.UUID{Bytes: [16]byte{1}, Valid: true}
	scoped := base.ForDocument(id)
	other := scoped.ForDocument(pgtype.UUID{})
	if base.scoped || base.document.Valid || !scoped.scoped || scoped.document != id || !other.scoped || other.document.Valid {
		t.Fatal("document scopes mutated shared state or an invalid explicit ID fell back to legacy")
	}
}

func TestArtifactRoutesRejectMalformedIDsBeforeAccess(t *testing.T) {
	router := chi.NewRouter()
	NewHandler(NewService(nil)).Routes(router)
	for _, test := range []struct{ method, suffix string }{
		{"GET", "/document"}, {"PUT", "/document"},
		{"POST", "/edit-operations"}, {"POST", "/edit-proposals"},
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
