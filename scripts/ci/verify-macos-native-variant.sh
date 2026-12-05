#!/usr/bin/env bash
# Verifies that a built macOS DMG is the native-TUN release product.
#
# Usage: verify-macos-native-variant.sh <dmg> [apple-client-dir]
#
# Mounts the image and asserts, from the PRODUCT rather than from the build log:
#
#   1. the app's Info.plist carries the native marker, the native bundle id,
#      the native update channel and the JiejieBox Native display name;
#   2. Service/ contains the supervisor, the core and the administrator scripts,
#      and the packaged installer resolves those files from inside the image;
#   3. the same Apple source still declares the SFM/TestFlight identity and does
#      not compile the native flag (so the NE line was not quietly changed).
#
# This runs on the macOS build host. It is deliberately separate from
# build-macos-dmg.sh so the same assertions can be re-run on a downloaded asset.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$root"

dmg="${1:?usage: verify-macos-native-variant.sh <dmg> [apple-client-dir]}"
client="${2:-${APPLE_CLIENT_DIR:-build/apple-client-macos}}"

[ -f "$dmg" ] || { echo "FAIL: $dmg does not exist" >&2; exit 1; }
[ -d "$client" ] || { echo "FAIL: Apple client source $client is missing" >&2; exit 1; }

work="$(mktemp -d)"
mount_point="$work/mnt"
mkdir -p "$mount_point"
cleanup() {
  hdiutil detach "$mount_point" >/dev/null 2>&1 || true
  rm -rf "$work"
}
trap cleanup EXIT

echo "== mounting $dmg =="
hdiutil verify "$dmg" >/dev/null
hdiutil attach "$dmg" -mountpoint "$mount_point" -nobrowse -readonly >/dev/null

apps="$(find "$mount_point" -maxdepth 1 -name '*.app' -type d | sort)"
count="$(printf '%s\n' "$apps" | grep -c . || true)"
if [ "$count" -ne 1 ]; then
  echo "FAIL: the image holds $count application bundle(s) at its root, expected exactly 1" >&2
  printf '%s\n' "$apps" >&2
  exit 1
fi
app="$apps"
echo "app: $(basename "$app")"

python3 "$root/scripts/ci/check-macos-native-variant.py" \
  --variant native \
  --apple-source "$client" \
  --app "$app" \
  --service-dir "$mount_point/Service" \
  --require-arm64 \
  --expected-bundle "${JIEJIE_NATIVE_EXPECTED_BUNDLE_ID:-io.nekohasekai.sfamt.native}" \
  --expected-base "${JIEJIE_NATIVE_BASE_BUNDLE_ID:-io.nekohasekai.sfamt}"

echo
echo "== checking the NE/TestFlight source identity =="
python3 "$root/scripts/ci/check-macos-native-variant.py" \
  --variant ne \
  --apple-source "$client"

echo
echo "PASS: $dmg is the native-TUN release variant and the NE source is untouched"
