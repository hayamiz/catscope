package main

import (
	"bufio"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/term"
)

// Login rate limit (see doc/SPEC.md, Section 4.5). Failed logins are counted
// per client address. The first loginFreeAttempts failures are not delayed;
// failure n >= loginFreeAttempts makes the address wait 2^(n-5) seconds,
// at most loginMaxDelay, before its next attempt.
const (
	// loginFreeAttempts is the number of attempts an address can make
	// without waiting. The failure with this number starts the wait.
	loginFreeAttempts = 5
	// loginMaxDelay caps the wait after a failure (reached from the 14th).
	loginMaxDelay = 5 * time.Minute
	// loginRecordTTL is how long a record lives after its last failure.
	loginRecordTTL = time.Hour
	// loginMaxRecords caps the number of addresses tracked at once.
	loginMaxRecords = 10000
)

// loginRecord is the failed-login state of one client address.
type loginRecord struct {
	failures    int       // consecutive failed logins
	lastFailure time.Time // time of the last failed login
	nextAllowed time.Time // attempts before this time get 429
}

type authState struct {
	enabled      bool
	passwordHash string // hex-encoded SHA-256
	sessions     map[string]time.Time
	mu           sync.Mutex

	// now returns the current time. Tests replace it with a fake clock.
	now func() time.Time
	// loginMu guards loginRecords. It is separate from mu so that a login
	// never holds it while createSession takes mu.
	loginMu      sync.Mutex
	loginRecords map[string]*loginRecord // keyed by loginKey
}

func newAuthState(enabled bool, passwordHash string) *authState {
	return &authState{
		enabled:      enabled,
		passwordHash: passwordHash,
		sessions:     make(map[string]time.Time),
		now:          time.Now,
		loginRecords: make(map[string]*loginRecord),
	}
}

func hashPassword(password string) string {
	h := sha256.Sum256([]byte(password))
	return hex.EncodeToString(h[:])
}

// passwordPromptText asks for the password at startup. It says that the
// password is chosen now and typed on the browser's login page, so that it
// is not taken for the password of the user's account on the server.
const passwordPromptText = "New password for the catscope login page: "

// confirmPasswordPromptText asks for the same password again to confirm it.
const confirmPasswordPromptText = "Confirm new password: "

func promptPassword() (string, error) {
	fmt.Fprint(os.Stderr, passwordPromptText)
	pw1, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return "", fmt.Errorf("failed to read password: %w", err)
	}
	if len(pw1) == 0 {
		return "", fmt.Errorf("password cannot be empty")
	}

	fmt.Fprint(os.Stderr, confirmPasswordPromptText)
	pw2, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return "", fmt.Errorf("failed to read password: %w", err)
	}

	if string(pw1) != string(pw2) {
		return "", fmt.Errorf("passwords do not match")
	}

	return hashPassword(string(pw1)), nil
}

// uploadPromptText is the question asked after the password prompt when
// neither --allow-upload nor --no-password is given.
const uploadPromptText = "Enable file upload? [y/N]: "

// askEnableUpload writes the upload question to out and reads one line of
// answer from in. Only "y" or "yes" (case-insensitive, surrounding
// whitespace ignored) enable upload; any other answer, an empty line or end
// of input disables it. in is read after term.ReadPassword has consumed the
// password lines, so a buffered reader does not take input meant for it.
func askEnableUpload(in io.Reader, out io.Writer) (bool, error) {
	fmt.Fprint(out, uploadPromptText)
	line, err := bufio.NewReader(in).ReadString('\n')
	if err != nil {
		if !errors.Is(err, io.EOF) {
			return false, fmt.Errorf("failed to read the answer: %w", err)
		}
		// End the prompt line when input ended without a newline.
		fmt.Fprintln(out)
	}
	return isYes(line), nil
}

// isYes reports whether answer is "y" or "yes", ignoring case and
// surrounding whitespace.
func isYes(answer string) bool {
	a := strings.ToLower(strings.TrimSpace(answer))
	return a == "y" || a == "yes"
}

func (a *authState) createSession() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic("failed to generate random bytes: " + err.Error())
	}
	token := hex.EncodeToString(b)

	a.mu.Lock()
	a.sessions[token] = time.Now()
	a.mu.Unlock()

	return token
}

func (a *authState) validateSession(token string) bool {
	if token == "" {
		return false
	}
	a.mu.Lock()
	_, ok := a.sessions[token]
	a.mu.Unlock()
	return ok
}

func (a *authState) deleteSession(token string) {
	a.mu.Lock()
	delete(a.sessions, token)
	a.mu.Unlock()
}

func (a *authState) checkPassword(clientHash string) bool {
	return subtle.ConstantTimeCompare([]byte(clientHash), []byte(a.passwordHash)) == 1
}

// loginKey returns the key under which failed logins from remoteAddr (an
// http.Request's RemoteAddr, "host:port") are counted: the IPv4 address, or
// the /64 prefix of an IPv6 address, since one host can use any address in
// its /64. IPv4-mapped IPv6 addresses count as their IPv4 address and zones
// are dropped. A remoteAddr that is not an IP address is used as it is.
func loginKey(remoteAddr string) string {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		// No port: try the whole value as an address.
		host = remoteAddr
	}
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return remoteAddr
	}
	addr = addr.WithZone("").Unmap()
	if addr.Is6() {
		return netip.PrefixFrom(addr, 64).Masked().String()
	}
	return addr.String()
}

// loginDelay returns how long an address must wait after its failures-th
// consecutive failed login: nothing before loginFreeAttempts, then 1 s,
// 2 s, 4 s, ... doubling up to loginMaxDelay.
func loginDelay(failures int) time.Duration {
	if failures < loginFreeAttempts {
		return 0
	}
	shift := failures - loginFreeAttempts
	if shift >= 30 { // far past the cap; larger shifts would overflow
		return loginMaxDelay
	}
	return min(time.Second<<shift, loginMaxDelay)
}

// loginResult is the outcome of attemptLogin.
type loginResult struct {
	ok bool // the password matched
	// limited means the address was still waiting: the password was not
	// checked and the attempt was not counted.
	limited bool
	// retryAfter is the wait before the next attempt: the rest of the
	// current wait when limited, or the wait this failure started (zero
	// before loginFreeAttempts failures).
	retryAfter time.Duration
	failures   int // consecutive failures of the address, this one included
}

// attemptLogin checks clientHash for a login from the address with the given
// key, applying the login rate limit. The wait check, the password check and
// the update of the address's record happen under one lock, so concurrent
// attempts from one address cannot get more password checks than the limit
// allows.
func (a *authState) attemptLogin(key, clientHash string) loginResult {
	a.loginMu.Lock()
	defer a.loginMu.Unlock()

	now := a.now()
	rec := a.loginRecords[key]
	if rec != nil && now.Sub(rec.lastFailure) >= loginRecordTTL {
		delete(a.loginRecords, key)
		rec = nil
	}
	if rec != nil && now.Before(rec.nextAllowed) {
		return loginResult{limited: true, retryAfter: rec.nextAllowed.Sub(now), failures: rec.failures}
	}

	// The attempt is allowed. Comparing before charging the failure is the
	// same as charging first and clearing on success, because both happen
	// under loginMu, and a correct password never adds a record.
	if a.checkPassword(clientHash) {
		delete(a.loginRecords, key)
		return loginResult{ok: true}
	}

	if rec == nil {
		a.makeRoomForLoginRecord(now)
		rec = &loginRecord{}
		a.loginRecords[key] = rec
	}
	rec.failures++
	rec.lastFailure = now
	delay := loginDelay(rec.failures)
	rec.nextAllowed = now.Add(delay)
	return loginResult{retryAfter: delay, failures: rec.failures}
}

// makeRoomForLoginRecord prepares loginRecords for one more record: it drops
// the records whose last failure is loginRecordTTL or more before now, and
// if loginMaxRecords are still left, the records with the oldest last
// failure. a.loginMu must be held.
func (a *authState) makeRoomForLoginRecord(now time.Time) {
	for key, rec := range a.loginRecords {
		if now.Sub(rec.lastFailure) >= loginRecordTTL {
			delete(a.loginRecords, key)
		}
	}
	for len(a.loginRecords) >= loginMaxRecords {
		var oldestKey string
		var oldest time.Time
		found := false
		for key, rec := range a.loginRecords {
			if !found || rec.lastFailure.Before(oldest) {
				oldestKey, oldest, found = key, rec.lastFailure, true
			}
		}
		delete(a.loginRecords, oldestKey)
	}
}

// retryAfterSeconds rounds d up to whole seconds, at least 1, for the
// Retry-After header.
func retryAfterSeconds(d time.Duration) int {
	return max(int((d+time.Second-1)/time.Second), 1)
}

// writeLoginError writes a login error as {"error": message}. When
// retryAfter is positive, it also sets the Retry-After header and adds
// "retryAfter" (seconds) to the body.
func writeLoginError(w http.ResponseWriter, status int, message string, retryAfter time.Duration) {
	if retryAfter <= 0 {
		writeJSON(w, status, map[string]string{"error": message})
		return
	}
	secs := retryAfterSeconds(retryAfter)
	w.Header().Set("Retry-After", strconv.Itoa(secs))
	writeJSON(w, status, map[string]any{"error": message, "retryAfter": secs})
}

func authMiddleware(auth *authState, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !auth.enabled {
			next.ServeHTTP(w, r)
			return
		}

		path := r.URL.Path

		// Exempt paths needed for login
		if path == "/login" || strings.HasPrefix(path, "/assets/") {
			next.ServeHTTP(w, r)
			return
		}

		// Check session cookie
		cookie, err := r.Cookie("catscope_session")
		if err == nil && auth.validateSession(cookie.Value) {
			next.ServeHTTP(w, r)
			return
		}

		// Not authenticated
		accept := r.Header.Get("Accept")
		if strings.Contains(accept, "text/html") {
			http.Redirect(w, r, "/login", http.StatusFound)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		json.NewEncoder(w).Encode(map[string]string{"error": "authentication required"})
	})
}

func handleLoginPage(auth *authState) http.HandlerFunc {
	data, err := frontendFS.ReadFile("frontend/login.html")
	if err != nil {
		slog.Error("failed to read login.html", "error", err)
	}
	tmpl, err := template.New("login").Parse(string(data))
	if err != nil {
		slog.Error("failed to parse login.html template", "error", err)
	}

	return func(w http.ResponseWriter, r *http.Request) {
		if !auth.enabled {
			http.Redirect(w, r, "/", http.StatusFound)
			return
		}

		// Already authenticated? Redirect to main page
		cookie, err := r.Cookie("catscope_session")
		if err == nil && auth.validateSession(cookie.Value) {
			http.Redirect(w, r, "/", http.StatusFound)
			return
		}

		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		tmpl.Execute(w, nil)
	}
}

func handleLoginSubmit(auth *authState) http.HandlerFunc {
	type loginRequest struct {
		PasswordHash string `json:"passwordHash"`
	}

	return func(w http.ResponseWriter, r *http.Request) {
		if !auth.enabled {
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]bool{"ok": true})
			return
		}

		// A body that is not JSON tries no password, so it is rejected
		// before the rate limit and not counted.
		var req loginRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "invalid request"})
			return
		}

		key := loginKey(r.RemoteAddr)
		res := auth.attemptLogin(key, req.PasswordHash)
		if res.limited {
			// Not logged: an attacker can cause thousands of these a second.
			writeLoginError(w, http.StatusTooManyRequests, "too many failed login attempts", res.retryAfter)
			return
		}
		if !res.ok {
			slog.Info("login failed", "remote", r.RemoteAddr, "key", key, "failures", res.failures)
			if res.failures == loginFreeAttempts {
				slog.Warn("too many failed logins; delaying further attempts from this address",
					"remote", r.RemoteAddr, "key", key, "failures", res.failures,
					"retryAfter", retryAfterSeconds(res.retryAfter))
			}
			writeLoginError(w, http.StatusUnauthorized, "invalid password", res.retryAfter)
			return
		}

		token := auth.createSession()
		http.SetCookie(w, &http.Cookie{
			Name:     "catscope_session",
			Value:    token,
			Path:     "/",
			HttpOnly: true,
			SameSite: http.SameSiteStrictMode,
		})

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]bool{"ok": true})
	}
}

func handleLogout(auth *authState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie("catscope_session")
		if err == nil {
			auth.deleteSession(cookie.Value)
		}

		http.SetCookie(w, &http.Cookie{
			Name:     "catscope_session",
			Value:    "",
			Path:     "/",
			HttpOnly: true,
			SameSite: http.SameSiteStrictMode,
			MaxAge:   -1,
		})

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]bool{"ok": true})
	}
}
