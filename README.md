# Catscope

A web-based file browser for remote development servers. Run a single binary and browse files (images, PDF, SVG, text, EPS, etc.) from your web browser with real-time change notifications.

## Installation

```bash
curl -fsSL https://raw.githubusercontent.com/hayamiz/catscope/master/scripts/install.sh | sh
```

This downloads the latest release binary to `~/bin/catscope`. Set `CATSCOPE_INSTALL_DIR` to change the install location.

Prebuilt binaries are statically linked and published for **linux/amd64** only; the installer refuses other platforms (build from source instead). The installer verifies the download against the release's `SHA256SUMS` when `sha256sum` or `shasum` is available, and replaces an existing binary only after the check passes.

### Build from source

```bash
git clone https://github.com/hayamiz/catscope.git
cd catscope
go build -ldflags="-s -w -X main.version=$(cat VERSION)" -o catscope .
```

## Usage

```bash
catscope
```

Open [http://localhost:4567](http://localhost:4567/) in your browser. Files in the current directory will be browsable.

At startup, catscope asks you to choose a password for its login page (skip this with `--no-password`). The password must be at least 8 characters long, contain at least one letter, one digit and one symbol, and use only printable ASCII characters (no spaces or non-ASCII characters); otherwise catscope says which rules are not met and asks again, up to three times.

### Options

| Option | Short | Default | Description |
|---|---|---|---|
| `--bind ADDRESS` | `-o` | `127.0.0.1` | IP address to bind to |
| `--port PORT` | `-p` | `4567` | Port number to listen on |
| `--directory DIR` | `-C` | Current directory | Directory to serve files from |
| `--no-password` | — | — | Skip password authentication |
| `--allowed-host NAME` | — | — | Accept this host name in the `Host` header (comma-separated or repeated; see below) |
| `--allow-upload` | — | — | Enable file upload without asking (not with `--no-password`; see below) |
| `--max-upload-size SIZE` | — | `100MB` | Maximum size of one uploaded file (`500MB`, `2GB`; `0` for no limit) |
| `--system-update` | — | — | Self-update the binary to the latest release |
| `--version` | `-v` | — | Display version and exit |

### Binding to all interfaces

```bash
catscope --bind 0.0.0.0
```

**WARNING**: This makes all files in the current directory accessible from any reachable host. Use firewalls or other access controls to restrict connections.

### Allowed host names

To protect against DNS rebinding, catscope answers `403 Forbidden` to requests whose `Host` header is not one of:

- an IP address (`http://127.0.0.1:4567`, `http://192.168.1.10:4567`)
- `localhost` or a name ending in `.localhost`
- this machine's host name exactly as `hostname` prints it (`http://devbox:4567`)
- the `--bind` value when it is a name
- a name given with `--allowed-host`

To open catscope by another name, such as a fully qualified domain name, list it (no wildcards, no port):

```bash
catscope --bind 0.0.0.0 --allowed-host devbox.lab.example.jp,files.example.com
```

Behind a reverse proxy, the proxy must pass the original `Host` header, and that name must be given to `--allowed-host`. Proxies that rewrite `Host` are not supported (live reload over WebSocket and uploads would be rejected). For nginx:

```nginx
location / {
    proxy_pass http://127.0.0.1:4567;
    proxy_set_header Host $host;
    proxy_http_version 1.1;
    proxy_set_header Upgrade $http_upgrade;
    proxy_set_header Connection "upgrade";
}
```

### File upload

Upload is off by default. After you enter the password at startup, catscope asks `Enable file upload? [y/N]`; answer `y` to enable it, or start with `--allow-upload` to skip the question. Upload is never available with `--no-password`.

When enabled, drag files from your file manager onto the directory tree (a directory row uploads into that directory, a file row into the file's directory, the blank area to the top), or onto the window area to open the upload dialog, where you can choose the destination and what to do with files whose names already exist (rename, overwrite or skip). The **Upload** button in the header opens the same dialog with a file chooser. Folders are not uploaded.

From the command line, with a session cookie from the browser:

```bash
curl -b 'catscope_session=...' -H 'Content-Type: application/octet-stream' \
     --data-binary @report.pdf 'http://127.0.0.1:4567/api/upload/docs?name=report.pdf&conflict=rename'
```

## Features

- **Single binary** — all frontend assets embedded, no external dependencies
- **Directory tree** — expand/collapse with hidden file support
- **File preview** — images (JPEG, PNG, GIF, WebP, SVG), PDF, text files, EPS (with optional ImageMagick)
- **Draggable/resizable windows** — multiple preview windows with z-index management
- **Live reload** — files auto-refresh when modified (WebSocket + fsnotify)
- **Clipboard copy** — one-click copy for text file contents
- **Download** — download any file directly from the browser
- **Upload** — optional drag-and-drop upload with a destination dialog, conflict handling and progress (requires a password)
- **Security** — path traversal prevention; localhost-only by default; Host header and WebSocket Origin validation against DNS rebinding

## Optional Dependencies

- **ImageMagick** (`convert`, `identify`) — required only for EPS file preview conversion. All other features work without it.

## Development

See [DEVELOPMENT.md](DEVELOPMENT.md) for dev container setup, build instructions, and release workflow.

## License

MIT
