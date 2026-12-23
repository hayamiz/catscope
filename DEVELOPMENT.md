# Development Environment Setup

## Prerequisites

- Docker (or a compatible container runtime such as Podman)
- Node.js and npm (for installing the devcontainer CLI)

## Installing the Dev Container CLI

Install the [Dev Container CLI](https://github.com/devcontainers/cli) globally via npm:

```bash
npm install -g @devcontainers/cli
```

Verify the installation:

```bash
devcontainer --version
```

## Building the Dev Container

Run the build script from the project root:

```bash
./etc/devcontainer-build.sh
```

This builds the Docker image defined in `.devcontainer/Dockerfile`, passing your host UID/GID so that file permissions are consistent between host and container.

## Entering the Dev Container

To open a bash shell inside the container:

```bash
./etc/devcontainer-shell.sh
```

This starts the container (if not already running) and drops you into an interactive bash session as the `ubuntu` user.

## Claude Code (AWS Bedrock)

This project uses Claude Code with AWS Bedrock as the backend. The Dev Container is pre-configured with the following environment variables:

```bash
CLAUDE_CODE_USE_BEDROCK=1
AWS_REGION=us-east-1
ANTHROPIC_MODEL='us.anthropic.claude-opus-4-6-v1'
ANTHROPIC_DEFAULT_HAIKU_MODEL='us.anthropic.claude-haiku-4-5-20251001-v1:0'
```

Authentication is role-based. The host instance (e.g., an EC2 instance) must have an IAM role attached that grants access to the Bedrock API. The container inherits the instance metadata credentials automatically, so no additional credential configuration is needed.

### Claude Code Settings Override

The Dev Container overrides the project-level Claude Code settings (`.claude/settings.json`) with a devcontainer-specific version. This is achieved via a bind mount in `.devcontainer/devcontainer.json`:

```
etc/devcontainer-settings.json  →  (mounted as)  .claude/settings.json
```

- **`.claude/settings.json`** — the project-level settings used on the host (outside the container).
- **`etc/devcontainer-settings.json`** — the settings applied inside the Dev Container. Edit this file to change permissions or other Claude Code settings for the containerized environment.

Both files are committed to the repository. When the Dev Container starts, the mount replaces `.claude/settings.json` with `devcontainer-settings.json`, so the host settings are not visible inside the container.

## Go Toolchain

The `toolchain` line in `go.mod` names the Go release used to build and test catscope (`go1.27.5` at the time of writing); the `go` line is the minimum version for building from source. With the default `GOTOOLCHAIN=auto`, a local Go 1.21 or later that is older than the `toolchain` line downloads that release the first time (into the module cache, verified against the Go checksum database) and runs it for every `go` command in this repository: `make`, `go build`, `go test`, the e2e test server, and editors. A newer local Go is used as it is. Check which release runs with `go version` in the repository.

The first download needs network access. Offline, or with `GOTOOLCHAIN=local`, the local Go is used if it meets the `go` line.

## Make Targets

Common tasks are available via `make`:

```bash
make help               # Show all targets
make build              # Build binary (dev, no version)
make build-release      # Build with version embedded
make build-release-linux # Cross-build linux/amd64 release binary
make vet                # Run go vet
make fmt                # Check formatting
make fmt-fix            # Auto-format all Go files
make lint               # Run vet + format check
make test               # Run Go unit tests
make test-cover         # Run tests with coverage report
make test-e2e           # Run Playwright integration tests
make test-all           # Run all tests (unit + e2e)
make vuln               # Run govulncheck (needs network access)
make tidy-check         # Fail if go.mod/go.sum are not tidy
make release            # Create GitHub release (interactive)
make run                # Build and run the server
make clean              # Remove build artifacts
```

## Versioning

The canonical version number is stored in the `VERSION` file at the project root. The version string is injected at build time via `-ldflags`, reading from this file:

```bash
go build -ldflags="-s -w -X main.version=$(cat VERSION)" -o catscope .
```

Development builds (plain `go build`) default to `dev`. Always update both `VERSION` and [NEWS.md](NEWS.md) when preparing a release.

## Creating a Release

Before running the script:

1. Update `VERSION` and add a `## v<VERSION>` section to [NEWS.md](NEWS.md).
2. Commit both, and push `master`. The script never edits or commits `VERSION`/`NEWS.md`, and the tag must point at a pushed commit.
3. Optionally run the e2e tests (`make test-e2e`; needs Playwright and its browsers). The script does not run them.
4. Make sure the `toolchain` line in `go.mod` names the latest patch release of its Go minor version, which carries the standard library security fixes (see [Go Toolchain](#go-toolchain)). To move to a newer patch release, update the line, then commit and push `go.mod`:

```bash
go get toolchain@go1.X.Y
```

Run the interactive release script:

```bash
make release
# or directly:
./scripts/create-release.sh
```

The script will guide you through:

1. Verifying prerequisites: a clean working tree, the `master` branch, `HEAD` equal to its upstream (after `git fetch`), and gh auth
2. Running `make lint test` (the release is aborted on failure)
3. Checking the Go toolchain against the latest patch release (warns and asks before continuing with an older one)
4. Validating the VERSION file (answering "no" exits so you can fix and commit it)
5. Ensuring NEWS.md has an entry for the release
6. Building the release binary (`CGO_ENABLED=0`, `-trimpath`), checking that it is statically linked, and generating `SHA256SUMS`
7. Creating and pushing the git tag
8. Creating the GitHub release with release notes, attaching `catscope-linux-amd64` and `SHA256SUMS`

Each step requires explicit confirmation, and the script will validate prerequisites before proceeding. The binary and `SHA256SUMS` are also archived in `releases/v<VERSION>/`. `scripts/install.sh` verifies downloads against the published `SHA256SUMS`.

### GitHub authentication for `gh release create`

`gh` requires authentication via `gh auth login`. The token (classic PAT or fine-grained PAT) must have the following permissions:

| Token type | Required scope |
|---|---|
| Classic PAT | `repo` (Full control of private repositories) |
| Fine-grained PAT | **Contents**: Read and write, **Metadata**: Read-only |

For fine-grained PATs, the token must be scoped to the `hayamiz/catscope` repository (or the organization). The **Contents** permission covers both release creation and asset uploads.

## GitHub CLI (`gh`) Authentication in the Container

The Dev Container bind-mounts the host's `gh` config directory into the container so that `gh auth` credentials are shared. The mount source is determined by the `GH_CONFIG_DIR` environment variable on the host.

### CLI scripts (automatic)

The `etc/devcontainer-build.sh` and `etc/devcontainer-shell.sh` scripts automatically set `GH_CONFIG_DIR` to `${XDG_CONFIG_HOME:-$HOME/.config}/gh`, so no additional setup is needed.

### VSCode (manual setup required)

When opening the Dev Container from VSCode, the `GH_CONFIG_DIR` environment variable must be available in the host shell environment that VSCode inherits. Add the following to your shell profile (`~/.bashrc`, `~/.zshrc`, etc.):

```bash
export GH_CONFIG_DIR="${XDG_CONFIG_HOME:-$HOME/.config}/gh"
```

Then restart VSCode (or reload the window) so it picks up the new variable.

## Using with VSCode

Alternatively, open the project in VSCode and run **Dev Containers: Reopen in Container** from the command palette (`Ctrl+Shift+P`).
