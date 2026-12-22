package main

import (
	"io"
	"mime"
	"os"
	"path/filepath"
	"strings"
)

var customMIMETypes = map[string]string{
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".png":  "image/png",
	".gif":  "image/gif",
	".svg":  "image/svg+xml",
	".webp": "image/webp",
	".pdf":  "application/pdf",
	".eps":  "application/postscript",
	".html": "text/html; charset=utf-8",
	".htm":  "text/html; charset=utf-8",
	".css":  "text/css",
	".js":   "application/javascript",
	".json": "application/json",
	".xml":  "application/xml",
	".txt":  "text/plain; charset=utf-8",
	".csv":  "text/csv; charset=utf-8",
	".tsv":  "text/tab-separated-values; charset=utf-8",
	".log":  "text/plain; charset=utf-8",
	".md":   "text/plain; charset=utf-8",
	".yaml": "text/plain; charset=utf-8",
	".yml":  "text/plain; charset=utf-8",
	".toml": "text/plain; charset=utf-8",
}

// mimeTypeForFile returns the MIME type for a given filename.
func mimeTypeForFile(name string) string {
	ext := strings.ToLower(filepath.Ext(name))
	if ct, ok := customMIMETypes[ext]; ok {
		return ct
	}
	if ct := mime.TypeByExtension(ext); ct != "" {
		return ct
	}
	return "application/octet-stream"
}

// isTextFile returns true if the file extension indicates a text file
// that supports clipboard copy.
var textExtensions = map[string]bool{
	".txt": true, ".tsv": true, ".csv": true, ".log": true,
	".md": true, ".yaml": true, ".yml": true, ".toml": true,
	".json": true, ".xml": true, ".html": true, ".css": true, ".js": true,
}

func isTextFile(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	return textExtensions[ext]
}

// isImageFile returns true if the file extension is an image type.
var imageExtensions = map[string]bool{
	".jpg": true, ".jpeg": true, ".png": true, ".gif": true,
	".svg": true, ".webp": true, ".eps": true,
}

func isImageFile(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	return imageExtensions[ext]
}

// isLikelyText reads the first 8192 bytes of a file and returns true
// if the content appears to be printable text (ASCII/UTF-8).
func isLikelyText(filePath string) bool {
	f, err := os.Open(filePath)
	if err != nil {
		return false
	}
	defer f.Close()

	buf := make([]byte, 8192)
	n, err := f.Read(buf)
	if n == 0 || (err != nil && err != io.EOF) {
		return false
	}

	for _, b := range buf[:n] {
		if b >= 0x20 && b <= 0x7E {
			continue // printable ASCII
		}
		if b == 0x09 || b == 0x0A || b == 0x0D {
			continue // tab, LF, CR
		}
		if b >= 0x80 {
			continue // high bytes (UTF-8 multibyte)
		}
		// NUL or other control character → binary
		return false
	}
	return true
}

// isBrowserRenderable returns true if the MIME type is natively renderable
// by browsers (text, images, PDF, and common application types).
func isBrowserRenderable(ct string) bool {
	base := ct
	if i := strings.Index(ct, ";"); i != -1 {
		base = strings.TrimSpace(ct[:i])
	}
	if strings.HasPrefix(base, "text/") || strings.HasPrefix(base, "image/") {
		return true
	}
	switch base {
	case "application/pdf", "application/json", "application/xml", "application/javascript":
		return true
	}
	return false
}

// mimeTypeForFilePath returns the MIME type for a file, using extension-based
// lookup first, then falling back to content-based text detection for types
// that browsers would not render inline.
func mimeTypeForFilePath(path string) string {
	ct := mimeTypeForFile(path)
	if !isBrowserRenderable(ct) && isLikelyText(path) {
		return "text/plain; charset=utf-8"
	}
	return ct
}

// previewSourceExtensions are the markup extensions that /preview/ serves as
// plain text, so that the raw view of a preview window shows the source of
// such a file instead of running it as a document (doc/SPEC.md, Section 5.2).
// The decision is made by extension alone and never depends on
// isLikelyText, so a control character in the content cannot bring back the
// markup type. SVG is not listed: the preview shows it in an <img> element,
// which does not run scripts.
var previewSourceExtensions = map[string]bool{
	".html":  true,
	".htm":   true,
	".shtml": true,
	".xhtml": true,
	".xhtm":  true,
	".xht":   true,
	".xml":   true,
	".xsl":   true,
	".xslt":  true,
}

// previewMIMETypeForFilePath returns the Content-Type that /preview/ uses
// for a file: text/plain for the markup in previewSourceExtensions, and the
// type of mimeTypeForFilePath for everything else.
func previewMIMETypeForFilePath(path string) string {
	if previewSourceExtensions[strings.ToLower(filepath.Ext(path))] {
		return "text/plain; charset=utf-8"
	}
	return mimeTypeForFilePath(path)
}
