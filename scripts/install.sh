#!/usr/bin/env bash
# Install a prebuilt thinkthinking binary from GitHub Releases.
set -euo pipefail

RELEASES="https://github.com/thinkthinking/cli/releases"
BINARY="thinkthinking"

fail() {
  printf 'thinkthinking: %s\n' "$*" >&2
  exit 1
}

usage() {
  cat <<'HELP'
Usage: install.sh [--update]

Install the latest stable release, or update an existing native install.
Supported platforms: macOS and Linux (amd64/arm64).

  THINKTHINKING_INSTALL_DIR  Destination directory (default: $HOME/.local/bin).
                             --update also checks the old /usr/local/bin default.
  THINKTHINKING_VERSION      Release to install (default: latest; e.g. v0.1.5).
HELP
}

platform() {
  local os arch
  os=$(uname -s)
  arch=$(uname -m)
  case "$os" in
    Darwin) os=darwin ;;
    Linux) os=linux ;;
    *) fail "unsupported OS: $os (use the matching GitHub Release asset)" ;;
  esac
  case "$arch" in
    x86_64|amd64) arch=amd64 ;;
    arm64|aarch64) arch=arm64 ;;
    *) fail "unsupported architecture: $arch" ;;
  esac
  printf '%s_%s\n' "$os" "$arch"
}

download() {
  curl -fsSL --connect-timeout 15 --max-time 180 --retry 2 "$@"
}

resolve_tag() {
  local version=${THINKTHINKING_VERSION:-latest} tag_url tag
  if [[ "$version" == latest ]]; then
    tag_url=$(download --head -o /dev/null -w '%{url_effective}' "$RELEASES/latest") \
      || fail 'could not look up the latest release on GitHub'
    [[ "$tag_url" == "$RELEASES/tag/"* ]] || fail 'could not find a stable GitHub Release'
    tag=${tag_url#"$RELEASES/tag/"}
  else
    tag=v${version#v}
  fi
  [[ "$tag" =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?(\+[0-9A-Za-z.-]+)?$ ]] \
    || fail "invalid release version: $tag"
  printf '%s\n' "$tag"
}

sha256() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum < "$1"
  elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 < "$1"
  else
    fail 'sha256sum or shasum is required to verify the download'
  fi
}

# Clean only the files created in our private staging directory.
cleanup() {
  local file
  for file in "$stage/$archive" "$stage/checksums.txt" "$stage/$BINARY"; do
    if [[ -e "$file" ]]; then rm -- "$file"; fi
  done
  rmdir -- "$stage"
}

main() {
  local update=false
  [[ $# -le 1 ]] || fail 'expected at most one argument (see --help)'
  case "${1:-}" in
    '') ;;
    --update) update=true ;;
    -h|--help) usage; return ;;
    *) fail "unknown argument: $1 (see --help)" ;;
  esac

  local target tag install_dir destination expected actual info on_path action
  target=$(platform)
  install_dir=${THINKTHINKING_INSTALL_DIR:-${HOME:?HOME is not set}/.local/bin}
  if [[ "$update" == true && -z "${THINKTHINKING_INSTALL_DIR:-}" \
    && ! -e "$install_dir/$BINARY" && ! -L "$install_dir/$BINARY" \
    && -f "/usr/local/bin/$BINARY" && ! -L "/usr/local/bin/$BINARY" ]]; then
    install_dir=/usr/local/bin
  fi
  destination=$install_dir/$BINARY
  [[ ! -L "$destination" ]] || fail "$destination is a symlink; use its package manager or choose a different install directory"
  if [[ "$update" == true && ! -f "$destination" ]]; then
    fail "no installation found at $destination; omit --update to install, or set THINKTHINKING_INSTALL_DIR"
  fi
  if [[ -e "$destination" && ! -f "$destination" ]]; then
    fail "$destination is not a regular file"
  fi
  mkdir -p -- "$install_dir" || fail "cannot create $install_dir; set THINKTHINKING_INSTALL_DIR to a writable directory"
  install_dir=$(cd -- "$install_dir" >/dev/null && pwd -P)
  destination=$install_dir/$BINARY
  [[ -w "$install_dir" ]] || fail "$install_dir is not writable; choose a writable directory with THINKTHINKING_INSTALL_DIR"

  tag=$(resolve_tag)
  # Staging on the destination filesystem lets mv replace the old binary atomically.
  # These two variables are also used by the EXIT trap after main returns.
  archive="${BINARY}_${tag#v}_${target}.tar.gz"
  stage=$(mktemp -d "$install_dir/.${BINARY}.XXXXXX") || fail "cannot stage files in $install_dir"
  trap cleanup EXIT
  trap 'exit 129' HUP
  trap 'exit 130' INT
  trap 'exit 143' TERM

  printf 'Downloading thinkthinking %s (%s)...\n' "$tag" "$target" >&2
  download -o "$stage/checksums.txt" "$RELEASES/download/$tag/checksums.txt" \
    || fail "could not download checksums for $tag"
  expected=$(awk -v name="$archive" '$2 == name { print $1 }' "$stage/checksums.txt")
  [[ "$expected" =~ ^[0-9a-f]{64}$ ]] || fail "missing or invalid checksum for $archive"
  download -o "$stage/$archive" "$RELEASES/download/$tag/$archive" || fail "could not download $archive"
  actual=$(sha256 "$stage/$archive")
  [[ "${actual%% *}" == "$expected" ]] || fail "checksum mismatch for $archive; installation unchanged"

  tar -xOzf "$stage/$archive" "$BINARY" > "$stage/$BINARY" || fail "could not extract $BINARY from $archive"
  [[ -s "$stage/$BINARY" ]] || fail "the downloaded binary is empty"
  chmod 0755 "$stage/$BINARY"
  # Releases before v0.1.3 exposed a version subcommand instead of the flag.
  if ! info=$("$stage/$BINARY" --version 2>&1); then
    case "$tag" in
      v0.1.[012]) info=$("$stage/$BINARY" version 2>&1) || fail "downloaded binary failed its version check: $info" ;;
      *) fail "downloaded binary failed its version check: $info" ;;
    esac
  fi

  action=Installed
  if [[ -f "$destination" ]]; then action=Updated; fi
  mv -f -- "$stage/$BINARY" "$destination" || fail "could not replace $destination"
  printf '%s %s\n%s\n' "$action" "$destination" "$info" >&2

  on_path=$(type -P "$BINARY" || true)
  if [[ -z "$on_path" || ! "$on_path" -ef "$destination" ]]; then
    if [[ -n "$on_path" ]]; then printf 'PATH currently resolves thinkthinking to %s.\n' "$on_path" >&2; fi
    printf 'Put the install directory first on PATH: export PATH=%q:"$PATH"\n' "$install_dir" >&2
  fi
}

main "$@"
