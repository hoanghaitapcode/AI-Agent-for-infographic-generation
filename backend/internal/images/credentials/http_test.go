package credentials

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/platform/identity"
)

const credentialsPath = "/api/v1/me/image-credentials"

var accountA = pgtype.UUID{Bytes: [16]byte{0x01}, Valid: true}
var accountB = pgtype.UUID{Bytes: [16]byte{0x02}, Valid: true}

func credentialsRouter(vault *Vault) http.Handler {
	r := chi.NewRouter()
	r.Route("/api/v1", NewHandler(vault).Routes)
	return r
}

func credentialRequest(t *testing.T, app http.Handler, method, path, contentType, body string, account pgtype.UUID, want int) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if account.Valid {
		req = req.WithContext(identity.WithUserID(req.Context(), account))
	}
	resp := httptest.NewRecorder()
	app.ServeHTTP(resp, req)
	if resp.Code != want {
		t.Fatalf("%s: got status %d, want %d", method, resp.Code, want)
	}
	if resp.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("%s: missing no-store", method)
	}
	if bytes.Contains(resp.Body.Bytes(), []byte(secret)) {
		t.Fatalf("%s: leaked provider key", method)
	}
	return resp
}

func TestCredentialRoutesCreateListRevokeAndRestrictOwner(t *testing.T) {
	v, store := fixture(t)
	app := credentialsRouter(v)
	credentialRequest(t, app, http.MethodGet, credentialsPath, "", "", pgtype.UUID{}, http.StatusUnauthorized)
	credentialRequest(t, app, http.MethodPost, credentialsPath, "application/json", validCredentialJSON(), pgtype.UUID{}, http.StatusUnauthorized)
	resp := credentialRequest(t, app, http.MethodPost, credentialsPath, "application/json; charset=utf-8", validCredentialJSON(), accountA, http.StatusCreated)
	var created struct{ Credential Metadata }
	if err := json.Unmarshal(resp.Body.Bytes(), &created); err != nil || created.Credential.ID == "" || created.Credential.Provider != ProviderOpenAI || created.Credential.Label != "Main" {
		t.Fatalf("unexpected credential metadata: %v", err)
	}
	if len(store.records) != 1 || bytes.Contains(resp.Body.Bytes(), []byte(accountA.String())) {
		t.Fatal("unexpected persistence or owner disclosure")
	}
	resp = credentialRequest(t, app, http.MethodGet, credentialsPath, "", "", accountA, http.StatusOK)
	if !bytes.Contains(resp.Body.Bytes(), []byte(`"status":"active"`)) {
		t.Fatal("active status missing")
	}
	resp = credentialRequest(t, app, http.MethodGet, credentialsPath, "", "", accountB, http.StatusOK)
	if strings.TrimSpace(resp.Body.String()) != `{"credentials":[]}` {
		t.Fatal("unexpected cross-account list result")
	}
	path := credentialsPath + "/" + created.Credential.ID
	credentialRequest(t, app, http.MethodDelete, path, "", "", accountB, http.StatusNotFound)
	credentialRequest(t, app, http.MethodDelete, path, "", "", accountA, http.StatusNoContent)
	resp = credentialRequest(t, app, http.MethodDelete, path, "", "", accountA, http.StatusNoContent)
	if resp.Body.Len() != 0 {
		t.Fatal("delete returned a body")
	}
	resp = credentialRequest(t, app, http.MethodGet, credentialsPath, "", "", accountA, http.StatusOK)
	if !bytes.Contains(resp.Body.Bytes(), []byte(`"status":"revoked"`)) {
		t.Fatal("revoked status missing")
	}
}

func TestCredentialRoutesSanitizeErrors(t *testing.T) {
	v, store := fixture(t)
	app := credentialsRouter(v)
	credentialRequest(t, app, http.MethodPost, credentialsPath, "text/"+secret, validCredentialJSON(), accountA, http.StatusUnsupportedMediaType)
	for _, body := range []string{
		`{"provider":"openai","label":"Main","apiKey":"` + secret + `","ownerId":"ignored"}`,
		`{"provider":"openai","` + secret + `":true}`,
		validCredentialJSON() + " {}",
	} {
		credentialRequest(t, app, http.MethodPost, credentialsPath, "application/json", body, accountA, http.StatusBadRequest)
	}
	credentialRequest(t, app, http.MethodPost, credentialsPath, "application/json", "{"+strings.Repeat(" ", 1<<20)+"}", accountA, http.StatusRequestEntityTooLarge)
	credentialRequest(t, app, http.MethodDelete, credentialsPath+"/"+secret, "", "", accountA, http.StatusBadRequest)
	store.fail = errors.New("store error includes fake token: " + secret)
	credentialRequest(t, app, http.MethodPost, credentialsPath, "application/json", validCredentialJSON(), accountA, http.StatusServiceUnavailable)
	credentialRequest(t, app, http.MethodGet, credentialsPath, "", "", accountA, http.StatusServiceUnavailable)
	credentialRequest(t, credentialsRouter(nil), http.MethodGet, credentialsPath, "", "", accountA, http.StatusServiceUnavailable)
}

func validCredentialJSON() string {
	return `{"provider":"openai","label":"Main","apiKey":"` + secret + `"}`
}
