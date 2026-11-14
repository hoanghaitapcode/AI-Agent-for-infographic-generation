package planning

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// loopbackFetcher builds the production fetcher with the two seams a fixture
// server needs: loopback addresses and ephemeral ports. Both substitutions
// live on unexported fields set only from this package's tests — production
// code constructs the fetcher through newPublicHTTPFetcher, which pins the
// strict predicates, and no flag or environment variable reaches them.
func loopbackFetcher(resolve resolveFunc) *publicHTTPFetcher {
	dialer := &net.Dialer{Timeout: 2 * time.Second, KeepAlive: -1}
	return &publicHTTPFetcher{
		resolve:       resolve,
		allowIP:       func(ip net.IP) bool { return ip.IsLoopback() || isPublicUnicastIP(ip) },
		allowPort:     func(string, string) bool { return true },
		dial:          dialer.DialContext,
		headerTimeout: 2 * time.Second,
		chainBudget:   5 * time.Second,
	}
}

func literalResolver() resolveFunc {
	return func(_ context.Context, host string) ([]net.IP, error) {
		if ip := net.ParseIP(host); ip != nil {
			return []net.IP{ip}, nil
		}
		return nil, errors.New("nxdomain")
	}
}

const fixtureArticle = `<!doctype html><html><head><title>Trang tin</title></head><body>
<nav><a href="/a">Trang chủ</a><a href="/b">Liên hệ</a></nav>
<div class="cookie-banner">Chúng tôi dùng cookie.</div>
<article><h1>Thu gom rác tái chế</h1>
<p>Ngày 15/01/2025, phường ghi nhận 120 hộ tham gia chương trình phân loại rác tại nguồn.</p>
<p>Khối lượng ghi nhận đạt 12.400 kg, tăng 18% so với cùng kỳ năm trước.</p>
</article>
<footer>Bản quyền 2026</footer>
<script>window.track()</script>
</body></html>`

func TestFetchDownloadsHTMLWithFixedHeaders(t *testing.T) {
	var gotHeaders http.Header
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHeaders = r.Header.Clone()
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(fixtureArticle))
	}))
	defer server.Close()

	page, err := loopbackFetcher(literalResolver()).Fetch(t.Context(), server.URL+"/article#section-2")
	if err != nil {
		t.Fatalf("fetch failed: %v", err)
	}
	if !bytes.Contains(page.HTML, []byte("12.400 kg")) {
		t.Fatal("decoded HTML is missing the article")
	}
	if strings.Contains(page.FinalURL, "#") {
		t.Errorf("final URL kept the fragment: %s", page.FinalURL)
	}
	if page.FetchedAt.IsZero() {
		t.Error("fetchedAt must be recorded")
	}
	if got := gotHeaders.Get("User-Agent"); got != userAgent {
		t.Errorf("User-Agent = %q, want %q", got, userAgent)
	}
	if !strings.Contains(gotHeaders.Get("Accept"), "text/html") {
		t.Errorf("Accept = %q", gotHeaders.Get("Accept"))
	}
	for _, forbidden := range []string{"Cookie", "Authorization", "Referer", "X-Forwarded-For"} {
		if value := gotHeaders.Get(forbidden); value != "" {
			t.Errorf("%s must never be sent, got %q", forbidden, value)
		}
	}
}

func TestFetchFollowsValidatedRedirectsAndStripsFragments(t *testing.T) {
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		switch r.URL.Path {
		case "/one":
			http.Redirect(w, r, "/two#frag", http.StatusFound)
		case "/two":
			http.Redirect(w, r, "/final", http.StatusMovedPermanently)
		default:
			w.Header().Set("Content-Type", "text/html")
			w.Write([]byte(fixtureArticle))
		}
	}))
	defer server.Close()

	page, err := loopbackFetcher(literalResolver()).Fetch(t.Context(), server.URL+"/one")
	if err != nil {
		t.Fatalf("fetch failed: %v", err)
	}
	if hits.Load() != 3 {
		t.Errorf("expected 3 requests along the chain, got %d", hits.Load())
	}
	if !strings.HasSuffix(page.FinalURL, "/final") || strings.Contains(page.FinalURL, "#") {
		t.Errorf("final URL = %q", page.FinalURL)
	}
}

// T06: a chain of four redirects stops at the hop limit; the fourth redirect
// is never followed.
func TestFetchStopsRedirectChainAtLimit(t *testing.T) {
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		http.Redirect(w, r, "/hop", http.StatusFound)
	}))
	defer server.Close()

	_, err := loopbackFetcher(literalResolver()).Fetch(t.Context(), server.URL+"/hop")
	var problem *urlProblem
	if !errors.As(err, &problem) || problem.Code != "url_blocked" || problem.Retryable {
		t.Fatalf("expected non-retryable url_blocked, got %v", err)
	}
	if hits.Load() != maxRedirects+1 {
		t.Errorf("expected %d requests (initial + %d follows), got %d", maxRedirects+1, maxRedirects, hits.Load())
	}
}

// T06: a redirect towards a private address is stopped after resolution —
// the forbidden target is never dialed.
func TestFetchRefusesRedirectToPrivateAddress(t *testing.T) {
	answers := map[string]string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://internal.test/secret", http.StatusFound)
	}))
	defer server.Close()
	loopback := strings.TrimPrefix(strings.TrimPrefix(server.URL, "http://"), "/")
	host, port, _ := net.SplitHostPort(loopback)
	answers[host] = host
	answers["internal.test"] = "10.0.0.5"
	_ = port
	record := &dialRecord{}
	fetcher := loopbackFetcher(fixtureResolver(answers))
	realDial := (&net.Dialer{Timeout: 2 * time.Second, KeepAlive: -1}).DialContext
	fetcher.dial = func(ctx context.Context, network, addr string) (net.Conn, error) {
		if strings.HasPrefix(addr, "10.0.0.5") {
			t.Errorf("dialed the forbidden target %s", addr)
			return nil, errors.New("forbidden target")
		}
		record.addrs = append(record.addrs, addr)
		return realDial(ctx, network, addr)
	}
	_, err := fetcher.Fetch(t.Context(), server.URL+"/start")
	var problem *urlProblem
	if !errors.As(err, &problem) || problem.Code != "url_blocked" {
		t.Fatalf("expected url_blocked, got %v", err)
	}
	for _, addr := range record.addrs {
		if strings.HasPrefix(addr, "10.0.0.5") {
			t.Fatalf("forbidden address dialed: %v", record.addrs)
		}
	}
}

// T07: bodies beyond the wire cap fail without storing anything partial.
func TestFetchRejectsOversizedWireBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Write(bytes.Repeat([]byte("a"), maxWireBytes+1024))
	}))
	defer server.Close()

	_, err := loopbackFetcher(literalResolver()).Fetch(t.Context(), server.URL+"/big")
	var problem *urlProblem
	if !errors.As(err, &problem) || problem.Code != "source_too_large" || problem.Retryable {
		t.Fatalf("expected non-retryable source_too_large, got %v", err)
	}
}

// T07: a small wire body that inflates past the decompressed cap is refused.
func TestFetchRejectsGzipBomb(t *testing.T) {
	var compressed bytes.Buffer
	writer := gzip.NewWriter(&compressed)
	writer.Write(bytes.Repeat([]byte("x"), 8<<20)) //nolint:errcheck // write cannot fail for bytes.Buffer
	writer.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Header().Set("Content-Encoding", "gzip")
		w.Write(compressed.Bytes())
	}))
	defer server.Close()

	_, err := loopbackFetcher(literalResolver()).Fetch(t.Context(), server.URL+"/bomb")
	var problem *urlProblem
	if !errors.As(err, &problem) || problem.Code != "source_too_large" || problem.Retryable {
		t.Fatalf("expected non-retryable source_too_large, got %v", err)
	}
}

// T08/T09: status and content-type mapping with the retryable flags from the
// contract.
func TestFetchStatusAndContentTypeMapping(t *testing.T) {
	cases := []struct {
		name      string
		handler   http.HandlerFunc
		code      string
		retryable bool
	}{
		{"pdf", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/pdf")
			w.Write([]byte("%PDF-1.7"))
		}, "unsupported_content", false},
		{"plain text", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/plain")
			w.Write([]byte(strings.Repeat("x", 200)))
		}, "unsupported_content", false},
		{"login", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusForbidden)
		}, "article_not_extractable", false},
		{"unauthorized", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
		}, "article_not_extractable", false},
		{"missing", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNotFound)
		}, "article_not_extractable", false},
		{"rate limited", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusTooManyRequests)
		}, "upstream_unavailable", true},
		{"server error", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusServiceUnavailable)
		}, "upstream_unavailable", true},
		{"unsupported encoding", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			w.Header().Set("Content-Encoding", "br")
			w.Write([]byte("x"))
		}, "unsupported_content", false},
		{"bad charset", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", `text/html; charset="klingon"`)
			w.Write([]byte("x"))
		}, "unsupported_content", false},
		{"binary without charset", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			w.Write([]byte{0xff, 0xfe, 0x00, 0x01, 0x02})
		}, "unsupported_content", false},
	}
	for _, item := range cases {
		t.Run(item.name, func(t *testing.T) {
			server := httptest.NewServer(item.handler)
			defer server.Close()
			_, err := loopbackFetcher(literalResolver()).Fetch(t.Context(), server.URL+"/page")
			var problem *urlProblem
			if !errors.As(err, &problem) || problem.Code != item.code || problem.Retryable != item.retryable {
				t.Fatalf("got %v, want %s retryable=%v", err, item.code, item.retryable)
			}
		})
	}
}

// Declared single-byte charsets decode; the result must be valid UTF-8 text.
func TestFetchDecodesDeclaredCharset(t *testing.T) {
	latin := []byte("Ti\xeau \x02 \x01 ch\xfas t\xednh") // "Tiêu đề" in windows-1252-ish bytes
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=iso-8859-1")
		w.Write(latin)
	}))
	defer server.Close()
	page, err := loopbackFetcher(literalResolver()).Fetch(t.Context(), server.URL+"/latin")
	if err != nil {
		t.Fatalf("fetch failed: %v", err)
	}
	if !strings.Contains(string(page.HTML), "Tiêu") {
		t.Fatalf("charset was not decoded: %q", page.HTML)
	}
}

// T09: slow headers fail inside the header budget with a retryable timeout.
func TestFetchHeaderTimeout(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer func() {
		close(release)
		server.Close()
	}()
	fetcher := loopbackFetcher(literalResolver())
	fetcher.headerTimeout = 100 * time.Millisecond
	start := time.Now()
	_, err := fetcher.Fetch(t.Context(), server.URL+"/slow")
	var problem *urlProblem
	if !errors.As(err, &problem) || problem.Code != "upstream_timeout" || !problem.Retryable {
		t.Fatalf("expected retryable upstream_timeout, got %v", err)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("header timeout took %s", elapsed)
	}
}

// The whole chain honors its budget even when the body trickles.
func TestFetchChainBudget(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte("partial")) //nolint:errcheck // headers flush
		if flusher, ok := w.(http.Flusher); ok {
			flusher.Flush()
		}
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer func() {
		close(release)
		server.Close()
	}()
	fetcher := loopbackFetcher(literalResolver())
	fetcher.chainBudget = 200 * time.Millisecond
	_, err := fetcher.Fetch(t.Context(), server.URL+"/trickle")
	var problem *urlProblem
	if !errors.As(err, &problem) || problem.Code != "upstream_timeout" {
		t.Fatalf("expected upstream_timeout, got %v", err)
	}
}
