// Command mcp-smoke checks an InfoCraft MCP deployment with test accounts.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	infomcp "infocraft.local/api/internal/mcp"
)

type options struct {
	api, web, job, createKey string
	owner, other, expired    string
}

type jobResult struct {
	JobID         string `json:"jobId"`
	ArtifactID    string `json:"artifactId"`
	ProjectID     string `json:"projectId"`
	EditorURL     string `json:"editorUrl"`
	Status        string `json:"status"`
	AssetPath     string `json:"assetPath"`
	ResultAssetID string `json:"resultAssetId"`
	VersionID     string `json:"versionId"`
}

func main() {
	var opts options
	flag.StringVar(&opts.api, "api", "", "API origin, without /api/mcp")
	flag.StringVar(&opts.web, "web", "", "expected editor origin when using -create-key")
	flag.StringVar(&opts.job, "job", "", "existing test job UUID, checked without creating a design")
	flag.StringVar(&opts.createKey, "create-key", "", "stable key for one sample design on a free fixture server")
	timeout := flag.Duration("timeout", 4*time.Minute, "total verification deadline")
	flag.Parse()
	opts.owner = os.Getenv("INFOCRAFT_SMOKE_OWNER_TOKEN")
	opts.other = os.Getenv("INFOCRAFT_SMOKE_OTHER_TOKEN")
	opts.expired = os.Getenv("INFOCRAFT_SMOKE_EXPIRED_TOKEN")
	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()
	if err := run(ctx, opts, os.Stdout, time.Second); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, opts options, out io.Writer, poll time.Duration) error {
	api, ok := origin(opts.api)
	if !ok {
		return errors.New("-api must be an HTTPS origin or a local HTTP loopback origin")
	}
	if opts.owner == "" || opts.other == "" || opts.expired == "" ||
		opts.owner == opts.other || opts.owner == opts.expired || opts.other == opts.expired {
		return errors.New("configure distinct owner, second-account and expired tokens via INFOCRAFT_SMOKE_*_TOKEN")
	}
	web, webOK := origin(opts.web)
	if opts.createKey != "" && (!webOK || opts.job != "" || len(opts.createKey) > 200 || opts.createKey != strings.TrimSpace(opts.createKey)) {
		return errors.New("-create-key requires -web, a key of up to 200 bytes without surrounding whitespace, and no -job")
	}
	if opts.job != "" && !uuid(opts.job) {
		return errors.New("-job must be a UUID")
	}
	endpoint := api + infomcp.Path
	if err := checkGET(ctx, client(opts.expired), endpoint, http.StatusUnauthorized, false); err != nil {
		return fmt.Errorf("expired bearer: %w", err)
	}
	owner, err := connect(ctx, endpoint, opts.owner)
	if err != nil {
		return errors.New("owner cannot initialize the MCP session")
	}
	defer owner.Close()
	other, err := connect(ctx, endpoint, opts.other)
	if err != nil {
		return errors.New("second account cannot initialize the MCP session")
	}
	defer other.Close()
	tools, err := owner.ListTools(ctx, nil)
	if err != nil {
		return errors.New("cannot list MCP tools")
	}
	var names []string
	var description string
	for _, tool := range tools.Tools {
		names = append(names, tool.Name)
		if tool.Name == "create_infographic" {
			description = tool.Description
		}
	}
	for _, name := range []string{"create_infographic", "get_infographic_job", "generate_infographic"} {
		if !slices.Contains(names, name) {
			return fmt.Errorf("missing MCP tool %s", name)
		}
	}
	fmt.Fprintln(out, "PASS tool discovery, second account authentication and expired bearer rejection")
	job := opts.job
	if opts.createKey != "" {
		job, err = createSample(ctx, owner, opts.createKey, description, web, out)
		if err != nil {
			return err
		}
	}
	if job == "" {
		return nil
	}
	args := map[string]any{"jobId": job}
	denied, err := other.CallTool(ctx, &sdk.CallToolParams{Name: "get_infographic_job", Arguments: args})
	if err != nil || !denied.IsError || !slices.ContainsFunc(denied.Content, func(item sdk.Content) bool {
		message, ok := item.(*sdk.TextContent)
		return ok && strings.Contains(message.Text, "not_found:")
	}) {
		return errors.New("second account did not receive not_found for the owner's job")
	}
	return pollJob(ctx, owner, opts, job, api, out, poll)
}

func createSample(ctx context.Context, owner *sdk.ClientSession, key, description, web string, out io.Writer) (string, error) {
	if !strings.Contains(description, "No paid image provider is called.") || strings.Contains(description, "Layout planning uses Gemini") {
		return "", errors.New("sample creation requires the mock image provider with Gemini planning disabled; use -job for a live job")
	}
	args := map[string]any{"title": "MCP staging smoke", "content": []string{"Read 15 minutes", "Write 1 note"}, "layout": "stacked", "idempotencyKey": key}
	first, err := call(ctx, owner, "create_infographic", args)
	if err != nil {
		return "", err
	}
	if !uuid(first.JobID) || !uuid(first.ProjectID) || !uuid(first.ArtifactID) ||
		first.EditorURL != web+"/projects/"+first.ProjectID+"/artifacts/"+first.ArtifactID+"?mode=layers" {
		return "", errors.New("create_infographic returned unexpected identifiers or an editor URL on the wrong origin")
	}
	replay, err := call(ctx, owner, "create_infographic", args)
	if err != nil || replay.JobID != first.JobID || replay.ProjectID != first.ProjectID ||
		replay.ArtifactID != first.ArtifactID || replay.EditorURL != first.EditorURL {
		return "", errors.New("replaying the same sample changed its project, artifact, job or editor URL")
	}
	job := first.JobID
	fmt.Fprintln(out, "PASS editor URL and replay")
	fmt.Fprintln(out, first.EditorURL)
	fmt.Fprintln(out, "Job", job)
	return job, nil
}

func pollJob(ctx context.Context, owner *sdk.ClientSession, opts options, job, api string, out io.Writer, poll time.Duration) error {
	args := map[string]any{"jobId": job}
	for {
		result, err := call(ctx, owner, "get_infographic_job", args)
		if err != nil {
			return err
		}
		if result.JobID != job {
			return errors.New("status response returned a different job")
		}
		switch result.Status {
		case "succeeded":
			if !uuid(result.VersionID) || !uuid(result.ResultAssetID) || result.AssetPath != infomcp.AssetPrefix+result.ResultAssetID {
				return errors.New("successful job has an invalid image version or download path")
			}
			if err := checkGET(ctx, client(opts.owner), api+result.AssetPath, http.StatusOK, true); err != nil {
				return fmt.Errorf("owner image download: %w", err)
			}
			if err := checkGET(ctx, client(opts.other), api+result.AssetPath, http.StatusNotFound, false); err != nil {
				return fmt.Errorf("second account image download: %w", err)
			}
			fmt.Fprintln(out, "PASS worker result, image version, storage download and account isolation")
			return nil
		case "queued", "running":
			select {
			case <-ctx.Done():
				return errors.New("timed out waiting for the image job")
			case <-time.After(poll):
			}
		default:
			return errors.New("image job did not reach a downloadable result")
		}
	}
}

func origin(value string) (string, bool) {
	u, err := url.Parse(value)
	if err != nil || u.Hostname() == "" || u.User != nil || u.ForceQuery || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return "", false
	}
	host := u.Hostname()
	if u.Scheme != "https" && !(u.Scheme == "http" && (host == "localhost" || net.ParseIP(host).IsLoopback())) {
		return "", false
	}
	return u.Scheme + "://" + u.Host, true
}

func uuid(value string) bool {
	var id pgtype.UUID
	return value != "" && id.Scan(value) == nil && id.Valid
}

type bearerTransport string

func (token bearerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	copy := req.Clone(req.Context())
	copy.Header.Set("Authorization", "Bearer "+string(token))
	return http.DefaultTransport.RoundTrip(copy)
}

func client(token string) *http.Client {
	return &http.Client{Transport: bearerTransport(token), CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
}

func connect(ctx context.Context, endpoint, token string) (*sdk.ClientSession, error) {
	return sdk.NewClient(&sdk.Implementation{Name: "infocraft-staging-smoke", Version: "1"}, nil).Connect(ctx, &sdk.StreamableClientTransport{
		Endpoint: endpoint, HTTPClient: client(token), DisableStandaloneSSE: true, MaxRetries: -1,
	}, nil)
}

func call(ctx context.Context, session *sdk.ClientSession, name string, args map[string]any) (jobResult, error) {
	var result jobResult
	reply, err := session.CallTool(ctx, &sdk.CallToolParams{Name: name, Arguments: args})
	if err != nil || reply.IsError {
		return result, fmt.Errorf("%s failed", name)
	}
	payload, err := json.Marshal(reply.StructuredContent)
	if err != nil || json.Unmarshal(payload, &result) != nil {
		return result, fmt.Errorf("%s returned invalid structured content", name)
	}
	return result, nil
}

func checkGET(ctx context.Context, client *http.Client, target string, expected int, image bool) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return errors.New("cannot construct GET request")
	}
	res, err := client.Do(req)
	if err != nil {
		return errors.New("GET request failed")
	}
	defer res.Body.Close()
	if res.StatusCode != expected {
		return fmt.Errorf("HTTP %d, expected %d", res.StatusCode, expected)
	}
	if image {
		if !strings.HasPrefix(res.Header.Get("Content-Type"), "image/") {
			return errors.New("response is not an image")
		}
		if n, err := io.Copy(io.Discard, res.Body); err != nil || n == 0 {
			return errors.New("image download is empty or interrupted")
		}
	}
	return nil
}
