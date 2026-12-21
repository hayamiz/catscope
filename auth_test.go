package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestHashPassword(t *testing.T) {
	// SHA-256 of "test" is known
	hash := hashPassword("test")
	expected := "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"
	if hash != expected {
		t.Errorf("expected %s, got %s", expected, hash)
	}
}

func TestValidatePasswordStrength(t *testing.T) {
	length, letter, digit := passwordRuleLength, passwordRuleLetter, passwordRuleDigit
	symbol, charset := passwordRuleSymbol, passwordRuleCharset
	tests := []struct {
		name string
		pw   string
		want []string
	}{
		{"letters, digits and symbols", "abcd12!?", nil},
		{"upper-case letters", "ABCD12!?", nil},
		{"e2e upload server password", "catscope-e2e-Passw0rd", nil},
		{"one of each kind", "a1!bbbbb", nil},
		{"long", strings.Repeat("aZ9~", 64), nil},
		{"7 characters", "abc12!?", []string{length}},
		{"8 characters", "abc123!?", nil},
		{"empty", "", []string{length, letter, digit, symbol}},
		{"single letter", "a", []string{length, digit, symbol}},
		{"no letter", "1234!?#$", []string{letter}},
		{"no digit", "abcd!?#$", []string{digit}},
		{"no symbol", "abcd1234", []string{symbol}},
		{"letters only", "abcdefgh", []string{digit, symbol}},
		{"digits only", "12345678", []string{letter, symbol}},
		{"symbols only", "!?#$%&()", []string{letter, digit}},
		{"short symbols only", "!?", []string{length, letter, digit}},
		// A space is not a symbol and not allowed.
		{"space", "abcd 12!?", []string{charset}},
		{"space as the only symbol", "abcd 1234", []string{symbol, charset}},
		{"leading space", " abcd12!?", []string{charset}},
		{"trailing space", "abcd12!? ", []string{charset}},
		{"tab", "abcd\t12!?", []string{charset}},
		{"carriage return", "abcd\r12!?", []string{charset}},
		{"newline", "abcd\n12!?", []string{charset}},
		{"NUL", "abcd\x0012!?", []string{charset}},
		{"escape", "abcd\x1b12!?", []string{charset}},
		{"DEL", "abcd\x7f12!?", []string{charset}},
		{"Japanese with ASCII", "abパス12!?", []string{charset}},
		{"Japanese only", "パスワード", []string{length, letter, digit, symbol, charset}},
		// Length counts characters, not bytes: 7 characters, 13 bytes.
		{"7 characters with non-ASCII", "ab1!あいう", []string{length, charset}},
		{"full-width digit", "abcd１!?x", []string{digit, charset}},
		{"full-width letter", "ａ1234!?#", []string{letter, charset}},
		{"full-width symbol", "abcd12！x", []string{symbol, charset}},
		{"full-width space", "abcd12!?\u3000", []string{charset}},
		{"no-break space", "abcd\u00a012!?", []string{charset}},
		{"Latin-1 letter", "abcdé12!?", []string{charset}},
		{"invalid UTF-8", "abcd\xff12!?", []string{charset}},
	}
	rules := []string{length, letter, digit, symbol, charset}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := validatePasswordStrength(tt.pw)
			if !slices.Equal(got, tt.want) {
				t.Fatalf("validatePasswordStrength(%q) = %q, want %q", tt.pw, got, tt.want)
			}
			// The descriptions are the fixed rule texts, so they cannot
			// quote the password. Very short passwords can occur in
			// them by chance ("a" in "at least").
			for _, msg := range got {
				if !slices.Contains(rules, msg) {
					t.Errorf("unexpected description %q", msg)
				}
				if len(tt.pw) >= 4 && strings.Contains(msg, tt.pw) {
					t.Errorf("description %q contains the password", msg)
				}
			}
		})
	}
}

func TestValidatePasswordStrength_Characters(t *testing.T) {
	// The 32 symbols are exactly the printable ASCII characters other than
	// letters, digits and space.
	if len(passwordSymbols) != 32 {
		t.Errorf("passwordSymbols has %d characters, want 32", len(passwordSymbols))
	}
	for c := byte(0x21); c <= 0x7E; c++ {
		isAlnum := ('A' <= c && c <= 'Z') || ('a' <= c && c <= 'z') || ('0' <= c && c <= '9')
		if in := strings.IndexByte(passwordSymbols, c) >= 0; in == isAlnum {
			t.Errorf("%q: in passwordSymbols = %v, letter or digit = %v", c, in, isAlnum)
		}
	}

	// Every symbol counts as the symbol of an otherwise valid password.
	for _, c := range passwordSymbols {
		pw := "abcd1234" + string(c)
		if got := validatePasswordStrength(pw); got != nil {
			t.Errorf("symbol %q: got %q, want nil", c, got)
		}
	}

	// Every character outside 0x21-0x7E is rejected, also when the password
	// meets all other rules: ASCII control characters, space, DEL, the
	// characters U+0080-U+00FF and raw bytes 0x80-0xFF (invalid UTF-8).
	var invalid []string
	for c := 0; c <= 0x20; c++ {
		invalid = append(invalid, string(rune(c)))
	}
	for c := 0x7F; c <= 0xFF; c++ {
		invalid = append(invalid, string(rune(c)), string([]byte{byte(c)}))
	}
	for _, s := range invalid {
		pw := "abcd12!?" + s
		if got := validatePasswordStrength(pw); !slices.Equal(got, []string{passwordRuleCharset}) {
			t.Errorf("%q: got %q, want only %q", s, got, passwordRuleCharset)
		}
	}

	// The descriptions themselves are plain printable ASCII.
	for _, msg := range []string{passwordRuleLength, passwordRuleLetter, passwordRuleDigit, passwordRuleSymbol, passwordRuleCharset} {
		for i := 0; i < len(msg); i++ {
			if msg[i] < 0x20 || msg[i] > 0x7E {
				t.Errorf("description %q has byte %#x", msg, msg[i])
			}
		}
	}
	if !strings.Contains(passwordRuleSymbol, passwordSymbols) {
		t.Errorf("symbol rule %q does not list the symbols", passwordRuleSymbol)
	}
}

// passwordEntry is one answer of fakePasswordReader: the typed text, or a
// read error.
type passwordEntry struct {
	text string
	err  error
}

// fakePasswordReader stands in for the terminal in promptPassword. It
// returns its entries in order and records the prompts it is given.
type fakePasswordReader struct {
	t       *testing.T
	entries []passwordEntry
	prompts []string
}

func (f *fakePasswordReader) read(prompt string) ([]byte, error) {
	f.t.Helper()
	f.prompts = append(f.prompts, prompt)
	n := len(f.prompts)
	if n > len(f.entries) {
		f.t.Errorf("unexpected read %d with prompt %q", n, prompt)
		return nil, io.EOF
	}
	e := f.entries[n-1]
	if e.err != nil {
		return nil, e.err
	}
	return []byte(e.text), nil
}

func TestPromptPassword(t *testing.T) {
	const (
		good  = "catscope-e2e-Passw0rd"
		other = "Catscope-e2e-Passw0rd"
		weak  = "hunter22" // no symbol
		short = "aB1!"
	)
	p, c := passwordPromptText, confirmPasswordPromptText
	errBroken := errors.New("broken terminal")
	emptyMsg := "password cannot be empty"
	mismatchMsg := "passwords do not match"
	weakMsg := "password does not meet the requirements:\n  - " + passwordRuleSymbol
	shortMsg := "password does not meet the requirements:\n  - " + passwordRuleLength
	invalidMsg := "password does not meet the requirements:\n  - " + passwordRuleCharset
	e := func(texts ...string) []passwordEntry {
		var entries []passwordEntry
		for _, s := range texts {
			entries = append(entries, passwordEntry{text: s})
		}
		return entries
	}
	readErr := func(err error) []passwordEntry { return []passwordEntry{{err: err}} }
	join := func(parts ...[]passwordEntry) []passwordEntry { return slices.Concat(parts...) }

	tests := []struct {
		name        string
		entries     []passwordEntry
		wantPrompts []string
		want        string // the accepted password; "" when an error is expected
		wantErr     string
		wantErrIs   error
		wantOut     string
	}{
		{"valid in the first round", e(good, good), []string{p, c}, good, "", nil, ""},
		{"weak, then valid", e(weak, good, good), []string{p, p, c}, good, "", nil, weakMsg + "\n"},
		{"too short, then valid", e(short, good, good), []string{p, p, c}, good, "", nil, shortMsg + "\n"},
		{"invalid character, then valid", e("abcd 12!?", good, good), []string{p, p, c}, good, "", nil, invalidMsg + "\n"},
		{"empty, then valid", e("", good, good), []string{p, p, c}, good, "", nil, emptyMsg + "\n"},
		{"mismatch, then valid", e(good, other, good, good), []string{p, c, p, c}, good, "", nil, mismatchMsg + "\n"},
		{"valid in the third round", e("", weak, good, good), []string{p, p, p, c}, good, "", nil, emptyMsg + "\n" + weakMsg + "\n"},
		{"mismatch twice, then valid", e(good, other, good, other, good, good), []string{p, c, p, c, p, c}, good, "", nil, mismatchMsg + "\n" + mismatchMsg + "\n"},
		{"another password in the second round", e(weak, other, other), []string{p, p, c}, other, "", nil, weakMsg + "\n"},
		// Three failed rounds: the third reason is returned, not written,
		// and the entries after them are never read.
		{"three weak entries", e(weak, weak, weak, good, good), []string{p, p, p}, "", weakMsg, nil, weakMsg + "\n" + weakMsg + "\n"},
		{"three empty entries", e("", "", "", good, good), []string{p, p, p}, "", emptyMsg, nil, emptyMsg + "\n" + emptyMsg + "\n"},
		{"three mismatches", e(good, other, good, other, good, other, good, good), []string{p, c, p, c, p, c}, "", mismatchMsg, nil, mismatchMsg + "\n" + mismatchMsg + "\n"},
		{"empty, weak, mismatch", e("", weak, good, other, good, good), []string{p, p, p, c}, "", mismatchMsg, nil, emptyMsg + "\n" + weakMsg + "\n"},
		{"mismatch, empty, weak", e(good, other, "", weak, good, good), []string{p, c, p, p}, "", weakMsg, nil, mismatchMsg + "\n" + emptyMsg + "\n"},
		{"confirmation with a trailing space", e(good, good+" ", good, good), []string{p, c, p, c}, good, "", nil, mismatchMsg + "\n"},
		// A read error is not a round: it ends the prompt at once.
		{"read error at the first prompt", join(readErr(errBroken), e(good, good)), []string{p}, "", "failed to read password: broken terminal", errBroken, ""},
		{"read error at the confirmation", join(e(good), readErr(errBroken), e(good, good)), []string{p, c}, "", "failed to read password: broken terminal", errBroken, ""},
		{"read error after a failed round", join(e(weak), readErr(errBroken), e(good, good)), []string{p, p}, "", "failed to read password: broken terminal", errBroken, weakMsg + "\n"},
		{"end of input after two failed rounds", join(e("", weak), readErr(io.EOF), e(good, good)), []string{p, p, p}, "", "failed to read password: EOF", io.EOF, emptyMsg + "\n" + weakMsg + "\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakePasswordReader{t: t, entries: tt.entries}
			var out bytes.Buffer
			got, err := promptPassword(f.read, &out)

			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if want := hashPassword(tt.want); got != want {
					t.Errorf("got %q, want hashPassword(%q) = %q", got, tt.want, want)
				}
			} else {
				if err == nil {
					t.Fatalf("expected error %q, got hash %q", tt.wantErr, got)
				}
				if err.Error() != tt.wantErr {
					t.Errorf("error = %q, want %q", err.Error(), tt.wantErr)
				}
				if tt.wantErrIs != nil && !errors.Is(err, tt.wantErrIs) {
					t.Errorf("error %v does not wrap %v", err, tt.wantErrIs)
				}
				if got != "" {
					t.Errorf("got %q with an error, want \"\"", got)
				}
			}
			if !slices.Equal(f.prompts, tt.wantPrompts) {
				t.Errorf("prompts = %q, want %q", f.prompts, tt.wantPrompts)
			}
			if out.String() != tt.wantOut {
				t.Errorf("out = %q, want %q", out.String(), tt.wantOut)
			}
			// Neither the messages nor the error quote an entry.
			for _, entry := range tt.entries {
				if len(entry.text) < 4 {
					continue
				}
				if strings.Contains(out.String(), entry.text) {
					t.Errorf("out %q contains the entry %q", out.String(), entry.text)
				}
				if err != nil && strings.Contains(err.Error(), entry.text) {
					t.Errorf("error %q contains the entry %q", err.Error(), entry.text)
				}
			}
		})
	}
}

func TestPromptPassword_ManyUnmetRules(t *testing.T) {
	// Each unmet rule is listed on its own line, in the order of the rules.
	f := &fakePasswordReader{t: t, entries: []passwordEntry{{text: "x"}, {text: "x"}, {text: "x"}}}
	var out bytes.Buffer
	_, err := promptPassword(f.read, &out)
	want := "password does not meet the requirements:\n" +
		"  - " + passwordRuleLength + "\n" +
		"  - " + passwordRuleDigit + "\n" +
		"  - " + passwordRuleSymbol
	if err == nil || err.Error() != want {
		t.Fatalf("error = %v, want %q", err, want)
	}
	if out.String() != want+"\n"+want+"\n" {
		t.Errorf("out = %q", out.String())
	}
	if !strings.Contains(want, `!"#$%&'()*+,-./:;<=>?@[\]^_`+"`{|}~") {
		t.Errorf("the symbol line does not list the 32 symbols: %q", want)
	}
}

func TestAuthState_SessionLifecycle(t *testing.T) {
	auth := newAuthState(true, "somehash")

	// Create session
	token := auth.createSession()
	if token == "" {
		t.Fatal("expected non-empty token")
	}
	if len(token) != 64 { // 32 bytes = 64 hex chars
		t.Errorf("expected 64 char token, got %d", len(token))
	}

	// Validate session
	if !auth.validateSession(token) {
		t.Error("expected session to be valid")
	}

	// Invalid token
	if auth.validateSession("invalid") {
		t.Error("expected invalid token to fail")
	}

	// Empty token
	if auth.validateSession("") {
		t.Error("expected empty token to fail")
	}

	// Delete session
	auth.deleteSession(token)
	if auth.validateSession(token) {
		t.Error("expected deleted session to be invalid")
	}
}

func TestAuthState_CheckPassword(t *testing.T) {
	passwordHash := hashPassword("mypassword")
	auth := newAuthState(true, passwordHash)

	if !auth.checkPassword(passwordHash) {
		t.Error("expected correct password to match")
	}

	wrongHash := hashPassword("wrongpassword")
	if auth.checkPassword(wrongHash) {
		t.Error("expected wrong password to fail")
	}

	if auth.checkPassword("") {
		t.Error("expected empty hash to fail")
	}
}

func TestAuthMiddleware_Disabled(t *testing.T) {
	auth := newAuthState(false, "")
	handler := authMiddleware(auth, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest("GET", "/", nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}
}

func TestAuthMiddleware_NoSession_HTMLRedirect(t *testing.T) {
	auth := newAuthState(true, hashPassword("test"))
	handler := authMiddleware(auth, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusFound {
		t.Errorf("expected 302 redirect, got %d", w.Code)
	}
	if loc := w.Header().Get("Location"); loc != "/login" {
		t.Errorf("expected redirect to /login, got %s", loc)
	}
}

func TestAuthMiddleware_NoSession_APIUnauthorized(t *testing.T) {
	auth := newAuthState(true, hashPassword("test"))
	handler := authMiddleware(auth, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest("GET", "/api/lsdir/", nil)
	req.Header.Set("Accept", "application/json")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", w.Code)
	}
}

func TestAuthMiddleware_ValidSession(t *testing.T) {
	auth := newAuthState(true, hashPassword("test"))
	token := auth.createSession()

	handler := authMiddleware(auth, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest("GET", "/", nil)
	req.AddCookie(&http.Cookie{Name: "catscope_session", Value: token})
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}
}

func TestAuthMiddleware_ExemptPaths(t *testing.T) {
	auth := newAuthState(true, hashPassword("test"))
	handler := authMiddleware(auth, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	exemptPaths := []string{"/login", "/assets/css/style.css", "/assets/js/app.js"}
	for _, path := range exemptPaths {
		req := httptest.NewRequest("GET", path, nil)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("path %s: expected 200, got %d", path, w.Code)
		}
	}
}

func TestHandleLoginSubmit_Success(t *testing.T) {
	passwordHash := hashPassword("testpass")
	auth := newAuthState(true, passwordHash)

	handler := handleLoginSubmit(auth)
	body := `{"passwordHash":"` + passwordHash + `"}`
	req := httptest.NewRequest("POST", "/login", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}

	// Check Set-Cookie header
	cookies := w.Result().Cookies()
	found := false
	for _, c := range cookies {
		if c.Name == "catscope_session" && c.Value != "" {
			found = true
			break
		}
	}
	if !found {
		t.Error("expected catscope_session cookie to be set")
	}

	var resp map[string]bool
	json.NewDecoder(w.Body).Decode(&resp)
	if !resp["ok"] {
		t.Error("expected ok:true in response")
	}
}

func TestHandleLoginSubmit_Failure(t *testing.T) {
	auth := newAuthState(true, hashPassword("correct"))

	handler := handleLoginSubmit(auth)
	body := `{"passwordHash":"` + hashPassword("wrong") + `"}`
	req := httptest.NewRequest("POST", "/login", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", w.Code)
	}
}

func TestHandleLogout(t *testing.T) {
	auth := newAuthState(true, hashPassword("test"))
	token := auth.createSession()

	handler := handleLogout(auth)
	req := httptest.NewRequest("POST", "/logout", nil)
	req.AddCookie(&http.Cookie{Name: "catscope_session", Value: token})
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}

	// Session should be deleted
	if auth.validateSession(token) {
		t.Error("expected session to be deleted after logout")
	}

	// Cookie should be cleared
	cookies := w.Result().Cookies()
	for _, c := range cookies {
		if c.Name == "catscope_session" && c.MaxAge != -1 {
			t.Error("expected cookie MaxAge to be -1")
		}
	}
}

// fakeClock is a settable clock for authState.now.
type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

// newLimitedAuth returns an enabled authState for password whose clock is a
// fake clock, and that clock.
func newLimitedAuth(t *testing.T, password string) (*authState, *fakeClock) {
	t.Helper()
	clock := &fakeClock{t: time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)}
	auth := newAuthState(true, hashPassword(password))
	auth.now = clock.Now
	return auth, clock
}

func loginBody(password string) string {
	return fmt.Sprintf(`{"passwordHash":%q}`, hashPassword(password))
}

// postLogin sends body to handleLoginSubmit(auth) as a POST /login from
// remoteAddr.
func postLogin(t *testing.T, auth *authState, remoteAddr, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest("POST", "/login", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = remoteAddr
	w := httptest.NewRecorder()
	handleLoginSubmit(auth).ServeHTTP(w, req)
	return w
}

// checkLoginResponse checks the status of a login response and its wait:
// wantRetry > 0 requires a Retry-After header and a "retryAfter" field of
// that many seconds; wantRetry == 0 requires that neither is present.
func checkLoginResponse(t *testing.T, w *httptest.ResponseRecorder, wantStatus, wantRetry int) {
	t.Helper()
	if w.Code != wantStatus {
		t.Fatalf("expected status %d, got %d (body %s)", wantStatus, w.Code, w.Body.String())
	}
	if wantStatus == http.StatusOK {
		return
	}
	if ct := w.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("expected Content-Type application/json, got %q", ct)
	}
	var body map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("response body is not JSON: %v (%s)", err, w.Body.String())
	}
	if msg, _ := body["error"].(string); msg == "" {
		t.Errorf("expected an error message, got body %s", w.Body.String())
	}
	header := w.Header().Get("Retry-After")
	field, hasField := body["retryAfter"]
	if wantRetry == 0 {
		if header != "" {
			t.Errorf("expected no Retry-After header, got %q", header)
		}
		if hasField {
			t.Errorf("expected no retryAfter field, got %v", field)
		}
		return
	}
	if header != strconv.Itoa(wantRetry) {
		t.Errorf("expected Retry-After %d, got %q", wantRetry, header)
	}
	if n, ok := field.(float64); !ok || n != float64(wantRetry) {
		t.Errorf("expected retryAfter %d, got %v", wantRetry, field)
	}
}

// captureLogs sends slog's default logger to a buffer for the rest of the
// test and returns the buffer, which holds one JSON object per line.
func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return &buf
}

func TestLoginKey(t *testing.T) {
	tests := []struct {
		name       string
		remoteAddr string
		want       string
	}{
		{"IPv4", "192.0.2.10:54321", "192.0.2.10"},
		{"IPv4 loopback", "127.0.0.1:4567", "127.0.0.1"},
		{"IPv4 without port", "192.0.2.10", "192.0.2.10"},
		{"IPv6 loopback", "[::1]:4567", "::/64"},
		{"IPv6 groups by /64", "[2001:db8:1:2:aaaa:bbbb:cccc:dddd]:443", "2001:db8:1:2::/64"},
		{"IPv6 last of the /64", "[2001:db8:1:2:ffff:ffff:ffff:ffff]:443", "2001:db8:1:2::/64"},
		{"IPv6 next /64", "[2001:db8:1:3::1]:443", "2001:db8:1:3::/64"},
		{"IPv6 without port", "2001:db8:1:2::5", "2001:db8:1:2::/64"},
		{"IPv6 zone dropped", "[fe80::1%eth0]:4567", "fe80::/64"},
		{"IPv4-mapped IPv6", "[::ffff:192.0.2.10]:4567", "192.0.2.10"},
		{"IPv4-mapped IPv6 with zone", "[::ffff:192.0.2.10%eth0]:4567", "192.0.2.10"},
		{"host name kept as is", "evil.example:80", "evil.example:80"},
		{"malformed address kept as is", "1.2.3.4.5:80", "1.2.3.4.5:80"},
		{"not an address", "@", "@"},
		{"empty", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := loginKey(tt.remoteAddr); got != tt.want {
				t.Errorf("loginKey(%q) = %q, want %q", tt.remoteAddr, got, tt.want)
			}
		})
	}
}

func TestLoginDelay(t *testing.T) {
	tests := []struct {
		failures int
		want     time.Duration
	}{
		{0, 0},
		{1, 0},
		{4, 0},
		{5, time.Second},
		{6, 2 * time.Second},
		{7, 4 * time.Second},
		{12, 128 * time.Second},
		{13, 256 * time.Second},
		{14, 5 * time.Minute},
		{15, 5 * time.Minute},
		{100, 5 * time.Minute},
		{math.MaxInt, 5 * time.Minute},
	}
	for _, tt := range tests {
		if got := loginDelay(tt.failures); got != tt.want {
			t.Errorf("loginDelay(%d) = %v, want %v", tt.failures, got, tt.want)
		}
	}
}

func TestRetryAfterSeconds(t *testing.T) {
	tests := []struct {
		d    time.Duration
		want int
	}{
		{time.Nanosecond, 1},
		{500 * time.Millisecond, 1},
		{time.Second, 1},
		{time.Second + time.Nanosecond, 2},
		{256 * time.Second, 256},
		{5 * time.Minute, 300},
	}
	for _, tt := range tests {
		if got := retryAfterSeconds(tt.d); got != tt.want {
			t.Errorf("retryAfterSeconds(%v) = %d, want %d", tt.d, got, tt.want)
		}
	}
}

// TestLoginRateLimit_Schedule makes wrong attempts from one address,
// each as soon as it is allowed: five go through without waiting, then the
// wait doubles from 1 s up to 300 s from the 14th failure.
func TestLoginRateLimit_Schedule(t *testing.T) {
	auth, clock := newLimitedAuth(t, "correct")
	const addr = "192.0.2.1:40000"
	wantWaits := []int{0, 0, 0, 0, 1, 2, 4, 8, 16, 32, 64, 128, 256, 300, 300, 300}
	for i, want := range wantWaits {
		w := postLogin(t, auth, addr, loginBody("wrong"))
		checkLoginResponse(t, w, http.StatusUnauthorized, want)
		if want == 0 {
			continue
		}
		wait := time.Duration(want) * time.Second
		var elapsed time.Duration
		advanceTo := func(d time.Duration) {
			clock.Advance(d - elapsed)
			elapsed = d
		}

		// Retries during the wait get 429 with the rest of the wait,
		// rounded up; the next attempt is allowed when the wait ends.
		checkLoginResponse(t, postLogin(t, auth, addr, loginBody("wrong")), http.StatusTooManyRequests, want)
		if want > 1 {
			advanceTo(wait - 1500*time.Millisecond)
			checkLoginResponse(t, postLogin(t, auth, addr, loginBody("wrong")), http.StatusTooManyRequests, 2)
		}
		advanceTo(wait - 500*time.Millisecond)
		checkLoginResponse(t, postLogin(t, auth, addr, loginBody("wrong")), http.StatusTooManyRequests, 1)
		advanceTo(wait - time.Nanosecond)
		checkLoginResponse(t, postLogin(t, auth, addr, loginBody("wrong")), http.StatusTooManyRequests, 1)
		advanceTo(wait)

		if got := auth.loginRecords["192.0.2.1"].failures; got != i+1 {
			t.Fatalf("after failure %d: 429s changed the count to %d", i+1, got)
		}
	}
}

// TestLoginRateLimit_LimitedSkipsPasswordCheck checks that during the wait
// even the correct password gets 429 and no session, and that the 429s
// neither count as failures nor extend the wait.
func TestLoginRateLimit_LimitedSkipsPasswordCheck(t *testing.T) {
	auth, clock := newLimitedAuth(t, "correct")
	const addr = "192.0.2.1:40000"
	for i := 0; i < loginFreeAttempts; i++ {
		postLogin(t, auth, addr, loginBody("wrong"))
	}

	for i := 0; i < 10; i++ {
		w := postLogin(t, auth, addr, loginBody("correct"))
		checkLoginResponse(t, w, http.StatusTooManyRequests, 1)
		if len(w.Result().Cookies()) != 0 {
			t.Fatal("a limited attempt must not get a session cookie")
		}
		checkLoginResponse(t, postLogin(t, auth, addr, loginBody("wrong")), http.StatusTooManyRequests, 1)
		clock.Advance(50 * time.Millisecond)
	}
	if len(auth.sessions) != 0 {
		t.Fatalf("expected no sessions, got %d", len(auth.sessions))
	}

	// The wait still ends 1 s after the 5th failure, and the next failure
	// is the 6th.
	clock.Advance(500 * time.Millisecond)
	checkLoginResponse(t, postLogin(t, auth, addr, loginBody("wrong")), http.StatusUnauthorized, 2)
}

func TestLoginRateLimit_ResetOnSuccess(t *testing.T) {
	auth, clock := newLimitedAuth(t, "correct")
	const addr = "192.0.2.1:40000"
	for i := 0; i < 7; i++ {
		postLogin(t, auth, addr, loginBody("wrong"))
		clock.Advance(4 * time.Second)
	}
	w := postLogin(t, auth, addr, loginBody("correct"))
	checkLoginResponse(t, w, http.StatusOK, 0)
	if len(w.Result().Cookies()) == 0 {
		t.Fatal("expected a session cookie")
	}
	if _, ok := auth.loginRecords["192.0.2.1"]; ok {
		t.Fatal("a successful login must clear the record")
	}

	// Counting starts again from 0.
	for i := 1; i <= loginFreeAttempts; i++ {
		want := 0
		if i == loginFreeAttempts {
			want = 1
		}
		checkLoginResponse(t, postLogin(t, auth, addr, loginBody("wrong")), http.StatusUnauthorized, want)
	}
}

func TestLoginRateLimit_ResetAfterAnHour(t *testing.T) {
	tests := []struct {
		name      string
		idle      time.Duration // from the 6th failure to the next attempt
		wantRetry int           // Retry-After of the next failure
	}{
		{"just under an hour keeps the count", time.Hour - time.Nanosecond, 4},
		{"an hour clears the count", time.Hour, 0},
		{"more than an hour clears the count", 2 * time.Hour, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			auth, clock := newLimitedAuth(t, "correct")
			const addr = "192.0.2.1:40000"
			for i := 0; i < 6; i++ {
				postLogin(t, auth, addr, loginBody("wrong"))
				clock.Advance(time.Second)
			}
			clock.Advance(tt.idle - time.Second)
			checkLoginResponse(t, postLogin(t, auth, addr, loginBody("wrong")), http.StatusUnauthorized, tt.wantRetry)
		})
	}
}

func TestLoginRateLimit_RecordCap(t *testing.T) {
	auth, clock := newLimitedAuth(t, "correct")
	now := clock.Now()
	// Fill the table. The record with the oldest last failure is not the
	// first one added, so the scan has to find it.
	for i := 0; i < loginMaxRecords; i++ {
		key := fmt.Sprintf("10.%d.%d.%d", i>>16&0xff, i>>8&0xff, i&0xff)
		auth.loginRecords[key] = &loginRecord{failures: 1, lastFailure: now.Add(-time.Minute + time.Duration(i)*time.Millisecond)}
	}
	const oldest = "10.0.20.0"
	auth.loginRecords[oldest].lastFailure = now.Add(-30 * time.Minute)

	// An attempt from a known address adds nothing and evicts nothing.
	checkLoginResponse(t, postLogin(t, auth, "10.0.0.1:1", loginBody("wrong")), http.StatusUnauthorized, 0)
	if len(auth.loginRecords) != loginMaxRecords {
		t.Fatalf("expected %d records, got %d", loginMaxRecords, len(auth.loginRecords))
	}
	// A correct password from a new address adds no record.
	checkLoginResponse(t, postLogin(t, auth, "192.0.2.99:1", loginBody("correct")), http.StatusOK, 0)
	if _, ok := auth.loginRecords[oldest]; !ok {
		t.Fatal("a successful login must not evict a record")
	}

	// A failure from a new address evicts the oldest record.
	checkLoginResponse(t, postLogin(t, auth, "192.0.2.1:1", loginBody("wrong")), http.StatusUnauthorized, 0)
	if len(auth.loginRecords) != loginMaxRecords {
		t.Fatalf("expected %d records, got %d", loginMaxRecords, len(auth.loginRecords))
	}
	if _, ok := auth.loginRecords[oldest]; ok {
		t.Errorf("expected the record with the oldest last failure (%s) to be evicted", oldest)
	}
	if _, ok := auth.loginRecords["192.0.2.1"]; !ok {
		t.Error("expected a record for the new address")
	}
	if _, ok := auth.loginRecords["10.0.0.0"]; !ok {
		t.Error("expected the first record added to be kept")
	}
}

func TestLoginRateLimit_ExpiredRecordsDroppedOnInsert(t *testing.T) {
	auth, clock := newLimitedAuth(t, "correct")
	now := clock.Now()
	auth.loginRecords["10.0.0.1"] = &loginRecord{failures: 9, lastFailure: now.Add(-time.Hour)}
	auth.loginRecords["10.0.0.2"] = &loginRecord{failures: 9, lastFailure: now.Add(-2 * time.Hour)}
	auth.loginRecords["10.0.0.3"] = &loginRecord{failures: 9, lastFailure: now.Add(-time.Hour + time.Second)}

	checkLoginResponse(t, postLogin(t, auth, "192.0.2.1:1", loginBody("wrong")), http.StatusUnauthorized, 0)
	for key, want := range map[string]bool{"10.0.0.1": false, "10.0.0.2": false, "10.0.0.3": true, "192.0.2.1": true} {
		if _, ok := auth.loginRecords[key]; ok != want {
			t.Errorf("record %s: present = %v, want %v", key, ok, want)
		}
	}

	// At the cap, dropping expired records makes enough room: no live
	// record is evicted.
	auth, clock = newLimitedAuth(t, "correct")
	now = clock.Now()
	for i := 0; i < loginMaxRecords; i++ {
		key := fmt.Sprintf("10.%d.%d.%d", i>>16&0xff, i>>8&0xff, i&0xff)
		auth.loginRecords[key] = &loginRecord{failures: 1, lastFailure: now.Add(-time.Minute + time.Duration(i)*time.Millisecond)}
	}
	auth.loginRecords["10.0.0.7"].lastFailure = now.Add(-time.Hour)
	checkLoginResponse(t, postLogin(t, auth, "192.0.2.1:1", loginBody("wrong")), http.StatusUnauthorized, 0)
	if len(auth.loginRecords) != loginMaxRecords {
		t.Fatalf("expected %d records, got %d", loginMaxRecords, len(auth.loginRecords))
	}
	if _, ok := auth.loginRecords["10.0.0.7"]; ok {
		t.Error("expected the expired record to be dropped")
	}
	if _, ok := auth.loginRecords["10.0.0.0"]; !ok {
		t.Error("expected the oldest live record to be kept")
	}
}

// TestLoginRateLimit_Keys checks which addresses share a count: five
// failures from the addresses in failFrom (in turn) start a wait, and the
// next attempt from probe is limited only if it shares their key.
func TestLoginRateLimit_Keys(t *testing.T) {
	tests := []struct {
		name        string
		failFrom    []string
		probe       string
		wantLimited bool
	}{
		{"same IPv4, other ports", []string{"192.0.2.1:1", "192.0.2.1:2"}, "192.0.2.1:3", true},
		{"other IPv4", []string{"192.0.2.1:1"}, "192.0.2.2:1", false},
		{"IPv6 in the same /64",
			[]string{"[2001:db8:1:2::1]:1", "[2001:db8:1:2::2]:1", "[2001:db8:1:2:ffff::3]:1"},
			"[2001:db8:1:2:abcd:ef01:2345:6789]:1", true},
		{"IPv6 in another /64", []string{"[2001:db8:1:2::1]:1"}, "[2001:db8:1:3::1]:1", false},
		{"IPv6 in another /48", []string{"[2001:db8:1:2::1]:1"}, "[2001:db8:2:2::1]:1", false},
		{"IPv4-mapped IPv6 is its IPv4 address", []string{"[::ffff:192.0.2.1]:1"}, "192.0.2.1:2", true},
		{"IPv4 then IPv4-mapped IPv6", []string{"192.0.2.1:1"}, "[::ffff:192.0.2.1]:2", true},
		{"IPv4-mapped IPv6 of other IPv4 addresses", []string{"[::ffff:192.0.2.1]:1"}, "[::ffff:192.0.2.2]:1", false},
		{"zones are ignored", []string{"[fe80::1%eth0]:1", "[fe80::2%eth1]:1"}, "[fe80::3]:1", true},
		{"unparsable address is its own key", []string{"@"}, "@", true},
		{"other unparsable addresses", []string{"@"}, "pipe", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			auth, _ := newLimitedAuth(t, "correct")
			for i := 0; i < loginFreeAttempts; i++ {
				postLogin(t, auth, tt.failFrom[i%len(tt.failFrom)], loginBody("wrong"))
			}
			w := postLogin(t, auth, tt.probe, loginBody("correct"))
			if tt.wantLimited {
				checkLoginResponse(t, w, http.StatusTooManyRequests, 1)
			} else {
				checkLoginResponse(t, w, http.StatusOK, 0)
			}
		})
	}
}

// TestLoginRateLimit_Bodies checks which request bodies count as failures:
// a body that is not a JSON login request gets 400 and is not counted, even
// during a wait; valid JSON without a password hash is a failure.
func TestLoginRateLimit_Bodies(t *testing.T) {
	tests := []struct {
		name        string
		body        string
		wantStatus  int
		wantCounted bool
	}{
		{"empty body", "", http.StatusBadRequest, false},
		{"truncated JSON", `{"passwordHash":`, http.StatusBadRequest, false},
		{"not JSON", "passwordHash=abc", http.StatusBadRequest, false},
		{"wrong type", `{"passwordHash":123}`, http.StatusBadRequest, false},
		{"array", `["x"]`, http.StatusBadRequest, false},
		{"empty object", `{}`, http.StatusUnauthorized, true},
		{"empty passwordHash", `{"passwordHash":""}`, http.StatusUnauthorized, true},
		{"null", `null`, http.StatusUnauthorized, true},
		{"other field", `{"password":"correct"}`, http.StatusUnauthorized, true},
		{"wrong hash", loginBody("wrong"), http.StatusUnauthorized, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			auth, _ := newLimitedAuth(t, "correct")
			const addr = "192.0.2.1:40000"
			for i := 1; i <= loginFreeAttempts; i++ {
				w := postLogin(t, auth, addr, tt.body)
				wantRetry := 0
				if tt.wantCounted && i == loginFreeAttempts {
					wantRetry = 1
				}
				checkLoginResponse(t, w, tt.wantStatus, wantRetry)
			}
			_, recorded := auth.loginRecords["192.0.2.1"]
			if recorded != tt.wantCounted {
				t.Fatalf("record present = %v, want %v", recorded, tt.wantCounted)
			}
			if !tt.wantCounted {
				return
			}
			// During the wait, a request that cannot be decoded still gets
			// 400, and a decodable one gets 429.
			checkLoginResponse(t, postLogin(t, auth, addr, "{"), http.StatusBadRequest, 0)
			checkLoginResponse(t, postLogin(t, auth, addr, tt.body), http.StatusTooManyRequests, 1)
		})
	}
}

func TestLoginRateLimit_AuthDisabled(t *testing.T) {
	auth := newAuthState(false, "")
	for i := 0; i < 3*loginFreeAttempts; i++ {
		checkLoginResponse(t, postLogin(t, auth, "192.0.2.1:1", loginBody("wrong")), http.StatusOK, 0)
	}
	if len(auth.loginRecords) != 0 {
		t.Fatalf("expected no records with authentication disabled, got %d", len(auth.loginRecords))
	}
}

// TestLoginRateLimit_Concurrent sends many wrong attempts from one address
// at once: only loginFreeAttempts of them may reach the password check
// (401); the rest must get 429.
func TestLoginRateLimit_Concurrent(t *testing.T) {
	auth, _ := newLimitedAuth(t, "correct")
	const n = 64
	var wg sync.WaitGroup
	start := make(chan struct{})
	codes := make([]int, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			req := httptest.NewRequest("POST", "/login", strings.NewReader(loginBody("wrong")))
			req.RemoteAddr = fmt.Sprintf("192.0.2.1:%d", 10000+i)
			w := httptest.NewRecorder()
			<-start
			handleLoginSubmit(auth).ServeHTTP(w, req)
			codes[i] = w.Code
		}(i)
	}
	close(start)
	wg.Wait()

	counts := map[int]int{}
	for _, c := range codes {
		counts[c]++
	}
	if counts[http.StatusUnauthorized] != loginFreeAttempts || counts[http.StatusTooManyRequests] != n-loginFreeAttempts {
		t.Fatalf("expected %d x 401 and %d x 429, got %v", loginFreeAttempts, n-loginFreeAttempts, counts)
	}
	if got := auth.loginRecords["192.0.2.1"].failures; got != loginFreeAttempts {
		t.Fatalf("expected %d failures recorded, got %d", loginFreeAttempts, got)
	}
}

func TestLoginRateLimit_Logs(t *testing.T) {
	logs := captureLogs(t)
	auth, clock := newLimitedAuth(t, "correct")
	const addr = "[2001:db8:1:2::7]:40000"
	for i := 0; i < 6; i++ {
		postLogin(t, auth, addr, loginBody("wrong"))
		clock.Advance(time.Second)
	}
	// 429s are not logged.
	for i := 0; i < 3; i++ {
		checkLoginResponse(t, postLogin(t, auth, addr, loginBody("wrong")), http.StatusTooManyRequests, 1)
	}
	// A correct password at what would be the 5th attempt is not logged.
	other := "192.0.2.1:1"
	for i := 0; i < 4; i++ {
		postLogin(t, auth, other, loginBody("wrong"))
	}
	checkLoginResponse(t, postLogin(t, auth, other, loginBody("correct")), http.StatusOK, 0)

	type entry struct {
		Level    string `json:"level"`
		Msg      string `json:"msg"`
		Remote   string `json:"remote"`
		Key      string `json:"key"`
		Failures int    `json:"failures"`
	}
	var infos, warns []entry
	for _, line := range strings.Split(strings.TrimSpace(logs.String()), "\n") {
		var e entry
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			t.Fatalf("bad log line %q: %v", line, err)
		}
		switch e.Level {
		case "INFO":
			infos = append(infos, e)
		case "WARN":
			warns = append(warns, e)
		default:
			t.Errorf("unexpected log line %q", line)
		}
	}
	if len(infos) != 10 {
		t.Fatalf("expected 10 info lines (one per failure), got %d:\n%s", len(infos), logs.String())
	}
	for i, e := range infos[:6] {
		if e.Remote != addr || e.Key != "2001:db8:1:2::/64" || e.Failures != i+1 {
			t.Errorf("info line %d: got %+v", i, e)
		}
	}
	if len(warns) != 1 {
		t.Fatalf("expected 1 warning, got %d:\n%s", len(warns), logs.String())
	}
	if w := warns[0]; w.Remote != addr || w.Key != "2001:db8:1:2::/64" || w.Failures != loginFreeAttempts {
		t.Errorf("warning: got %+v", w)
	}
}
