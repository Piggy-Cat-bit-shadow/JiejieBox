#!/usr/bin/env bash
# Proves the sing-ffi generator is a single declared pin, not a version literal copied across
# workflows.
#
# The direct predecessor of this check guarded gomobile versions. sing-ffi changes the shape of
# the pin: the generator is a Go 1.24 tool dependency in go.mod
# (`tool github.com/sagernet/sing-ffi/cmd/sing-ffi`), resolved by `go tool` from the same module
# graph as the kernel. The two things that can still drift are:
#
#   1. a workflow installing gomobile/gobind again (a second generator);
#   2. ffi.json losing the platforms/outputs the release contract consumes.
#
# Everything here is offline: it reads files and validates JSON.
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$repo_root"

fail=0
check() {
  local name="$1"; shift
  if "$@" >/dev/null 2>&1; then
    echo "  PASS: $name"
  else
    echo "  FAIL: $name" >&2
    fail=1
  fi
}

# 1. The tool directive exists and names sing-ffi; the module is required.
check "go.mod declares the sing-ffi tool directive" \
  grep -qE '^tool github\.com/sagernet/sing-ffi/cmd/sing-ffi$' go.mod
check "go.mod requires github.com/sagernet/sing-ffi" \
  grep -qE 'github\.com/sagernet/sing-ffi v' go.mod
check "go.mod no longer requires gomobile" \
  bash -c '! grep -qE "github\.com/sagernet/gomobile" go.mod'

# 2. No workflow installs gomobile or gobind, and no script references the old toolchain script.
if grep -rnE 'go install [^#]*github\.com/sagernet/gomobile|gomobile-toolchain\.sh|cmd/gobind' .github scripts/ci --include='*.yml' --include='*.yaml' --include='*.sh' --include='*.py' >/tmp/sing-ffi-gomobile-refs.txt 2>/dev/null; then
  if grep -vE 'test-sing-ffi-toolchain\.sh' /tmp/sing-ffi-gomobile-refs.txt | grep -q .; then
    echo "  FAIL: a workflow or CI script still installs gomobile/gobind:" >&2
    grep -vE 'test-sing-ffi-toolchain\.sh' /tmp/sing-ffi-gomobile-refs.txt | sed 's/^/    /' >&2
    fail=1
  else
    echo "  PASS: no workflow or CI script installs gomobile/gobind"
  fi
else
  echo "  PASS: no workflow or CI script installs gomobile/gobind"
fi

# 3. ffi.json is the project the adapter builds from.
python3 - <<'PY' || fail=1
import json, sys
config = json.load(open("experimental/libbox/ffi.json", encoding="utf-8"))
assert config.get("version") == 2, "ffi.json is not schema version 2"
assert config.get("name") == "Libbox", "ffi.json must name the module Libbox"
platforms = {p.get("id"): p for p in config.get("platforms", [])}
for pid, output in (("android-main", "${OUT}/libbox.aar"),
                    ("android-legacy", "${OUT}/libbox-legacy.aar"),
                    ("apple", "${OUT}/Libbox")):
    assert pid in platforms, "ffi.json is missing platform %s" % pid
    p = platforms[pid]
    assert p.get("output") == output, "%s output is %r, want %r" % (pid, p.get("output"), output)
    assert p.get("targets"), "%s declares no targets" % pid
android = platforms["android-main"]
assert android.get("java_package") == "io.nekohasekai.libbox", "Android java package drifted"
assert android.get("ndk_version") == "28.0.13004108", "ffi.json NDK pin drifted"
assert android.get("min_sdk") == 24 and platforms["android-legacy"].get("min_sdk") == 21, "min SDK drifted"
assert "with_low_memory" in android.get("tags_append", []), "Android main lost with_low_memory"
assert "with_naive_outbound" in platforms["android-legacy"].get("tags_remove", []), "legacy still links naive"
apple = platforms["apple"]
assert apple.get("targets") == ["ios/arm64", "macos/arm64"], "Apple targets drifted: %r" % (apple.get("targets"),)
tags = set(config.get("build", {}).get("tags", []))
for required in ("with_quic", "with_utls", "with_naive_outbound", "with_xhttp", "with_trusttunnel", "with_clash_api"):
    assert required in tags, "ffi.json build tags omit %s" % required
for removed in ("with_wireguard", "with_awg", "with_tailscale", "with_openvpn", "with_openconnect",
                "with_ikev2", "with_sstp", "with_usbip", "with_dhcp", "with_acme", "with_ccm", "with_ocm", "with_cloudflared"):
    assert removed not in tags, "ffi.json still carries removed Lite tag %s" % removed
assert not any(tag.startswith("ts_omit_") for tag in tags), "ffi.json still carries a removed Tailscale tag"
assert "with_gvisor" not in tags, "ffi.json re-enabled with_gvisor"
print("  PASS: ffi.json declares the fork's dual Android AARs and Apple SwiftPM package")
PY

# 4. The adapter is the one caller of `go tool sing-ffi build` in the product scripts.
if grep -rn 'go tool sing-ffi build' scripts/ci/*.sh .github/workflows/*.yml 2>/dev/null \
    | grep -vE 'test-sing-ffi-toolchain\.sh|check-libbox-abi\.sh' \
    | grep -vE ':[0-9]+:[[:space:]]*#' | grep -q .; then
  echo "  FAIL: a shell script or workflow invokes sing-ffi directly instead of cmd/internal/build_libbox" >&2
  grep -rn 'go tool sing-ffi build' scripts/ci/*.sh .github/workflows/*.yml 2>/dev/null \
    | grep -vE 'test-sing-ffi-toolchain\.sh|check-libbox-abi\.sh' \
    | grep -vE ':[0-9]+:[[:space:]]*#' | sed 's/^/    /' >&2
  fail=1
else
  echo "  PASS: product workflows reach sing-ffi through cmd/internal/build_libbox"
fi

if [ "$fail" -eq 0 ]; then
  echo "test-sing-ffi-toolchain: PASS"
fi
exit "$fail"
