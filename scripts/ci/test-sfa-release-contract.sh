#!/usr/bin/env bash
# Behavioural checks for the SFA APK's place in the public release contract.
#
# The release gate is a set of shell functions that derive the published asset names. These cases
# drive the real `release-artifacts.sh`:
#
#   * the default/historical asset set is unchanged - no SFA name appears without the flag;
#   * turning SFA on adds exactly the two updater APKs and the metadata;
#   * `check-upload` accepts that set, refuses it when one APK is missing, and names the file;
#   * a staging directory that carries SFA names while the flag is off is refused as non-public.
#
# They need no `gh`, no Android SDK and no network: `check-upload` is a pure directory/contract
# check, which is exactly the property that lets it be the last gate before publishing.
set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "$here/../.." && pwd)"
gate="$repo_root/scripts/ci/release-artifacts.sh"
version="$(tr -d '[:space:]' < "$repo_root/release/JIEJIE_VERSION")"
tag="v$version"
[ -n "$version" ] || { echo "FAIL: release/JIEJIE_VERSION is empty" >&2; exit 1; }

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
failures=0

report() {
  local name="$1" rc="$2" detail="${3:-}"
  if [ "$rc" -eq 0 ]; then
    printf 'PASS  %s\n' "$name"
  else
    printf 'FAIL  %s%s\n' "$name" "${detail:+ - $detail}" >&2
    failures=$((failures + 1))
  fi
}

plain_assets="$(RELEASE_EXTRA_PLATFORMS=true "$gate" expected-assets --tag "$tag" --version "$version")"
sfa_assets="$(RELEASE_EXTRA_PLATFORMS=true RELEASE_SFA_APK=true "$gate" expected-assets --tag "$tag" --version "$version")"

# Historical/default contract: no SFA name, and the pre-SFA count is untouched.
if ! printf '%s\n' "$plain_assets" | grep -q 'JiejieBox-'; then
  report "default asset set carries no SFA APK" 0
else
  report "default asset set carries no SFA APK" 1 "got $(printf '%s' "$plain_assets" | tr '\n' ' ')"
fi
plain_count="$(printf '%s\n' "$plain_assets" | grep -c .)"
if [ "$plain_count" -eq 7 ]; then
  report "default asset set still has 7 names (6 binaries + SHA256SUMS)" 0
else
  report "default asset set still has 7 names (6 binaries + SHA256SUMS)" 1 "got $plain_count"
fi

for name in \
  "JiejieBox-${version}-arm64-v8a.apk" \
  "JiejieBox-${version}-x86_64.apk" \
  "JiejieBox-version-metadata.json"; do
  if printf '%s\n' "$sfa_assets" | grep -qxF -- "$name"; then
    report "SFA contract carries $name" 0
  else
    report "SFA contract carries $name" 1 "contract: $(printf '%s' "$sfa_assets" | tr '\n' ' ')"
  fi
done
sfa_count="$(printf '%s\n' "$sfa_assets" | grep -c .)"
if [ "$sfa_count" -eq 10 ]; then
  report "SFA contract adds exactly 3 names to the 7-name default" 0
else
  report "SFA contract adds exactly 3 names to the 7-name default" 1 "got $sfa_count"
fi

# A staging directory that has every expected public file, with a manifest that verifies. The
# content is irrelevant to `check-upload`; the point is the NAME set and the missing-file refusal.
make_upload() {
  local dir="$1" names="$2"
  rm -rf "$dir"
  mkdir -p "$dir"
  while IFS= read -r name; do
    [ -n "$name" ] || continue
    [ "$name" = SHA256SUMS ] && continue
    printf 'fixture for %s\n' "$name" > "$dir/$name"
  done <<< "$names"
  ( cd "$dir" && sha256sum $(printf '%s\n' "$names" | grep -vx SHA256SUMS) > SHA256SUMS )
}

make_upload "$work/upload-sfa" "$sfa_assets"
if ( cd "$work/upload-sfa" && sha256sum -c SHA256SUMS >/dev/null 2>&1 ); then
  report "SFA fixture manifest verifies before check-upload" 0
else
  report "SFA fixture manifest verifies before check-upload" 1
fi

rc=0
RELEASE_EXTRA_PLATFORMS=true RELEASE_SFA_APK=true "$gate" check-upload \
  --out "$work/upload-sfa" --tag "$tag" --version "$version" >"$work/ok.out" 2>&1 || rc=$?
report "check-upload accepts the full SFA contract" "$rc" "$(tail -n 2 "$work/ok.out" | tr '\n' ' ')"

rm -f "$work/upload-sfa/JiejieBox-${version}-x86_64.apk"
rc=0
RELEASE_EXTRA_PLATFORMS=true RELEASE_SFA_APK=true "$gate" check-upload \
  --out "$work/upload-sfa" --tag "$tag" --version "$version" >"$work/missing.out" 2>&1 || rc=$?
if [ "$rc" -ne 0 ] && grep -qF "JiejieBox-${version}-x86_64.apk" "$work/missing.out"; then
  report "check-upload refuses a missing SFA APK and names it" 0
else
  report "check-upload refuses a missing SFA APK and names it" 1 \
    "rc=$rc output=$(tail -n 4 "$work/missing.out" | tr '\n' ' ')"
fi

# The same directory with SFA names but the historical flag off: those files are not public
# deliverables for this tag, so the old path must refuse them rather than silently ignore them.
make_upload "$work/upload-sfa" "$sfa_assets"
rc=0
RELEASE_EXTRA_PLATFORMS=true "$gate" check-upload \
  --out "$work/upload-sfa" --tag "$tag" --version "$version" >"$work/extra.out" 2>&1 || rc=$?
if [ "$rc" -ne 0 ] && grep -qF 'not public deliverables' "$work/extra.out"; then
  report "historical contract refuses SFA files that the flag did not add" 0
else
  report "historical contract refuses SFA files that the flag did not add" 1 \
    "rc=$rc output=$(tail -n 4 "$work/extra.out" | tr '\n' ' ')"
fi

if [ "$failures" -ne 0 ]; then
  echo "FAIL: $failures SFA release-contract case(s) failed" >&2
  exit 1
fi
echo "all SFA release-contract cases passed"
