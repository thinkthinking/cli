#!/usr/bin/env bash
set -euo pipefail

installer=$(cd -- "$(dirname -- "$0")" && pwd)/install.sh
sandbox=$(mktemp -d)
trap 'rm -r -- "$sandbox"' EXIT
export HOME="$sandbox/home with spaces" FIXTURES="$sandbox/releases"
# Exercise each runner's actual platform mapping and native tar/checksum tools.
export MOCK_OS="$(uname -s)" MOCK_ARCH="$(uname -m)"
case "$MOCK_OS" in Darwin) os=darwin ;; Linux) os=linux ;; *) exit 2 ;; esac
case "$MOCK_ARCH" in arm64|aarch64) arch=arm64 ;; x86_64|amd64) arch=amd64 ;; *) exit 2 ;; esac
platform="${os}_${arch}"
export PATH="$sandbox/bin:$HOME/.local/bin:$PATH"
unset THINKTHINKING_INSTALL_DIR THINKTHINKING_VERSION
mkdir -p "$sandbox/bin" "$HOME/.thinkthinking"
printf 'unchanged\n' > "$HOME/.thinkthinking/config.yaml"
binary="$HOME/.local/bin/thinkthinking"

cat > "$sandbox/bin/uname" <<'MOCK'
#!/usr/bin/env bash
case "$1" in
  -s) printf '%s\n' "$MOCK_OS" ;;
  -m) printf '%s\n' "$MOCK_ARCH" ;;
  *) exit 1 ;;
esac
MOCK
cat > "$sandbox/bin/curl" <<'MOCK'
#!/usr/bin/env bash
set -euo pipefail
base=https://github.com/thinkthinking/cli/releases
while [[ $# -gt 1 ]]; do
  case "$1" in
    -o) dest=$2; shift 2 ;;
    --connect-timeout|--max-time|--retry|-w) shift 2 ;;
    -fsSL|--head) shift ;;
    *) exit 2 ;;
  esac
done
case "$1" in
  "$base/latest") printf '%s/tag/v%s' "$base" "${LATEST:-1.0.1}" ;;
  "$base/download/"*) cp -- "$FIXTURES/${1#"$base/download/"}" "$dest" ;;
  *) exit 22 ;;
esac
MOCK
chmod +x "$sandbox/bin/curl" "$sandbox/bin/uname"

fixture() {
  local version=$1 mode=${2:-good} release archive status=0
  release="$FIXTURES/v$version"
  archive="thinkthinking_${version}_${platform}.tar.gz"
  mkdir -p "$release"
  if [[ "$mode" == broken ]]; then status=1; fi
  printf '#!/usr/bin/env bash\n[[ "$1" == --version ]] || exit 2\nprintf "%%s\\n" "%s"\nexit %s\n' \
    "$version" "$status" > "$release/thinkthinking"
  tar -czf "$release/$archive" -C "$release" thinkthinking
  (
    cd -- "$release"
    if command -v sha256sum >/dev/null 2>&1; then sha256sum "$archive"; else shasum -a 256 "$archive"; fi
  ) > "$release/checksums.txt"
  if [[ "$mode" == corrupt ]]; then printf 'extra bytes\n' >> "$release/$archive"; fi
}

invoke() { bash -s -- "$@" < "$installer"; }
expect_failure() {
  local message=$1 result
  shift
  if result=$(invoke "$@" 2>&1); then
    printf 'Expected installer to fail: %s\n' "$message" >&2
    exit 1
  fi
  if [[ "$result" != *"$message"* ]]; then
    printf 'Expected %s, got:\n%s\n' "$message" "$result" >&2
    exit 1
  fi
}

fixture 1.0.0
fixture 1.0.1
fixture 1.0.2 corrupt
fixture 1.0.3 broken

# Use an explicit directory to isolate the missing-install test from /usr/local/bin.
THINKTHINKING_INSTALL_DIR="$sandbox/missing" expect_failure 'no installation found' --update
MOCK_OS=Windows expect_failure 'unsupported OS'
THINKTHINKING_VERSION=invalid expect_failure 'invalid release version'
THINKTHINKING_VERSION=v1.0.0 invoke
[[ $("$binary" --version) == 1.0.0 ]]
invoke --update
[[ $("$binary" --version) == 1.0.1 ]]
LATEST=1.0.2 expect_failure 'checksum mismatch' --update
LATEST=1.0.3 expect_failure 'failed its version check' --update
LATEST=1.0.4 expect_failure 'could not download checksums' --update
[[ $("$binary" --version) == 1.0.1 ]]
[[ $(cat "$HOME/.thinkthinking/config.yaml") == unchanged ]]
[[ -z $(find "$HOME/.local/bin" -name '.thinkthinking.*' -print) ]]

managed="$sandbox/package-managed"
mkdir "$managed"
ln -s "$binary" "$managed/thinkthinking"
THINKTHINKING_INSTALL_DIR="$managed" expect_failure 'is a symlink' --update
[[ -L "$managed/thinkthinking" ]]
[[ $("$binary" --version) == 1.0.1 ]]

custom="$sandbox/custom bin"
THINKTHINKING_INSTALL_DIR="$custom" THINKTHINKING_VERSION=1.0.0 invoke
THINKTHINKING_INSTALL_DIR="$custom" invoke --update
[[ $("$custom/thinkthinking" --version) == 1.0.1 ]]

printf 'Installer tests passed.\n'
