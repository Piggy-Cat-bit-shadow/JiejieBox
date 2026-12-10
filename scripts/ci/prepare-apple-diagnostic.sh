#!/bin/sh
# Diagnostic-only source overlay: make the power report record by default in THIS artifact.
#
# # Why a source patch and not a shared default
#
# The event-capture build must record from the first tunnel start, without a manual toggle. The
# shared default stays off for every other product, so the change cannot live in the preference
# itself. This script is applied only by the `ios-selfsign` job, after the client overlays and
# before the build; the official iOS job and every release artifact are built from the unpatched
# tree.
#
# # Provenance
#
# The patch means this IPA is NOT byte-for-byte the pinned Apple commit. That is why it writes
# DIAGNOSTIC-OVERLAY.txt into the artifact directory: the run's manifest still names the pinned
# Apple SHA, and a reader must be able to see which local change that SHA does not include.
#
# The overlay is strict on purpose: if the preference line moved or changed shape, it fails the
# job instead of silently building an artifact that does not record.
set -eu

client_dir="${APPLE_CLIENT_DIR:-clients/apple}"
file="$client_dir/Library/Database/SharedPreferences.swift"

if [ ! -f "$file" ]; then
    echo "diagnostic overlay: missing $file" >&2
    exit 1
fi

python3 - "$file" <<'PY'
import sys

path = sys.argv[1]
old = 'public static let powerReportEnabled = Preference<Bool>("power_report_enabled", defaultValue: false)'
new = 'public static let powerReportEnabled = Preference<Bool>("power_report_enabled", defaultValue: true)'

with open(path, encoding="utf-8") as handle:
    text = handle.read()

if new in text:
    print("diagnostic overlay: power report already forced on")
    sys.exit(0)

if text.count(old) != 1:
    print(
        "diagnostic overlay: expected exactly one power_report_enabled default line, found %d"
        % text.count(old),
        file=sys.stderr,
    )
    sys.exit(1)

with open(path, "w", encoding="utf-8") as handle:
    handle.write(text.replace(old, new, 1))
print("diagnostic overlay: power report forced on for this artifact")
PY

if command -v shasum >/dev/null 2>&1; then
    patched_sha="$(shasum -a 256 "$file" | cut -d' ' -f1)"
elif command -v sha256sum >/dev/null 2>&1; then
    patched_sha="$(sha256sum "$file" | cut -d' ' -f1)"
else
    patched_sha="unavailable"
fi

mkdir -p dist/apple/experiment
{
    echo "diagnostic overlay: power report default forced ON"
    echo "reason: this artifact is the event-capture build; every shared default stays OFF"
    echo "file: Library/Database/SharedPreferences.swift"
    echo "patched_sha256: $patched_sha"
} > dist/apple/experiment/DIAGNOSTIC-OVERLAY.txt
cat dist/apple/experiment/DIAGNOSTIC-OVERLAY.txt
