#!/usr/bin/env bash
# Read-only E04 coverage probe for a read-back preparation plan.
#
# Usage: release-prepare-coverage.sh <owner/repo> <candidate-sha> <out.json> [source-root]
#
# This does not weaken or replace the workflow's strict gate. It calls the same unchanged
# pin-evidence collector and check-pin-runs.py and records the result as data for the plan. The
# caller decides how to fail; the probe exits 0 once it has written a truthful passed/failed file.
set -euo pipefail

repo="${1:?owner/repo is required}"
sha="${2:?candidate SHA is required}"
out="${3:?output JSON is required}"
source_root="${4:-.}"
: "${GH_TOKEN:?GH_TOKEN is required for the read-only evidence probe}"

tool_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
# `check-pin-runs.py --repo REPO` resolves every relative --evidence/--json path against REPO.
# The evidence and strict report are TRUSTED-ROOT artefacts: in pinned mode REPO is the separate
# read-only candidate checkout and has no build/ directory (nor the new scripts). Writing there
# would both fail to find the evidence we just collected and mutate the candidate tree. Anchor all
# three files to the caller's trusted working directory (the workflow runs this from
# GITHUB_WORKSPACE), while --repo still points at the candidate for its actual lock/source.
trusted_root="$(pwd -P)"
case "$out" in
  /*) out_abs="$out" ;;
  *) out_abs="$trusted_root/$out" ;;
esac
evidence="$trusted_root/build/pin-evidence.json"
report="$trusted_root/build/pin-runs.json"
mkdir -p "$(dirname "$out_abs")" "$trusted_root/build"
rc=0
"$tool_root/scripts/ci/release-artifacts.sh" pin-evidence \
  --repo "$repo" --sha "$sha" --out "$evidence" || rc=$?
if [ "$rc" -eq 0 ]; then
  python3 "$tool_root/scripts/ci/check-pin-runs.py" --repo "$source_root" --at "$sha" \
    --repository "$repo" --fetch-missing \
    --evidence "$evidence" --json "$report" || rc=$?
fi
if [ "$rc" -eq 0 ]; then
  jq -n '{decision: "passed", problem: ""}' > "$out_abs"
else
  jq -n --arg problem "strict pin evidence or pin-projection coverage failed (exit $rc)" \
    '{decision: "failed", problem: $problem}' > "$out_abs"
fi
