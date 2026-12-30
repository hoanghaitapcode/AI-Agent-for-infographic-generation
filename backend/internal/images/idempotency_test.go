package images_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"infocraft.local/api/internal/images"
	"infocraft.local/api/internal/images/mock"
)

func TestImageIdempotencyKeys(t *testing.T) {
	owner := editTestUUID(t, "10000000-0000-0000-0000-000000000001")
	project := editTestUUID(t, testProjUUID)
	const artifact = "30000000-0000-0000-0000-000000000001"
	const path = "/projects/" + testProjUUID + "/artifacts/" + artifact + "/images/"
	for _, operation := range []string{"generate", "edit"} {
		repo := images.NewMemoryRepository()
		repo.SetProjectOwner(project.String(), owner.String())
		repo.SetDocument(project.String(), artifact, nil)
		store := images.NewFileStore(t.TempDir(), "/assets/")
		service := images.NewService(store, mock.NewMockAdapter("../../testdata/placeholder.png"), repo)
		images.NewJobWorker(service, repo, &recordingImageEditor{}, store, images.NewFileStagingStore(t.TempDir()), images.DefaultWorkerConfig())
		router := chi.NewRouter()
		handler := images.NewHandler(service)
		router.Post("/projects/{id}/artifacts/{artifactId}/images/generate", handler.GenerateImageHandler)
		router.Post("/projects/{id}/artifacts/{artifactId}/images/edit", handler.EditImageHandler)
		body := map[string]any{"prompt": "Recolor the image"}
		message := "Invalid idempotencyKey."
		if operation == "edit" {
			body["sourceAssetId"] = editTestUpload(t, service, owner, project, createValidPNG(32, 32))
			message = "Check the prompt, selection and request key."
		} else {
			body["targetId"] = "frame"
		}

		for _, test := range []struct {
			name, key string
			status    int
		}{
			{"missing", "", http.StatusAccepted},
			{"199 bytes", strings.Repeat("a", 199), http.StatusAccepted},
			{"200 bytes", strings.Repeat("đ", 100), http.StatusAccepted},
			{"201 bytes", strings.Repeat("đ", 100) + "a", http.StatusBadRequest},
			{"whitespace only", " \t\u00a0", http.StatusBadRequest},
			{"padded", "  chỉnh sửa\t", http.StatusAccepted},
			{"padding counts", " " + strings.Repeat("a", 199) + " ", http.StatusBadRequest},
		} {
			t.Run(operation+"/"+test.name, func(t *testing.T) {
				if test.key == "" {
					delete(body, "idempotencyKey")
				} else {
					body["idempotencyKey"] = test.key
				}
				response := editTestRequest(t, router, owner, http.MethodPost, path+operation, body, test.status)
				if test.status == http.StatusBadRequest {
					if !strings.Contains(response.Body.String(), "invalid_request") || !strings.Contains(response.Body.String(), message) {
						t.Fatal(response.Body.String())
					}
					return
				}
				var job images.Job
				if err := json.Unmarshal(response.Body.Bytes(), &job); err != nil {
					t.Fatal(err)
				}
				if test.key == "" {
					editTestUUID(t, job.IdempotencyKey)
				} else if job.IdempotencyKey != strings.TrimSpace(test.key) {
					t.Fatalf("unexpected reserved key %q", job.IdempotencyKey)
				}
			})
		}
	}
}

func TestGenerateImageRejectsInvalidKeyWithoutHTTP(t *testing.T) {
	service := images.NewService(nil, nil, nil)
	for _, key := range []string{" \t", " " + strings.Repeat("a", 199) + " "} {
		_, err := service.GenerateImage(t.Context(), "", testProjUUID, "frame", 0, "Recolor", key)
		if !errors.Is(err, images.ErrInvalidIdempotencyKey) {
			t.Fatalf("direct generate returned %v", err)
		}
	}
}
