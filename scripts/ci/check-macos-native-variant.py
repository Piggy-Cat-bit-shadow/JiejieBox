#!/usr/bin/env python3
"""Asserts that the macOS products are the variants they claim to be.

Usage:
    check-macos-native-variant.py --variant native --apple-source <dir> \
        [--app <SFM.app>] [--service-dir <dir>] [--repo-root <dir>]
    check-macos-native-variant.py --variant ne --apple-source <dir> \
        [--repo-root <dir>]

# Why this exists

The Release DMG and the TestFlight app are built from the same Apple tree. The
failure this guards is not "the build failed"; it is "the build succeeded and
shipped the other product". That is exactly what an earlier acceptance round
found: the canonical DMG contained the NE app with the NE entry active.

So the identity is asserted twice, from opposite directions:

  native  the SFM.System target compiles JIEJIE_NATIVE_TUN, the built
          Info.plist carries the native marker, the bundle id ends in
          `.native`, and the DMG's Service/ payload can locate its own
          supervisor and core. `ExtensionProfile.load()` must return the
          native profile BEFORE any NETunnelProviderManager query.

  ne      the SFM target selected by build-macos-testflight.sh still declares
          its own identity, does not compile the native flag, and its plist
          carries none of the native keys. This is the "NE/TF line is
          untouched" half, checked on the same source the native build uses.

# Fail closed

Every check is a positive statement. A missing file, a missing setting or a
value read from the wrong target is a failure, never a skip: a checker that
silently skips is how the wrong product shipped.
"""

from __future__ import annotations

import argparse
import plistlib
import re
import subprocess
import sys
from pathlib import Path

NATIVE_KEYS = {
    "JiejieReleaseVariant": "native-tun",
    "JiejieNativeTunService": True,
    "JiejieUpdateChannel": "native-release",
    "JiejieNativeServiceLabel": "io.jiejie.tun-service",
    "JiejieNativeServiceDirectory": "/Library/Application Support/JiejieBox",
    "JiejieNativeServiceInstaller": "Service/install-native-service.sh",
}

SERVICE_FILES = (
    "jiejie-tun-service",
    "sing-box",
    "install-native-service.sh",
    "install-tun-service.sh",
    "uninstall-tun-service.sh",
)

CONFIG_NAMES = {"Debug", "Release"}


class Failure(Exception):
    pass


def fail(message: str) -> None:
    raise Failure(message)


def config_ids_for_target(src: str, target: str) -> list[str]:
    m = re.search(
        r'Build configuration list for PBXNativeTarget "' + re.escape(target) + r'" \*/ = \{(.*?)\n\t\t\};',
        src,
        re.S,
    )
    if not m:
        fail(f"no build configuration list for target {target!r}")
    array = re.search(r"buildConfigurations = \((.*?)\);", m.group(1), re.S)
    if not array:
        fail(f"the {target} configuration list has no buildConfigurations array")
    ids: list[str] = []
    for cid in re.findall(r"([0-9A-Fa-f]{24}) /\*", array.group(1)):
        if cid not in ids:
            ids.append(cid)
    if not ids:
        fail(f"the {target} configuration list yielded no configuration ids")
    return ids


def block_span(src: str, cid: str) -> tuple[str, str] | None:
    header = re.compile(rf"{re.escape(cid)} /\* (\w+) \*/ = \{{\s*isa = XCBuildConfiguration;")
    m = header.search(src)
    if not m:
        return None
    end_marker = src.find("\n\t\t};", m.end())
    if end_marker < 0:
        return None
    return m.group(1), src[m.start(): end_marker + len("\n\t\t};")]


def setting(block: str, key: str) -> str | None:
    m = re.search(rf"^\s*{re.escape(key)} = (.*);$", block, re.M)
    if not m:
        return None
    value = m.group(1).strip()
    if len(value) >= 2 and value.startswith('"') and value.endswith('"'):
        value = value[1:-1]
    return value


def target_settings(src: str, target: str) -> dict[str, dict[str, str | None]]:
    out: dict[str, dict[str, str | None]] = {}
    for cid in config_ids_for_target(src, target):
        found = block_span(src, cid)
        if found is None:
            fail(f"target {target} references configuration {cid} with no matching block")
        name, block = found
        out[name] = {
            "PRODUCT_BUNDLE_IDENTIFIER": setting(block, "PRODUCT_BUNDLE_IDENTIFIER"),
            "PRODUCT_NAME": setting(block, "PRODUCT_NAME"),
            "INFOPLIST_KEY_CFBundleDisplayName": setting(block, "INFOPLIST_KEY_CFBundleDisplayName"),
            "SWIFT_ACTIVE_COMPILATION_CONDITIONS": setting(block, "SWIFT_ACTIVE_COMPILATION_CONDITIONS"),
        }
    if set(out) != CONFIG_NAMES:
        fail(f"target {target} has configurations {sorted(out)}, expected {sorted(CONFIG_NAMES)}")
    return out


def load_plist(path: Path) -> dict:
    try:
        with path.open("rb") as handle:
            return plistlib.load(handle)
    except FileNotFoundError:
        fail(f"{path} is missing")
    except Exception as exc:  # noqa: BLE001 - a malformed plist is a failure, not a crash
        fail(f"{path} could not be read as a plist: {exc}")


def check_native_source(apple: Path, repo: Path) -> list[str]:
    notes: list[str] = []
    scheme_path = apple / "sing-box.xcodeproj/xcshareddata/xcschemes/SFM.Native.xcscheme"
    if not scheme_path.is_file():
        fail(f"{scheme_path} is missing; the Release builder has no native scheme to select")
    scheme = scheme_path.read_text(encoding="utf-8")
    for needle in ('BuildableName = "SFM.app"', 'BlueprintName = "SFM.System"', "3AEECC032A6DF9CA006A0E0C"):
        if needle not in scheme:
            fail(f"{scheme_path.name} does not contain {needle!r}")
    notes.append("scheme SFM.Native builds SFM.app from target SFM.System")

    src = (apple / "sing-box.xcodeproj/project.pbxproj").read_text(encoding="utf-8")
    native = target_settings(src, "SFM.System")
    for name, values in sorted(native.items()):
        if values["PRODUCT_BUNDLE_IDENTIFIER"] != "$(BASE_PACKAGE_IDENTIFIER).native":
            fail(f"SFM.System {name} bundle id is {values['PRODUCT_BUNDLE_IDENTIFIER']!r}, expected $(BASE_PACKAGE_IDENTIFIER).native")
        if values["INFOPLIST_KEY_CFBundleDisplayName"] != "JiejieBox Native":
            fail(f"SFM.System {name} display name is {values['INFOPLIST_KEY_CFBundleDisplayName']!r}, expected 'JiejieBox Native'")
        conditions = values["SWIFT_ACTIVE_COMPILATION_CONDITIONS"] or ""
        if "JIEJIE_NATIVE_TUN" not in conditions.split():
            fail(f"SFM.System {name} does not compile JIEJIE_NATIVE_TUN (conditions {conditions!r})")
    notes.append("SFM.System compiles JIEJIE_NATIVE_TUN in Debug and Release")

    native_plist_path = apple / "SFM.System/Info.plist"
    native_plist = load_plist(native_plist_path)
    for key, want in NATIVE_KEYS.items():
        if native_plist.get(key) != want:
            fail(f"{native_plist_path} {key} is {native_plist.get(key)!r}, expected {want!r}")
    notes.append("SFM.System/Info.plist carries the native marker, service label and update channel")

    ne = target_settings(src, "SFM")
    for name, values in sorted(ne.items()):
        conditions = values["SWIFT_ACTIVE_COMPILATION_CONDITIONS"] or ""
        if "JIEJIE_NATIVE_TUN" in conditions.split():
            fail(f"SFM {name} compiles JIEJIE_NATIVE_TUN; the NE/TestFlight target must not select the native backend")
        if values["PRODUCT_BUNDLE_IDENTIFIER"] != "$(BASE_PACKAGE_IDENTIFIER)":
            fail(f"SFM {name} bundle id is {values['PRODUCT_BUNDLE_IDENTIFIER']!r}, expected $(BASE_PACKAGE_IDENTIFIER)")
    ne_plist_path = apple / "SFM/Info.plist"
    ne_plist = load_plist(ne_plist_path)
    for key in NATIVE_KEYS:
        if key in ne_plist:
            fail(f"{ne_plist_path} carries native key {key!r}; the NE product must not claim the native identity")
    notes.append("SFM/TestFlight target has no native flag, marker or service identity")

    profile = (apple / "Library/Network/ExtensionProfile.swift").read_text(encoding="utf-8")
    if 'JiejieReleaseVariant' not in profile or '"native-tun"' not in profile:
        fail("ExtensionProfile does not read the native release marker from the app bundle")
    load_at = profile.find("public static func load() async throws -> ExtensionProfile?")
    if load_at < 0:
        fail("ExtensionProfile.load() was not found")
    native_branch = profile.find("if NativeTunService.isNativeReleaseVariant", load_at)
    native_return = profile.find("return ExtensionProfile(nativeService: NativeTunService())", native_branch)
    ne_query = profile.find("NETunnelProviderManager.loadAllFromPreferences()", load_at)
    if native_branch < 0 or native_return < 0:
        fail("ExtensionProfile.load() has no isNativeReleaseVariant branch returning the native profile")
    if ne_query >= 0 and not (load_at < native_branch < native_return < ne_query):
        fail("ExtensionProfile.load() reaches NETunnelProviderManager before the native return")
    install_at = profile.find("public static func install() async throws")
    install_branch = profile.find("if NativeTunService.isNativeReleaseVariant", install_at)
    if install_at < 0 or install_branch < 0:
        fail("ExtensionProfile.install() does not refuse the NE install path in the native variant")
    notes.append("ExtensionProfile.load() returns native from the build marker before any NE manager query; install() is refused")

    delegate = (apple / "SFM.System/StandaloneApplicationDelegate.swift").read_text(encoding="utf-8")
    guard = delegate.find("#if JIEJIE_NATIVE_TUN")
    other = delegate.find("#else", guard)
    if guard < 0 or other < 0:
        fail("StandaloneApplicationDelegate has no JIEJIE_NATIVE_TUN branch")
    if "Variant.useSystemExtension = true" in delegate[guard:other]:
        fail("the native branch still puts the app on the System Extension path")
    if "setupSystemExtension" in delegate[guard:other]:
        fail("the native branch still installs a System Extension")
    notes.append("the native app delegate does not enter the System Extension path")

    dmg_builder = (repo / "scripts/ci/build-macos-dmg.sh").read_text(encoding="utf-8")
    if 'JIEJIE_MACOS_VARIANT' not in dmg_builder or 'SFM.Native' not in dmg_builder:
        fail("scripts/ci/build-macos-dmg.sh does not select SFM.Native through JIEJIE_MACOS_VARIANT")
    notes.append("build-macos-dmg.sh selects the native scheme by an explicit variant input")

    tf_builder = (repo / "scripts/ci/build-macos-testflight.sh").read_text(encoding="utf-8")
    if 'scheme="SFM"' not in tf_builder:
        fail("scripts/ci/build-macos-testflight.sh no longer builds SFM")
    notes.append("build-macos-testflight.sh still builds SFM (NE)")
    return notes


def check_native_app(
    app: Path,
    service: Path,
    expected_bundle: str,
    expected_base: str,
    require_arm64: bool,
    skip_runtime: bool,
) -> list[str]:
    notes: list[str] = []
    plist_path = app / "Contents/Info.plist"
    info = load_plist(plist_path)
    if info.get("CFBundleIdentifier") != expected_bundle:
        fail(f"{plist_path} CFBundleIdentifier is {info.get('CFBundleIdentifier')!r}, expected {expected_bundle!r}")
    if info.get("BasePackageIdentifier") != expected_base:
        fail(f"{plist_path} BasePackageIdentifier is {info.get('BasePackageIdentifier')!r}, expected {expected_base!r}")
    for key, want in NATIVE_KEYS.items():
        if info.get(key) != want:
            fail(f"{plist_path} {key} is {info.get(key)!r}, expected {want!r}")
    if info.get("CFBundleDisplayName") != "JiejieBox Native":
        fail(f"{plist_path} CFBundleDisplayName is {info.get('CFBundleDisplayName')!r}, expected 'JiejieBox Native'")
    notes.append(f"app identity: {expected_bundle} ({expected_base}), native marker and display name present")

    if not service.is_dir():
        fail(f"{service} is missing from the DMG; the app has no installable service payload")
    for name in SERVICE_FILES:
        path = service / name
        if not path.is_file():
            fail(f"{path} is missing from the service payload")
        if sys.platform != "win32" and not (path.stat().st_mode & 0o111):
            fail(f"{path} is not executable")
    for name in ("jiejie-tun-service", "sing-box"):
        if require_arm64 and not skip_runtime and sys.platform == "darwin":
            out = subprocess.run(["file", str(service / name)], capture_output=True, text=True, check=False)
            if "arm64" not in out.stdout:
                fail(f"{service / name} is not an arm64 Mach-O ({out.stdout.strip() or out.stderr.strip()})")
    notes.append("service payload contains the supervisor, core and installer scripts")

    # The installer must resolve the binaries from ITS OWN directory, not from the
    # developer checkout. This is the packaging failure the DMG exists to prevent.
    if not skip_runtime and sys.platform != "win32":
        installer = service / "install-native-service.sh"
        out = subprocess.run(
            ["bash", str(installer), "--print-paths"],
            capture_output=True,
            text=True,
            check=False,
        )
        if out.returncode != 0:
            fail(f"{installer} --print-paths failed: {out.stderr.strip() or out.stdout.strip()}")
        resolved = {}
        for line in out.stdout.splitlines():
            if "=" in line:
                key, value = line.split("=", 1)
                resolved[key.strip()] = value.strip()
        for key in ("binary", "supervisor", "installer"):
            value = resolved.get(key)
            if not value:
                fail(f"{installer} --print-paths did not report {key}")
            if Path(value).resolve() != (service / Path(value).name).resolve():
                fail(f"{installer} {key} resolved outside the package: {value}")
        notes.append("the packaged installer resolves the supervisor, core and helper beside itself")
    return notes


def check_ne_source(apple: Path, repo: Path) -> list[str]:
    notes: list[str] = []
    scheme_path = apple / "sing-box.xcodeproj/xcshareddata/xcschemes/SFM.xcscheme"
    scheme = scheme_path.read_text(encoding="utf-8")
    if 'BuildableName = "JiejieBox.app"' not in scheme:
        fail("SFM.xcscheme no longer builds JiejieBox.app")
    src = (apple / "sing-box.xcodeproj/project.pbxproj").read_text(encoding="utf-8")
    ne = target_settings(src, "SFM")
    for name, values in sorted(ne.items()):
        conditions = values["SWIFT_ACTIVE_COMPILATION_CONDITIONS"] or ""
        if "JIEJIE_NATIVE_TUN" in conditions.split():
            fail(f"SFM {name} compiles JIEJIE_NATIVE_TUN")
        if values["PRODUCT_BUNDLE_IDENTIFIER"] != "$(BASE_PACKAGE_IDENTIFIER)":
            fail(f"SFM {name} bundle id is {values['PRODUCT_BUNDLE_IDENTIFIER']!r}")
        if values["PRODUCT_NAME"] != "JiejieBox":
            fail(f"SFM {name} PRODUCT_NAME is {values['PRODUCT_NAME']!r}, expected JiejieBox")
    info = load_plist(apple / "SFM/Info.plist")
    for key in NATIVE_KEYS:
        if key in info:
            fail(f"SFM/Info.plist carries native key {key!r}")
    profile = (apple / "Library/Network/ExtensionProfile.swift").read_text(encoding="utf-8")
    if "NETunnelProviderManager.loadAllFromPreferences()" not in profile:
        fail("ExtensionProfile has no NE manager query; the NE path was removed")
    tf_builder = (repo / "scripts/ci/build-macos-testflight.sh").read_text(encoding="utf-8")
    if 'scheme="SFM"' not in tf_builder:
        fail("build-macos-testflight.sh no longer builds SFM")
    notes.append("SFM scheme, bundle id, product name and plist are the NE identity; no native flag is compiled")
    notes.append("build-macos-testflight.sh still selects SFM")
    return notes


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--variant", choices=("native", "ne"), required=True)
    parser.add_argument("--apple-source", required=True, type=Path)
    parser.add_argument("--repo-root", type=Path, default=None)
    parser.add_argument("--app", type=Path, default=None)
    parser.add_argument("--service-dir", type=Path, default=None)
    parser.add_argument("--expected-bundle", default="io.nekohasekai.sfamt.native")
    parser.add_argument("--expected-base", default="io.nekohasekai.sfamt")
    parser.add_argument("--source-only", action="store_true", help="check the Apple source identity without a built app")
    parser.add_argument("--require-arm64", action="store_true", help="require the payload binaries to be arm64 Mach-O (set by the DMG verifier)")
    parser.add_argument("--skip-runtime", action="store_true", help="do not execute the packaged installer (used by the fixture self-test)")
    args = parser.parse_args()

    apple = args.apple_source.resolve()
    if not apple.is_dir():
        print(f"FAIL: Apple source {apple} is not a directory", file=sys.stderr)
        return 1
    repo = (args.repo_root or Path(__file__).resolve().parents[2]).resolve()

    try:
        if args.variant == "native":
            notes = check_native_source(apple, repo)
            if not args.source_only:
                if args.app is None or args.service_dir is None:
                    fail("--app and --service-dir are required when checking the native product (or pass --source-only)")
                notes += check_native_app(
                    args.app.resolve(),
                    args.service_dir.resolve(),
                    args.expected_bundle,
                    args.expected_base,
                    args.require_arm64,
                    args.skip_runtime,
                )
            print("PASS: native macOS release variant")
        else:
            notes = check_ne_source(apple, repo)
            print("PASS: NE/TestFlight macOS variant")
        for note in notes:
            print(f"  - {note}")
    except Failure as exc:
        print(f"FAIL: {exc}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
