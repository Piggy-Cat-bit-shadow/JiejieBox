#!/usr/bin/env bash
# Selects the CI runs that built one commit, downloads their artifacts, and proves
# every platform in the release contract is present, unique, hashed and genuine.
#
# Usage:
#   release-artifacts.sh check-tag  --tag TAG
#   release-artifacts.sh plan       --repo R --sha SHA --out FILE [--interval N] [--timeout N]
#   release-artifacts.sh evidence   --repo R --sha SHA --out FILE [--interval N] [--timeout N]
#   release-artifacts.sh download   --repo R --plan FILE --dir DIR
#   release-artifacts.sh macos-dmg  --repo R --sha SHA --version V --out DIR [--run ID]
#   release-artifacts.sh verify     --dir DIR --sha SHA [--macos-dmg-dir DIR]
#   release-artifacts.sh flatten    --plan FILE --dir DIR --out DIR --tag TAG [--macos-dmg FILE]
#   release-artifacts.sh publish-flag --dry-run VALUE
#
# `plan` and `evidence` answer two different release questions and both must pass before
# anything is published: `plan` selects the run that produced each product artifact, and
# `evidence` proves the source and tooling gates succeeded at the same commit. See `cmd_evidence`.
#
# # Why this file exists
#
# The previous release workflow asked `gh run list --limit 60` for the runs on a
# commit and required the answer to be EXACTLY two rows, both `completed`, joined
# into the string "completed,completed". Every part of that is fragile:
#
#   * `--limit 60` is a window over the whole repository, so unrelated activity
#     pushes the target runs out of it and they read as "not built yet";
#   * selecting by workflow NAME breaks silently when a workflow is renamed;
#   * `count == 2` is unsatisfiable as soon as a workflow is re-run for the same
#     commit - which is routine here: 13 of the last 100 commits on each product
#     workflow carry two or three runs - and the loop then spins until its
#     90-minute deadline while both runs are green;
#   * a commit with NO runs at all took the same path, so the job burned the full
#     90 minutes before saying so.
#
# That is not hypothetical. Run 37811184607 (tag v1.15.0-alpha.7) printed
# "runs: 0" every 30 seconds from 16:44:51Z to 18:14:55Z and then failed with
# "did not complete within 90 minutes".
#
# This script replaces the whole thing:
#
#   * runs are queried BY WORKFLOW ID AND COMMIT SHA through the API, so an
#     unrelated run cannot displace them and a renamed file is caught by the
#     path assertion in resolve_workflow_id;
#   * the newest run per workflow decides. A completed non-success fails at once
#     - a failed or cancelled run is never papered over by an older green one;
#   * zero runs fails immediately with the exact dispatch command to run;
#   * only a run that is genuinely still executing is waited for, with an
#     explicit interval and deadline;
#   * downloads are not wrapped in `|| true`;
#   * each platform must independently have its binary, its .sha256, its
#     BUILD-INFO and a passing `sha256sum -c`, plus a byte-level check that the
#     binary is the architecture the name claims.
#
# Every branch below is exercised by scripts/ci/test-release-artifacts.sh against
# a mock `gh`, so the matrix can be verified without waiting for a real 90-minute
# release.
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "$script_dir/lib.sh"

die() { printf 'FAIL: %s\n' "$*" >&2; exit 1; }
note() { printf '%s\n' "$*"; }

# ---------------------------------------------------------------------------
# The release contract
# ---------------------------------------------------------------------------
#
# The products this fork ships from an automated build. A full release carries these deliverable
# KINDS, and `public_asset_names` is the one place that turns them into names:
#
#   from a target workflow   linux-amd64, macos-arm64, windows-core-amd64, android-arm64 tarballs,
#                            and the Apple Libbox bundle (`kind=xcframework-manifest`)
#   staged separately        the Windows desktop installer (see `desktop`), the macOS DMG
#                            (see `macos-dmg`)
#
# The DMG belongs to the Apple target: with `RELEASE_EXTRA_PLATFORMS=false` (the unit fixtures)
# there is no Apple target, so there is no Libbox bundle and no DMG - the default target set is not
# the product, as the paragraph below says. Both release workflows set the variable true, and both
# now require the DMG by name: a release that staged eight Apple/Windows/Linux assets but silently
# omitted the one macOS installer users actually download is the incomplete release, not a smaller
# one.
#
# `TARGET_WORKFLOWS` below holds two of the four workflow targets by DEFAULT, which is a
# fixture-focus decision and not the product contract: the unit fixtures build two products so
# they stay readable, and `release.yml` sets `RELEASE_EXTRA_PLATFORMS: true` at job level, which
# is what adds the Windows core and the Android libbox. So the default is two, the release is
# four, and a consumer must not read the default as "these are the platforms we ship".
#
# This comment used to say Windows, Android and the Apple IPA/DMG were "deliberately NOT here"
# and that adding them "is a product decision, not a bug fix". That stopped being true when
# `RELEASE_EXTRA_PLATFORMS` was introduced: the case statement directly below adds Windows and
# Android, and a release that shipped only Linux and macOS would now be the incomplete one. A
# comment that contradicts the code beneath it is how a reader concludes the wrong contract, so
# it is corrected rather than left as history.

TARGET_WORKFLOWS=(
  ".github/workflows/server-linux-amd64.yml"
  ".github/workflows/client-macos.yml"
)

# Adds the Windows core, the Android ARM64 libbox, and the Apple Libbox.
#
# Named `_EXTRA_` for the reason above - they are extra to the DEFAULT TARGET SET, not extra to
# the product.
#
# Apple is a release target even though it publishes no tarball of its own, because the release is
# the distribution point for the Apple core: `jiejiebox-libbox-<sha>` is what TestFlight consumes,
# and the whole reason it is promoted onto the release page is that a published TestFlight build
# can then be traced to the exact bytes named in `SHA256SUMS`. Leaving it out would have meant the
# Apple core had two possible sources and no single authoritative one.
case "${RELEASE_EXTRA_PLATFORMS:-false}" in
  false) ;;
  true)
    TARGET_WORKFLOWS+=(
      ".github/workflows/windows-core-amd64.yml"
      ".github/workflows/android-core-arm64.yml"
      ".github/workflows/client-apple.yml"
    )
    ;;
  *) die "RELEASE_EXTRA_PLATFORMS must be exactly true or false" ;;
esac

# The SFA GUI APKs are a release deliverable from 0.1.60 on. They are not a rebuild of the kernel
# AARs; they are built by `.github/workflows/sfa-apk-release.yml` from the parent tree's locked
# `clients/android` gitlink against the frozen producers the binding names.
#
# The flag exists so a HISTORICAL tagged recovery keeps its old asset set: `release.yml` sets it
# from the tagged tree (present only from 0.1.60), and the kernel release sets it explicitly in
# both `stage` and `publish`. `public_asset_names` is the only consumer, so stage, upload list and
# published read-back move together.
RELEASE_SFA_APK="${RELEASE_SFA_APK:-false}"
case "$RELEASE_SFA_APK" in
  false) ;;
  true)
    [ "${RELEASE_EXTRA_PLATFORMS:-false}" = true ] || die \
      "RELEASE_SFA_APK=true requires RELEASE_EXTRA_PLATFORMS=true. The SFA APK is an Android release product, not part of the default two-target fixture set."
    TARGET_WORKFLOWS+=( ".github/workflows/sfa-apk-release.yml" )
    ;;
  *) die "RELEASE_SFA_APK must be exactly true or false" ;;
esac

# The REQUIRED EVIDENCE gates: workflows that produce no release artifact but prove something the
# release depends on. They are a separate list from TARGET_WORKFLOWS on purpose - see `evidence`.
#
#   verify.yml                    the source gate: pinned-assumption tripwires, compileability,
#                                 build-tag policy, and the race coverage of the packages this
#                                 fork changed. Deliberately NOT under RELEASE_EXTRA_PLATFORMS:
#                                 source evidence is required for every release, and making it
#                                 part of the "extra platforms" switch would mean a Linux+macOS
#                                 release could skip it.
#   release-contract-verify.yml   proves the release tooling itself behaves, which is what makes
#                                 this script's own decisions trustworthy.
REQUIRED_EVIDENCE=(
  ".github/workflows/verify.yml"
  ".github/workflows/release-contract-verify.yml"
)

# target_field <workflow file> <field>
#
# One row per product, so a field cannot be added for one platform and forgotten
# for the other. An unknown workflow is an error rather than a default: a default
# here would let a third workflow slip into the release unnoticed.
target_field() {
  local wf="$1" field="$2"
  case "$wf:$field" in
    .github/workflows/server-linux-amd64.yml:binary)    echo "sing-box-linux-amd64" ;;
    .github/workflows/server-linux-amd64.yml:buildinfo) echo "BUILD-INFO-LINUX.txt" ;;
    .github/workflows/server-linux-amd64.yml:magic)     echo "elf-x86-64" ;;
    .github/workflows/server-linux-amd64.yml:platform)  echo "linux" ;;
    .github/workflows/server-linux-amd64.yml:arch)      echo "amd64" ;;
    .github/workflows/server-linux-amd64.yml:tarball)   echo "jiejie-sing-box-linux-amd64" ;;

    .github/workflows/client-macos.yml:binary)          echo "sing-box-darwin-arm64" ;;
    .github/workflows/client-macos.yml:buildinfo)       echo "BUILD-INFO-MACOS.txt" ;;
    .github/workflows/client-macos.yml:magic)           echo "macho-arm64" ;;
    .github/workflows/client-macos.yml:platform)        echo "darwin" ;;
    .github/workflows/client-macos.yml:arch)            echo "arm64" ;;
    .github/workflows/client-macos.yml:tarball)         echo "jiejie-sing-box-macos-arm64" ;;

    .github/workflows/windows-core-amd64.yml:binary)    echo "sing-box.exe" ;;
    .github/workflows/windows-core-amd64.yml:buildinfo) echo "BUILD-INFO-WINDOWS.txt" ;;
    .github/workflows/windows-core-amd64.yml:magic)     echo "pe-amd64" ;;
    .github/workflows/windows-core-amd64.yml:platform)  echo "windows" ;;
    .github/workflows/windows-core-amd64.yml:arch)      echo "amd64" ;;
    .github/workflows/windows-core-amd64.yml:tarball)   echo "jiejie-sing-box-windows-amd64" ;;

    .github/workflows/android-core-arm64.yml:binary)    echo "libbox.aar" ;;
    .github/workflows/android-core-arm64.yml:buildinfo) echo "BUILD-INFO-ANDROID.txt" ;;
    .github/workflows/android-core-arm64.yml:magic)     echo "aar-arm64" ;;
    .github/workflows/android-core-arm64.yml:platform)  echo "android" ;;
    .github/workflows/android-core-arm64.yml:arch)      echo "arm64" ;;
    .github/workflows/android-core-arm64.yml:tarball)   echo "jiejie-sing-box-android-arm64" ;;

    # SFA is a different SHAPE from the four tarball products: its public files are two APKs and
    # the updater metadata, and its internal record travels with them but is not published. The
    # directory is named `sfa-apks` so `download` stages it under a name that cannot collide with
    # the Android AAR payload, and `kind=sfa-apks` is what tells `verify`, `flatten` and the
    # archive count to use the APK rules rather than "binary + .sha256 + BUILD-INFO".
    .github/workflows/sfa-apk-release.yml:binary)       echo "sfa-apks" ;;
    .github/workflows/sfa-apk-release.yml:buildinfo)    echo "SFA-apk-record.json" ;;
    .github/workflows/sfa-apk-release.yml:magic)        echo "apk" ;;
    .github/workflows/sfa-apk-release.yml:platform)     echo "android" ;;
    .github/workflows/sfa-apk-release.yml:arch)         echo "arm64+x86_64" ;;
    .github/workflows/sfa-apk-release.yml:tarball)      echo "" ;;

    # `kind` is declared for EVERY target, including the four whose value is the default.
    #
    # The alternative - defaulting an absent `kind` to "binary" - reads as harmless and is not:
    # `target_field` fails closed on an unknown field by design, so a caller cannot ask a question
    # the contract does not answer. Teaching it that one particular field may be missing would put
    # a special case in the shared lookup, and the next target to forget a field would be silently
    # defaulted instead of refused. The failure this replaces was real and immediate: the first
    # runner run after Apple was added died on "no 'kind' for server-linux-amd64.yml", from a
    # lookup that was working exactly as intended.
    .github/workflows/server-linux-amd64.yml:kind)      echo "binary" ;;
    .github/workflows/client-macos.yml:kind)            echo "binary" ;;
    .github/workflows/windows-core-amd64.yml:kind)      echo "binary" ;;
    .github/workflows/android-core-arm64.yml:kind)      echo "binary" ;;
    .github/workflows/sfa-apk-release.yml:kind)         echo "sfa-apks" ;;

    # Apple is the one target whose verification is not "a binary plus a sidecar checksum", and the
    # `kind` field is what says so. It publishes `Libbox.xcframework` - a directory - and its
    # identity lives in a manifest the producer writes, not in a `.sha256` file beside a binary.
    # Generic code branches on `kind` rather than on the workflow name, so a second manifest-based
    # target would need no new special case.
    .github/workflows/client-apple.yml:kind)            echo "xcframework-manifest" ;;
    # `binary` names the DIRECTORY this target's payload artifact contains, and stays the key that
    # `download` names the staging directory after - the same "named for what it must contain" rule
    # the other four follow. It is not a file, and nothing looks for it as one.
    .github/workflows/client-apple.yml:binary)          echo "Libbox.xcframework" ;;
    # The manifest IS the build info: it carries parent_sha, jj_version, artifact_sha256 and slices,
    # and `verify` reads it through the producer's own validator rather than re-implementing it.
    .github/workflows/client-apple.yml:buildinfo)       echo "manifest.json" ;;
    .github/workflows/client-apple.yml:magic)           echo "zip" ;;
    .github/workflows/client-apple.yml:platform)        echo "apple" ;;
    .github/workflows/client-apple.yml:arch)            echo "arm64" ;;
    # NO tarball: the artifact already IS a tarball, repacking it would rebuild bytes the manifest
    # has already hashed, and the manifest's digest is what a consumer checks. `flatten` copies it.
    .github/workflows/client-apple.yml:tarball)         echo "" ;;

    # The exact name of the Actions artifact that carries this product's PUBLIC PAYLOAD.
    #
    # This is the field that turns artifact selection from a search into an identity. Before it,
    # `download` fetched every artifact of a run and required exactly one directory to appear,
    # and `download`/`verify` located the binary with `find -name`. Both are guesses about shape:
    # they happen to work while a producer uploads exactly one artifact of exactly one shape, and
    # they fail - or worse, silently pick the wrong one - the moment a producer changes what it
    # uploads. Which is precisely what the Android payload/evidence split does.
    #
    # SHA-derived rather than version-derived on purpose: `download` runs BEFORE the tag is
    # resolved and has no version, so a version-derived name would be unresolvable at the point
    # it is needed. Every producer therefore names its artifact with the commit it built.
    .github/workflows/server-linux-amd64.yml:payload_artifact)    echo "linux-amd64-$3" ;;
    .github/workflows/client-macos.yml:payload_artifact)          echo "macos-arm64-$3" ;;
    .github/workflows/windows-core-amd64.yml:payload_artifact)    echo "windows-core-amd64-$3" ;;
    .github/workflows/android-core-arm64.yml:payload_artifact)    echo "android-core-arm64-$3" ;;
    .github/workflows/sfa-apk-release.yml:payload_artifact)       echo "jiejiebox-sfa-apks-$3" ;;
    .github/workflows/client-apple.yml:payload_artifact)          echo "jiejiebox-libbox-$3" ;;

    # The evidence artifact, where a producer separates it from the payload. Empty when the
    # producer uploads one artifact, which is every target except Android today. `download`
    # treats empty as "nothing to fetch", so adding a split target is a one-line change here
    # rather than a second code path.
    .github/workflows/server-linux-amd64.yml:evidence_artifact)   echo "" ;;
    .github/workflows/client-macos.yml:evidence_artifact)         echo "" ;;
    .github/workflows/windows-core-amd64.yml:evidence_artifact)   echo "" ;;
    .github/workflows/android-core-arm64.yml:evidence_artifact)   echo "android-core-arm64-records-$3" ;;
    .github/workflows/sfa-apk-release.yml:evidence_artifact)      echo "" ;;
    .github/workflows/client-apple.yml:evidence_artifact)         echo "" ;;

    *) die "the release contract has no '$field' for workflow '$wf'" ;;
  esac
}

# payload_artifact <workflow file> <sha>
#
# A convenience wrapper so callers do not have to remember the third argument. Fails closed if a
# target has no declared payload artifact, because a release whose artifact name is unknown is a
# release that cannot prove which bytes it is publishing.
payload_artifact() {
  local name
  name="$(target_field "$1" payload_artifact "$2")"
  [ -n "$name" ] || die "the release contract declares no payload_artifact for '$1'. Every target must name the artifact it publishes."
  printf '%s\n' "$name"
}

evidence_artifact() {
  target_field "$1" evidence_artifact "$2"
}

# Statuses GitHub may report. Anything that is not a completed run is waited for;
# anything completed that is not `success` fails the release.
is_in_flight() {
  case "$1" in
    queued | in_progress | pending | requested | waiting) return 0 ;;
    *) return 1 ;;
  esac
}

# ---------------------------------------------------------------------------
# GitHub access
# ---------------------------------------------------------------------------

# resolve_workflow_id <repo> <workflow file>
#
# Prints the numeric workflow id. The path returned by the API is asserted to be
# the file we named, so a workflow that was renamed or replaced by one with a
# different path fails here instead of silently resolving to a different product.
#
# The API accepts a workflow's file NAME or its numeric id but not a repository
# path, so only the basename is sent; the full path we expect is then asserted
# against what came back.
resolve_workflow_id() {
  local repo="$1" file="$2" row id path state
  if ! row="$(gh api "repos/$repo/actions/workflows/$(basename "$file")" --jq '[.id, .path, .state] | @tsv')"; then
    die "cannot resolve workflow '$file' in '$repo'. Check the repository name and that the workflow still exists."
  fi
  IFS=$'\t' read -r id path state <<<"$row"
  [ -n "${id:-}" ] || die "workflow '$file' resolved to an empty id"
  [ "$path" = "$file" ] || die \
    "workflow '$file' resolved to id $id at path '$path'. The release contract names workflows by file, so a moved or renamed workflow must be updated there deliberately."
  [ "$state" = "active" ] || die "workflow '$file' is '$state', not active"
  printf '%s\n' "$id"
}

# newest_run <repo> <workflow id> <sha>
#
# Prints one TSV row for the NEWEST run of that workflow on that exact commit,
# or nothing when the commit has no run of it. The query is filtered by
# head_sha server-side, so it does not matter how many other runs exist or how
# the API orders them.
newest_run() {
  local repo="$1" wfid="$2" sha="$3" rows
  # `.conclusion` is null while a run is in progress, and the API is documented to
  # use null rather than "" - but both are normalised to "-" here, because `//`
  # alone does NOT substitute for an empty string, and a tab-separated EMPTY field
  # is consumed by `read`: tab is IFS whitespace, so `read` collapses runs of it and
  # every later field shifts left by one, silently turning the workflow id into the
  # head SHA.
  local conclusion_field='(if (.conclusion // "") == "" then "-" else .conclusion end)'
  if ! rows="$(gh api --paginate \
      "repos/$repo/actions/workflows/$wfid/runs?head_sha=$sha&per_page=100" \
      --jq ".workflow_runs[] | [.id, .run_number, .status, $conclusion_field, .created_at, .html_url, .head_sha, .workflow_id] | @tsv")"; then
    die "the GitHub API query for workflow $wfid on $sha failed. Refusing to continue: an unreadable answer is not a green one."
  fi
  [ -n "$rows" ] || return 0

  local row
  while IFS= read -r row; do
    [ -n "$row" ] || continue
    # awk counts an empty field where bash `read` would silently consume it, so
    # this is the guard that notices a shift instead of trusting it.
    [ "$(printf '%s' "$row" | awk -F'\t' '{print NF}')" -eq 8 ] || die \
      "the API returned a run row with the wrong number of fields:
      $row"
    printf '%s\n' "$row"
  done <<<"$rows" | sort -t$'\t' -k2,2n -k1,1n | tail -n 1
}

# ---------------------------------------------------------------------------
# check-tag
# ---------------------------------------------------------------------------
#
# Validates the tag's shape, resolves it, and proves the commit it points at is
# the commit that was checked out - so the artifacts verified later cannot belong
# to a different commit than the tag being released.
#
# The shape check is also the injection guard: the tag reaches this script through
# an environment variable, and anything outside this alphabet is refused before it
# can be used in a path, a URL or an argument.
cmd_check_tag() {
  local tag=""
  while [ "$#" -gt 0 ]; do
    case "$1" in
      --tag) tag="${2:-}"; shift 2 ;;
      *) die "check-tag: unknown argument '$1'" ;;
    esac
  done
  [ -n "$tag" ] || die "check-tag: --tag is required"

  case "$tag" in
    v[0-9]*) ;;
    *) die "tag '$tag' is not a release tag: it must start with 'v' followed by a digit" ;;
  esac
  # Only characters that are safe in a URL, a path and a git ref. This rejects
  # whitespace, ';', '$(', backticks, '/', '..' and a leading '-'.
  #
  # Matched with bash's own pattern matching rather than `printf | grep -q`: grep
  # exits as soon as it matches, which can kill the writer with SIGPIPE, and
  # `set -o pipefail` then reports the pipeline as FAILED - so the unsafe tag
  # would be the one that slipped through.
  if [[ "$tag" = *[!0-9A-Za-z._+-]* ]]; then
    die "tag '$tag' contains characters outside [0-9A-Za-z._+-]"
  fi
  case "$tag" in
    *..*) die "tag '$tag' contains '..'" ;;
  esac

  local tag_sha head_sha
  if ! tag_sha="$(git rev-parse --verify --quiet "refs/tags/$tag^{commit}")"; then
    die "tag '$tag' does not exist in this checkout, or does not point at a commit. Push the tag, or check out with fetch-depth 0 and fetch-tags."
  fi
  if ! head_sha="$(git rev-parse --verify --quiet HEAD)"; then
    die "cannot resolve HEAD in this checkout"
  fi
  [ "$tag_sha" = "$head_sha" ] || die \
    "tag '$tag' points at $tag_sha but the checked-out commit is $head_sha. Releasing would attach artifacts built from one commit to a tag naming another."

  printf '%s\n' "$tag_sha"
  note "tag $tag -> $tag_sha (matches the checked-out commit)"
}

# ---------------------------------------------------------------------------
# release-version
# ---------------------------------------------------------------------------
#
# Reads release/JIEJIE_VERSION from the checkout and proves it names the same release as
# the tag. This is the single authority for the fork's version, so it is read here once
# and passed down; nothing downstream keeps a copy that could go stale.
#
# The check is two-sided on purpose. A tag v0.1.6 whose checkout says 0.1.5 would otherwise
# publish artifacts named for 0.1.6 containing an app that believes it is 0.1.5 - the
# updater then refuses to upgrade to it, or offers it forever.

cmd_release_version() {
  local tag=""
  while [ "$#" -gt 0 ]; do
    case "$1" in
      --tag) tag="${2:-}"; shift 2 ;;
      *) die "release-version: unknown argument '$1'" ;;
    esac
  done
  [ -n "$tag" ] || die "release-version: --tag is required"

  case "$tag" in
    v*) ;;
    *) die "release-version: tag '$tag' is not a release tag" ;;
  esac
  if [[ "$tag" = *[!0-9A-Za-z._+-]* ]]; then
    die "release-version: tag '$tag' contains characters outside [0-9A-Za-z._+-]"
  fi

  local version_file="release/JIEJIE_VERSION"
  [ -f "$version_file" ] || die \
    "no $version_file in this checkout. It is the single authority for the release version, so a release cannot proceed without it."
  local version
  version="$(tr -d '[:space:]' < "$version_file")"
  [ -n "$version" ] || die "$version_file is empty"
  if [[ "$version" = *[!0-9A-Za-z._+-]* ]]; then
    die "$version_file contains '$version', which has characters outside [0-9A-Za-z._+-]"
  fi

  # The tag names the version, so the two must be the same release. `v` plus the file.
  [ "$tag" = "v$version" ] || die \
    "tag '$tag' names version '${tag#v}', but $version_file says '$version'.
      The tag and the version source disagree, so any artifact named from one would
      misdescribe the other."

  printf '%s\n' "$version"
  note "$version_file = $version (matches tag $tag)"
}

# ---------------------------------------------------------------------------
# plan
# ---------------------------------------------------------------------------
#
# Waits for both product workflows on the commit and writes the selected runs to
# a plan file. The plan is the ONLY thing the download step reads, so the run that
# was judged is the run that is unpacked - the two steps cannot disagree.
#
# Plan columns: workflow_file, workflow_id, run_id, run_number, status,
#               conclusion, head_sha, html_url


# binding_android_fields <binding file>
#
# Prints `run_id attempt producer_commit main_artifact legacy_artifact records_artifact` for the frozen
# Android producer. One helper, used by plan, download and verify, so the three cannot disagree
# about which run, which commit and which artifact name the Android payload has - the failure an
# independent recheck found was exactly that: the plan named the tag run's artifact while the
# downloader fetched the producer's.
binding_android_fields() {
  local binding="$1"
  [ -f "$binding" ] || return 1
  command -v python3 >/dev/null 2>&1 || return 1
  python3 - "$binding" <<'PY'
import json, sys
b = json.load(open(sys.argv[1], encoding="utf-8"))
p = b["producer"]
# run_id attempt commit main legacy records - the attempt matters: a producer that was re-run is a
# different artifact set, and the binding names one attempt.
print(p["run_id"], p.get("run_attempt", ""), p["commit"],
      p["artifacts"][0]["artifact"], p["artifacts"][1]["artifact"], p["manifest"]["artifact"])
PY
}

cmd_plan() {
  local repo="" sha="" out="" interval=30 timeout=5400 binding=""
  local apple_run_id="" apple_run_attempt=1
  local b_run="" b_attempt="" b_commit="" b_main="" b_legacy="" b_records=""
  while [ "$#" -gt 0 ]; do
    case "$1" in
      --repo) repo="${2:-}"; shift 2 ;;
      --sha) sha="${2:-}"; shift 2 ;;
      --out) out="${2:-}"; shift 2 ;;
      --interval) interval="${2:-}"; shift 2 ;;
      --timeout) timeout="${2:-}"; shift 2 ;;
      --apple-run-id) apple_run_id="${2:-}"; shift 2 ;;
      --apple-run-attempt) apple_run_attempt="${2:-}"; shift 2 ;;
      --binding) binding="${2:-}"; shift 2 ;;
      *) die "plan: unknown argument '$1'" ;;
    esac
  done
  [ -n "$repo" ] || die "plan: --repo is required"
  [ -n "$sha" ] || die "plan: --sha is required"
  [ -n "$out" ] || die "plan: --out is required"
  case "$interval" in ''|*[!0-9]*) die "plan: --interval must be a whole number of seconds" ;; esac
  case "$timeout" in ''|*[!0-9]*) die "plan: --timeout must be a whole number of seconds" ;; esac
  if [ -n "$apple_run_id" ]; then
    [[ "$apple_run_id" =~ ^[1-9][0-9]*$ && "$apple_run_attempt" =~ ^[1-9][0-9]*$ ]] || die "plan: invalid Apple run ID/attempt"
    [[ " ${TARGET_WORKFLOWS[*]} " == *" .github/workflows/client-apple.yml "* ]] || die "plan: pinning Apple requires RELEASE_EXTRA_PLATFORMS=true"
  fi

  mkdir -p "$(dirname "$out")"
  : > "$out"

  local deadline=$(( $(date +%s) + timeout ))
  local wf wfid newest pending actual_attempt
  while :; do
    : > "$out"
    pending=0
    for wf in "${TARGET_WORKFLOWS[@]}"; do
      wfid="$(resolve_workflow_id "$repo" "$wf")"
      local expected_sha="$sha"
      # Reset per iteration. `local` is function-scoped in bash, so the Android row's `b_main`
      # otherwise survives into the next target and re-points its payload artifact at the AAR.
      b_main=""
      if [ -n "$binding" ] && [ "$wf" = ".github/workflows/android-core-arm64.yml" ]; then
        # The binding is the identity here, so the tag SHA is never queried for an Android run: a
        # tagged recovery has no Android run of its own, and asking for one is what made planning
        # stop before the binding was even read.
        local b_run b_attempt b_commit b_main b_legacy b_records
        read -r b_run b_attempt b_commit b_main b_legacy b_records <<<"$(binding_android_fields "$binding")" || die \
          "plan: --binding was given but '$binding' is not a readable producer binding"
        [ -n "$b_run" ] || die "plan: the binding at '$binding' names no producer run"
        [ -n "$b_attempt" ] || die "plan: the binding at '$binding' names no producer attempt"
        local producer_attempt
        producer_attempt="$(gh api "repos/$repo/actions/runs/$b_run" --jq .run_attempt)" \
          || die "could not read the bound Android producer attempt"
        [ "$producer_attempt" = "$b_attempt" ] || die \
          "plan: Android producer run $b_run is at attempt $producer_attempt, but the binding names attempt $b_attempt. A re-run is a different artifact set; re-bind deliberately instead of silently taking the newer one."
        note "  android: the binding pins producer run $b_run attempt $b_attempt at $b_commit (artifact '$b_main')"
        newest="$(gh api "repos/$repo/actions/runs/$b_run" \
          --jq '[.id, .run_number, .status, (if (.conclusion // "") == "" then "-" else .conclusion end), .created_at, .html_url, .head_sha, .workflow_id] | @tsv')" \
          || die "could not read the bound Android producer run $b_run"
        expected_sha="$b_commit"
      elif [ "$wf" = ".github/workflows/client-apple.yml" ] && [ -n "$apple_run_id" ]; then
        # Pin the producer the signing Mac used. A newer run for the same core
        # SHA may resolve a different Apple UI or produce different library bytes.
        newest="$(gh api "repos/$repo/actions/runs/$apple_run_id" \
          --jq '[.id, .run_number, .status, (if (.conclusion // "") == "" then "-" else .conclusion end), .created_at, .html_url, .head_sha, .workflow_id] | @tsv')" \
          || die "could not read pinned Apple run $apple_run_id"
        actual_attempt="$(gh api "repos/$repo/actions/runs/$apple_run_id" --jq .run_attempt)" \
          || die "could not read pinned Apple run attempt"
        [ "$actual_attempt" = "$apple_run_attempt" ] || die "Apple run $apple_run_id was re-run (attempt $actual_attempt, expected $apple_run_attempt). Start a new TF publish; do not silently replace its Libbox."
      else
        newest="$(newest_run "$repo" "$wfid" "$sha")"
      fi

      if [ -z "$newest" ]; then
        # Fail fast with something to DO. The old workflow waited 90 minutes for
        # runs that were never going to appear: run 37811184607 sat on "runs: 0"
        # from 16:44:51Z until its deadline at 18:14:55Z.
        die "no run of $wf exists for commit $sha, so there is nothing to release.
      The release attaches artifacts that CI built; it does not build them.
      Request those builds for this commit, then dispatch the release again:
$(for f in "${TARGET_WORKFLOWS[@]}"; do printf '        gh workflow run %s --repo %s --ref %s\n' "$(basename "$f")" "$repo" "$sha"; done)"
      fi

      local rid rnum status conclusion created url rsha rwfid
      IFS=$'\t' read -r rid rnum status conclusion created url rsha rwfid <<<"$newest"
      if [ "$wf" = ".github/workflows/client-apple.yml" ] && [ -n "$apple_run_id" ]; then
        [ "$rid" = "$apple_run_id" ] || die "the API returned a different Apple run ($rid, expected $apple_run_id)"
      fi

      # Defence in depth: the query filtered by SHA server-side, and every row is
      # checked again here, so a wrong artifact source cannot reach the release.
      # The shape checks catch a shifted parse (see newest_run) before the values
      # are compared, so the failure names the real problem.
      [[ "$rwfid" =~ ^[0-9]+$ ]] || die "could not read the workflow id of the newest run of $wf (got '$rwfid'); the API row was not in the expected shape:
      $newest"
      [[ "$rsha" =~ ^[0-9a-f]{40}$ ]] || die "could not read the commit of the newest run of $wf (got '$rsha'); the API row was not in the expected shape:
      $newest"
      [ "$rsha" = "$expected_sha" ] || die "the run of $wf reports head_sha $rsha, not $expected_sha"
      [ "$rwfid" = "$wfid" ] || die "the newest run of $wf reports workflow_id $rwfid, not $wfid"

      if is_in_flight "$status"; then
        note "  $wf: run $rid is $status - waiting up to ${timeout}s (every ${interval}s)"
        note "        $url"
        pending=$((pending + 1))
        continue
      fi
      if [ "$status" != "completed" ]; then
        die "the newest run of $wf for $sha is in unexpected status '$status' (run $rid). $url"
      fi
      case "$conclusion" in
        success) ;;
        skipped)
          die "the newest run of $wf for $sha was SKIPPED (run $rid). A skipped workflow did not verify anything, so it cannot gate a release. $url" ;;
        *)
          die "the newest run of $wf for $sha did not succeed: conclusion=$conclusion (run $rid). Re-run it and dispatch the release again. $url" ;;
      esac

      # The ninth column is the EXACT name of the artifact holding this product's public
      # payload. `download` reads it back so selection is an identity rather than a search.
      local row_sha="$expected_sha" artifact
    artifact="$(payload_artifact "$wf" "$row_sha")"
    # A bound producer names its own payload artifact; deriving it from the commit happens to agree
    # only while the name is the default `android-core-arm64-<commit>`. A binding that used any other
    # name would have had plan publish one name while download fetched another.
    if [ -n "${b_main:-}" ]; then
      artifact="$b_main"
    fi
    printf '%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n' \
        "$wf" "$wfid" "$rid" "$rnum" "$status" "$conclusion" "$row_sha" "$url" \
        "$artifact" >> "$out"
      note "  $wf: selected run $rid (#$rnum) $conclusion  payload artifact $artifact  $url"
    done

    [ "$pending" -eq 0 ] && break

    if [ "$(date +%s)" -ge "$deadline" ]; then
      die "timed out after ${timeout}s waiting for ${pending} of ${#TARGET_WORKFLOWS[@]} product workflow(s) on $sha to finish. The runs above are still going; check them and dispatch the release again."
    fi
    sleep "$interval"
  done

  local lines
  lines="$(grep -c . "$out" || true)"
  [ "$lines" -eq "${#TARGET_WORKFLOWS[@]}" ] || die \
    "the release plan has $lines row(s), expected ${#TARGET_WORKFLOWS[@]}. Refusing to release a partial product."

  note "PASS: every product workflow succeeded for $sha"
}

# ---------------------------------------------------------------------------
# evidence
# ---------------------------------------------------------------------------
#
# Resolves the REQUIRED EVIDENCE gates at the candidate SHA and proves each one succeeded.
#
# # Why this is a separate command from `plan`
#
# `plan` answers "which run produced each product artifact". This answers a different question -
# "was the source and the release tooling PROVED at this commit" - and the two have different
# members: evidence gates are workflows that produce no release artifact at all. Folding them into
# `plan`'s table would make one file answer two questions, and `plan`'s row count is a contract
# (it must equal TARGET_WORKFLOWS, and the 92-case suite asserts the exact run ids it contains).
# A separate output keeps both contracts intact.
#
# # Why the release needs this
#
# Before this, a candidate SHA could be released with Verify cancelled by a later push and
# Release Contract Verification never dispatched, because nothing in the release path named
# either of them. The product workflows were required; the gates that prove the source and the
# tooling were not. This closes that: the plan phase now fails if either gate is missing or not
# successful at exactly this commit.
#
# # Selection semantics
#
# Deliberately the same as `newest_run`'s, because two selectors that disagree are how a release
# ends up judged by rules it was not built under:
#
#   newest exact-SHA run wins;  newest not success -> FAIL;  never fall back to an older green.
#
# The retired second authority (`verify-release-acceptance.sh`) chose differently - it scanned the
# admissible runs and took the first that was `success`, so an older green could satisfy it while a
# newer run at the same commit had failed. That is the opposite of the rule here, and it is one
# reason it is the wrong script to be the release's authority.
#
# # Per-job verification
#
# A run can be `success` while one of its jobs was skipped, and a skipped job proves nothing. So
# every job of every evidence run must be `completed` and `success`. `neutral` is accepted for a
# job explicitly listed by the workflow as optional, because that is what `continue-on-error`-free
# optional steps report; everything else - skipped, cancelled, timed_out, failure - is a FAIL.

# job_conclusions <repo> <run id>
#
# Prints one TAB-separated "name<TAB>status<TAB>conclusion" row per job. Fails closed: an
# unreadable job list is not a green one.
job_conclusions() {
  local repo="$1" rid="$2" rows
  if ! rows="$(gh api "repos/$repo/actions/runs/$rid/jobs?per_page=100" \
      --jq '.jobs[] | [.name, .status, (.conclusion // "-")] | @tsv')"; then
    die "cannot read the jobs of run $rid. An unreadable answer is not a green one."
  fi
  printf '%s\n' "$rows"
}

cmd_evidence() {
  local repo="" sha="" out="" interval=30 timeout=5400
  while [ "$#" -gt 0 ]; do
    case "$1" in
      --repo) repo="${2:-}"; shift 2 ;;
      --sha) sha="${2:-}"; shift 2 ;;
      --out) out="${2:-}"; shift 2 ;;
      --interval) interval="${2:-}"; shift 2 ;;
      --timeout) timeout="${2:-}"; shift 2 ;;
      *) die "evidence: unknown argument '$1'" ;;
    esac
  done
  [ -n "$repo" ] || die "evidence: --repo is required"
  [ -n "$sha" ] || die "evidence: --sha is required"
  [ -n "$out" ] || die "evidence: --out is required"
  case "$interval" in ''|*[!0-9]*) die "evidence: --interval must be a whole number of seconds" ;; esac
  case "$timeout" in ''|*[!0-9]*) die "evidence: --timeout must be a whole number of seconds" ;; esac
  [ "${#REQUIRED_EVIDENCE[@]}" -gt 0 ] || die \
    "evidence: REQUIRED_EVIDENCE is empty, so this command would prove nothing. That is a defect in the release contract, not a release condition."

  mkdir -p "$(dirname "$out")"
  : > "$out"

  local deadline=$(( $(date +%s) + timeout ))
  local wf wfid newest pending
  while :; do
    : > "$out"
    pending=0
    for wf in "${REQUIRED_EVIDENCE[@]}"; do
      wfid="$(resolve_workflow_id "$repo" "$wf")"
      newest="$(newest_run "$repo" "$wfid" "$sha")"

      if [ -z "$newest" ]; then
        # Fail fast, exactly as `plan` does for a product workflow: a gate that was never run at
        # this commit is not going to appear while the release waits.
        die "no run of $wf exists for commit $sha, so the source/tooling evidence for this
      release is absent. The release publishes bytes CI already proved; it does not prove them.
      Dispatch the gate for this commit, then dispatch the release again:
        gh workflow run $(basename "$wf") --repo $repo --ref $sha"
      fi

      local rid rnum status conclusion url rsha rwfid
      IFS=$'\t' read -r rid rnum status conclusion _ url rsha rwfid <<<"$newest"

      [[ "$rwfid" =~ ^[0-9]+$ ]] || die "could not read the workflow id of the newest run of $wf (got '$rwfid'); the API row was not in the expected shape:
      $newest"
      [[ "$rsha" =~ ^[0-9a-f]{40}$ ]] || die "could not read the commit of the newest run of $wf (got '$rsha'); the API row was not in the expected shape:
      $newest"
      [ "$rsha" = "$sha" ] || die "the newest run of $wf reports head_sha $rsha, not $sha"
      [ "$rwfid" = "$wfid" ] || die "the newest run of $wf reports workflow_id $rwfid, not $wfid"

      if is_in_flight "$status"; then
        note "  $wf: run $rid is $status - waiting up to ${timeout}s (every ${interval}s)"
        note "        $url"
        pending=$((pending + 1))
        continue
      fi
      if [ "$status" != "completed" ]; then
        die "the newest run of $wf for $sha is in unexpected status '$status' (run $rid). $url"
      fi
      case "$conclusion" in
        success) ;;
        skipped)
          die "the newest run of $wf for $sha was SKIPPED (run $rid). A skipped gate did not prove anything, so it cannot gate a release. $url" ;;
        *)
          die "the newest run of $wf for $sha did not succeed: conclusion=$conclusion (run $rid). Re-run it and dispatch the release again. $url" ;;
      esac

      # Every job, not just the run. A run is `success` with a skipped job, and a skipped job
      # proves nothing about the fact this gate exists for.
      local job name jstatus jconclusion bad=""
      while IFS=$'\t' read -r name jstatus jconclusion; do
        [ -n "$name" ] || continue
        if [ "$jstatus" != "completed" ]; then
          bad="${bad}${name} (${jstatus})"$'\n'
        elif [ "$jconclusion" != "success" ] && [ "$jconclusion" != "neutral" ]; then
          bad="${bad}${name} (${jconclusion})"$'\n'
        fi
      done < <(job_conclusions "$repo" "$rid")
      if [ -n "$bad" ]; then
        die "run $rid of $wf succeeded, but not every job in it did:
$(printf '      %s\n' $bad)      A run whose job was skipped or failed did not prove the fact this gate exists for.
      $url"
      fi

      printf '%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n' \
        "$wf" "$wfid" "$rid" "$rnum" "$status" "$conclusion" "$sha" "$url" >> "$out"
      note "  $wf: evidence run $rid (#$rnum) $conclusion, every job successful  $url"
    done

    [ "$pending" -eq 0 ] && break

    if [ "$(date +%s)" -ge "$deadline" ]; then
      die "timed out after ${timeout}s waiting for ${pending} of ${#REQUIRED_EVIDENCE[@]} required evidence gate(s) on $sha to finish."
    fi
    sleep "$interval"
  done

  local lines
  lines="$(grep -c . "$out" || true)"
  [ "$lines" -eq "${#REQUIRED_EVIDENCE[@]}" ] || die \
    "the evidence plan has $lines row(s), expected ${#REQUIRED_EVIDENCE[@]}. Refusing to release on partial evidence."

  note "PASS: every required evidence gate succeeded, every job included, for $sha"
}

# ---------------------------------------------------------------------------
# download
# ---------------------------------------------------------------------------

cmd_download() {
  local repo="" plan="" dir="" evidence_dir="" binding=""
  while [ "$#" -gt 0 ]; do
    case "$1" in
      --repo) repo="${2:-}"; shift 2 ;;
      --plan) plan="${2:-}"; shift 2 ;;
      --dir) dir="${2:-}"; shift 2 ;;
      # Where a producer's separated EVIDENCE artifact goes. Deliberately a different tree from
      # --dir: the payload tree is what becomes the published tarballs, and the whole point of
      # the split is that evidence must never be able to reach it.
      --evidence-dir) evidence_dir="${2:-}"; shift 2 ;;
      # Tagged recovery: the Android payload is the FROZEN PRODUCER's bytes, which live in that
      # run, not in the tag's run and not under the tag's SHA in their artifact name. Without this
      # the recovery path can only fail the binding check - safe, but it cannot ship Android at all.
      --binding) binding="${2:-}"; shift 2 ;;
      *) die "download: unknown argument '$1'" ;;
    esac
  done
  [ -n "$repo" ] || die "download: --repo is required"
  [ -n "$plan" ] || die "download: --plan is required"
  [ -n "$dir" ] || die "download: --dir is required"
  [ -s "$plan" ] || die "download: the release plan '$plan' is empty; nothing was verified for this commit"
  if [ -n "$evidence_dir" ]; then
    rm -rf "$evidence_dir"
    mkdir -p "$evidence_dir"
  fi

  rm -rf "$dir"
  mkdir -p "$dir"

  local rows=0
  local wf wfid rid rnum status conclusion sha url artifact evidence dest subdirs files row
  local bound_run="" bound_attempt="" bound_commit="" bound_main="" bound_legacy="" bound_records=""
  while IFS= read -r row; do
    [ -n "$row" ] || continue
    # See newest_run: an empty field would shift the rest of the row, and here that
    # would mean downloading a run that was never verified. awk counts an empty
    # field where `read` would silently consume it.
    #
    # Nine fields: the first eight are the run identity, the ninth is the payload artifact name.
    # A plan written before the ninth column existed is refused rather than guessed at, because
    # a plan is an input like any other and "the field is missing so I will search instead" is
    # how a release ends up publishing bytes it never identified.
    [ "$(printf '%s' "$row" | awk -F'\t' '{print NF}')" -eq 9 ] || die \
      "the release plan has a malformed row (expected 9 fields: run identity plus the payload
      artifact name). Re-run 'plan' with this version of the gate:
      $row"
    IFS=$'\t' read -r wf wfid rid rnum status conclusion sha url artifact <<<"$row"
    # The android row is re-pointed at the frozen producer when a binding is supplied.
    if [ -n "$binding" ] && [ "$wf" = ".github/workflows/android-core-arm64.yml" ]; then
      bound_run=""; bound_commit=""; bound_main=""; bound_legacy=""; bound_records=""
      read -r bound_run bound_attempt bound_commit bound_main bound_legacy bound_records <<<"$(binding_android_fields "$binding")" || die \
        "download: --binding was given but '$binding' is not a readable producer binding"
      [ -n "$bound_run" ] || die "the binding at $binding names no producer run; it is not the file this gate reads"
      note "android: the binding pins producer run $bound_run at $bound_commit; downloading that instead of run $rid"
      rid="$bound_run"
      artifact="$bound_main"
      sha="$bound_commit"
    fi
    [ -n "$artifact" ] || die "the release plan names no payload artifact for $wf. Refusing to guess which artifact to publish."
    binary="$(target_field "$wf" binary)"
    # One directory per product, named for the binary it must contain, so a
    # second run of the other workflow can never overwrite this one.
    dest="$dir/$binary"
    mkdir -p "$dest"
    note "downloading run $rid ($wf) artifact '$artifact' -> $dest"
    # EXACT NAME, no `--dir` sweep. `gh run download <id> --dir` fetches every artifact of the
    # run and the old code then required exactly one directory to appear - a shape assumption
    # that a producer adding a second artifact (which Android now does) turns into a hard
    # failure, and that a producer RENAMING its artifact turns into a silent mismatch.
    # NOT wrapped in `|| true`: a download that failed leaves the artifact unverified, and an
    # unverified artifact must not be publishable.
    # `gh run download --name X --dir D` extracts the artifact's CONTENTS into D. It does not
    # create a D/X directory: the zip GitHub stores an artifact as holds the payload files at its
    # top level, and gh unpacks it into the destination as given. Every consumer downstream -
    # `verify`, `flatten`, `check-upload` - addresses the payload as `$dir/$binary/$artifact`, so
    # `download` MATERIALISES that directory here rather than the gate being rewritten around a
    # layout it cannot produce.
    #
    # The previous assertion required exactly one subdirectory named after the artifact, directly
    # after the download. Against the real API that was unsatisfiable from the day it was written,
    # and it survived because the test suite's mock gh fabricated `D/X/` with shutil.copytree - so
    # the mock and the gate agreed with each other and neither agreed with GitHub. The release had
    # never been executed, so nothing noticed until the dry run:
    #
    #     FAIL: downloading artifact 'linux-amd64-<sha>' of run <id> produced 0 directories
    #           in release-assets/sing-box-linux-amd64, expected exactly 1.
    #
    # Unpacking into a scratch directory and renaming it is deliberate rather than downloading
    # straight into `$dest/$artifact`: a rename cannot leave the payload half-written under the name
    # the contract publishes, and it keeps the "did anything unexpected land here" check below
    # meaningful by failing BEFORE the rename when the download produced a different shape.
    scratch="$dest/.unpack-$$"
    rm -rf "$scratch"
    mkdir -p "$scratch"
    if ! gh run download "$rid" --repo "$repo" --name "$artifact" --dir "$scratch"; then
      rm -rf "$scratch"
      die "gh run download failed for run $rid ($wf), artifact '$artifact'. $binary is NOT verified; refusing to continue.
      If the run predates the artifact naming this contract expects, re-dispatch that workflow."
    fi
    files="$(find "$scratch" -type f | wc -l | tr -d ' ')"
    [ "$files" -gt 0 ] || {
      rm -rf "$scratch"
      die "run $rid artifact '$artifact' downloaded no files. The download reported success, so this is not the payload the artifact contract describes."
    }
    subdirs="$(find "$scratch" -mindepth 1 -maxdepth 1 -type d | wc -l | tr -d ' ')"
    [ "$subdirs" -eq 0 ] || {
      rm -rf "$scratch"
      die "run $rid artifact '$artifact' unpacked $subdirs director(y/ies) at its top level, expected the payload's files. One artifact, one payload."
    }
    rm -rf "$dest/$artifact"
    mv "$scratch" "$dest/$artifact"

    # The producer's separated evidence, when it declares one. It goes to its own tree and is
    # NOT part of the payload staging, so no later step can publish it by accident.
    evidence="$(evidence_artifact "$wf" "$sha")"
    # A bound producer names its own records artifact; deriving it from the SHA is what split the
    # identity when a binding used a different artifact name.
    if [ -n "$binding" ] && [ "$wf" = ".github/workflows/android-core-arm64.yml" ]; then
      evidence="$bound_records"
    fi
    if [ -n "$evidence" ]; then
      [ -n "$evidence_dir" ] || die \
        "$wf separates its payload from its evidence (artifact '$evidence'), but download was not given --evidence-dir. Refusing to silently drop the evidence."
      note "downloading run $rid ($wf) evidence '$evidence' -> $evidence_dir"
      # Same layout rule, and the same materialisation, as the payload above.
      scratch="$evidence_dir/.unpack-$$"
      rm -rf "$scratch"
      mkdir -p "$scratch"
      if ! gh run download "$rid" --repo "$repo" --name "$evidence" --dir "$scratch"; then
        rm -rf "$scratch"
        die "gh run download failed for run $rid ($wf), evidence artifact '$evidence'. The payload is verified but its build records are not; refusing to continue."
      fi
      rm -rf "$evidence_dir/$evidence"
      mv "$scratch" "$evidence_dir/$evidence"
    fi

    rows=$((rows + 1))
  done < "$plan"

  [ "$rows" -eq "${#TARGET_WORKFLOWS[@]}" ] || die \
    "downloaded $rows run(s), expected ${#TARGET_WORKFLOWS[@]}"
  note "PASS: downloaded the exact payload artifact of $rows verified run(s)"
}

# ---------------------------------------------------------------------------
# desktop
# ---------------------------------------------------------------------------
#
# Stages the Windows desktop installer for the release.
#
# Unlike the four tarball products, the desktop workflow is dispatch-only and produces a
# signed-test installer that is NOT a tarball, so it cannot go through the plan/download
# pair: there is no run to select before one has been dispatched. It is therefore required
# to already have a successful run on the commit being released, and this step finds it,
# waits for it if it is still going, downloads it and stages the artifact directory.
#
# Two things are deliberately NOT done here:
#
#   * the workflow is not dispatched. A release that starts a 90-minute Windows build as a
#     side effect of being published is a release whose inputs were not reviewed; the run
#     is required to exist, and the failure message says which command produces one.
#   * the artifact directory is not filtered. The whole thing is staged, because the build
#     record has to be read to prove the installer's core, and `check-upload` is what keeps
#     the record out of the published set.

DESKTOP_WORKFLOW=".github/workflows/client-desktop-windows.yml"

cmd_desktop() {
  local repo="" sha="" out="" interval=30 timeout=5400 v=""
  while [ "$#" -gt 0 ]; do
    case "$1" in
      --repo) repo="${2:-}"; shift 2 ;;
      --sha) sha="${2:-}"; shift 2 ;;
      --out) out="${2:-}"; shift 2 ;;
      --interval) interval="${2:-}"; shift 2 ;;
      --timeout) timeout="${2:-}"; shift 2 ;;
      *) die "desktop: unknown argument '$1'" ;;
    esac
  done
  [ -n "$repo" ] || die "desktop: --repo is required"
  [ -n "$sha" ] || die "desktop: --sha is required"
  [ -n "$out" ] || die "desktop: --out is required"

  local wfid
  wfid="$(resolve_workflow_id "$repo" "$DESKTOP_WORKFLOW")"

  rm -rf "$out"
  mkdir -p "$out"

  local started now elapsed row rid rnum status conclusion created url head_sha rwfid
  started="$(date +%s)"
  while :; do
    row="$(newest_run "$repo" "$wfid" "$sha")"
    if [ -z "$row" ]; then
      die "no run of $DESKTOP_WORKFLOW exists for $sha, so there is no verified Windows installer to publish.
      Dispatch it first, then re-run this release:
        gh workflow run client-desktop-windows.yml --repo $repo \\
          -f core_sha=$sha -f core_version=<version> -f tooling_sha=$sha
      tooling_sha must equal core_sha: the candidate carries the tooling that builds and
      judges it, and the workflow refuses a dispatch where the two differ.
      A release that silently omitted the installer would still publish, which is why this is fatal."
    fi
    [ "$(printf '%s' "$row" | awk -F'\t' '{print NF}')" -eq 8 ] || die \
      "the API returned a desktop run row with the wrong number of fields:
      $row"
    IFS=$'\t' read -r rid rnum status conclusion created url head_sha rwfid <<<"$row"

    if ! is_in_flight "$status"; then
      break
    fi
    now="$(date +%s)"
    elapsed=$((now - started))
    if [ "$elapsed" -ge "$timeout" ]; then
      die "timed out after ${timeout}s waiting for the desktop run on $sha.
      run $rid is still '$status': $url"
    fi
    note "waiting for desktop run $rid (status $status) on $sha; ${elapsed}s elapsed"
    sleep "$interval"
  done

  [ "$head_sha" = "$sha" ] || die \
    "desktop run $rid is for $head_sha, but this release is $sha."
  case "$conclusion" in
    success) ;;
    *) die "the desktop run for $sha concluded '$conclusion', not success.
      run $rid: $url
      An unverified installer must not be published." ;;
  esac

  # The run uploads TWO artifacts: the installer, and the build records alongside it. They
  # have to be separated here because only the installer is a deliverable - the record is
  # read to prove the installer's core and must NOT be published.
  #
  # The artifact carrying the installer is selected by SHAPE, not by version. On v0.1.6 the
  # artifact is named `jiejiebox-windows-x64-0.1.5-signed-test` while the installer inside it
  # is `Jiejiebox-v0.1.6-windows-x64.exe` and the release is v0.1.6: the artifact name is a
  # third carrier of the version and it was stale. Matching on the version would therefore
  # have found nothing at all on the release this code was written for, which is simply how
  # it was found - by running it against v0.1.6 rather than against a fixture.
  local listing row aname aexpired
  listing="$(gh api "repos/$repo/actions/runs/$rid/artifacts?per_page=100" \
    --jq '.artifacts[] | [.name, (.expired|tostring)] | @tsv')" || die \
    "cannot list the artifacts of desktop run $rid. An unreadable answer is not a green one."

  local installer_artifact="" records_artifact=""
  # Read line by line with the tab as the field separator. `for row in $listing` would split
  # a TSV row into its two words and mispair a name with the next row's expiry.
  while IFS=$'\t' read -r aname aexpired; do
    [ -n "$aname" ] || continue
    case "$aexpired" in
      true) die "desktop artifact '$aname' on run $rid has expired. Expired artifacts cannot be released." ;;
    esac
    case "$aname" in
      *-signed-test) installer_artifact="$aname" ;;
      *build-records*) records_artifact="$aname" ;;
    esac
  done < <(printf '%s\n' "$listing")

  [ -n "$installer_artifact" ] || die "desktop run $rid has no *-signed-test artifact. Artifacts found:
$(printf '      %s\n' $listing)"
  [ -n "$records_artifact" ] || die "desktop run $rid has no *build-records* artifact, so the installer's core cannot be proven. A name is not provenance. Artifacts found:
$(printf '      %s\n' $listing)"

  # The installer is staged in the layout the release publishes: inside a directory named
  # after the artifact, so the run's structure survives into the staging area and the
  # allowlist below has one directory to reason about. The records are kept APART, because
  # they are read and then discarded - putting them here would make them publishable.
  #
  # `$out.records` is a sibling of `$out`, so the two trees stay obviously paired and the
  # records never sit inside the directory the release is built from.
  local records_dir="${out}.records"
  # Removed, then both trees created: the download writes into them, so a leftover tree from
  # an earlier run must not be able to satisfy the checks below.
  rm -rf "$out" "$records_dir"
  # The `note` on the next line was a second command on the `mkdir` line, which is why it had
  # stopped printing; split, so the log says what is about to be downloaded.
  mkdir -p "$out" "$records_dir"
  note "downloading desktop artifact '$installer_artifact' from run $rid"
  if ! gh run download "$rid" --repo "$repo" --name "$installer_artifact" --dir "$out"; then
    die "gh run download failed for '$installer_artifact' on desktop run $rid. The installer is NOT verified; refusing to continue."
  fi
  note "downloading desktop artifact '$records_artifact' from run $rid (read, never published)"
  if ! gh run download "$rid" --repo "$repo" --name "$records_artifact" --dir "$records_dir"; then
    die "gh run download failed for '$records_artifact' on desktop run $rid. Without the build record the installer's core cannot be proven; refusing to continue."
  fi

  # Make the staging layout the one the next check and release.yml both declare: the installer
  # inside a directory named after the artifact it came in.
  #
  # Both shapes have to be accepted, and neither is hypothetical. This suite's mock copies the
  # artifact into a directory of its own name - "`gh run download --name` nests everything one
  # level down", in the words of the test that asserts it - while the v0.1.7 run left
  # `release-desktop` holding the installer directly, with no directory under it, which is what
  # the check below rejected. Written for the runner alone this step is a no-op in the fixture;
  # written for the fixture alone it is a no-op on the runner and the release dies unstaged.
  #
  # So the installer is LOCATED rather than assumed: searched for anywhere under $out, required
  # to number exactly one, and moved into the artifact-named directory only when it is not
  # already there. Exactly one copy is required because a second is precisely what the
  # allowlist below exists to reject, and it is better named here than three steps later.
  #
  # `find` is deliberately not piped into `head`: this script runs under `set -o pipefail`, and
  # a `head` that exits after one line can leave find writing into a closed pipe, which would
  # fail the assignment for a reason that has nothing to do with the artifact.
  local nested="$out/$installer_artifact" installer_path found_installers installer_count
  mkdir -p "$nested"
  found_installers="$(find "$out" -type f -name 'Jiejiebox-v*-windows-x64.exe')"
  installer_count="$(printf '%s\n' "$found_installers" | grep -c . || true)"
  [ "$installer_count" -eq 1 ] || die \
    "the desktop artifact '$installer_artifact' yielded $installer_count copies of
      Jiejiebox-v*-windows-x64.exe under $out, expected exactly 1. This step stages one
      installer, and a second copy is exactly what the public allowlist would reject later."
  installer_path="$found_installers"
  if [ "$installer_path" != "$nested/$(basename "$installer_path")" ]; then
    mv "$installer_path" "$nested/"
  fi
  # Whatever else the download left beside the artifact directory would reach the allowlist as
  # a stray file, so it is reported rather than silently dropped.
  local leftover
  leftover="$(find "$out" -mindepth 1 -maxdepth 1 -not -name "$installer_artifact")"
  [ -z "$leftover" ] || die \
    "the staging directory holds more than the installer's own artifact directory:
$(printf '      %s\n' $leftover)
      Only the installer is a public deliverable, so this is refused rather than pruned."

  local subdirs files
  subdirs="$(find "$out" -mindepth 1 -maxdepth 1 -type d | wc -l | tr -d ' ')"
  [ "$subdirs" -eq 1 ] || die \
    "desktop artifact '$installer_artifact' produced $subdirs directories in $out, expected exactly 1."
  files="$(find "$out" -type f | wc -l | tr -d ' ')"
  [ "$files" -gt 0 ] || die "desktop artifact '$installer_artifact' downloaded no files into $out"
  files="$(find "$records_dir" -type f -name 'BUILD-INFO-WINDOWS-DESKTOP-*.txt' | wc -l | tr -d ' ')"
  [ "$files" -ge 1 ] || die \
    "desktop artifact '$records_artifact' carries no BUILD-INFO-WINDOWS-DESKTOP-*.txt under $records_dir, so the installer cannot be attributed to a core. Refusing to continue."
  note "PASS: desktop run $rid staged ($(find "$out" -type f | wc -l | tr -d ' ') file(s)); records in $records_dir"
}

# ---------------------------------------------------------------------------
# macos-dmg
# ---------------------------------------------------------------------------
#
# Stages the macOS DMG, which is a public deliverable and not a tarball product.
#
# # Where it comes from
#
# The `macos` job of client-apple.yml builds the image with `build-macos-dmg.sh` - unsigned, because
# the job runs with `CODE_SIGNING_ALLOWED=NO` and `APPLE_SIGNING_MODE=unsigned` - and uploads it as
# ONE artifact named after the image:
#
#     jiejiebox-macos-arm64-<version>-<short-sha>-unsigned.dmg
#
# The artifact holds four files: the image, BUILD-INFO-MACOS-APP.txt, SHA256SUMS-MACOS-APP.txt and
# SOURCE-MANIFEST.json. Only the image is a deliverable. The rest is the record that proves which
# commit and which signing mode it came from, and it must never be publishable, so the download is
# split the same way `desktop` splits the installer from its build record.
#
# # Why this is not part of `plan`/`download`
#
# `plan` selects ONE run per target workflow and `download` fetches that target's payload artifact.
# client-apple.yml already has a payload artifact - the Libbox bundle - and a target has exactly one
# in that table. The DMG is a second product of the same workflow, produced by a different job, and
# adding a second "payload artifact" field would make the plan's ninth column mean two things.
#
# # Why the run is chosen by the ARTIFACT, not by the plan's Apple row
#
# The plan's Apple row can be pinned to the run the Mac TestFlight publish followed
# (`--apple-run-id`), and a TestFlight dispatch may legitimately build Libbox only. Selecting the
# DMG from that run would make the DMG - and therefore the release - depend on TestFlight, which is
# exactly the coupling that must not exist. This command therefore finds the NEWEST SUCCESSFUL
# client-apple run at the commit that actually carries the version-named image, and refuses when
# none does. A Libbox-only run is invisible to it, a failed run is never used, and a run still
# building is waited for within the bound.

MACOS_DMG_WORKFLOW=".github/workflows/client-apple.yml"

# dmg_artifact_name_matches <version> <artifact name>
#
# The producer's artifact shape for THIS release version. The commit fragment is deliberately not
# pinned: which commit a run built is proved by the run's head_sha and by the image's own build
# record, and pinning a short-SHA length here would be a second rule for the same fact.
dmg_artifact_name_matches() {
  local version="$1" name="$2"
  case "$name" in
    "jiejiebox-macos-arm64-${version}-"*"-unsigned.dmg") return 0 ;;
  esac
  return 1
}

# dmg_artifact_in_run <repo> <run id> <version>
#
# Prints the one live DMG artifact of that run, or nothing. Fails on two matching artifacts and on
# an expired one: an expired artifact cannot be downloaded, and two images for one version in one
# run is a producer defect this command cannot resolve.
dmg_artifact_in_run() {
  local repo="$1" rid="$2" version="$3" listing name expired matches="" count
  if ! listing="$(gh api "repos/$repo/actions/runs/$rid/artifacts?per_page=100" \
      --jq '.artifacts[] | [.name, (.expired|tostring)] | @tsv')"; then
    die "cannot list the artifacts of client-apple run $rid. An unreadable answer is not a green one."
  fi
  while IFS=$'\t' read -r name expired; do
    [ -n "$name" ] || continue
    dmg_artifact_name_matches "$version" "$name" || continue
    case "$expired" in
      true) die "the macOS DMG artifact '$name' on client-apple run $rid has expired. Expired artifacts cannot be released." ;;
    esac
    matches="${matches}${name}"$'\n'
  done <<<"$listing"
  count="$(printf '%s' "$matches" | grep -c . || true)"
  [ "$count" -le 1 ] || die \
    "client-apple run $rid carries $count macOS DMG artifacts for version $version:
$(printf '      %s\n' $matches)
      One artifact, one image. Refusing to pick one."
  if [ "$count" -eq 1 ]; then printf '%s\n' "$matches"; fi
  return 0
}

# split_dmg_artifact <extracted dir> <staging dir> <artifact name>
#
# One artifact, two audiences. The image is moved into the staging tree under the artifact's name;
# everything else in the artifact is moved into `<staging dir>.records`, a tree `flatten` is never
# pointed at. The same shape `desktop` produces, for the same reason: a build record that is merely
# "not copied" is one forgotten argument away from being published, while a record in another
# directory cannot be reached at all.
split_dmg_artifact() {
  local extracted="$1" out="$2" artifact="$3" records="${2}.records" dmgs count
  dmgs="$(find "$extracted" -type f -name '*.dmg')"
  count="$(printf '%s\n' "$dmgs" | grep -c . || true)"
  [ "$count" -eq 1 ] || die \
    "the macOS DMG artifact '$artifact' yielded $count .dmg file(s), expected exactly one:
$(printf '      %s\n' ${dmgs:-<none>})
      A second image is ambiguity, not a spare: one of them would be published under a name that
      does not describe it."
  [ "$(basename "$dmgs")" = "$artifact" ] || die \
    "the macOS DMG artifact '$artifact' contains '$(basename "$dmgs")'. The workflow names the
      artifact after the image, and the release publishes one file under one name, so the two are
      required to be the same string here rather than reconciled later."
  mkdir -p "$out/$artifact" "$records"
  mv "$dmgs" "$out/$artifact/$artifact"
  find "$extracted" -type f -exec mv {} "$records/" \;
  rm -rf "$extracted"
}

# select_dmg_producer <repo> <sha> <version> <interval> <timeout>
#
# Prints "run-id<TAB>artifact-name" for the newest SUCCESSFUL client-apple run at <sha> that carries
# the image, waiting for in-flight runs within the bound. Fails when none does, and names what is
# missing and how to produce it.
select_dmg_producer() {
  local repo="$1" sha="$2" version="$3" interval="$4" timeout="$5"
  local wfid started rows row rid rnum status conclusion created url rsha rwfid artifact pending now
  wfid="$(resolve_workflow_id "$repo" "$MACOS_DMG_WORKFLOW")"
  started="$(date +%s)"
  while :; do
    if ! rows="$(gh api --paginate \
        "repos/$repo/actions/workflows/$wfid/runs?head_sha=$sha&per_page=100" \
        --jq '.workflow_runs[] | [.id, .run_number, .status, (if (.conclusion // "") == "" then "-" else .conclusion end), .created_at, .html_url, .head_sha, .workflow_id] | @tsv')"; then
      die "the GitHub API query for $MACOS_DMG_WORKFLOW on $sha failed. Refusing to continue: an unreadable answer is not a green one."
    fi
    if [ -z "$rows" ]; then
      die "no run of $MACOS_DMG_WORKFLOW exists for commit $sha, so there is no macOS DMG to publish.
      The release requires the image as a public asset. Dispatch the Apple client for this commit
      with the macOS product enabled, then re-run the release:
        gh workflow run client-apple.yml --repo $repo --ref $sha -f build_macos=true
      A Libbox-only TestFlight dispatch is not a substitute: it produces no DMG."
    fi

    pending=0
    # Newest run first, by run_number, so the selection does not depend on the order the API
    # happens to return. The same rule `plan` uses to pick a product run.
    while IFS= read -r row; do
      [ -n "$row" ] || continue
      [ "$(printf '%s' "$row" | awk -F'\t' '{print NF}')" -eq 8 ] || die \
        "the API returned a client-apple run row with the wrong number of fields:
      $row"
      IFS=$'\t' read -r rid rnum status conclusion created url rsha rwfid <<<"$row"
      [ "$rsha" = "$sha" ] || continue
      if is_in_flight "$status"; then
        pending=$((pending + 1))
        continue
      fi
      # A completed run that is not a success proves nothing about the image, so it is skipped
      # rather than failed on: this selector answers "which run has the image", and a diagnostic
      # run that failed must not decide the release. The product workflows are gated by `plan`,
      # which does refuse a failed newest run.
      if [ "$status" != "completed" ] || [ "$conclusion" != "success" ]; then
        continue
      fi
      artifact="$(dmg_artifact_in_run "$repo" "$rid" "$version")"
      if [ -n "$artifact" ]; then
        printf '%s\t%s\n' "$rid" "$artifact"
        return 0
      fi
    done <<<"$(printf '%s\n' "$rows" | sort -t$'\t' -k2,2nr)"

    now="$(date +%s)"
    if [ "$pending" -eq 0 ]; then
      die "no successful $MACOS_DMG_WORKFLOW run for $sha carries a macOS DMG artifact named
      jiejiebox-macos-arm64-$version-<commit>-unsigned.dmg.
      A run that did not build the macOS product (build_macos=false) cannot supply it. Runs examined:
$(printf '%s\n' "$rows" | grep -c . || true)
      Dispatch the Apple client with the macOS product enabled, then re-run the release:
        gh workflow run client-apple.yml --repo $repo --ref $sha -f build_macos=true"
    fi
    if [ "$now" -ge "$((started + timeout))" ]; then
      die "timed out after ${timeout}s waiting for a $MACOS_DMG_WORKFLOW run on $sha to finish and produce the macOS DMG.
      ${pending} run(s) are still in flight."
    fi
    note "waiting for the macOS DMG; ${pending} client-apple run(s) still building (every ${interval}s)"
    sleep "$interval"
  done
}

cmd_macos_dmg() {
  local repo="" sha="" version="" out="" run="" interval=30 timeout=5400
  while [ "$#" -gt 0 ]; do
    case "$1" in
      --repo) repo="${2:-}"; shift 2 ;;
      --sha) sha="${2:-}"; shift 2 ;;
      --version) version="${2:-}"; shift 2 ;;
      --out) out="${2:-}"; shift 2 ;;
      --run) run="${2:-}"; shift 2 ;;
      --interval) interval="${2:-}"; shift 2 ;;
      --timeout) timeout="${2:-}"; shift 2 ;;
      *) die "macos-dmg: unknown argument '$1'" ;;
    esac
  done
  [ -n "$repo" ] || die "macos-dmg: --repo is required"
  [ -n "$sha" ] || die "macos-dmg: --sha is required"
  [ -n "$version" ] || die "macos-dmg: --version is required"
  [ -n "$out" ] || die "macos-dmg: --out is required"
  [[ "$sha" =~ ^[0-9a-f]{40}$ ]] || die "macos-dmg: --sha must be a full 40-hex commit, got '$sha'"
  case "$version" in
    ''|*[!0-9A-Za-z._+-]*) die "macos-dmg: version '$version' contains characters outside [0-9A-Za-z._+-]" ;;
  esac
  case "$interval" in ''|*[!0-9]*) die "macos-dmg: --interval must be a whole number of seconds" ;; esac
  case "$timeout" in ''|*[!0-9]*) die "macos-dmg: --timeout must be a whole number of seconds" ;; esac
  [ -z "$run" ] || [[ "$run" =~ ^[1-9][0-9]*$ ]] || die "macos-dmg: --run must be a numeric run id"
  apple_is_release_target || die \
    "macos-dmg: the Apple target is not part of this release contract (RELEASE_EXTRA_PLATFORMS is not true), so there is no macOS DMG to stage. Refusing to infer one from another target."

  local rid artifact selection row rsha rwfid url
  if [ -n "$run" ]; then
    # Pinned to an exact run by the caller. `stage-candidate` uses this with the orchestration run,
    # which is still in progress, so success is NOT required here - but the identity is: the run
    # must be this commit's and this workflow's, so a number from another run cannot be substituted.
    if ! row="$(gh api "repos/$repo/actions/runs/$run" \
        --jq '[.id, .run_number, .status, (if (.conclusion // "") == "" then "-" else .conclusion end), .created_at, .html_url, .head_sha, .workflow_id] | @tsv')"; then
      die "macos-dmg: could not read client-apple run $run"
    fi
    [ "$(printf '%s' "$row" | awk -F'\t' '{print NF}')" -eq 8 ] || die \
      "the API returned a run row with the wrong number of fields:
      $row"
    IFS=$'\t' read -r rid _ _ _ _ url rsha rwfid <<<"$row"
    [ "$rsha" = "$sha" ] || die "macos-dmg: run $run is for $rsha, but this release is $sha"
    [ "$rwfid" = "$(resolve_workflow_id "$repo" "$MACOS_DMG_WORKFLOW")" ] || die \
      "macos-dmg: run $run is workflow $rwfid, not $MACOS_DMG_WORKFLOW"
    artifact="$(dmg_artifact_in_run "$repo" "$run" "$version")"
    [ -n "$artifact" ] || die \
      "client-apple run $run carries no macOS DMG artifact named
      jiejiebox-macos-arm64-$version-<commit>-unsigned.dmg. A run that built Libbox only cannot
      supply the macOS installer; dispatch one that built the macOS product."
    rid="$run"
  else
    selection="$(select_dmg_producer "$repo" "$sha" "$version" "$interval" "$timeout")"
    IFS=$'\t' read -r rid artifact <<<"$selection"
  fi

  local records="${out}.records" scratch sum sum_count sum_name
  rm -rf "$out" "$records"
  mkdir -p "$out"
  scratch="$out/.unpack-$$"
  rm -rf "$scratch"
  mkdir -p "$scratch"
  note "downloading client-apple run $rid artifact '$artifact'"
  if ! gh run download "$rid" --repo "$repo" --name "$artifact" --dir "$scratch"; then
    rm -rf "$scratch" "$records"
    die "gh run download failed for client-apple run $rid, artifact '$artifact'. The macOS DMG is NOT staged; refusing to continue."
  fi

  # The producer's own checksum list, read back against the bytes just downloaded. This is the
  # producer half of "the record and the bytes agree"; `verify` repeats it against the staged image
  # so the check survives a copy, and `SHA256SUMS` covers the published file after `flatten`.
  sum="$(find "$scratch" -type f -name 'SHA256SUMS-MACOS-APP*.txt')"
  sum_count="$(printf '%s\n' "$sum" | grep -c . || true)"
  [ "$sum_count" -eq 1 ] || die \
    "the macOS DMG artifact '$artifact' carries $sum_count SHA256SUMS-MACOS-APP*.txt file(s), expected
      exactly 1. Without it the image cannot be checked against the producer's own record, and a
      download that succeeded is not the same claim as a download that landed the right bytes."
  check_sha256_file "$scratch" "$(basename "$sum")" >/dev/null || die \
    "the producer's $(basename "$sum") does not verify the DMG it was downloaded with. The image and
      its record are not the same build."
  sum_name="$(sed -n 's/^[0-9a-f]\{64\}  \.\{0,2\}\([^ ].*\)$/\1/p' "$sum")"
  [ "$sum_name" = "$artifact" ] || die \
    "the producer's $(basename "$sum") names '$sum_name', but the artifact is '$artifact'. The
      record, the artifact and the image are three carriers of one name and they disagree."

  split_dmg_artifact "$scratch" "$out" "$artifact"
  [ -n "$(find "$records" -type f -name 'BUILD-INFO-MACOS-APP*.txt' -print -quit)" ] || die \
    "the macOS DMG artifact '$artifact' carries no BUILD-INFO-MACOS-APP*.txt. Without the build record the image cannot be attributed to a commit or a signing mode, and a name is not provenance."

  local dmg="$out/$artifact/$artifact" size digest
  size="$(wc -c < "$dmg" | tr -d ' ')"
  digest="$(sha256_of "$dmg")"
  note "PASS: macOS DMG staged from client-apple run $rid"
  note "      $artifact  $size bytes  sha256=$digest"
  note "      build record (never published): $records"
}

# ---------------------------------------------------------------------------
# verify
# ---------------------------------------------------------------------------

# check_sha256_file <dir> <sumfile basename>
#
# Actually verifies, in the directory the sumfile describes. `sha256sum -c` on the
# Linux runner, `shasum -a 256 -c` here, so the same check can be run locally.
check_sha256_file() {
  local dir="$1" sum="$2"
  if command -v sha256sum >/dev/null 2>&1; then
    ( cd "$dir" && sha256sum -c "$sum" )
  elif command -v shasum >/dev/null 2>&1; then
    ( cd "$dir" && shasum -a 256 -c "$sum" )
  else
    echo "FAIL: neither sha256sum nor shasum is available to verify $sum" >&2
    return 1
  fi
}

# check_magic <file> <kind>
#
# Reads the architecture out of the FILE, so a binary that is present, hashed and
# documented but built for the wrong platform cannot pass on the strength of its
# name. `od -N` is used rather than `head -c`: an early-exiting reader on the other
# end of a pipe raises SIGPIPE, which `set -o pipefail` reports as a failure.
check_magic() {
  local file="$1" kind="$2" hex
  hex="$(od -An -tx1 -N 20 "$file" | tr -d ' \n')"
  case "$kind" in
    elf-x86-64)
      [ "${hex:0:8}" = "7f454c46" ] || { echo "FAIL: $(basename "$file") is not an ELF file (magic '${hex:0:8}')" >&2; return 1; }
      [ "${hex:36:4}" = "3e00" ] || { echo "FAIL: $(basename "$file") is ELF but not x86-64 (e_machine '${hex:36:4}', want '3e00')" >&2; return 1; }
      ;;
    macho-arm64)
      [ "${hex:0:8}" = "cffaedfe" ] || { echo "FAIL: $(basename "$file") is not a 64-bit little-endian Mach-O (magic '${hex:0:8}')" >&2; return 1; }
      [ "${hex:8:8}" = "0c000001" ] || { echo "FAIL: $(basename "$file") is Mach-O but not arm64 (cputype '${hex:8:8}', want '0c000001')" >&2; return 1; }
      ;;
    pe-amd64)
      python3 - "$file" <<'PY'
import struct, sys
data = open(sys.argv[1], 'rb').read()
if data[:2] != b'MZ' or len(data) < 0x40:
    raise SystemExit(1)
offset = struct.unpack_from('<I', data, 0x3c)[0]
if data[offset:offset + 4] != b'PE\\0\\0' or struct.unpack_from('<H', data, offset + 4)[0] != 0x8664:
    raise SystemExit(1)
PY
      ;;
    aar-arm64)
      local extracted
      extracted="$(mktemp)"
      if ! unzip -p "$file" 'jni/arm64-v8a/libbox.so' >"$extracted" 2>/dev/null; then
        rm -f "$extracted"
        return 1
      fi
      hex="$(od -An -tx1 -N 20 "$extracted" | tr -d ' \n')"
      rm -f "$extracted"
      [ "${hex:0:8}" = "7f454c46" ] && [ "${hex:36:4}" = "b700" ] || return 1
      ;;
    *) echo "FAIL: unknown platform magic '$kind'" >&2; return 1 ;;
  esac
  return 0
}

# check_udif_image <file>
#
# A DMG is a UDIF image: a 512-byte trailer whose first four bytes are 'koly'. This is the cheapest
# structure check that reads the FILE instead of its name, and it works on a host with no hdiutil -
# which is the point. The release gate runs on Linux and must not report having verified an image it
# never opened; `verify-apple-signed-artifact.sh` does the macOS-only half on the Mac that built it.
check_udif_image() {
  local file="$1" size magic
  size="$(wc -c < "$file" | tr -d ' ')"
  [ "$size" -gt 512 ] || { echo "FAIL: $(basename "$file") is $size bytes, too small to be a disk image" >&2; return 1; }
  # `od -j` rather than `tail | od`: a pipeline that ends early raises SIGPIPE, which `pipefail`
  # reports as a failure of the check rather than of the image.
  magic="$(od -An -tx1 -j $((size - 512)) -N 4 "$file" | tr -d ' \n')"
  [ "$magic" = "6b6f6c79" ] || {
    echo "FAIL: $(basename "$file") has no UDIF trailer (last-block magic '${magic}', want '6b6f6c79' = koly), so it is not a disk image" >&2
    return 1
  }
  return 0
}

# count_files <find args...> - prints the number of matches, 0 when there are none.
count_files() {
  local n
  n="$(find "$@" | wc -l | tr -d ' ')"
  printf '%s\n' "$n"
}

# authorized_bound_producer <payload> <variant> <recorded commit> <release sha>
#
# # Why one payload is allowed to be built at a commit that is not the release SHA
#
# The Android AAR cannot be rebuilt at the release commit and still match the client that embeds it.
# `cmd/internal/build_libbox` passes `-X .../constant.Version=<git describe>` into the link, so the
# commit is inside the bytes: the same sources at two kernel commits produce two different AAR
# digests. The Android client records the digests it packages in `libbox.lock.properties`, and that
# lock lives in a repository whose gitlink is committed HERE - so "record the digests, then build at
# the commit that contains them" is a fixed point that does not exist. An independent pre-launch
# review reproduced exactly that as DEP-01, and its recheck showed the release rebuilding a pair the
# lock still rejects.
#
# So the release ships the FROZEN PRODUCER's bytes and authorises them explicitly:
# `release/android-libbox-binding.json` names the producer commit, run, attempt and exact digests,
# the client commit that consumes them, and a digest over the AAR build inputs. This function asks
# that checker whether this payload is authorised. It is not a blanket exemption: the checker also
# requires the client gitlink to be the bound consumer and this tree's AAR source inputs to hash to
# what the producer was built from, so a release that changed the sources still fails here.
authorized_bound_producer() {
  local payload="$1" variant="$2" recorded="$3" release_sha="$4"
  local binding="release/android-libbox-binding.json"
  [ -f "$binding" ] || return 1
  command -v python3 >/dev/null 2>&1 || return 1
  note "    $variant records git_commit $recorded (not the release SHA); asking the binding"
  python3 scripts/ci/android-libbox-binding.py bound-payload \
    --root . --binding "$binding" --payload "$payload" --variant "$variant" \
    --recorded-commit "$recorded" || return 1
  note "    authorized: $variant is the frozen producer's bytes, sanctioned for $release_sha"
  return 0
}

# verify_platform <dir> <sha> <workflow file>
#
# Every requirement is enforced PER PLATFORM. A hash for Linux does not stand in
# for a hash for macOS, which is what the old single loop allowed.
verify_platform() {
  local dir="$1" sha="$2" wf="$3"
  local binary buildinfo magic platform arch
  binary="$(target_field "$wf" binary)"
  buildinfo="$(target_field "$wf" buildinfo)"
  magic="$(target_field "$wf" magic)"
  platform="$(target_field "$wf" platform)"
  arch="$(target_field "$wf" arch)"

  note "--- $platform/$arch ($wf)"

  local n bin sum info
  n="$(count_files "$dir" -type f -name "$binary")"
  [ "$n" -eq 1 ] || die "$binary: found $n copies under $dir, expected exactly 1"
  bin="$(find "$dir" -type f -name "$binary")"

  n="$(count_files "$dir" -type f -name "$binary.sha256")"
  [ "$n" -eq 1 ] || die "$binary.sha256: found $n copies under $dir, expected exactly 1. Every platform must carry its own checksum."
  sum="$(find "$dir" -type f -name "$binary.sha256")"

  n="$(count_files "$dir" -type f -name "$buildinfo")"
  [ "$n" -eq 1 ] || die "$buildinfo: found $n copies under $dir, expected exactly 1"
  info="$(find "$dir" -type f -name "$buildinfo")"

  local bin_dir sum_dir info_dir
  bin_dir="$(dirname "$bin")"
  sum_dir="$(dirname "$sum")"
  info_dir="$(dirname "$info")"
  [ "$bin_dir" = "$sum_dir" ] && [ "$bin_dir" = "$info_dir" ] || die \
    "$binary, $binary.sha256 and $buildinfo are not in the same artifact directory. They must travel together."

  # Empty files are a real failure mode of an interrupted upload.
  local size
  size="$(wc -c < "$bin" | tr -d ' ')"
  [ "$size" -gt 0 ] || die "$binary is empty (0 bytes)"

  check_magic "$bin" "$magic" || die "$binary is not a $platform/$arch executable"

  check_sha256_file "$bin_dir" "$(basename "$sum")" || die \
    "$binary.sha256 does not match $binary. The published checksum would not verify the published binary."

  # The sidecar must name the commit whose bytes these are. A binary from a different commit can
  # share the artifact name, so the recorded commit is what ties the bytes to their producer. It
  # equals the release SHA for every platform that can be rebuilt there; the one payload that
  # cannot be rebuilt there must instead be authorised by the frozen-producer binding.
  local recorded
  recorded="$(sed -n 's/^git_commit:[[:space:]]*//p' "$info")"
  [ -n "$recorded" ] || die "$buildinfo has no git_commit line"
  local bound_variant=""
  case "$(basename "$bin")" in
    libbox.aar)        bound_variant="android-main" ;;
    libbox-legacy.aar) bound_variant="android-legacy" ;;
  esac
  if [ -n "$bound_variant" ] && [ "${REQUIRE_ANDROID_BINDING:-0}" = "1" ]; then
    # Whenever this tree carries a binding, the Android payload is checked against it REGARDLESS of
    # which commit its BUILD-INFO names - not only when that commit differs from the release SHA. A
    # tagged-recovery run rebuilds at the tag's commit, so its BUILD-INFO names the release SHA and
    # the narrower rule accepted bytes the client lock rejects; an independent recheck demonstrated
    # that against a real predecessor build. Which commit produced a payload does not change the
    # question "is this the payload the client lock records".
    #
    # The trigger is REQUIRE_ANDROID_BINDING, set by the two release entry points. A fixture suite
    # that stages a fabricated libbox.aar from the repository root cannot be distinguished from a
    # release by looking at the working directory - the contract suite does exactly that, and a
    # CWD-based trigger made every one of its cases fail. The release paths set the variable; a
    # caller that stages an Android payload without it keeps the older commit rule, which is why
    # both entry points set it explicitly rather than relying on a default.
    authorized_bound_producer "$bin" "$bound_variant" "$recorded" "$sha" || die \
      "$binary is not the payload release/android-libbox-binding.json names. The client lock records different bytes than the release would ship."
  elif [ "$recorded" != "$sha" ]; then
    die "$buildinfo records git_commit $recorded, but the release is verifying $sha. These bytes were built from a different commit."
  fi

  local recorded_platform recorded_arch
  recorded_platform="$(sed -n 's/^platform:[[:space:]]*//p' "$info")"
  recorded_arch="$(sed -n 's/^arch:[[:space:]]*//p' "$info")"
  [ "$recorded_platform" = "$platform" ] || die "$buildinfo records platform '$recorded_platform', expected '$platform'"
  [ "$recorded_arch" = "$arch" ] || die "$buildinfo records arch '$recorded_arch', expected '$arch'"

  # The artifact's own hash, as recorded at build time, must agree with the bytes
  # that were downloaded. This catches a truncated or substituted transfer.
  local recorded_sha actual_sha
  recorded_sha="$(sed -n 's/^artifact_sha256:[[:space:]]*//p' "$info")"
  [ -n "$recorded_sha" ] || die "$buildinfo has no artifact_sha256 line"
  actual_sha="$(sha256_of "$bin")"
  [ "$recorded_sha" = "$actual_sha" ] || die \
    "$buildinfo records artifact_sha256 $recorded_sha, but the downloaded $binary hashes to $actual_sha"

  note "    $binary  $size bytes  sha256=$actual_sha"
  # Name the commit the bytes were actually built from, not the release SHA: when the payload is
  # the frozen producer's, printing $sha here would be the exact conflation this gate exists to stop.
  note "    verified: binary, checksum, build info, platform magic, commit $recorded"
}

# # Why the Apple file set has exactly four names
#
# `Libbox.xcframework.tar.gz` is the payload; `manifest.json` is the machine-readable identity;
# `SHA256SUMS-LIBBOX.txt` is its checksum list; `BUILD-INFO-LIBBOX.txt` is the same facts in prose.
#
# The prose record is redundant for a program and is what a person reads when a release is being
# diagnosed, so it stays. It was ALSO the one name missing from this list on the first runner run,
# and the assertion reported both sides - four found against three wanted - which is why the
# message prints the expected and actual sets rather than only refusing. Narrowing the list to
# match what was there would have green'd the run and quietly dropped a published record, which is
# the failure mode a two-sided assertion exists to make visible.
#
# # The unresolved PRESENT_INVALID proof
#
# `scripts/ci/test-apple-canonical-source.sh` is the harness for the rule below. It is NOT passing
# and is NOT wired into any workflow:
#
#   canonical asset PRESENT, any validation failure -> HARD FAIL, never fall back to Actions
#   canonical asset ABSENT                          -> auto MAY fall back to Actions
#
# Every case currently stops in publish-apple-beta.sh's own preflight with
# `fatal: not a git repository`, before reaching the logic it is meant to test. The status, and
# what was ruled out, is written at the top of that file. Named here so that a reader of the gate
# - which is where the rule lives - knows the rule is implemented but not yet integration-proven.
#
# verify_apple <dir> <sha> <workflow file> <version>
#
# The Apple target is verified by the PRODUCER'S OWN validator, invoked as a subprocess, rather than
# by a second implementation of the same checks living here.
#
# That is a deliberate choice about ownership. `apple-libbox-artifact.sh validate` already owns the
# question "is this Libbox bundle internally consistent and attributable": it owns the manifest
# schema, the identity fields, the digest, and the slice check. A release-side copy of those rules
# would be a second owner of one fact, and the two would drift - which is the failure this whole
# body of work exists to remove. The release contributes the two things only it knows: the commit
# being released, and the release version from the tag.
#
# What this function adds on top is the FILE SET: the artifact directory must hold exactly the
# bundle, its manifest and its checksum list, and nothing else.
verify_apple() {
  local dir="$1" sha="$2" wf="$3" version="$4"
  local kind
  kind="$(target_field "$wf" kind)"
  [ "$kind" = "xcframework-manifest" ] || die "verify_apple called for a '$kind' target; this is a wiring bug"
  [ -n "$version" ] || die \
    "verify: the Apple target needs the release version. It is read from the tag, because the
      artifact's own 'version' field is JJ_ARTIFACT_VERSION and is not the release version."

  note "--- apple/arm64 ($wf)"

  local tarball
  tarball="$(find "$dir" -maxdepth 1 -type f -name 'Libbox.xcframework.tar.gz' -print -quit)"
  [ -n "$tarball" ] || die "$dir holds no Libbox.xcframework.tar.gz"
  [ "$(count_files "$dir" -maxdepth 1 -type f -name 'Libbox.xcframework.tar.gz')" -eq 1 ] || die \
    "$dir holds more than one Libbox.xcframework.tar.gz. Exactly one bundle may be published."

  # The file set is pinned. `manifest.json`, the checksum list and the human-readable build record
  # are the bundle's own records and must travel with it; anything else means the producer uploaded
  # something the release has not been told about.
  #
  # The expected list was wrong on the first run and the failure said so precisely, naming the four
  # files it found against the three it wanted - which is the whole reason the check reports both
  # sides rather than just refusing. BUILD-INFO-LIBBOX.txt is redundant with the manifest for a
  # program, and is exactly what a person reads when a release is being diagnosed; dropping it
  # would have been the wrong way to make this assertion pass.
  local expected actual
  expected="$(printf '%s\n%s\n%s\n%s\n' \
    Libbox.xcframework.tar.gz SHA256SUMS-LIBBOX.txt manifest.json BUILD-INFO-LIBBOX.txt | sort)"
  actual="$(find "$dir" -maxdepth 1 -type f -exec basename {} \; | sort)"
  [ "$actual" = "$expected" ] || die \
    "the Apple artifact holds an unexpected file set.
      expected:
$(printf '        %s\n' $expected)
      actual:
$(printf '        %s\n' $actual)"

  # Delegated, with the release's two facts passed in. Fail-closed: a non-zero exit is a refusal,
  # and the validator's own message is surfaced unchanged so the cause is not paraphrased.
  if ! ./scripts/ci/apple-libbox-artifact.sh validate "$dir" \
        --parent-sha "$sha" --jj-version "$version"; then
    die "the Apple Libbox artifact failed the producer's own validation (see above).
      The release is refusing to publish it. Do not weaken this check to make a release pass;
      re-run the Apple producer for $sha."
  fi
  python3 ./scripts/ci/apple-release.py verify-release \
    --manifest "$dir/manifest.json" \
    --repo "${GITHUB_REPOSITORY:-${RELEASE_REPOSITORY:-}}" \
    --run-id "${RELEASE_APPLE_RUN_ID:-}" \
    --attempt "${RELEASE_APPLE_RUN_ATTEMPT:-}" \
    || die "Apple release identity does not match the TestFlight producer"
  note "    Libbox.xcframework  $(wc -c < "$tarball" | tr -d ' ') bytes  verified by the producer's validator"
}

# verify_desktop <staged dir> <sha> <version>
#
# The desktop installer is verified from the workflow's own build record, not from its
# file name. A name containing the version proves nothing: the v0.1.6 installer was for a
# while produced from a tree whose version literals still said 0.1.5, so the two carriers
# have to be read and compared rather than assumed to agree.
#
# The record is the same BUILD-INFO the desktop workflow writes into its artifact, and it
# is deliberately NOT published - it is read here and left in the staging directory, which
# the public allowlist then refuses to copy.
# verify_desktop <installer tree> <sha> <version> [records dir]
#
# The installer is verified from the workflow's own build record, not from its file name. A
# name containing the version proves nothing: the v0.1.6 installer was produced from a tree
# whose version literals still said 0.1.5, so the two carriers have to be read and compared
# rather than assumed to agree. Its ARTIFACT is named 0.1.5-signed-test for the same reason.
#
# The record and the installer arrive in two different artifacts, so the record's directory
# is a separate argument. It defaults to the installer tree, which is the shape the unit
# fixtures build and the shape a single-artifact producer would have.
verify_desktop() {
  local staged="$1" sha="$2" version="$3" records="${4:-}"
  [ -n "$records" ] || records="$staged"
  local record name expected_name declared_sha declared_version declared_bytes declared_sha256

  # The record is whichever BUILD-INFO-the-desktop-workflow produced; its exact filename
  # carries the version, so it is found rather than guessed. Searched recursively, because a
  # downloaded artifact keeps the directory structure it was uploaded with.
  record="$(find "$records" -type f -name 'BUILD-INFO-WINDOWS-DESKTOP-*.txt' -print -quit)"
  [ -n "$record" ] || die \
    "no BUILD-INFO-WINDOWS-DESKTOP-*.txt under '$records'. Without the build record the installer's core cannot be proven, and a name is not provenance."

  if grep -Eq '^release mode +(candidate|audit)$' "$record"; then
    [ "${ALLOW_DESKTOP_CANDIDATE:-false}" = true ] &&
      grep -Fxq 'release mode      candidate' "$record" ||
      die "desktop artifact requires the candidate promotion path"
  fi

  field() { sed -n "s/^$1[[:space:]]\{1,\}//p" "$record" | head -1; }

  expected_name="Jiejiebox-v${version}-windows-x64.exe"
  name="$(field 'artifact')"
  declared_sha="$(field 'core SHA')"
  declared_version="$(field 'core version')"
  declared_bytes="$(field 'artifact bytes')"
  declared_sha256="$(field 'artifact sha256')"

  [ "$name" = "$expected_name" ] || die \
    "the desktop build record names '$name', but this release publishes '$expected_name'."
  [ "$declared_sha" = "$sha" ] || die \
    "the desktop installer was built from core $declared_sha, but this release is $sha.
      A name containing the version is not provenance; the recorded commit is."
  [ "$declared_version" = "$version" ] || die \
    "the desktop build record says core version '$declared_version', expected '$version'."

  # Searched rather than assumed to sit at the top level: `gh run download --name` keeps the
  # artifact's own directory, so the installer is one level down in a real release.
  local installer
  installer="$(find "$staged" -type f -name "$expected_name" -print -quit)"
  [ -n "$installer" ] || die "the desktop artifact has no $expected_name"

  local actual_bytes actual_sha
  actual_bytes="$(wc -c < "$installer" | tr -d ' ')"
  [ "$actual_bytes" = "$declared_bytes" ] || die \
    "$expected_name is $actual_bytes bytes but the build record says $declared_bytes."
  actual_sha="$(sha256_of "$installer")"
  [ "$actual_sha" = "$declared_sha256" ] || die \
    "$expected_name hashes to $actual_sha but the build record says $declared_sha256.
      The record and the binary are not from the same build."

  note "PASS: desktop $expected_name verified against $declared_sha (version $declared_version)"
}

# verify_macos_dmg <staged dir> <sha> <version> [records dir]
#
# The macOS DMG is verified from the image's own STRUCTURE and from the build record its workflow
# wrote, not from its file name. What is provable here:
#
#   * exactly one image, and its name is the producer's name for THIS version;
#   * non-empty, and a real UDIF image (koly trailer), not a renamed file;
#   * the recorded parent commit is the commit being released, and the recorded version is the
#     release version;
#   * the recorded signing mode is `unsigned` - which is what the public name says, so a signed
#     image cannot be published under a name that misdescribes it - and `notarized: no`;
#   * the producer's SHA256SUMS-MACOS-APP.txt names this image and hashes the bytes on disk.
#
# What is NOT provable here, and is therefore RECORDED AS NOT EXECUTED rather than implied by a
# green release: mounting the image, reading the application bundle inside it, checking the
# architecture of its executable and asking codesign what signed it. Those need macOS. The
# producer's own `macos` job runs `scripts/ci/verify-apple-signed-artifact.sh macos-dmg` on the
# image it just built, and BUILD-INFO-MACOS-APP.txt is the record that step produced.
verify_macos_dmg() {
  local staged="$1" sha="$2" version="$3" records="${4:-}"
  [ -n "$records" ] || records="$staged"

  note "--- macos/arm64 ($MACOS_DMG_WORKFLOW dmg)"

  local dmgs count
  dmgs="$(find "$staged" -type f -name '*.dmg')"
  count="$(printf '%s\n' "$dmgs" | grep -c . || true)"
  [ "$count" -eq 1 ] || die \
    "the macOS DMG staging tree holds $count .dmg file(s), expected exactly 1:
$(printf '      %s\n' ${dmgs:-<none>})
      A missing image is a release without the macOS installer users download; a second one has no
      name in the contract."
  local dmg="$dmgs" name
  name="$(basename "$dmg")"
  # The staged name is the PRODUCER's, and it must carry THIS release's version. `flatten` renames
  # it to the contract name, so a mismatch here means the artifact came from another release or is
  # a file the contract has never heard of - both refused BY NAME rather than by count.
  case "$name" in
    "jiejiebox-macos-arm64-${version}-"*"-unsigned.dmg") ;;
    *) die \
      "the staged DMG '$name' is not a name this release derives.
      Expected jiejiebox-macos-arm64-${version}-<commit>-unsigned.dmg - the producer's name for this
      version. The release publishes it as $(macos_dmg_asset_name "$version"); anything else is not
      this product." ;;
  esac

  local size digest
  size="$(wc -c < "$dmg" | tr -d ' ')"
  [ "$size" -gt 0 ] || die "$name is empty (0 bytes)"
  check_udif_image "$dmg" || die "$name is not a UDIF disk image"

  # ---- the build record: commit, version, platform and the DECLARED signing mode --------------
  #
  # The field names are the ones `BUILD-INFO-MACOS-APP.txt` actually carries, with a colon and
  # padded values: "parent_sha:             <sha>". Read with one pattern, not with a prose parse.
  local record count_record
  record="$(find "$records" -type f -name 'BUILD-INFO-MACOS-APP*.txt')"
  count_record="$(printf '%s\n' "$record" | grep -c . || true)"
  [ "$count_record" -eq 1 ] || die \
    "expected exactly 1 BUILD-INFO-MACOS-APP*.txt under '$records', found $count_record. The record
      is what declares this image's signing mode; a file name is not provenance."
  record="$(printf '%s\n' "$record")"

  dmg_field() { sed -n "s/^$1:[[:space:]]\{1,\}//p" "$record" | head -1; }

  local declared_sha declared_version declared_platform declared_arch declared_mode declared_notarized
  declared_sha="$(dmg_field parent_sha)"
  declared_version="$(dmg_field version)"
  declared_platform="$(dmg_field platform)"
  declared_arch="$(dmg_field arch)"
  declared_mode="$(dmg_field signing_mode)"
  declared_notarized="$(dmg_field notarized)"

  [ -n "$declared_sha" ] || die "$record has no parent_sha line"
  [ "$declared_sha" = "$sha" ] || die \
    "the macOS DMG was built from parent commit $declared_sha, but this release is $sha."
  [ "$declared_version" = "$version" ] || die \
    "the macOS DMG build record says version '$declared_version', expected '$version'."
  [ "$declared_platform" = "macos" ] || die \
    "the macOS DMG build record says platform '$declared_platform', expected 'macos'"
  [ "$declared_arch" = "arm64" ] || die \
    "the macOS DMG build record says arch '$declared_arch', expected 'arm64'"
  [ "$declared_mode" = "unsigned" ] || die \
    "the macOS DMG build record declares signing mode '$declared_mode'. The public asset is named
      $(macos_dmg_asset_name "$version"), and that name is part of the contract: an image that
      carries an Apple identity published under a name that says 'unsigned' would misdescribe what
      a downloader gets. Build an unsigned image, or move the contract to the signed mode
      deliberately - do not widen this check to make a release pass."
  [ "$declared_notarized" = "no" ] || die \
    "the macOS DMG build record says notarized '$declared_notarized', but the contract publishes an
      unsigned, non-notarized image."

  # ---- the producer's own manifest, read back against the staged bytes -----------------------
  #
  # `cmd_macos_dmg` already proved this before the split. It is repeated on the STAGED image because
  # staging is a copy, and the point of a read-back is that it happens after the copy: a manifest
  # that agreed with the download and not with what is about to be published would prove nothing.
  local sum sum_name recorded_sha entries
  sum="$(find "$records" -type f -name 'SHA256SUMS-MACOS-APP*.txt' -print -quit)"
  [ -n "$sum" ] || die \
    "no SHA256SUMS-MACOS-APP*.txt under '$records'. Without the producer's checksum the published
      SHA256SUMS would be the only record of these bytes, and it is written after the download."
  entries="$(grep -c . "$sum" || true)"
  [ "$entries" -eq 1 ] || die \
    "the producer's $(basename "$sum") has $entries entries, expected exactly the one image."
  sum_name="$(sed -n 's/^[0-9a-f]\{64\}  \.\{0,2\}\([^ ].*\)$/\1/p' "$sum")"
  recorded_sha="$(sed -n 's/^\([0-9a-f]\{64\}\)  \.\{0,2\}[^ ].*$/\1/p' "$sum")"
  [ "$sum_name" = "$name" ] || die \
    "the producer's $(basename "$sum") names '$sum_name', but the staged image is '$name'. The
      record and the image are not from the same build."
  [ -n "$recorded_sha" ] || die "the producer's $(basename "$sum") holds no SHA-256 line"
  digest="$(sha256_of "$dmg")"
  [ "$recorded_sha" = "$digest" ] || die \
    "the producer's $(basename "$sum") records $recorded_sha, but the staged $name hashes to
      $digest. These bytes are not the ones the producer hashed."

  note "    $name  $size bytes  sha256=$digest"
  note "    declared signing mode: $declared_mode (notarized: $declared_notarized); the producer's $(basename "$sum") matches the bytes"
  # The honest half. Do not rewrite this as a PASS: it is the record that the macOS-only half of the
  # DMG's verification did not run on the release host, and which step does run it.
  note "    DMG content and signature: NOT EXECUTED on this host (the release gate runs on Linux;"
  note "      mounting the image and reading codesign need macOS)."
  note "      client-apple.yml runs scripts/ci/verify-apple-signed-artifact.sh macos-dmg on the Mac"
  note "      that built the image; BUILD-INFO-MACOS-APP.txt is that step's record."
}


# verify_payload_name <wf> <sha> <binding>
#
# The payload directory name for a workflow. For Android with a binding this is the producer's
# artifact, not the tag SHA's: recovery stages the producer's names, and every traversal inside
# verify has to agree or it reports the payload missing after staging it correctly.
verify_payload_name() {
  local wf="$1" sha="$2" binding="$3"
  if [ -n "$binding" ] && [ "$wf" = ".github/workflows/android-core-arm64.yml" ]; then
    local b_run b_commit b_main b_legacy b_records
    if read -r b_run b_attempt b_commit b_main b_legacy b_records <<<"$(binding_android_fields "$binding")" && [ -n "$b_main" ]; then
      printf '%s\n' "$b_main"
      return 0
    fi
  fi
  payload_artifact "$wf" "$sha"
}

# verify_sfa_apks <payload dir> <version> <binding file or empty> <sha>
#
# The SFA payload is two signed APKs, the updater metadata and an internal record. The record is
# written by the SIGNING job, which is the only place the owner key and the frozen AARs exist; it
# binds each APK's digest, package/version facts, signing certificate and packaged libbox.so
# digest. This side re-checks every digest, the exact file set, the metadata's version, and - when
# the binding and the locked client are present - that the record names the same frozen producers
# and the same consumer the parent tree pins. On the publishing runner (SFA_REQUIRE_APKSIGNER=true)
# it additionally re-reads package/version/certificate from the APK bytes with aapt2/apksigner.
verify_sfa_apks() {
  local dir="$1" version="$2" binding="$3" sha="$4"
  local args=( --dir "$dir" --version "$version" --root . )
  [ -n "$sha" ] || die "verify: the SFA payload has no candidate SHA"
  if [ -z "$binding" ] && [ -f release/android-libbox-binding.json ]; then
    binding=release/android-libbox-binding.json
  fi
  [ -z "$binding" ] || args+=( --binding "$binding" )
  if [ -f clients/android/libbox.lock.properties ]; then
    args+=( --client-tree clients/android )
  fi
  local client
  client="$(git rev-parse HEAD:clients/android 2>/dev/null || true)"
  [ -z "$client" ] || args+=( --client-commit "$client" )
  if [ "${SFA_REQUIRE_APKSIGNER:-false}" = true ]; then
    args+=( --require-tools )
  fi
  python3 "$(dirname "${BASH_SOURCE[0]}")/verify-sfa-apks.py" release "${args[@]}"
}

cmd_verify() {
  local dir="" sha="" desktop_dir="" desktop_records="" macos_dmg_dir="" macos_dmg_records="" version="" binding=""
  while [ "$#" -gt 0 ]; do
    case "$1" in
      --dir) dir="${2:-}"; shift 2 ;;
      --sha) sha="${2:-}"; shift 2 ;;
      --desktop-dir) desktop_dir="${2:-}"; shift 2 ;;
      --desktop-records) desktop_records="${2:-}"; shift 2 ;;
      --macos-dmg-dir) macos_dmg_dir="${2:-}"; shift 2 ;;
      --macos-dmg-records) macos_dmg_records="${2:-}"; shift 2 ;;
      --version) version="${2:-}"; shift 2 ;;
      # Recovery stages the producer's artifact NAMES, so verify has to look for those names or it
      # reports a missing payload that is in fact staged correctly.
      --binding) binding="${2:-}"; shift 2 ;;
      *) die "verify: unknown argument '$1'" ;;
    esac
  done
  [ -n "$dir" ] || die "verify: --dir is required"
  [ -n "$sha" ] || die "verify: --sha is required"
  [ -d "$dir" ] || die "verify: '$dir' does not exist"

  # Each product is verified INSIDE the exact artifact directory its producer declared, derived
  # from the name `download` staged. Walking all of $dir instead would make the check depend on
  # nothing else having been written there - which is how a payload/evidence split turns into a
  # false "unexpected file" failure the moment a producer's evidence lands one level up.
  #
  # The BRANCH is on `kind`, not on the workflow name. A target whose identity lives in a manifest
  # rather than in a sidecar checksum beside a binary is a different shape, and saying so in the
  # target table means a second such target needs no new code here.
  local wf binary artifact kind
  for wf in "${TARGET_WORKFLOWS[@]}"; do
    binary="$(target_field "$wf" binary)"
    artifact="$(verify_payload_name "$wf" "$sha" "${binding:-}")"
    if [ -n "$binding" ] && [ "$wf" = ".github/workflows/android-core-arm64.yml" ]; then
      local v_run v_attempt v_commit v_main v_legacy v_records
      read -r v_run v_attempt v_commit v_main v_legacy v_records <<<"$(binding_android_fields "$binding")" || die \
        "verify: --binding was given but '$binding' is not a readable producer binding"
      artifact="$v_main"
    fi
    [ -d "$dir/$binary/$artifact" ] || die \
      "verify: $wf declares payload artifact '$artifact', but $dir/$binary/$artifact does not exist."
    kind="$(target_field "$wf" kind)"
    case "$kind" in
      xcframework-manifest)
        [ -n "$version" ] || die \
          "verify: $wf is a manifest-based target and needs --version, which comes from the release tag."
        verify_apple "$dir/$binary/$artifact" "$sha" "$wf" "$version" ;;
      sfa-apks)
        [ -n "$version" ] || die \
          "verify: $wf needs --version, which comes from the release tag, to name its APK assets."
        verify_sfa_apks "$dir/$binary/$artifact" "$version" "${binding:-}" "$sha" ;;
      *)
        verify_platform "$dir/$binary/$artifact" "$sha" "$wf" ;;
    esac
  done

  # The desktop installer is part of the public contract, so it is verified too - and
  # required, because a release that silently shipped without it would still pass every
  # check below.
  if [ -n "$desktop_dir" ]; then
    [ -n "$version" ] || die "verify: --version is required with --desktop-dir"
    [ -d "$desktop_dir" ] || die "verify: '$desktop_dir' does not exist"
    if [ -n "$desktop_records" ]; then
      [ -d "$desktop_records" ] || die "verify: '$desktop_records' does not exist"
    fi
    verify_desktop "$desktop_dir" "$sha" "$version" "$desktop_records"
  else
    die "verify: --desktop-dir is required. The Windows desktop installer is a public deliverable; a release without it is incomplete."
  fi

  # The macOS DMG belongs to the Apple target, so it is required exactly when that target is in the
  # contract - and then a release that silently omitted it would still pass every check below. The
  # requirement is two-sided: a DMG given for a contract that does not carry one is refused too,
  # because the staging tree would then hold a file `check-upload` could never accept.
  if apple_is_release_target; then
    [ -n "$version" ] || die "verify: --version is required with --macos-dmg-dir"
    [ -n "$macos_dmg_dir" ] || die \
      "verify: --macos-dmg-dir is required. The Apple target publishes the macOS DMG, and a release
      without the one installer macOS users download is incomplete."
    [ -d "$macos_dmg_dir" ] || die "verify: '$macos_dmg_dir' does not exist"
    if [ -n "$macos_dmg_records" ]; then
      [ -d "$macos_dmg_records" ] || die "verify: '$macos_dmg_records' does not exist"
    fi
    verify_macos_dmg "$macos_dmg_dir" "$sha" "$version" "$macos_dmg_records"
  else
    [ -z "$macos_dmg_dir" ] || die \
      "verify: --macos-dmg-dir was given, but the Apple target is not part of this release contract
      (RELEASE_EXTRA_PLATFORMS is not true). A DMG outside the contract has no name to publish it
      under, so this is refused rather than staged."
  fi

  # Nothing outside the contract may reach the release. The allowlist is derived
  # from the same table that produced the checks above, so a third product cannot
  # appear in the tarballs without being added to the contract deliberately.
  #
  # Scanned per PRODUCT DIRECTORY rather than over all of $dir. $dir also holds the producer's
  # separated evidence when a target declares one, and evidence is not payload: it is read for
  # provenance and must not be publishable, so requiring it to be on this allowlist would be the
  # wrong fix - it would license publishing a build record.
  #
  # A manifest-based target contributes its OWN file names rather than a binary/sidecar/buildinfo
  # triple, because it has no binary and no sidecar. `verify_apple` has already proved that set is
  # exactly right; this keeps the derived allowlist honest for the same reason the other four are.
  local allowed=() wf f unexpected=""
  local binary kind
  allowed+=( LICENSE )
  for wf in "${TARGET_WORKFLOWS[@]}"; do
    kind="$(target_field "$wf" kind)"
    if [ "$kind" = "xcframework-manifest" ]; then
      allowed+=( Libbox.xcframework.tar.gz SHA256SUMS-LIBBOX.txt manifest.json BUILD-INFO-LIBBOX.txt )
      continue
    fi
    if [ "$kind" = "sfa-apks" ]; then
      # The internal record is allowed in the payload directory because the release gate reads it
      # there; it is not a public asset, and `flatten` never copies it. The APK names are the
      # contract's own (derived from the version), not a second list owned by this function.
      allowed+=( "JiejieBox-${version}-arm64-v8a.apk" "JiejieBox-${version}-x86_64.apk"
                 "JiejieBox-version-metadata.json" "SFA-apk-record.json" )
      continue
    fi
    allowed+=( "$(target_field "$wf" binary)" "$(target_field "$wf" binary).sha256" "$(target_field "$wf" buildinfo)" )
  done
  for wf in "${TARGET_WORKFLOWS[@]}"; do
    binary="$(target_field "$wf" binary)"
    artifact="$(verify_payload_name "$wf" "$sha" "${binding:-}")"
    while IFS= read -r f; do
      [ -n "$f" ] || continue
      local ok=0 a
      for a in "${allowed[@]}"; do
        [ "$f" = "$a" ] && ok=1
      done
      [ "$ok" -eq 1 ] || unexpected="${unexpected}${wf}:${f}"$'\n'
    done < <(find "$dir/$binary/$artifact" -maxdepth 1 -type f -exec basename {} \;)
  done
  if [ -n "$unexpected" ]; then
    die "unexpected file(s) in a product payload directory:
$(printf '      %s\n' $unexpected)
      The shipped file set must be exactly the verified one."
  fi

  # Names the products actually verified rather than a count, because the count varies: two by
  # default, four under `RELEASE_EXTRA_PLATFORMS=true`, which is what a release uses. This line
  # said "both platforms" and kept saying it after the loop could run four times, which is the
  # same stale-contract problem as the header comment above - a green message describing a
  # contract the run did not check.
  local verified_platforms=() wfv
  for wfv in "${TARGET_WORKFLOWS[@]}"; do
    verified_platforms+=( "$(target_field "$wfv" platform)/$(target_field "$wfv" arch)" )
  done
  note "PASS: verified ${#verified_platforms[@]} platform(s) against commit $sha: ${verified_platforms[*]}"
}

# ---------------------------------------------------------------------------
# flatten
# ---------------------------------------------------------------------------

cmd_flatten() {
  local plan="" dir="" out="" tag="" desktop="" self_sign="" version="" macos_dmg=""
  while [ "$#" -gt 0 ]; do
    case "$1" in
      --plan) plan="${2:-}"; shift 2 ;;
      --dir) dir="${2:-}"; shift 2 ;;
      --out) out="${2:-}"; shift 2 ;;
      --tag) tag="${2:-}"; shift 2 ;;
      --desktop) desktop="${2:-}"; shift 2 ;;
      --self-sign) self_sign="${2:-}"; shift 2 ;;
      --macos-dmg) macos_dmg="${2:-}"; shift 2 ;;
      --version) version="${2:-}"; shift 2 ;;
      *) die "flatten: unknown argument '$1'" ;;
    esac
  done
  [ -n "$plan" ] || die "flatten: --plan is required"
  [ -n "$dir" ] || die "flatten: --dir is required"
  [ -n "$out" ] || die "flatten: --out is required"
  [ -n "$tag" ] || die "flatten: --tag is required"
  [ -n "$desktop" ] || die "flatten: --desktop is required"
  [ -n "$version" ] || die "flatten: --version is required"
  case "$tag" in
    v[0-9]*) ;;
    *) die "flatten: '$tag' is not a release tag" ;;
  esac
  # Re-checked here because the tag is interpolated into an output FILENAME; see
  # the note in cmd_check_tag for why this is a bash glob and not `grep -q`.
  if [[ "$tag" = *[!0-9A-Za-z._+-]* ]]; then
    die "flatten: tag '$tag' contains unsafe characters"
  fi
  # The version is interpolated into a filename too, and it is the value the installer
  # name must carry, so it is checked here as well rather than trusted from the caller.
  if [[ "$version" = *[!0-9A-Za-z._+-]* ]]; then
    die "flatten: version '$version' contains unsafe characters"
  fi

  rm -rf "$out"
  mkdir -p "$out"

  local wf binary buildinfo prefix src expected actual artifact kind
  local archives_expected=0
  for wf in "${TARGET_WORKFLOWS[@]}"; do
    binary="$(target_field "$wf" binary)"
    buildinfo="$(target_field "$wf" buildinfo)"
    prefix="$(target_field "$wf" tarball)"
    kind="$(target_field "$wf" kind)"
    # The payload directory is derived from the plan's exact artifact name, not from a search for
    # the binary. `find -name <binary>` would also match a copy of the same file anywhere under
    # $dir - including inside a producer's EVIDENCE artifact, if one were ever written into the
    # payload tree - and it silently picks whichever the walk reaches first. The name is in the
    # plan because `plan` wrote it from the same target table that declares `binary`, so the two
    # cannot disagree.
    artifact="$(awk -F'\t' -v w="$wf" '$1 == w {print $9}' "$plan")"
    [ -n "$artifact" ] || die "flatten: the plan names no payload artifact for $wf"
    src="$dir/$binary/$artifact"
    [ -d "$src" ] || die \
      "flatten: $wf declares payload artifact '$artifact', but $src does not exist. The payload was not staged where the plan says it is."

    # The archive contents are pinned to an allowlist, so what a downloader gets
    # is a known, small set that has been verified - not "whatever was in the
    # artifact directory".
    #
    # A manifest-based target is promoted as the COMPLETE bundle its consumer validates, under one
    # canonical name.
    #
    # # The contract mismatch this replaces
    #
    # The producer's artifact is a FOUR-file set: `Libbox.xcframework.tar.gz`, `manifest.json`,
    # `SHA256SUMS-LIBBOX.txt`, `BUILD-INFO-LIBBOX.txt`. An earlier revision promoted only the tarball,
    # under the name `Libbox.xcframework.tar.gz`. That broke the canonical path twice over:
    #
    #   1. `publish-apple-beta.sh` looks for `jiejie-libbox-apple-<version>.tar.gz`. Nothing ever
    #      published that name, so the canonical asset read as ABSENT on every release and the
    #      publisher silently fell back to the Actions artifact - the exact silent downgrade the
    #      PRESENT_INVALID rule exists to prevent, arriving through the name instead of the content.
    #   2. Even with the right name, the promoted tarball held the xcframework and NOT the manifest.
    #      The consumer unpacks the outer asset and runs `apple-libbox-artifact.sh validate` on the
    #      result, which requires `manifest.json`. Validation would have failed on a correctly-named
    #      asset, so fixing only the name would have turned a silent fallback into a hard failure.
    #
    # Both halves are fixed together, because fixing either alone leaves the canonical path broken in
    # a different way. The bundle is a real tar.gz containing the four files at its root, so
    # `tar -xzf` followed by `validate` is exactly what the consumer already does.
    #
    # The inner `Libbox.xcframework.tar.gz` is NOT repacked: its digest is what `manifest.json`
    # records and what `verify` proved, so it is copied in byte-for-byte. Only the outer container is
    # new, and the outer container is not the artifact under test.
    # SFA is the one target that publishes files rather than an archive. Its two APKs and the
    # updater metadata are copied under the names `public_asset_names` derives; the internal
    # record is read by `verify` and deliberately NOT copied, so it cannot reach the download
    # page. The source directory is pinned to exactly those four files: a producer that grew a
    # file would otherwise be silently accepted here and only fail at `check-upload`.
    if [ "$kind" = "sfa-apks" ]; then
      local sfa_arm="JiejieBox-${version}-arm64-v8a.apk"
      local sfa_x86="JiejieBox-${version}-x86_64.apk"
      local sfa_meta="JiejieBox-version-metadata.json"
      local sfa_record="SFA-apk-record.json"
      local sfa_expected sfa_actual
      sfa_expected="$(printf '%s\n' "$sfa_arm" "$sfa_x86" "$sfa_meta" "$sfa_record" | sort)"
      sfa_actual="$(find "$src" -maxdepth 1 -type f -exec basename {} \; | sort)"
      [ "$sfa_actual" = "$sfa_expected" ] || die \
        "flatten: the SFA payload directory $src is not the contract's four files.
    expected:
$(printf '      %s\n' $sfa_expected)
    actual:
$(printf '      %s\n' $sfa_actual)"
      cp "$src/$sfa_arm" "$out/$sfa_arm"
      cp "$src/$sfa_x86" "$out/$sfa_x86"
      cp "$src/$sfa_meta" "$out/$sfa_meta"
      note "staged $sfa_arm and $sfa_x86 with $sfa_meta"
      continue
    fi

    archives_expected=$((archives_expected + 1))
    if [ "$kind" = "xcframework-manifest" ]; then
      local apple_name="jiejie-libbox-apple-${version}.tar.gz"
      local apple_inner="Libbox.xcframework.tar.gz"
      [ -f "$src/$apple_inner" ] || die "flatten: no $apple_inner in $src"
      [ -f "$src/manifest.json" ] || die \
        "flatten: no manifest.json in $src. The canonical asset is the COMPLETE bundle, because the
    consumer validates the unpacked result against the manifest - promoting the tarball alone would
    publish an asset its own consumer must reject."
      # Deterministic member order and no timestamps from the staging directory: byte-identical
      # inputs must produce a byte-identical public asset, or SHA256SUMS would differ per run.
      tar -C "$src" -czf "$out/$apple_name" \
        --owner=0 --group=0 --numeric-owner --mtime='UTC 1970-01-01' \
        --sort=name \
        "$apple_inner" manifest.json SHA256SUMS-LIBBOX.txt BUILD-INFO-LIBBOX.txt
      note "promoted $apple_name (the complete Apple bundle; inner $apple_inner byte-identical to the verified artifact)"
      continue
    fi

    expected="$(printf '%s\n%s\n%s\n%s\n' "$binary" "$binary.sha256" "$buildinfo" LICENSE | sort)"
    actual="$(find "$src" -maxdepth 1 -type f -exec basename {} \; | sort)"
    [ "$actual" = "$expected" ] || die \
      "artifact directory for $binary holds an unexpected file set.
    expected:
$(printf '      %s\n' $expected)
    actual:
$(printf '      %s\n' $actual)"

    tar -C "$src" -czf "$out/${prefix}-${tag}.tar.gz" .
    note "packaged $out/${prefix}-${tag}.tar.gz"
  done

  # The desktop installer is a public deliverable but NOT a tarball: it is copied in
  # under the exact name the release publishes, so its filename and the name inside
  # SHA256SUMS are the same string by construction rather than by agreement.
  [ -f "$desktop" ] || die "flatten: no desktop installer at '$desktop'"
  local installer="Jiejiebox-v${version}-windows-x64.exe"
  cp "$desktop" "$out/$installer"
  note "staged $installer"

  # The macOS DMG is a public deliverable of the Apple target, staged the same way and for the same
  # reason: copied in under the name `public_asset_names` derives, never repacked. The producer's
  # name carries the commit's short SHA, which is identity inside a run and noise on a download page,
  # so the rename is where the two names meet - and it is the ONLY place, because both come from
  # this file.
  #
  # Required exactly when the Apple target is in the contract. The two-sided refusal matters: a DMG
  # passed while the contract does not carry one would end up in `$out` as a file the allowlist below
  # cannot name, and the failure would read as "flatten is broken" instead of "this release does not
  # publish a DMG".
  if apple_is_release_target; then
    [ -n "$macos_dmg" ] || die \
      "flatten: --macos-dmg is required. The Apple target publishes the macOS DMG, and staging
      without it would produce a release whose download page has no macOS installer."
    [ -f "$macos_dmg" ] || die "flatten: no macOS DMG at '$macos_dmg'"
    local dmg_name
    dmg_name="$(macos_dmg_asset_name "$version")"
    cp "$macos_dmg" "$out/$dmg_name"
    note "staged $dmg_name"
  elif [ -n "$macos_dmg" ]; then
    die \
      "flatten: --macos-dmg was given, but the Apple target is not part of this release contract
      (RELEASE_EXTRA_PLATFORMS is not true). A DMG outside the contract has no public name, so it
      cannot be staged."
  fi

  # The unsigned self-sign IPA, when the contract carries it. Required exactly when the flag that
  # adds it to the asset set is on: a release that promised the file and staged nothing would fail
  # `check-upload` anyway, but the message there would name the upload directory rather than the
  # missing input.
  if [ "$RELEASE_SELF_SIGN_IPA" = true ]; then
    [ -n "$self_sign" ] || die "flatten: RELEASE_SELF_SIGN_IPA is true but --self-sign was not given"
    [ -f "$self_sign" ] || die "flatten: no self-sign IPA at '$self_sign'"
    local self_sign_name
    self_sign_name="$(self_sign_asset_name "$version")"
    cp "$self_sign" "$out/$self_sign_name"
    note "staged $self_sign_name"
  fi

  # ---- the public asset contract -------------------------------------------
  #
  # This is the allowlist, and it is enforced twice: nothing unexpected may be in the
  # staging directory, and every expected name must be there exactly once. A build that
  # added a file - the CI records the desktop workflow also uploads, a stray .sha256, a
  # log - fails here rather than shipping it to the download page.
  #
  # The expected set is DERIVED from `public_asset_names`, never restated here: that function
  # already carries the whole contract (the tarballs, the canonical Apple bundle name, the
  # installer, SHA256SUMS, and the self-sign IPA when its flag is on), and `release.yml` runs
  # `check-upload` against it.
  #
  # It used to be a second copy, and it drifted exactly where a copy does. With
  # RELEASE_SELF_SIGN_IPA=true - which `release.yml` sets - `flatten` staged the IPA and then
  # rejected its own staging directory as "not the public asset contract", while `check-upload`
  # would have accepted the same directory. The release could not publish the IPA at all.
  local expected_assets=() asset_line
  while IFS= read -r asset_line; do
    expected_assets+=( "$asset_line" )
  done < <(public_asset_names "$tag" "$version")

  # A staged file whose name the contract does not know cannot be published. Say that here,
  # naming the file, rather than leaving it to surface as a sorted-listing difference.
  printf '%s\n' "${expected_assets[@]}" | grep -qxF -- "$(basename "$installer")" || die \
    "flatten: the staged installer '$(basename "$installer")' is not one of the public asset names"

  # ---- one manifest over every public binary --------------------------------
  #
  # Written BEFORE the listing check below, because it is itself part of the contract: a
  # check that runs first and looks for a file the code has not created yet can only ever
  # fail. That ordering mistake is exactly what the first runner run of this change found.
  #
  # SHA256SUMS describes the bytes that are about to be published, and it names them the
  # way the release page does - bare filenames, no './' prefix, because that is the string
  # a downloader has. Sorted by filename so the file is stable across runs.
  #
  # `expected_binaries` is computed here rather than inline at the comparison: `[ ... -eq
  # "${#arr[@]}" - 1 ]` is not valid - the arithmetic is not evaluated inside a test - and
  # bash reports it as a syntax error on the `-` rather than as a failed comparison. It was
  # found by the second runner run.
  local expected_binaries=$(( ${#expected_assets[@]} - 1 ))
  (
    cd "$out"
    : > SHA256SUMS
    for name in $(find . -mindepth 1 -maxdepth 1 -type f -exec basename {} \; | sort); do
      [ "$name" = SHA256SUMS ] && continue
      printf '%s  %s\n' "$(sha256_of "$name")" "$name" >> SHA256SUMS
    done
  )

  # Nothing unexpected, and nothing missing.
  local listing want_listing
  listing="$(find "$out" -mindepth 1 -maxdepth 1 -exec basename {} \; | sort)"
  want_listing="$(printf '%s\n' "${expected_assets[@]}" | sort)"
  [ "$listing" = "$want_listing" ] || die \
    "the staged release does not match the public asset contract.
    expected exactly:
$(printf '      %s\n' $want_listing)
    found:
$(printf '      %s\n' $listing)"

  # Every expected name exactly once, so a duplicate cannot publish two different files
  # under one name.
  local asset copies
  for asset in "${expected_assets[@]}"; do
    [ "$asset" = SHA256SUMS ] && continue
    copies="$(count_files "$out" -maxdepth 1 -type f -name "$asset")"
    [ "$copies" -eq 1 ] || die \
      "$asset: found $copies copies in the staged release, expected exactly 1. Every public deliverable must appear once."
  done

  # Prove the manifest before it is published. `sha256sum -c` is the exact command the
  # release notes tell a downloader to run, so a manifest that cannot satisfy it must not
  # reach the release.
  local entries
  entries="$(grep -c . "$out/SHA256SUMS" | tr -d ' ')"
  [ "$entries" -eq "$expected_binaries" ] || die \
    "SHA256SUMS has $entries entries, expected $expected_binaries - one per public binary."
  check_sha256_file "$out" SHA256SUMS >/dev/null ||
    die "SHA256SUMS does not verify against the files it names"

  # One archive per target that publishes an archive. SFA is the exception: it publishes two APKs
  # and the updater metadata instead, so the expected count is the number of non-SFA targets
  # (`archives_expected`, accumulated in the loop) rather than the whole target list.
  local archives
  archives="$(count_files "$out" -maxdepth 1 -type f -name '*.tar.gz')"
  [ "$archives" -eq "$archives_expected" ] || die \
    "flatten produced $archives tarball(s), expected $archives_expected - one per archive-producing
      release target. Apple's bundle arrives by copy rather than by tar, and still counts; SFA
      publishes APKs and metadata rather than a tarball."

  note "release assets:"
  ( cd "$out" && ls -la . && cat SHA256SUMS )
}

# ---------------------------------------------------------------------------
# publish-flag
# ---------------------------------------------------------------------------
#
# Turns the dry_run input into an explicit publish decision. Anything that is not
# exactly `true` or `false` is refused, so a malformed or missing input fails
# closed instead of publishing a release by accident.

cmd_publish_flag() {
  local dry=""
  while [ "$#" -gt 0 ]; do
    case "$1" in
      --dry-run) dry="${2:-}"; shift 2 ;;
      *) die "publish-flag: unknown argument '$1'" ;;
    esac
  done
  case "$dry" in
    true) echo "false" ;;
    false) echo "true" ;;
    *) die "the dry_run input must be exactly 'true' or 'false', got '${dry:-<empty>}'. Refusing to guess whether this run may publish." ;;
  esac
}

# ---------------------------------------------------------------------------
# check-upload
# ---------------------------------------------------------------------------
#
# The public asset contract, checked against the staging DIRECTORY rather than against the
# command that filled it. It runs as its own step immediately before publishing, so the
# last thing between this repository and the download page is a statement about what is
# actually on disk:
#
#   exactly these files, no more and no fewer:
#     Jiejiebox-v<version>-windows-x64.exe
#     jiejie-sing-box-{linux-amd64,macos-arm64,windows-amd64,android-arm64}-<tag>.tar.gz
#     jiejie-libbox-apple-<version>.tar.gz                       (when the Apple target is enabled)
#     jiejiebox-macos-arm64-<version>-unsigned.dmg               (when the Apple target is enabled)
#     jiejie-ios-selfsign-unsigned-<version>.ipa                 (when RELEASE_SELF_SIGN_IPA=true)
#     SHA256SUMS
#
# and SHA256SUMS names every one of them, with no entry for anything else, and verifies.
#
# The list above is a reading aid for the release this file currently describes, NOT a second
# contract: `public_asset_names` is the only place that derives these names, and every consumer -
# `flatten`, `check-upload`, `publish-args`, `verify-public-release`, `expected-assets` - calls it.

# public_asset_names <tag> <version>
#
# THE canonical public Release asset contract. Prints one asset name per line.
#
# # Why this function exists
#
# The v0.1.8 release published SIX assets where the contract requires SEVEN:
# `Libbox.xcframework.tar.gz` was absent from the public release page. The cause was not the Apple
# artifact and not `check-upload` - it was that the asset list existed in THREE places:
#
#   * `check-upload` DERIVED it from TARGET_WORKFLOWS        -> 7, and it passed
#   * `release.yml`'s `gh release create` spelled it out      -> 6, and it uploaded 6
#   * `release.yml`'s read-back spelled it out AGAIN          -> 6, so 6 == 6 and the workflow
#                                                               went green on a bad release
#
# A check and the thing it checks agreeing with each other is not evidence that either is right.
# The read-back was self-consistently wrong, which is why the release could be published with an
# asset missing and still report success.
#
# There is now ONE derivation. `check-upload`, `expected-assets`, `publish-args` and
# `verify-public-release` all call this, so adding a target makes the upload list, the staging
# check and the read-back move together, and a publisher that does not keep up fails its own
# read-back instead of passing.
#
# The `kind` branch is the one thing that is not mechanical, and it is where the Apple name is
# DECLARED. A manifest-based target publishes the complete Apple bundle - the xcframework plus the
# manifest its consumer validates against - under a versioned name shared verbatim with
# `publish-apple-beta.sh`. It is no longer a fixed unversioned name: an unversioned name cannot say
# which release it belongs to, and the consumer derives its expected name from the version, so the two
# sides agree only if the version is in the name. See `flatten` for why the bundle is built here.
# The unsigned IPA a re-signing service turns into an installable build.
#
# It is a release asset because the self-sign path is a supported way to run this product, and until
# now the only place that artifact existed was a 14-day Actions artifact of a manual run. A release
# asset is the one distribution point that outlives the run.
#
# RELEASE_SELF_SIGN_IPA gates it exactly like RELEASE_EXTRA_PLATFORMS gates the extra products: the
# unit fixtures and the default target set do not carry it, and `release.yml` turns it on together
# with the check that proves the file before it is uploaded.
RELEASE_SELF_SIGN_IPA="${RELEASE_SELF_SIGN_IPA:-false}"
case "$RELEASE_SELF_SIGN_IPA" in
  false|true) ;;
  *) die "RELEASE_SELF_SIGN_IPA must be exactly true or false" ;;
esac

# self_sign_asset_name <version>
self_sign_asset_name() {
  printf 'jiejie-ios-selfsign-unsigned-%s.ipa\n' "$1"
}

# apple_is_release_target
#
# True when the Apple target is part of THIS release. The Apple GUI products - the Libbox bundle and
# the macOS DMG - are gated by `RELEASE_EXTRA_PLATFORMS`, exactly like the Windows core and the
# Android libbox, because they are Apple products and a two-product unit fixture has no Apple
# workflow to download them from. Everything downstream that must require the DMG asks this
# question instead of re-testing the environment variable, so there is one answer.
apple_is_release_target() {
  local wf
  for wf in "${TARGET_WORKFLOWS[@]}"; do
    [ "$(target_field "$wf" kind)" = "xcframework-manifest" ] && return 0
  done
  return 1
}

# macos_dmg_asset_name <version>
#
# THE name of the macOS DMG on the download page, derived from the release version and nothing else.
#
# # Why it is not the producer's name verbatim
#
# The `macos` job of client-apple.yml uploads the image as
#
#     jiejiebox-macos-arm64-<version>-<short-sha>-unsigned.dmg
#
# The short commit SHA is a useful identity INSIDE a run, where every consumer also knows the
# commit, and it is exactly what a public asset name must not carry: `public_asset_names` is
# called with a tag and a version only (the read-back from the GitHub API has no commit), the name
# is what a downloader types, and a commit fragment in it makes every re-release of one version a
# different filename. So the version survives and the commit fragment does not:
#
#     jiejiebox-macos-arm64-<version>-unsigned.dmg
#
# The prefix and the `-unsigned` suffix are the producer's, not invented here: they are what the
# workflow has published since the DMG existed, and `verify` requires the staged image's name to
# be the producer shape derived from the SAME version, so the rename is the only difference and it
# is deliberate.
#
# # Why `-unsigned` is part of the name rather than a note
#
# The workflow builds with `CODE_SIGNING_ALLOWED=NO` and `APPLE_SIGNING_MODE=unsigned`: no Apple
# identity, no notarization, Gatekeeper will refuse a quarantined copy until the user allows it.
# That is the artifact's defining property for a downloader, so it belongs in the name. A future
# ad-hoc or Developer ID image must therefore change THIS function deliberately and add the
# verification it needs; it is not a flag, because a name that says `unsigned` while the bytes
# carry an identity would misdescribe what is being published.
macos_dmg_asset_name() {
  printf 'jiejiebox-macos-arm64-%s-unsigned.dmg\n' "$1"
}

public_asset_names() {
  local tag="$1" version="$2" wf
  for wf in "${TARGET_WORKFLOWS[@]}"; do
    if [ "$(target_field "$wf" kind)" = "sfa-apks" ]; then
      # The updater (`GitHubUpdateChecker` / `UpdateAssetSelection`) looks for exactly
      # `JiejieBox-<version>-<abi>.apk` for the two shipped ABIs, and requires the metadata asset
      # to carry `version_code`. The names are derived here, once, for `flatten`, `check-upload`,
      # `publish-args`, `expected-assets` and the published read-back.
      printf '%s\n' "JiejieBox-${version}-arm64-v8a.apk" \
                    "JiejieBox-${version}-x86_64.apk" \
                    "JiejieBox-version-metadata.json"
      continue
    fi
    if [ "$(target_field "$wf" kind)" = "xcframework-manifest" ]; then
      printf '%s\n' "jiejie-libbox-apple-${version}.tar.gz"
      # The Apple target has TWO public deliverables: the Libbox bundle its consumers validate and
      # the macOS DMG a user installs. They are produced by different jobs of the same workflow and
      # staged by different commands, and both names are declared here because this function is the
      # contract. See `macos_dmg_asset_name` for the derivation and for why the producer's short SHA
      # is not in it.
      macos_dmg_asset_name "$version"
      continue
    fi
    printf '%s\n' "$(target_field "$wf" tarball)-${tag}.tar.gz"
  done
  printf '%s\n' "Jiejiebox-v${version}-windows-x64.exe" SHA256SUMS
  if [ "$RELEASE_SELF_SIGN_IPA" = true ]; then
    self_sign_asset_name "$version"
  fi
}

# expected-assets --tag <tag> --version <version>
#
# The contract as data, so a caller can consume it instead of restating it. `release.yml` uses this
# for both the upload list and the read-back expectation, which is what makes the two incapable of
# disagreeing.
cmd_expected_assets() {
  local tag="" version=""
  while [ "$#" -gt 0 ]; do
    case "$1" in
      --tag) tag="${2:-}"; shift 2 ;;
      --version) version="${2:-}"; shift 2 ;;
      *) die "expected-assets: unknown argument '$1'" ;;
    esac
  done
  [ -n "$tag" ] || die "expected-assets: --tag is required"
  [ -n "$version" ] || die "expected-assets: --version is required"
  case "$tag" in
    v[0-9]*) ;;
    *) die "expected-assets: '$tag' is not a release tag" ;;
  esac
  if [[ "$tag" = *[!0-9A-Za-z._+-]* ]] || [[ "$version" = *[!0-9A-Za-z._+-]* ]]; then
    die "expected-assets: tag or version contains unsafe characters"
  fi
  public_asset_names "$tag" "$version"
}

# publish-args --dir <upload dir> --tag <tag> --version <version>
#
# The upload arguments for `gh release create`, derived from the same contract, one per line.
# Paths are validated to exist HERE rather than left to `gh`, because a missing path makes `gh`
# fail after it has already created the release - the one irreversible step - and the failure then
# reads as a CLI error rather than as "the contract and the staging directory disagree".
#
# The caller must word-split this on purpose: the output is one argument per line and paths contain
# no whitespace, because every name in the contract is derived from a tag and a version that this
# function has already refused to accept if they contain anything outside [0-9A-Za-z._+-].
cmd_publish_args() {
  local dir="" tag="" version="" name
  while [ "$#" -gt 0 ]; do
    case "$1" in
      --dir) dir="${2:-}"; shift 2 ;;
      --tag) tag="${2:-}"; shift 2 ;;
      --version) version="${2:-}"; shift 2 ;;
      *) die "publish-args: unknown argument '$1'" ;;
    esac
  done
  [ -n "$dir" ] || die "publish-args: --dir is required"
  [ -d "$dir" ] || die "publish-args: '$dir' does not exist"
  [ -n "$tag" ] || die "publish-args: --tag is required"
  [ -n "$version" ] || die "publish-args: --version is required"

  # VALIDATE EVERYTHING, THEN PRINT. Nothing is written until the whole set is known to be
  # present. Printing as it went would emit a partial list before failing, and a caller that forgot
  # to check the exit status - or a `$(...)` inside a command that continues - would hand gh a short
  # list, which is the v0.1.8 failure rebuilt inside its own fix. All-or-nothing is the property
  # that makes this safe to consume.
  local names=() missing=() name
  while IFS= read -r name; do
    [ -n "$name" ] || continue
    names+=( "$name" )
    [ -f "$dir/$name" ] || missing+=( "$name" )
  done < <(public_asset_names "$tag" "$version")

  [ "${#missing[@]}" -eq 0 ] || die \
    "publish-args: the staging directory is missing asset(s) the contract requires:
$(printf '      %s\n' "${missing[@]}")
      Refusing to hand gh a list it cannot upload. A release created from this directory would be
      missing exactly these files, which is how v0.1.8 was published without its Apple bundle."

  local asset
  for asset in "${names[@]}"; do
    printf '%s\n' "$dir/$asset"
  done
}

# verify-public-release --repo <owner/name> --tag <tag> --version <version>
#
# Reads the PUBLISHED release back from the API and compares its asset names against the contract,
# BY NAME. Compares by name rather than by count on purpose: v0.1.8 had the right count for the
# wrong list, and a count-only check cannot tell the difference.
cmd_verify_public_release() {
  local repo="" tag="" version=""
  while [ "$#" -gt 0 ]; do
    case "$1" in
      --repo) repo="${2:-}"; shift 2 ;;
      --tag) tag="${2:-}"; shift 2 ;;
      --version) version="${2:-}"; shift 2 ;;
      *) die "verify-public-release: unknown argument '$1'" ;;
    esac
  done
  [ -n "$repo" ] || die "verify-public-release: --repo is required"
  [ -n "$tag" ] || die "verify-public-release: --tag is required"
  [ -n "$version" ] || die "verify-public-release: --version is required"

  local want found
  want="$(public_asset_names "$tag" "$version" | sort)"
  found="$(gh release view "$tag" --repo "$repo" --json assets --jq '.assets[].name' | sort)" || die \
    "verify-public-release: could not read the published release $tag from $repo."

  if [ "$found" != "$want" ]; then
    local missing extra
    missing="$(comm -23 <(printf '%s\n' "$want") <(printf '%s\n' "$found"))"
    extra="$(comm -13 <(printf '%s\n' "$want") <(printf '%s\n' "$found"))"
    die "the PUBLISHED release $tag does not carry the public asset contract.
      missing:
$(printf '      %s\n' ${missing:-<none>})
      unexpected:
$(printf '      %s\n' ${extra:-<none>})"
  fi
  note "PASS: the published release carries exactly the $(printf '%s\n' "$want" | grep -c .) contract assets"
}

cmd_check_upload() {
  local out="" tag="" version=""
  while [ "$#" -gt 0 ]; do
    case "$1" in
      --out) out="${2:-}"; shift 2 ;;
      --tag) tag="${2:-}"; shift 2 ;;
      --version) version="${2:-}"; shift 2 ;;
      *) die "check-upload: unknown argument '$1'" ;;
    esac
  done
  [ -n "$out" ] || die "check-upload: --out is required"
  [ -n "$tag" ] || die "check-upload: --tag is required"
  [ -n "$version" ] || die "check-upload: --version is required"
  [ -d "$out" ] || die "check-upload: '$out' does not exist"
  if [[ "$version" = *[!0-9A-Za-z._+-]* ]]; then
    die "check-upload: version '$version' contains unsafe characters"
  fi

  # Derived from the ONE contract function, not restated here. This is what makes the staging check
  # and the upload list incapable of disagreeing: see `public_asset_names` for the v0.1.8 release
  # that went public with six assets because they were derived in three places and two of them
  # agreed with each other.
  local expected=() wf
  while IFS= read -r wf; do
    [ -n "$wf" ] || continue
    expected+=( "$wf" )
  done < <(public_asset_names "$tag" "$version")

  local want found extra missing
  want="$(printf '%s\n' "${expected[@]}" | sort)"
  found="$(find "$out" -mindepth 1 -maxdepth 1 -exec basename {} \; | sort)"

  extra="$(comm -13 <(printf '%s\n' "$want") <(printf '%s\n' "$found"))"
  missing="$(comm -23 <(printf '%s\n' "$want") <(printf '%s\n' "$found"))"
  [ -z "$extra" ] || die \
    "the upload directory holds file(s) that are not public deliverables:
$(printf '      %s\n' $extra)
      Release assets are the user's download page. CI records - BUILD-INFO-*, *.sha256
      sidecars, runner environment and build logs - belong in Actions artifacts, which is
      where the workflows already put them."
  [ -z "$missing" ] || die \
    "the upload directory is missing public deliverable(s):
$(printf '      %s\n' $missing)"

  # Every expected name exactly once. `find -maxdepth 1 -type f` counts name collisions
  # that a sorted listing would show as one line only when they are truly the same file.
  local asset copies
  for asset in "${expected[@]}"; do
    copies="$(count_files "$out" -maxdepth 1 -type f -name "$asset")"
    [ "$copies" -eq 1 ] || die \
      "$asset: found $copies copies, expected exactly 1. A duplicate would publish two different files under one name."
  done

  # SHA256SUMS must name exactly the public binaries - no entry for a file that is not
  # published, and no published binary left out.
  local binaries=() e
  for e in "${expected[@]}"; do
    [ "$e" = SHA256SUMS ] && continue
    binaries+=( "$e" )
  done
  local named want_named
  # `sha256sum` output is "<64 hex>  <name>"; an older manifest used a './' prefix, so the
  # prefix is stripped rather than assumed absent. Either spelling names the same file.
  named="$(sed -n 's/^[0-9a-f]\{64\}  \.\{0,2\}\([^ ].*\)$/\1/p' "$out/SHA256SUMS" | sort)"
  want_named="$(printf '%s\n' "${binaries[@]}" | sort)"
  [ "$named" = "$want_named" ] || die \
    "SHA256SUMS does not name exactly the published binaries.
    expected:
$(printf '      %s\n' $want_named)
    found:
$(printf '      %s\n' $named)"

  local entries
  entries="$(grep -c . "$out/SHA256SUMS" | tr -d ' ')"
  [ "$entries" -eq "${#binaries[@]}" ] || die \
    "SHA256SUMS has $entries entries but there are ${#binaries[@]} public binaries."

  check_sha256_file "$out" SHA256SUMS >/dev/null ||
    die "sha256sum -c SHA256SUMS does not pass in the upload directory"

  note "PASS: the upload directory is exactly the public asset contract"
  note "      ${#binaries[@]} binaries + SHA256SUMS, each once, manifest verifies"
}

# ---------------------------------------------------------------------------

# All producers have completed in this orchestration run. Select once from
# its artifact inventory and pin each download to the ID and archive digest.
cmd_stage_candidate() {
  local repo="$1" run="$2" sha="$3" version="$4"
  local wf artifact binary installer build apple_attempt
  [[ "$sha" =~ ^[0-9a-f]{40}$ && "$version" =~ ^[0-9]+[.][0-9]+[.][0-9]+$ ]] ||
    die "invalid candidate SHA or version"
  [ "$RELEASE_SELF_SIGN_IPA" = true ] || die "the candidate requires the self-sign IPA"
  mkdir -p release-plan
  : > release-plan/runs.tsv
  : > release-plan/artifacts.tsv
  gh api --paginate --slurp "repos/$repo/actions/runs/$run/artifacts?per_page=100" |
    jq '[.[].artifacts[]]' > release-plan/artifacts.json

  download_candidate_artifact() {
    local name="$1" destination="$2" row id digest
    row="$(jq -er --arg name "$name" '
      map(select(.name == $name and .expired == false)) |
      if length == 1 then .[0] | [.id, .digest] | @tsv else error($name) end
    ' release-plan/artifacts.json)" || die "expected one live artifact named $name in run $run"
    IFS=$'\t' read -r id digest <<<"$row"
    [[ "$id" =~ ^[0-9]+$ && "$digest" =~ ^sha256:[0-9a-f]{64}$ ]] ||
      die "artifact $name has no immutable ID or SHA256 digest"
    gh api "repos/$repo/actions/artifacts/$id/zip" > release-plan/payload.zip
    printf '%s  %s\n' "${digest#sha256:}" release-plan/payload.zip | sha256sum -c -
    mkdir -p "$destination"
    unzip -q release-plan/payload.zip -d "$destination"
    rm release-plan/payload.zip
    printf '%s\t%s\t%s\n' "$name" "$id" "$digest" >> release-plan/artifacts.tsv
  }

  for wf in "${TARGET_WORKFLOWS[@]}"; do
    artifact="$(verify_payload_name "$wf" "$sha" "${binding:-}")"
    binary="$(target_field "$wf" binary)"
    download_candidate_artifact "$artifact" "release-assets/$binary/$artifact"
    printf '%s\t-\t%s\t-\tcompleted\tsuccess\t%s\t-\t%s\n' \
      "$wf" "$run" "$sha" "$artifact" >> release-plan/runs.tsv
    artifact="$(evidence_artifact "$wf" "$sha")"
    if [ -n "$artifact" ]; then
      download_candidate_artifact "$artifact" "release-records/$artifact"
    fi
  done
  download_candidate_artifact "jiejiebox-windows-x64-$version-signed-test" release-desktop
  download_candidate_artifact jiejiebox-windows-build-records release-desktop.records
  download_candidate_artifact "jiejiebox-ios-selfsign-$sha" release-selfsign

  # The macOS DMG is a product of the Apple workflow called INSIDE this orchestration run, so it is
  # an artifact of `$run` like the others - but its name is not knowable in advance: the producer
  # appends the commit's short SHA, and a hard-coded abbreviation here would be a second naming
  # rule that a different clone could break. It is therefore selected by the version-shaped pattern
  # `dmg_artifact_name_matches` declares, required to be unique, and pinned to its artifact ID and
  # digest like every other candidate input. The download is then split by the SAME function the
  # standalone staging command uses, so the two paths cannot disagree about what is publishable.
  local dmg_artifact
  dmg_artifact="$(jq -er --arg prefix "jiejiebox-macos-arm64-${version}-" '
    map(select(.expired == false
               and (.name | startswith($prefix))
               and (.name | endswith("-unsigned.dmg")))) |
    if length == 1 then .[0].name else error("expected exactly one macOS DMG artifact") end
  ' release-plan/artifacts.json)" || die \
    "expected exactly one live macOS DMG artifact named jiejiebox-macos-arm64-$version-<commit>-unsigned.dmg in run $run. The Apple workflow's macOS job did not upload one, so this candidate has no macOS installer."
  rm -rf release-plan/dmg release-macos-dmg release-macos-dmg.records
  download_candidate_artifact "$dmg_artifact" release-plan/dmg
  split_dmg_artifact release-plan/dmg release-macos-dmg "$dmg_artifact"
  [ -n "$(find release-macos-dmg.records -type f -name 'BUILD-INFO-MACOS-APP*.txt' -print -quit)" ] || die \
    "the macOS DMG artifact '$dmg_artifact' carries no BUILD-INFO-MACOS-APP*.txt, so the image cannot be attributed. Refusing to continue."

  grep -Fxq 'release mode      candidate' "release-desktop.records/BUILD-INFO-WINDOWS-DESKTOP-$version.txt" ||
    die "Windows installer was not built in candidate mode"

  local manifest="release-assets/Libbox.xcframework/jiejiebox-libbox-$sha/manifest.json"
  apple_attempt="$(jq -er '.apple_release.run_attempt' "$manifest")"
  test "$(jq -er '.apple_release.apple_client_sha' "$manifest")" = "$(git rev-parse HEAD:clients/apple)"
  local ipa=release-selfsign/jiejiebox-selfsign-full.ipa
  grep -Fxq "apple_sha:          $(git rev-parse HEAD:clients/apple)" release-selfsign/BUILD-INFO.txt
  grep -Fxq "libbox_sha256:      $(jq -er '.artifact_sha256' "$manifest")" release-selfsign/BUILD-INFO.txt
  grep -Fxq "  sha256:           $(sha256_of "$ipa")" release-selfsign/BUILD-INFO.txt
  build="$(printf '%s' "$version" | tr -cd '0-9' | sed -E 's/^0+//')"
  python3 scripts/experiment/verify-selfsign-ipa.py \
    --version "$version" --build "$build" --base io.jiejiebox.app \
    --group group.io.jiejiebox.app "$ipa"

  ALLOW_DESKTOP_CANDIDATE=true RELEASE_APPLE_RUN_ID="$run" RELEASE_APPLE_RUN_ATTEMPT="$apple_attempt" \
    cmd_verify --dir release-assets --sha "$sha" --desktop-dir release-desktop \
      --desktop-records release-desktop.records \
      --macos-dmg-dir release-macos-dmg --macos-dmg-records release-macos-dmg.records \
      --version "$version"
  installer="release-desktop/Jiejiebox-v$version-windows-x64.exe"
  local dmg
  dmg="$(find release-macos-dmg -type f -name '*.dmg' -print -quit)"
  [ -n "$dmg" ] && [ -f "$dmg" ] || die "the staged macOS DMG was not found under release-macos-dmg"
  cmd_flatten --plan release-plan/runs.tsv --dir release-assets --out upload \
    --tag "v$version" --desktop "$installer" --self-sign "$ipa" --macos-dmg "$dmg" --version "$version"
  cmd_check_upload --out upload --tag "v$version" --version "$version"
}

main() {
  [ "$#" -gt 0 ] || die "usage: release-artifacts.sh <check-tag|release-version|plan|evidence|download|desktop|macos-dmg|verify|flatten|check-upload|publish-flag|expected-assets|self-sign-asset-name|publish-args|verify-public-release> [args]"
  local sub="$1"
  shift
  case "$sub" in
    stage-candidate) cmd_stage_candidate "$@" ;;
    check-tag) cmd_check_tag "$@" ;;
    release-version) cmd_release_version "$@" ;;
    plan) cmd_plan "$@" ;;
  evidence) cmd_evidence "$@" ;;
    download) cmd_download "$@" ;;
    desktop) cmd_desktop "$@" ;;
    macos-dmg) cmd_macos_dmg "$@" ;;
    verify) cmd_verify "$@" ;;
    flatten) cmd_flatten "$@" ;;
    check-upload) cmd_check_upload "$@" ;;
    publish-flag) cmd_publish_flag "$@" ;;
    expected-assets) cmd_expected_assets "$@" ;;
    self-sign-asset-name)
      [ "$#" -eq 2 ] && [ "$1" = "--version" ] || die "self-sign-asset-name: --version is required"
      case "$2" in ''|*[!0-9A-Za-z._+-]*) die "self-sign-asset-name: unsafe version" ;; esac
      self_sign_asset_name "$2"
      ;;
    publish-args) cmd_publish_args "$@" ;;
    verify-public-release) cmd_verify_public_release "$@" ;;
    *) die "unknown subcommand '$sub'" ;;
  esac
}

main "$@"
