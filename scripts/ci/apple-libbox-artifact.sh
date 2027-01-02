#!/usr/bin/env bash
# Packs and validates the sing-ffi SwiftPM Libbox package that CI hands to the Apple GUI builds and
# to the local TestFlight publish.
#
# # Why this exists
#
# Compiling Libbox is the most expensive step in the Apple pipeline, and it is determined entirely by
# the source commit - it needs no Apple secrets. Both GUI jobs previously compiled it themselves, so
# the same commit was compiled twice per CI run and a third time on the publishing Mac.
#
# The artifact is the unit that lets all three share one build, which only works if the artifact can
# be proven to belong to the commit being built. A bare directory cannot carry that proof, and
# artifact NAMES are chosen by whoever uploads them, so the name is a label and not evidence. This
# script therefore writes a manifest and treats it as authoritative, and it validates against the
# manifest rather than against any string a caller supplies.
#
# Usage:
#   apple-libbox-artifact.sh pack    <package-dir> <output-dir>
#   apple-libbox-artifact.sh validate <input-dir> --parent-sha <sha>
#   apple-libbox-artifact.sh install  <input-dir> <client-dir>
#
# # What the artifact is bound to, and what it is not
#
# The artifact is bound to ONE thing: the parent commit it was compiled from. Libbox is
# the sing-box core, and the core does not depend on which Apple UI branch a client was
# built from - so the artifact deliberately records no Apple client revision and none is
# validated against it.
#
# This matters because the two Apple products are built from two different Apple
# branches (iOS from hako-ui, macOS from the pinned dev commit), with two different
# SHAs. An earlier version of this script required the artifact's recorded Apple
# submodule to equal the building checkout's, which could only ever hold for one of the
# two platforms. Each platform's Apple revision is recorded in that platform's
# BUILD-INFO instead, where it is meaningful.
set -euo pipefail

source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"

action="${1:-}"
case "$action" in
  pack)     ;;
  validate) ;;
  install)  ;;
  ""|-h|--help)
    sed -n '2,18p' "$0" | sed 's/^# \{0,1\}//'
    exit 0
    ;;
  *)
    echo "apple-libbox-artifact.sh: unknown action '$action'" >&2
    exit 2
    ;;
esac

fail() {
  echo "FAIL: $*" >&2
  exit 1
}

# One-off v0.1.75 Lite build policy. This is intentionally temporary and is
# restored with the Full configuration after the release.
required_apple_lite_tags=(with_quic with_utls with_naive_outbound with_xhttp with_trusttunnel with_clash_api badlinkname tfogo_checklinkname0 grpcnotrace http2legacy)
retired_apple_lite_tags=(with_wireguard with_awg with_tailscale with_openvpn with_openconnect with_ikev2 with_sstp with_usbip with_dhcp with_acme with_ccm with_ocm with_cloudflared ts_omit_logtail ts_omit_ssh ts_omit_drive ts_omit_taildrop ts_omit_webclient ts_omit_doctor ts_omit_capture ts_omit_kube ts_omit_aws ts_omit_synology ts_omit_bird)

# --- pack --------------------------------------------------------------------
#
# The payload is the generated SwiftPM package directory `Libbox` (Package.swift, Sources/Libbox and
# CLibbox.xcframework), not a bare xcframework. This is a gzip tar archive on every runner.
# `ditto -c -k` creates a ZIP archive even when the
# destination is named `.tar.gz`; macOS accepts that archive through its permissive tar wrapper,
# while the Linux release gate correctly refuses it.  A release asset has to be readable by the
# release runner and by downstream consumers, so the filename and container format must agree.
pack() {
  local package="$1" output="$2"
  [ -d "$package" ] || fail "no Libbox package at $package"
  [ -f "$package/Package.swift" ] || fail "$package is not a SwiftPM package (no Package.swift)"
  [ -d "$package/Sources/Libbox" ] || fail "$package has no Sources/Libbox"
  local xcframework="$package/CLibbox.xcframework"
  [ -d "$xcframework" ] || fail "$package has no CLibbox.xcframework"
  mkdir -p "$output"

  local tarball="$output/Libbox.tar.gz"
  rm -f "$tarball"
  tar -czf "$tarball" -C "$(dirname "$package")" "$(basename "$package")"

  local parent_sha version go_version xcode_version
  parent_sha="$(git rev-parse HEAD)"
  # shellcheck disable=SC1091
  eval "$(./scripts/ci/version.sh)"
  version="$JJ_ARTIFACT_VERSION"
  go_version="$JJ_GO_VERSION"
  # Collapse to a single printable line. `xcodebuild -version` on a runner can emit a control
  # character that is legal in a shell variable and illegal in JSON; sanitising here keeps the
  # value readable in BUILD-INFO-LIBBOX.txt as well.
  xcode_version="$(xcodebuild -version 2>/dev/null | head -1 | tr -d '\000-\037\177' || true)"
  [ -n "$xcode_version" ] || xcode_version="unknown"

  # Provenance only - recorded so a reader can find the run, never matched by a consumer.
  # Empty when packing outside CI, which is legitimate: the local publish path packs fixtures.
  local sing_ffi_version sing_ffi_source workflow_ref run_id run_attempt
  sing_ffi_source="$(go list -m -f '{{.Path}}@{{.Version}}' github.com/sagernet/sing-ffi 2>/dev/null || true)"
  [ -n "$sing_ffi_source" ] || sing_ffi_source="unknown"
  sing_ffi_version="$(go list -m -f '{{.Version}}' github.com/sagernet/sing-ffi 2>/dev/null || true)"
  [ -n "$sing_ffi_version" ] || sing_ffi_version="unknown"
  workflow_ref="${GITHUB_WORKFLOW_REF:-}"
  run_id="${GITHUB_RUN_ID:-}"
  run_attempt="${GITHUB_RUN_ATTEMPT:-}"

  local artifact_sha
  artifact_sha="$(sha256_of "$tarball")"

  # The C xcframework's own slices, DISCOVERED rather than assumed. `check-apple-shared-libbox.sh`
  # already inspects the installed framework, but that is after the fact and per-install: a
  # manifest that declares its slices turns "does this framework carry what the clients need"
  # from something rediscovered at every install into a property of the artifact, checked once
  # at pack time and re-checked by every consumer against the same declaration.
  #
  # Names come from the directory listing, never from a list written here - an xcframework's
  # slice directory names are chosen by Xcode and a hardcoded guess would be wrong the first time
  # a platform is added.
  local slices
  slices="$(find "$xcframework" -mindepth 1 -maxdepth 1 -type d -exec basename {} \; | sort | tr '\n' ' ')"
  slices="${slices% }"
  [ -n "$slices" ] || fail "the xcframework at $xcframework has no slice directories"

  # The capability tags the framework was compiled with. This is not decoration: the released
  # v0.1.46 Libbox was built from a mobile tag set that omitted with_trusttunnel, so it rejected a
  # trusttunnel configuration while the artifact manifest still validated. The TF publish path
  # downloads this artifact and takes its word for the core; without the tag in the manifest there
  # is no fact to check. Read it from the builder's own provenance, never re-list the tags here.
  local build_tags
  build_tags="${LIBBOX_BUILD_TAGS:-}"
  if [ -z "$build_tags" ] && [ -f libbox.provenance ]; then
    build_tags="$(sed -n 's/^tags\.apple=//p' libbox.provenance | head -n 1 | tr -d '\r')"
  fi
  [ -n "$build_tags" ] || fail \
    "no Apple build tags are available. Run the build through scripts/ci/build-apple-libbox.sh, or pass LIBBOX_BUILD_TAGS."
  # The Go runtime overlay this framework was compiled with. Recorded, not required: an artifact
  # built before the overlay existed has no key here, and refusing those would break the
  # prebuilt-artifact path for no safety. What IS enforced is that the value travels with the
  # artifact, so a reader can ask "was this framework built past the overlay" without rebuilding.
  # The proof that the bytes match it happens in .github/actions/apple-libbox-build, before this
  # pack, against the same installed framework.
  local runtime_overlay runtime_overlay_go
  runtime_overlay=""
  runtime_overlay_go=""
  if [ -f libbox.provenance ]; then
    runtime_overlay="$(sed -n 's/^runtime\.overlay=//p' libbox.provenance | head -n 1 | tr -d '\r')"
    runtime_overlay_go="$(sed -n 's/^runtime\.overlay\.go=//p' libbox.provenance | head -n 1 | tr -d '\r')"
  fi
  for required_tag in "${required_apple_lite_tags[@]}"; do
    case ",$build_tags," in
      *",$required_tag,"*)
        ;;
      *)
        fail "the Apple Libbox build tags omit $required_tag: $build_tags
  The framework cannot construct the configuration the release advertises, so publishing it would
  ship a core that rejects the node. Rebuild the Apple Libbox from this commit."
        ;;
    esac
  done
  for retired_tag in "${retired_apple_lite_tags[@]}"; do
    case ",$build_tags," in
      *",$retired_tag,"*)
        fail "the Apple Libbox build tags carry removed Lite tag $retired_tag: $build_tags"
        ;;
    esac
  done
  # Requirement, not a guess: the two clients this artifact exists for. Named here because a
  # manifest that lists whatever it happens to find would happily declare a single-slice
  # framework as valid.
  case " $slices " in
    *" ios-arm64 "*) ;;
    *) fail "the xcframework has no ios-arm64 slice (found: $slices)" ;;
  esac
  case " $slices " in
    *" macos-arm64 "*|*" macos-arm64_x86_64 "*) ;;
    *) fail "the xcframework has no macOS slice (found: $slices)" ;;
  esac

  local jj_version
  jj_version="$JJ_VERSION"

  cat > "$output/BUILD-INFO-LIBBOX.txt" <<EOF
Jiejie Libbox build information
===============================
parent_sha:            $parent_sha
jj_version:            $jj_version
version:               $version
build_time_utc:        $(date -u +%Y-%m-%dT%H:%M:%SZ)
xcode_version:         $xcode_version
go_version:            $go_version
slices:                $slices
build_tags:            $build_tags
runtime_overlay:       $runtime_overlay
runtime_overlay_go:    $runtime_overlay_go
sing_ffi_version:      $sing_ffi_version
sing_ffi_source:       $sing_ffi_source
workflow:              $workflow_ref
run_id:                $run_id
run_attempt:           $run_attempt
artifact:              $(basename "$tarball")
artifact_sha256:       $artifact_sha
EOF

  printf '%s  %s\n' "$artifact_sha" "$(basename "$tarball")" > "$output/SHA256SUMS-LIBBOX.txt"

  # manifest.json is the authoritative record. The workflow job that uploads this also names the
  # artifact after the commit, but nothing downstream trusts the name.
  #
  # Written with a real JSON encoder rather than by interpolating into a heredoc. Hand-built JSON
  # cannot escape what it interpolates, and a single control character in the Xcode version string
  # was enough to make the manifest unparseable on a runner while it parsed fine on a workstation.
  #
  # parent_sha is the ONLY commit this records. Libbox comes from the core repository and is
  # independent of which Apple UI branch links it - see the header.
  #
  # # Identity and provenance are separate layers, and the split is load-bearing
  #
  #   IDENTITY            parent_sha, artifact_sha256, jj_version
  #                       what a consumer must match to be sure these are the right bytes
  #   ARTIFACT REVISION   version  (JJ_ARTIFACT_VERSION, e.g. 0.1.7+jiejie.98b0708)
  #                       a label the artifact carries; NOT the release version
  #   PROVENANCE          workflow, run_id, run_attempt, go_version, sing_ffi, xcode_version, slices
  #                       where and how it was built - recorded, never matched
  #
  # `jj_version` exists because `version` cannot answer the question a release asks. `version` is
  # `0.1.7+jiejie.<short_sha>`, so comparing it to release/JIEJIE_VERSION (0.1.7) is false on every
  # artifact ever built. An equality check against the composed string is not "close enough" - it
  # is a check that can only fail.
  #
  # `run_id` is provenance and deliberately NOT identity: a re-run of the same commit produces a
  # different run id for byte-identical output, so binding to it would make the artifact
  # irreproducible by design.
  python3 - "$output/manifest.json" "$parent_sha" "$version" \
    "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$xcode_version" "$go_version" \
    "$(basename "$tarball")" "$artifact_sha" "$jj_version" "$slices" \
    "$sing_ffi_version" "$sing_ffi_source" "$workflow_ref" "$run_id" "$run_attempt" \
    "$build_tags" "$runtime_overlay" "$runtime_overlay_go" <<'PY'
import json
import sys

(path, parent, version, built, xcode, goversion, artifact, digest,
  jj_version, slices, sing_ffi_version, sing_ffi_source,
 workflow, run_id, run_attempt, build_tags, runtime_overlay, runtime_overlay_go) = sys.argv[1:19]

with open(path, "w", encoding="utf-8") as handle:
    json.dump(
        {
            "schema_version": 2,
            # --- identity: match these to prove the bytes are the right bytes ---
            "parent_sha": parent,
            "artifact_sha256": digest,
            "jj_version": jj_version,
            # --- the artifact's own revision label, not the release version ---
            "version": version,
            "artifact": artifact,
            # --- provenance: recorded for a reader, never matched by a consumer ---
            "build_time_utc": built,
            "xcode_version": xcode,
            "go_version": goversion,
            "slices": slices.split(),
            # The capability set. Required by validate(), not merely recorded: without this field a
            # released Libbox can silently omit a protocol the release advertises.
            "build_tags": [tag for tag in build_tags.split(",") if tag],
            # Provenance: which Go runtime overlay compiled this framework, empty for artifacts
            # that predate it. Recorded, never matched by a consumer - the proof is taken before
            # packing, against these same bytes.
            "runtime_overlay": runtime_overlay,
            "runtime_overlay_go": runtime_overlay_go,
            "layout": "swiftpm",
            "sing_ffi_version": sing_ffi_version,
            "sing_ffi_source": sing_ffi_source,
            "workflow": workflow,
            "run_id": run_id,
            "run_attempt": run_attempt,
        },
        handle,
        indent=2,
    )
    handle.write("\n")
PY

  echo "packed:   $tarball"
  echo "sha256:   $artifact_sha"
  echo "jj:       $jj_version"
  echo "slices:   $slices"
  echo "manifest: $output/manifest.json"
}

# --- manifest field ----------------------------------------------------------
#
# Reads one string field without requiring jq, which is not present on every runner image. The
# manifest is written by pack() in a fixed shape, so this is a lookup rather than a parser.
manifest_field() {
  local file="$1" key="$2"
  python3 - "$file" "$key" <<'PY'
import json, sys
with open(sys.argv[1], encoding="utf-8") as handle:
    value = json.load(handle).get(sys.argv[2])
if value is None:
    sys.exit(1)
print(value)
PY
}

# manifest_field_list <manifest> <key>
#
# A list field, printed space-separated and SORTED, so it can be compared with the sorted listing
# of a real directory. Exits non-zero when the key is absent or is not a list of strings, which is
# what lets validate distinguish "no slices declared" from "slices declared as empty".
manifest_field_list() {
  local file="$1" key="$2"
  python3 - "$file" "$key" <<'PY'
import json, sys
with open(sys.argv[1], encoding="utf-8") as handle:
    document = json.load(handle)
value = document.get(sys.argv[2])
if not isinstance(value, list) or not all(isinstance(v, str) for v in value):
    sys.exit(1)
print(" ".join(sorted(value)))
PY
}

# --- validate ----------------------------------------------------------------
#
# Every gate is fail-closed. A wrong commit, a missing file or a checksum mismatch all stop the
# publish: the whole point of downloading a prebuilt xcframework is that the build it came from is
# known to be the build being shipped.
#
# The parent commit is the only binding. The Apple UI branch is deliberately not checked: the two
# platforms build from two different Apple SHAs and both link this one framework.
validate() {
  local input="$1" expect_parent="$2" expect_jj="${3:-}" require_schema="${4:-1}"

  [ -d "$input" ] || fail "no artifact directory at $input"
  local manifest="$input/manifest.json"
  [ -f "$manifest" ] || fail "the artifact has no manifest.json; it cannot be attributed to a commit"

  local parent_sha artifact_sha
  parent_sha="$(manifest_field "$manifest" parent_sha)" || fail "manifest.json has no parent_sha"
  artifact_sha="$(manifest_field "$manifest" artifact_sha256)" || fail "manifest.json has no artifact_sha256"

  [ "$parent_sha" = "$expect_parent" ] || fail \
    "the Libbox artifact was built from $parent_sha but this checkout is $expect_parent.
  Publishing it would ship a binary that does not match the commit you are releasing."

  # --- schema gate -----------------------------------------------------------
  #
  # The canonical path REQUIRES the v2 fields. A manifest without them is an artifact from before
  # this contract existed, and it is refused rather than accommodated: the alternative is to infer
  # `jj_version` by chopping `+jiejie.<sha>` off `version`, which would mean a release could not
  # tell "this artifact declares the release version" from "this artifact's label happens to parse
  # into something that looks like it". The whole point of an explicit field is that it is explicit.
  #
  # `--allow-legacy-manifest` exists for the test suite and for reading genuinely old artifacts; it
  # is NOT defaulted on, and a caller that wants the old behaviour has to say so.
  local schema
  schema="$(manifest_field "$manifest" schema_version || true)"
  if [ "$require_schema" = "1" ]; then
    [ "$schema" = "2" ] || fail \
      "manifest.json declares schema_version '${schema:-<absent>}', and this consumer requires 2.
  The schema-2 fields (jj_version, slices, build_tags) are what make this artifact's identity and
  capability checkable; an older artifact can be read with --allow-legacy-manifest, but it cannot
  be a canonical release source. Re-run the Apple producer for this commit."
  fi

  # --- identity: jj_version --------------------------------------------------
  if [ "$require_schema" = "1" ]; then
    local declared_jj
    declared_jj="$(manifest_field "$manifest" jj_version)" || fail \
      "manifest.json has no jj_version. The release version is an explicit field, never inferred from 'version'."
    [ -n "$expect_jj" ] || fail "validate requires --jj-version when the schema is required"
    [ "$declared_jj" = "$expect_jj" ] || fail \
      "the Libbox artifact declares jj_version '$declared_jj', but this release is '$expect_jj'.
  These bytes were produced for a different release."
  fi

  local tarball="$input/$(manifest_field "$manifest" artifact)"
  [ -f "$tarball" ] || fail "manifest names $(manifest_field "$manifest" artifact) but the artifact is missing"

  local actual_sha
  actual_sha="$(sha256_of "$tarball")"
  [ "$actual_sha" = "$artifact_sha" ] || fail \
    "checksum mismatch for $(basename "$tarball"):
  manifest: $artifact_sha
  actual:   $actual_sha"

  # --- capability tags: declared and REQUIRED --------------------------------
  #
  # This is the check that the released v0.1.46 artifact would have failed. It was built from a
  # mobile tag set without with_trusttunnel, yet its manifest validated because no capability was
  # part of the contract. A release source must state the capability set, and TrustTunnel must be
  # in it: the TF app otherwise installs, launches and only fails when a node uses the protocol.
  if [ "$require_schema" = "1" ]; then
    local declared_build_tags
    declared_build_tags="$(manifest_field_list "$manifest" build_tags)" || fail \
      "manifest.json has no build_tags array. The artifact cannot prove which protocols it was
  compiled with; re-run the Apple producer for this commit."
    [ -n "$declared_build_tags" ] || fail "manifest.json declares an empty build_tags array"
    for required_tag in "${required_apple_lite_tags[@]}"; do
      case " $declared_build_tags " in
        *" $required_tag "*)
          ;;
        *)
          fail "the Libbox artifact was not compiled with $required_tag:
  declared: $declared_build_tags
  A retained capability would be rejected by the shipped app. Rebuild the Apple Libbox from
  the Lite candidate whose mobile tag whitelist includes this tag."
          ;;
      esac
    done
    for retired_tag in "${retired_apple_lite_tags[@]}"; do
      case " $declared_build_tags " in
        *" $retired_tag "*)
          fail "the Libbox artifact carries removed Lite tag $retired_tag:
  declared: $declared_build_tags"
          ;;
      esac
    done
    echo "PASS: build_tags             $declared_build_tags"
  fi

  # --- slices: declared AND verified against the real archive -----------------
  #
  # A declaration that is never compared to the archive is decoration. This extracts the
  # framework and lists what is actually inside it, then requires the declared set to match
  # exactly - a missing slice means a client cannot link, and an UNDECLARED slice means the
  # manifest is not describing the artifact a consumer is about to install.
  if [ "$require_schema" = "1" ]; then
    local declared actual
    declared="$(manifest_field_list "$manifest" slices)" || fail "manifest.json has no slices array"
    [ -n "$declared" ] || fail "manifest.json declares an empty slices array"

    local staging
    staging="$(mktemp -d)"
    trap 'rm -rf "$staging"' RETURN
    tar -xzf "$tarball" -C "$staging" 2>/dev/null || fail \
      "could not extract $(basename "$tarball") to inspect its slices"
    [ -f "$staging/Libbox/Package.swift" ] || fail \
      "the artifact did not contain the Libbox SwiftPM package at its root"
    [ -d "$staging/Libbox/CLibbox.xcframework" ] || fail \
      "the Libbox package did not contain CLibbox.xcframework"
    actual="$(find "$staging/Libbox/CLibbox.xcframework" -mindepth 1 -maxdepth 1 -type d -exec basename {} \; | sort | tr '\n' ' ')"
    actual="${actual% }"

    [ "$declared" = "$actual" ] || fail \
      "the manifest's declared slices do not match the archive:
  declared: $declared
  actual:   $actual
  A slice that is declared but absent cannot be linked; a slice present but undeclared means the
  manifest is not describing these bytes."
    echo "PASS: slices                 $declared"
  fi

  echo "PASS: manifest parent_sha    $parent_sha"
  echo "PASS: artifact sha256        $artifact_sha"
  [ -n "$expect_jj" ] && echo "PASS: jj_version             $expect_jj"
  return 0
}

# --- install -----------------------------------------------------------------
#
# Extracts into an Apple client checkout named by the caller, so the SAME artifact can be
# installed into the iOS checkout and the macOS checkout. The existing directory is replaced rather
# than merged: a stale slice left behind by a previous build would make the two platforms link
# different frameworks while both believed they installed the same artifact.
install() {
  local input="$1" client="$2"
  local manifest="$input/manifest.json"
  [ -f "$manifest" ] || fail "no manifest.json in $input; run validate first"

  [ -d "$client" ] || fail \
    "no Apple client checkout at $client. Check the platform's source out before installing."
  [ -f "$client/sing-box.xcodeproj/project.pbxproj" ] || fail \
    "$client does not look like an Apple client checkout (no sing-box.xcodeproj)."

  local tarball="$input/$(manifest_field "$manifest" artifact)"
  [ -f "$tarball" ] || fail "artifact $(manifest_field "$manifest" artifact) is missing"

  local destination="$client/Frameworks/Libbox"
  local staging
  staging="$(mktemp -d)"
  trap 'rm -rf "$staging"' RETURN

  if tar -tzf "$tarball" >/dev/null 2>&1; then
    tar -xzf "$tarball" -C "$staging"
  else
    fail "could not read $tarball"
  fi

  [ -f "$staging/Libbox/Package.swift" ] || fail \
    "the artifact did not contain the Libbox SwiftPM package at its root"
  [ -d "$staging/Libbox/CLibbox.xcframework" ] || fail \
    "the Libbox package did not contain CLibbox.xcframework"

  rm -rf "$destination"
  mkdir -p "$(dirname "$destination")"
  if command -v ditto >/dev/null 2>&1; then
    ditto "$staging/Libbox" "$destination"
  else
    cp -R "$staging/Libbox" "$destination"
  fi

  local slices
  slices="$(find "$destination/CLibbox.xcframework" -mindepth 1 -maxdepth 1 -type d -exec basename {} \; | sort | tr '\n' ' ')"
  [ -n "$slices" ] || fail "the installed Libbox package has no slices"
  echo "installed: $destination"
  echo "slices:    $slices"
}

case "$action" in
  pack)
    pack "${2:?usage: pack <package-dir> <output-dir>}" "${3:?usage: pack <package-dir> <output-dir>}"
    ;;
  validate)
    shift
    input="${1:?usage: validate <input-dir> --parent-sha <sha> [--jj-version <v>] [--allow-legacy-manifest]}"
    shift
    expect_parent=""
    expect_jj=""
    require_schema=1
    while [ $# -gt 0 ]; do
      case "$1" in
        --parent-sha) expect_parent="${2:?}"; shift 2 ;;
        --jj-version) expect_jj="${2:?}"; shift 2 ;;
        # Opts OUT of the schema-2 requirement, for reading genuinely old artifacts and for the
        # test suite's legacy case. Never the default: a canonical release source must declare its
        # version and its slices.
        --allow-legacy-manifest) require_schema=0; shift ;;
        # Accepted and ignored so an older caller that still passes it is not silently
        # mis-parsed into a different gate. It binds nothing: see the header.
        --submodule-sha) shift 2 ;;
        *) fail "unknown argument '$1'" ;;
      esac
    done
    [ -n "$expect_parent" ] || fail "validate requires --parent-sha"
    validate "$input" "$expect_parent" "$expect_jj" "$require_schema"
    ;;
  install)
    install "${2:?usage: install <input-dir> <client-dir>}" "${3:?usage: install <input-dir> <client-dir>}"
    ;;
esac
