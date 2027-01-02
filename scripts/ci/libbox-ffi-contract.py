#!/usr/bin/env python3
"""Validate the sing-ffi project contract for libbox.

This is the replacement for the retired `libbox-abi-contract.tsv` / StringBox probe. The binding
generator is now `go tool sing-ffi build` driven by experimental/libbox/ffi.json, so the contract
worth pinning is:

  * the project file declares the fork's two Android AARs and its Apple SwiftPM package;
  * `sing-ffi build --dry-run` resolves those declarations to the product targets and tags.

Usage:
    libbox-ffi-contract.py config <ffi.json>
    libbox-ffi-contract.py dry-run <platform-id> <dry-run.json>

Both commands exit non-zero with a FAIL line on a contract violation. They read files only and
need no network.
"""
from __future__ import annotations

import json
import sys

REQUIRED_TOOLCHAIN_TAGS = ("with_quic", "with_utls", "with_naive_outbound", "with_xhttp", "with_trusttunnel", "with_clash_api")
REQUIRED_BASE_TAGS = ("badlinkname", "tfogo_checklinkname0", "grpcnotrace", "http2legacy")
REMOVED_FEATURE_TAGS = (
    "with_wireguard", "with_awg", "with_tailscale", "with_openvpn", "with_openconnect",
    "with_ikev2", "with_sstp", "with_usbip", "with_dhcp", "with_acme", "with_ccm", "with_ocm",
    "with_cloudflared",
)


def lite_policy_error(tags, context, allow_naive=True):
    """Return a Lite-policy violation for a resolved tag list, or None."""
    for tag in REQUIRED_TOOLCHAIN_TAGS:
        if tag == "with_naive_outbound" and not allow_naive:
            continue
        if tag not in tags:
            return "%s omits retained Lite tag %s" % (context, tag)
    for tag in REQUIRED_BASE_TAGS:
        if tag not in tags:
            return "%s omits retained Lite tag %s" % (context, tag)
    for tag in REMOVED_FEATURE_TAGS:
        if tag in tags:
            return "%s unexpectedly carries removed Lite tag %s" % (context, tag)
    for tag in tags:
        if tag.startswith("ts_omit_"):
            return "%s unexpectedly carries removed Tailscale tag %s" % (context, tag)
    return None


def fail(message: str) -> int:
    print("FAIL: " + message, file=sys.stderr)
    return 1


def check_config(path: str) -> int:
    try:
        config = json.load(open(path, encoding="utf-8"))
    except (OSError, ValueError) as exc:
        return fail("cannot read %s: %s" % (path, exc))
    if config.get("version") != 2:
        return fail("%s: version must be 2, got %r" % (path, config.get("version")))
    if config.get("name") != "Libbox":
        return fail("%s: name must be Libbox, got %r" % (path, config.get("name")))
    if config.get("package") != ".":
        return fail("%s: package must be the libbox directory, got %r" % (path, config.get("package")))
    exclude = set(config.get("exclude") or [])
    for required_exclude in ("OOMRecorderOptions", "PowerReportOptions"):
        if required_exclude not in exclude:
            return fail("%s: exclude must keep %s (unsupported value-type option structs)" % (path, required_exclude))

    tags = list(config.get("build", {}).get("tags") or [])
    for tag in REQUIRED_TOOLCHAIN_TAGS + REQUIRED_BASE_TAGS:
        if tag not in tags:
            return fail("%s: build.tags omits %s" % (path, tag))
    removed = [tag for tag in tags if tag in REMOVED_FEATURE_TAGS or tag.startswith("ts_omit_")]
    if removed:
        return fail("%s: build.tags carries removed Lite tags %s" % (path, removed))
    if "with_gvisor" in tags:
        return fail("%s: build.tags re-enables with_gvisor" % path)
    if "with_low_memory" in tags:
        return fail("%s: with_low_memory must be scoped per platform, not global" % path)
    ldflags = str(config.get("build", {}).get("ldflags") or "")
    for needed in ("constant.Version=${VERSION}", "constant.Commit=${COMMIT}", "-checklinkname=0"):
        if needed not in ldflags:
            return fail("%s: build.ldflags omits %s" % (path, needed))

    platforms = {p.get("id"): p for p in config.get("platforms") or []}
    expected = {
        "android-main": {"type": "android", "output": "${OUT}/libbox.aar", "min_sdk": 24},
        "android-legacy": {"type": "android", "output": "${OUT}/libbox-legacy.aar", "min_sdk": 21},
        "apple": {"type": "apple", "output": "${OUT}/Libbox"},
    }
    for platform_id, fields in expected.items():
        platform = platforms.get(platform_id)
        if platform is None:
            return fail("%s: missing platform %s" % (path, platform_id))
        for key, value in fields.items():
            if platform.get(key) != value:
                return fail("%s: %s.%s is %r, want %r" % (path, platform_id, key, platform.get(key), value))
    if "windows" in platforms:
        return fail("%s: Windows stays on the boxdd daemon and must not be a sing-ffi platform" % path)

    android = platforms["android-main"]
    legacy = platforms["android-legacy"]
    if android.get("java_package") != "io.nekohasekai.libbox" or legacy.get("java_package") != "io.nekohasekai.libbox":
        return fail("%s: Android java_package must stay io.nekohasekai.libbox" % path)
    if android.get("lib_name") != "box" or legacy.get("lib_name") != "box":
        return fail("%s: Android lib_name must stay box" % path)
    if android.get("ndk_version") != "28.0.13004108":
        return fail("%s: android-main ndk_version is %r, want 28.0.13004108" % (path, android.get("ndk_version")))
    if sorted(android.get("targets") or []) != sorted(["arm64", "amd64", "arm", "386"]):
        return fail("%s: android-main targets drifted: %r" % (path, android.get("targets")))
    if "with_low_memory" not in (android.get("tags_append") or []):
        return fail("%s: android-main lost with_low_memory" % path)
    if "with_low_memory" not in (legacy.get("tags_append") or []):
        return fail("%s: android-legacy lost with_low_memory" % path)
    if "with_naive_outbound" not in (legacy.get("tags_remove") or []):
        return fail("%s: android-legacy must remove with_naive_outbound" % path)
    for platform_id in ("android-main", "android-legacy"):
        if "runtime.godebugDefault=${GODEBUG}" not in str(platforms[platform_id].get("ldflags_append") or ""):
            return fail("%s: %s does not link the fork GODEBUG defaults" % (path, platform_id))

    apple = platforms["apple"]
    if apple.get("targets") != ["ios/arm64", "macos/arm64"]:
        return fail("%s: apple targets must be ios/arm64,macos/arm64, got %r" % (path, apple.get("targets")))
    if "runtime.godebugDefault=${APPLE_GODEBUG}" not in str(apple.get("ldflags_append") or ""):
        return fail("%s: apple does not link the Apple GODEBUG defaults" % path)
    print("PASS: %s declares the dual Android AARs and the Apple SwiftPM Libbox package" % path)
    return 0


def check_dry_run(platform_id: str, path: str) -> int:
    try:
        jobs = json.load(open(path, encoding="utf-8"))
    except (OSError, ValueError) as exc:
        return fail("cannot read dry-run output %s: %s" % (path, exc))
    if not isinstance(jobs, list) or not jobs:
        return fail("dry-run output for %s is not a non-empty job list" % platform_id)
    job = jobs[0]
    platform = job.get("platform") or {}
    if platform.get("id") != platform_id:
        return fail("dry-run resolved platform %r, expected %s" % (platform.get("id"), platform_id))
    builds = job.get("builds") or []
    if not builds:
        return fail("dry-run for %s resolved no builds" % platform_id)
    targets = [str((b.get("target") or "")) for b in builds]
    if platform_id == "android-main":
        if platform.get("output", "").rsplit("/", 1)[-1] != "libbox.aar":
            return fail("android-main output is %r, want libbox.aar" % platform.get("output"))
        if not any(t.startswith("android/arm64") for t in targets):
            return fail("android-main did not resolve android/arm64: %r" % targets)
        tags = builds[0].get("tags") or []
        for needed in ("with_naive_outbound", "with_low_memory"):
            if needed not in tags:
                return fail("android-main dry-run tags omit %s" % needed)
        violation = lite_policy_error(tags, "android-main dry-run")
        if violation:
            return fail(violation)
        if "with_gvisor" in tags:
            return fail("android-main dry-run tags carry with_gvisor")
        if "runtime.godebugDefault=" not in str(builds[0].get("ldflags") or ""):
            return fail("android-main dry-run ldflags omit runtime.godebugDefault")
    elif platform_id == "android-legacy":
        if platform.get("output", "").rsplit("/", 1)[-1] != "libbox-legacy.aar":
            return fail("android-legacy output is %r, want libbox-legacy.aar" % platform.get("output"))
        tags = builds[0].get("tags") or []
        if "with_naive_outbound" in tags:
            return fail("android-legacy dry-run tags still carry with_naive_outbound")
        if "with_low_memory" not in tags:
            return fail("android-legacy dry-run tags omit with_low_memory")
        violation = lite_policy_error(tags, "android-legacy dry-run", allow_naive=False)
        if violation:
            return fail(violation)
    elif platform_id == "apple":
        if platform.get("output", "").rsplit("/", 1)[-1] != "Libbox":
            return fail("apple output is %r, want the SwiftPM Libbox directory" % platform.get("output"))
        if sorted(targets) != sorted(["ios/arm64", "macos/arm64"]):
            return fail("apple dry-run targets are %r, want ios/arm64 and macos/arm64" % targets)
        by_target = {t: b for t, b in zip(targets, builds)}
        ios_tags = by_target.get("ios/arm64", {}).get("tags") or []
        macos_tags = by_target.get("macos/arm64", {}).get("tags") or []
        if "with_low_memory" not in ios_tags:
            return fail("apple iOS dry-run tags omit with_low_memory")
        if "with_low_memory" in macos_tags:
            return fail("apple macOS dry-run tags must not carry with_low_memory")
        for target, tags in (("ios/arm64", ios_tags), ("macos/arm64", macos_tags)):
            violation = lite_policy_error(tags, "apple %s dry-run" % target)
            if violation:
                return fail(violation)
        if "runtime.godebugDefault=" not in str(by_target.get("macos/arm64", {}).get("ldflags") or ""):
            return fail("apple dry-run ldflags omit runtime.godebugDefault")
    else:
        return fail("unsupported platform id %s" % platform_id)
    print("PASS: sing-ffi dry-run for %s resolves the expected targets and tags" % platform_id)
    return 0


def main() -> int:
    if len(sys.argv) == 3 and sys.argv[1] == "config":
        return check_config(sys.argv[2])
    if len(sys.argv) == 4 and sys.argv[1] == "dry-run":
        return check_dry_run(sys.argv[2], sys.argv[3])
    print(__doc__, file=sys.stderr)
    return 2


if __name__ == "__main__":
    raise SystemExit(main())
