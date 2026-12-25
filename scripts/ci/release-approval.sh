#!/usr/bin/env bash
# Release approval: the machine-verifiable record a release write must present.
#
# The record is an annotated tag under `refs/tags/release-approval/v<version>`. Its tag message is the
# JSON body below, so the binding survives checkout, mirroring and the API alike, and the only way to
# change it is to move or delete the tag - which is audited by the host and is never done by this
# repository's tooling.
#
#     {
#       "schema": 1,
#       "version": "0.1.60",
#       "candidate_sha": "<40 hex, the exact commit a release may publish>",
#       "source_lock_blob": "<git blob id of release/source-lock.json at that commit>",
#       "verdict": "pass",
#       "reviewer": "<account that signed the verdict>",
#       "review_source": "<where the verdict can be read back>",
#       "approved_at": "<RFC 3339>",
#       "workflows": ["kernel-release.yml"],
#       "evidence": [
#         {"workflow": "verify.yml", "run_id": 123, "head_sha": "<40 hex>", "conclusion": "success"}
#       ],
#       "client_plan": {"satelite": "0.1.60", "ios_testflight": "0.1.60", "macos_testflight": "0.1.60"}
#     }
#
# `check` is the gate every release write runs. It answers one question: may THIS candidate publish
# under THIS version, given the approval record that exists right now? It fails closed - a missing
# record, a record for another candidate or version, a changed release input, a conditional verdict, a
# failed evidence entry and a hand-pushed tag that carries no record all end the release before any
# write.
#
# The record is only written by `.github/workflows/release-approval.yml`, which runs behind a
# protected GitHub Environment: that Environment is the write restriction, and this script is the read
# side of it. A self-declared file in the tree would not be evidence, so none is accepted.
#
# Usage:
#   bash scripts/ci/release-approval.sh check \
#     --candidate "$GITHUB_SHA" --version "$VERSION" --workflow kernel-release.yml
#   bash scripts/ci/release-approval.sh print-required --version 0.1.60 --candidate <sha>
set -euo pipefail

# Windows builds of jq end their output lines with CRLF and every value below is read as shell text.
# Normalise once; `pipefail` keeps jq's own exit status on the pipeline.
jq() { command jq "$@" | tr -d '\r'; }

note() { printf '%s\n' "$*" >&2; }
die() {
	printf 'release approval: refusing: %s\n' "$*" >&2
	exit 1
}

ref_for() { printf 'refs/tags/release-approval/v%s' "$1"; }
recovery_ref_for() { printf 'refs/tags/release-approval/recovery-v%s' "$1"; }

# read_record_ref <ref> <local-ref> <remote> <label> prints the tag message after proving that the
# remote ref exists and that it is an annotated tag object rather than a bare commit pointer.
read_record_ref() {
	local ref="$1" local_ref="$2" remote="$3" label="$4" sha kind
	if ! sha="$(git ls-remote --exit-code --refs "$remote" "$ref" | awk 'NR == 1 { print $1 }')"; then
		die "no $label: $remote has no $ref (a release needs an approved candidate)"
	fi
	if [ -z "$sha" ]; then
		die "no $label: $remote has no $ref (a release needs an approved candidate)"
	fi
	# Fetch into a private namespace: the record must be readable without moving the tag the release
	# is about to check against, and a fetch failure must not be mistaken for an absent record.
	git fetch --quiet --no-tags "$remote" "+$ref:$local_ref" ||
		die "the $label $ref exists on $remote but could not be fetched; refusing to guess its content"
	kind="$(git cat-file -t "$local_ref")"
	if [ "$kind" != "tag" ]; then
		die "$ref is a $kind, not an annotated approval record (a hand-pushed pointer is not an approval)"
	fi
	git cat-file -p "$local_ref" | awk 'seen { print } !seen && /^$/ { seen = 1 }'
}

# read_record <version> <remote>
read_record() {
	read_record_ref "$(ref_for "$1")" "refs/approval/$1" "$2" "approval record"
}

# lock_blob <candidate> prints the git blob id of the frozen release lock at that commit. Binding the
# blob rather than a re-derived digest means any change to the release inputs - a pin, a client
# gitlink, the version - changes the identity the approval covers, without this script owning a second
# definition of what the lock "means".
lock_blob() {
	local candidate="$1" path="$2" blob
	blob="$(git rev-parse --verify --quiet "$candidate:$path" || true)"
	if [ -z "$blob" ]; then
		die "candidate $candidate has no $path, so there is nothing to bind the approval to"
	fi
	printf '%s' "$blob"
}

check_candidate_id() {
	local candidate="$1"
	case "$candidate" in
		*[!0-9a-f]* | "") die "candidate '$candidate' is not a full lowercase commit id" ;;
	esac
	if [ "${#candidate}" -ne 40 ]; then
		die "candidate '$candidate' is not a full 40-character commit id"
	fi
	git cat-file -e "$candidate^{commit}" 2>/dev/null ||
		die "candidate $candidate is not present in this clone, so its lock cannot be read"
}

# validate_record <record text> <candidate> <version> <workflow> <lock> [required evidence...]
#
# The candidate-record integrity checks shared by check and check-recovery. It says nothing about
# which ref the record came from; the callers differ exactly there and in the extra bindings a
# recovery authorisation must carry.
validate_record() {
	local record="$1" candidate="$2" version="$3" workflow="$4" lock="$5"
	shift 5
	local -a required=("$@")
	if [ "${#required[@]}" -eq 0 ]; then
		# The writer (release-approval.yml) and this reader must require the SAME list, or a record can
		# be written with the native leg missing and still publish. `native-macos.yml` is here because
		# Verify runs on ubuntu-latest and never compiles the Darwin profile.
		required=(verify.yml release-contract-verify.yml native-macos.yml)
	fi
	local required_json
	required_json="$(printf '%s\n' "${required[@]}" | jq -R . | jq -sc .)"
	check_candidate_id "$candidate"

	if [ -z "$record" ]; then
		die "the approval record for v$version is empty"
	fi
	printf '%s\n' "$record" | jq -e . >/dev/null 2>&1 ||
		die "the approval record for v$version is not valid JSON"

	local blob verdict
	verdict="$(printf '%s\n' "$record" | jq -r '.verdict // ""')"
	case "$verdict" in
		pass) ;;
		"") die "the approval record for v$version carries no verdict" ;;
		*) die "the approval record for v$version is '$verdict', not 'pass'; a conditional verdict may not publish" ;;
	esac

	local recorded_version
	recorded_version="$(printf '%s\n' "$record" | jq -r '.version // ""')"
	if [ "$recorded_version" != "$version" ]; then
		die "the approval record is for version '$recorded_version', not '$version'"
	fi

	local recorded_sha
	recorded_sha="$(printf '%s\n' "$record" | jq -r '.candidate_sha // ""')"
	if [ "$recorded_sha" != "$candidate" ]; then
		die "the approval covers candidate '$recorded_sha', but this release is publishing '$candidate'"
	fi

	blob="$(lock_blob "$candidate" "$lock")"
	local recorded_blob
	recorded_blob="$(printf '%s\n' "$record" | jq -r '.source_lock_blob // ""')"
	if [ "$recorded_blob" != "$blob" ]; then
		die "the release inputs changed after approval: $lock at $candidate is blob '$blob', the approval covers '$recorded_blob'"
	fi

	if ! printf '%s\n' "$record" | jq -e --arg workflow "$workflow" \
		'(.workflows // []) | index($workflow) != null' >/dev/null; then
		die "the approval does not cover $workflow (it covers: $(printf '%s\n' "$record" | jq -r '(.workflows // []) | join(", ")'))"
	fi

	# Every approved surface needs a completed success at this exact candidate: an approval that cites
	# a run from another commit, or a green from before the candidate existed, is not evidence for it.
	if ! printf '%s\n' "$record" | jq -e --arg sha "$candidate" '
		(.evidence // []) as $ev
		| ($ev | length) > 0
		and ($ev | all(
			(.run_id != null)
			and (.conclusion == "success")
			and (.head_sha == $sha)
			and ((.workflow // "") | length > 0)
		))
	' >/dev/null; then
		die "the approval cites no completed success at $candidate for every surface (failed, cancelled, SKIP and other-commit runs are not evidence)"
	fi

	# Every required gate needs a completed success at this exact candidate: an approval that cites a
	# run from another commit, or a green from before the candidate existed, is not evidence for it.
	# An approval that cites only Verify and not the release contract is not evidence for the release
	# inputs either, so the required set is explicit and the caller can extend it.
	if ! printf '%s\n' "$record" | jq -e --argjson required "$required_json" '
		([.evidence[] | .workflow] | unique) as $have
		| ($required - $have) | length == 0
	' >/dev/null; then
		die "the approval has no success evidence for: $(printf '%s\n' "$record" | jq -r --argjson required "$required_json" '([.evidence[] | .workflow] | unique) as $have | $required - $have | join(", ")')"
	fi

	# native-macos.yml is not just another workflow success: the approval must bind the exact run
	# attempt's completed macOS job and both required steps. A skipped job, a disabled step or a
	# zero-match filter can make the workflow green while proving nothing; those shapes are refused
	# here even if a record was hand-written.
	if ! printf '%s\n' "$record" | jq -e '
		(.evidence // []) as $ev
		| ($ev | map(select(.workflow == "native-macos.yml")) | length) > 0
		and ($ev | map(select(.workflow == "native-macos.yml")) | all(
			(.run_attempt // 0) > 0
			and (.job_conclusion // "") == "success"
			and (.job_status // "") == "completed"
			and ([.steps[]? | select(.name == "release macOS unit suite (Darwin tags)" or .name == "the UoT write contract under the shipped Darwin profile") | .name] | unique | length) == 2
			and ([.steps[]? | select(.name == "release macOS unit suite (Darwin tags)" or .name == "the UoT write contract under the shipped Darwin profile") | .conclusion] | all(. == "success"))
		))
	' >/dev/null; then
		die "the native-macos.yml approval evidence lacks a completed macOS release job with both required steps at the approved attempt (skipped/failed steps are not evidence)"
	fi

	local reviewer source
	reviewer="$(printf '%s\n' "$record" | jq -r '.reviewer // ""')"
	source="$(printf '%s\n' "$record" | jq -r '.review_source // ""')"
	if [ -z "$reviewer" ] || [ -z "$source" ]; then
		die "the approval record does not name its reviewer and review source"
	fi
	if ! printf '%s\n' "$record" | jq -e '(.client_plan // {}) | length > 0' >/dev/null; then
		die "the approval record carries no client plan; the version and the three client surfaces must be listed before a release"
	fi

}

print_summary() {
	local record="$1" candidate="$2" version="$3" lock="$4"
	local blob reviewer source
	blob="$(lock_blob "$candidate" "$lock")"
	reviewer="$(printf '%s\n' "$record" | jq -r '.reviewer // ""')"
	source="$(printf '%s\n' "$record" | jq -r '.review_source // ""')"
	printf 'release approval: PASS for v%s at %s\n' "$version" "$candidate"
	printf '  reviewer     : %s\n' "$reviewer"
	printf '  review source: %s\n' "$source"
	printf '  lock blob    : %s\n' "$blob"
	printf '  workflows    : %s\n' "$(printf '%s\n' "$record" | jq -r '(.workflows // []) | join(", ")')"
	printf '  client plan  : %s\n' "$(printf '%s\n' "$record" | jq -c '.client_plan')"
}

check() {
	local candidate="$1" version="$2" workflow="$3" lock="$4" remote="$5"
	shift 5
	local record
	record="$(read_record "$version" "$remote")"
	validate_record "$record" "$candidate" "$version" "$workflow" "$lock" "$@"
	print_summary "$record" "$candidate" "$version" "$lock"
}

# check-recovery <candidate> <version> <tag> <bundle-sha256> <lock> <remote>
#
# A tagged recovery never consumes a candidate approval, because those records cover
# kernel-release.yml only and were written before the tag existed. It needs its own record under
# refs/tags/release-approval/recovery-v<version>, written by the same release-approval Environment,
# and bound to the tag, its peeled commit and the exact staged bundle digest. Historical approval
# tags are neither read as recovery authorisations nor rewritten.
check_recovery() {
	local candidate="$1" version="$2" tag="$3" bundle="$4" lock="$5" remote="$6"
	[ -n "$tag" ] || die "--tag is required for check-recovery"
	[ "$tag" = "v$version" ] || die "the recovery tag '$tag' does not name version '$version'"
	[[ "$bundle" =~ ^[0-9a-f]{64}$ ]] || die "the recovery bundle digest '$bundle' is not a sha256 hex digest"
	check_candidate_id "$candidate"
	local record
	record="$(read_record_ref "$(recovery_ref_for "$version")" "refs/recovery-approval/$version" "$remote" "recovery approval record")"
	validate_record "$record" "$candidate" "$version" "release.yml" "$lock" \
		verify.yml release-contract-verify.yml native-macos.yml
	if ! printf '%s\n' "$record" | jq -e --arg tag "$tag" --arg sha "$candidate" --arg bundle "$bundle" '
		(.kind // "") == "recovery"
		and (.tag // "") == $tag
		and (.tag_sha // "") == $sha
		and (.bundle_sha256 // "") == $bundle
	' >/dev/null; then
		die "the recovery approval for v$version does not bind tag $tag, peeled commit $candidate and bundle sha256 $bundle"
	fi
	print_summary "$record" "$candidate" "$version" "$lock"
	printf '  recovery tag : %s -> %s\n' "$tag" "$candidate"
	printf '  bundle sha256: %s\n' "$bundle"
}

print_required() {
	local version="$1" candidate="$2"
	cat <<EOF
An approval record is required before this candidate may publish.

  ref        : $(ref_for "$version")
  version    : $version
  candidate  : $candidate
  written by : .github/workflows/release-approval.yml (release-approval environment)

The write entry is a workflow_dispatch run of that workflow, in a GitHub Environment whose required
reviewers are the authorised approvers. Nothing else writes the record: a file in the tree, a local
tag push or a workflow that approves itself are all refused by
\`bash scripts/ci/release-approval.sh check\`.
EOF
}

usage() {
	cat <<'EOF'
usage:
  release-approval.sh check --candidate <sha40> --version <x.y.z> [--workflow <file>]
                             [--lock release/source-lock.json] [--remote origin]
                             [--require-evidence <workflow.yml> ...]
  release-approval.sh check-recovery --candidate <sha40> --version <x.y.z> --tag v<x.y.z>
                              --bundle-sha256 <sha256> [--lock release/source-lock.json]
                              [--remote origin]
  release-approval.sh print-required --version <x.y.z> --candidate <sha40>
EOF
}

main() {
	local command="${1:-}"
	shift || true
	local candidate="" version="" workflow="kernel-release.yml" lock="release/source-lock.json"
	local remote="origin"
	local tag="" bundle=""
	local -a require_evidence=()
	while [ $# -gt 0 ]; do
		case "$1" in
			--candidate) candidate="${2:?}"; shift 2 ;;
			--version) version="${2:?}"; shift 2 ;;
			--workflow) workflow="${2:?}"; shift 2 ;;
			--lock) lock="${2:?}"; shift 2 ;;
			--remote) remote="${2:?}"; shift 2 ;;
			--tag) tag="${2:?}"; shift 2 ;;
			--bundle-sha256) bundle="${2:?}"; shift 2 ;;
			--require-evidence) require_evidence+=("${2:?}"); shift 2 ;;
			-h | --help) usage; exit 0 ;;
			*) note "unknown argument: $1"; usage; exit 2 ;;
		esac
	done
	case "$command" in
		check)
			[ -n "$version" ] || { note "--version is required"; exit 2; }
			check "$candidate" "$version" "$workflow" "$lock" "$remote" ${require_evidence[@]+"${require_evidence[@]}"}
			;;
		check-recovery)
			[ -n "$version" ] || { note "--version is required"; exit 2; }
			check_recovery "$candidate" "$version" "$tag" "$bundle" "$lock" "$remote"
			;;
		print-required)
			[ -n "$version" ] || { note "--version is required"; exit 2; }
			print_required "$version" "$candidate"
			;;
		"") usage; exit 2 ;;
		*) note "unknown command: $command"; usage; exit 2 ;;
	esac
}

main "$@"
