package planning

import (
	"context"
	"errors"
	"net"
	"net/url"
	"strings"
	"time"
)

// urlProblem is the typed failure surface of the URL import pipeline. The
// message never carries the URL, the response body, or internal headers: it is
// stored on the job and shown to the user as-is.
type urlProblem struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	Retryable bool   `json:"retryable"`
}

func (e *urlProblem) Error() string { return e.Code }

func urlFail(code, message string, retryable bool) *urlProblem {
	return &urlProblem{Code: code, Message: message, Retryable: retryable}
}

// standardPortOnly is the production port rule: an explicit port must be the
// scheme default. Tests substitute a permissive predicate so fixture servers
// can bind ephemeral loopback ports; the production constructor never does.
func standardPortOnly(scheme, port string) bool {
	if port == "" {
		return true
	}
	if port != "80" && port != "443" {
		return false
	}
	return (scheme == "http") == (port == "80")
}

// validateImportURL applies the syntactic half of the fetch policy before any
// job row exists: http(s) only, no userinfo, explicit port must match the
// scheme, no control characters, fragment stripped. The network half (address
// policy, DNS, redirects) runs in the fetcher, where every hop is checked.
func validateImportURL(raw string) (string, error) {
	return parseImportURL(raw, standardPortOnly)
}

func parseImportURL(raw string, allowPort func(scheme, port string) bool) (string, error) {
	if raw == "" || len(raw) > 2048 {
		return "", invalidRequest("Enter a valid http or https address.")
	}
	if strings.ContainsAny(raw, "\x00\r\n\t ") {
		return "", invalidRequest("Enter a valid http or https address.")
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return "", invalidRequest("Enter a valid http or https address.")
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", invalidRequest("Only http and https addresses can be imported.")
	}
	if parsed.User != nil {
		return "", invalidRequest("Addresses with embedded credentials are not accepted.")
	}
	host := parsed.Hostname()
	if host == "" || strings.ContainsAny(host, "\x00\r\n\t ") {
		return "", invalidRequest("Enter a valid http or https address.")
	}
	if !allowPort(parsed.Scheme, parsed.Port()) {
		return "", invalidRequest("Only the standard http and https ports are accepted.")
	}
	parsed.Fragment = ""
	return parsed.String(), nil
}

// blockedNetworks are ranges that are not publicly routable unicast space.
// Go's net.IP already covers loopback, private (RFC1918 / ULA), link-local,
// multicast and unspecified; these CIDRs close the remaining gaps (CGNAT,
// documentation, benchmarking, reserved, NAT64, broadcast-class space).
var blockedNetworks = mustNetworks(
	"0.0.0.0/8",       // "this network"
	"100.64.0.0/10",   // carrier-grade NAT
	"192.0.0.0/24",    // IETF protocol assignments
	"192.0.2.0/24",    // TEST-NET-1
	"198.18.0.0/15",   // benchmarking
	"198.51.100.0/24", // TEST-NET-2
	"203.0.113.0/24",  // TEST-NET-3
	"240.0.0.0/4",     // reserved, includes 255.255.255.255
	"64:ff9b::/96",    // NAT64
	"64:ff9b:1::/48",  // NAT64 local-use
	"100::/64",        // discard-only
	"2001::/23",       // IETF protocol assignments (incl. Teredo)
	"2001:db8::/32",   // documentation
	"3fff::/20",       // documentation
)

func mustNetworks(cidrs ...string) []*net.IPNet {
	networks := make([]*net.IPNet, 0, len(cidrs))
	for _, cidr := range cidrs {
		_, network, err := net.ParseCIDR(cidr)
		if err != nil {
			panic(err)
		}
		networks = append(networks, network)
	}
	return networks
}

// isPublicUnicastIP reports whether the address may be dialed. IPv4-mapped
// IPv6 addresses are unwrapped first so ::ffff:127.0.0.1 is rejected as
// loopback rather than treated as a distinct family.
func isPublicUnicastIP(ip net.IP) bool {
	if ip == nil {
		return false
	}
	if v4 := ip.To4(); v4 != nil {
		ip = v4
	}
	if ip.IsUnspecified() || ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsInterfaceLocalMulticast() {
		return false
	}
	for _, network := range blockedNetworks {
		if network.Contains(ip) {
			return false
		}
	}
	return ip.IsGlobalUnicast()
}

// resolveFunc is the resolver seam. Production uses the system resolver;
// tests inject fixtures. Every returned address passes isPublicUnicastIP
// before a socket is opened — mixed answers are rejected as a whole.
type resolveFunc func(ctx context.Context, host string) ([]net.IP, error)

func systemResolve(ctx context.Context, host string) ([]net.IP, error) {
	if literal := net.ParseIP(host); literal != nil {
		return []net.IP{literal}, nil
	}
	resolver := &net.Resolver{}
	addresses, err := resolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, urlFail("upstream_unavailable", "The site could not be reached.", true)
	}
	ips := make([]net.IP, 0, len(addresses))
	for _, address := range addresses {
		ips = append(ips, address.IP)
	}
	return ips, nil
}

// validatedResolve resolves the host and enforces the public-address policy on
// the complete answer. It returns the dial targets in resolver order.
func validatedResolve(ctx context.Context, resolve resolveFunc, host string) ([]net.IP, error) {
	ips, err := resolve(ctx, host)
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
		if !isPublicUnicastIP(ip) {
			return nil, urlFail("url_blocked", "The address does not point to a public network.", false)
		}
	}
	return ips, nil
}

// validateRedirect re-runs the syntactic policy for one hop: relative
// locations resolve against the current URL, fragments are stripped, and an
// HTTPS→HTTP downgrade is refused before any resolution happens.
func validateRedirect(current *url.URL, location string, allowPort func(scheme, port string) bool) (*url.URL, error) {
	if location == "" || strings.ContainsAny(location, "\x00\r\n") {
		return nil, urlFail("url_blocked", "The site redirected to an address that cannot be imported.", false)
	}
	next, err := current.Parse(location)
	if err != nil {
		return nil, urlFail("url_blocked", "The site redirected to an address that cannot be imported.", false)
	}
	next.Fragment = ""
	if next.Scheme != "http" && next.Scheme != "https" {
		return nil, urlFail("url_blocked", "The site redirected to an address that cannot be imported.", false)
	}
	if next.User != nil {
		return nil, urlFail("url_blocked", "The site redirected to an address that cannot be imported.", false)
	}
	if next.Hostname() == "" {
		return nil, urlFail("url_blocked", "The site redirected to an address that cannot be imported.", false)
	}
	if current.Scheme == "https" && next.Scheme == "http" {
		return nil, urlFail("url_blocked", "The site tried to downgrade the connection from https to http.", false)
	}
	if !allowPort(next.Scheme, next.Port()) {
		return nil, urlFail("url_blocked", "The site redirected to an address that cannot be imported.", false)
	}
	return next, nil
}

// validateRedirect is the production hop policy.
func (f *publicHTTPFetcher) validateRedirect(current *url.URL, location string) (*url.URL, error) {
	return validateRedirect(current, location, f.allowPort)
}

// defaultPort returns the explicit port for the scheme.
func defaultPort(scheme string) string {
	if scheme == "https" {
		return "443"
	}
	return "80"
}

// dialAddr picks the port for a URL: an explicit port, else the scheme default.
func dialAddr(target *url.URL) string {
	if port := target.Port(); port != "" {
		return port
	}
	return defaultPort(target.Scheme)
}

const (
	urlHeaderTimeout = 5 * time.Second  // response headers must arrive within this
	urlChainBudget   = 20 * time.Second // whole chain + parse budget
	maxRedirects     = 3
	maxWireBytes     = 2 << 20 // compressed/identity bytes off the socket
	maxDecodedBytes  = 2 << 20 // after content-coding decode
)

// userAgent is fixed; the importer never forwards cookies, authorization,
// referer or any client-supplied header.
const userAgent = "InfoCraft/1.0"
