#!/bin/bash
set -euo pipefail

# Color codes for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
CYAN='\033[0;36m'
NC='\033[0m' # No Color

# Helper functions
error() {
    echo -e "${RED}✗ Error: $1${NC}" >&2
    exit 1
}

success() {
    echo -e "${GREEN}✓ $1${NC}"
}

warn() {
    echo -e "${YELLOW}⚠ $1${NC}"
}

info() {
    echo -e "${CYAN}$1${NC}"
}

prompt_yn() {
    local prompt="$1"
    local response
    while true; do
        read -r -p "$(echo -e "${CYAN}${prompt} [y/n]:${NC} ")" response
        case "$response" in
            [yY]|[yY][eE][sS]) return 0 ;;
            [nN]|[nN][oO]) return 1 ;;
            *) echo "Please answer y or n." ;;
        esac
    done
}

prompt_input() {
    local prompt="$1"
    local response
    read -r -p "$(echo -e "${CYAN}${prompt}:${NC} ")" response
    echo "$response"
}

# Phase 1: Prerequisites Check
echo ""
info "==> Phase 1: Prerequisites Check"
echo ""

# Check if in git repository
if ! git rev-parse --git-dir > /dev/null 2>&1; then
    error "Not in a git repository"
fi
success "Git repository detected"

# Require a clean working tree (also catches untracked files)
info "Checking working tree..."
if [ -n "$(git status --porcelain)" ]; then
    git status --short >&2
    error "Working tree is not clean. Commit or stash all changes (including VERSION and NEWS.md) first"
fi
success "Working tree is clean"

# Require the master branch
BRANCH=$(git rev-parse --abbrev-ref HEAD)
if [ "$BRANCH" != "master" ]; then
    error "Current branch is '${BRANCH}', but releases must be made from 'master'"
fi
success "On branch master"

# Run git fetch
info "Fetching remote refs..."
if ! git fetch; then
    error "git fetch failed"
fi
success "Remote refs updated"

# Require HEAD to equal its upstream, so the tag points at a pushed commit
if ! UPSTREAM=$(git rev-parse --verify --quiet '@{upstream}'); then
    error "master has no upstream branch. Push it first: git push -u origin master"
fi
if [ "$(git rev-parse HEAD)" != "$UPSTREAM" ]; then
    error "HEAD differs from its upstream (unpushed or unpulled commits). Push master (or pull) first"
fi
success "HEAD matches upstream"

# Check gh authentication
info "Checking GitHub CLI authentication..."
if ! gh auth status &>/dev/null; then
    error "GitHub CLI not authenticated. Run: gh auth login"
fi
success "GitHub CLI authenticated"

# Run lint and unit tests (e2e tests are optional: see DEVELOPMENT.md)
info "Running make lint test..."
if ! make lint test; then
    error "make lint test failed. Fix the problems before releasing"
fi
success "Lint and tests passed"

# Check the Go toolchain: releases should be built with the latest patch of the
# Go minor version in use (it carries the standard library security fixes).
# The go command runs the release named by the toolchain line of go.mod when
# the local Go is older, so LOCAL_GO is normally that release.
LOCAL_GO=$(go env GOVERSION)
info "Go toolchain: $(go version)"
GO_JSON=$(curl -fsS --max-time 10 'https://go.dev/dl/?mode=json' 2>/dev/null || true)
LOCAL_MINOR=$(echo "$LOCAL_GO" | sed -n 's/^go\([0-9]*\.[0-9]*\).*/\1/p')
LATEST_GO=""
if [ -n "$GO_JSON" ] && [ -n "$LOCAL_MINOR" ]; then
    LATEST_GO=$(echo "$GO_JSON" | grep -o "\"version\": *\"go${LOCAL_MINOR}\(\.[0-9]*\)\?\"" \
        | sed 's/.*"\(go[^"]*\)"$/\1/' | sort -V | tail -1 || true)
fi
if [ -z "$LATEST_GO" ]; then
    warn "Could not determine the latest Go patch release (offline?)"
    if ! prompt_yn "Build the release with ${LOCAL_GO} anyway?"; then
        error "Aborted by user"
    fi
elif [ "$(printf '%s\n%s\n' "$LATEST_GO" "$LOCAL_GO" | sort -V | tail -1)" != "$LOCAL_GO" ]; then
    warn "Go in use is ${LOCAL_GO}, but the latest patch release is ${LATEST_GO}"
    info "Update the toolchain line in go.mod, then commit and push it:  go get toolchain@${LATEST_GO}"
    if ! prompt_yn "Continue with ${LOCAL_GO} anyway?"; then
        error "Aborted by user"
    fi
else
    success "Go ${LOCAL_GO} is the latest patch release"
fi

# Phase 2: Version Validation
echo ""
info "==> Phase 2: Version Validation"
echo ""

if [ ! -f VERSION ]; then
    error "VERSION file not found"
fi

VERSION=$(cat VERSION)
info "Current VERSION file: ${VERSION}"

# Get latest release
LATEST_RELEASE=$(gh release list --limit 1 | awk '{print $1}' || echo "")
if [ -n "$LATEST_RELEASE" ]; then
    info "Latest GitHub release: ${LATEST_RELEASE}"

    if [ "v${VERSION}" = "$LATEST_RELEASE" ]; then
        warn "VERSION matches the latest release! This appears to be a duplicate."
    fi
else
    info "No existing releases found"
fi

echo ""
if ! prompt_yn "Is VERSION file (${VERSION}) correct?"; then
    info "Edit VERSION and NEWS.md, commit and push them to master, then run this script again."
    exit 1
fi

# Phase 3: NEWS.md Check
echo ""
info "==> Phase 3: NEWS.md Check"
echo ""

if [ ! -f NEWS.md ]; then
    error "NEWS.md file not found"
fi

# Check if NEWS.md has section for this version
if grep -q "^## v${VERSION}" NEWS.md; then
    success "NEWS.md has entry for v${VERSION}"
    echo ""
    info "Release notes preview:"
    echo "---"
    sed -n "/^## v${VERSION}/,/^## v/{/^## v${VERSION}/d;/^## v/d;p;}" NEWS.md | head -20
    echo "---"
    echo ""
else
    warn "NEWS.md does not have an entry for v${VERSION}"
    echo ""
    info "How would you like to create the NEWS.md entry?"
    echo "  1) Generate with Claude Code (experimental)"
    echo "  2) Edit manually"
    echo ""

    CHOICE=$(prompt_input "Enter choice [1-2]")

    case "$CHOICE" in
        1)
            info "Generating NEWS.md entry with Claude Code..."
            LAST_TAG=$(git describe --tags --abbrev=0 2>/dev/null || echo "")
            PROMPT="Generate a NEWS.md entry for version ${VERSION} by reviewing git commits"
            if [ -n "$LAST_TAG" ]; then
                PROMPT="${PROMPT} since ${LAST_TAG}"
            fi
            PROMPT="${PROMPT}. Follow the format used in NEWS.md. Include a brief summary and list of features/changes."

            info "Running: claude \"${PROMPT}\""
            if claude "$PROMPT"; then
                success "Claude Code completed"
                info "Please verify the generated entry in NEWS.md"
                read -r -p "Press Enter to continue..."
            else
                warn "Claude Code generation failed or was cancelled"
                info "Please edit NEWS.md manually"
                read -r -p "Press Enter when NEWS.md is ready..."
            fi
            ;;
        2)
            info "Please edit NEWS.md to add a section for v${VERSION}"
            info "Expected format:"
            echo ""
            echo "## v${VERSION} ($(date +%Y-%m-%d))"
            echo ""
            echo "### Features"
            echo "- Feature 1"
            echo "- Feature 2"
            echo ""
            read -r -p "Press Enter when NEWS.md is ready..."
            ;;
        *)
            error "Invalid choice"
            ;;
    esac

    # Re-check if section exists now
    if ! grep -q "^## v${VERSION}" NEWS.md; then
        error "NEWS.md still does not have an entry for v${VERSION}"
    fi
    success "NEWS.md entry confirmed for v${VERSION}"
fi

# Phase 4: Build Release Binary
echo ""
info "==> Phase 4: Build Release Binary"
echo ""

info "Building release binary (linux/amd64)..."
if ! make build-release-linux; then
    error "Release build failed"
fi

BINARY="catscope-linux-amd64"
if [ ! -f "$BINARY" ]; then
    error "Release binary not found: ${BINARY}"
fi

success "Release binary built: ${BINARY}"

# The release binary must be statically linked (no dependency on the host libc)
if file "$BINARY" | grep -q "statically linked" || ldd "$BINARY" 2>&1 | grep -q "not a dynamic executable"; then
    success "Binary is statically linked"
else
    error "${BINARY} is not statically linked"
fi

# Generate SHA256SUMS (used by scripts/install.sh to verify downloads)
if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$BINARY" > SHA256SUMS
elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 "$BINARY" > SHA256SUMS
else
    error "Neither sha256sum nor shasum found"
fi
success "Checksums written: $(cat SHA256SUMS)"

# Archive binary and checksums to releases/ directory
ARCHIVE_DIR="releases/v${VERSION}"
mkdir -p "$ARCHIVE_DIR"
cp "$BINARY" SHA256SUMS "$ARCHIVE_DIR/"
success "Binary and SHA256SUMS archived to ${ARCHIVE_DIR}/"

# Phase 5: Create Git Tag
echo ""
info "==> Phase 5: Create Git Tag"
echo ""

TAG="v${VERSION}"
if git rev-parse "$TAG" >/dev/null 2>&1; then
    warn "Tag ${TAG} already exists locally"
    if ! prompt_yn "Continue anyway?"; then
        error "Aborted by user"
    fi
fi

echo ""
if prompt_yn "Create and push git tag ${TAG}?"; then
    git tag "$TAG"
    success "Tag ${TAG} created"

    git push origin "$TAG"
    success "Tag ${TAG} pushed to origin"
else
    error "Git tag creation cancelled. You can complete the release manually with:\n  git tag ${TAG}\n  git push origin ${TAG}\n  gh release create ${TAG} --title ${TAG} --notes-file <(sed -n \"/^## v${VERSION}/,/^## v/{/^## v${VERSION}/d;/^## v/d;p;}\" NEWS.md) ${BINARY} SHA256SUMS"
fi

# Phase 6: Create GitHub Release
echo ""
info "==> Phase 6: Create GitHub Release"
echo ""

info "Extracting release notes from NEWS.md..."
RELEASE_NOTES=$(sed -n "/^## v${VERSION}/,/^## v/{/^## v${VERSION}/d;/^## v/d;p;}" NEWS.md)

if [ -z "$RELEASE_NOTES" ]; then
    warn "No release notes found in NEWS.md"
    RELEASE_NOTES="Release v${VERSION}"
fi

echo ""
info "Release notes preview:"
echo "---"
echo "$RELEASE_NOTES" | head -20
echo "---"
echo ""

if prompt_yn "Create GitHub release ${TAG} with these notes?"; then
    info "Creating GitHub release..."
    RELEASE_URL=$(gh release create "$TAG" \
        --title "$TAG" \
        --notes "$RELEASE_NOTES" \
        "$BINARY" SHA256SUMS | grep -o 'https://[^ ]*' || echo "")

    if [ -n "$RELEASE_URL" ]; then
        success "GitHub release created: ${RELEASE_URL}"
    else
        success "GitHub release created"
        RELEASE_URL="https://github.com/$(gh repo view --json nameWithOwner -q .nameWithOwner)/releases/tag/${TAG}"
        info "Release URL: ${RELEASE_URL}"
    fi
else
    error "GitHub release cancelled. You can complete the release manually with:\n  gh release create ${TAG} --title ${TAG} --notes-file <(sed -n \"/^## v${VERSION}/,/^## v/{/^## v${VERSION}/d;/^## v/d;p;}\" NEWS.md) ${BINARY} SHA256SUMS"
fi

# Phase 7: Summary
echo ""
info "==> Phase 7: Summary"
echo ""

success "Release v${VERSION} completed successfully!"
echo ""
info "Release details:"
echo "  - Version: ${VERSION}"
echo "  - Tag: ${TAG}"
echo "  - Binary: ${BINARY}"
echo "  - Checksums: SHA256SUMS"
echo "  - Archive: ${ARCHIVE_DIR}/"
if [ -n "$RELEASE_URL" ]; then
    echo "  - URL: ${RELEASE_URL}"
fi
echo ""
info "Cleanup recommendation:"
echo "  make clean    # Remove build artifacts"
echo ""
