#!/usr/bin/env bash
# Builds, verifies and uploads a macOS TestFlight build.
#
# Usage: build-macos-testflight.sh [--archive-only]
#
# # Which macOS app this builds, and why it is not SFM.System
#
# The project has two macOS apps, and only one of them is an App Store product:
#
#   SFM         bundle id <base>          sandboxed, packet-tunnel-provider
#   SFM.System  bundle id <base>.native   certificate-free native-TUN release
#
# SFM is the sandboxed app whose bundle identifier is the SAME as the iOS app's,
# which is what allows both platforms to live in one App Store Connect record.
#
# SFM.System is no longer a Developer ID Network Extension product: the Release
# line repurposed that target as the native-TUN release variant (see
# scripts/ci/build-macos-dmg.sh and check-macos-native-variant.py). It is still
# not a TestFlight product - it has no App Store record and no NE path - so this
# builder remains on SFM, and the check below fails if SFM ever starts compiling
# the native flag.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$root"

archive_only=false
while [ $# -gt 0 ]; do
  case "$1" in
    --archive-only) archive_only=true; shift ;;
    *) echo "build-macos-testflight.sh: unknown argument: $1" >&2; exit 2 ;;
  esac
done

eval "$("$root/scripts/ci/apple-signing-config.sh")"

if [ "$APPLE_SIGNING_MODE" != "testflight" ]; then
  echo "build-macos-testflight.sh: APPLE_SIGNING_MODE must be 'testflight', got '$APPLE_SIGNING_MODE'" >&2
  exit 2
fi

client="${APPLE_CLIENT_DIR:-clients/apple}"
scheme="SFM"
work="build/apple-testflight-macos"
archive_path="$work/SFM.xcarchive"
mkdir -p "$work"

# The two macOS products share one source now. This asserts the NE/TestFlight half
# of that source is still the NE identity before the archive is built: if the SFM
# target ever compiled JIEJIE_NATIVE_TUN, the signed app would ship with the native
# entry and no Packet Tunnel, while still being uploaded to the NE App Store record.
python3 "$root/scripts/ci/check-macos-native-variant.py" --variant ne --apple-source "$client"

marketing_version="$(tr -d '[:space:]' < release/JIEJIE_VERSION)"
build_number="${APPLE_BUILD_NUMBER:-$(date -u +%Y%m%d%H%M)}"
git_sha="$(git rev-parse HEAD)"

# Same fail-closed receipt boundary as the iOS builder. `uploaded` is only written after
# xcodebuild's upload exit and the archive checks; an interruption leaves `uploading`.
tf_receipt_mark() {
  [ -n "${APPLE_TF_RECEIPT:-}" ] || return 0
  local state="$1"
  shift
  python3 "$root/scripts/ci/apple-tf-receipt.py" mark --receipt "$APPLE_TF_RECEIPT" \
    --platform macos --state "$state" --workflow-run "${GITHUB_RUN_ID:-}" \
    --attempt "${GITHUB_RUN_ATTEMPT:-}" "$@"
}
if [ "$archive_only" != "true" ]; then
  tf_receipt_mark not-uploaded
fi

echo "macOS TestFlight build"
echo "  marketing version: $marketing_version"
echo "  build number:      $build_number"
echo "  git sha:           $git_sha"
echo "  team:              $APPLE_TEAM_ID"
echo "  bundle id:         $APPLE_MACOS_APP_BUNDLE_ID (the App Store app, SFM)"

# The single-record model depends on this being true, so check it rather than
# assume it: the export step would otherwise create a second App Store record that
# cannot be undone after the first upload.
if [ "$APPLE_MACOS_APP_BUNDLE_ID" != "$APPLE_IOS_APP_BUNDLE_ID" ]; then
  echo "FAIL: the macOS App Store bundle id ($APPLE_MACOS_APP_BUNDLE_ID) differs from" >&2
  echo "      the iOS one ($APPLE_IOS_APP_BUNDLE_ID). They must match for a single" >&2
  echo "      App Store Connect record, and this cannot be changed after the first" >&2
  echo "      upload." >&2
  exit 1
fi

if [ ! -f "$client/Frameworks/Libbox/Package.swift" ] || [ ! -d "$client/Frameworks/Libbox/CLibbox.xcframework" ]; then
  echo "FAIL: $client/Frameworks/Libbox (the sing-ffi SwiftPM package) is missing or incomplete; build it first with" >&2
  echo "      ./scripts/ci/build-apple-libbox.sh both" >&2
  exit 1
fi

# The SFM target links a SwiftUI editor stack whose dependencies attach the
# SwiftLint build-tool plug-in; it cannot load sourcekitdInProc inside Xcode's
# plug-in sandbox and aborts the build. See build-macos-dmg.sh for the full
# explanation - the same removal applies here, and to the resolved checkouts in
# DerivedData only, never to the pinned submodule.
echo "resolving packages"
for attempt in 1 2 3; do
  if xcodebuild -resolvePackageDependencies \
      -project "$client/sing-box.xcodeproj" \
      -scheme "$scheme" \
      -derivedDataPath "$work/dd" >/dev/null 2>&1; then
    break
  fi
  echo "  resolve attempt $attempt failed (network); retrying"
  sleep 5
done

removed_plugins=0
while IFS= read -r pkg; do
  case "$(basename "$(dirname "$pkg")")" in
    SwiftLintPlugin) continue ;;
  esac
  if grep -q "SwiftLintPlugin" "$pkg"; then
    python3 "$root/scripts/ci/strip-swiftlint-plugin.py" "$pkg"
    removed_plugins=$((removed_plugins + 1))
    echo "  dropped SwiftLint plug-in from $(basename "$(dirname "$pkg")")"
  fi
done < <(find "$work/dd/SourcePackages/checkouts" -maxdepth 2 -name Package.swift 2>/dev/null | sort)
[ "$removed_plugins" -eq 0 ] && echo "  note: no SwiftLint plug-in attachment found"

# The archive must be SIGNED so that it carries entitlements: -exportArchive
# validates them from the archive and cannot supply ones that were never applied.
# See build-ios-testflight.sh for the full explanation and Apple's exact wording.
echo "archiving (Release, macOS, arm64; automatic signing, re-signed at export)"
# Only the archive is cleared. DerivedData is NOT, because the resolve step above
# populated it and stripped the SwiftLint plug-in from its checkouts; deleting it
# here would restore the plug-in and the build would abort loading sourcekitdInProc.
rm -rf "$archive_path"
xcodebuild archive \
  -project "$client/sing-box.xcodeproj" \
  -scheme "$scheme" \
  -configuration Release \
  -destination 'generic/platform=macOS' \
  -archivePath "$archive_path" \
  -derivedDataPath "$work/dd" \
  ARCHS=arm64 \
  ONLY_ACTIVE_ARCH=NO \
  BASE_PACKAGE_IDENTIFIER="$APPLE_BASE_BUNDLE_ID" \
  APP_GROUP_IDENTIFIER="$APPLE_APP_GROUP_ID" \
  MARKETING_VERSION="$marketing_version" \
  CURRENT_PROJECT_VERSION="$build_number" \
  DEVELOPMENT_TEAM="$APPLE_TEAM_ID" \
  CODE_SIGN_STYLE=Automatic \
  -allowProvisioningUpdates \
  -skipPackagePluginValidation \
  -skipMacroValidation \
  2>&1 | tail -120

if [ ! -d "$archive_path" ]; then
  echo "FAIL: no archive was produced at $archive_path" >&2
  exit 1
fi

app="$(find "$archive_path/Products/Applications" -maxdepth 1 -name '*.app' -type d | head -1)"
if [ -z "$app" ] || [ ! -d "$app" ]; then
  echo "FAIL: the archive contains no application bundle" >&2
  find "$archive_path/Products" -maxdepth 3 -type d 2>/dev/null | head -10 >&2
  exit 1
fi
echo "archived app: $app"

built_version="$(/usr/libexec/PlistBuddy -c 'Print :CFBundleShortVersionString' "$app/Contents/Info.plist" 2>/dev/null || echo '?')"
built_build="$(/usr/libexec/PlistBuddy -c 'Print :CFBundleVersion' "$app/Contents/Info.plist" 2>/dev/null || echo '?')"
built_bundle="$(/usr/libexec/PlistBuddy -c 'Print :CFBundleIdentifier' "$app/Contents/Info.plist" 2>/dev/null || echo '?')"
built_display="$(/usr/libexec/PlistBuddy -c 'Print :CFBundleDisplayName' "$app/Contents/Info.plist" 2>/dev/null || echo '?')"
echo "  CFBundleShortVersionString: $built_version"
echo "  CFBundleVersion:           $built_build"
echo "  CFBundleIdentifier:        $built_bundle"
echo "  CFBundleDisplayName:       $built_display"

# --- expected product name ----------------------------------------------------
# The name the user sees. Read from the branding overlay rather than repeated here, so
# the name the overlay writes, the name scripts/ci/check-macos-app-name.sh requires and
# the name this build asserts are one value. A mismatch between those is exactly how the
# macOS TestFlight app shipped as sing-box in the first place.
#
# The bundle is JiejieBox.app as well: the pinned SFM project declares
# PRODUCT_NAME = JiejieBox, and check-macos-app-name.sh reads both expected names from the
# overlay - the display name it writes and the product name it verifies - so the archive's
# directory name is checked against the project rather than repeated here.
#
# The pattern is anchored at column 0, NOT `^\s*`: the overlay's docstring quotes the
# Apple repo's own `BRAND_DISPLAY_NAME = "Jiejiebox"` line as background, indented, and a
# leading-\s* match would find that quote first and require the wrong spelling.
macos_brand="$(
  python3 - "$root/scripts/ci/apply-apple-macos-branding-overlay.py" <<'PY'
import re, sys
src = open(sys.argv[1], encoding="utf-8").read()
m = re.search(r'^BRAND_DISPLAY_NAME = "([^"]+)"', src, re.M)
if not m:
    sys.exit("the macOS branding overlay declares no BRAND_DISPLAY_NAME")
print(m.group(1))
PY
)"
if [ -z "$macos_brand" ]; then
  echo "FAIL: could not resolve the expected macOS display name from the branding overlay." >&2
  exit 1
fi

# --- pre-upload gate ----------------------------------------------------------
# The same standard as iOS: nothing reaches Apple unless it is provably ours and
# structurally what an App Store build must be.
echo "pre-upload gate"
gate_failed=0
gate() {
  local name="$1"; shift
  if "$@" >/dev/null 2>&1; then echo "  PASS: $name"; else echo "  FAIL: $name" >&2; gate_failed=1; fi
}

gate "bundle id is ours (not upstream)" bash -c "case '$built_bundle' in io.nekohasekai.*) exit 1;; *) exit 0;; esac"
gate "bundle id matches the iOS app id" test "$built_bundle" = "$APPLE_IOS_APP_BUNDLE_ID"
gate "team id is not upstream" test "$APPLE_TEAM_ID" != "P8XK3KHB48"
gate "build number is set" test "$built_build" != "?" -a -n "$built_build"
gate "App version matches the release" test "$built_version" = "$marketing_version"
gate "App build number matches this publish" test "$built_build" = "$build_number"
# The name the user sees, as its own script so the check can be run against a fixture
# bundle without archiving anything. It is a hard gate: an app uploaded as sing-box.app
# installs under the official client's name and cannot be corrected without another build.
#
# The gate asserts the display name, the bundle directory and CFBundleName against the
# values the branding overlay declares, so the label names the product rather than a
# display/identity split that no longer exists for the bundle.
# See scripts/ci/check-macos-app-name.sh for what it asserts and why.
gate "the archived app is JiejieBox.app and shows $macos_brand" \
  "$root/scripts/ci/check-macos-app-name.sh" "$app" "$macos_brand"
# The archive must be signed: entitlements exist only on a signed bundle, and Apple
# validates them from the archive rather than from the export.
gate "the archive is signed" codesign --verify --strict "$app"
gate "the archive carries the network extension entitlement" \
  bash -c "codesign -d --entitlements :- '$app' 2>/dev/null | grep -q com.apple.developer.networking.networkextension"

# Mac App Store distribution requires the sandbox. Without it the app cannot be
# submitted at all, and a build that gets this far would fail later at Apple.
main_ent="$(codesign -d --entitlements :- "$app" 2>/dev/null || true)"
if [ -z "$main_ent" ] && [ -f "$client/SFM/SFM.entitlements" ]; then
  main_ent="$(cat "$client/SFM/SFM.entitlements")"
fi
gate "app is sandboxed" bash -c "printf '%s' '$main_ent' | grep -q com.apple.security.app-sandbox"
gate "no System Extension install entitlement (not an App Store capability)" \
  bash -c "! printf '%s' '$main_ent' | grep -q com.apple.developer.system-extension.install"
gate "Packet Tunnel entitlement present" \
  bash -c "printf '%s' '$main_ent' | grep -q packet-tunnel-provider"
gate "App Group present" bash -c "printf '%s' '$main_ent' | grep -q application-groups"
gate "no multicast entitlement" \
  bash -c "! printf '%s' '$main_ent' | grep -q com.apple.developer.networking.multicast"

# A privileged helper cannot be installed by a sandboxed App Store app, so its
# presence would mean the wrong target was archived.
gate "no privileged helper embedded" bash -c "! test -d '$app/Contents/Library/LaunchDaemons'"
gate "no System Extension embedded" bash -c "! test -d '$app/Contents/Library/SystemExtensions'"

[ "$gate_failed" -eq 0 ] || {
  echo "FAIL: the pre-upload gate did not pass; refusing to upload." >&2
  exit 1
}

python3 scripts/ci/apple-release.py archive-version \
  --app "$app" --version "$marketing_version" --build-number "$build_number"

echo "archive: $archive_path"

if [ "$archive_only" = "true" ]; then
  echo "build-macos-testflight: ARCHIVE ONLY (not uploaded)"
  exit 0
fi

if [ -n "${APPLE_RELEASE_CONTEXT:-}" ]; then
  python3 scripts/ci/apple-release.py upload-gate \
    --context "$APPLE_RELEASE_CONTEXT" --platform macos
fi

# --- export options -----------------------------------------------------------
export_dir="$work/export"
export_plist="$work/ExportOptions.plist"
mkdir -p "$export_dir"

# "app-store-connect" is the current name; "app-store" is deprecated and warns.
# Detecting support by grepping `xcodebuild -help` does NOT work - that text does not
# list method names - which is how the deprecated value kept being selected.
method="app-store-connect"
echo "export method: $method"

cat > "$export_plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>method</key>
	<string>$method</string>
	<key>destination</key>
	<string>upload</string>
	<key>teamID</key>
	<string>$APPLE_TEAM_ID</string>
	<key>signingStyle</key>
	<string>automatic</string>
	<key>uploadSymbols</key>
	<true/>
	<key>manageAppVersionAndBuildNumber</key>
	<false/>
</dict>
</plist>
PLIST

echo "exporting and uploading to App Store Connect"
tf_receipt_mark uploading
set +e
xcodebuild -exportArchive \
  -archivePath "$archive_path" \
  -exportPath "$export_dir" \
  -exportOptionsPlist "$export_plist" \
  -allowProvisioningUpdates \
  2>&1 | tail -40
export_status=${PIPESTATUS[0]}
set -e

# --- verify what was uploaded ------------------------------------------------
#
# A macOS App Store export uploads a .pkg and leaves the export directory empty, so
# there is no local artifact to inspect afterwards. What CAN be verified is the
# archive the upload was built from, and the fact that Apple accepted it.
#
# Note the archive is DEVELOPMENT-signed on purpose: that is what carries the
# entitlements Apple validates, and the distribution re-signing happens inside the
# export. Asserting a distribution authority or a device-free profile against the
# archive would therefore fail on a build that uploaded successfully - which is
# exactly what an earlier version of this check did.
if [ "$export_status" -eq 0 ]; then
  vfail=0
  vgate() {
    local name="$1"; shift
    if "$@" >/dev/null 2>&1; then echo "  PASS: $name"; else echo "  FAIL: $name" >&2; vfail=1; fi
  }
  profile="$app/Contents/embedded.provisionprofile"
  vgate "the uploaded archive is signed" codesign --verify --strict "$app"
  vgate "the signature belongs to our team" \
    bash -c "codesign -dvvv '$app' 2>&1 | grep -q 'TeamIdentifier=$APPLE_TEAM_ID'"
  vgate "it embeds a provisioning profile" test -f "$profile"
  vgate "the profile authorises this app id" \
    bash -c "security cms -D -i '$profile' 2>/dev/null | grep -q '$APPLE_MACOS_APP_BUNDLE_ID'"
  vgate "no upstream team anywhere in the signature" \
    bash -c "! codesign -dvvv '$app' 2>&1 | grep -q P8XK3KHB48"
  # The entitlements Apple validated. These must be present on the archive; they are
  # what a missing-entitlement rejection is about.
  vgate "carries the network extension entitlement" \
    bash -c "codesign -d --entitlements :- '$app' 2>/dev/null | grep -q com.apple.developer.networking.networkextension"
  vgate "carries the App Group" \
    bash -c "codesign -d --entitlements :- '$app' 2>/dev/null | grep -q com.apple.security.application-groups"
  vgate "is sandboxed" \
    bash -c "codesign -d --entitlements :- '$app' 2>/dev/null | grep -q com.apple.security.app-sandbox"
  vgate "has no multicast entitlement" \
    bash -c "! codesign -d --entitlements :- '$app' 2>/dev/null | grep -q com.apple.developer.networking.multicast"
  [ "$vfail" -eq 0 ] || { echo "FAIL: the uploaded build is not what it should be" >&2; exit 1; }
fi

echo
if [ "$export_status" -eq 0 ]; then
  tf_receipt_mark uploaded --bundle-id "$built_bundle" --exit-code 0 \
    --uploaded-at "$(date -u +%Y-%m-%dT%H:%M:%SZ)"
  echo "TESTFLIGHT UPLOAD: PASS (macOS)"
  echo "  bundle id:     $built_bundle"
  echo "  version:       $built_version"
  echo "  build number:  $built_build"
  echo "  archive:       $archive_path"
  echo "  git sha:       $git_sha"
  echo "  uploaded at:   $(date -u +%Y-%m-%dT%H:%M:%SZ)"
else
  tf_receipt_mark upload-uncertain --bundle-id "$built_bundle" --exit-code "$export_status"
  echo "TESTFLIGHT UPLOAD: FAIL (macOS, export/upload exited $export_status)" >&2
  echo "  The archive is valid and verified; only the upload failed." >&2
  echo "  If the error was 'App record ... not found on App Store Connect', the app" >&2
  echo "  does not exist there yet. Create it once, then re-run:" >&2
  echo "    App Store Connect > My Apps > + > New App > macOS" >&2
  echo "    Bundle ID: $APPLE_MACOS_APP_BUNDLE_ID (the SAME id as the iOS app," >&2
  echo "    which is what makes both platforms one record)" >&2
  echo "  Otherwise check, in order: Xcode is signed in (Settings > Accounts); an" >&2
  echo "  agreement or tax form needs the Account Holder to accept it." >&2
  exit 1
fi
