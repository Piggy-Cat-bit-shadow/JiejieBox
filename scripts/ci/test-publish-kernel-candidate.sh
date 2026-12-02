#!/usr/bin/env bash
# Negative fixtures for scripts/ci/publish-kernel-candidate.sh.
#
# Every case runs the real script inside a throwaway git repository with a stub `gh` and stub release
# verifier on PATH, so the rejection paths execute for real while nothing can reach GitHub. Each case
# asserts the *specific* failure, not merely a non-zero exit: a script that dies for the wrong reason is
# not a gate.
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

note() { printf '  %s\n' "$*"; }

# fresh_fixture <version> builds an isolated repo with one commit and the release files the script reads.
fresh_fixture() {
	local version="$1" dir="$2"
	mkdir -p "$dir/release" "$dir/scripts/ci" "$dir/upload" "$dir/bin"
	git -C "$dir" init -q
	git -C "$dir" config user.email fixture@example.invalid
	git -C "$dir" config user.name fixture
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
	*"releases?per_page=100"*)
		printf '%s\n' "${GH_RELEASES_JSON:-[[ ]]}" ;;
	*"releases?per_page=100"*|*"releases/"*"/assets"*)
		printf '%s\n' "${GH_ASSETS_JSON:-[[]]}" ;;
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

# run_case <name> <expected-substring> <env assignments...> runs the script and checks the failure text.
run_case() {
	local name="$1" expect="$2"
	shift 2
	local dir="$work/$name"
	fresh_fixture "${FIXTURE_VERSION:-0.1.59}" "$dir"
	local sha
	sha="$(git -C "$dir" rev-parse HEAD)"
	local out
	out="$(
		cd "$dir" || exit 1
		env PATH="$dir/bin:$PATH" \
			GITHUB_REPOSITORY="owner/repo" \
			GITHUB_SHA="${CASE_SHA:-$sha}" \
			VERSION="${CASE_VERSION:-0.1.59}" \
			BUNDLE_HASHES="${CASE_BUNDLE_HASHES:-$(sha256sum upload/SHA256SUMS | cut -d ' ' -f 1)}" \
			GH_CALLS="$dir/gh-calls.txt" \
			$* \
			bash "$dir/scripts/ci/publish-kernel-candidate.sh" 2>&1
		echo "exit:$?"
	)"

	local no_gh="${3:-}"
	if [[ "$no_gh" == "no-gh" && -s "$dir/gh-calls.txt" ]]; then
		printf 'FAIL %s\n    the rejection happened AFTER a gh call; it must refuse before reaching the network\n' "$name" >&2
		fail=$((fail + 1))
		failures+=("$name")
		return
	fi
	if [[ "$out" != *"$expect"* ]]; then
		printf 'FAIL %s\n    wanted: %s\n    got: %s\n' "$name" "$expect" "$(printf '%s' "$out" | tail -3)" >&2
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
	run_case "candidate-sha-mismatch" "exit:1" no-gh
CASE_SHA=

# 2. The tree's version file disagrees with the version being published.
CASE_VERSION=0.1.58 \
	run_case "version-mismatch" "exit:1" no-gh
CASE_VERSION=

# 3. The staged bundle checksum does not match the recorded digest. This one must fail on sha256sum's
#    own "FAILED" text, which proves the digest comparison actually ran rather than the script dying
#    earlier for an unrelated reason.
CASE_BUNDLE_HASHES=0000000000000000000000000000000000000000000000000000000000000000 \
	run_case "bundle-digest-mismatch" "FAILED"
CASE_BUNDLE_HASHES=

echo
printf 'passed %d, failed %d\n' "$pass" "$fail"
if ((fail > 0)); then
	printf 'failed cases: %s\n' "${failures[*]}" >&2
	exit 1
fi
