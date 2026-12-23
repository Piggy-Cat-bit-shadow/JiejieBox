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
mkdir -p "$(dirname "$out")" build
rc=0
"$tool_root/scripts/ci/release-artifacts.sh" pin-evidence \
  --repo "$repo" --sha "$sha" --out build/pin-evidence.json || rc=$?
if [ "$rc" -eq 0 ]; then
  python3 "$tool_root/scripts/ci/check-pin-runs.py" --repo "$source_root" --at "$sha" \
    --repository "$repo" --fetch-missing \
    --evidence build/pin-evidence.json --json build/pin-runs.json || rc=$?
fi
if [ "$rc" -eq 0 ]; then
  jq -n '{decision: "passed", problem: ""}' > "$out"
else
  jq -n --arg problem "strict pin evidence or pin-projection coverage failed (exit $rc)" \
    '{decision: "failed", problem: $problem}' > "$out"
fi
