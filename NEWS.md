# Catscope Release Notes

## v2.5.0 (2026-12-23)

Drag-and-drop file upload, DNS rebinding protection, login rate limiting, startup password rules, blocking of scripts in previewed files, and hardened release builds.

### Features

- Drag-and-drop file upload (#0031)
  - Drop files on a directory row to upload into it, on a file row to upload into that file's directory, or on the blank part of the tree to upload to the top
  - Drop files on the window area, or click the new **Upload** button in the header, to open an upload dialog with a file list, a destination tree, and a choice for existing names (rename, overwrite or skip)
  - Progress toast with abort, size limit check before sending, and a message for dropped folders (folders are not uploaded)
  - New `POST /api/upload/` endpoint, usable from `curl` with a session cookie
- Upload is off by default and needs password authentication: after the password prompt, catscope asks `Enable file upload? [y/N]`. New options `--allow-upload` (enable without asking) and `--max-upload-size SIZE` (default `100MB`, `0` for no limit) (#0031)
- New `--allowed-host NAME` option to accept extra host names in the `Host` header, for fully qualified domain names and reverse proxies (#0032)
- The startup password prompt now says what the password is for: `New password for the catscope login page:` (#0040)
- EPS preview works with ImageMagick 7, which installs only the `magick` command (#0057)
- Browser tabs show a favicon, the cat face `=^..^=` of the startup banner, on the main page and the login page. Browsers no longer request `/favicon.ico`, which returned 404 (#0079)

### Security

- Validate the `Host` header on every request and return `403 Forbidden` unless it is an IP address, `localhost` (or `*.localhost`), this machine's host name, the `--bind` name, or an `--allowed-host` name. This prevents DNS rebinding attacks from reading files through the browser (#0032)
- Check the `Origin` of WebSocket connections and upload requests against `Host`; WebSocket connections from other sites are no longer accepted (#0032)
- Rate-limit failed logins per client address: after 5 consecutive failures, each further attempt waits 1 second, doubling up to 5 minutes. The login page shows `429` waits with a countdown (#0034)
- Require a minimum password strength at startup: at least 8 characters, with at least one letter, one digit and one symbol, printable ASCII only. catscope names the unmet rules and asks again, up to three times (#0039)
- Scripts in untrusted HTML, XHTML, XML and SVG files no longer run with catscope's origin, where they could read the served files and, with upload enabled, write files (#0042)
  - `/file/` and `/preview/` responses carry `Content-Security-Policy: sandbox allow-same-origin`, which blocks scripts and requests to other sites, and `X-Content-Type-Options: nosniff`. PDF gets `nosniff` only
  - The raw preview (`/preview/`) serves HTML and XML files as `text/plain` source
  - The Markdown preview (`/render/`) loads images only from catscope and `data:` URLs
- Updated `golang.org/x/net` from v0.26.0 to v0.65.0, fixing GO-2025-3595 in the HTML parser used to sanitize Markdown (#0057)
- Release binaries are built with Go 1.27.5, which carries the latest standard library security fixes; `govulncheck` reports no vulnerabilities (#0057, #0076)
- Each release publishes `SHA256SUMS`, and `scripts/install.sh` checks the download against it. The installer downloads to a temporary file and replaces the binary only after the check (#0074)

### Behavior Changes

- Opening catscope by a name other than an IP address, `localhost` or the machine's host name now returns `403` until the name is given with `--allowed-host`. Reverse proxies must pass the original `Host` header
- Passwords that were accepted before (short, or without a digit or symbol) are now rejected at startup
- The raw preview shows `.html`, `.htm`, `.shtml`, `.xhtml`, `.xhtm`, `.xht`, `.xml`, `.xsl` and `.xslt` files as source text instead of rendering them. HTML reports that need scripts do not work in catscope, even when their URL is opened directly (#0042)
- The Markdown preview no longer shows images from other sites, and its external links open in a new tab (#0042)
- Building from source needs Go 1.26 or later (was 1.25). The `toolchain` line in `go.mod` selects Go 1.27.5, which Go 1.21 or later downloads automatically (#0057, #0076)
- Release binaries are statically linked (`CGO_ENABLED=0`) and built with `-trimpath` (#0074)
- `scripts/install.sh` installs on linux/amd64 only and exits with an error elsewhere, instead of trying arm64 and macOS downloads that do not exist (#0074)

### Developer Experience

- New e2e tests: file upload with a password-protected test server (21 tests), login and rate limit (4 tests), scripts in previewed files (17 tests), favicon (2 tests)
- New Go unit tests: `upload_test.go`, `hostcheck_test.go`, `main_test.go`, and more cases in `auth_test.go`
- `examples/` is now a separate Go module so that `go vet ./...` and `go test ./...` pass (#0036)
- Fixed the font-selector e2e test that always timed out (#0037)
- Formatted `render_test.go` with `gofmt`; `make lint` is now required before committing (#0038)
- New `make vuln` (runs `govulncheck`) and `make tidy-check` targets; removed unused code in `mimetype.go` and `upload.go` (#0057)
- The release script checks for a clean working tree, the `master` branch, a pushed `HEAD`, passing `make lint test`, and the latest Go patch release before tagging. It no longer edits `VERSION` (#0074)
- Moved issue tracking to the ticket plugin format in `doc/issues/`

## v2.4.0 (2026-04-18)

Pretty-print preview, window management overhaul, bundled coding fonts, and password authentication.

### Features

- `/render/` endpoint for pretty-printed file preview: Markdown (with GFM table support), JSON pretty-print, syntax highlighting via Chroma, YAML passthrough (#0003)
- Raw/pretty toggle button on text preview windows with SVG code icon (#0003, #0015)
- Password authentication with auto-generated token and `--no-password` opt-out
- Sidebar resize handle with min/max width constraints (#0008)
- Window grid snap with 50px grid and toggle button (#0007)
- Workspace management buttons: "Close All" and "Tile Windows" for arranging open previews (#0004)
- Font selector with three bundled coding webfonts: Fira Code, Ubuntu Mono, Victor Mono (#0005)
- ASCII art startup banner with `--quiet` flag to suppress it (#0010)
- Improved install script with root/XDG/`CATSCOPE_INSTALL_DIR` destination priority (#0009)

### Bug Fixes

- Apply font changes to already-open preview windows (#0019)
- Enable GFM extensions so Markdown tables render correctly (#0017)

### Developer Experience

- Bundled `THIRD_PARTY_LICENSES` file for included webfonts (#0013)
- New e2e tests: render toggle, grid snap, sidebar resize, workspace actions, font selector (22 tests across 5 files)
- New Go unit tests: `render_test.go` (10 tests), `banner_test.go`
- Added `examples/` directory with sample files for manual testing (#0011)
- Issue tracking framework in `doc/issues/`

## v2.3.0 (2026-03-30)

File tree stability and display version in header.

### Features

- Display version number in the page header
- CSV/TSV table viewer with sortable columns and striped rows

### Bug Fixes

- Preserve expanded directory state when the file tree is refreshed via WebSocket (e.g., when a file is created or deleted in an open directory)
- Gracefully handle deletion of an expanded directory without JS errors
- Guard against non-JSON API responses for deleted directories

### Developer Experience

- New e2e tests for expanded directory state preservation (2 tests)

## v2.2.0 (2026-03-25)

New CLI options, content-based text detection, and self-update support.

### Features

- `--directory` (`-C`) option to specify the directory to serve files from
- `--system-update` option to self-update the binary in-place from GitHub Releases
- Content-based text detection for unknown file extensions: files with unrecognized or non-renderable MIME types (e.g., `.sql`, `.conf`, `Makefile`, `Dockerfile`) are inspected and served as `text/plain` if the content is printable text
- Clipboard copy button now works for any file the server detects as text, not just hardcoded extensions

### Bug Fixes

- Fixed `.sql` and other non-renderable MIME types (e.g., `application/sql`) being downloaded instead of previewed as text

### Developer Experience

- Added `lsof` and `iproute2` (`ss`) to dev container
- Added Playwright Chromium browser installation to Dockerfile
- Made e2e test port configurable via `CATSCOPE_TEST_PORT` environment variable
- New e2e tests for unknown extension handling (6 tests)

## v2.1.0 (2026-03-25)

WebSocket directory auto-refresh and developer tooling improvements.

### Features

- WebSocket-based directory auto-refresh: directory tree updates automatically when files are added, removed, or renamed
- Makefile for build, test, lint, and release tasks
- Release script (`scripts/create-release.sh`) for streamlined release creation

### Developer Experience

- Dev container mounts host git and gh config for seamless GitHub access
- Reorganized devcontainer scripts and settings into `etc/` directory
- Documented required GitHub token permissions for `gh release create`

## v2.0.0 (2026-03-24)

Initial Go rewrite of Catscope.

### Features

- Web-based file browser serving files from the current directory
- Single binary distribution with all frontend assets embedded via `go:embed`
- Directory tree with expand/collapse, hidden file support, and refresh
- File preview windows: images (JPEG, PNG, GIF, WebP, SVG), PDF, text files
- EPS preview via optional ImageMagick conversion with DPI upscaling
- Draggable, resizable preview windows with z-index management
- Clipboard copy for text files with toast notifications
- Real-time file change notifications via WebSocket (fsnotify)
- Download files via `/save/` endpoint
- Path traversal prevention with symlink-aware security validation
- CLI options: `--bind` (`-o`), `--port` (`-p`), `--version` (`-v`)
- Custom MIME type mapping for common file extensions
- Vanilla JS frontend with zero external dependencies

### Tech Stack

- Go 1.22+ with `net/http` ServeMux pattern matching
- `nhooyr.io/websocket` for WebSocket
- `github.com/fsnotify/fsnotify` for file watching
- Playwright integration tests (22 tests)
- Go unit tests (27 tests)
