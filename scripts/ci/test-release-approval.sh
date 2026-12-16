#!/usr/bin/env bash
# Fixtures for scripts/ci/release-approval.sh.
#
# The approval record is the thing that stands between a candidate and a release write, so reading the
# checker is not evidence that it refuses anything. Every case below builds a throwaway git repository
# with a bare `origin`, writes (or deliberately does not write) an approval tag, and runs the real
# checker against it.
#
# The three rejections the release process actually needs are covered by name:
#   * bypass           - no record at all, and a hand-pushed lightweight tag that carries no body;
#   * reuse            - a record from an older version, and a record whose candidate is another commit;
#   * candidate change - the record is intact but the release inputs it covers are not the ones here.
# plus conditional verdicts, failed evidence and a surface the record does not list.
#
# Each case asserts an EXACT exit code and the specific refusal text, so a checker that dies for an
# unrelated reason (a missing command, a syntax error) cannot pass as a designed refusal.
#
# Run: bash scripts/ci/test-release-approval.sh
set -uo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
checker="${repo_root}/scripts/ci/release-approval.sh"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

pass=0
fail=0
declare -a failures=()

fresh_fixture() {
	local dir="$1"
	mkdir -p "$dir/release"
	git -C "$dir" init -q
	git -C "$dir" config user.email fixture@example.invalid
	git -C "$dir" config user.name fixture
	git -C "$dir" config commit.gpgsign false
	git -C "$dir" config tag.gpgsign false
	printf '%s\n' '{"schema":1,"release_version":"0.1.59","go_modules":[]}' >"$dir/release/source-lock.json"
	git -C "$dir" add -A
	git -C "$dir" commit -qm candidate
	git -C "$dir" init -q --bare "$dir/remote.git"
	git -C "$dir" remote add origin "$dir/remote.git"
}

# prepare_record <dir> writes and pushes an annotated approval tag built from the CASE_* environment.
prepare_record() {
	local dir="$1" version candidate blob verdict workflows evidence record
	version="${CASE_TAG_VERSION:-0.1.59}"
	candidate="${CASE_CANDIDATE:-$(git -C "$dir" rev-parse HEAD)}"
	blob="${CASE_LOCK_BLOB:-$(git -C "$dir" rev-parse "HEAD:release/source-lock.json")}"
	verdict="${CASE_VERDICT:-pass}"
	workflows="${CASE_WORKFLOWS:-[\"verify.yml\",\"release-contract-verify.yml\",\"native-macos.yml\",\"kernel-release.yml\"]}"
	evidence="${CASE_EVIDENCE:-}"
	if [ -z "$evidence" ]; then
		evidence="$(jq -nc --arg sha "$candidate" --argjson wf "$workflows" \
			'[$wf[]
			  | {workflow: ., run_id: 123456, head_sha: $sha, conclusion: "success"}
			  | if .workflow == "native-macos.yml" then
			      . + {run_attempt: 1, job_id: 789, job_name: "Release macOS unit suite and Naive UoT contract",
			           job_conclusion: "success", job_status: "completed",
			           steps: [
			             {name: "release macOS unit suite (Darwin tags)", conclusion: "success", status: "completed"},
			             {name: "the UoT write contract under the shipped Darwin profile", conclusion: "success", status: "completed"}
			           ]}
			    else . end]')"
	fi
	# A literal SELF lets a case name the candidate it is running against without knowing its id.
	evidence="${evidence//SELF/$candidate}"
	client_plan="${CASE_CLIENT_PLAN:-}"
	if [ -z "$client_plan" ]; then
		client_plan="$(jq -nc --arg v "$version" \
			'{satelite: $v, ios_testflight: $v, macos_testflight: $v}')"
	fi
	record="$(jq -n --arg version "${CASE_RECORD_VERSION:-$version}" --arg sha "$candidate" --arg blob "$blob" \
		--arg verdict "$verdict" --argjson workflows "$workflows" --argjson evidence "$evidence" \
		--arg reviewer "${CASE_REVIEWER-codex-approver}" --arg source "review fixture" \
		--argjson client_plan "$client_plan" \
		'{
			schema: 1,
			version: $version,
			candidate_sha: $sha,
			source_lock_blob: $blob,
			verdict: $verdict,
			reviewer: $reviewer,
			review_source: $source,
			approved_at: "2026-12-02T00:00:00Z",
			workflows: $workflows,
			evidence: $evidence,
			client_plan: $client_plan
		}')"
	printf '%s' "$record" >"$dir/record.json"
	git -C "$dir" tag -a "release-approval/v$version" -F "$dir/record.json"
	git -C "$dir" push -q origin "refs/tags/release-approval/v$version"
}

# prepare_lightweight <dir> pushes a tag that points straight at the commit: somebody hand-made it.
prepare_lightweight() {
	local dir="$1"
	git -C "$dir" tag "release-approval/v${CASE_TAG_VERSION:-0.1.59}"
	git -C "$dir" push -q origin "refs/tags/release-approval/v${CASE_TAG_VERSION:-0.1.59}"
}

# prepare_other_commit <dir> records an approval for a different commit than HEAD.
prepare_other_commit() {
	local dir="$1"
	git -C "$dir" checkout -q -b earlier
	git -C "$dir" commit -q --allow-empty -m "an earlier candidate"
	CASE_CANDIDATE="$(git -C "$dir" rev-parse HEAD)" prepare_record "$dir"
	git -C "$dir" checkout -q -
	git -C "$dir" branch -q -D earlier
}

run_case() {
	local name="$1" expect_exit="$2" expect_text="$3" prepare="${4:-}"
	local dir="$work/$name"
	fresh_fixture "$dir"
	if [ -n "$prepare" ]; then
		"$prepare" "$dir"
	fi
	local sha out code
	sha="$(git -C "$dir" rev-parse HEAD)"
	out="$(
		cd "$dir" || exit 1
		env PATH="$PATH" \
			bash "$checker" check \
			--candidate "$sha" \
			--version "${CASE_CHECK_VERSION:-0.1.59}" \
			--workflow "${CASE_WORKFLOW:-kernel-release.yml}" 2>&1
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
	if [[ "$out" != *"$expect_text"* ]]; then
		printf 'FAIL %s\n    wanted text: %s\n    got: %s\n' \
			"$name" "$expect_text" "$(printf '%s' "$out" | tail -4)" >&2
		fail=$((fail + 1))
		failures+=("$name")
		return
	fi
	printf 'ok   %s\n' "$name"
	pass=$((pass + 1))
}

echo "release approval fixtures"
echo

# 1. The approved candidate publishes.
run_case "approved" 0 "release approval: PASS" prepare_record

# 2. No record at all: the release has not been reviewed.
run_case "bypass-no-record" 1 "no approval record" ""

# 3. A tag somebody pushed by hand carries no body, so it carries no verdict.
run_case "bypass-lightweight-tag" 1 "not an annotated approval record" prepare_lightweight

# 4. An approval for an older version does not approve this one.
CASE_TAG_VERSION=0.1.58 \
	CASE_CHECK_VERSION=0.1.59 \
	run_case "reuse-old-version" 1 "no approval record" prepare_record
CASE_TAG_VERSION=

# 5. An approval whose candidate is another commit is not an approval of this candidate.
run_case "reuse-other-candidate" 1 "the approval covers candidate" prepare_other_commit

# 6. The record is intact, but the release inputs changed after it was written.
CASE_LOCK_BLOB=0123456789abcdef0123456789abcdef01234567 \
	run_case "candidate-inputs-changed" 1 "release inputs changed after approval" prepare_record
CASE_LOCK_BLOB=

# 7. A conditional verdict may not publish.
CASE_VERDICT=conditional \
	run_case "conditional-verdict" 1 "not 'pass'" prepare_record
CASE_VERDICT=

# 8. A run that failed is not evidence, even when the record lists it at this candidate.
CASE_EVIDENCE='[{"workflow":"verify.yml","run_id":7,"head_sha":"SELF","conclusion":"failure"},{"workflow":"release-contract-verify.yml","run_id":8,"head_sha":"SELF","conclusion":"success"},{"workflow":"kernel-release.yml","run_id":9,"head_sha":"SELF","conclusion":"success"}]' \
	run_case "evidence-not-successful" 1 "cites no completed success" prepare_record
CASE_EVIDENCE=

# 9. Evidence from another commit says nothing about this candidate.
CASE_EVIDENCE='[{"workflow":"verify.yml","run_id":8,"head_sha":"1111111111111111111111111111111111111111","conclusion":"success"}]' \
	run_case "evidence-other-commit" 1 "cites no completed success" prepare_record
CASE_EVIDENCE=

# 10. The record must cover the surface that is publishing.
CASE_WORKFLOWS='["verify.yml"]' \
	run_case "workflow-not-covered" 1 "does not cover kernel-release.yml" prepare_record
CASE_WORKFLOWS=

# 11. Every required gate must have a success at this candidate: a record that only cites Verify does
#     not cover the release contract.
CASE_EVIDENCE='[{"workflow":"verify.yml","run_id":9,"head_sha":"SELF","conclusion":"success"}]' \
	run_case "evidence-missing-required-gate" 1 "no success evidence for: release-contract-verify.yml" prepare_record
CASE_EVIDENCE=

# 11b. The writer and the reader must require the SAME gates. A record with Verify and the release
#      contract green but no Darwin native evidence is exactly the shape that let two formal releases
#      fail after approval, so it must be refused by name.
CASE_EVIDENCE='[{"workflow":"verify.yml","run_id":11,"head_sha":"SELF","conclusion":"success"},{"workflow":"release-contract-verify.yml","run_id":12,"head_sha":"SELF","conclusion":"success"}]' \
	run_case "evidence-missing-native-gate" 1 "no success evidence for: native-macos.yml" prepare_record
CASE_EVIDENCE=

# 12. A record filed under this version that names another one is not this version's approval.
CASE_RECORD_VERSION=0.1.58 \
	run_case "record-names-another-version" 1 "is for version '0.1.58'" prepare_record
CASE_RECORD_VERSION=

# 13. A record that does not say who approved it and where the verdict can be read is unusable.
CASE_REVIEWER= \
	run_case "no-reviewer" 1 "does not name its reviewer" prepare_record
unset CASE_REVIEWER

# 14. The version and the three client surfaces must be listed before a release.
CASE_CLIENT_PLAN='{}' \
	run_case "no-client-plan" 1 "carries no client plan" prepare_record
CASE_CLIENT_PLAN=

# 15. native-macos.yml approval evidence must bind the exact attempt's completed job and both
#     required steps; workflow-level success alone is not evidence for the macOS release suite.
CASE_EVIDENCE='[{"workflow":"verify.yml","run_id":1,"run_attempt":1,"head_sha":"SELF","conclusion":"success"},{"workflow":"release-contract-verify.yml","run_id":2,"run_attempt":1,"head_sha":"SELF","conclusion":"success"},{"workflow":"native-macos.yml","run_id":3,"run_attempt":1,"head_sha":"SELF","conclusion":"success"}]' \
	run_case "native-evidence-without-job" 1 "lacks a completed macOS release job with both required steps" prepare_record
CASE_EVIDENCE='[{"workflow":"verify.yml","run_id":1,"run_attempt":1,"head_sha":"SELF","conclusion":"success"},{"workflow":"release-contract-verify.yml","run_id":2,"run_attempt":1,"head_sha":"SELF","conclusion":"success"},{"workflow":"native-macos.yml","run_id":3,"run_attempt":1,"head_sha":"SELF","conclusion":"success","job_id":3,"job_name":"Release macOS unit suite and Naive UoT contract","job_conclusion":"skipped","job_status":"completed","steps":[{"name":"release macOS unit suite (Darwin tags)","conclusion":"success","status":"completed"},{"name":"the UoT write contract under the shipped Darwin profile","conclusion":"success","status":"completed"}]}]' \
	run_case "native-job-skipped" 1 "lacks a completed macOS release job with both required steps" prepare_record
CASE_EVIDENCE='[{"workflow":"verify.yml","run_id":1,"run_attempt":1,"head_sha":"SELF","conclusion":"success"},{"workflow":"release-contract-verify.yml","run_id":2,"run_attempt":1,"head_sha":"SELF","conclusion":"success"},{"workflow":"native-macos.yml","run_id":3,"run_attempt":1,"head_sha":"SELF","conclusion":"success","job_id":3,"job_name":"Release macOS unit suite and Naive UoT contract","job_conclusion":"success","job_status":"completed","steps":[{"name":"release macOS unit suite (Darwin tags)","conclusion":"skipped","status":"completed"},{"name":"the UoT write contract under the shipped Darwin profile","conclusion":"success","status":"completed"}]}]' \
	run_case "native-required-step-skipped" 1 "lacks a completed macOS release job with both required steps" prepare_record
CASE_EVIDENCE=

echo
printf 'passed %d, failed %d\n' "$pass" "$fail"
if ((fail > 0)); then
	printf 'failed cases: %s\n' "${failures[*]}" >&2
	exit 1
fi
