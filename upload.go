package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// defaultMaxUploadSize is the default per-file upload limit (100 MB).
const defaultMaxUploadSize = 100 << 20

// uploadTempPrefix starts the name of every temporary file the upload
// endpoint writes. Names with this prefix are rejected as upload names and
// hidden from /api/lsdir/.
const uploadTempPrefix = ".catscope-upload-"

// maxRenameAttempts bounds the numbered names tried for conflict=rename.
const maxRenameAttempts = 10000

// uploadConfig holds the settings of the upload endpoint.
type uploadConfig struct {
	enabled bool
	maxSize int64 // per-file limit in bytes; 0 means no limit
}

// Conflict policies accepted in the conflict query parameter.
const (
	conflictFail      = "fail"
	conflictRename    = "rename"
	conflictOverwrite = "overwrite"
)

// uploadError is an error that the upload handler reports to the client
// with an HTTP status, a machine-readable code and a human-readable message.
type uploadError struct {
	status  int
	code    string
	message string
	err     error // underlying error, logged but not sent to the client
}

func (e *uploadError) Error() string {
	if e.err != nil {
		return fmt.Sprintf("%s: %s: %v", e.code, e.message, e.err)
	}
	return e.code + ": " + e.message
}

func (e *uploadError) Unwrap() error { return e.err }

// parseSize parses a --max-upload-size value. A plain number is a byte
// count. The suffixes K, KB, M, MB, G and GB (case-insensitive) multiply by
// powers of 1024. "0" means no limit. Negative, fractional and unknown
// values are errors.
func parseSize(s string) (int64, error) {
	v := strings.TrimSpace(s)
	i := 0
	for i < len(v) && v[i] >= '0' && v[i] <= '9' {
		i++
	}
	if i == 0 {
		return 0, fmt.Errorf("invalid size %q: expected a number of bytes, optionally followed by KB, MB or GB", s)
	}
	n, err := strconv.ParseInt(v[:i], 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid size %q: %w", s, err)
	}
	var mult int64
	switch strings.ToUpper(strings.TrimSpace(v[i:])) {
	case "":
		mult = 1
	case "K", "KB":
		mult = 1 << 10
	case "M", "MB":
		mult = 1 << 20
	case "G", "GB":
		mult = 1 << 30
	default:
		return 0, fmt.Errorf("invalid size %q: unknown unit %q (use KB, MB or GB)", s, strings.TrimSpace(v[i:]))
	}
	if n > 0 && n > (1<<63-1)/mult {
		return 0, fmt.Errorf("invalid size %q: too large", s)
	}
	return n * mult, nil
}

// formatSize renders a byte count with 1024-based units for messages.
func formatSize(n int64) string {
	units := []struct {
		size int64
		name string
	}{{1 << 30, "GB"}, {1 << 20, "MB"}, {1 << 10, "KB"}}
	for _, u := range units {
		if n >= u.size {
			if n%u.size == 0 {
				return fmt.Sprintf("%d %s", n/u.size, u.name)
			}
			return fmt.Sprintf("%.1f %s", float64(n)/float64(u.size), u.name)
		}
	}
	return fmt.Sprintf("%d bytes", n)
}

// validateUploadName checks a file name given in the name query parameter.
// Only a base name is accepted: it must not be empty, ".", "..", contain
// "/", "\" or NUL, or start with uploadTempPrefix. Names that merely contain
// ".." (notes..old.txt) are allowed.
func validateUploadName(name string) error {
	switch {
	case name == "":
		return errors.New("file name is empty")
	case name == "." || name == "..":
		return fmt.Errorf("file name %q is not allowed", name)
	case strings.ContainsAny(name, "/\\\x00"):
		return errors.New("file name must not contain '/', '\\' or NUL")
	case strings.HasPrefix(name, uploadTempPrefix):
		return fmt.Errorf("file names starting with %q are reserved", uploadTempPrefix)
	}
	return nil
}

// numberedName returns name with " (n)" inserted before its extension, as
// given by filepath.Ext: main.go becomes "main (1).go" and archive.tar.gz
// becomes "archive.tar (1).gz". A name that starts with "." and has no other
// "." (.bashrc) has no extension and becomes ".bashrc (1)".
func numberedName(name string, n int) string {
	ext := filepath.Ext(name)
	if ext == name {
		ext = ""
	}
	return fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(name, ext), n, ext)
}

// writeJSON writes v as a JSON response with the given status.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Debug("failed to write JSON response", "error", err)
	}
}

// writeUploadError writes e as {"error": code, "message": message}.
func writeUploadError(w http.ResponseWriter, e *uploadError) {
	writeJSON(w, e.status, map[string]string{"error": e.code, "message": e.message})
}

// handleUpload serves POST /api/upload/{dir...}?name=NAME&conflict=POLICY.
// The request body is the raw file content. Checks run in this order:
// upload enabled, Origin, Content-Type, Content-Length, destination
// directory, name and conflict policy. The body is streamed to a temporary
// file in the destination directory, which is then linked or renamed to its
// final name, so a failed upload never leaves a partial file under the
// requested name.
func handleUpload(topDir string, cfg uploadConfig) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !cfg.enabled {
			writeUploadError(w, &uploadError{
				status:  http.StatusForbidden,
				code:    "upload_disabled",
				message: "File upload is disabled. Start catscope with a password and enable upload to use it.",
			})
			return
		}

		// The session cookie is SameSite=Strict, which does not tell ports
		// apart, so a page on another port of the same host would still
		// send it. Requiring Origin to match Host closes that gap.
		if !sameOrigin(r) {
			slog.Warn("rejected upload whose Origin does not match Host; a reverse proxy must pass the original Host header",
				"origin", r.Header.Get("Origin"), "host", r.Host, "remote", r.RemoteAddr)
			writeUploadError(w, &uploadError{
				status:  http.StatusForbidden,
				code:    "origin_mismatch",
				message: "The request's Origin does not match its Host.",
			})
			return
		}

		// Requiring application/octet-stream means that a page on another
		// site cannot send the request without a CORS preflight, which
		// catscope never answers.
		mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || !strings.EqualFold(mediaType, "application/octet-stream") {
			writeUploadError(w, &uploadError{
				status:  http.StatusUnsupportedMediaType,
				code:    "unsupported_media_type",
				message: "The request body must be sent with Content-Type: application/octet-stream.",
			})
			return
		}

		if cfg.maxSize > 0 && r.ContentLength > cfg.maxSize {
			writeUploadError(w, tooLargeError(cfg.maxSize))
			return
		}

		dir, uerr := resolveUploadDir(topDir, r.PathValue("dir"))
		if uerr != nil {
			writeUploadError(w, uerr)
			return
		}

		q := r.URL.Query()
		name := q.Get("name")
		if err := validateUploadName(name); err != nil {
			writeUploadError(w, &uploadError{
				status:  http.StatusBadRequest,
				code:    "invalid_name",
				message: "Invalid file name: " + err.Error() + ".",
			})
			return
		}
		conflict := q.Get("conflict")
		switch conflict {
		case "":
			conflict = conflictFail
		case conflictFail, conflictRename, conflictOverwrite:
		default:
			writeUploadError(w, &uploadError{
				status:  http.StatusBadRequest,
				code:    "invalid_conflict",
				message: `The conflict parameter must be "rename", "overwrite" or "fail".`,
			})
			return
		}

		var body io.Reader = r.Body
		if cfg.maxSize > 0 {
			body = http.MaxBytesReader(w, r.Body, cfg.maxSize)
		}

		saved, size, uerr := saveUpload(dir, name, conflict, body, cfg.maxSize)
		if uerr != nil {
			if uerr.status >= 500 {
				slog.Error("upload failed", "dir", dir, "name", name, "error", uerr)
			} else {
				slog.Info("upload rejected", "dir", dir, "name", name, "error", uerr)
			}
			writeUploadError(w, uerr)
			return
		}

		rel, err := filepath.Rel(topDir, filepath.Join(dir, saved))
		if err != nil {
			// dir is inside topDir, so Rel cannot fail; fall back to the name.
			rel = saved
		}
		slog.Info("uploaded file", "path", rel, "size", size, "conflict", conflict, "remote", r.RemoteAddr)
		writeJSON(w, http.StatusCreated, map[string]string{
			"name": saved,
			"path": filepath.ToSlash(rel),
		})
	}
}

func tooLargeError(maxSize int64) *uploadError {
	return &uploadError{
		status:  http.StatusRequestEntityTooLarge,
		code:    "file_too_large",
		message: "The file exceeds the upload size limit of " + formatSize(maxSize) + ".",
	}
}

// resolveUploadDir resolves the destination directory like the other
// endpoints do (filepath.Abs + filepath.EvalSymlinks): 403 outside topDir,
// 404 when missing, 400 when it is not a directory.
func resolveUploadDir(topDir, urlPath string) (string, *uploadError) {
	dir, err := resolvePath(topDir, urlPath)
	if err != nil {
		if errors.Is(err, errPathOutsideTopDir) {
			return "", &uploadError{
				status:  http.StatusForbidden,
				code:    "forbidden",
				message: "The destination is outside the served directory.",
			}
		}
		return "", &uploadError{
			status:  http.StatusNotFound,
			code:    "not_found",
			message: "The destination directory does not exist.",
			err:     err,
		}
	}
	info, err := os.Stat(dir)
	if err != nil {
		return "", &uploadError{
			status:  http.StatusNotFound,
			code:    "not_found",
			message: "The destination directory does not exist.",
			err:     err,
		}
	}
	if !info.IsDir() {
		return "", &uploadError{
			status:  http.StatusBadRequest,
			code:    "not_a_directory",
			message: "The destination is not a directory.",
		}
	}
	return dir, nil
}

// errorReader records the first error other than io.EOF returned by r, so
// that a failed copy can be attributed to the request body rather than to
// the file being written.
type errorReader struct {
	r   io.Reader
	err error
}

func (e *errorReader) Read(p []byte) (int, error) {
	n, err := e.r.Read(p)
	if err != nil && err != io.EOF && e.err == nil {
		e.err = err
	}
	return n, err
}

// isNoSpace reports whether err means the disk or the quota is full.
func isNoSpace(err error) bool {
	return errors.Is(err, syscall.ENOSPC) || errors.Is(err, syscall.EDQUOT)
}

// writeFailure maps an error from writing or placing a file to an
// uploadError: 507 when the disk is full, 400 when the name is too long,
// 500 otherwise.
func writeFailure(err error) *uploadError {
	switch {
	case isNoSpace(err):
		return &uploadError{
			status:  http.StatusInsufficientStorage,
			code:    "insufficient_storage",
			message: "There is not enough space on the server's disk.",
			err:     err,
		}
	case errors.Is(err, syscall.ENAMETOOLONG):
		return &uploadError{
			status:  http.StatusBadRequest,
			code:    "invalid_name",
			message: "Invalid file name: the name is too long.",
			err:     err,
		}
	}
	return &uploadError{
		status:  http.StatusInternalServerError,
		code:    "write_failed",
		message: "The server could not save the file.",
		err:     err,
	}
}

// createUploadTemp creates an empty temporary file in dir whose name starts
// with uploadTempPrefix. Unlike os.CreateTemp, which uses mode 0600, the
// file is opened with mode 0666 so that the process umask (and any default
// ACL of dir) applies, as for any other newly created file.
func createUploadTemp(dir string) (*os.File, error) {
	for i := 0; i < 100; i++ {
		b := make([]byte, 8)
		if _, err := rand.Read(b); err != nil {
			return nil, fmt.Errorf("failed to generate a temporary name: %w", err)
		}
		path := filepath.Join(dir, uploadTempPrefix+hex.EncodeToString(b))
		f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o666)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		return f, err
	}
	return nil, errors.New("failed to create a unique temporary file")
}

// saveUpload streams body into a temporary file in dir and places it under
// name according to conflict. It returns the saved name and the number of
// bytes written. The temporary file is removed on every error, including a
// body that ends early because the client disconnected.
func saveUpload(dir, name, conflict string, body io.Reader, maxSize int64) (string, int64, *uploadError) {
	target := filepath.Join(dir, name)

	// Lstat, not Stat: a symbolic link under the name is replaced as a
	// link, whatever it points to.
	existing, err := os.Lstat(target)
	switch {
	case err == nil && existing.IsDir() && conflict != conflictRename:
		return "", 0, &uploadError{
			status:  http.StatusConflict,
			code:    "is_directory",
			message: fmt.Sprintf("A directory named %q already exists.", name),
		}
	case err == nil && conflict == conflictFail:
		return "", 0, existsError(name)
	case err != nil && !errors.Is(err, fs.ErrNotExist):
		return "", 0, writeFailure(err)
	}

	tmp, err := createUploadTemp(dir)
	if err != nil {
		return "", 0, writeFailure(err)
	}
	tmpPath := tmp.Name()
	keep := false
	defer func() {
		if !keep {
			if err := os.Remove(tmpPath); err != nil && !errors.Is(err, fs.ErrNotExist) {
				slog.Warn("failed to remove temporary upload file", "path", tmpPath, "error", err)
			}
		}
	}()

	src := &errorReader{r: body}
	size, err := io.Copy(tmp, src)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		var maxErr *http.MaxBytesError
		switch {
		case errors.As(src.err, &maxErr):
			return "", 0, tooLargeError(maxSize)
		case src.err != nil:
			return "", 0, &uploadError{
				status:  http.StatusBadRequest,
				code:    "incomplete_body",
				message: "The request body could not be read to the end.",
				err:     src.err,
			}
		}
		return "", 0, writeFailure(err)
	}

	if conflict == conflictOverwrite {
		// Keep the permissions of the file being replaced. A symbolic link
		// (mode 0777) is replaced by a new file with the default mode.
		if existing != nil && existing.Mode().IsRegular() {
			if err := os.Chmod(tmpPath, existing.Mode().Perm()); err != nil {
				return "", 0, writeFailure(err)
			}
		}
		if err := os.Rename(tmpPath, target); err != nil {
			if info, serr := os.Lstat(target); serr == nil && info.IsDir() {
				return "", 0, &uploadError{
					status:  http.StatusConflict,
					code:    "is_directory",
					message: fmt.Sprintf("A directory named %q already exists.", name),
				}
			}
			return "", 0, writeFailure(err)
		}
		keep = true
		return name, size, nil
	}

	candidates := 1
	if conflict == conflictRename {
		candidates = maxRenameAttempts
	}
	for i := 0; i < candidates; i++ {
		saved := name
		if i > 0 {
			saved = numberedName(name, i)
		}
		err := placeNoReplace(tmpPath, filepath.Join(dir, saved))
		if err == nil {
			return saved, size, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return "", 0, writeFailure(err)
		}
	}
	return "", 0, existsError(name)
}

func existsError(name string) *uploadError {
	return &uploadError{
		status:  http.StatusConflict,
		code:    "file_exists",
		message: fmt.Sprintf("A file named %q already exists.", name),
	}
}

// placeNoReplace gives the content of the temporary file tmpPath the name
// target without replacing an existing entry; it returns an error matching
// fs.ErrExist when target exists. It uses a hard link, which fails
// atomically when target exists. On file systems without hard links it
// falls back to creating target with O_EXCL and copying the content. The
// caller removes tmpPath afterwards.
func placeNoReplace(tmpPath, target string) error {
	err := linkFile(tmpPath, target)
	if err == nil || errors.Is(err, fs.ErrExist) || !linkUnsupported(err) {
		return err
	}
	return copyExclusive(tmpPath, target)
}

// linkFile creates a hard link. It is a variable so that tests can simulate
// a file system without hard links.
var linkFile = os.Link

// linkUnsupported reports whether an os.Link error means that the file
// system does not support hard links (vfat returns EPERM, some FUSE file
// systems ENOSYS or EOPNOTSUPP).
func linkUnsupported(err error) bool {
	return errors.Is(err, syscall.EPERM) || errors.Is(err, syscall.ENOTSUP) ||
		errors.Is(err, syscall.EOPNOTSUPP) || errors.Is(err, syscall.ENOSYS)
}

// copyExclusive creates target with O_EXCL and copies tmpPath into it. A
// partially written target is removed on error.
func copyExclusive(tmpPath, target string) (err error) {
	src, err := os.Open(tmpPath)
	if err != nil {
		return err
	}
	defer src.Close()

	dst, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o666)
	if err != nil {
		return err
	}
	_, err = io.Copy(dst, src)
	if cerr := dst.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		if rerr := os.Remove(target); rerr != nil {
			slog.Warn("failed to remove partially written upload", "path", target, "error", rerr)
		}
	}
	return err
}
