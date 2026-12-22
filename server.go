package main

import (
	"crypto/md5"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// newHandler assembles the server's handler: the Host check runs first for
// every request, then authentication, then routing.
func newHandler(topDir string, watcher *watcherHub, auth *authState, allowed hostAllowlist, upload uploadConfig) http.Handler {
	mux := setupRoutes(topDir, watcher, auth, upload)
	return hostCheckMiddleware(allowed, authMiddleware(auth, mux))
}

func setupRoutes(topDir string, watcher *watcherHub, auth *authState, upload uploadConfig) *http.ServeMux {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /", handleIndex(auth, upload))
	mux.HandleFunc("GET /file/{path...}", handleFile(topDir))
	mux.HandleFunc("GET /preview/{path...}", handlePreview(topDir))
	mux.HandleFunc("GET /render/{path...}", handleRender(topDir))
	mux.HandleFunc("GET /save/{path...}", handleSave(topDir))
	mux.HandleFunc("GET /api/lsdir/{path...}", handleLsdir(topDir))
	mux.HandleFunc("POST /api/upload/{dir...}", handleUpload(topDir, upload))
	mux.HandleFunc("GET /ws", handleWebSocket(topDir, watcher))
	mux.HandleFunc("GET /assets/", handleAssets())
	mux.HandleFunc("GET /login", handleLoginPage(auth))
	mux.HandleFunc("POST /login", handleLoginSubmit(auth))
	mux.HandleFunc("POST /logout", handleLogout(auth))

	return mux
}

func handleIndex(auth *authState, upload uploadConfig) http.HandlerFunc {
	data, err := frontendFS.ReadFile("frontend/index.html")
	if err != nil {
		slog.Error("failed to read index.html", "error", err)
	}
	tmpl, err := template.New("index").Parse(string(data))
	if err != nil {
		slog.Error("failed to parse index.html template", "error", err)
	}

	type indexData struct {
		Version       string
		AuthEnabled   bool
		UploadEnabled bool
		MaxUploadSize int64
	}

	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := tmpl.Execute(w, indexData{
			Version:       "v" + version,
			AuthEnabled:   auth.enabled,
			UploadEnabled: upload.enabled,
			MaxUploadSize: upload.maxSize,
		}); err != nil {
			slog.Error("failed to render index.html", "error", err)
		}
	}
}

// fileContentSecurityPolicy is the Content-Security-Policy of the user files
// that /file/ and /preview/ serve (doc/SPEC.md, Section 4.6). The sandbox
// without allow-scripts stops scripts in HTML, XHTML, XML and SVG files, also
// when such a file is opened in a tab of its own or reached through a link.
// allow-same-origin keeps the document same-origin, so that the frontend can
// still inject the font and the drop guard into preview iframes; it never
// goes with allow-scripts. The fetch directives let the document load only
// inline styles and same-origin images, media and fonts, so it cannot send
// anything to another host.
const fileContentSecurityPolicy = "sandbox allow-same-origin; default-src 'none'; " +
	"style-src 'unsafe-inline'; img-src 'self' data:; media-src 'self'; font-src 'self'"

// setFileSecurityHeaders sets the headers that keep a user file served with
// the Content-Type ct from running as active content: nosniff, and
// fileContentSecurityPolicy for every type but PDF. PDF gets no policy
// because Chrome's PDF viewer does not render in a sandboxed document; the
// viewer does not run a PDF's content with catscope's origin.
func setFileSecurityHeaders(h http.Header, ct string) {
	h.Set("X-Content-Type-Options", "nosniff")
	mediaType, _, _ := strings.Cut(ct, ";")
	if strings.EqualFold(strings.TrimSpace(mediaType), "application/pdf") {
		return
	}
	h.Set("Content-Security-Policy", fileContentSecurityPolicy)
}

func handleFile(topDir string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		urlPath := r.PathValue("path")
		resolved, err := resolvePath(topDir, urlPath)
		if err != nil {
			if errors.Is(err, errPathOutsideTopDir) {
				http.Error(w, "Forbidden", http.StatusForbidden)
				return
			}
			http.NotFound(w, r)
			return
		}

		info, err := os.Stat(resolved)
		if err != nil || info.IsDir() {
			http.NotFound(w, r)
			return
		}

		ct := mimeTypeForFilePath(resolved)
		w.Header().Set("Content-Type", ct)
		setFileSecurityHeaders(w.Header(), ct)
		http.ServeFile(w, r, resolved)
	}
}

func handlePreview(topDir string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		urlPath := r.PathValue("path")
		resolved, err := resolvePath(topDir, urlPath)
		if err != nil {
			if errors.Is(err, errPathOutsideTopDir) {
				http.Error(w, "Forbidden", http.StatusForbidden)
				return
			}
			http.NotFound(w, r)
			return
		}

		info, err := os.Stat(resolved)
		if err != nil || info.IsDir() {
			http.NotFound(w, r)
			return
		}

		ext := strings.ToLower(filepath.Ext(resolved))

		if ext == ".eps" {
			pngData, err := convertEPSToPNG(resolved)
			if err != nil {
				if errors.Is(err, errImageMagickUnavailable) {
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(http.StatusNotImplemented)
					json.NewEncoder(w).Encode(map[string]string{
						"error":   "conversion_unavailable",
						"message": "ImageMagick is not installed. EPS preview is not available.",
					})
					return
				}
				slog.Error("EPS conversion failed", "path", resolved, "error", err)
				http.Error(w, "conversion failed", http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "image/png")
			setFileSecurityHeaders(w.Header(), "image/png")
			w.Write(pngData)
			return
		}

		if ext == ".svg" {
			w.Header().Set("Content-Type", "image/svg+xml")
			setFileSecurityHeaders(w.Header(), "image/svg+xml")
			http.ServeFile(w, r, resolved)
			return
		}

		ct := previewMIMETypeForFilePath(resolved)
		w.Header().Set("Content-Type", ct)
		setFileSecurityHeaders(w.Header(), ct)
		http.ServeFile(w, r, resolved)
	}
}

func handleSave(topDir string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		urlPath := r.PathValue("path")
		resolved, err := resolvePath(topDir, urlPath)
		if err != nil {
			if errors.Is(err, errPathOutsideTopDir) {
				http.Error(w, "Forbidden", http.StatusForbidden)
				return
			}
			http.NotFound(w, r)
			return
		}

		info, err := os.Stat(resolved)
		if err != nil || info.IsDir() {
			http.NotFound(w, r)
			return
		}

		filename := filepath.Base(resolved)
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
		w.Header().Set("X-Content-Type-Options", "nosniff")
		http.ServeFile(w, r, resolved)
	}
}

type dirEntry struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Type string `json:"type"`
	ID   string `json:"id"`
}

func handleLsdir(topDir string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		urlPath := r.PathValue("path")
		resolved, err := resolvePath(topDir, urlPath)
		if err != nil {
			if errors.Is(err, errPathOutsideTopDir) {
				http.Error(w, "Forbidden", http.StatusForbidden)
				return
			}
			http.NotFound(w, r)
			return
		}

		info, err := os.Stat(resolved)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		if !info.IsDir() {
			http.Error(w, "not a directory", http.StatusBadRequest)
			return
		}

		entries, err := os.ReadDir(resolved)
		if err != nil {
			slog.Error("readdir failed", "path", resolved, "error", err)
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}

		result := make([]dirEntry, 0, len(entries))
		for _, e := range entries {
			name := e.Name()
			// Temporary files of uploads in progress, or left behind by a
			// crash, are never shown.
			if strings.HasPrefix(name, uploadTempPrefix) {
				continue
			}
			relPath := filepath.Join(urlPath, name)
			relPath = filepath.ToSlash(relPath)

			entryType := "file"
			info, err := os.Stat(filepath.Join(resolved, name))
			if err != nil {
				continue
			}
			if info.IsDir() {
				entryType = "dir"
			}

			hash := md5.Sum([]byte(relPath))
			id := fmt.Sprintf("%x", hash)

			result = append(result, dirEntry{
				Name: name,
				Path: relPath,
				Type: entryType,
				ID:   id,
			})
		}

		sort.Slice(result, func(i, j int) bool {
			return strings.ToLower(result[i].Name) < strings.ToLower(result[j].Name)
		})

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(result)
	}
}

func handleAssets() http.HandlerFunc {
	sub, err := fs.Sub(frontendFS, "frontend")
	if err != nil {
		panic("failed to create sub filesystem: " + err.Error())
	}
	fileServer := http.FileServer(http.FS(sub))

	return func(w http.ResponseWriter, r *http.Request) {
		// Strip /assets/ prefix and serve from frontend FS
		r.URL.Path = strings.TrimPrefix(r.URL.Path, "/assets")
		fileServer.ServeHTTP(w, r)
	}
}
