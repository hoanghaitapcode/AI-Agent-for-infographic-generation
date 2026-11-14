package planning

import (
	"context"
	"errors"
	"net"
	"net/url"
	"testing"
)

// T03: malformed or non-http addresses are rejected before any network work.
func TestValidateImportURLRejectsBeforeNetwork(t *testing.T) {
	rejected := []string{
		"",
		"file:///etc/passwd",
		"ftp://example.com/file",
		"data:text/html,<h1>x</h1>",
		"gopher://example.com/",
		"http://user:pass@example.com/article",
		"http://example.com:8080/article",
		"https://example.com:8080/article",
		"https://example.com:80/article", // scheme/port mismatch
		"example.com/article",
		"http://",
		"http://exa mple.com/",
		"http://example.com/\nX-Injected: 1",
		"javascript:alert(1)",
	}
	for _, raw := range rejected {
		_, err := validateImportURL(raw)
		if err == nil {
			t.Errorf("expected rejection for %q", raw)
			continue
		}
		var problem *requestError
		if !errors.As(err, &problem) || problem.Code != "invalid_request" {
			t.Errorf("expected invalid_request for %q, got %v", raw, err)
		}
	}
	accepted := map[string]string{
		"http://example.com/article":        "http://example.com/article",
		"https://example.com/article#top":   "https://example.com/article", // fragment stripped
		"https://example.com:443/article":   "https://example.com:443/article",
		"http://example.com:80/article":    "http://example.com:80/article",
		"https://example.com/a?next=1#frag": "https://example.com/a?next=1",
	}
	for raw, want := range accepted {
		got, err := validateImportURL(raw)
		if err != nil {
			t.Errorf("expected acceptance for %q, got %v", raw, err)
			continue
		}
		if got != want {
			t.Errorf("%q normalized to %q, want %q", raw, got, want)
		}
	}
}

// T04: the address policy rejects loopback, private, link-local, multicast,
// unspecified, reserved and IPv4-mapped-IPv6 addresses carrying blocked
// content — including the cloud metadata range.
func TestPublicAddressPolicy(t *testing.T) {
	blocked := []string{
		"127.0.0.1", "::1", "10.0.0.5", "172.16.9.9", "192.168.1.1",
		"169.254.169.254", "fe80::1", "0.0.0.0", "::", "224.0.0.1", "ff02::1",
		"240.0.0.1", "255.255.255.255", "100.64.0.1", "192.0.2.7", "198.51.100.9",
		"203.0.113.9", "198.18.0.1", "::ffff:10.0.0.1", "::ffff:127.0.0.1",
		"::ffff:169.254.169.254", "fd00::1", "64:ff9b::7f00:1", "2001:db8::1",
	}
	for _, raw := range blocked {
		ip := net.ParseIP(raw)
		if ip == nil {
			t.Fatalf("bad fixture %q", raw)
		}
		if isPublicUnicastIP(ip) {
			t.Errorf("%s must be blocked", raw)
		}
	}
	allowed := []string{"93.184.216.34", "8.8.8.8", "2606:4700:4700::1111"}
	for _, raw := range allowed {
		if !isPublicUnicastIP(net.ParseIP(raw)) {
			t.Errorf("%s must be allowed", raw)
		}
	}
}

type dialRecord struct {
	addrs []string
}

func (r *dialRecord) spy(_ context.Context, _, addr string) (net.Conn, error) {
	r.addrs = append(r.addrs, addr)
	return nil, errors.New("dial disabled in test")
}

func policyFetcher(resolve resolveFunc, record *dialRecord) *publicHTTPFetcher {
	return &publicHTTPFetcher{
		resolve:       resolve,
		allowIP:       isPublicUnicastIP, // production policy: no loopback exemption
		allowPort:     standardPortOnly,
		dial:          record.spy,
		headerTimeout: urlHeaderTimeout,
		chainBudget:   urlChainBudget,
	}
}

func fixtureResolver(answers map[string]string) resolveFunc {
	return func(_ context.Context, host string) ([]net.IP, error) {
		if answer, ok := answers[host]; ok {
			ip := net.ParseIP(answer)
			if ip == nil {
				return nil, errors.New("bad fixture answer")
			}
			return []net.IP{ip}, nil
		}
		if literal := net.ParseIP(host); literal != nil {
			return []net.IP{literal}, nil
		}
		return nil, errors.New("nxdomain")
	}
}

// T04: blocked answers fail at resolution — the dialer is never invoked.
func TestFetchBlocksNonPublicAddressesWithoutDialing(t *testing.T) {
	targets := []string{
		"http://127.0.0.1/article",
		"http://10.0.0.5/article",
		"http://169.254.169.254/latest/meta-data",
		"http://[::1]/article",
		"http://[::ffff:10.0.0.1]/article",
		"http://localhost/article",
	}
	for _, target := range targets {
		record := &dialRecord{}
		fetcher := policyFetcher(fixtureResolver(map[string]string{"localhost": "127.0.0.1"}), record)
		_, err := fetcher.Fetch(t.Context(), target)
		var problem *urlProblem
		if !errors.As(err, &problem) || problem.Code != "url_blocked" || problem.Retryable {
			t.Errorf("%s: expected non-retryable url_blocked, got %v", target, err)
		}
		if len(record.addrs) != 0 {
			t.Errorf("%s: dialer was called: %v", target, record.addrs)
		}
	}
}

// T05: a mixed public/private DNS answer is rejected as a whole.
func TestFetchRejectsMixedDNSAnswers(t *testing.T) {
	record := &dialRecord{}
	fetcher := &publicHTTPFetcher{
		resolve: func(context.Context, string) ([]net.IP, error) {
			return []net.IP{net.ParseIP("93.184.216.34"), net.ParseIP("10.0.0.5")}, nil
		},
		allowIP:       isPublicUnicastIP,
		allowPort:     standardPortOnly,
		dial:          record.spy,
		headerTimeout: urlHeaderTimeout,
		chainBudget:   urlChainBudget,
	}
	_, err := fetcher.Fetch(t.Context(), "http://mixed.test/article")
	var problem *urlProblem
	if !errors.As(err, &problem) || problem.Code != "url_blocked" {
		t.Fatalf("expected url_blocked for mixed answers, got %v", err)
	}
	if len(record.addrs) != 0 {
		t.Fatalf("dialer was called: %v", record.addrs)
	}
}

// T05 pinning: with a valid answer the socket is opened to the exact IP that
// passed validation, never to the hostname.
func TestFetchDialsTheValidatedIP(t *testing.T) {
	record := &dialRecord{}
	fetcher := policyFetcher(fixtureResolver(map[string]string{"pinned.test": "93.184.216.34"}), record)
	_, err := fetcher.Fetch(t.Context(), "http://pinned.test:80/article")
	var problem *urlProblem
	if !errors.As(err, &problem) || problem.Code != "upstream_unavailable" {
		t.Fatalf("expected upstream_unavailable from the disabled dialer, got %v", err)
	}
	if len(record.addrs) != 1 || record.addrs[0] != "93.184.216.34:80" {
		t.Fatalf("expected a single pinned dial to 93.184.216.34:80, got %v", record.addrs)
	}
}

// T06: hop validation refuses downgrades, credentials, odd ports and hostile
// location values before any resolution.
func TestValidateRedirectPolicy(t *testing.T) {
	strict := standardPortOnly
	httpsNow, _ := url.Parse("https://example.com/a")
	httpNow, _ := url.Parse("http://example.com/a")

	blocked := []struct {
		current  *url.URL
		location string
	}{
		{httpsNow, "http://example.com/b"},           // HTTPS→HTTP downgrade
		{httpsNow, "https://user:pass@example.com/b"}, // credentials
		{httpsNow, "https://example.com:8443/b"},      // odd port
		{httpNow, "http://example.com:8080/b"},        // odd port
		{httpsNow, "ftp://example.com/b"},             // scheme switch
		{httpsNow, ""},                                // missing location
		{httpsNow, "https://example.com/b\r\nX: y"},   // header injection
		{httpsNow, "://broken"},
	}
	for _, item := range blocked {
		if _, err := validateRedirect(item.current, item.location, strict); err == nil {
			t.Errorf("expected %q to be blocked", item.location)
		} else {
			var problem *urlProblem
			if !errors.As(err, &problem) || problem.Code != "url_blocked" || problem.Retryable {
				t.Errorf("%q: expected url_blocked, got %v", item.location, err)
			}
		}
	}
	next, err := validateRedirect(httpsNow, "/relative#frag", strict)
	if err != nil {
		t.Fatalf("relative redirect must be accepted: %v", err)
	}
	if next.String() != "https://example.com/relative" {
		t.Fatalf("fragment was not stripped: %s", next)
	}
}
