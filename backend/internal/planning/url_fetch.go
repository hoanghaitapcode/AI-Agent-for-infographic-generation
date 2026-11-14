package planning

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/text/encoding/htmlindex"
	"golang.org/x/text/transform"
)

// FetchedPage is the decoded HTML document plus its server-owned provenance.
// Raw HTML never leaves this package: the extractor turns it into article
// text before anything is stored or returned.
type FetchedPage struct {
	HTML      []byte
	FinalURL  string
	FetchedAt time.Time
}

// ArticleFetcher retrieves one public HTML page under the SSRF policy.
// The production implementation is publicHTTPFetcher; tests inject fixture
// resolvers/dialers through its unexported fields — there is no flag or
// environment variable that relaxes the policy in production.
type ArticleFetcher interface {
	Fetch(ctx context.Context, rawURL string) (FetchedPage, error)
}

type dialFunc func(ctx context.Context, network, addr string) (net.Conn, error)

type publicHTTPFetcher struct {
	resolve       resolveFunc
	allowIP       func(net.IP) bool
	allowPort     func(scheme, port string) bool
	dial          dialFunc
	headerTimeout time.Duration
	chainBudget   time.Duration
}

func newPublicHTTPFetcher() *publicHTTPFetcher {
	dialer := &net.Dialer{Timeout: urlHeaderTimeout, KeepAlive: -1}
	return &publicHTTPFetcher{
		resolve:       systemResolve,
		allowIP:       isPublicUnicastIP,
		allowPort:     standardPortOnly,
		dial:          dialer.DialContext,
		headerTimeout: urlHeaderTimeout,
		chainBudget:   urlChainBudget,
	}
}

// Fetch resolves, validates and downloads the URL. Every hop re-resolves and
// re-validates; the socket is always opened to an address that passed the
// public-unicast policy in this same hop (DNS pinning).
func (f *publicHTTPFetcher) Fetch(ctx context.Context, rawURL string) (FetchedPage, error) {
	normalized, err := parseImportURL(rawURL, f.allowPort)
	if err != nil {
		return FetchedPage{}, urlFail("url_blocked", "The address cannot be imported.", false)
	}
	target, err := url.Parse(normalized)
	if err != nil {
		return FetchedPage{}, urlFail("url_blocked", "The address cannot be imported.", false)
	}
	chainCtx, cancel := context.WithTimeout(ctx, f.chainBudget)
	defer cancel()
	current := target
	for hop := 0; ; hop++ {
		ips, err := f.resolveValidated(chainCtx, current.Hostname())
		if err != nil {
			return FetchedPage{}, err
		}
		resp, err := f.doGET(chainCtx, current, ips)
		if err != nil {
			return FetchedPage{}, mapTransportError(chainCtx, err)
		}
		if isRedirect(resp.StatusCode) {
			location := resp.Header.Get("Location")
			drain(resp.Body)
			if hop >= maxRedirects {
				return FetchedPage{}, urlFail("url_blocked", "The site redirected too many times.", false)
			}
			next, err := f.validateRedirect(current, location)
			if err != nil {
				return FetchedPage{}, err
			}
			current = next
			continue
		}
		page, err := f.readPage(resp, current)
		return page, err
	}
}

func (f *publicHTTPFetcher) resolveValidated(ctx context.Context, host string) ([]net.IP, error) {
	ips, err := f.resolve(ctx, host)
	if err != nil {
		var problem *urlProblem
		if errors.As(err, &problem) {
			return nil, problem
		}
		return nil, urlFail("upstream_unavailable", "The site could not be reached.", true)
	}
	if len(ips) == 0 {
		return nil, urlFail("upstream_unavailable", "The site could not be reached.", true)
	}
	for _, ip := range ips {
		if !f.allowIP(ip) {
			return nil, urlFail("url_blocked", "The address does not point to a public network.", false)
		}
	}
	return ips, nil
}

// doGET opens a connection to one of the pre-validated IPs and performs a
// single fixed GET. The hostname is kept for the Host header and TLS SNI; the
// environment proxy setting is ignored and redirects are never followed
// automatically.
func (f *publicHTTPFetcher) doGET(ctx context.Context, target *url.URL, ips []net.IP) (*http.Response, error) {
	port := dialAddr(target)
	var dialErr error
	for _, ip := range ips {
		conn, err := f.dial(ctx, "tcp", net.JoinHostPort(ip.String(), port))
		if err != nil {
			dialErr = err
			continue
		}
		used := false
		transport := &http.Transport{
			// The transport's address is ignored: hand it the pinned connection.
			DialContext: func(context.Context, string, string) (net.Conn, error) {
				if used {
					return nil, errors.New("pinned connection already used")
				}
				used = true
				return conn, nil
			},
			// No proxy, no environment lookup, no keep-alive: one connection,
			// one request, so the transport's internal retry never fires.
			Proxy:                 nil,
			DisableKeepAlives:     true,
			ResponseHeaderTimeout: f.headerTimeout,
			TLSClientConfig:       &tls.Config{MinVersion: tls.VersionTLS12},
		}
		client := &http.Client{
			Transport: transport,
			// Redirect policy is enforced hop by hop in Fetch.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
		if err != nil {
			transport.CloseIdleConnections()
			return nil, err
		}
		req.Header.Set("User-Agent", userAgent)
		req.Header.Set("Accept", "text/html,application/xhtml+xml;q=0.9")
		req.Header.Set("Accept-Encoding", "gzip")
		resp, err := client.Do(req)
		transport.CloseIdleConnections()
		if err != nil {
			dialErr = err
			continue
		}
		return resp, nil
	}
	if dialErr == nil {
		dialErr = errors.New("no validated address")
	}
	return nil, dialErr
}

func isRedirect(status int) bool {
	switch status {
	case http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther,
		http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
		return true
	}
	return false
}

func drain(body io.ReadCloser) {
	io.Copy(io.Discard, io.LimitReader(body, 4096)) //nolint:errcheck // best effort before close
	body.Close()
}

func mapTransportError(ctx context.Context, err error) error {
	var problem *urlProblem
	if errors.As(err, &problem) {
		return problem
	}
	if ctx.Err() != nil || errors.Is(err, context.DeadlineExceeded) {
		return urlFail("upstream_timeout", "The site did not respond in time.", true)
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return urlFail("upstream_timeout", "The site did not respond in time.", true)
	}
	return urlFail("upstream_unavailable", "The site could not be reached.", true)
}

// readPage maps the terminal response to decoded HTML bytes: status policy,
// content type, wire and decompressed byte caps, then charset decoding.
func (f *publicHTTPFetcher) readPage(resp *http.Response, target *url.URL) (FetchedPage, error) {
	defer resp.Body.Close()
	// Log-safe: host only (never path/query) plus the status class.
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		slog.Warn("url fetch rejected",
			"host", target.Host, "statusClass", fmt.Sprintf("%dxx", resp.StatusCode/100), "status", resp.StatusCode)
	}
	switch {
	case resp.StatusCode >= 200 && resp.StatusCode <= 299:
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		drain(resp.Body)
		return FetchedPage{}, urlFail("article_not_extractable", "The page requires a login or is not publicly readable.", false)
	case resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500:
		drain(resp.Body)
		return FetchedPage{}, urlFail("upstream_unavailable", "The site is temporarily unavailable.", true)
	default:
		drain(resp.Body)
		return FetchedPage{}, urlFail("article_not_extractable", "The page could not be read.", false)
	}
	mediaType, params, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if err != nil && resp.Header.Get("Content-Type") != "" {
		mediaType = ""
	}
	switch strings.ToLower(mediaType) {
	case "", "text/html", "application/xhtml+xml":
	default:
		drain(resp.Body)
		return FetchedPage{}, urlFail("unsupported_content", "The address does not return an HTML page.", false)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxWireBytes+1))
	if err != nil {
		return FetchedPage{}, mapTransportError(context.Background(), err)
	}
	if len(raw) > maxWireBytes {
		return FetchedPage{}, urlFail("source_too_large", "The page exceeds the 2 MiB download limit.", false)
	}
	switch strings.ToLower(resp.Header.Get("Content-Encoding")) {
	case "", "identity":
	case "gzip":
		reader, err := gzip.NewReader(bytes.NewReader(raw))
		if err != nil {
			return FetchedPage{}, urlFail("unsupported_content", "The page could not be decoded.", false)
		}
		decoded, err := io.ReadAll(io.LimitReader(reader, maxDecodedBytes+1))
		reader.Close()
		if err != nil {
			return FetchedPage{}, urlFail("unsupported_content", "The page could not be decoded.", false)
		}
		if len(decoded) > maxDecodedBytes {
			return FetchedPage{}, urlFail("source_too_large", "The page exceeds the 2 MiB size limit.", false)
		}
		raw = decoded
	default:
		return FetchedPage{}, urlFail("unsupported_content", "The page uses an unsupported content encoding.", false)
	}
	// Only decoder-supported charsets are accepted; without a declaration the
	// bytes must already be valid UTF-8 — nothing is guessed.
	charsetLabel := strings.ToLower(params["charset"])
	if charsetLabel != "" && charsetLabel != "utf-8" && charsetLabel != "us-ascii" && charsetLabel != "ascii" {
		encoding, err := htmlindex.Get(charsetLabel)
		if err != nil {
			return FetchedPage{}, urlFail("unsupported_content", "The page uses an unsupported character encoding.", false)
		}
		decoded, _, err := transform.Bytes(encoding.NewDecoder(), raw)
		if err != nil || !utf8.Valid(decoded) {
			return FetchedPage{}, urlFail("unsupported_content", "The page could not be decoded as text.", false)
		}
		raw = decoded
	} else if !utf8.Valid(raw) {
		return FetchedPage{}, urlFail("unsupported_content", "The page is not valid UTF-8 text.", false)
	}
	finalURL := *target
	finalURL.Fragment = ""
	return FetchedPage{HTML: raw, FinalURL: finalURL.String(), FetchedAt: time.Now().UTC()}, nil
}
