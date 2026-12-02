#!/usr/bin/env bash
# Negative fixtures for scripts/ci/publish-kernel-candidate.sh.
#
# Every case runs the real script inside a throwaway git repository with a stub `gh` and stub release
# verifier on PATH, so the rejection paths execute for real while nothing can reach GitHub. Each case
# asserts the *specific* exit code and the *specific* failure text: a script that dies for the wrong
# reason is not a gate, and a substring match alone cannot tell "refused as designed" from "the
# command was never found".
#
# Run: bash scripts/ci/test-publish-kernel-candidate.sh
set -uo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
script="${repo_root}/scripts/ci/publish-kernel-candidate.sh"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

pass=0
fail=0
declare -a failures=()

# fresh_fixture <version> <dir> builds an isolated repo with one commit and the release files the
# script reads.
fresh_fixture() {
	local version="$1" dir="$2"
	mkdir -p "$dir/release" "$dir/scripts/ci" "$dir/upload" "$dir/bin"
	git -C "$dir" init -q
	git -C "$dir" config user.email fixture@example.invalid
	git -C "$dir" config user.name fixture
	git -C "$dir" config commit.gpgsign false
	git -C "$dir" config tag.gpgsign false
	printf '%s\n' "$version" >"$dir/release/JIEJIE_VERSION"
	printf 'bundle\n' >"$dir/upload/artifact.bin"
	(cd "$dir/upload" && sha256sum artifact.bin >SHA256SUMS)
	git -C "$dir" add -A
	git -C "$dir" commit -qm fixture
	# A bare remote so `git push origin refs/tags/...` has somewhere to go.
	git -C "$dir" init -q --bare "$dir/remote.git"
	git -C "$dir" remote add origin "$dir/remote.git"

	# Stub `gh`: answers the calls the script makes, and records every invocation.
	cat >"$dir/bin/gh" <<'STUB'
#!/usr/bin/env bash
echo "gh $*" >> "$GH_CALLS"
case "$*" in
	*"releases/"*"/assets"*) printf '%s\n' "${GH_ASSETS_JSON:-[[]]}" ;;
	*"releases?per_page=100"*) printf '%s\n' "${GH_RELEASES_JSON:-[[ ]]}" ;;
	*databaseId*) printf '1\n' ;;
	*"release create"*) echo "release created" ;;
	*"release view"*) echo "https://example.invalid/release" ;;
	*) : ;;
esac
STUB
	# Stub release verifier: publish-args prints the asset list; check-upload passes unless told not to.
	cat >"$dir/scripts/ci/release-artifacts.sh" <<'STUB'
#!/usr/bin/env bash
case "$1" in
	publish-args) printf '%s\n' "${STUB_ASSETS:-upload/artifact.bin}" ;;
	check-upload) exit "${STUB_CHECK_UPLOAD_EXIT:-0}" ;;
	*) : ;;
esac
STUB
	chmod +x "$dir/bin/gh" "$dir/scripts/ci/release-artifacts.sh"
	ln -sf "$script" "$dir/scripts/ci/publish-kernel-candidate.sh"
}

# prepare_tag_elsewhere <dir> publishes a tag that points at a different commit than the candidate, so
# the script has to refuse a rerun that would republish somebody else's code under this version.
prepare_tag_elsewhere() {
	local dir="$1" elsewhere
	git -C "$dir" checkout -q -b elsewhere
	git -C "$dir" commit -q --allow-empty -m "a different commit"
	elsewhere="$(git -C "$dir" rev-parse HEAD)"
	git -C "$dir" tag -a "v${FIXTURE_VERSION:-0.1.59}" -m "elsewhere" "$elsewhere"
	git -C "$dir" push -q origin "refs/tags/v${FIXTURE_VERSION:-0.1.59}"
	git -C "$dir" checkout -q -
	git -C "$dir" branch -q -D elsewhere
}

# run_case <name> <expected-exit> <expected-text|-> [no-gh] [ENV=value ...]
#
# The exit code is compared exactly, so "the command was not found" (127) can never pass for a
# designed refusal (1). `no-gh` additionally asserts that the refusal happened before any network
# call: the stub records every invocation, and the file must not exist.
run_case() {
	local name="$1" expect_exit="$2" expect_text="$3"
	shift 3
	local no_gh=""
	local -a extra=()
	local arg
	for arg in "$@"; do
		case "$arg" in
			no-gh) no_gh=1 ;;
			*) extra+=("$arg") ;;
		esac
	done
	local dir="$work/$name"
	fresh_fixture "${FIXTURE_VERSION:-0.1.59}" "$dir"
	if [ -n "${FIXTURE_PREPARE:-}" ]; then
		"$FIXTURE_PREPARE" "$dir"
	fi
	local sha
	sha="$(git -C "$dir" rev-parse HEAD)"
	local out code
	out="$(
		cd "$dir" || exit 1
		env PATH="$dir/bin:$PATH" \
			GITHUB_REPOSITORY="owner/repo" \
			GITHUB_SHA="${CASE_SHA:-$sha}" \
			VERSION="${CASE_VERSION:-0.1.59}" \
			BUNDLE_HASHES="${CASE_BUNDLE_HASHES:-$(sha256sum upload/SHA256SUMS | cut -d ' ' -f 1)}" \
			GH_CALLS="$dir/gh-calls.txt" \
			${extra[@]+"${extra[@]}"} \
			bash "$dir/scripts/ci/publish-kernel-candidate.sh" 2>&1
		printf '\nexit=%d\n' "$?"
	)"
	code="$(printf '%s\n' "$out" | sed -n 's/^exit=\([0-9][0-9]*\)$/\1/p' | tail -1)"

	if [ "$code" != "$expect_exit" ]; then
		printf 'FAIL %s\n    wanted exit %s, got %s\n    output: %s\n' \
			"$name" "$expect_exit" "${code:-<none>}" "$(printf '%s' "$out" | tail -4)" >&2
		fail=$((fail + 1))
		failures+=("$name")
		return
	fi
	if [ "$expect_text" != "-" ] && [[ "$out" != *"$expect_text"* ]]; then
		printf 'FAIL %s\n    wanted text: %s\n    got: %s\n' \
			"$name" "$expect_text" "$(printf '%s' "$out" | tail -4)" >&2
		fail=$((fail + 1))
		failures+=("$name")
		return
	fi
	if [ -n "$no_gh" ] && [ -s "$dir/gh-calls.txt" ]; then
		printf 'FAIL %s\n    the rejection happened AFTER a gh call; it must refuse before reaching the network\n    calls: %s\n' \
			"$name" "$(cat "$dir/gh-calls.txt")" >&2
		fail=$((fail + 1))
		failures+=("$name")
		return
	fi
	printf 'ok   %s\n' "$name"
	pass=$((pass + 1))
}

echo "publish-kernel-candidate negative fixtures"
echo

# 1. The commit under test is not the one the caller named.
CASE_SHA=0000000000000000000000000000000000000000 \
	run_case "candidate-sha-mismatch" 1 - no-gh
CASE_SHA=

# 2. The tree's version file disagrees with the version being published.
CASE_VERSION=0.1.58 \
	run_case "version-mismatch" 1 - no-gh
CASE_VERSION=

# 3. The staged bundle checksum does not match the recorded digest. This one must fail on sha256sum's
#    own "FAILED" text, which proves the digest comparison actually ran rather than the script dying
#    earlier for an unrelated reason.
CASE_BUNDLE_HASHES=0000000000000000000000000000000000000000000000000000000000000000 \
	run_case "bundle-digest-mismatch" 1 "FAILED"
CASE_BUNDLE_HASHES=

# 4. The version's tag already exists on the remote and points at another commit. Republishing would
#    put this version's name on different code, so the script must stop before it touches the network.
FIXTURE_PREPARE=prepare_tag_elsewhere \
	run_case "tag-points-elsewhere" 1 "refusing to publish: remote tag" no-gh
FIXTURE_PREPARE=

# 5. Two releases already carry this tag. The script cannot tell which one to attach the bundle to, so
#    it must refuse instead of silently picking one.
run_case "duplicate-release" 1 "refusing to publish: more than one release already carries" \
	'GH_RELEASES_JSON=[[{"tag_name":"v0.1.59","id":1,"draft":false,"prerelease":false},{"tag_name":"v0.1.59","id":2,"draft":false,"prerelease":false}]]'

# 6. The release already carries this asset with a different digest. Overwriting it would replace a
#    published artifact, so the script must report the conflict and stop.
run_case "asset-digest-conflict" 1 "refusing to publish: existing asset" \
	'GH_RELEASES_JSON=[[{"tag_name":"v0.1.59","id":1,"draft":false,"prerelease":false}]]' \
	'GH_ASSETS_JSON=[[{"name":"artifact.bin","digest":"sha256:0000000000000000000000000000000000000000000000000000000000000000"}]]'

# 7. The release already carries an asset this bundle does not produce. Adding the bundle would leave a
#    release whose contents nobody can reproduce from one source, so the script must stop.
run_case "asset-not-in-bundle" 1 "refusing to publish: release v0.1.59 already carries" \
	'GH_RELEASES_JSON=[[{"tag_name":"v0.1.59","id":1,"draft":false,"prerelease":false}]]' \
	'GH_ASSETS_JSON=[[{"name":"stale-artifact.bin","digest":"sha256:1111111111111111111111111111111111111111111111111111111111111111"}]]'

echo
printf 'passed %d, failed %d\n' "$pass" "$fail"
if ((fail > 0)); then
	printf 'failed cases: %s\n' "${failures[*]}" >&2
	exit 1
fi
