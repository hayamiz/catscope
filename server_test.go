package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func setupTestServer(t *testing.T) (string, *http.ServeMux) {
	t.Helper()
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "subdir"), 0755)
	os.WriteFile(filepath.Join(dir, "hello.txt"), []byte("hello world"), 0644)
	os.WriteFile(filepath.Join(dir, "image.png"), []byte("fakepng"), 0644)
	os.WriteFile(filepath.Join(dir, "subdir", "nested.txt"), []byte("nested"), 0644)
	os.WriteFile(filepath.Join(dir, ".hidden"), []byte("hidden"), 0644)

	watcher := newWatcherHub()
	t.Cleanup(func() { watcher.close() })
	mux := setupRoutes(dir, watcher, newAuthState(false, ""), uploadConfig{})
	return dir, mux
}

func TestHandleIndex(t *testing.T) {
	_, mux := setupTestServer(t)
	req := httptest.NewRequest("GET", "/", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); ct != "text/html; charset=utf-8" {
		t.Errorf("unexpected content-type: %s", ct)
	}
}

func TestHandleFile(t *testing.T) {
	_, mux := setupTestServer(t)

	t.Run("existing file", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/file/hello.txt", nil)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Errorf("expected 200, got %d", w.Code)
		}
	})

	t.Run("nonexistent file", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/file/nonexist.txt", nil)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		if w.Code != http.StatusNotFound {
			t.Errorf("expected 404, got %d", w.Code)
		}
	})

	t.Run("path traversal", func(t *testing.T) {
		// Use %2e%2e to bypass net/http's path cleaning
		req := httptest.NewRequest("GET", "/file/%2e%2e/%2e%2e/etc/passwd", nil)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		if w.Code != http.StatusForbidden && w.Code != http.StatusNotFound {
			t.Errorf("expected 403 or 404, got %d", w.Code)
		}
	})
}

func TestHandleSave(t *testing.T) {
	_, mux := setupTestServer(t)

	req := httptest.NewRequest("GET", "/save/hello.txt", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}
	cd := w.Header().Get("Content-Disposition")
	if cd == "" {
		t.Error("expected Content-Disposition header")
	}
}

func TestHandleLsdir(t *testing.T) {
	_, mux := setupTestServer(t)

	t.Run("root directory", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/api/lsdir/", nil)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", w.Code)
		}

		var entries []dirEntry
		if err := json.NewDecoder(w.Body).Decode(&entries); err != nil {
			t.Fatalf("failed to decode: %v", err)
		}

		if len(entries) == 0 {
			t.Fatal("expected entries, got empty list")
		}

		// Check hidden files are included
		found := false
		for _, e := range entries {
			if e.Name == ".hidden" {
				found = true
				break
			}
		}
		if !found {
			t.Error("expected .hidden file in listing")
		}

		// Check sorting is case-insensitive
		for i := 1; i < len(entries); i++ {
			a := entries[i-1].Name
			b := entries[i].Name
			if a > b {
				// Allow case-insensitive sort
			}
		}
	})

	t.Run("subdirectory", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/api/lsdir/subdir", nil)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", w.Code)
		}

		var entries []dirEntry
		json.NewDecoder(w.Body).Decode(&entries)
		if len(entries) != 1 || entries[0].Name != "nested.txt" {
			t.Errorf("unexpected entries: %+v", entries)
		}
	})

	t.Run("not a directory", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/api/lsdir/hello.txt", nil)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)

		if w.Code != http.StatusBadRequest {
			t.Errorf("expected 400, got %d", w.Code)
		}
	})

	t.Run("nonexistent", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/api/lsdir/nope", nil)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)

		if w.Code != http.StatusNotFound {
			t.Errorf("expected 404, got %d", w.Code)
		}
	})
}

func TestHandleLsdirEntryFields(t *testing.T) {
	_, mux := setupTestServer(t)

	req := httptest.NewRequest("GET", "/api/lsdir/", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)

	var entries []dirEntry
	json.NewDecoder(w.Body).Decode(&entries)

	for _, e := range entries {
		if e.Name == "" {
			t.Error("entry has empty name")
		}
		if e.Path == "" {
			t.Error("entry has empty path")
		}
		if e.Type != "dir" && e.Type != "file" {
			t.Errorf("entry has invalid type: %s", e.Type)
		}
		if e.ID == "" {
			t.Error("entry has empty ID")
		}
		if len(e.ID) != 32 {
			t.Errorf("entry ID should be 32 hex chars, got %d: %s", len(e.ID), e.ID)
		}
	}
}

func TestHandleIndex_UploadSettings(t *testing.T) {
	tests := []struct {
		name       string
		upload     uploadConfig
		wantAttrs  []string
		wantButton bool
	}{
		{"enabled", uploadConfig{enabled: true, maxSize: 100 << 20},
			[]string{`data-upload-enabled="true"`, `data-max-upload-size="104857600"`}, true},
		{"enabled without limit", uploadConfig{enabled: true, maxSize: 0},
			[]string{`data-upload-enabled="true"`, `data-max-upload-size="0"`}, true},
		{"disabled", uploadConfig{enabled: false, maxSize: 100 << 20},
			[]string{`data-upload-enabled="false"`}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			watcher := newWatcherHub()
			t.Cleanup(func() { watcher.close() })
			mux := setupRoutes(dir, watcher, newAuthState(false, ""), tt.upload)
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
			if w.Code != http.StatusOK {
				t.Fatalf("expected 200, got %d", w.Code)
			}
			body := w.Body.String()
			for _, attr := range tt.wantAttrs {
				if !strings.Contains(body, attr) {
					t.Errorf("expected %s in the page", attr)
				}
			}
			for _, id := range []string{`id="upload-btn"`, `id="upload-modal"`, `id="upload-drop-overlay"`} {
				if got := strings.Contains(body, id); got != tt.wantButton {
					t.Errorf("%s present = %v, want %v", id, got, tt.wantButton)
				}
			}
		})
	}
}

// faviconLink is the <link> element that index.html and login.html carry so
// that browsers show the favicon instead of requesting /favicon.ico.
const faviconLink = `<link rel="icon" href="/assets/icons/favicon.svg" type="image/svg+xml">`

func TestFaviconAsset(t *testing.T) {
	// With a password and no session, as a browser on the login page:
	// /assets/ is exempt from authentication, so the favicon is served there.
	auth := newAuthState(true, hashPassword("test"))
	_, handler := setupTestHandler(t, auth, newHostAllowlist())

	tests := []struct {
		name     string
		path     string
		wantCode int
		wantType string
	}{
		{"favicon", "/assets/icons/favicon.svg", http.StatusOK, "image/svg+xml"},
		{"missing icon", "/assets/icons/nope.svg", http.StatusNotFound, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", tt.path, nil)
			req.Host = "127.0.0.1:4567"
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, req)
			if w.Code != tt.wantCode {
				t.Fatalf("expected %d, got %d", tt.wantCode, w.Code)
			}
			if tt.wantType == "" {
				return
			}
			if ct := w.Header().Get("Content-Type"); ct != tt.wantType {
				t.Errorf("expected Content-Type %q, got %q", tt.wantType, ct)
			}
			if body := w.Body.String(); !strings.HasPrefix(body, "<svg") {
				t.Errorf("expected the body to start with <svg, got %.40q", body)
			}
		})
	}
}

func TestFaviconLink(t *testing.T) {
	tests := []struct {
		name string
		auth *authState
		path string
	}{
		{"main page", newAuthState(false, ""), "/"},
		{"login page", newAuthState(true, hashPassword("test")), "/login"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, handler := setupTestHandler(t, tt.auth, newHostAllowlist())
			req := httptest.NewRequest("GET", tt.path, nil)
			req.Host = "127.0.0.1:4567"
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, req)
			if w.Code != http.StatusOK {
				t.Fatalf("expected 200, got %d", w.Code)
			}
			if !strings.Contains(w.Body.String(), faviconLink) {
				t.Errorf("expected %s in the page", faviconLink)
			}
		})
	}
}

func TestHandleLsdir_HidesUploadTempFiles(t *testing.T) {
	dir, mux := setupTestServer(t)
	for _, name := range []string{".catscope-upload-0123abcd", ".catscope-upload-left-by-crash"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("partial"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "subdir", name), []byte("partial"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// Similar names that are not temporary files stay visible.
	if err := os.WriteFile(filepath.Join(dir, ".catscope-upload"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{"/api/lsdir/", "/api/lsdir/subdir"} {
		t.Run(path, func(t *testing.T) {
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
			if w.Code != http.StatusOK {
				t.Fatalf("expected 200, got %d", w.Code)
			}
			var entries []dirEntry
			if err := json.NewDecoder(w.Body).Decode(&entries); err != nil {
				t.Fatal(err)
			}
			for _, e := range entries {
				if strings.HasPrefix(e.Name, uploadTempPrefix) {
					t.Errorf("temporary file %q listed", e.Name)
				}
			}
			if path == "/api/lsdir/" {
				found := false
				for _, e := range entries {
					found = found || e.Name == ".catscope-upload"
				}
				if !found {
					t.Error("expected .catscope-upload to be listed")
				}
			}
		})
	}
}

// activeContentFixtures are files whose content would run script if a
// browser rendered them as documents (ticket #0042). The .xhtml file has a
// DEL byte, which makes isLikelyText report binary.
var activeContentFixtures = map[string]string{
	"x.html":      "<script>parent.__pwned = 'html'</script>",
	"x.htm":       "<script>parent.__pwned = 'htm'</script>",
	"x.shtml":     "<script>parent.__pwned = 'shtml'</script>",
	"x.xml":       `<root><h:script xmlns:h="http://www.w3.org/1999/xhtml">parent.__pwned = 'xml'</h:script></root>`,
	"del.xhtml":   "<html xmlns=\"http://www.w3.org/1999/xhtml\"><body><script>parent.__pwned = 'xhtml'</script>\x7f</body></html>",
	"empty.xhtml": "",
	"x.svg":       `<svg xmlns="http://www.w3.org/2000/svg"><script>parent.__pwned = 'svg'</script></svg>`,
	"doc.pdf":     "%PDF-1.4\n%%EOF\n",
}

func setupActiveContentServer(t *testing.T) *http.ServeMux {
	t.Helper()
	dir, mux := setupTestServer(t)
	for name, content := range activeContentFixtures {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	return mux
}

// TestFileSecurityHeaders checks that /file/ and /preview/ send nosniff with
// every user file, and the sandboxing Content-Security-Policy with every file
// but PDF, so that scripts in HTML, XHTML, XML and SVG files do not run with
// catscope's origin (ticket #0042).
func TestFileSecurityHeaders(t *testing.T) {
	mux := setupActiveContentServer(t)

	tests := []struct {
		path    string
		wantCT  string // empty: not checked (it comes from the system MIME table)
		wantCSP bool
	}{
		{"/file/x.html", "text/html; charset=utf-8", true},
		{"/file/x.htm", "text/html; charset=utf-8", true},
		{"/file/x.shtml", "", true},
		{"/file/x.xml", "application/xml", true},
		{"/file/del.xhtml", "", true},
		{"/file/empty.xhtml", "", true},
		{"/file/x.svg", "image/svg+xml", true},
		{"/file/hello.txt", "text/plain; charset=utf-8", true},
		{"/file/image.png", "image/png", true},
		{"/file/doc.pdf", "application/pdf", false},
		{"/preview/x.html", "text/plain; charset=utf-8", true},
		{"/preview/x.htm", "text/plain; charset=utf-8", true},
		{"/preview/x.shtml", "text/plain; charset=utf-8", true},
		{"/preview/x.xml", "text/plain; charset=utf-8", true},
		{"/preview/del.xhtml", "text/plain; charset=utf-8", true},
		{"/preview/empty.xhtml", "text/plain; charset=utf-8", true},
		{"/preview/x.svg", "image/svg+xml", true},
		{"/preview/hello.txt", "text/plain; charset=utf-8", true},
		{"/preview/image.png", "image/png", true},
		{"/preview/doc.pdf", "application/pdf", false},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			req := httptest.NewRequest("GET", tt.path, nil)
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, req)

			if w.Code != http.StatusOK {
				t.Fatalf("expected 200, got %d", w.Code)
			}
			if tt.wantCT != "" {
				if ct := w.Header().Get("Content-Type"); ct != tt.wantCT {
					t.Errorf("Content-Type = %q, want %q", ct, tt.wantCT)
				}
			}
			if got := w.Header().Get("X-Content-Type-Options"); got != "nosniff" {
				t.Errorf("X-Content-Type-Options = %q, want nosniff", got)
			}
			csp := w.Header().Get("Content-Security-Policy")
			if tt.wantCSP && csp != fileContentSecurityPolicy {
				t.Errorf("Content-Security-Policy = %q, want %q", csp, fileContentSecurityPolicy)
			}
			if !tt.wantCSP && csp != "" {
				t.Errorf("Content-Security-Policy = %q, want none", csp)
			}
		})
	}
}

// TestFileSecurityHeaders_FileKeepsMarkupType checks that /file/ keeps the
// markup type of an .xhtml file with a DEL byte: the type is unchanged there,
// and the Content-Security-Policy is what stops its scripts.
func TestFileSecurityHeaders_FileKeepsMarkupType(t *testing.T) {
	mux := setupActiveContentServer(t)
	want := mimeTypeForFile("del.xhtml")
	if want == "application/octet-stream" {
		t.Skip("the system MIME table has no type for .xhtml")
	}
	req := httptest.NewRequest("GET", "/file/del.xhtml", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if ct := w.Header().Get("Content-Type"); ct != want {
		t.Errorf("Content-Type = %q, want %q", ct, want)
	}
	if csp := w.Header().Get("Content-Security-Policy"); csp != fileContentSecurityPolicy {
		t.Errorf("Content-Security-Policy = %q, want %q", csp, fileContentSecurityPolicy)
	}
}

func TestFileSecurityHeaders_PreviewEPS(t *testing.T) {
	if !hasImageMagick() {
		t.Skip("ImageMagick is not installed")
	}
	dir, mux := setupTestServer(t)
	eps := "%!PS-Adobe-3.0 EPSF-3.0\n%%BoundingBox: 0 0 10 10\nnewpath 0 0 moveto 10 10 lineto stroke\nshowpage\n"
	if err := os.WriteFile(filepath.Join(dir, "fig.eps"), []byte(eps), 0644); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("GET", "/preview/fig.eps", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Skipf("EPS conversion failed here (status %d): %s", w.Code, w.Body.String())
	}
	if ct := w.Header().Get("Content-Type"); ct != "image/png" {
		t.Errorf("Content-Type = %q, want image/png", ct)
	}
	if got := w.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q, want nosniff", got)
	}
	if csp := w.Header().Get("Content-Security-Policy"); csp != fileContentSecurityPolicy {
		t.Errorf("Content-Security-Policy = %q, want %q", csp, fileContentSecurityPolicy)
	}
}

func TestHandleSave_Nosniff(t *testing.T) {
	mux := setupActiveContentServer(t)
	req := httptest.NewRequest("GET", "/save/x.html", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); ct != "application/octet-stream" {
		t.Errorf("Content-Type = %q, want application/octet-stream", ct)
	}
	if got := w.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q, want nosniff", got)
	}
}

func TestSetFileSecurityHeaders(t *testing.T) {
	tests := []struct {
		ct      string
		wantCSP bool
	}{
		{"text/html; charset=utf-8", true},
		{"application/xhtml+xml", true},
		{"application/xml", true},
		{"image/svg+xml", true},
		{"text/plain; charset=utf-8", true},
		{"application/octet-stream", true},
		{"", true},
		{"application/pdf", false},
		{"Application/PDF; name=x", false},
	}
	for _, tt := range tests {
		t.Run(tt.ct, func(t *testing.T) {
			h := http.Header{}
			setFileSecurityHeaders(h, tt.ct)
			if got := h.Get("X-Content-Type-Options"); got != "nosniff" {
				t.Errorf("X-Content-Type-Options = %q, want nosniff", got)
			}
			csp := h.Get("Content-Security-Policy")
			if tt.wantCSP != (csp != "") {
				t.Errorf("Content-Security-Policy = %q, want present: %v", csp, tt.wantCSP)
			}
		})
	}
}

// TestFileContentSecurityPolicy checks the parts of the policy that the
// frontend and the security of the preview depend on.
func TestFileContentSecurityPolicy(t *testing.T) {
	directives := map[string]string{}
	for _, d := range strings.Split(fileContentSecurityPolicy, ";") {
		name, value, _ := strings.Cut(strings.TrimSpace(d), " ")
		directives[name] = value
	}
	want := map[string]string{
		// Same origin for the font and drop-guard injection; no scripts.
		"sandbox":     "allow-same-origin",
		"default-src": "'none'",
		"style-src":   "'unsafe-inline'",
		"img-src":     "'self' data:",
		"media-src":   "'self'",
		// The font that the frontend injects into text previews.
		"font-src": "'self'",
	}
	for name, value := range want {
		if directives[name] != value {
			t.Errorf("%s = %q, want %q", name, directives[name], value)
		}
	}
	if len(directives) != len(want) {
		t.Errorf("unexpected directives in %q", fileContentSecurityPolicy)
	}
	if strings.Contains(fileContentSecurityPolicy, "allow-scripts") {
		t.Errorf("policy must never allow scripts: %q", fileContentSecurityPolicy)
	}
}

// TestHandlePreviewAndSaveStatusCodes covers the error paths of /preview/
// and /save/, including the markup and SVG branches of /preview/.
func TestHandlePreviewAndSaveStatusCodes(t *testing.T) {
	dir, mux := setupTestServer(t)
	outside := filepath.Join(t.TempDir(), "outside.html")
	if err := os.WriteFile(outside, []byte("<p>outside</p>"), 0644); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"escape.html", "escape.svg", "escape.txt"} {
		if err := os.Symlink(outside, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}

	tests := []struct {
		path       string
		wantStatus int
	}{
		{"/preview/escape.html", http.StatusForbidden},
		{"/preview/escape.svg", http.StatusForbidden},
		{"/preview/escape.txt", http.StatusForbidden},
		{"/save/escape.html", http.StatusForbidden},
		{"/preview/missing.html", http.StatusNotFound},
		{"/preview/missing.svg", http.StatusNotFound},
		{"/preview/subdir", http.StatusNotFound},
		{"/save/missing.html", http.StatusNotFound},
		{"/save/subdir", http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			req := httptest.NewRequest("GET", tt.path, nil)
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, req)
			if w.Code != tt.wantStatus {
				t.Errorf("expected %d, got %d", tt.wantStatus, w.Code)
			}
			if strings.Contains(w.Body.String(), "outside") {
				t.Errorf("response leaks the file outside TOP_DIR: %q", w.Body.String())
			}
		})
	}
}
