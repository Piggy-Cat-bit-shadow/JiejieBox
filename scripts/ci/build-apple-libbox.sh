#!/usr/bin/env bash
# Builds the sing-ffi SwiftPM package Libbox from THIS repository and installs it into an Apple
# client checkout under Frameworks/Libbox.
#
# Usage:
#   build-apple-libbox.sh [ios|macos|both]            build, then install into APPLE_CLIENT_DIR
#   build-apple-libbox.sh install [dir] [src]         install an existing Libbox package
#
# Every target is arm64-only: `experimental/libbox/ffi.json` declares exactly ios/arm64 and
# macos/arm64 for the Apple platform, which is what every product stage ships and what
# cmd/internal/build_libbox accepts. There is no fat-slice variant.
#
# APPLE_CLIENT_DIR selects the checkout to install into (default: clients/apple).
# For `install`, `dir` defaults to APPLE_CLIENT_DIR and `src` to _libbox_build/Libbox -
# pass a source when the package came from an artifact install, which unpacks it into a
# client checkout rather than to the repository root.
#
# # One SwiftPM package, two clients
#
# iOS and macOS are built from the SAME Apple source - the parent's clients/apple
# gitlink - in two separate working trees, and they link the SAME Libbox: it is compiled
# once from this repository's commit and the identical framework is installed into each
# tree. `install` exists so the release pipeline can build once and place that one build
# in both places, rather than compiling a second copy that would differ by nothing except
# the compiler's mood.
#
# # Why this exists instead of `make lib_apple`
#
# sing-ffi configures the Apple platform with exactly ios/arm64 and macos/arm64 in
# experimental/libbox/ffi.json. That is the fork's delivery matrix: no simulator amd64
# slice (the pinned cronet-go ships no ios_amd64_simulator library) and no tvOS.
#
# This script asks for those slices, verifies the runtime overlay and capability tags,
# and installs the resulting SwiftPM package into clients/apple/Frameworks/Libbox, which
# is the local Swift package reference the Apple client project links.
#
# The package is built from this working tree's experimental/libbox, so the apps
# link this fork at the current commit. Nothing is downloaded from an upstream
# release.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$root"

which="${1:-both}"
client="${APPLE_CLIENT_DIR:-clients/apple}"

# install_into places the SwiftPM package Libbox into a client checkout at Frameworks/Libbox,
# replacing whatever was there. A stale package left behind by an earlier build would make the
# two platforms link different cores while both believed they installed the same artifact, so
# the destination is removed rather than merged.
#
# The SOURCE is a parameter because there are two ways the package reaches this point:
#
#   * a local build leaves it where `build_libbox` writes it, `_libbox_build/Libbox` (the
#     default below), and
#   * an artifact install (the publish path, APPLE_USE_PREBUILT_LIBBOX=1) unpacks it straight
#     into the iOS client checkout, so that caller names the source explicitly.
install_into() {
  local dest_client="$1" source="${2:-_libbox_build/Libbox}"
  [ -d "$dest_client" ] || {
    echo "FAIL: $dest_client is missing; check the Apple client source out first." >&2
    exit 1
  }
  [ -f "$source/Package.swift" ] || {
    echo "FAIL: no SwiftPM Libbox package at $source (Package.swift is missing)." >&2
    echo "      Build one (build-apple-libbox.sh both) or install a verified artifact first." >&2
    exit 1
  }
  [ -d "$source/CLibbox.xcframework" ] || {
    echo "FAIL: $source has no CLibbox.xcframework." >&2
    exit 1
  }
  [ -d "$source/Sources/Libbox" ] || {
    echo "FAIL: $source has no Sources/Libbox." >&2
    exit 1
  }
  rm -rf "$dest_client/Frameworks/Libbox"
  mkdir -p "$dest_client/Frameworks"
  if command -v ditto >/dev/null 2>&1; then
    ditto "$source" "$dest_client/Frameworks/Libbox"
  else
    # The local install path is also exercised by the macOS-independent test suite; ditto is a
    # macOS tool, so fall back to a recursive copy rather than failing with "command not found".
    cp -R "$source" "$dest_client/Frameworks/Libbox"
  fi

  echo "installed: $dest_client/Frameworks/Libbox  (from $source)"
  python3 - "$dest_client/Frameworks/Libbox/CLibbox.xcframework/Info.plist" <<'PY'
import plistlib, sys
with open(sys.argv[1], 'rb') as fh:
    plist = plistlib.load(fh)
for lib in sorted(plist['AvailableLibraries'], key=lambda x: x['LibraryIdentifier']):
    print(f"  {lib['LibraryIdentifier']:32} {lib['SupportedArchitectures']}")
PY
}

if [ "$which" = "install" ]; then
  install_into "${2:-$client}" "${3:-}"
  echo "build-apple-libbox: PASS"
  exit 0
fi

case "$which" in
  ios)   targets="ios/arm64" ;;
  macos) targets="macos/arm64" ;;
  # Pinned per platform: ffi.json declares ios/arm64 and macos/arm64, and every Apple build stage
  # pins ARCHS=arm64. The macos x86_64 slice is not delivered by this fork.
  both)      targets="ios/arm64,macos/arm64" ;;
  *) echo "build-apple-libbox.sh: unknown target '$which' (ios|macos|both|install)" >&2; exit 2 ;;
esac

if [ ! -d "$client" ]; then
  echo "FAIL: $client is missing; check the Apple client source out first." >&2
  exit 1
fi

echo "building the Libbox SwiftPM package for: $targets"
echo "source commit: $(git rev-parse HEAD)"

# The tag set is the PRODUCT capability set, and it is resolved by the same function the build uses.
# This gate exists because a missing tag is silent: the framework builds, links and launches, and a
# trusttunnel or AWG configuration is rejected only on the device. The CLI profiles naming the tags
# is not enough - the mobile builder composes mobilebuildtags, which is a different source of truth
# (that is exactly how the Apple TestFlight artifact shipped without TrustTunnel).
resolved_tags="$(go run ./cmd/internal/build_libbox -print-resolved-tags apple)"
for required_tag in with_quic with_utls with_naive_outbound with_xhttp with_trusttunnel with_clash_api badlinkname tfogo_checklinkname0 grpcnotrace http2legacy; do
  case ",$resolved_tags," in
    *",$required_tag,"*)
      ;;
    *)
      echo "FAIL: the Apple libbox tag set does not include $required_tag." >&2
      echo "      resolved: $resolved_tags" >&2
      echo "      A configuration that needs it would be rejected by the shipped framework." >&2
      exit 1
      ;;
  esac
done
for retired_tag in with_wireguard with_awg with_tailscale with_openvpn with_openconnect with_ikev2 with_sstp with_usbip with_dhcp with_acme with_ccm with_ocm with_cloudflared ts_omit_logtail ts_omit_ssh ts_omit_drive ts_omit_taildrop ts_omit_webclient ts_omit_doctor ts_omit_capture ts_omit_kube ts_omit_aws ts_omit_synology ts_omit_bird; do
  case ",$resolved_tags," in
    *",$retired_tag,"*)
      echo "FAIL: the Apple libbox tag set carries removed Lite tag $retired_tag." >&2
      echo "      resolved: $resolved_tags" >&2
      exit 1
      ;;
  esac
done
echo "  capability tags: retained Lite whitelist present (including with_trusttunnel and with_quic)"

# The Go runtime overlay is part of the product build, not a hidden experiment: the iOS-family
# slices must compile it. Asserted against the builder's OWN resolution - the same function the
# build calls - rather than against a mode written here, for the reason the tag gate above exists:
# a second list is a second source of truth and the first thing it does is drift.
#
# A target with no iOS-family platform (a macOS-only framework) resolves to base by design and is
# not an error: that build keeps the toolchain's runtime on purpose.
#
# # The one way to build a BASE iOS framework, and why it is an environment variable
#
# The A/B comparison the evidence tables are made of needs an iOS framework with NO overlay, built
# by THIS script so that everything else (tags, toolchain, output paths, install step) is identical
# to the product build. Without a hatch the only way to get one is to edit this file, which is
# exactly the kind of local edit that gets committed by accident.
#
# So the refusal stays, and the escape is explicit, loud, and per-invocation:
#
#   LIBBOX_OVERLAY_ALLOW_BASE=1 JJ_RUNTIME_OVERLAY=base ./scripts/ci/build-apple-libbox.sh ios
#
# Nothing in CI sets it, so a product build cannot reach base by inheriting an environment.
resolved_overlay="$(go run ./cmd/internal/build_libbox -print-runtime-overlay "$targets")"
case ",$targets," in
  *,ios*)
    case "$resolved_overlay" in
      base)
        if [ "${LIBBOX_OVERLAY_ALLOW_BASE:-0}" = "1" ]; then
          echo "  WARNING: building a BASE iOS framework because LIBBOX_OVERLAY_ALLOW_BASE=1." >&2
          echo "           This artifact has the toolchain's runtime: it is an A/B baseline, not a product." >&2
        else
          echo "FAIL: the iOS Libbox would be built with mode base, so its Go runtime would be the" >&2
          echo "      unmodified one and none of the small-process work would ship." >&2
          echo "      resolved: $resolved_overlay for targets $targets" >&2
          echo "      For a local A/B baseline only: LIBBOX_OVERLAY_ALLOW_BASE=1 JJ_RUNTIME_OVERLAY=base $0 $which" >&2
          echo "      See docs/internal/ios-runtime-overlay.md before changing the default." >&2
          exit 1
        fi
        ;;
    esac
    ;;
esac
echo "  runtime overlay mode: $resolved_overlay"

# Where `build_libbox` leaves the SwiftPM package. It passes OUT=<module>/_libbox_build to
# sing-ffi, which writes ${OUT}/Libbox with Package.swift, Sources/Libbox and
# CLibbox.xcframework. Only the local build path uses this default; `install` still takes an
# explicit source because the publish path (APPLE_USE_PREBUILT_LIBBOX=1) unpacks an artifact.
package="_libbox_build/Libbox"

rm -rf "$package"

# Prefer the local module cache when it already holds everything.
#
# sing-ffi resolves the kernel module graph from this module; a flaky github.com turns a
# signing build into a network failure that looks like a toolchain problem. Every module
# this build needs is already in the local cache, so point the resolver at the cache first
# and fall back to the network only if a module really is missing.
cache_proxy="file://$(go env GOMODCACHE)/cache/download"
if [ -d "$(go env GOMODCACHE)/cache/download" ]; then
  echo "  module proxy: local cache first ($cache_proxy)"
  GOFLAGS="${GOFLAGS:-}" GOPROXY="$cache_proxy,https://proxy.golang.org,direct" \
    go run ./cmd/internal/build_libbox -target apple -platform "$targets"
else
  go run ./cmd/internal/build_libbox -target apple -platform "$targets"
fi

if [ ! -f "$package/Package.swift" ]; then
  echo "FAIL: the SwiftPM Libbox package was not produced at $package" >&2
  exit 1
fi
framework="$package/CLibbox.xcframework"
if [ ! -d "$framework" ]; then
  echo "FAIL: $framework was not produced" >&2
  exit 1
fi

# The slices the clients require must be present. Checked rather than assumed,
# because a silently missing slice shows up much later as a confusing link error.
for required in ios-arm64; do
  if [ ! -d "$framework/$required" ]; then
    echo "FAIL: the xcframework has no $required slice" >&2
    ls "$framework" >&2
    exit 1
  fi
done

if [ "$which" != "ios" ] && [ ! -d "$framework/macos-arm64_x86_64" ] && [ ! -d "$framework/macos-arm64" ]; then
  echo "FAIL: the xcframework has no macOS slice" >&2
  ls "$framework" >&2
  exit 1
fi

# Install into the client checkout, replacing whatever was there. This is the step that
# guarantees the app links OUR libbox rather than a stale or upstream one.
install_into "$client" "$package"
echo "build-apple-libbox: PASS"
