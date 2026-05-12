#!/usr/bin/env sh
set -eu

repo="${SAMO_REPO:-github.com/techgurulabs/samo}"
version="${SAMO_VERSION:-latest}"
install_dir="${SAMO_INSTALL_DIR:-$HOME/.local/bin}"

say() {
  printf '%s\n' "$*"
}

fail() {
  printf 'samo install: %s\n' "$*" >&2
  exit 1
}

need() {
  command -v "$1" >/dev/null 2>&1 || fail "$1 is required"
}

usage() {
  cat <<'USAGE'
Samo installer

Usage:
  curl -fsSL https://samo.techguru.uz/install.sh | sh

Environment:
  SAMO_VERSION      Go module version, tag, branch, or latest. Default: latest
  SAMO_INSTALL_DIR  Destination directory. Default: $HOME/.local/bin
  SAMO_REPO         Module path. Default: github.com/techgurulabs/samo

Examples:
  curl -fsSL https://samo.techguru.uz/install.sh | SAMO_VERSION=main sh
  curl -fsSL https://samo.techguru.uz/install.sh | SAMO_INSTALL_DIR=/usr/local/bin sh
USAGE
}

if [ "${1:-}" = "--help" ] || [ "${1:-}" = "-h" ]; then
  usage
  exit 0
fi

need go

case "$install_dir" in
  /*) ;;
  *) fail "SAMO_INSTALL_DIR must be an absolute path" ;;
esac

mkdir -p "$install_dir"

say "Installing Samo ${version} into ${install_dir}"
GOBIN="$install_dir" go install \
  -trimpath \
  -ldflags "-s -w -X main.Version=${version}" \
  "${repo}/cmd/samo@${version}"

if [ ! -x "${install_dir}/samo" ]; then
  fail "install completed but ${install_dir}/samo was not found"
fi

say "Installed: ${install_dir}/samo"
"${install_dir}/samo" -version || true

case ":${PATH}:" in
  *":${install_dir}:"*) ;;
  *)
    say ""
    say "Add Samo to your PATH:"
    say "  export PATH=\"${install_dir}:\$PATH\""
    ;;
esac

say ""
say "Next:"
say "  samo -config configs/example.yaml"
