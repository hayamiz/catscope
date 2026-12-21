package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"
)

// setupTestHandler returns the production handler chain (newHandler) over the
// fixture directory of setupTestServer.
func setupTestHandler(t *testing.T, auth *authState, allowed hostAllowlist) (string, http.Handler) {
	t.Helper()
	dir, _ := setupTestServer(t)
	watcher := newWatcherHub()
	t.Cleanup(func() { watcher.close() })
	return dir, newHandler(dir, watcher, auth, allowed, uploadConfig{})
}

func TestHostFromHeader(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"127.0.0.1:4567", "127.0.0.1"},
		{"127.0.0.1", "127.0.0.1"},
		{"[::1]:4567", "::1"},
		{"[::1]", "::1"},
		{"localhost", "localhost"},
		{"LOCALHOST.", "localhost"},
		{"LocalHost.:4567", "localhost"},
		{"DevBox:4567", "devbox"},
		{"devbox.lab.example.jp.", "devbox.lab.example.jp"},
		{"localhost:", "localhost"},
		{"127.0.0.1:4567@evil.example", ""},
		{"localhost:http", ""},
		{"", ""},
	}
	for _, tt := range tests {
		if got := hostFromHeader(tt.in); got != tt.want {
			t.Errorf("hostFromHeader(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestHostAllowlistAllows(t *testing.T) {
	// As built at startup on a machine named "devbox", started with
	// --bind catscope-bind.lan --allowed-host files.example.com.
	hostname := func() (string, error) { return "devbox", nil }
	allowed := buildHostAllowlist("catscope-bind.lan", hostname, []string{"files.example.com"})

	tests := []struct {
		host string
		want bool
	}{
		// Empty Host: only HTTP/1.0 requests, which browsers do not send.
		{"", true},

		// IP addresses.
		{"127.0.0.1:4567", true},
		{"127.0.0.1", true},
		{"192.168.1.10:4567", true},
		{"[::1]:4567", true},
		{"[::1]", true},
		{"[fe80::1%25eth0]:4567", true},

		// localhost names.
		{"localhost", true},
		{"localhost:4567", true},
		{"LOCALHOST.", true},
		{"localhost.:4567", true},
		{"app.localhost", true},
		{"App.Localhost:4567", true},

		// The machine's host name, the --bind name and --allowed-host names.
		{"devbox", true},
		{"DEVBOX:4567", true},
		{"devbox.:4567", true},
		{"catscope-bind.lan:4567", true},
		{"files.example.com", true},
		{"Files.Example.Com.:443", true},

		// Attacker-controlled names.
		{"evil.example:4567", false},
		{"evil.example", false},
		{"localhost.evil.example", false},
		{"localhost.evil.example:4567", false},
		{"localhostevil.example", false},
		{"evillocalhost", false},
		{"devbox.evil.example", false},
		{"devbox.lab.example.jp", false},
		{"xdevbox", false},
		{"files.example.com.evil.example", false},
		{"evil-files.example.com", false},
		{"127.0.0.1.evil.example", false},
		{"127.0.0.1.evil.example:4567", false},
		{"2130706433", false},
		{"localhost..", false},
		{".", false},
		{"127.0.0.1:4567@evil.example", false},
	}
	for _, tt := range tests {
		if got := allowed.allows(tt.host); got != tt.want {
			t.Errorf("allows(%q) = %v, want %v", tt.host, got, tt.want)
		}
	}
}

func TestBuildHostAllowlist(t *testing.T) {
	okHostname := func(name string) func() (string, error) {
		return func() (string, error) { return name, nil }
	}
	failHostname := func() (string, error) { return "", errors.New("no host name") }

	tests := []struct {
		name     string
		bind     string
		hostname func() (string, error)
		extra    []string
		want     []string
	}{
		{"default bind", "127.0.0.1", okHostname("devbox"), nil, []string{"devbox"}},
		{"all interfaces", "0.0.0.0", okHostname("devbox"), nil, []string{"devbox"}},
		{"IPv6 bind", "::1", okHostname("devbox"), nil, []string{"devbox"}},
		{"bracketed IPv6 bind", "[::1]", okHostname("devbox"), nil, []string{"devbox"}},
		{"empty bind", "", okHostname("devbox"), nil, []string{"devbox"}},
		{"bind by name", "DevBox.Lab", okHostname("devbox"), nil, []string{"devbox", "devbox.lab"}},
		{"host name is upper case", "127.0.0.1", okHostname("DevBox"), nil, []string{"devbox"}},
		{"host name fails", "127.0.0.1", failHostname, nil, []string{}},
		{"host name is empty", "127.0.0.1", okHostname(""), nil, []string{}},
		{"allowed hosts", "127.0.0.1", okHostname("devbox"),
			[]string{"files.example.com", "devbox.lab.example.jp"},
			[]string{"devbox", "devbox.lab.example.jp", "files.example.com"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := buildHostAllowlist(tt.bind, tt.hostname, tt.extra)
			got := make([]string, 0, len(a))
			for n := range a {
				got = append(got, n)
			}
			sort.Strings(got)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func parseAllowedHostArgs(t *testing.T, args ...string) ([]string, error) {
	t.Helper()
	var f allowedHostsFlag
	fs := flag.NewFlagSet("test", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Var(&f, "allowed-host", "")
	if err := fs.Parse(args); err != nil {
		t.Fatalf("parse %v: %v", args, err)
	}
	return f.names()
}

func TestAllowedHostsFlag(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want []string
	}{
		{"none", nil, []string{}},
		{"single", []string{"--allowed-host", "devbox.lab.example.jp"},
			[]string{"devbox.lab.example.jp"}},
		{"comma-separated", []string{"--allowed-host", "devbox.lab.example.jp,files.example.com"},
			[]string{"devbox.lab.example.jp", "files.example.com"}},
		{"repeated", []string{"--allowed-host", "devbox.lab.example.jp", "--allowed-host=files.example.com"},
			[]string{"devbox.lab.example.jp", "files.example.com"}},
		{"comma-separated and repeated", []string{"--allowed-host", "a.example,b.example", "-allowed-host", "c.example"},
			[]string{"a.example", "b.example", "c.example"}},
		{"whitespace around values", []string{"--allowed-host", " a.example , b.example\t"},
			[]string{"a.example", "b.example"}},
		{"upper case and trailing dot", []string{"--allowed-host", "Files.Example.COM."},
			[]string{"files.example.com"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseAllowedHostArgs(t, tt.args...)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestAllowedHostsFlag_Invalid(t *testing.T) {
	invalid := []string{
		"",
		" ",
		".",
		"a.example,",
		",a.example",
		"a.example,,b.example",
		"*.example.com",
		"*",
		"dev?ox",
		"devbox[1]",
		`dev\box`,
		"devbox:4567",
		"::1",
		"[::1]",
		"http://files.example.com",
		"files.example.com/",
		"dev box",
		"dev\tbox",
	}
	for _, v := range invalid {
		t.Run(v, func(t *testing.T) {
			got, err := parseAllowedHostArgs(t, "--allowed-host", "ok.example", "--allowed-host", v)
			if err == nil {
				t.Fatalf("expected an error for %q, got %v", v, got)
			}
			if !strings.Contains(err.Error(), "--allowed-host") {
				t.Errorf("error should name the flag: %v", err)
			}
		})
	}
}

func TestHostCheckMiddleware_Endpoints(t *testing.T) {
	paths := []string{
		"/",
		"/file/hello.txt",
		"/file/nonexist.txt",
		"/file/%2e%2e/%2e%2e/etc/passwd",
		"/preview/image.png",
		"/render/hello.txt",
		"/save/hello.txt",
		"/api/lsdir/",
		"/api/lsdir/nope",
		"/api/lsdir/%2e%2e",
		"/login",
		"/assets/css/style.css",
		"/ws",
	}
	modes := []struct {
		name string
		auth *authState
	}{
		{"no password", newAuthState(false, "")},
		{"password", newAuthState(true, hashPassword("test"))},
	}

	for _, mode := range modes {
		dir, handler := setupTestHandler(t, mode.auth, newHostAllowlist("devbox"))
		routerWatcher := newWatcherHub()
		t.Cleanup(func() { routerWatcher.close() })
		router := setupRoutes(dir, routerWatcher, mode.auth, uploadConfig{})

		for _, path := range paths {
			t.Run(mode.name+" "+path+" disallowed host", func(t *testing.T) {
				req := httptest.NewRequest("GET", path, nil)
				req.Host = "evil.example:4567"
				req.Header.Set("Accept", "text/html")
				w := httptest.NewRecorder()
				handler.ServeHTTP(w, req)

				if w.Code != http.StatusForbidden {
					t.Fatalf("expected 403, got %d", w.Code)
				}
				body := w.Body.String()
				if !strings.Contains(body, `"evil.example:4567"`) {
					t.Errorf("body should name the rejected Host: %q", body)
				}
				if !strings.Contains(body, "--allowed-host evil.example") {
					t.Errorf("body should suggest --allowed-host: %q", body)
				}
				if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") {
					t.Errorf("expected text/plain, got %q", ct)
				}
			})

			for _, host := range []string{"127.0.0.1:4567", "localhost:4567", "devbox:4567", ""} {
				t.Run(mode.name+" "+path+" host "+host, func(t *testing.T) {
					req := httptest.NewRequest("GET", path, nil)
					req.Host = host
					w := httptest.NewRecorder()
					handler.ServeHTTP(w, req)

					// An allowed Host behaves as without the Host check:
					// compare with the router behind authMiddleware.
					base := httptest.NewRequest("GET", path, nil)
					base.Host = host
					bw := httptest.NewRecorder()
					authMiddleware(mode.auth, router).ServeHTTP(bw, base)

					if w.Code != bw.Code {
						t.Errorf("expected %d as without the Host check, got %d", bw.Code, w.Code)
					}
				})
			}
		}
	}
}

func TestHostCheckMiddleware_StatusCodes(t *testing.T) {
	noAuth := newAuthState(false, "")
	withAuth := newAuthState(true, hashPassword("test"))

	tests := []struct {
		name   string
		auth   *authState
		path   string
		host   string
		accept string
		want   int
	}{
		{"file", noAuth, "/file/hello.txt", "127.0.0.1:4567", "", http.StatusOK},
		{"file via HTTP/1.0 without Host", noAuth, "/file/hello.txt", "", "", http.StatusOK},
		{"file not found", noAuth, "/file/nonexist.txt", "127.0.0.1:4567", "", http.StatusNotFound},
		{"lsdir outside TOP_DIR", noAuth, "/api/lsdir/%2e%2e", "127.0.0.1:4567", "", http.StatusForbidden},
		{"lsdir", noAuth, "/api/lsdir/", "[::1]:4567", "", http.StatusOK},
		{"lsdir not a directory", noAuth, "/api/lsdir/hello.txt", "localhost:4567", "", http.StatusBadRequest},
		{"lsdir disallowed host", noAuth, "/api/lsdir/", "evil.example:4567", "", http.StatusForbidden},
		{"ws without upgrade", noAuth, "/ws", "127.0.0.1:4567", "", http.StatusUpgradeRequired},
		{"ws disallowed host", noAuth, "/ws", "evil.example:4567", "", http.StatusForbidden},

		// With a password, the Host check runs before authentication, so a
		// disallowed Host gets 403 even on the paths exempt from it.
		{"login page", withAuth, "/login", "127.0.0.1:4567", "", http.StatusOK},
		{"login page disallowed host", withAuth, "/login", "evil.example:4567", "", http.StatusForbidden},
		{"asset", withAuth, "/assets/css/style.css", "127.0.0.1:4567", "", http.StatusOK},
		{"asset disallowed host", withAuth, "/assets/css/style.css", "evil.example:4567", "", http.StatusForbidden},
		{"index redirects to login", withAuth, "/", "127.0.0.1:4567", "text/html", http.StatusFound},
		{"index disallowed host", withAuth, "/", "evil.example:4567", "text/html", http.StatusForbidden},
		{"lsdir unauthenticated", withAuth, "/api/lsdir/", "127.0.0.1:4567", "", http.StatusUnauthorized},
		{"lsdir disallowed host", withAuth, "/api/lsdir/", "evil.example:4567", "", http.StatusForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, handler := setupTestHandler(t, tt.auth, newHostAllowlist())
			req := httptest.NewRequest("GET", tt.path, nil)
			req.Host = tt.host
			if tt.accept != "" {
				req.Header.Set("Accept", tt.accept)
			}
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, req)
			if w.Code != tt.want {
				t.Errorf("expected %d, got %d", tt.want, w.Code)
			}
		})
	}
}

func TestHostCheckMiddleware_POSTLogin(t *testing.T) {
	// DNS rebinding must not reach POST /login. A rebound page would try
	// passwords from the viewer's browser, whose address the login rate
	// limit cannot tell apart from the viewer's own logins.
	auth := newAuthState(true, hashPassword("secret"))
	_, handler := setupTestHandler(t, auth, newHostAllowlist())

	body := fmt.Sprintf(`{"passwordHash":%q}`, hashPassword("secret"))
	req := httptest.NewRequest("POST", "/login", strings.NewReader(body))
	req.Host = "evil.example:4567"
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", w.Code)
	}
	if len(w.Result().Cookies()) != 0 {
		t.Error("no session cookie must be issued for a disallowed Host")
	}
}

// rawRequest sends a raw HTTP request to the server and returns the status.
func rawRequest(t *testing.T, addr, raw string) int {
	t.Helper()
	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatalf("set deadline: %v", err)
	}
	if _, err := io.WriteString(conn, raw); err != nil {
		t.Fatalf("write: %v", err)
	}
	resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	defer resp.Body.Close()
	return resp.StatusCode
}

func TestHostCheckMiddleware_RawRequests(t *testing.T) {
	_, handler := setupTestHandler(t, newAuthState(false, ""), newHostAllowlist())
	srv := httptest.NewServer(handler)
	defer srv.Close()
	addr := srv.Listener.Addr().String()

	tests := []struct {
		name string
		raw  string
		want int
	}{
		{"allowed Host", "GET /file/hello.txt HTTP/1.1\r\nHost: 127.0.0.1\r\nConnection: close\r\n\r\n", http.StatusOK},
		{"disallowed Host", "GET /file/hello.txt HTTP/1.1\r\nHost: evil.example:4567\r\nConnection: close\r\n\r\n", http.StatusForbidden},
		// net/http takes the host of an absolute-form request line, not
		// the Host header, as r.Host.
		{"absolute-form request line", "GET http://evil.example:4567/file/hello.txt HTTP/1.1\r\nHost: 127.0.0.1\r\nConnection: close\r\n\r\n", http.StatusForbidden},
		// HTTP/1.0 may omit Host; browsers do not send HTTP/1.0.
		{"HTTP/1.0 without Host", "GET /file/hello.txt HTTP/1.0\r\n\r\n", http.StatusOK},
		// net/http rejects HTTP/1.1 without Host before any handler.
		{"HTTP/1.1 without Host", "GET /file/hello.txt HTTP/1.1\r\nConnection: close\r\n\r\n", http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := rawRequest(t, addr, tt.raw); got != tt.want {
				t.Errorf("expected %d, got %d", tt.want, got)
			}
		})
	}
}

func TestSameOrigin(t *testing.T) {
	tests := []struct {
		name   string
		host   string
		origin string // "" means no Origin header
		want   bool
	}{
		{"no Origin", "127.0.0.1:4567", "", true},
		{"same host and port", "127.0.0.1:4567", "http://127.0.0.1:4567", true},
		{"scheme is not compared", "127.0.0.1:4567", "https://127.0.0.1:4567", true},
		{"case-insensitive", "localhost:4567", "http://LocalHost:4567", true},
		{"IPv6", "[::1]:4567", "http://[::1]:4567", true},
		{"default port omitted on both", "files.example.com", "https://files.example.com", true},
		{"different port", "127.0.0.1:4567", "http://127.0.0.1:8080", false},
		{"port missing in Origin", "127.0.0.1:4567", "http://127.0.0.1", false},
		{"different host", "127.0.0.1:4567", "http://evil.example:4567", false},
		{"localhost vs 127.0.0.1", "127.0.0.1:4567", "http://localhost:4567", false},
		{"suffix of another host", "127.0.0.1:4567", "http://127.0.0.1:4567.evil.example", false},
		{"proxy rewrote Host", "127.0.0.1:4567", "https://files.example.com", false},
		{"null", "127.0.0.1:4567", "null", false},
		{"null with empty Host", "", "null", false},
		{"unparsable", "127.0.0.1:4567", "http://[::1", false},
		{"no host in Origin", "127.0.0.1:4567", "file://", false},
		// DNS rebinding: Origin and Host both carry the attacker's name.
		// sameOrigin passes it; the Host check rejects it.
		{"rebinding", "evil.example:4567", "http://evil.example:4567", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", "/", nil)
			req.Host = tt.host
			if tt.origin != "" {
				req.Header.Set("Origin", tt.origin)
			}
			if got := sameOrigin(req); got != tt.want {
				t.Errorf("sameOrigin(Host %q, Origin %q) = %v, want %v", tt.host, tt.origin, got, tt.want)
			}
		})
	}
}
