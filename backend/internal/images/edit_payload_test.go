package images

import (
	"encoding/json"
	"reflect"
	"testing"

	"infocraft.local/api/internal/images/imagebilling"
	"infocraft.local/api/internal/platform/dbgen"
)

func TestStoredEditJobs(t *testing.T) {
	// Keep the pre-refactor request_payload samples independent of the current writer.
	const source = "40000000-0000-0000-0000-000000000001"
	for _, tc := range []struct {
		name, provider, payload string
		byok, paid              bool
	}{
		{
			name: "basic", provider: "mock",
			payload: `{"prompt":"Recolor","providerMode":"mock","sourceAssetId":"40000000-0000-0000-0000-000000000001"}`,
		},
		{
			name: "region from parent version", provider: "mock",
			payload: `{"prompt":"Recolor","providerMode":"mock","sourceAssetId":"40000000-0000-0000-0000-000000000001",
				"parentVersionId":"50000000-0000-0000-0000-000000000001",
				"region":{"left":0,"top":0,"right":5000,"bottom":5000,"shape":"freehand",
					"points":[{"x":0,"y":0},{"x":5000,"y":0},{"x":0,"y":5000}]}}`,
		},
		{
			name: "reference for second region", provider: "mock",
			payload: `{"prompt":"Recolor","providerMode":"mock","referenceSourceAssetId":"40000000-0000-0000-0000-000000000001",
				"region":{"left":0,"top":0,"right":4000,"bottom":4000,
					"additional":[{"left":6000,"top":6000,"right":10000,"bottom":10000,"shape":"circle"}],
					"composition":{"mode":"references","assetIds":["40000000-0000-0000-0000-000000000002"],"regionNumbers":[2]}}}`,
		},
		{
			name: "BYOK with layout", provider: "byok_openai", byok: true,
			payload: `{"prompt":"Recolor","providerMode":"real","sourceAssetId":"40000000-0000-0000-0000-000000000001",
				"layoutId":"linear-progression","variantId":"process","imageBillingOwnerId":"10000000-0000-0000-0000-000000000001",
				"imageBilling":{"source":"user","provider":"openai","credentialId":"60000000-0000-0000-0000-000000000001"}}`,
		},
		{
			name: "paid", provider: "gpti2", paid: true,
			payload: `{"prompt":"Recolor","providerMode":"real","sourceAssetId":"40000000-0000-0000-0000-000000000001",
				"creditExecution":{"owner":"10000000-0000-0000-0000-000000000001","compiled":false,
					"prompt":"Recolor\n\nBlend changes naturally into the original image. Match scale, perspective, lighting, shadows and texture unless explicitly changed. Preserve unrelated text and layout."}}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			row := dbgen.Job{
				Kind: "edit_image", Status: "queued", ExecutionPhase: "reserved",
				Provider: tc.provider, RequestPayload: []byte(tc.payload),
			}
			job := mapDBJobToJob(row)
			raw, err := json.Marshal(jobResponse(job))
			if err != nil {
				t.Fatal(err)
			}
			var stored, public map[string]any
			if err := json.Unmarshal(row.RequestPayload, &stored); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(raw, &public); err != nil {
				t.Fatal(err)
			}
			if job.Prompt != stored["prompt"] || public["providerMode"] != stored["providerMode"] {
				t.Error("stored edit prompt or provider mode changed")
			}
			if public["kind"] != "edit_image" || public["sourceAssetId"] != source || public["sourceVersionId"] != stored["parentVersionId"] {
				t.Error("edit response lost its source or parent version")
			}
			if !reflect.DeepEqual(public["region"], stored["region"]) {
				t.Error("edit response changed the stored selection or references")
			}
			for _, field := range []string{
				"targetId", "baseRevision", "referenceSourceAssetId", "parentVersionId", "prompt",
				"imageBilling", "imageBillingOwnerId", "credentialId", "creditExecution", "quoteToken",
			} {
				if _, exposed := public[field]; exposed {
					t.Errorf("unexpected field %s in edit response", field)
				}
			}
			if job.isBYOK() != tc.byok || job.billingInvalid || (job.paid != nil) != tc.paid {
				t.Fatal("stored billing mode changed")
			}
			if tc.byok {
				if job.billingOwnerID != stored["imageBillingOwnerId"] || job.billing.Source != imagebilling.User ||
					job.billing.Provider != imagebilling.OpenAI || job.billing.CredentialID != "60000000-0000-0000-0000-000000000001" {
					t.Error("personal credential binding changed")
				}
				if job.LayoutID != "linear-progression" || job.VariantID != "process" {
					t.Error("layout selection changed")
				}
			}
			if tc.paid {
				approved := stored["creditExecution"].(map[string]any)
				req, err := prepareImageRequest(t.Context(), nil, job)
				if err != nil || job.paid.Owner != approved["owner"] || req.Prompt != approved["prompt"] || req.Compiled != approved["compiled"] {
					t.Fatal("paid edit did not reuse its approved prompt")
				}
			}
		})
	}
}
