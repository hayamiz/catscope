# Catscope v2 Specification

> **Implementation Status Legend**: Sections are marked with status indicators:
> - ✅ = Fully implemented and tested
> - ⚠️ = Partially implemented
> - ❌ = Not yet implemented

## 1. Overview ✅

Catscope v2 is a web-based file browser that runs on remote environments such as development servers, allowing users to browse files (images, PDF, SVG, text, etc.) from a web browser.

It can be distributed as a single binary and operates without any external tool dependencies.

- **Language**: Go
- **License**: MIT
- **Supported Platforms**: Linux amd64 (additional platforms may be added in the future)
- **Distribution**: Single binary (all frontend assets embedded via `go:embed`)
- **External Dependencies**: None (ImageMagick is optionally required for EPS conversion only)
- **Repository**: `github.com/hayamiz/catscope`

---

## 2. Command-Line Interface ✅

### 2.1 Usage ✅

```
catscope [options]
```

Starts the server and makes files under the current directory browsable via a web browser.

### 2.2 Options ✅

| Option | Short | Default | Description | Status |
|---|---|---|---|---|
| `--bind ADDRESS` | `-o` | `127.0.0.1` | IP address to bind to | ✅ |
| `--port PORT` | `-p` | `4567` | Port number to listen on | ✅ |
| `--directory DIR` | `-C` | `.` (current directory) | Directory to serve files from | ✅ |
| `--version` | `-v` | - | Display version and exit | ✅ |
| `--system-update` | - | - | Self-update the binary to the latest release (see Section 12) | ✅ |
| `--no-password` | - | - | Skip password authentication (server starts without prompting for a password) | ✅ |
| `--quiet` | `-q` | - | Suppress the startup ASCII art banner | ✅ |
| `--allowed-host NAME[,NAME...]` | - | - | Host name to accept in the `Host` header in addition to IP addresses, `localhost` and the machine's host name (see Section 4.3). Accepts a comma-separated list and may be repeated | ✅ |
| `--allow-upload` | - | - | Enable file upload without asking at startup (see Section 2.5). Cannot be combined with `--no-password` | ✅ |
| `--max-upload-size SIZE` | - | `100MB` | Maximum size of one uploaded file (see Section 2.5) | ✅ |

### 2.3 Root Directory ✅

By default, the absolute path of the current working directory at server startup (with symlinks resolved) becomes the root directory for file serving (`TOP_DIR`). If the `--directory` (`-C`) option is specified, the given directory is used instead. In either case, the path is canonicalized via `filepath.Abs` + `filepath.EvalSymlinks`. If the specified directory does not exist or is not a directory, the server prints an error and exits with a non-zero status. All file paths are handled as relative paths from `TOP_DIR`.

### 2.4 Startup Output ✅

When stderr is a terminal and `--quiet` is not set, an ASCII art banner is printed to stderr before the informational output. The following information is then printed to stdout:

```
Catscope v2.x.x
Serving files from: /path/to/top_dir
Listening on: http://127.0.0.1:4567
Upload: disabled
```

The last line is `Upload: enabled` or `Upload: disabled` (see Section 2.5).

### 2.5 Enabling File Upload ✅

File upload (Section 3.6, Section 7.8) is disabled by default. It is enabled in one of two ways:

- `--allow-upload` is given. No question is asked.
- After the password prompt (`New password for the catscope login page:` and `Confirm new password:`; see Section 4.2), the server asks `Enable file upload? [y/N]: ` on stderr and reads one line from stdin. Only `y` or `yes` (case-insensitive, surrounding whitespace ignored) enable upload; any other answer, an empty line or the end of input disables it. The question is asked only after a password has been accepted, which always happens on a terminal.

With `--no-password`, upload is always disabled: anyone who can reach the server could otherwise write files.

**Errors at startup** (checked before the password prompt; the server prints the error and exits with status 1):

- `--no-password` together with `--allow-upload`: `Error: --allow-upload cannot be used with --no-password`
- A `--max-upload-size` value that cannot be read

The password prompt that follows does not stop the server at the first mistake. An empty password, a password that breaks the password rules (at least 8 printable ASCII characters, including a letter, a digit and a symbol) or a confirmation that does not match makes it ask again, for at most three rounds; only a failed third round exits with status 1. A password that cannot be read exits with status 1 at once. See Section 4.2.

**`--max-upload-size` values**: A plain number is a number of bytes. The suffixes `K`/`KB`, `M`/`MB` and `G`/`GB` (case-insensitive) multiply by 1024, 1024² and 1024³ (`500MB` = 524,288,000 bytes). `0` means no limit. Negative numbers, fractions (`1.5GB`) and other units are errors. The limit applies to each file and is separate from the 10 MB limit of `/render/`.

---

## 3. HTTP API ✅

### 3.1 Main Page ✅

#### `GET /`

Returns the file browser SPA (Single Page Application).

- **Response**: HTML
- **Content-Type**: `text/html; charset=utf-8`
- **Content**: `index.html` embedded via `go:embed`. All CSS/JS are served inline or as separate assets

### 3.2 File Serving Endpoints ✅

#### `GET /file/{path...}`

Returns the specified file as-is (raw data).

- **Path Resolution**: Resolves `{path}` relative to `TOP_DIR` (see "4. Path Resolution and Security" for details)
- **Content-Type**: MIME type based on file extension (see "5. MIME Type Mapping" for details)
- **X-Content-Type-Options**: `nosniff`
- **Content-Security-Policy**: `sandbox allow-same-origin; default-src 'none'; style-src 'unsafe-inline'; img-src 'self' data:; media-src 'self'; font-src 'self'`, for every file except PDF (`application/pdf`), which gets no Content-Security-Policy (see Section 4.6). An HTML or SVG file opened in a tab of its own is still rendered, but its scripts do not run and it loads nothing from other hosts
- **Response**: Streams the raw file data
- **Errors**:
  - Path points outside `TOP_DIR`: `403 Forbidden`
  - File does not exist: `404 Not Found`

#### `GET /preview/{path...}`

Returns preview data for a file.

- **Path Resolution**: Same as `/file/`
- **For EPS files** (optional conversion):
  1. Check for ImageMagick: the `magick` command (ImageMagick 7) if it is on `PATH`, otherwise both the legacy `convert` and `identify` commands
  2. If available:
     a. Get image dimensions (width x height) using the `identify` command (`magick identify` when `magick` is used)
     b. If pixel count is below the threshold (524,288 = 1024x1024/2), increase DPI for upscaling
        - Formula: `dpi = floor(72 × sqrt(524288 / (width × height)))`
     c. Convert to PNG using `convert [-density {dpi}] "{path}" png:-` (`magick convert ...` when `magick` is used) and return
     d. Content-Type: `image/png`, with the same `X-Content-Type-Options` and Content-Security-Policy as `/file/`
  3. If not available:
     - Content-Type: `application/json`
     - Response: `{"error": "conversion_unavailable", "message": "ImageMagick is not installed. EPS preview is not available."}`
     - Status Code: `501 Not Implemented`
- **For SVG files**: The file content is served unchanged (Content-Type: `image/svg+xml`), with the same `X-Content-Type-Options` and Content-Security-Policy as `/file/`. The preview window shows SVG in an `<img>` element, where scripts never run; the Content-Security-Policy covers an SVG file opened in a tab of its own
- **For markup files** (`.html`, `.htm`, `.shtml`, `.xhtml`, `.xhtm`, `.xht`, `.xml`, `.xsl`, `.xslt`): Returns the raw data as `text/plain; charset=utf-8`, so that the raw view shows the source (see Section 5.2)
- **For other files**: Returns raw data, same as `/file/`, with the same headers (no Content-Security-Policy for PDF)

#### `GET /save/{path...}`

Returns the file for download.

- **Path Resolution**: Same as `/file/`
- **Content-Type**: `application/octet-stream`
- **Content-Disposition**: `attachment; filename="{filename}"`
- **X-Content-Type-Options**: `nosniff`
- **Response**: Raw file data

#### `GET /render/{path...}`

Returns a pretty-printed/rendered view of a text file as HTML.

- **Path Resolution**: Same as `/file/`
- **Content-Type**: `text/html; charset=utf-8`
- **X-Content-Type-Options**: `nosniff` (prevents browsers from MIME-sniffing the response, ensuring XML and other markup files are rendered as HTML rather than being reinterpreted based on URL extension)
- **Content-Security-Policy**: `default-src 'none'; style-src 'unsafe-inline'; img-src 'self' data:; font-src 'self'; base-uri 'none'; form-action 'none'` (see Section 4.6). No scripts run, and the page loads only inline styles and same-origin images and fonts: images on other hosts (`http:` and `https:` images in Markdown, such as README badges) are not loaded. The policy has no `sandbox` directive, so links with `target="_blank"` open a new tab
- **File size limit**: 10 MB. Files exceeding this limit return `413 Request Entity Too Large` with a JSON error body: `{"error": "file_too_large", "message": "..."}`
- **Rendering by file type**:
  - Markdown (`.md`): Converted to HTML via goldmark with GFM (GitHub Flavored Markdown) extensions enabled (tables, strikethrough, autolinks, task lists), sanitized via bluemonday's UGC policy (XSS prevention). Every link gets `rel="nofollow noreferrer"`. Links with a full URL (`https://...`) also get `target="_blank"` and `noopener`, so they open in a new tab; relative links (`docs/setup.md`, `/file/report.html`) open inside the preview iframe, where the target is protected by its own Content-Security-Policy
  - JSON (`.json`): Pretty-printed with 2-space indentation
  - YAML (`.yaml`, `.yml`): Displayed as plain preformatted text
  - Source code (`.go`, `.py`, `.js`, `.c`, `.sql`, `.css`, `.html`, `.xml`, etc.): Syntax-highlighted via chroma (GitHub theme)
  - Other text files: Plain preformatted text
- **Errors**: Same as `/file/`

### 3.3 API Endpoints ✅

#### `GET /api/lsdir/{path...}`

Returns directory contents as JSON.

- **Path Resolution**: Resolves relative to `TOP_DIR`
- **Content-Type**: `application/json`
- **Response**: JSON array of entries (sorted by name)

**Response Format**:

```json
[
  {
    "name": "file or directory name",
    "path": "relative path from TOP_DIR",
    "type": "dir or file",
    "id": "MD5 hash of path (hex string)"
  }
]
```

**Specification Details**:
- `.` and `..` are excluded
- Files/directories starting with `.` (hidden files) are included, except the temporary files of uploads, whose names start with `.catscope-upload-` (Section 3.6). They are never listed, including ones left behind by a crash
- Each entry's `path` is a relative path from `TOP_DIR` (using `/` as separator, not the OS path separator)
- `type` is based on the filesystem type (`dir` or `file`). Symbolic links follow the type of their target
- `id` is the MD5 hash of the `path` string (hex string)
- Entries are sorted alphabetically by `name` (case-insensitive)
- **Errors**:
  - Path points outside `TOP_DIR`: `403 Forbidden`
  - Directory does not exist: `404 Not Found`
  - Path is not a directory: `400 Bad Request`

### 3.4 WebSocket Endpoint ✅

#### `GET /ws`

Establishes a WebSocket connection (see "6. Real-Time File Monitoring" for details).

- **Origin check**: Browsers do not apply the same-origin policy to WebSocket, so the server checks the `Origin` header of the handshake itself. The connection is accepted when the request has no `Origin` header (non-browser clients) or when the host and port of `Origin` equal the request's `Host` header (case-insensitive; the scheme is not compared). Otherwise, including `Origin: null`, the server returns `403 Forbidden` and logs a warning with the `Origin` and `Host` values
- No other origins are authorized. A reverse proxy in front of catscope must pass the original `Host` header (see Section 4.3)

### 3.5 Asset Serving ✅

Serves frontend assets embedded via `go:embed`.

| Path | Content |
|---|---|
| `/assets/css/` | CSS files |
| `/assets/js/` | JavaScript files |
| `/assets/icons/` | SVG icons, including the favicon `favicon.svg` (Section 7.1) |

- **Content-Type**: Determined by the file extension (`.svg` is `image/svg+xml`)
- **Authentication**: `/assets/` is exempt from authentication like `/login`, so the login page can load its stylesheet and favicon before login. The `Host` check still applies (Section 4.3)
- A path with no embedded asset returns `404 Not Found`

### 3.6 Upload Endpoint ✅

#### `POST /api/upload/{dir...}?name={name}&conflict={rename|overwrite|fail}`

Saves the request body as a file named `{name}` in the directory `{dir}` (relative to `TOP_DIR`; empty for the top). One request carries one file. The body is the raw file content (no multipart); it is streamed to disk and never held in memory.

```bash
curl -b 'catscope_session=...' -H 'Content-Type: application/octet-stream' \
     --data-binary @report.pdf 'http://127.0.0.1:4567/api/upload/docs?name=report.pdf&conflict=rename'
```

**Checks**, in this order (every error response is JSON `{"error": "<code>", "message": "<text>"}`):

| Check | Status | `error` |
|---|---|---|
| Upload is disabled (Section 2.5) | `403 Forbidden` | `upload_disabled` |
| `Origin` is present and its host and port differ from `Host` (case-insensitive; the scheme is not compared), or is `null` | `403 Forbidden` | `origin_mismatch` |
| `Content-Type` is not `application/octet-stream` (parameters allowed) | `415 Unsupported Media Type` | `unsupported_media_type` |
| `Content-Length` exceeds `--max-upload-size` (checked before reading the body) | `413 Request Entity Too Large` | `file_too_large` |
| `{dir}` resolves outside `TOP_DIR` (Section 4.1) | `403 Forbidden` | `forbidden` |
| `{dir}` does not exist | `404 Not Found` | `not_found` |
| `{dir}` is not a directory | `400 Bad Request` | `not_a_directory` |
| `name` is missing or empty, is `.` or `..`, contains `/`, `\` or NUL, starts with `.catscope-upload-`, or is too long for the file system | `400 Bad Request` | `invalid_name` |
| `conflict` is not `rename`, `overwrite` or `fail` | `400 Bad Request` | `invalid_conflict` |
| A directory named `name` exists and `conflict` is `overwrite` or `fail` | `409 Conflict` | `is_directory` |
| A file or symbolic link named `name` exists and `conflict` is `fail` | `409 Conflict` | `file_exists` |
| The body exceeds `--max-upload-size` while streaming (no or wrong `Content-Length`) | `413 Request Entity Too Large` | `file_too_large` |
| The body ends early (the client disconnected or aborted) | `400 Bad Request` | `incomplete_body` |
| The disk or quota is full | `507 Insufficient Storage` | `insufficient_storage` |
| Any other write error | `500 Internal Server Error` | `write_failed` |

Like every endpoint, the request also needs an allowed `Host` (Section 4.3) and, with password authentication, a valid session (`401` otherwise). Names that merely contain `..` (`notes..old.txt`) and hidden names (`.bashrc`, files under `.git/`) are accepted: only the password holder can upload. The server keeps `name` as received (it does not normalize Unicode).

**Same name** (`conflict`; omitted means `fail`):

- `fail`: `409` when the name exists (the check is repeated atomically when the file is placed, so a file created meanwhile also gives `409`)
- `rename`: the file is saved under the first free name `base (n).ext`, with the extension as given by Go's `filepath.Ext`: `main.go` → `main (1).go`, `main (2).go`; `archive.tar.gz` → `archive.tar (1).gz`; a name that starts with `.` and has no other `.` has no extension: `.bashrc` → `.bashrc (1)`. A directory of the same name also counts as taken
- `overwrite`: the existing file is replaced. A symbolic link is replaced itself, never the file it points to; a symbolic link to a directory is replaced as a link. Other hard links of the replaced file keep the old content

**Writing** (Section 4.4): the body is written to a temporary file `.catscope-upload-<random>` in the destination directory and then given its name. On any error, including a client disconnect, the temporary file is removed.

**Response**: `201 Created` with JSON `{"name": "<saved name>", "path": "<path of the saved file relative to TOP_DIR>"}`. `name` differs from the requested name after `rename`; `path` uses the resolved directory (an upload through a symbolic link to a directory reports the link's target).

No `OPTIONS` (CORS preflight) handling exists, so the endpoint answers `405 Method Not Allowed` without CORS headers to a preflight.

---

## 4. Path Resolution and Security ✅

### 4.1 Path Resolution Rules ✅

1. Converting URL paths to file paths:
   - Strip the leading `/` from the URL path
   - Join the path relative to `TOP_DIR`
   - Canonicalize the resulting path using `filepath.Abs` + `filepath.EvalSymlinks`
2. **Path Traversal Prevention**: Verify that the canonicalized path starts with the `TOP_DIR` prefix. If not, return `403 Forbidden`

### 4.2 Security Policy ✅

- **Default Bind**: `127.0.0.1` (localhost only)
- **Authentication**: Password-based authentication is enabled by default. On startup, the server prompts on stderr for a new password with `New password for the catscope login page: ` and asks for it again with `Confirm new password: ` (echo disabled for both; see the password rules and re-prompting below). This password is chosen for the run and is entered on the browser's login page; it is not the password of an account on the server. The password is SHA-256 hashed and stored in memory. Clients hash the password with SHA-256 in the browser before sending. On successful authentication, a session cookie (`catscope_session`) is set. All routes and WebSocket connections require a valid session. Failed logins are rate-limited per client address (see Section 4.5). Use `--no-password` to disable authentication
- **Password rules**: The password may contain only printable ASCII characters (0x21–0x7E): the letters `A`–`Z` and `a`–`z`, the digits `0`–`9` and the 32 symbols `` !"#$%&'()*+,-./:;<=>?@[\]^_`{|}~ ``. It must be at least 8 characters long and contain at least one letter, one digit and one symbol. Spaces, tabs, other control characters (including DEL, 0x7F) and non-ASCII characters (Japanese, full-width characters and so on) are not allowed. Keeping to ASCII makes the terminal and the login page, which hashes the UTF-8 bytes of what is typed, see the same bytes whatever the keyboard layout or input method. The rules are checked only at the startup prompt, and they are shown only when an entry breaks them (nothing is printed before the first prompt). There is no option to relax them; use `--no-password` to run without authentication
- **Re-prompting**: One round is the first prompt, the empty check, the rule check, then the confirmation prompt and the match check. An empty entry (`password cannot be empty`) or one that breaks a rule ends the round without the confirmation prompt; a confirmation that differs ends it with `passwords do not match`. A rule failure lists each unmet rule on its own line, in this order: `at least 8 characters`, `at least one letter (A-Z, a-z)`, `at least one digit (0-9)`, `at least one symbol (one of ...)` with the 32 symbols, and `only letters, digits and symbols (no spaces, tabs, control characters or non-ASCII characters)`. The lines never quote the entry. For example:
  ```
  New password for the catscope login page:
  password does not meet the requirements:
    - at least one digit (0-9)
    - at least one symbol (one of !"#$%&'()*+,-./:;<=>?@[\]^_`{|}~)
  New password for the catscope login page:
  ```
  After a failed first or second round, the reason is printed on stderr (without `Error:`) and the next round starts from the first prompt. When the third round fails, the server prints `Error: <reason>` and exits with status 1. If the password cannot be read (for example, stdin is not a terminal), the server prints `Error: failed to read password: ...` and exits with status 1 at once; this is not counted as a round
- When `--bind 0.0.0.0` is used, display a warning in the startup message:
  ```
  WARNING: Binding to 0.0.0.0 - all files in /path/to/top_dir will be accessible from any network host.
  ```
- **Host header validation**: Every request is checked against the allowed hosts before authentication (see Section 4.3)
- **File upload** is the only endpoint that writes. It is disabled by default and never available without password authentication (see Section 2.5 and Section 4.4)

### 4.3 Host Header Validation ✅

The `Host` header is checked on every endpoint, including `/login`, `/assets/` and `/ws`, in every mode (with or without `--no-password`). The check runs before authentication. It protects against DNS rebinding: a page on an attacker's domain whose DNS record is switched to `127.0.0.1` reaches catscope as the same origin as the page, so the browser would let its scripts read directory listings and files (or, with a password, try passwords on `POST /login`). Such requests carry the attacker's domain name in `Host`. The check does not stop cross-site requests whose responses the page cannot read.

**Comparison**: The host name is taken from the request's `Host` (for an absolute-form request line, the host of its URL). The port is removed, IPv6 brackets are removed, one trailing `.` is removed and the name is lower-cased. A `Host` header whose port is not a number is rejected.

**Allowed hosts**:

| Host | Example | Reason |
|---|---|---|
| IP addresses (IPv4 and IPv6) | `127.0.0.1`, `[::1]`, `192.168.1.10` | DNS rebinding always carries a domain name in `Host` |
| `localhost` and names ending in `.localhost` | `localhost`, `app.localhost` | Browsers resolve them to the loopback address without asking DNS |
| The machine's host name (`os.Hostname()`), exact match only | `devbox` | Lets `http://devbox:4567` work without options. Skipped when the host name cannot be obtained |
| The `--bind` value when it is a name rather than an IP address | `--bind devbox.lan` | Chosen by the user |
| Names given by `--allowed-host` | `--allowed-host devbox.lab.example.jp,files.example.com` | Fully qualified names, reverse proxy and port-forwarding domains |

- Names are compared exactly and case-insensitively. A name that merely starts with an allowed name (`devbox.evil.example`) is not allowed
- A request with an empty `Host` passes. net/http rejects an HTTP/1.1 request without `Host` with `400 Bad Request` before any handler, so only HTTP/1.0 requests, which browsers do not send, arrive with an empty `Host`
- Any other host gets `403 Forbidden` with a plain-text body that names the rejected `Host` and says it can be allowed with `--allowed-host <name>`. The server logs a warning with the `Host` value

**`--allowed-host` values**: The option accepts a comma-separated list and may be repeated; whitespace around each name is trimmed. Wildcards are not supported. A value that is empty or contains `*`, `?`, `[`, `\`, `:`, `/` or whitespace (for example a port, a URL or `*.example.com`) is an error: the server prints the error and exits with status 1. When a port-forwarding service assigns a different name on each run, pass the name each time.

**Reverse proxies**: The proxy must pass the original `Host` header to catscope, and that name must be given to `--allowed-host`. Proxies that rewrite `Host` (for example nginx's default `proxy_pass` sends `Host: 127.0.0.1:4567`) are not supported: the browser's `Origin` no longer matches `Host`, so WebSocket connections (Section 3.4) and uploads (Section 3.6) are rejected with `403 Forbidden`. For nginx:

```nginx
location / {
    proxy_pass http://127.0.0.1:4567;
    proxy_set_header Host $host;
    proxy_http_version 1.1;
    proxy_set_header Upgrade $http_upgrade;
    proxy_set_header Connection "upgrade";
}
```

```bash
catscope --allowed-host files.example.com
```

### 4.4 Upload Security ✅

- **Who can upload**: Upload requires a password session (Section 2.5). The session cookie is `SameSite=Strict`, so other sites' pages cannot send it, and the Host check (Section 4.3) stops DNS rebinding
- **Origin check**: `SameSite` does not tell ports apart, so a page on another port of the same host (a local development server, for example) would still send the cookie. The endpoint therefore rejects requests whose `Origin` names another host or port, or is `null`, with `403`. Requests without `Origin` (curl and other non-browser clients) pass
- **Content type**: Only `application/octet-stream` is accepted. HTML forms cannot send it, so a cross-site write would need a CORS preflight, which catscope never answers
- **Paths**: The destination directory is canonicalized like every other path (Section 4.1). The name must be a base name (Section 3.6), so the file is always created directly in that directory
- **No partial files**: The body is streamed (never loaded into memory) into a temporary file in the destination directory, created with mode `0666` so that the umask applies. `http.MaxBytesReader` stops reading at `--max-upload-size`. Once complete, the file is placed:
  - `rename` and `fail`: with a hard link (`os.Link`), which refuses an existing name atomically; the temporary file is then removed. On file systems without hard links, the name is created with `O_EXCL` and the content copied
  - `overwrite`: with `os.Rename` over the existing name. The new file keeps the permission bits of a replaced regular file
  - New files get `0666` minus the umask (not the `0600` of `os.CreateTemp`)
- **Cleanup**: The temporary file is removed on every error, including a client that disconnects in the middle of the body. Temporary files are hidden from `/api/lsdir/`

### 4.5 Login Rate Limit ✅

With password authentication, `POST /login` (body `{"passwordHash": "<hex SHA-256 of the password>"}`) counts failed logins per client address. An address that keeps failing must wait longer and longer before its next attempt. This makes guessing the password from another host (with `--bind 0.0.0.0`, for example) impractical, while the user, who knows the password, can still log in once a wait ends. With `--no-password` there is no limit.

**Counting key**: The IP address of the connection (`RemoteAddr`). `X-Forwarded-For` is not read.

- IPv4 addresses are counted one by one. An IPv4-mapped IPv6 address (`::ffff:192.0.2.1`) counts as its IPv4 address
- IPv6 addresses are grouped by their /64 prefix (`2001:db8:1:2::/64`), since one host can use any address in its /64. Zones (`%eth0`) are ignored
- A remote address that is not an IP address is used as it is
- There is no server-wide limit. Behind SSH port forwarding or a reverse proxy, every client has the same address (`127.0.0.1`), so the user also waits while someone else is guessing there

**Wait**: The first five attempts from an address need no wait. The 5th consecutive failure starts a wait of 1 second, and each further failure doubles it, up to 5 minutes: after failure n (n ≥ 5) the address waits 2^(n−5) seconds, at most 300.

| Consecutive failures | Wait before the next attempt |
|---|---|
| 1–4 | None |
| 5 | 1 s |
| 6 | 2 s |
| 7 | 4 s |
| 13 | 256 s |
| 14 or more | 300 s (5 minutes) |

At the cap an address can try about 290 passwords a day. The number of free attempts (5), the cap (5 minutes) and the reset time (1 hour, below) are constants; there are no options to change them.

**Responses**:

| Case | Response |
|---|---|
| Body that cannot be decoded as JSON | `400` `{"error": "invalid request"}`. Not counted, also during a wait |
| During a wait | `429 Too Many Requests` with `Retry-After: N` and `{"error": "too many failed login attempts", "retryAfter": N}`. The password is not checked (a correct one also gets 429), and the attempt is neither counted nor extends the wait |
| Wrong password, failures 1–4 | `401` `{"error": "invalid password"}` |
| Wrong password, failure 5 or later | `401` with `Retry-After: N` and `{"error": "invalid password", "retryAfter": N}`, where N is the wait this failure starts (1 for the 5th) |
| Correct password | `200` `{"ok": true}` with the session cookie |

N is a number of seconds: the rest of the wait, rounded up, and at least 1. A JSON body with an empty or missing `passwordHash` is a wrong password. Checking the wait, checking the password and updating the address's count are one step, so many concurrent attempts from one address still get at most five password checks before the wait starts.

**Reset**: The count of an address is cleared when a login from it succeeds, or when its last failure is 1 hour or more old. While someone keeps guessing at the 5-minute cap, an hour without failures never passes, so the count stays.

**Records**: For each address the server keeps, in memory only (lost on restart, like sessions), the number of consecutive failures, the time of the last failure and the time of the next allowed attempt. At most 10,000 addresses are kept (about 1 MB). When a record is added, records whose last failure is 1 hour or more old are dropped, and if 10,000 records are still left, the one with the oldest last failure is dropped.

**Logs**: Each failed login is logged at Info level (`login failed`) with `remote` (the connection's remote address), `key` (the counting key) and `failures` (the consecutive failures). The 5th consecutive failure, which starts the wait, is also logged once at Warn level. A 429 is not logged, since an attacker can cause thousands a second.

**Login page** (`GET /login`): When `POST /login` returns 429, or 401 with a wait (`retryAfter` in the body, or the `Retry-After` header), the page shows `Too many failed attempts. Try again in N s.`, counts N down every second, and disables the Login button (Enter does not submit either). At 0 it clears the message and enables the button again. A 401 without a wait and a 400 show `Invalid password`. A 429 without a wait, which catscope does not send, shows `Too many failed attempts. Try again later.`

### 4.6 Active Content in Served Files ✅

Files under `TOP_DIR` may come from others (a cloned repository, an extracted archive, downloaded data, build output, another user's upload). Their scripts must never run with catscope's origin: such a script would use the user's session to read every file under `TOP_DIR`, send it to another host, and, with upload enabled, write files. Three layers keep HTML, XHTML, XML and SVG files from running:

1. **Response headers of user files**: `/file/` and `/preview/` send `X-Content-Type-Options: nosniff` and this Content-Security-Policy with every file except PDF:
   ```
   sandbox allow-same-origin; default-src 'none'; style-src 'unsafe-inline'; img-src 'self' data:; media-src 'self'; font-src 'self'
   ```
   - `sandbox` without `allow-scripts` stops scripts in the document, wherever it is shown: in a preview iframe, in a tab of its own (a `/file/` URL opened directly), or in an iframe that a link navigated to. `allow-scripts` is never granted
   - `allow-same-origin` keeps the document same-origin, so that the frontend can inject the font and the drop listeners into preview iframes (Section 7.8.2). Without scripts, the document cannot use that origin itself
   - The fetch directives allow only inline styles and same-origin images, media and fonts, so a document cannot contact another host. HTML and SVG files still render; pages that need scripts or resources on other hosts render incompletely
   - **PDF** (`application/pdf`) gets `nosniff` only. Chrome's PDF viewer does not render in a sandboxed document, and a PDF does not run with catscope's origin
   - `/save/` sends `nosniff`; its `Content-Disposition: attachment` makes browsers download the file instead of showing it
2. **Markup shown as source in previews**: `/preview/` serves markup files as `text/plain`, decided by extension alone (Section 5.2), so the raw view shows the source and never depends on the content-based text detection of Section 5.1
3. **Rendered views**: `/render/` output is sanitized (Markdown) or escaped (other types), and its own Content-Security-Policy (Section 3.2) stops scripts and requests to other hosts as a second line of defense. Images on other hosts in Markdown are not loaded, so opening a Markdown file cannot tell another host that it was opened

The frontend adds the `sandbox` attribute to its preview iframes as well (Section 7.4.3): `allow-same-origin` for the raw view, and `allow-same-origin allow-popups allow-popups-to-escape-sandbox` for the rendered view, whose links to other hosts open a new tab. The PDF iframe has none.

---

## 5. MIME Type Mapping ✅

Determines Content-Type from file extension:

| Extension | Content-Type |
|---|---|
| `.jpg`, `.jpeg` | `image/jpeg` |
| `.png` | `image/png` |
| `.gif` | `image/gif` |
| `.svg` | `image/svg+xml` |
| `.webp` | `image/webp` |
| `.pdf` | `application/pdf` |
| `.eps` | `image/png` (when converted) / `application/postscript` (when served raw) |
| `.html`, `.htm` | `text/html; charset=utf-8` |
| `.css` | `text/css` |
| `.js` | `application/javascript` |
| `.json` | `application/json` |
| `.xml` | `application/xml` |
| `.txt` | `text/plain; charset=utf-8` |
| `.csv` | `text/csv; charset=utf-8` |
| `.tsv` | `text/tab-separated-values; charset=utf-8` |
| `.log` | `text/plain; charset=utf-8` |
| `.md` | `text/plain; charset=utf-8` |
| `.yaml`, `.yml` | `text/plain; charset=utf-8` |
| `.toml` | `text/plain; charset=utf-8` |
| Other | Result of Go standard library `mime.TypeByExtension`; `application/octet-stream` if unknown |

**Extension Detection Rule**: Extract the `.` + alphanumeric suffix at the end of the filename as the extension (case-insensitive).

This table gives the Content-Type of `/file/`. `/preview/` uses it too, except for EPS (Section 3.2) and the markup files of Section 5.2.

### 5.1 Content-Based Text Detection Fallback ✅

When extension-based MIME type resolution results in a type that browsers cannot render inline (i.e., not `text/*`, `image/*`, `application/pdf`, `application/json`, `application/xml`, or `application/javascript`), the server performs content-based text detection before serving the file. This covers both completely unknown extensions (`application/octet-stream`) and extensions with non-renderable MIME types (e.g., `.sql` → `application/sql`):

1. Read the first 8,192 bytes of the file
2. The file is considered **text** if every byte is one of:
   - Printable ASCII: `0x20`–`0x7E`
   - Common whitespace: tab (`0x09`), line feed (`0x0A`), carriage return (`0x0D`)
   - High bytes: `0x80`–`0xFF` (valid in UTF-8 multibyte sequences)
3. The file is considered **binary** if any byte is:
   - NUL (`0x00`)
   - Other control characters: `0x01`–`0x08`, `0x0E`–`0x1F`, `0x7F` (DEL)
4. Empty files or files that cannot be read are treated as binary (no fallback)
5. If the content is detected as text, serve with `Content-Type: text/plain; charset=utf-8`
6. Otherwise, serve with `Content-Type: application/octet-stream`

This enables readable preview of files such as `Makefile`, `Dockerfile`, `.gitignore`, `.bashrc`, `.conf`, `.ini`, `.sql`, and other text files with non-standard or non-renderable MIME types.

The detection is a convenience for display, not a security measure: a file that it reports as binary keeps its extension's type (for example `application/xhtml+xml` for an `.xhtml` file with a DEL byte). The Content-Security-Policy of Section 4.6 is what stops scripts in such a file.

### 5.2 Markup Shown as Source in Previews ✅

`/preview/` serves files with these extensions (case-insensitive) as `text/plain; charset=utf-8`, so that the raw view of a preview window shows their source instead of rendering them as documents: `.html`, `.htm`, `.shtml`, `.xhtml`, `.xhtm`, `.xht`, `.xml`, `.xsl`, `.xslt`.

- The decision is made by extension alone. The content is not inspected, so a DEL byte, another control character or an empty file does not change it (Section 5.1 does not apply)
- `/file/` keeps the types of Section 5 and Section 5.1 (`text/html` for `.html`; `application/xhtml+xml` for an `.xhtml` file that the detection of Section 5.1 reports as binary), so an HTML file opened in a tab of its own is still rendered, without scripts (Section 4.6)
- SVG is not in this list: the preview window shows it as an image (Section 7.4.3), and `/preview/` serves it as `image/svg+xml`
- The pretty-print view (`/render/`) of `.html` and `.xml` files stays syntax-highlighted source (Section 3.2)

---

## 6. Real-Time File Monitoring ✅

### 6.1 Communication Method ✅

Uses bidirectional communication via WebSocket.

- **Endpoint**: `/ws`
- **Protocol**: WebSocket (RFC 6455)

### 6.2 WebSocket Message Format ✅

All messages are sent and received in JSON format.

```json
{
  "type": "event name",
  "path": "file path"
}
```

### 6.3 Client → Server Messages ✅

| type | path | Description |
|---|---|---|
| `watch` | Relative path of the file | Sent when a preview window is opened. The server starts monitoring the file |
| `unwatch` | Relative path of the file | Sent when a preview window is closed. The server stops monitoring the file |
| `watch_dir` | Relative path of the directory (empty string for root) | Sent when a directory is expanded in the file tree. The server starts monitoring the directory for content changes (file creation, deletion, renaming) |
| `unwatch_dir` | Relative path of the directory (empty string for root) | Sent when a directory is collapsed in the file tree. The server stops monitoring the directory |

### 6.4 Server → Client Messages ✅

| type | path | Description |
|---|---|---|
| `file_modified` | Relative path of the file | File has been modified |
| `file_renamed` | Relative path of the file | File has been renamed |
| `file_deleted` | Relative path of the file | File has been deleted |
| `dir_changed` | Relative path of the directory (empty string for root) | A file or subdirectory was created, deleted, or renamed within the directory. The client should re-fetch the directory contents |

### 6.5 File Monitoring Behavior ✅

- Uses Go's `fsnotify` library (Linux: inotify, macOS: kqueue, Windows: ReadDirectoryChangesW)
- On `watch` received: Add the file to `fsnotify` watch targets
- On `unwatch` received: Remove from watch targets
- On `watch_dir` received: Add the directory to `fsnotify` watch targets for directory content change monitoring
- On `unwatch_dir` received: Remove the directory from watch targets
- On file change event detection: Broadcast notification to all WebSocket clients watching that file
- On directory content change (Create, Remove, Rename events): Broadcast `dir_changed` notification to all WebSocket clients watching that directory
- When multiple clients watch the same file or directory, manage with reference counting; remove from `fsnotify` only when all clients have sent `unwatch`/`unwatch_dir`
- On WebSocket connection close: Automatically treat all files and directories watched by that connection as `unwatch`/`unwatch_dir`

### 6.6 Debounce ✅

Since file change events can fire in rapid succession, debounce notifications for the same file at 100ms intervals.

---

## 7. Frontend Specification ✅

### 7.1 Technology Stack ✅

- **JavaScript**: Vanilla JS (no framework)
- **CSS**: Custom CSS (no framework)
- **WebSocket**: Native `WebSocket` API
- **Clipboard**: Clipboard API (`navigator.clipboard.writeText()`)
- **Icons**: Inline SVG
- **Favicon**: `index.html` and `login.html` link `/assets/icons/favicon.svg` with `<link rel="icon" href="/assets/icons/favicon.svg" type="image/svg+xml">`, so browsers do not request `/favicon.ico` (which returns 404, or 401 before login with a password). The icon redraws the cat face `=^..^=` of the startup banner (Section 2.4) in two rows, ears above and eyes with whiskers below, in white on a rounded square in the header color `#008CBA`, and stays legible at 16 px. Only the SVG is provided (no PNG or `/favicon.ico`)
- **Drag/Resize**: Vanilla JS (Pointer Events API)

### 7.2 Page Structure ✅

The main page consists of:
- Header: App name "Catscope", version, font selector dropdown, grid-snap toggle, tile windows button, close all windows button, "Upload" button (only when upload is enabled, Section 7.8), optional logout button
- Sidebar (left): File list (directory tree), resizable via drag handle
- Main area (right): Preview window display area with optional grid overlay

### 7.3 File List (Directory Tree) ✅

**Initial Display**: On page load, fetch the root directory (`/`) contents via `GET /api/lsdir/` and render the list.

**Directory Expand/Collapse**:
- Clicking a directory name calls `GET /api/lsdir/{path}` to fetch and display child elements (expand)
- Clicking again removes child elements (collapse)
- Expand state is managed via the DOM `data-opened` attribute

**Entry Components**:
- Directory: Folder icon (SVG) + directory name
- File: File icon (SVG) + file name + download button

**Auto-Refresh**: When a directory is expanded, the client sends a `watch_dir` message to the server. When files are created, deleted, or renamed within that directory, the server sends a `dir_changed` message and the client automatically re-fetches and updates the directory contents. When the directory is collapsed, the client sends an `unwatch_dir` message.

**Download Button**: Links to `/save/{path}`. Clicking downloads the file.

### 7.4 Preview Window ✅

Clicking a file name in the file list generates a preview window.

#### 7.4.1 Initial Window State ✅

- Position: Cascade placement within the viewport (each new window is slightly offset from the previous one)
- Size: 600px width × 400px height

#### 7.4.2 Window Components ✅

1. **Title Bar**:
   - File path display (truncated with ellipsis if too long)
   - Clipboard copy button (shown only for text files)
   - Raw/pretty toggle button (shown only for renderable text files: `.md`, `.json`, `.yaml`, `.yml`, source code, etc.). Default mode is raw. Toggles between `/preview/` (raw) and `/render/` (pretty) endpoints
   - Close button
2. **Content Area**: Display area for file contents

#### 7.4.3 Content Display Methods ✅

| File Type | Display Method | Detection Criteria |
|---|---|---|
| Images (JPEG, PNG, GIF, WebP, SVG) | `<img>` element | Extension is an image type |
| EPS (conversion available) | `<img>` element | `/preview/` returns PNG |
| EPS (conversion unavailable) | Error message + download link | `/preview/` returns 501 |
| PDF | `<iframe>` element (no `sandbox` attribute) | `.pdf` extension |
| CSV/TSV | Interactive HTML table | `.csv` or `.tsv` extension (see §7.4.7) |
| Text-based | `<iframe sandbox="allow-same-origin">` element | All others |

- All previews reference `/preview/{path}?t={timestamp}` (cache busting)
- HTML, XHTML and XML files (`.html`, `.htm`, `.shtml`, `.xhtml`, `.xhtm`, `.xht`, `.xml`, `.xsl`, `.xslt`) are text-based previews: the raw view shows their source as plain text (Section 5.2), not the rendered page. Their scripts never run
- The pretty-print view loads `/render/{path}` in an `<iframe sandbox="allow-same-origin allow-popups allow-popups-to-escape-sandbox">`. Links to other hosts open in a new tab; relative links open inside the iframe, where the linked file gets the Content-Security-Policy of Section 4.6
- The `sandbox` attributes never include `allow-scripts`. They add to the server's Content-Security-Policy (Section 4.6); `allow-same-origin` keeps the font injection and the drop listeners (Section 7.8.2) working
- When EPS conversion is unavailable, handle the error response from `/preview/` and display a message "Cannot preview because ImageMagick is not installed" with a download link

#### 7.4.4 Window Operations ✅

- **Drag Move**: Drag the title bar to move the window (using Pointer Events API)
- **Resize**: Drag the bottom-right corner to resize the window (using Pointer Events API). Content area height is recalculated on resize
- **Focus (z-index management)**: Clicking a window brings it to the front. WindowManager manages z-index for all windows
- **Close**: Clicking the close button removes the window from the DOM. Sends an `unwatch` message to the server

#### 7.4.5 Clipboard Copy Feature ✅

- Uses Clipboard API (`navigator.clipboard.writeText()`)
- Enabled for text files. The frontend sends a `HEAD` request to `/file/{path}` and checks the `Content-Type` response header. If the Content-Type starts with `text/` or is `application/json`, `application/xml`, or `application/javascript`, the file is treated as text
  - This covers both files with known text extensions and files detected as text via content-based sniffing (see Section 5.1)
- On file open, fetches text content from `/file/{path}` via `fetch`
- Copy button is added dynamically after the Content-Type check completes
- On copy button click, writes to the clipboard
- On successful copy, displays a toast notification (auto-dismissed after 3 seconds)

#### 7.4.7 CSV/TSV Table Viewer ✅

CSV (`.csv`) and TSV (`.tsv`) files are displayed as interactive HTML tables instead of raw text in iframes.

- **Parsing**: The frontend fetches the raw file content from `/file/{path}` and parses it client-side. CSV uses comma as delimiter; TSV uses tab
- **Header Row**: The first row is treated as column headers, rendered in `<thead>` with distinct styling (blue background matching the app theme, white text, sticky positioning)
- **Striped Rows**: Table body rows alternate background color (even rows highlighted) for readability
- **Row Hover**: Rows highlight on mouse hover
- **Column Sort**: Clicking a column header sorts the table by that column. Clicking again toggles between ascending and descending order. A sort indicator arrow (▲/▼) is displayed in the active header cell. Sorting uses numeric comparison when possible, falling back to locale-aware string comparison
- **Monospace Font**: Table uses monospace font for data alignment
- **Scrollable**: The table wrapper is scrollable both horizontally and vertically for large datasets

#### 7.4.6 Real-Time Updates ✅

- Receives `file_modified`, `file_renamed`, `file_deleted` messages via WebSocket
- `file_modified`: Reloads the content of the corresponding preview window (appends timestamp to `src` for cache busting)
- `file_renamed`: Same as above (reload)
- `file_deleted`: Displays a "File has been deleted" message in the window's content area

### 7.5 WindowManager ✅

An object that manages multiple preview windows.

- **Add/Remove Windows**: `add(win)` / `remove(win)`
- **Create Windows**: `create(path)` - Creates a PreviewWindow and adds it to management
- **z-index Management**: Moves the clicked window to the end of the array and assigns z-index in array order
- **Reload by Path**: `reloadByPath(path)` - Reloads all windows matching the specified path
- **Close All**: `closeAll()` - Closes every open preview window
- **Tile Windows**: `tileWindows()` - Arranges all open windows in a balanced grid layout filling the main area. Algorithm: `rows = ceil(sqrt(n))`, `cols = ceil(n / rows)`

### 7.5.1 Grid Snap ✅

Window drag and resize operations snap to a configurable grid (default 50px).

- **Snap calculation**: `snapped = Math.round(value / GRID_SIZE) * GRID_SIZE`
- **Default state**: ON
- **Toggle**: Header button toggles grid snap on/off
- **Visual overlay**: When grid snap is active, a subtle grid overlay is displayed on the main area via CSS `repeating-linear-gradient`

### 7.6 WebSocket Connection Management ✅

- Establishes a WebSocket connection to `/ws` on page load
- If the initial connection fails or the socket closes, a status bar below the header shows “Live updates disconnected. Reconnecting…” until the connection opens again.
- Auto-reconnects on disconnect (initial 1 second, then exponential backoff, max 30 seconds)
- On reconnect, re-sends `watch` messages for all currently monitored files and `watch_dir` messages for all expanded directories

### 7.7 Toast Notifications ✅

- Displayed at the bottom-right of the screen. All toasts, including upload progress toasts (Section 7.8.6), share one container and stack vertically instead of overlapping
- Message toasts are auto-dismissed after 3 seconds (warnings and errors after 5.5 seconds) and fade out
- Kinds: success (green), information (dark gray), warning (brown) and error (red)

### 7.8 File Upload ✅

Files can be uploaded from the operating system's file manager by drag and drop, or with a file chooser. When upload is disabled (Section 2.5), none of the upload UI exists. The server passes the state and the size limit to the page as `data-upload-enabled` and `data-max-upload-size` attributes of `<body>`. All upload requests go through `POST /api/upload/` (Section 3.6), one file per request. Directory paths and the name are URL-encoded.

#### 7.8.1 Drop Targets ✅

A file drag is a drag whose `dataTransfer.types` contains `Files` and that did not start inside the page (dragging an image of a window is not an upload).

| Where the files are dropped | Destination | What happens |
|---|---|---|
| A directory row of the tree | That directory | Uploaded at once (progress toast) |
| A file row of the tree | The file's directory (`results/raw/run-01.log` → `results/raw/`) | Uploaded at once |
| The blank part of the tree | The top | Uploaded at once |
| The window area (right side) | Chosen in the dialog | The upload dialog opens with the files in its list |
| Anywhere while the dialog is open | The dialog's choice | The files are added to the dialog's list |

**Same names on a tree drop**: Before uploading, the browser fetches the destination's listing (`/api/lsdir/`). If any dropped name exists there, nothing is sent; the dialog opens with that destination chosen and all files of the drop in its list. Files that get `409` from the server anyway (a file of the same name appeared after the check, for example from an earlier drop still in the queue) are reported as failures in the progress toast; dropping them again opens the dialog.

**Folders** cannot be uploaded. A dropped folder (detected synchronously in the `drop` handler with `DataTransferItem.webkitGetAsEntry().isDirectory`; an item without an entry is treated as a file) is left out and named in a warning toast, `Folders cannot be uploaded (photos)`. Files dropped with it are uploaded.

**Names** are normalized to Unicode NFC (`name.normalize("NFC")`) before the same-name check and the upload, so that decomposed names from macOS become the same names as typed ones.

**Size**: Files larger than `--max-upload-size` are not sent; they are shown as failed with `Exceeds the upload size limit (100 MB)`.

#### 7.8.2 Feedback While Dragging ✅

- When a file drag enters the page, a transparent overlay covers the window area (above the preview iframes, so that they do not receive the drag) with `Drop files here to open the upload dialog`. It is emphasized while the pointer is over it
- Over the tree, the destination directory is highlighted with its contents (the whole tree for the top), a file row under the pointer is underlined, and a label at the bottom of the sidebar shows `Upload to /results/raw/` (`Upload to / (top)`)
- **Spring-loaded folders**: resting the drag on a collapsed directory row for 0.8 seconds expands it as a click does (listing and `watch_dir`). Moving to another row earlier cancels it. Expanded directories stay expanded after the drag
- While the dialog is open, the whole screen shows `Drop to add the files to the list` and the tree is not highlighted; after the upload has started it shows `Files cannot be added after the upload has started`
- Highlights are kept outside the DOM and applied again when a `dir_changed` notification re-renders the tree

**Preview iframes**: Text and rendered previews are same-origin iframes (sandboxed without scripts, Section 4.6). In the same `onload` that injects the font, listeners for `dragenter`, `dragover` and `drop` are added to the iframe's document: a drag that enters the page directly over such an iframe shows the overlay, and a drop inside it is handled as a drop on the window area instead of opening the file. The PDF viewer iframe cannot be given listeners; a drag that passes over another part of the page first (a window frame, the tree or a gap) shows the overlay, which then also covers the PDF.

**Known limitation (PDF previews)**: A drag that enters the browser directly over a PDF preview, for example from the edge of the browser window, is not seen by the page. No overlay is shown, and a drop there makes the browser open the file in another tab; nothing is uploaded and the catscope page stays as it is. Moving the drag over another part of the page before it reaches the PDF avoids this.

**Default browser behavior**: The page cancels `dragover` and `drop` of file drags everywhere, also when upload is disabled, so that a dropped file never replaces the page. When upload is disabled, a drop shows the toast `Upload is disabled (it can be enabled when catscope starts)` and nothing else (no highlight, overlay or dialog).

#### 7.8.3 Upload Dialog ✅

A modal dialog (the tree and windows behind it cannot be used while it is open). It is opened by a drop on the window area, by a tree drop with same names, or by the header's "Upload" button (with an empty list).

- **File list**: name, size and a remove button for each file. A file whose name is already in the list replaces the earlier one, and the dialog says `Replaced notes.md in the list.` "Choose files" opens `<input type="file" multiple>`; files can also be dropped on the dialog
- **Same names**: For each file whose name exists in the destination, a select offers Rename (default), Overwrite and Skip; for a directory of the same name only Rename and Skip. With two or more such files, a bulk select applies one choice to all (Overwrite is not applied to directory conflicts). The check is redone whenever the destination changes and again when "Upload" is pressed; if new same names appeared, the dialog asks instead of sending
- **Destination**: a tree of directories, loaded as it is expanded, starting at "/ (top)". The initial destination is the last destination of a successful upload (from a tree drop or the dialog), stored in `localStorage` (`catscope-upload-dest`); it is checked with `/api/lsdir/` when the dialog opens and falls back to the top when it no longer exists. The tree is expanded to the chosen directory. A destination other than the top is highlighted, so that files are not put in the last place unnoticed
- **Buttons**: "Upload (N)" (N = files to send; disabled when N is 0, for example when every file is skipped or too large) and "Cancel". Escape cancels
- **While uploading**: the list cannot change, each file shows its progress, and "Cancel" becomes "Abort"
- **After uploading**: when every file was uploaded or skipped, the dialog closes and a toast says `Uploaded 3 files to /docs/`. Otherwise it shows the result of each file (uploaded, uploaded as another name, overwritten, failed with the reason, aborted, result unknown, skipped) and "Close". Files that got `409` can be returned to the list with "Choose again (N)" to choose again how to handle them

#### 7.8.4 Queue, Progress and Abort ✅

- One queue for the page sends files one at a time, in the order they were added, from the dialog and from tree drops alike. A failed file does not stop the others
- Requests are sent with `XMLHttpRequest`, whose `upload.onprogress` drives the progress bars
- **Abort** (the dialog's or the toast's) stops only the files of that dialog or toast: the current transfer is aborted with `abort()` and waiting files are not sent. Files already uploaded stay. A file aborted after its whole body was sent but before the response arrived is shown as `Result unknown (check the destination folder)`, because the server may have saved it

#### 7.8.5 After an Upload ✅

The tree is expanded down to the destination (listing and `watch_dir`, as a click does), the saved files' rows (by the saved names) are highlighted for 4 seconds and scrolled into view. No window is opened.

#### 7.8.6 Progress Toast ✅

Tree drops report in a toast at the bottom right (`.upload-toast`, separate from message toasts): a title (`Uploading 2 of 5…`), each file with its progress or result, and an "Abort" button. Tree drops made while it is running are added to the same toast. When every file is uploaded, the toast fades after 3 seconds; when any file failed, it turns red, lists the reasons (for example `There is not enough space on the server's disk. (507)` or `A file with the same name already exists (409)`) and stays until closed.

---

## 8. External Tool Dependencies (Optional) ✅

### 8.1 ImageMagick (Optional) ✅

Used only for EPS file preview conversion.

- `identify`: Get image dimensions (width x height)
- `convert`: Image format conversion (EPS → PNG)

ImageMagick 7 may install only the `magick` command. When `magick` is on `PATH`, catscope runs `magick identify` and `magick convert`; otherwise it uses the standalone `identify` and `convert` commands, and both must be present.

**When ImageMagick is not installed**: Only EPS file preview is unavailable. All other features operate normally.

### 8.2 EPS Upscaling Logic (When Using ImageMagick) ✅

To improve visibility of small EPS images, DPI is automatically adjusted based on pixel count:

1. Threshold: 524,288 px (= 1024×1024÷2)
2. If `width × height < threshold`:
   - `dpi = floor(72 × sqrt(524288 / (width × height)))`
   - Convert with `convert -density {dpi} "{path}" png:-`
3. If at or above threshold:
   - Convert without DPI specification (default 72dpi)
4. If `identify` fails:
   - Attempt conversion without DPI specification

---

## 9. UI Styling ✅

### 9.1 Overall Layout ✅

- **Layout**: Two-column with sidebar (file list) + main area (preview windows) ✅
- **Sidebar Width**: 300px (resizable via drag handle, min 150px, max 600px) ✅
- **Font**: System font stack (`-apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif`) ✅

### 9.2 Color Palette ✅

| Element | Color |
|---|---|
| Header background | `#008CBA` |
| Header text | `#ffffff` |
| Favicon | `#ffffff` on `#008CBA` |
| Sidebar background | `#f5f5f5` |
| Preview window border | `#b6edff` |
| Preview window title bar | `#008CBA` |
| Preview window background | `#ffffff` |
| Window drop shadow | `0 0 5px 3px rgba(0,0,0,0.4)` |
| Toast notification (success) | `#5cb85c` |
| Toast notification (error), failed upload toast | `#a3362b` |
| Upload drop target highlight | `#008CBA` outline on `rgba(0,140,186,0.12)` |
| Uploaded row highlight | `#fff3b0` |

### 9.3 File List Styles ✅

- Directory: Folder icon (inline SVG) + name
- File: File icon (inline SVG) + name
- Indentation: 20px left padding per nesting level
- On hover: Slightly change background color

### 9.4 Preview Window Styles ✅

- **Window Frame**: `position: absolute`, white background, border color `#b6edff`, drop shadow
- **Title Bar**: Background color `#008CBA`, height `30px`, white text
- **Title Text**: Font size `14px`, `text-overflow: ellipsis` on overflow
- **Content (iframe)**: `width: 100%`, `height: 100%`, white background, monospace font (for text display)
- **Content (img)**: `max-width: 100%`, `max-height: 100%`, `object-fit: contain`

---

## 10. Build and Project Structure ✅

### 10.1 Directory Structure ✅

```
catscope-v2/
├── main.go                  # Entry point, CLI parsing, server startup
├── server.go                # HTTP routing, handlers
├── watcher.go               # File watching, WebSocket management
├── converter.go             # EPS conversion (ImageMagick invocation)
├── pathutil.go              # Path resolution, security validation
├── upload.go                # File upload endpoint, --max-upload-size parsing
├── frontend/                # Frontend assets (go:embed target)
│   ├── index.html           # Main page
│   ├── css/
│   │   └── style.css        # Stylesheet
│   ├── js/
│   │   └── app.js           # Main JavaScript
│   └── icons/
│       ├── favicon.svg      # Favicon (Section 7.1)
│       ├── folder.svg
│       ├── file.svg
│       ├── download.svg
│       ├── close.svg
│       └── clipboard.svg
├── go.mod
├── go.sum
└── README.md
```

### 10.2 Build Instructions ✅

```bash
# Standard build
go build -o catscope .

# Release build (size optimized)
go build -ldflags="-s -w" -o catscope .

# Cross-compilation examples
GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o catscope-linux-amd64 .
GOOS=darwin GOARCH=arm64 go build -ldflags="-s -w" -o catscope-darwin-arm64 .
GOOS=windows GOARCH=amd64 go build -ldflags="-s -w" -o catscope-windows-amd64.exe .
```

### 10.3 Go Dependencies ✅

| Library | Purpose |
|---|---|
| `nhooyr.io/websocket` | WebSocket server |
| `github.com/fsnotify/fsnotify` | File system monitoring |
| `golang.org/x/term` | Terminal detection (startup banner) |
| `github.com/yuin/goldmark` | Markdown to HTML rendering |
| `github.com/alecthomas/chroma/v2` | Syntax highlighting |
| `github.com/microcosm-cc/bluemonday` | HTML sanitization (XSS prevention) |

---

## 11. Verification Checklist

### 11.1 Basic Functionality

- [x] `go build` produces a single binary
- [x] Running `./catscope` starts the server and the file tree is displayed in the browser
- [x] `--bind`, `--port`, `--version` options work correctly
- [x] Warning message is displayed when using `--bind 0.0.0.0`
- [x] The main page and the login page link the favicon `/assets/icons/favicon.svg`, which is served before login, so the browser console shows no 404 for `/favicon.ico`

### 11.2 File Operations

- [x] Directory expand/collapse works
- [x] Directory tree auto-refreshes when files are created, deleted, or renamed
- [x] Clicking a file opens a preview window
- [x] Download button downloads the file

### 11.3 Preview

- [x] PNG, JPEG, GIF, WebP are displayed with `<img>`
- [x] SVG is natively displayed with `<img>`
- [x] PDF is displayed with the browser's built-in viewer via `<iframe>`
- [x] Text files (txt, csv, log, etc.) are displayed via `<iframe>`
- [x] HTML, XHTML and XML files are shown as source in the raw view
- [x] EPS is displayed as a PNG-converted preview in environments with ImageMagick
- [x] EPS shows an error message + download link in environments without ImageMagick

### 11.4 Window Operations

- [x] Preview windows can be dragged to move
- [x] Preview windows can be resized
- [x] Clicking a window brings it to the front
- [x] Close button closes the window

### 11.5 Clipboard

- [x] Copy button works for text files
- [x] Toast notification is displayed on successful copy

### 11.6 Real-Time Updates

- [x] Preview auto-updates when a file is modified
- [x] Auto-reconnects when WebSocket disconnects
- [x] File monitoring is restored after reconnection

### 11.7 Security

- [x] Files outside `TOP_DIR` cannot be accessed (path traversal via `../`, etc.)
- [x] Default binding is `127.0.0.1`
- [x] Requests whose `Host` is not an IP address, a localhost name, the machine's host name, a `--bind` name or an `--allowed-host` name get `403 Forbidden` on every endpoint
- [x] WebSocket connections whose `Origin` does not match `Host` are rejected with `403 Forbidden`
- [x] Scripts in HTML, XHTML, XML and SVG files do not run, in a preview, in a tab of its own or through a Markdown link, and Markdown does not load images from other hosts
- [x] The startup password must be at least 8 printable ASCII characters including a letter, a digit and a symbol (no spaces, control characters or non-ASCII characters); an empty or rule-breaking entry, or a confirmation that does not match, prints the reason and asks again from the first prompt, the third failed round exits with status 1, and a password that cannot be read exits with status 1 at once
- [x] With a password, the 5th consecutive failed login from an address (IPv6: /64) starts a wait of 1 s that doubles with each failure up to 5 minutes; during the wait `POST /login` returns 429 with `Retry-After` without checking the password, and the login page counts down with the Login button disabled

### 11.8 File Upload

- [x] Upload is disabled by default, enabled by `--allow-upload` or by answering `y`/`yes` after the password prompt, and always disabled with `--no-password`
- [x] `--no-password` with `--allow-upload`, and an invalid `--max-upload-size`, exit with status 1 before the password prompt
- [x] Startup prints `Upload: enabled` or `Upload: disabled`
- [x] `POST /api/upload/` returns the statuses of Section 3.6 (403 disabled/Origin/outside `TOP_DIR`, 404, 400, 409, 413, 415)
- [x] Same names: `rename` numbering, `overwrite` keeps the mode, `fail` and same-name directories give 409
- [x] New files get `0666` minus the umask; no temporary file remains after an error or a client disconnect
- [x] Drops on a directory row, a file row, the blank tree and the window area go where Section 7.8.1 says
- [x] Dialog: list editing, same-name choices with bulk choice, destination tree with the last destination, "Choose files"
- [x] Oversize files are not sent; folders are left out with a message
- [x] Progress toast with abort; failures stay until closed
- [x] After an upload, the destination is expanded and the saved rows are highlighted
- [x] With upload disabled, a drop shows a toast and does not open the file

### 11.9 Installation and Self-Update ✅

- [x] One-liner install command downloads the latest release and places it at `~/bin/catscope`
- [x] `--system-update` detects the running binary's path via `/proc/<PID>`
- [x] `--system-update` succeeds when the binary is writable
- [x] `--system-update` prints an error and exits when the binary is not writable
- [x] `--system-update` replaces the binary with the latest release from GitHub

---

## 12. Installation and Self-Update ✅

### 12.1 Supported Platforms

- Linux amd64 (additional platforms may be added in the future)

### 12.2 Installation

Release binaries are published on GitHub Releases at `github.com/hayamiz/catscope`. The recommended installation method is a one-liner using `curl` that downloads the latest release and installs it to `~/bin/catscope`:

```bash
curl -fsSL https://github.com/hayamiz/catscope/releases/latest/download/catscope-linux-amd64 -o ~/bin/catscope && chmod +x ~/bin/catscope
```

Prerequisites:
- `~/bin/` must exist (or be created beforehand)
- `~/bin/` should be in the user's `PATH`

The install script `scripts/install.sh` is the recommended way to install:

- Only linux/amd64 (`uname` reports `linux` and `x86_64`) is supported. On any other OS or architecture, the script exits with an error that points to building from source (`go build`).
- The install directory is `$CATSCOPE_INSTALL_DIR`, else `/usr/local/bin` for root, else `$XDG_BIN_HOME`, else `~/bin`.
- The binary is downloaded to a temporary file in the install directory (removed on exit or failure), verified, made executable, and moved into place with `mv -f`. An existing binary (even a running one) is never overwritten in place, and a failed download or verification leaves it untouched.
- Verification compares the SHA-256 of the download with the `catscope-linux-amd64` entry of the release's `SHA256SUMS` (uses `sha256sum`, or `shasum -a 256`). A mismatch is a fatal error. The script only warns and continues when no hashing tool exists or when `SHA256SUMS` cannot be downloaded (releases before v2.5.0 do not publish it).

### 12.2.1 Release Artifacts

- Release binaries are built with `CGO_ENABLED=0` and `-trimpath`, so they are statically linked and contain no build-host paths.
- Each GitHub release carries `catscope-linux-amd64` and `SHA256SUMS` (lines of the form `<sha256>  catscope-linux-amd64`). `SHA256SUMS` detects corruption; it is not a signature.
- `scripts/create-release.sh` requires a clean working tree, the `master` branch, `HEAD` equal to its upstream, and a passing `make lint test` before building; it never modifies `VERSION`. See `DEVELOPMENT.md` for the procedure.

### 12.3 Self-Update (`--system-update`)

Running `catscope --system-update` updates the binary in-place to the latest release.

**Behavior**:

1. Determine the absolute path of the currently running binary by reading `/proc/<PID>/exe` (where `<PID>` is the process's own PID)
2. Check that the binary file is writable by the current user
   - If not writable: print an error message (e.g., `Error: cannot update <path>: permission denied`) and exit with a non-zero status
3. Fetch the latest release binary from GitHub Releases (`https://github.com/hayamiz/catscope/releases/latest/download/catscope-linux-amd64`)
4. Replace the running binary at the resolved path with the downloaded binary
   - Write to a temporary file in the same directory first, then atomically rename to avoid corruption on failure
5. Preserve the original file permissions
6. Print the updated version on success (e.g., `Updated catscope to v2.x.x`)

**Notes**:
- This feature relies on `/proc/<PID>/exe`, which is Linux-specific
- No restart is performed after the update; the user must re-run catscope manually
