#!/usr/bin/env bash
# Installs the exact Kotlin compiler the sing-ffi Android build uses.
#
# sing-ffi invokes `kotlinc` from PATH to compile the generated Kotlin binding
# into the AAR's classes.jar. The compiler version is therefore a build input of
# every AAR byte, exactly as the NDK and JDK are, and is pinned here with the
# publisher's SHA-256 rather than floated.
#
# Usage:
#   android-toolchain.sh version
#   android-toolchain.sh install [dir]
#
# `install` downloads the official Kotlin compiler zip, refuses it unless its
# SHA-256 matches, unpacks it to <dir> (default: $RUNNER_TOOL_CACHE/kotlin or
# $HOME/.local/share/kotlin) and appends <dir>/kotlinc/bin to $GITHUB_PATH when
# running in GitHub Actions. It then runs the installed compiler and refuses a
# version that is not the pinned one.
set -euo pipefail

KOTLIN_VERSION="2.4.10"
KOTLIN_SHA256="473dd66c7a3ef4b182065b3da670466c1bf2773a9dbb0ed8b33a39fe9d4f876d"
KOTLIN_ARCHIVE="kotlin-compiler-${KOTLIN_VERSION}.zip"
KOTLIN_URL="https://github.com/JetBrains/kotlin/releases/download/v${KOTLIN_VERSION}/${KOTLIN_ARCHIVE}"

fail() { echo "android-toolchain: $*" >&2; exit 1; }

action="${1:-}"
case "$action" in
  version)
    printf '%s\n' "$KOTLIN_VERSION"
    exit 0
    ;;
  install)
    destination="${2:-${RUNNER_TOOL_CACHE:-$HOME/.local/share}/kotlin-${KOTLIN_VERSION}}"
    ;;
  ""|-h|--help)
    sed -n '2,18p' "$0" | sed 's/^# \{0,1\}//'
    exit 0
    ;;
  *)
    fail "unknown action '$action' (expected version or install)"
    ;;
esac

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

curl -fsSL "$KOTLIN_URL" -o "$work/$KOTLIN_ARCHIVE" \
  || fail "could not download $KOTLIN_URL"
actual="$(sha256sum "$work/$KOTLIN_ARCHIVE" | awk '{print $1}')"
if [ "$actual" != "$KOTLIN_SHA256" ]; then
  fail "SHA-256 mismatch for $KOTLIN_ARCHIVE: got $actual, want $KOTLIN_SHA256"
fi

rm -rf "$destination"
mkdir -p "$(dirname "$destination")"
unzip -q "$work/$KOTLIN_ARCHIVE" -d "$work/unpack" || fail "could not unpack $KOTLIN_ARCHIVE"
mv "$work/unpack/kotlinc" "$destination"
[ -x "$destination/bin/kotlinc" ] || fail "the Kotlin archive did not contain bin/kotlinc"

reported="$("$destination/bin/kotlinc" -version 2>&1 | head -1 || true)"
case "$reported" in
  *"kotlinc-jvm ${KOTLIN_VERSION}"*) ;;
  *) fail "installed kotlinc reports '$reported', expected kotlinc-jvm ${KOTLIN_VERSION}" ;;
esac

if [ -n "${GITHUB_PATH:-}" ]; then
  echo "$destination/bin" >> "$GITHUB_PATH"
fi
echo "kotlin: $reported ($destination)"
echo "PASS: Kotlin $KOTLIN_VERSION installed with the pinned SHA-256"
