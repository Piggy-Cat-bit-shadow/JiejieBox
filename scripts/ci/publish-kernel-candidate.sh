#!/usr/bin/env bash
set -euo pipefail

tag="v${VERSION:?}"
gate=./scripts/ci/release-artifacts.sh
repo="${GITHUB_REPOSITORY:?}"

# Every comparison below reads jq's output as shell text. Windows builds of jq end their output lines
# with CRLF, and an untrimmed CR turns an equal digest into a "conflict" and a valid asset name into a
# mismatch - a refusal for a reason that has nothing to do with the release. Normalise once here
# instead of at each call site; `pipefail` keeps jq's own exit status on the pipeline.
jq() { command jq "$@" | tr -d '\r'; }

test "$(git rev-parse HEAD)" = "${GITHUB_SHA:?}"
test "$(cat release/JIEJIE_VERSION)" = "$VERSION"
printf '%s  upload/SHA256SUMS\n' "${BUNDLE_HASHES:?}" | sha256sum -c -
(cd upload && sha256sum -c SHA256SUMS)
"$gate" check-upload --out upload --tag "$tag" --version "$VERSION"
assets="$("$gate" publish-args --dir upload --tag "$tag" --version "$VERSION")"

# Tag only after the staged bundle has passed all checks. A rerun can reuse
# the same tag, and a concurrent change cannot move an existing tag.
if git ls-remote --exit-code --refs origin "refs/tags/$tag" > remote-tag; then
  echo "Checking existing tag $tag"
else
  test "$?" -eq 2
  git -c user.name='JiejieBox release' -c user.email='actions@users.noreply.github.com' \
    tag -a "$tag" -m "Release $tag" "$GITHUB_SHA"
  git push origin "refs/tags/$tag"
fi
git fetch origin "refs/tags/$tag:refs/tags/$tag"
actual="$(git rev-parse "$tag^{commit}")"
if [ "$actual" != "$GITHUB_SHA" ]; then
  echo "refusing to publish: remote tag $tag points at $actual, not the candidate $GITHUB_SHA" >&2
  exit 1
fi

# Find a draft as well as a public release. Only add absent assets to a draft.
# Conflicting assets are never overwritten.
gh api --paginate --slurp "repos/$repo/releases?per_page=100" |
  jq -e --arg tag "$tag" '[.[][] | select(.tag_name == $tag)]' > release-matches.json
if [ "$(jq 'length' release-matches.json)" -gt 1 ]; then
  echo "refusing to publish: more than one release already carries $tag; a duplicate cannot be resolved automatically" >&2
  exit 1
fi
jq '.[0] // {}' release-matches.json > release.json
if [ "$(jq -r '.id // empty' release.json)" = "" ]; then
  gh release create "$tag" --verify-tag --draft --title "$tag" --notes-file .github/RELEASE_NOTES.md
  draft=true
else
  draft="$(jq -r '.draft' release.json)"
  test "$(jq -r '.prerelease' release.json)" = false
fi
verify_assets() {
  local allow_missing="$1" path name digest
  local -a missing=()
  gh release view "$tag" --json databaseId --jq '.databaseId' > release-id
  gh api --paginate --slurp "repos/$repo/releases/$(cat release-id)/assets?per_page=100" |
    jq '[.[][]]' > release-assets.json
  while IFS= read -r name; do
    if ! grep -Fxq "upload/$name" <<<"$assets"; then
      echo "refusing to publish: release $tag already carries $name, which this bundle does not produce" >&2
      exit 1
    fi
  done < <(jq -r '.[].name' release-assets.json)
  while IFS= read -r path; do
    name="${path##*/}"
    digest="$(jq -r --arg name "$name" '.[] | select(.name == $name) | .digest // "missing-digest"' release-assets.json)"
    if [ -z "$digest" ] && [ "$allow_missing" = true ]; then
      missing+=("$path")
    else
      expected="sha256:$(sha256sum "$path" | cut -d ' ' -f 1)"
      if [ "$digest" != "$expected" ]; then
        echo "refusing to publish: existing asset $name has digest $digest, the staged bundle has $expected" >&2
        exit 1
      fi
    fi
  done <<<"$assets"
  if [ "${#missing[@]}" -gt 0 ]; then
    gh release upload "$tag" "${missing[@]}"
  fi
}
verify_assets "$draft"
verify_assets false
if [ "$draft" = true ]; then
  gh release edit "$tag" --draft=false --prerelease=false
fi
verify_assets false
gh release view "$tag" --json isDraft,isPrerelease,url --jq 'select(.isDraft == false and .isPrerelease == false) | .url' > release-url
test -s release-url
echo "Published $tag at $GITHUB_SHA: $(cat release-url)" >> "$GITHUB_STEP_SUMMARY"
