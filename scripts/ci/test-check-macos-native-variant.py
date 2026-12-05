#!/usr/bin/env python3
"""Red/green tests for check-macos-native-variant.py.

The checker is the only thing standing between "the build succeeded" and "the
DMG is the native product", so its own failure modes are exercised with
synthetic trees: one correct native source/app, then each identity or packaging
fact removed in turn. A checker that only ever sees the green case is not a
checker.
"""

from __future__ import annotations

import plistlib
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

CHECKER = Path(__file__).resolve().with_name("check-macos-native-variant.py")

NATIVE_KEYS = {
    "JiejieReleaseVariant": "native-tun",
    "JiejieNativeTunService": True,
    "JiejieUpdateChannel": "native-release",
    "JiejieNativeServiceLabel": "io.jiejie.tun-service",
    "JiejieNativeServiceDirectory": "/Library/Application Support/JiejieBox",
    "JiejieNativeServiceInstaller": "Service/install-native-service.sh",
}

PBX = """// !$*UTF8*$!
{
	objects = {
/* Begin XCConfigurationList section */
		AAAAAAAAAAAAAAAA000001 /* Build configuration list for PBXNativeTarget "SFM.System" */ = {
			isa = XCConfigurationList;
			buildConfigurations = (
				111111111111111111111111 /* Debug */,
				222222222222222222222222 /* Release */,
			);
		};
		BBBBBBBBBBBBBBBB000001 /* Build configuration list for PBXNativeTarget "SFM" */ = {
			isa = XCConfigurationList;
			buildConfigurations = (
				333333333333333333333333 /* Debug */,
				444444444444444444444444 /* Release */,
			);
		};
/* End XCConfigurationList section */

/* Begin XCBuildConfiguration section */
		111111111111111111111111 /* Debug */ = {
			isa = XCBuildConfiguration;
			buildSettings = {
				INFOPLIST_FILE = SFM.System/Info.plist;
				INFOPLIST_KEY_CFBundleDisplayName = "JiejieBox Native";
				PRODUCT_BUNDLE_IDENTIFIER = "$(BASE_PACKAGE_IDENTIFIER).native";
				PRODUCT_NAME = SFM;
				SWIFT_ACTIVE_COMPILATION_CONDITIONS = "DEBUG JIEJIE_NATIVE_TUN";
			};
			name = Debug;
		};
		222222222222222222222222 /* Release */ = {
			isa = XCBuildConfiguration;
			buildSettings = {
				INFOPLIST_FILE = SFM.System/Info.plist;
				INFOPLIST_KEY_CFBundleDisplayName = "JiejieBox Native";
				PRODUCT_BUNDLE_IDENTIFIER = "$(BASE_PACKAGE_IDENTIFIER).native";
				PRODUCT_NAME = SFM;
				SWIFT_ACTIVE_COMPILATION_CONDITIONS = JIEJIE_NATIVE_TUN;
			};
			name = Release;
		};
		333333333333333333333333 /* Debug */ = {
			isa = XCBuildConfiguration;
			buildSettings = {
				INFOPLIST_FILE = SFM/Info.plist;
				INFOPLIST_KEY_CFBundleDisplayName = "JiejieBox";
				PRODUCT_BUNDLE_IDENTIFIER = "$(BASE_PACKAGE_IDENTIFIER)";
				PRODUCT_NAME = "JiejieBox";
			};
			name = Debug;
		};
		444444444444444444444444 /* Release */ = {
			isa = XCBuildConfiguration;
			buildSettings = {
				INFOPLIST_FILE = SFM/Info.plist;
				INFOPLIST_KEY_CFBundleDisplayName = "JiejieBox";
				PRODUCT_BUNDLE_IDENTIFIER = "$(BASE_PACKAGE_IDENTIFIER)";
				PRODUCT_NAME = "JiejieBox";
			};
			name = Release;
		};
/* End XCBuildConfiguration section */
	};
}
"""

SCHEME_NATIVE = """<?xml version="1.0" encoding="UTF-8"?>
<Scheme>
   <BuildActionEntries>
      <BuildActionEntry>
         <BuildableReference
            BuildableIdentifier = "primary"
            BlueprintIdentifier = "3AEECC032A6DF9CA006A0E0C"
            BuildableName = "SFM.app"
            BlueprintName = "SFM.System"
            ReferencedContainer = "container:sing-box.xcodeproj">
         </BuildableReference>
      </BuildActionEntry>
   </BuildActionEntries>
</Scheme>
"""

SCHEME_NE = """<?xml version="1.0" encoding="UTF-8"?>
<Scheme>
   <BuildableReference
      BuildableIdentifier = "primary"
      BuildableName = "JiejieBox.app"
      BlueprintName = "SFM"
      ReferencedContainer = "container:sing-box.xcodeproj">
   </BuildableReference>
</Scheme>
"""

PROFILE = """import Foundation

public class ExtensionProfile {
    public static func load() async throws -> ExtensionProfile? {
        #if os(macOS)
            if NativeTunService.isNativeReleaseVariant {
                return ExtensionProfile(nativeService: NativeTunService())
            }
            if NativeTunService.isEnabled, NativeTunService.isInstalled {
                return ExtensionProfile(nativeService: NativeTunService())
            }
        #endif
        let managers = try await NETunnelProviderManager.loadAllFromPreferences()
        return nil
    }

    public static func install() async throws {
        #if os(macOS)
            if NativeTunService.isNativeReleaseVariant {
                throw NativeTunServiceError.notInstalled
            }
        #endif
        let manager = NETunnelProviderManager()
    }

    public static var isNativeReleaseVariant: Bool {
        Bundle.main.object(forInfoDictionaryKey: "JiejieReleaseVariant") as? String == "native-tun"
    }
}
"""

PROFILE_WRONG_ORDER = PROFILE.replace(
    """            if NativeTunService.isNativeReleaseVariant {
                return ExtensionProfile(nativeService: NativeTunService())
            }""",
    """            if NativeTunService.isNativeReleaseVariant {
                let managers = try await NETunnelProviderManager.loadAllFromPreferences()
                return ExtensionProfile(nativeService: NativeTunService())
            }""",
)

DELEGATE = """import AppKit

class StandaloneApplicationDelegate {
    func applicationWillFinishLaunching(_: Notification) {
        #if JIEJIE_NATIVE_TUN
            // native: no System Extension
        #else
            Variant.useSystemExtension = true
            setupSystemExtension()
        #endif
    }
}
"""


def write_plist(path: Path, data: dict) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    with path.open("wb") as handle:
        plistlib.dump(data, handle)


def make_tree(base: Path) -> tuple[Path, Path]:
    repo = base / "repo"
    apple = base / "apple"
    (repo / "scripts/ci").mkdir(parents=True)
    (repo / "scripts/ci/build-macos-dmg.sh").write_text(
        "variant=\"${JIEJIE_MACOS_VARIANT:-native}\"\nscheme=\"${JIEJIE_MACOS_SCHEME:-SFM.Native}\"\n",
        encoding="utf-8",
    )
    (repo / "scripts/ci/build-macos-testflight.sh").write_text('scheme="SFM"\n', encoding="utf-8")

    (apple / "sing-box.xcodeproj/xcshareddata/xcschemes").mkdir(parents=True)
    (apple / "sing-box.xcodeproj/xcshareddata/xcschemes/SFM.Native.xcscheme").write_text(SCHEME_NATIVE, encoding="utf-8")
    (apple / "sing-box.xcodeproj/xcshareddata/xcschemes/SFM.xcscheme").write_text(SCHEME_NE, encoding="utf-8")
    (apple / "sing-box.xcodeproj/project.pbxproj").write_text(PBX, encoding="utf-8")
    native = {"BasePackageIdentifier": "$(BASE_PACKAGE_IDENTIFIER)", "AppGroupIdentifier": "$(APP_GROUP_IDENTIFIER)"}
    native.update(NATIVE_KEYS)
    write_plist(apple / "SFM.System/Info.plist", native)
    write_plist(apple / "SFM/Info.plist", {"BasePackageIdentifier": "$(BASE_PACKAGE_IDENTIFIER)"})
    (apple / "Library/Network").mkdir(parents=True)
    (apple / "Library/Network/ExtensionProfile.swift").write_text(PROFILE, encoding="utf-8")
    (apple / "SFM.System").mkdir(parents=True, exist_ok=True)
    (apple / "SFM.System/StandaloneApplicationDelegate.swift").write_text(DELEGATE, encoding="utf-8")
    return repo, apple


def make_app(base: Path) -> tuple[Path, Path]:
    app = base / "SFM.app"
    info = {
        "CFBundleIdentifier": "io.nekohasekai.sfamt.native",
        "BasePackageIdentifier": "io.nekohasekai.sfamt",
        "CFBundleDisplayName": "JiejieBox Native",
    }
    info.update(NATIVE_KEYS)
    write_plist(app / "Contents/Info.plist", info)
    service = base / "Service"
    service.mkdir(parents=True)
    for name in ("jiejie-tun-service", "sing-box", "install-native-service.sh", "install-tun-service.sh", "uninstall-tun-service.sh"):
        path = service / name
        path.write_text("#!/bin/sh\n", encoding="utf-8")
        path.chmod(0o755)
    return app, service


def run(apple: Path, repo: Path, app: Path | None = None, service: Path | None = None, variant: str = "native") -> subprocess.CompletedProcess:
    cmd = [sys.executable, str(CHECKER), "--variant", variant, "--apple-source", str(apple), "--repo-root", str(repo)]
    if app is not None:
        cmd += ["--app", str(app)]
    if service is not None:
        cmd += ["--service-dir", str(service)]
    cmd += ["--skip-runtime"]
    return subprocess.run(cmd, capture_output=True, text=True, check=False)


def main() -> int:
    failures = 0
    with tempfile.TemporaryDirectory() as temp:
        base = Path(temp)
        repo, apple = make_tree(base)
        app, service = make_app(base)

        def green(label: str, result: subprocess.CompletedProcess) -> None:
            nonlocal failures
            if result.returncode != 0:
                failures += 1
                print(f"FAIL [green] {label}: {result.stdout}{result.stderr}", file=sys.stderr)
            else:
                print(f"PASS [green] {label}")

        def red(label: str, result: subprocess.CompletedProcess, needle: str) -> None:
            nonlocal failures
            if result.returncode == 0:
                failures += 1
                print(f"FAIL [red] {label}: checker accepted the broken tree", file=sys.stderr)
            elif needle not in (result.stdout + result.stderr):
                failures += 1
                print(f"FAIL [red] {label}: expected {needle!r} in the failure, got: {result.stdout}{result.stderr}", file=sys.stderr)
            else:
                print(f"PASS [red] {label}")

        green("native source + package", run(apple, repo, app, service))
        green("NE source", run(apple, repo, variant="ne"))

        # 1. wrong app identity
        saved = (app / "Contents/Info.plist").read_bytes()
        write_plist(app / "Contents/Info.plist", {**plistlib.loads(saved), "CFBundleIdentifier": "io.nekohasekai.sfamt"})
        red("NE bundle id in the native DMG", run(apple, repo, app, service), "CFBundleIdentifier")
        (app / "Contents/Info.plist").write_bytes(saved)

        # 2. missing marker
        write_plist(app / "Contents/Info.plist", {k: v for k, v in plistlib.loads(saved).items() if k != "JiejieReleaseVariant"})
        red("missing native marker", run(apple, repo, app, service), "JiejieReleaseVariant")
        (app / "Contents/Info.plist").write_bytes(saved)

        # 3. missing service payload
        hidden = base / "Service.hidden"
        shutil.move(service, hidden)
        red("DMG without the service payload", run(apple, repo, app, base / "Service"), "service payload")
        shutil.move(hidden, service)

        # 4. native target loses the compiler flag
        pbx_path = apple / "sing-box.xcodeproj/project.pbxproj"
        pbx = pbx_path.read_text(encoding="utf-8")
        pbx_path.write_text(pbx.replace('SWIFT_ACTIVE_COMPILATION_CONDITIONS = "DEBUG JIEJIE_NATIVE_TUN";', ""), encoding="utf-8")
        red("native target without the compiler flag", run(apple, repo, app, service), "JIEJIE_NATIVE_TUN")
        pbx_path.write_text(pbx, encoding="utf-8")

        # 5. NE target accidentally gets the native flag
        pbx2 = pbx.replace('PRODUCT_NAME = "JiejieBox";', 'PRODUCT_NAME = "JiejieBox";\n\t\t\t\tSWIFT_ACTIVE_COMPILATION_CONDITIONS = JIEJIE_NATIVE_TUN;')
        pbx_path.write_text(pbx2, encoding="utf-8")
        red("NE target compiled with the native flag", run(apple, repo, variant="ne"), "JIEJIE_NATIVE_TUN")
        pbx_path.write_text(pbx, encoding="utf-8")

        # 6. load() queries NE before returning native
        profile = apple / "Library/Network/ExtensionProfile.swift"
        profile.write_text(PROFILE_WRONG_ORDER, encoding="utf-8")
        red("NE manager query before the native return", run(apple, repo, app, service), "NETunnelProviderManager")
        profile.write_text(PROFILE, encoding="utf-8")

        # 7. NE plist claims a native key
        write_plist(apple / "SFM/Info.plist", {"BasePackageIdentifier": "$(BASE_PACKAGE_IDENTIFIER)", "JiejieNativeTunService": True})
        red("NE plist with a native key", run(apple, repo, variant="ne"), "native key")
        write_plist(apple / "SFM/Info.plist", {"BasePackageIdentifier": "$(BASE_PACKAGE_IDENTIFIER)"})

        # 8. builder stops selecting the native scheme
        builder = repo / "scripts/ci/build-macos-dmg.sh"
        builder.write_text('variant="native"\n', encoding="utf-8")
        red("DMG builder without the native selection", run(apple, repo, app, service), "SFM.Native")
        builder.write_text('variant="${JIEJIE_MACOS_VARIANT:-native}"\nscheme="${JIEJIE_MACOS_SCHEME:-SFM.Native}"\n', encoding="utf-8")

        green("restored tree", run(apple, repo, app, service))

    if failures:
        print(f"FAIL: {failures} checker test(s) failed", file=sys.stderr)
        return 1
    print("PASS: check-macos-native-variant.py rejects every mutated identity and packaging boundary")
    return 0


if __name__ == "__main__":
    sys.exit(main())
