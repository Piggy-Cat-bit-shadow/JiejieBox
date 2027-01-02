#!/usr/bin/env bash
# Publish a verified, staged upload as a stable GitHub Release.
#
# ONE publisher for both entry points:
#
#   * kernel-release (default, --mode candidate) publishes a new approved candidate; the tag is
#     created here only AFTER the notes, approval and live evidence checks below;
#   * Release (tagged recovery) (--mode recovery) publishes an EXISTING tag with the same code.
#     It is invoked from the workflow revision's gate-tooling checkout with RELEASE_GATE pointing at
#     the tag's pinned release-artifacts.sh, so the TAG's public asset contract still decides the
#     asset set while the shared publisher/notes/approval/evidence gates are the current ones.
#
# The order is deliberate:
#   1. verify the staged bundle digest and the exact upload set;
#   2. derive the release body from the candidate CHANGELOG (one reviewed source, no empty body);
#   3. require the candidate approval or the recovery approval bound to tag/commit/bundle digest;
#   4. require the current latest-attempt evidence (E09 evidence-state, strict);
#   5. only then touch the tag (candidate mode) or the release;
#   6. reuse an existing draft: only absent assets are uploaded; extra assets and digest
#      conflicts refuse without overwriting;
#   7. read the draft back (title/body/state/assets/digests/tag target), re-check authority
#      immediately before promotion, promote, and read the public release back the same way.
set -euo pipefail

mode="candidate"
while [ "$#" -gt 0 ]; do
  case "$1" in
    --mode) mode="${2:-}"; shift 2 ;;
    --recovery) mode="recovery"; shift ;;
    -h | --help)
      echo "usage: publish-kernel-candidate.sh [--mode candidate|recovery]" >&2
      exit 0
      ;;
    *) echo "FAIL: publish-kernel-candidate.sh: unknown argument '$1'" >&2; exit 2 ;;
  esac
done
case "$mode" in
  candidate | recovery) ;;
  *) echo "FAIL: publish-kernel-candidate.sh: --mode must be candidate or recovery" >&2; exit 2 ;;
esac

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# The tag's pinned tooling owns the public asset contract in recovery; the candidate tree is its
# own authority in a normal release. The notes/approval/evidence/readback implementation always
# comes from this script's directory (the workflow revision for recovery).
gate="${RELEASE_GATE:-./scripts/ci/release-artifacts.sh}"
evidence_gate="$script_dir/release-artifacts.sh"
approval_gate="$script_dir/release-approval.sh"
notes_gate="$script_dir/release-notes.py"

tag="v${VERSION:?}"
repo="${GITHUB_REPOSITORY:?}"
version="$VERSION"
# One-off v0.1.75 Lite release: the GitHub title must identify the reduced
# feature profile. Restore this override with the Full build configuration.
release_title="$tag"
if [ "$version" = "0.1.75" ]; then release_title="$tag Lite"; fi
# GITHUB_SHA is the dispatch ref's commit (the branch head) in a workflow_dispatch, not the tag's
# peeled commit. A tagged recovery therefore passes the verified checkout commit explicitly as
# PUBLISH_SHA; a normal candidate release just uses GITHUB_SHA.
sha="${PUBLISH_SHA:-${GITHUB_SHA:-}}"
[ -n "$sha" ] || { echo "FAIL: neither PUBLISH_SHA nor GITHUB_SHA is set" >&2; exit 1; }
bundle_hashes="${BUNDLE_HASHES:?}"

# Every comparison below reads jq's output as shell text. Windows builds of jq end their output lines
# with CRLF, and an untrimmed CR turns an equal digest into a "conflict" and a valid asset name into a
# mismatch - a refusal for a reason that has nothing to do with the release. Normalise once here
# instead of at each call site; `pipefail` keeps jq's own exit status on the pipeline.
jq() { command jq "$@" | tr -d '\r'; }
fail() { echo "refusing to publish: $*" >&2; exit 1; }

test "$(git rev-parse HEAD)" = "$sha" || fail "HEAD is $(git rev-parse HEAD), not the candidate $sha"
tree_version="$(tr -d '\r' < release/JIEJIE_VERSION)"
test "$tree_version" = "$version" || fail "release/JIEJIE_VERSION is '$tree_version', not '$version'"

# The staged bundle is exactly what the workflow staged: BUNDLE_HASHES is the SHA256 of
# upload/SHA256SUMS and every listed file must verify against it.
printf '%s  upload/SHA256SUMS\n' "$bundle_hashes" | sha256sum -c - >/dev/null ||
  fail "upload/SHA256SUMS does not match BUNDLE_HASHES"
(cd upload && sha256sum -c SHA256SUMS >/dev/null)
"$gate" check-upload --out upload --tag "$tag" --version "$version"
assets="$("$gate" publish-args --dir upload --tag "$tag" --version "$version")"
[ -n "$assets" ] || fail "the public asset contract is empty"

tmpdir="$(mktemp -d)"
trap 'rm -rf "$tmpdir"' EXIT
notes_file="$tmpdir/release-notes.md"
expected_file="$tmpdir/expected-assets.txt"

# The GitHub Release body is the version's section of the reviewed candidate CHANGELOG, without the
# heading. A missing, blank or wrong-version section fails HERE, before any tag, draft or upload.
# A tagged recovery may additionally resolve a manifest-bound historical note (tag + peeled SHA +
# body SHA256) when its tag tree predates its own CHANGELOG section; a new candidate never can.
notes_args=(--changelog CHANGELOG.md --version "$version" --out "$notes_file")
if [ "$mode" = recovery ]; then
  notes_args+=(--recovery --history-dir "$script_dir/historical-release-notes" --tag "$tag" --tag-sha "$sha")
fi
python3 "$notes_gate" "${notes_args[@]}"
"$gate" expected-assets --tag "$tag" --version "$version" > "$expected_file"
[ -s "$expected_file" ] || fail "the public asset contract is empty"

# The authority check is shared by both modes and re-run immediately before promotion.
check_authority() {
  local -a recovery_args=()
  case "$mode" in
    candidate)
      bash "$approval_gate" check \
        --candidate "$sha" --version "$version" --workflow kernel-release.yml
      # E09: a kernel release may have recovered its Verify/contract evidence from the reusable
      # workflow calls inside THIS SAME RUN. `evidence-state` needs the kernel run id and attempt
      # to accept that evidence; stage and the pre-publish check pass the same identity. The env is
      # set by kernel-release's publish step only; a tagged recovery is a different workflow run
      # with no in-run producer evidence and must not forward these values.
      if [ -n "${RELEASE_RECOVERY_RUN:-}${RELEASE_RECOVERY_ATTEMPT:-}" ]; then
        [ -n "${RELEASE_RECOVERY_RUN:-}" ] && [ -n "${RELEASE_RECOVERY_ATTEMPT:-}" ] ||
          fail "RELEASE_RECOVERY_RUN and RELEASE_RECOVERY_ATTEMPT must be set together"
        [[ "$RELEASE_RECOVERY_RUN" =~ ^[1-9][0-9]*$ && "$RELEASE_RECOVERY_ATTEMPT" =~ ^[1-9][0-9]*$ ]] ||
          fail "RELEASE_RECOVERY_RUN/RELEASE_RECOVERY_ATTEMPT must be positive integers"
        recovery_args=(--recovery-run "$RELEASE_RECOVERY_RUN" --recovery-attempt "$RELEASE_RECOVERY_ATTEMPT")
      fi
      ;;
    recovery)
      if [ -n "${RELEASE_RECOVERY_RUN:-}${RELEASE_RECOVERY_ATTEMPT:-}" ]; then
        fail "RELEASE_RECOVERY_RUN/RELEASE_RECOVERY_ATTEMPT are only valid for the kernel's own candidate run, not a tagged recovery"
      fi
      bash "$approval_gate" check-recovery \
        --candidate "$sha" --version "$version" --tag "$tag" \
        --bundle-sha256 "$bundle_hashes"
      ;;
  esac
  # E10: tagged recovery never accepts the candidate-only frozen producer reuse plan.
  if [ "$mode" = recovery ] && [ -n "${RELEASE_REUSE_PLAN:-}" ]; then
    fail "RELEASE_REUSE_PLAN is only valid for the kernel candidate mode, not a tagged recovery"
  fi
  "$evidence_gate" evidence-state \
    --repo "$repo" --sha "$sha" \
    ${recovery_args[@]+"${recovery_args[@]}"} \
    --workflow verify.yml \
    --workflow release-contract-verify.yml \
    --workflow native-macos.yml \
    --out release-evidence-state.json
  # E10: a candidate that reused a standalone linux producer artifact re-checks its frozen reuse
  # plan only AFTER evidence-state succeeded, as the final authority check before returning to the
  # caller's draft-to-public promotion. check_authority runs before the first release write and
  # again immediately before promotion; running after the Verify/contract/native evidence queries
  # means a newer same-SHA failure/in-flight/cancellation run, a re-run, expiry or changed digest
  # that appears while those queries run is still seen before promotion. The draft is kept;
  # nothing is deleted or made public.
  if [ "$mode" = candidate ] && [ -n "${RELEASE_REUSE_PLAN:-}" ]; then
    [ -f "$RELEASE_REUSE_PLAN" ] || fail \
      "RELEASE_REUSE_PLAN is set but '$RELEASE_REUSE_PLAN' does not exist; refusing to publish a bundle whose reused linux artifact cannot be re-checked"
    "$evidence_gate" producer-reuse-recheck --repo "$repo" --sha "$sha" --plan "$RELEASE_REUSE_PLAN"
  fi
}

# Nothing has been written to GitHub yet. Notes, authorization and live evidence must all pass now.
check_authority

# Tag only after the staged bundle and the authority checks passed. A rerun can reuse the same tag,
# and a concurrent change cannot move an existing tag. Recovery never creates a tag.
if git ls-remote --exit-code --refs origin "refs/tags/$tag" > remote-tag; then
  echo "Checking existing tag $tag"
else
  test "$?" -eq 2
  if [ "$mode" = recovery ]; then
    fail "recovery requires the existing tag $tag on origin; this entry never creates a tag"
  fi
  git -c user.name='JieJieBox release' -c user.email='actions@users.noreply.github.com' \
    tag -a "$tag" -m "Release $tag" "$sha"
  git push origin "refs/tags/$tag"
fi
git fetch origin "refs/tags/$tag:refs/tags/$tag"
actual="$(git rev-parse "$tag^{commit}")"
[ "$actual" = "$sha" ] || fail "remote tag $tag points at $actual, not the candidate $sha"

# Find a draft as well as a public release. Only add absent assets to a draft; conflicting assets
# are never overwritten and unexpected existing assets are never deleted.
find_releases() {
  gh api --paginate --slurp "repos/$repo/releases?per_page=100" |
    jq -e --arg tag "$tag" '[.[][] | select(.tag_name == $tag)]' > "$tmpdir/release-matches.json"
  [ "$(jq 'length' "$tmpdir/release-matches.json")" -le 1 ] ||
    fail "more than one release already carries $tag; a duplicate cannot be resolved automatically"
  jq '.[0] // {}' "$tmpdir/release-matches.json" > "$tmpdir/release.json"
}
find_releases
created=false
if [ "$(jq -r '.id // empty' "$tmpdir/release.json")" = "" ]; then
  echo "creating draft release $tag"
  gh release create "$tag" --verify-tag --draft --title "$release_title" --notes-file "$notes_file"
  created=true
  # The by-tag REST endpoint only returns published releases. Resolve the draft through the
  # paginated list and pin its numeric id; every read below then uses that id.
  for _ in 1 2 3 4 5; do
    find_releases
    [ -n "$(jq -r '.id // empty' "$tmpdir/release.json")" ] && break
    sleep 2
  done
fi
release_id="$(jq -r '.id // empty' "$tmpdir/release.json")"
[[ "$release_id" =~ ^[1-9][0-9]*$ ]] || fail "could not resolve the numeric id of the release $tag"
draft="$(jq -r '.draft // false' "$tmpdir/release.json")"
case "$draft" in
  true)
    if [ "$created" = false ]; then echo "reusing existing draft release $tag (id $release_id)"; fi ;;
  false) echo "release $tag already exists and is public; reading it back without writing" ;;
  *) fail "existing release $tag has no boolean draft state" ;;
esac

readback() {
  local expect_draft="$1"
  shift
  "$evidence_gate" verify-public-release \
    --repo "$repo" --tag "$tag" --version "$version" \
    --dir upload --notes-file "$notes_file" --expect-draft "$expect_draft" \
    --title "$release_title" --expected-assets-file "$expected_file" --tag-sha "$sha" \
    --release-id "$release_id" "$@"
}

refresh_release() {
  gh api "repos/$repo/releases/$release_id" > "$tmpdir/release-current.json"
  jq -e 'type == "object"' "$tmpdir/release-current.json" >/dev/null
}

if [ "$draft" = true ]; then
  # The draft, if resumed, may be missing assets but must otherwise pass: no extras, no digest
  # conflict, title/body/state correct. This runs BEFORE the first upload of this invocation.
  readback true --allow-missing
  refresh_release
  missing=()
  while IFS= read -r name; do
    [ -n "$name" ] || continue
    if ! jq -e --arg n "$name" 'any(.assets[]?; .name == $n)' "$tmpdir/release-current.json" >/dev/null; then
      missing+=("upload/$name")
    fi
  done < "$expected_file"
  if [ "${#missing[@]}" -gt 0 ]; then
    echo "uploading ${#missing[@]} missing asset(s) to draft $tag:"
    printf '  %s\n' "${missing[@]}"
    gh release upload "$tag" "${missing[@]}"
  fi
  # Complete asset set, digests and body are proved from the API once more before promotion.
  readback true
  # The draft is complete but not public yet. Re-read authorization and the latest attempt of every
  # evidence gate now: a later same-SHA failure/cancellation since the start of this script revokes
  # the earlier green and must block the irreversible promotion.
  check_authority
  gh release edit "$tag" --draft=false --prerelease=false
fi

# Public readback: non-draft, stable, title/body, full asset set and SHA256 digests, tag target.
readback false
gh api "repos/$repo/releases/$release_id" | jq -r '.html_url // empty' > release-url
test -s release-url || fail "the public release $tag has no html_url"
echo "Published $tag at $sha: $(cat release-url)" >> "${GITHUB_STEP_SUMMARY:-/dev/null}"
