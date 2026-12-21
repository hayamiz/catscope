package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"testing"
	"time"
)

const testMaxUpload = 1024

// setupUploadDir creates the fixture tree used by the upload tests:
//
//	docs/guide.md
//	existing.txt          (mode 0640, content "old")
//	src/                  (directory)
//	link-to-docs -> docs  (symlink to a directory inside TOP_DIR)
//	link-outside -> <a directory outside TOP_DIR>
//	file-link -> existing.txt
//
// It returns the directory and the directory outside it.
func setupUploadDir(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	outside := t.TempDir()
	mustMkdir(t, filepath.Join(dir, "docs"))
	mustMkdir(t, filepath.Join(dir, "src"))
	mustWrite(t, filepath.Join(dir, "docs", "guide.md"), "guide", 0o644)
	mustWrite(t, filepath.Join(dir, "existing.txt"), "old", 0o640)
	mustSymlink(t, "docs", filepath.Join(dir, "link-to-docs"))
	mustSymlink(t, outside, filepath.Join(dir, "link-outside"))
	mustSymlink(t, "existing.txt", filepath.Join(dir, "file-link"))
	return dir, outside
}

func mustMkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
}

func mustWrite(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
	// WriteFile applies the umask; set the mode exactly.
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

func mustSymlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// newUploadMux returns the routes over dir with the given upload settings
// and password authentication disabled.
func newUploadMux(t *testing.T, dir string, cfg uploadConfig) http.Handler {
	t.Helper()
	watcher := newWatcherHub()
	t.Cleanup(func() { watcher.close() })
	return setupRoutes(dir, watcher, newAuthState(false, ""), cfg)
}

func enabledUpload() uploadConfig {
	return uploadConfig{enabled: true, maxSize: testMaxUpload}
}

// newUploadRequest builds an upload request with the octet-stream content
// type. httptest.NewRequest uses Host "example.com".
func newUploadRequest(target, body string) *http.Request {
	req := httptest.NewRequest("POST", target, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/octet-stream")
	return req
}

func doRequest(h http.Handler, req *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

// listTree returns every path under dir (relative, slash-separated), to
// check that a rejected request changed nothing.
func listTree(t *testing.T, dir string) []string {
	t.Helper()
	var paths []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		paths = append(paths, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(paths)
	return paths
}

// tempFiles returns the names of upload temporary files left in dir.
func tempFiles(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), uploadTempPrefix) {
			names = append(names, e.Name())
		}
	}
	return names
}

// defaultFileMode returns the mode that a new file created with 0666 gets
// in dir (the umask, and any default ACL, applied).
func defaultFileMode(t *testing.T, dir string) os.FileMode {
	t.Helper()
	probe := filepath.Join(dir, "mode-probe")
	f, err := os.OpenFile(probe, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o666)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(probe)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(probe); err != nil {
		t.Fatal(err)
	}
	return info.Mode().Perm()
}

type uploadResponse struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	Error   string `json:"error"`
	Message string `json:"message"`
}

func decodeUploadResponse(t *testing.T, w *httptest.ResponseRecorder) uploadResponse {
	t.Helper()
	if ct := w.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("expected application/json, got %q (body %q)", ct, w.Body.String())
	}
	var resp uploadResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to decode %q: %v", w.Body.String(), err)
	}
	return resp
}

func TestUpload_Success(t *testing.T) {
	tests := []struct {
		name     string
		target   string
		body     string
		header   map[string]string
		wantName string
		wantPath string // response path, relative to TOP_DIR
	}{
		{"top directory", "/api/upload/?name=new.txt", "hello", nil, "new.txt", "new.txt"},
		{"subdirectory", "/api/upload/docs?name=a.txt", "a", nil, "a.txt", "docs/a.txt"},
		{"subdirectory with trailing slash", "/api/upload/docs/?name=b.txt", "b", nil, "b.txt", "docs/b.txt"},
		{"encoded directory", "/api/upload/%64ocs?name=c.txt", "c", nil, "c.txt", "docs/c.txt"},
		{"name with spaces and non-ASCII", "/api/upload/?name=" + url.QueryEscape("my notes ü 日本.txt"), "x", nil, "my notes ü 日本.txt", "my notes ü 日本.txt"},
		{"name with a plus sign", "/api/upload/?name=" + url.QueryEscape("a+b.txt"), "x", nil, "a+b.txt", "a+b.txt"},
		{"name containing two dots", "/api/upload/?name=notes..old.txt", "x", nil, "notes..old.txt", "notes..old.txt"},
		{"name starting with three dots", "/api/upload/?name=...txt", "x", nil, "...txt", "...txt"},
		{"hidden file", "/api/upload/?name=.bashrc", "x", nil, ".bashrc", ".bashrc"},
		{"similar to the temporary prefix", "/api/upload/?name=.catscope-upload", "x", nil, ".catscope-upload", ".catscope-upload"},
		{"empty file", "/api/upload/?name=empty.txt", "", nil, "empty.txt", "empty.txt"},
		{"body of exactly the limit", "/api/upload/?name=max.bin", strings.Repeat("m", testMaxUpload), nil, "max.bin", "max.bin"},
		{"same-origin Origin", "/api/upload/?name=o.txt", "o", map[string]string{"Origin": "http://example.com"}, "o.txt", "o.txt"},
		{"same-origin Origin, other scheme and case", "/api/upload/?name=o2.txt", "o", map[string]string{"Origin": "https://EXAMPLE.com"}, "o2.txt", "o2.txt"},
		{"content type with parameters", "/api/upload/?name=p.txt", "p", map[string]string{"Content-Type": "Application/Octet-Stream; charset=binary"}, "p.txt", "p.txt"},
		{"symlink to a directory inside", "/api/upload/link-to-docs?name=via-link.txt", "l", nil, "via-link.txt", "docs/via-link.txt"},
		{"explicit conflict=fail without conflict", "/api/upload/?name=f.txt&conflict=fail", "f", nil, "f.txt", "f.txt"},
		{"conflict=rename without conflict", "/api/upload/?name=r.txt&conflict=rename", "r", nil, "r.txt", "r.txt"},
		{"conflict=overwrite without conflict", "/api/upload/?name=w.txt&conflict=overwrite", "w", nil, "w.txt", "w.txt"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir, _ := setupUploadDir(t)
			h := newUploadMux(t, dir, enabledUpload())
			req := newUploadRequest(tt.target, tt.body)
			for k, v := range tt.header {
				req.Header.Set(k, v)
			}
			w := doRequest(h, req)
			if w.Code != http.StatusCreated {
				t.Fatalf("expected 201, got %d: %s", w.Code, w.Body.String())
			}
			resp := decodeUploadResponse(t, w)
			if resp.Name != tt.wantName || resp.Path != tt.wantPath {
				t.Errorf("expected name %q path %q, got %+v", tt.wantName, tt.wantPath, resp)
			}
			if got := readFile(t, filepath.Join(dir, filepath.FromSlash(tt.wantPath))); got != tt.body {
				t.Errorf("expected content %q, got %q", tt.body, got)
			}
			if left := tempFiles(t, filepath.Dir(filepath.Join(dir, filepath.FromSlash(tt.wantPath)))); len(left) > 0 {
				t.Errorf("temporary files left: %v", left)
			}
		})
	}
}

func TestUpload_Errors(t *testing.T) {
	big := strings.Repeat("x", testMaxUpload+1)
	tests := []struct {
		name     string
		cfg      *uploadConfig // nil: enabledUpload()
		target   string
		body     string
		header   map[string]string
		noCT     bool
		wantCode int
		wantErr  string
	}{
		{"upload disabled", &uploadConfig{enabled: false, maxSize: testMaxUpload}, "/api/upload/?name=a.txt", "a", nil, false, 403, "upload_disabled"},
		{"Origin of another site", nil, "/api/upload/?name=a.txt", "a", map[string]string{"Origin": "http://evil.example"}, false, 403, "origin_mismatch"},
		{"Origin of another port", nil, "/api/upload/?name=a.txt", "a", map[string]string{"Origin": "http://example.com:3000"}, false, 403, "origin_mismatch"},
		{"Origin null", nil, "/api/upload/?name=a.txt", "a", map[string]string{"Origin": "null"}, false, 403, "origin_mismatch"},
		{"no Content-Type", nil, "/api/upload/?name=a.txt", "a", nil, true, 415, "unsupported_media_type"},
		{"text/plain", nil, "/api/upload/?name=a.txt", "a", map[string]string{"Content-Type": "text/plain"}, false, 415, "unsupported_media_type"},
		{"form encoded", nil, "/api/upload/?name=a.txt", "a", map[string]string{"Content-Type": "application/x-www-form-urlencoded"}, false, 415, "unsupported_media_type"},
		{"multipart", nil, "/api/upload/?name=a.txt", "a", map[string]string{"Content-Type": "multipart/form-data; boundary=x"}, false, 415, "unsupported_media_type"},
		{"Content-Length over the limit", nil, "/api/upload/?name=a.txt", big, nil, false, 413, "file_too_large"},
		{"missing directory", nil, "/api/upload/nope?name=a.txt", "a", nil, false, 404, "not_found"},
		{"missing nested directory", nil, "/api/upload/docs/nope/deeper?name=a.txt", "a", nil, false, 404, "not_found"},
		{"destination is a file", nil, "/api/upload/existing.txt?name=a.txt", "a", nil, false, 400, "not_a_directory"},
		{"traversal with encoded dots", nil, "/api/upload/%2e%2e?name=a.txt", "a", nil, false, 403, "forbidden"},
		{"traversal with encoded dots, deeper", nil, "/api/upload/docs/%2e%2e/%2e%2e/%2e%2e?name=a.txt", "a", nil, false, 403, "forbidden"},
		{"traversal with an encoded slash", nil, "/api/upload/docs%2f%2e%2e%2f%2e%2e?name=a.txt", "a", nil, false, 403, "forbidden"},
		{"symlink to a directory outside", nil, "/api/upload/link-outside?name=a.txt", "a", nil, false, 403, "forbidden"},
		{"name missing", nil, "/api/upload/", "a", nil, false, 400, "invalid_name"},
		{"name empty", nil, "/api/upload/?name=", "a", nil, false, 400, "invalid_name"},
		{"name dot", nil, "/api/upload/?name=.", "a", nil, false, 400, "invalid_name"},
		{"name dot dot", nil, "/api/upload/?name=..", "a", nil, false, 400, "invalid_name"},
		{"name with a slash", nil, "/api/upload/?name=docs%2Fa.txt", "a", nil, false, 400, "invalid_name"},
		{"name traversing up", nil, "/api/upload/?name=..%2Fescape.txt", "a", nil, false, 400, "invalid_name"},
		{"name with a backslash", nil, "/api/upload/?name=..%5Cescape.txt", "a", nil, false, 400, "invalid_name"},
		{"name with NUL", nil, "/api/upload/?name=a%00.txt", "a", nil, false, 400, "invalid_name"},
		{"name with the temporary prefix", nil, "/api/upload/?name=.catscope-upload-x", "a", nil, false, 400, "invalid_name"},
		{"unknown conflict policy", nil, "/api/upload/?name=a.txt&conflict=replace", "a", nil, false, 400, "invalid_conflict"},
		{"existing file, conflict omitted", nil, "/api/upload/?name=existing.txt", "new", nil, false, 409, "file_exists"},
		{"existing file, conflict=fail", nil, "/api/upload/?name=existing.txt&conflict=fail", "new", nil, false, 409, "file_exists"},
		{"existing symlink, conflict=fail", nil, "/api/upload/?name=file-link&conflict=fail", "new", nil, false, 409, "file_exists"},
		{"existing directory, conflict=overwrite", nil, "/api/upload/?name=docs&conflict=overwrite", "new", nil, false, 409, "is_directory"},
		{"existing directory, conflict=fail", nil, "/api/upload/?name=src", "new", nil, false, 409, "is_directory"},
		{"existing file in subdirectory", nil, "/api/upload/docs?name=guide.md", "new", nil, false, 409, "file_exists"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir, outside := setupUploadDir(t)
			cfg := enabledUpload()
			if tt.cfg != nil {
				cfg = *tt.cfg
			}
			h := newUploadMux(t, dir, cfg)
			before := listTree(t, dir)
			req := newUploadRequest(tt.target, tt.body)
			if tt.noCT {
				req.Header.Del("Content-Type")
			}
			for k, v := range tt.header {
				req.Header.Set(k, v)
			}
			w := doRequest(h, req)
			if w.Code != tt.wantCode {
				t.Fatalf("expected %d, got %d: %s", tt.wantCode, w.Code, w.Body.String())
			}
			resp := decodeUploadResponse(t, w)
			if resp.Error != tt.wantErr {
				t.Errorf("expected error %q, got %q", tt.wantErr, resp.Error)
			}
			if resp.Message == "" {
				t.Error("expected a message")
			}
			if after := listTree(t, dir); strings.Join(after, "\n") != strings.Join(before, "\n") {
				t.Errorf("the directory changed:\nbefore %v\nafter  %v", before, after)
			}
			if got := readFile(t, filepath.Join(dir, "existing.txt")); got != "old" {
				t.Errorf("existing.txt changed to %q", got)
			}
			if entries, err := os.ReadDir(outside); err != nil || len(entries) != 0 {
				t.Errorf("the directory outside TOP_DIR changed: %v %v", entries, err)
			}
		})
	}
}

// TestUpload_TraversalInPathValue calls the handler with unencoded ".."
// in the path value, which the mux would otherwise clean or redirect.
func TestUpload_TraversalInPathValue(t *testing.T) {
	dir, outside := setupUploadDir(t)
	h := handleUpload(dir, enabledUpload())
	tests := []struct {
		dir  string
		want int
	}{
		{"..", http.StatusForbidden},
		{"../", http.StatusForbidden},
		{"../..", http.StatusForbidden},
		{"docs/../..", http.StatusForbidden},
		// A sibling of TOP_DIR that exists (t.TempDir directories share a parent).
		{"docs/../../" + filepath.Base(outside), http.StatusForbidden},
		{"link-outside", http.StatusForbidden},
		{"link-outside/", http.StatusForbidden},
		// Absolute paths are joined under TOP_DIR, where they do not exist.
		{"/etc", http.StatusNotFound},
		{outside, http.StatusNotFound},
		// Joined paths are cleaned lexically first, as for every endpoint:
		// "link-outside/.." is TOP_DIR itself.
		{"link-outside/..", http.StatusCreated},
	}
	for _, tt := range tests {
		t.Run(tt.dir, func(t *testing.T) {
			req := newUploadRequest("/api/upload/x?name=escape.txt&conflict=rename", "evil")
			req.SetPathValue("dir", tt.dir)
			w := doRequest(h, req)
			if w.Code != tt.want {
				t.Fatalf("expected %d, got %d: %s", tt.want, w.Code, w.Body.String())
			}
			if _, err := os.Stat(filepath.Join(filepath.Dir(dir), "escape.txt")); err == nil {
				t.Error("a file was written outside TOP_DIR")
			}
			if entries, err := os.ReadDir(outside); err != nil || len(entries) != 0 {
				t.Errorf("the directory outside TOP_DIR changed: %v %v", entries, err)
			}
		})
	}
}

// TestUpload_LiteralDotDotURL checks that a literal ".." in the URL never
// writes outside TOP_DIR (the mux redirects to the cleaned path).
func TestUpload_LiteralDotDotURL(t *testing.T) {
	dir, _ := setupUploadDir(t)
	h := newUploadMux(t, dir, enabledUpload())
	w := doRequest(h, newUploadRequest("/api/upload/../../escape?name=escape.txt", "evil"))
	if w.Code == http.StatusCreated {
		t.Fatalf("expected the request to be refused, got %d", w.Code)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(dir), "escape.txt")); err == nil {
		t.Error("a file was written outside TOP_DIR")
	}
}

func TestUpload_Rename(t *testing.T) {
	tests := []struct {
		name     string
		existing []string // files to create first; names ending in "/" are directories
		upload   string
		want     string
	}{
		{"no conflict", nil, "main.go", "main.go"},
		{"one conflict", []string{"main.go"}, "main.go", "main (1).go"},
		{"numbered name taken", []string{"main.go", "main (1).go"}, "main.go", "main (2).go"},
		{"gap in numbers", []string{"main.go", "main (2).go"}, "main.go", "main (1).go"},
		{"double extension", []string{"archive.tar.gz"}, "archive.tar.gz", "archive.tar (1).gz"},
		{"dot file", []string{".bashrc"}, ".bashrc", ".bashrc (1)"},
		{"dot file with extension", []string{".env.local"}, ".env.local", ".env (1).local"},
		{"no extension", []string{"Makefile"}, "Makefile", "Makefile (1)"},
		{"same-name directory", []string{"build/"}, "build", "build (1)"},
		{"same-name symlink", nil, "file-link", "file-link (1)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir, _ := setupUploadDir(t)
			for _, e := range tt.existing {
				if strings.HasSuffix(e, "/") {
					mustMkdir(t, filepath.Join(dir, e))
				} else {
					mustWrite(t, filepath.Join(dir, e), "existing", 0o644)
				}
			}
			h := newUploadMux(t, dir, enabledUpload())
			w := doRequest(h, newUploadRequest("/api/upload/?conflict=rename&name="+url.QueryEscape(tt.upload), "new"))
			if w.Code != http.StatusCreated {
				t.Fatalf("expected 201, got %d: %s", w.Code, w.Body.String())
			}
			if resp := decodeUploadResponse(t, w); resp.Name != tt.want {
				t.Errorf("expected saved name %q, got %q", tt.want, resp.Name)
			}
			if got := readFile(t, filepath.Join(dir, tt.want)); got != "new" {
				t.Errorf("expected new content in %s, got %q", tt.want, got)
			}
			for _, e := range tt.existing {
				if strings.HasSuffix(e, "/") {
					continue
				}
				if got := readFile(t, filepath.Join(dir, e)); got != "existing" {
					t.Errorf("%s changed to %q", e, got)
				}
			}
			if got := readFile(t, filepath.Join(dir, "existing.txt")); got != "old" {
				t.Errorf("file-link's target changed to %q", got)
			}
			if left := tempFiles(t, dir); len(left) > 0 {
				t.Errorf("temporary files left: %v", left)
			}
		})
	}
}

func TestNumberedName(t *testing.T) {
	tests := []struct {
		name string
		n    int
		want string
	}{
		{"main.go", 1, "main (1).go"},
		{"main.go", 12, "main (12).go"},
		{"archive.tar.gz", 1, "archive.tar (1).gz"},
		{".bashrc", 1, ".bashrc (1)"},
		{".env.local", 1, ".env (1).local"},
		{"Makefile", 2, "Makefile (2)"},
		{"trailing.", 1, "trailing (1)."},
		{"日本語.txt", 1, "日本語 (1).txt"},
	}
	for _, tt := range tests {
		if got := numberedName(tt.name, tt.n); got != tt.want {
			t.Errorf("numberedName(%q, %d) = %q, want %q", tt.name, tt.n, got, tt.want)
		}
	}
}

func TestUpload_Overwrite(t *testing.T) {
	t.Run("keeps the mode of the replaced file", func(t *testing.T) {
		dir, _ := setupUploadDir(t)
		h := newUploadMux(t, dir, enabledUpload())
		w := doRequest(h, newUploadRequest("/api/upload/?name=existing.txt&conflict=overwrite", "new"))
		if w.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d: %s", w.Code, w.Body.String())
		}
		if resp := decodeUploadResponse(t, w); resp.Name != "existing.txt" {
			t.Errorf("expected name existing.txt, got %q", resp.Name)
		}
		if got := readFile(t, filepath.Join(dir, "existing.txt")); got != "new" {
			t.Errorf("expected new content, got %q", got)
		}
		info, err := os.Stat(filepath.Join(dir, "existing.txt"))
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o640 {
			t.Errorf("expected mode 0640, got %04o", info.Mode().Perm())
		}
	})

	t.Run("keeps an executable mode", func(t *testing.T) {
		dir, _ := setupUploadDir(t)
		mustWrite(t, filepath.Join(dir, "run.sh"), "#!/bin/sh", 0o750)
		h := newUploadMux(t, dir, enabledUpload())
		if w := doRequest(h, newUploadRequest("/api/upload/?name=run.sh&conflict=overwrite", "#!/bin/sh\necho")); w.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d", w.Code)
		}
		info, err := os.Stat(filepath.Join(dir, "run.sh"))
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o750 {
			t.Errorf("expected mode 0750, got %04o", info.Mode().Perm())
		}
	})

	t.Run("replaces a symlink itself", func(t *testing.T) {
		dir, _ := setupUploadDir(t)
		h := newUploadMux(t, dir, enabledUpload())
		if w := doRequest(h, newUploadRequest("/api/upload/?name=file-link&conflict=overwrite", "new")); w.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d", w.Code)
		}
		info, err := os.Lstat(filepath.Join(dir, "file-link"))
		if err != nil {
			t.Fatal(err)
		}
		if !info.Mode().IsRegular() {
			t.Errorf("expected a regular file, got %v", info.Mode())
		}
		if info.Mode().Perm() != defaultFileMode(t, dir) {
			t.Errorf("expected the default mode %04o, got %04o", defaultFileMode(t, dir), info.Mode().Perm())
		}
		if got := readFile(t, filepath.Join(dir, "existing.txt")); got != "old" {
			t.Errorf("the link target changed to %q", got)
		}
	})

	t.Run("replaces a symlink to a directory as a link", func(t *testing.T) {
		dir, _ := setupUploadDir(t)
		h := newUploadMux(t, dir, enabledUpload())
		if w := doRequest(h, newUploadRequest("/api/upload/?name=link-to-docs&conflict=overwrite", "new")); w.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d: %s", w.Code, w.Body.String())
		}
		if got := readFile(t, filepath.Join(dir, "link-to-docs")); got != "new" {
			t.Errorf("expected new content, got %q", got)
		}
		if got := readFile(t, filepath.Join(dir, "docs", "guide.md")); got != "guide" {
			t.Errorf("docs/guide.md changed to %q", got)
		}
	})

	t.Run("replaces a symlink pointing outside without following it", func(t *testing.T) {
		dir, outside := setupUploadDir(t)
		mustWrite(t, filepath.Join(outside, "secret.txt"), "secret", 0o600)
		mustSymlink(t, filepath.Join(outside, "secret.txt"), filepath.Join(dir, "secret-link"))
		h := newUploadMux(t, dir, enabledUpload())
		if w := doRequest(h, newUploadRequest("/api/upload/?name=secret-link&conflict=overwrite", "new")); w.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d", w.Code)
		}
		if got := readFile(t, filepath.Join(outside, "secret.txt")); got != "secret" {
			t.Errorf("the file outside TOP_DIR changed to %q", got)
		}
	})

	t.Run("does not carry over hard links", func(t *testing.T) {
		dir, _ := setupUploadDir(t)
		if err := os.Link(filepath.Join(dir, "existing.txt"), filepath.Join(dir, "hardlink.txt")); err != nil {
			t.Skipf("hard links not supported: %v", err)
		}
		h := newUploadMux(t, dir, enabledUpload())
		if w := doRequest(h, newUploadRequest("/api/upload/?name=existing.txt&conflict=overwrite", "new")); w.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d", w.Code)
		}
		if got := readFile(t, filepath.Join(dir, "hardlink.txt")); got != "old" {
			t.Errorf("expected the other hard link to keep the old content, got %q", got)
		}
	})

	t.Run("creates a missing file with the default mode", func(t *testing.T) {
		dir, _ := setupUploadDir(t)
		h := newUploadMux(t, dir, enabledUpload())
		if w := doRequest(h, newUploadRequest("/api/upload/?name=fresh.txt&conflict=overwrite", "new")); w.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d", w.Code)
		}
		info, err := os.Stat(filepath.Join(dir, "fresh.txt"))
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != defaultFileMode(t, dir) {
			t.Errorf("expected %04o, got %04o", defaultFileMode(t, dir), info.Mode().Perm())
		}
	})
}

// TestUpload_NewFileMode checks that a new file gets 0666 minus the umask,
// not the 0600 of os.CreateTemp.
func TestUpload_NewFileMode(t *testing.T) {
	for _, umask := range []int{0o022, 0o002, 0o027} {
		t.Run(fmt.Sprintf("umask %04o", umask), func(t *testing.T) {
			old := syscall.Umask(umask)
			defer syscall.Umask(old)
			dir, _ := setupUploadDir(t)
			h := newUploadMux(t, dir, enabledUpload())
			for _, conflict := range []string{"fail", "rename"} {
				name := "new-" + conflict + ".txt"
				w := doRequest(h, newUploadRequest("/api/upload/?name="+name+"&conflict="+conflict, "x"))
				if w.Code != http.StatusCreated {
					t.Fatalf("expected 201, got %d", w.Code)
				}
				info, err := os.Stat(filepath.Join(dir, name))
				if err != nil {
					t.Fatal(err)
				}
				want := os.FileMode(0o666 &^ umask)
				if info.Mode().Perm() != want {
					t.Errorf("%s: expected mode %04o, got %04o", conflict, want, info.Mode().Perm())
				}
			}
		})
	}
}

// chunkedRequest returns an upload request whose length is unknown, as
// with Transfer-Encoding: chunked.
func chunkedRequest(target string, body io.Reader) *http.Request {
	req := httptest.NewRequest("POST", target, body)
	req.Header.Set("Content-Type", "application/octet-stream")
	req.ContentLength = -1
	return req
}

func TestUpload_StreamingLimit(t *testing.T) {
	tests := []struct {
		name     string
		size     int
		maxSize  int64
		wantCode int
	}{
		{"over the limit", testMaxUpload + 1, testMaxUpload, http.StatusRequestEntityTooLarge},
		{"far over the limit", testMaxUpload * 50, testMaxUpload, http.StatusRequestEntityTooLarge},
		{"exactly the limit", testMaxUpload, testMaxUpload, http.StatusCreated},
		{"no limit", testMaxUpload * 50, 0, http.StatusCreated},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir, _ := setupUploadDir(t)
			h := newUploadMux(t, dir, uploadConfig{enabled: true, maxSize: tt.maxSize})
			w := doRequest(h, chunkedRequest("/api/upload/?name=big.bin", strings.NewReader(strings.Repeat("b", tt.size))))
			if w.Code != tt.wantCode {
				t.Fatalf("expected %d, got %d: %s", tt.wantCode, w.Code, w.Body.String())
			}
			_, err := os.Stat(filepath.Join(dir, "big.bin"))
			if tt.wantCode == http.StatusCreated && err != nil {
				t.Errorf("expected big.bin: %v", err)
			}
			if tt.wantCode != http.StatusCreated {
				if err == nil {
					t.Error("big.bin should not exist")
				}
				if resp := decodeUploadResponse(t, w); resp.Error != "file_too_large" {
					t.Errorf("expected file_too_large, got %q", resp.Error)
				}
			}
			if left := tempFiles(t, dir); len(left) > 0 {
				t.Errorf("temporary files left: %v", left)
			}
		})
	}
}

// failingReader returns data and then an error, like a request body whose
// client disconnected.
type failingReader struct {
	data []byte
	err  error
}

func (f *failingReader) Read(p []byte) (int, error) {
	if len(f.data) == 0 {
		return 0, f.err
	}
	n := copy(p, f.data)
	f.data = f.data[n:]
	return n, nil
}

func TestUpload_IncompleteBody(t *testing.T) {
	for _, conflict := range []string{"fail", "rename", "overwrite"} {
		t.Run(conflict, func(t *testing.T) {
			dir, _ := setupUploadDir(t)
			h := newUploadMux(t, dir, enabledUpload())
			body := &failingReader{data: []byte("partial"), err: io.ErrUnexpectedEOF}
			req := chunkedRequest("/api/upload/?name=existing.txt&conflict="+conflict, body)
			if conflict == "fail" {
				req = chunkedRequest("/api/upload/?name=cut.txt&conflict=fail", body)
			}
			w := doRequest(h, req)
			if w.Code != http.StatusBadRequest {
				t.Fatalf("expected 400, got %d: %s", w.Code, w.Body.String())
			}
			if resp := decodeUploadResponse(t, w); resp.Error != "incomplete_body" {
				t.Errorf("expected incomplete_body, got %q", resp.Error)
			}
			if left := tempFiles(t, dir); len(left) > 0 {
				t.Errorf("temporary files left: %v", left)
			}
			if got := readFile(t, filepath.Join(dir, "existing.txt")); got != "old" {
				t.Errorf("existing.txt changed to %q", got)
			}
			for _, name := range []string{"cut.txt", "existing (1).txt"} {
				if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
					t.Errorf("%s should not exist", name)
				}
			}
		})
	}
}

// TestUpload_ClientDisconnect sends a request over a real connection,
// closes it in the middle of the body, and checks that the temporary file
// is removed.
func TestUpload_ClientDisconnect(t *testing.T) {
	dir, _ := setupUploadDir(t)
	srv := httptest.NewServer(newUploadMux(t, dir, uploadConfig{enabled: true, maxSize: 0}))
	defer srv.Close()

	conn, err := net.Dial("tcp", srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	head := "POST /api/upload/?name=cut.bin HTTP/1.1\r\n" +
		"Host: " + srv.Listener.Addr().String() + "\r\n" +
		"Content-Type: application/octet-stream\r\n" +
		"Content-Length: 1000000\r\n\r\n"
	if _, err := io.WriteString(conn, head+strings.Repeat("c", 4096)); err != nil {
		t.Fatal(err)
	}
	// Wait until the handler has created its temporary file.
	deadline := time.Now().Add(5 * time.Second)
	for len(tempFiles(t, dir)) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("the temporary file was not created")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	deadline = time.Now().Add(5 * time.Second)
	for len(tempFiles(t, dir)) > 0 {
		if time.Now().After(deadline) {
			t.Fatalf("temporary files left after the client disconnected: %v", tempFiles(t, dir))
		}
		time.Sleep(10 * time.Millisecond)
	}
	if _, err := os.Stat(filepath.Join(dir, "cut.bin")); err == nil {
		t.Error("cut.bin should not exist")
	}
}

// TestUpload_LinkFallback simulates a file system without hard links: the
// file is placed by creating the name with O_EXCL and copying.
func TestUpload_LinkFallback(t *testing.T) {
	orig := linkFile
	linkFile = func(oldname, newname string) error {
		return &os.LinkError{Op: "link", Old: oldname, New: newname, Err: syscall.EPERM}
	}
	defer func() { linkFile = orig }()

	dir, _ := setupUploadDir(t)
	h := newUploadMux(t, dir, enabledUpload())

	w := doRequest(h, newUploadRequest("/api/upload/?name=copied.txt", "copy"))
	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", w.Code, w.Body.String())
	}
	if got := readFile(t, filepath.Join(dir, "copied.txt")); got != "copy" {
		t.Errorf("expected copied content, got %q", got)
	}
	info, err := os.Stat(filepath.Join(dir, "copied.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != defaultFileMode(t, dir) {
		t.Errorf("expected mode %04o, got %04o", defaultFileMode(t, dir), info.Mode().Perm())
	}

	w = doRequest(h, newUploadRequest("/api/upload/?name=existing.txt&conflict=rename", "renamed"))
	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", w.Code, w.Body.String())
	}
	if resp := decodeUploadResponse(t, w); resp.Name != "existing (1).txt" {
		t.Errorf("expected existing (1).txt, got %q", resp.Name)
	}
	if got := readFile(t, filepath.Join(dir, "existing.txt")); got != "old" {
		t.Errorf("existing.txt changed to %q", got)
	}
	if left := tempFiles(t, dir); len(left) > 0 {
		t.Errorf("temporary files left: %v", left)
	}
}

// TestPlaceNoReplace_Race checks that the link step itself refuses an
// existing name, which covers a file created after the conflict check.
func TestPlaceNoReplace_Race(t *testing.T) {
	for _, fallback := range []bool{false, true} {
		t.Run(fmt.Sprintf("fallback=%v", fallback), func(t *testing.T) {
			if fallback {
				orig := linkFile
				linkFile = func(oldname, newname string) error {
					return &os.LinkError{Op: "link", Old: oldname, New: newname, Err: syscall.ENOSYS}
				}
				defer func() { linkFile = orig }()
			}
			dir := t.TempDir()
			tmp := filepath.Join(dir, uploadTempPrefix+"x")
			mustWrite(t, tmp, "new", 0o644)
			mustWrite(t, filepath.Join(dir, "taken.txt"), "old", 0o644)
			err := placeNoReplace(tmp, filepath.Join(dir, "taken.txt"))
			if !errors.Is(err, fs.ErrExist) {
				t.Fatalf("expected ErrExist, got %v", err)
			}
			if got := readFile(t, filepath.Join(dir, "taken.txt")); got != "old" {
				t.Errorf("taken.txt changed to %q", got)
			}
		})
	}
}

func TestWriteFailure(t *testing.T) {
	tests := []struct {
		err  error
		code int
		name string
	}{
		{&os.PathError{Op: "write", Path: "x", Err: syscall.ENOSPC}, http.StatusInsufficientStorage, "insufficient_storage"},
		{&os.PathError{Op: "write", Path: "x", Err: syscall.EDQUOT}, http.StatusInsufficientStorage, "insufficient_storage"},
		{&os.LinkError{Op: "link", Old: "a", New: "b", Err: syscall.ENAMETOOLONG}, http.StatusBadRequest, "invalid_name"},
		{&os.PathError{Op: "open", Path: "x", Err: syscall.EACCES}, http.StatusInternalServerError, "write_failed"},
	}
	for _, tt := range tests {
		e := writeFailure(tt.err)
		if e.status != tt.code || e.code != tt.name {
			t.Errorf("writeFailure(%v) = %d %s, want %d %s", tt.err, e.status, e.code, tt.code, tt.name)
		}
		if !errors.Is(e, tt.err) {
			t.Errorf("writeFailure(%v) does not wrap the error", tt.err)
		}
	}
}

func TestUpload_NameTooLong(t *testing.T) {
	dir, _ := setupUploadDir(t)
	h := newUploadMux(t, dir, uploadConfig{enabled: true, maxSize: 0})
	w := doRequest(h, newUploadRequest("/api/upload/?name="+strings.Repeat("n", 300), "x"))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", w.Code, w.Body.String())
	}
	if left := tempFiles(t, dir); len(left) > 0 {
		t.Errorf("temporary files left: %v", left)
	}
}

func TestUpload_UnwritableDirectory(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can write to read-only directories")
	}
	dir, _ := setupUploadDir(t)
	ro := filepath.Join(dir, "readonly")
	mustMkdir(t, ro)
	if err := os.Chmod(ro, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(ro, 0o755); err != nil {
			t.Error(err)
		}
	})
	h := newUploadMux(t, dir, enabledUpload())
	w := doRequest(h, newUploadRequest("/api/upload/readonly?name=a.txt", "a"))
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d: %s", w.Code, w.Body.String())
	}
	if resp := decodeUploadResponse(t, w); resp.Error != "write_failed" {
		t.Errorf("expected write_failed, got %q", resp.Error)
	}
}

// TestUpload_ThroughMiddleware checks the upload endpoint behind the
// production handler chain: Host check, authentication and methods.
func TestUpload_ThroughMiddleware(t *testing.T) {
	dir, _ := setupUploadDir(t)
	auth := newAuthState(true, hashPassword("pw"))
	token := auth.createSession()
	watcher := newWatcherHub()
	t.Cleanup(func() { watcher.close() })
	h := newHandler(dir, watcher, auth, newHostAllowlist(), enabledUpload())

	withSession := func(req *http.Request) *http.Request {
		req.AddCookie(&http.Cookie{Name: "catscope_session", Value: token})
		return req
	}

	t.Run("without a session", func(t *testing.T) {
		req := newUploadRequest("/api/upload/?name=a.txt", "a")
		req.Host = "127.0.0.1:4567"
		if w := doRequest(h, req); w.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d", w.Code)
		}
		if _, err := os.Stat(filepath.Join(dir, "a.txt")); err == nil {
			t.Error("a.txt should not exist")
		}
	})

	t.Run("with a session", func(t *testing.T) {
		req := withSession(newUploadRequest("/api/upload/?name=b.txt", "b"))
		req.Host = "127.0.0.1:4567"
		req.Header.Set("Origin", "http://127.0.0.1:4567")
		if w := doRequest(h, req); w.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d: %s", w.Code, w.Body.String())
		}
	})

	t.Run("disallowed Host", func(t *testing.T) {
		req := withSession(newUploadRequest("/api/upload/?name=c.txt", "c"))
		req.Host = "evil.example:4567"
		req.Header.Set("Origin", "http://evil.example:4567")
		if w := doRequest(h, req); w.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d", w.Code)
		}
		if _, err := os.Stat(filepath.Join(dir, "c.txt")); err == nil {
			t.Error("c.txt should not exist")
		}
	})

	for _, method := range []string{"OPTIONS", "PUT"} {
		t.Run(method+" is not allowed and has no CORS headers", func(t *testing.T) {
			req := withSession(httptest.NewRequest(method, "/api/upload/?name=d.txt", strings.NewReader("d")))
			req.Host = "127.0.0.1:4567"
			req.Header.Set("Origin", "http://evil.example")
			req.Header.Set("Access-Control-Request-Method", "POST")
			w := doRequest(h, req)
			if w.Code != http.StatusMethodNotAllowed {
				t.Errorf("expected 405, got %d", w.Code)
			}
			for k := range w.Header() {
				if strings.HasPrefix(strings.ToLower(k), "access-control-") {
					t.Errorf("unexpected CORS header %s", k)
				}
			}
		})
	}
}

func TestParseSize(t *testing.T) {
	tests := []struct {
		in   string
		want int64
	}{
		{"0", 0},
		{"1", 1},
		{"1048576", 1 << 20},
		{"100MB", 100 << 20},
		{"100mb", 100 << 20},
		{"100M", 100 << 20},
		{"100m", 100 << 20},
		{"500MB", 500 << 20},
		{"64KB", 64 << 10},
		{"64k", 64 << 10},
		{"2GB", 2 << 30},
		{"2g", 2 << 30},
		{"0MB", 0},
		{" 10 MB ", 10 << 20},
	}
	for _, tt := range tests {
		got, err := parseSize(tt.in)
		if err != nil {
			t.Errorf("parseSize(%q): unexpected error %v", tt.in, err)
			continue
		}
		if got != tt.want {
			t.Errorf("parseSize(%q) = %d, want %d", tt.in, got, tt.want)
		}
	}
}

func TestParseSize_Invalid(t *testing.T) {
	for _, in := range []string{"", "MB", "abc", "-1", "-5MB", "1.5GB", "10TB", "10 bytes", "10B", "1e6", "0x10", "99999999999999999999", "9999999999GB"} {
		if got, err := parseSize(in); err == nil {
			t.Errorf("parseSize(%q) = %d, expected an error", in, got)
		}
	}
}

func TestFormatSize(t *testing.T) {
	tests := []struct {
		in   int64
		want string
	}{
		{100 << 20, "100 MB"},
		{1536 << 10, "1.5 MB"},
		{2 << 30, "2 GB"},
		{64 << 10, "64 KB"},
		{500, "500 bytes"},
	}
	for _, tt := range tests {
		if got := formatSize(tt.in); got != tt.want {
			t.Errorf("formatSize(%d) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestValidateUploadName(t *testing.T) {
	tests := []struct {
		name  string
		valid bool
	}{
		{"a.txt", true},
		{"notes..old.txt", true},
		{"..hidden", true},
		{"...", true},
		{".bashrc", true},
		{"with space.txt", true},
		{"日本語.md", true},
		{"", false},
		{".", false},
		{"..", false},
		{"a/b", false},
		{"/abs", false},
		{"a\\b", false},
		{"a\x00b", false},
		{".catscope-upload-", false},
		{".catscope-upload-abc", false},
	}
	for _, tt := range tests {
		err := validateUploadName(tt.name)
		if (err == nil) != tt.valid {
			t.Errorf("validateUploadName(%q) = %v, want valid=%v", tt.name, err, tt.valid)
		}
	}
}
