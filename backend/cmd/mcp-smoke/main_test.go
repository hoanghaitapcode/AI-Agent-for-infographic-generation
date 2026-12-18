package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	infomcp "infocraft.local/api/internal/mcp"
)

func TestSmokeChecksReplayAndAccountIsolation(t *testing.T) {
	const web = "https://frontend.example.test"
	const project = "01234567-0000-4000-8000-000000000001"
	const artifact = "01234567-0000-4000-8000-000000000002"
	const job = "01234567-0000-4000-8000-000000000003"
	const asset = "01234567-0000-4000-8000-000000000004"
	const version = "01234567-0000-4000-8000-000000000005"
	for _, tc := range []struct {
		name, description, wantError string
		wantCreates                  int32
		existing                     bool
	}{
		{"mock", "No paid image provider is called.", "", 2, false},
		{"paid planner", "No paid image provider is called. Layout planning uses Gemini.", "Gemini planning disabled", 0, false},
		{"existing job on a paid server", "The illustration uses platform billing.", "", 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var creates atomic.Int32
			handler := func(other bool) http.Handler {
				server := sdk.NewServer(&sdk.Implementation{Name: "fixture", Version: "1"}, nil)
				sdk.AddTool(server, &sdk.Tool{Name: "create_infographic", Description: tc.description}, func(_ context.Context, _ *sdk.CallToolRequest, args map[string]any) (*sdk.CallToolResult, map[string]any, error) {
					creates.Add(1)
					if other || args["idempotencyKey"] != "stable-key" {
						return nil, nil, errors.New("unexpected creation")
					}
					return nil, map[string]any{"jobId": job, "projectId": project, "artifactId": artifact, "editorUrl": web + "/projects/" + project + "/artifacts/" + artifact + "?mode=layers"}, nil
				})
				sdk.AddTool(server, &sdk.Tool{Name: "generate_infographic"}, func(context.Context, *sdk.CallToolRequest, map[string]any) (*sdk.CallToolResult, any, error) {
					return nil, nil, errors.New("unexpected generation")
				})
				sdk.AddTool(server, &sdk.Tool{Name: "get_infographic_job"}, func(_ context.Context, _ *sdk.CallToolRequest, args map[string]any) (*sdk.CallToolResult, map[string]any, error) {
					if other || args["jobId"] != job {
						return nil, nil, errors.New("not_found: inaccessible job")
					}
					return nil, map[string]any{"jobId": job, "status": "succeeded", "versionId": version, "resultAssetId": asset, "assetPath": infomcp.AssetPrefix + asset}, nil
				})
				return sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return server }, &sdk.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
			}
			owner, second := handler(false), handler(true)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				bearer := r.Header.Get("Authorization")
				switch {
				case bearer == "Bearer expired":
					w.WriteHeader(http.StatusUnauthorized)
				case r.URL.Path == infomcp.AssetPrefix+asset && bearer == "Bearer owner":
					w.Header().Set("Content-Type", "image/png")
					_, _ = io.WriteString(w, "sample image bytes")
				case r.URL.Path == infomcp.Path && bearer == "Bearer owner":
					owner.ServeHTTP(w, r)
				case r.URL.Path == infomcp.Path && bearer == "Bearer other":
					second.ServeHTTP(w, r)
				default:
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			defer server.Close()
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			var out bytes.Buffer
			opts := options{api: server.URL, web: web, owner: "owner", other: "other", expired: "expired"}
			if tc.existing {
				opts.job = job
			} else {
				opts.createKey = "stable-key"
			}
			err := run(ctx, opts, &out, time.Millisecond)
			if tc.wantError == "" && err != nil || tc.wantError != "" && (err == nil || !strings.Contains(err.Error(), tc.wantError)) {
				t.Fatalf("unexpected smoke outcome: %v", err)
			}
			if creates.Load() != tc.wantCreates {
				t.Fatalf("create count = %d, want %d", creates.Load(), tc.wantCreates)
			}
			if tc.wantError == "" && !strings.Contains(out.String(), "PASS worker result") {
				t.Fatalf("missing final storage verification: %s", out.String())
			}
		})
	}
}
