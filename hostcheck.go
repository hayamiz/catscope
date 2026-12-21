package main

import (
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"unicode"
)

// allowedHostsFlag collects the values of --allowed-host. It accepts both a
// comma-separated list and repeated flags. Set only splits the values; they
// are validated by names after flag.Parse, so that an invalid value makes
// catscope exit with status 1 rather than the flag package's status 2.
type allowedHostsFlag []string

// String implements flag.Value.
func (f *allowedHostsFlag) String() string {
	if f == nil {
		return ""
	}
	return strings.Join(*f, ",")
}

// Set implements flag.Value. It splits value on commas and trims the
// surrounding whitespace of each element.
func (f *allowedHostsFlag) Set(value string) error {
	for _, part := range strings.Split(value, ",") {
		*f = append(*f, strings.TrimSpace(part))
	}
	return nil
}

// names validates the collected values and returns them normalized (lower
// case, one trailing dot removed). It returns an error for the first value
// that is empty or contains a character that cannot appear in a host name
// given to --allowed-host.
func (f *allowedHostsFlag) names() ([]string, error) {
	names := make([]string, 0, len(*f))
	for _, v := range *f {
		if err := validateAllowedHost(v); err != nil {
			return nil, err
		}
		names = append(names, normalizeHostName(v))
	}
	return names, nil
}

// validateAllowedHost rejects an --allowed-host value that is empty, carries
// a port, or contains wildcard or path characters. Only exact host names are
// allowed; wildcard characters are rejected so that they are never taken as
// patterns.
func validateAllowedHost(name string) error {
	if normalizeHostName(name) == "" {
		return fmt.Errorf("invalid --allowed-host value %q: host name is empty (check for extra commas)", name)
	}
	if strings.Contains(name, "/") {
		return fmt.Errorf("invalid --allowed-host value %q: give a host name, not a URL", name)
	}
	for _, c := range name {
		switch {
		case c == '*' || c == '?' || c == '[' || c == '\\':
			return fmt.Errorf("invalid --allowed-host value %q: wildcards are not supported; list each host name", name)
		case c == ':':
			return fmt.Errorf("invalid --allowed-host value %q: give the host name without a port (IP addresses are always allowed)", name)
		case unicode.IsSpace(c):
			return fmt.Errorf("invalid --allowed-host value %q: host name contains whitespace", name)
		}
	}
	return nil
}

// normalizeHostName lower-cases name and removes one trailing dot, so that
// "LOCALHOST." and "localhost" compare equal.
func normalizeHostName(name string) string {
	return strings.ToLower(strings.TrimSuffix(name, "."))
}

// hostFromHeader returns the host name of a Host header value (r.Host)
// without the port and IPv6 brackets, normalized by normalizeHostName. It
// returns "" when the port is not a number.
func hostFromHeader(hostport string) string {
	host, port, err := net.SplitHostPort(hostport)
	if err != nil {
		// No port: use the value as is, without IPv6 brackets.
		host = strings.TrimSuffix(strings.TrimPrefix(hostport, "["), "]")
	} else if strings.Trim(port, "0123456789") != "" {
		return ""
	}
	return normalizeHostName(host)
}

// hostAllowlist holds the host names, besides IP addresses and localhost
// names, that catscope accepts in the Host header.
type hostAllowlist map[string]struct{}

// newHostAllowlist returns an allowlist of the given names, normalized by
// normalizeHostName. Empty names are skipped.
func newHostAllowlist(names ...string) hostAllowlist {
	a := make(hostAllowlist, len(names))
	for _, n := range names {
		if n = normalizeHostName(n); n != "" {
			a[n] = struct{}{}
		}
	}
	return a
}

// buildHostAllowlist assembles the allowlist used at startup: the machine's
// host name as returned by hostname (skipped when it fails), the --bind value
// when it is a name rather than an IP address, and the --allowed-host names.
func buildHostAllowlist(bind string, hostname func() (string, error), extra []string) hostAllowlist {
	var names []string
	if h, err := hostname(); err != nil {
		slog.Warn("failed to get the host name; it is not added to the allowed hosts", "error", err)
	} else {
		names = append(names, h)
	}
	b := strings.TrimSuffix(strings.TrimPrefix(bind, "["), "]")
	if _, err := netip.ParseAddr(b); err != nil {
		names = append(names, b)
	}
	names = append(names, extra...)
	return newHostAllowlist(names...)
}

// allows reports whether a request with the Host header value hostport may be
// served. An empty value passes: net/http rejects an HTTP/1.1 request without
// Host before it reaches a handler, so only HTTP/1.0 requests, which browsers
// do not send, arrive with an empty Host. IP addresses pass because DNS
// rebinding always carries the attacker's domain name in Host. localhost and
// names ending in .localhost pass because browsers resolve them to the
// loopback address without asking DNS. Any other name must be in the
// allowlist, compared exactly and case-insensitively.
func (a hostAllowlist) allows(hostport string) bool {
	if hostport == "" {
		return true
	}
	host := hostFromHeader(hostport)
	if host == "" {
		return false
	}
	if _, err := netip.ParseAddr(host); err == nil {
		return true
	}
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	_, ok := a[host]
	return ok
}

// hostCheckMiddleware rejects requests whose Host header is not allowed by
// allowed with 403 Forbidden. It protects every endpoint against DNS
// rebinding and must wrap all other handlers, including authMiddleware.
func hostCheckMiddleware(allowed hostAllowlist, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// r.Host, not r.Header.Get("Host"): for an absolute-form request
		// (GET http://name/ HTTP/1.1) net/http puts the URL's host in r.Host.
		if allowed.allows(r.Host) {
			next.ServeHTTP(w, r)
			return
		}
		slog.Warn("rejected request with a Host header that is not allowed",
			"host", r.Host, "remote", r.RemoteAddr, "method", r.Method, "path", r.URL.Path)
		name := hostFromHeader(r.Host)
		if name == "" {
			name = "<name>"
		}
		// http.Error sends text/plain with nosniff, so the reflected Host
		// cannot be interpreted as markup.
		http.Error(w, fmt.Sprintf(
			"Forbidden: Host %q is not allowed. To allow it, restart catscope with --allowed-host %s",
			r.Host, name), http.StatusForbidden)
	})
}

// sameOrigin reports whether the request's Origin header names the same host
// and port as r.Host. It follows the rule of nhooyr.io/websocket's Accept: a
// request without Origin passes (browsers send Origin on WebSocket handshakes,
// on cross-origin requests and on POST requests, so such a request does not
// come from another site's page), "null" or an Origin without a host fails,
// and the scheme is not compared. Host names compare case-insensitively.
func sameOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return false
	}
	return strings.EqualFold(u.Host, r.Host)
}
