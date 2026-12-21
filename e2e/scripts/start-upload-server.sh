#!/usr/bin/env bash
# Starts catscope with file upload enabled for the e2e tests.
#
# Upload needs password authentication, and catscope reads the password from
# a terminal (term.ReadPassword). So the server runs under util-linux
# `script`, which gives it a pseudo-terminal, and the password and its
# confirmation are typed into that terminal. --allow-upload skips the upload
# question. The server serves DIR, which is emptied at start and removed when
# this script exits.
#
# Usage: start-upload-server.sh PORT DIR PASSWORD MAX_UPLOAD_SIZE
set -euo pipefail

port="${1:?usage: $0 PORT DIR PASSWORD MAX_UPLOAD_SIZE}"
dir="${2:?usage: $0 PORT DIR PASSWORD MAX_UPLOAD_SIZE}"
password="${3:?usage: $0 PORT DIR PASSWORD MAX_UPLOAD_SIZE}"
max_size="${4:?usage: $0 PORT DIR PASSWORD MAX_UPLOAD_SIZE}"

# DIR is emptied and removed: refuse anything but a dedicated test directory.
case "$(basename "$dir")" in
  catscope-e2e-upload-*) ;;
  *)
    echo "refusing to use $dir: its name must start with catscope-e2e-upload-" >&2
    exit 1
    ;;
esac

repo="$(cd "$(dirname "$0")/../.." && pwd)"
bindir="$(mktemp -d)"
cleanup() {
  rm -rf "$bindir" "$dir"
}
trap cleanup EXIT
trap 'exit 143' TERM
trap 'exit 130' INT

(cd "$repo" && go build -o "$bindir/catscope" .)

rm -rf "$dir"
mkdir -p "$dir"

# `sleep infinity` keeps the terminal's input open, so that `script` does not
# see the end of its input and close the terminal. When Playwright stops the
# server it signals this process group; `script` passes SIGTERM to catscope.
{
  printf '%s\n%s\n' "$password" "$password"
  exec sleep infinity
} | script --quiet --return \
  --command "$(printf '%q ' "$bindir/catscope" --port "$port" --directory "$dir" --allow-upload --max-upload-size "$max_size" --quiet)" \
  /dev/null
