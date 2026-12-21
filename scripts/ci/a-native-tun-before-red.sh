#!/bin/bash
# Before-red contrast for the native-TUN authorization boundary.
#
# A test that has never failed against the old implementation is not evidence.
# This script mutates each load-bearing decision back to the pre-fix shape, asserts
# the corresponding test turns RED, restores the source, and then asserts the same
# test is GREEN again. Every mutation is a one-line, semantic change - not a
# disabled assertion - so a green result really means the test observes the
# behaviour it claims to observe.
#
# It is intentionally separate from the ordinary test step: this step proves the
# tests can fail, the other proves the product passes.
set -uo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$ROOT"

BACKUP="$(mktemp -d /tmp/a-native-tun-red.XXXXXX)"
cp common/localpeer/perm_unix.go "$BACKUP/perm_unix.go"
cp common/localpeer/listen_darwin.go "$BACKUP/listen_darwin.go"
cp common/localpeer/owner.go "$BACKUP/owner.go"

restore() {
    cp "$BACKUP/perm_unix.go" common/localpeer/perm_unix.go
    cp "$BACKUP/listen_darwin.go" common/localpeer/listen_darwin.go
    cp "$BACKUP/owner.go" common/localpeer/owner.go
    rm -rf "$BACKUP"
}
trap restore EXIT

failures=0

# replace SOURCE OLD NEW
replace() {
    python3 - "$1" "$2" "$3" <<'PY'
import sys
path, old, new = sys.argv[1], sys.argv[2], sys.argv[3]
with open(path, "r", encoding="utf-8") as handle:
    body = handle.read()
if old not in body:
    raise SystemExit("mutation anchor not found in " + path + ": " + old)
with open(path, "w", encoding="utf-8") as handle:
    handle.write(body.replace(old, new, 1))
PY
}

# expect_red NAME PACKAGE TEST
expect_red() {
    local name="$1" package="$2" test="$3"
    if go test -count=1 -run "^${test}$" "$package" >/tmp/a-native-tun-red.log 2>&1; then
        echo "FAIL: '$name' stayed GREEN after the fix was reverted; the test does not observe the boundary."
        tail -30 /tmp/a-native-tun-red.log
        failures=$((failures + 1))
    elif grep -q -- "^--- FAIL: ${test} " /tmp/a-native-tun-red.log && ! grep -q -- '\[build failed\]' /tmp/a-native-tun-red.log; then
        echo "PASS: '$name' is RED with the pre-fix behaviour (expected)."
        grep -E -- '--- FAIL|^FAIL' /tmp/a-native-tun-red.log | head -3 || true
    else
        echo "FAIL: '$name' did not fail inside ${test}; a build or setup failure is not a red test."
        tail -30 /tmp/a-native-tun-red.log
        failures=$((failures + 1))
    fi
}

# expect_green NAME PACKAGE TEST
expect_green() {
    local name="$1" package="$2" test="$3"
    if go test -count=1 -run "^${test}$" "$package" >/tmp/a-native-tun-red.log 2>&1; then
        echo "PASS: '$name' is GREEN with the fix."
    else
        echo "FAIL: '$name' is red WITH the fix; see the log."
        tail -30 /tmp/a-native-tun-red.log
        failures=$((failures + 1))
    fi
}

echo "== 1. owner record: no permission check (pre-fix shape) =="
replace common/localpeer/perm_unix.go 'return mode.Perm()&0o077 == 0' 'return true // MUTATION: pre-fix had no mode check' || { echo 'FAIL: mutation anchor missing'; exit 1; }
expect_red "owner record mode" ./common/localpeer TestOwnerRecordIsOwnerVisibleOnly
cp "$BACKUP/perm_unix.go" common/localpeer/perm_unix.go
expect_green "owner record mode" ./common/localpeer TestOwnerRecordIsOwnerVisibleOnly

echo "== 2. listener: no peer-uid decision (pre-fix shape) =="
replace common/localpeer/listen_darwin.go 'if credErr == nil && credentials.UID != l.record.UID {' 'if false { // MUTATION: pre-fix accepted any uid' || { echo 'FAIL: mutation anchor missing'; exit 1; }
expect_red "peer uid" ./common/localpeer TestDarwinAcceptSkipsUnauthorizedPeerAndKeepsServing
cp "$BACKUP/listen_darwin.go" common/localpeer/listen_darwin.go
expect_green "peer uid" ./common/localpeer TestDarwinAcceptSkipsUnauthorizedPeerAndKeepsServing

echo "== 3. socket: world-writable mode (pre-fix shape, boxdd used 0666) =="
replace common/localpeer/listen_darwin.go 'if err = os.Chmod(path, 0o600); err != nil {' 'if err = os.Chmod(path, 0o666); err != nil { // MUTATION: pre-fix mode' || { echo 'FAIL: mutation anchor missing'; exit 1; }
expect_red "socket mode" ./common/localpeer TestDarwinListenerIsOwnerOnlyAndReportsPeerIdentity
cp "$BACKUP/listen_darwin.go" common/localpeer/listen_darwin.go
expect_green "socket mode" ./common/localpeer TestDarwinListenerIsOwnerOnlyAndReportsPeerIdentity

echo "== 4. owner record: group/other-readable record accepted =="
replace common/localpeer/owner.go 'if !recordPermissionsSafe(info.Mode()) {' 'if false { // MUTATION: pre-fix trusted any mode' || { echo 'FAIL: mutation anchor missing'; exit 1; }
expect_red "record validation" ./common/localpeer TestOwnerRecordIsOwnerVisibleOnly
cp "$BACKUP/owner.go" common/localpeer/owner.go
expect_green "record validation" ./common/localpeer TestOwnerRecordIsOwnerVisibleOnly

echo
if [ "$failures" -ne 0 ]; then
    echo "FAIL: $failures before-red contrast(s) did not behave as claimed."
    exit 1
fi
echo "PASS: every mutated boundary turns the claiming test red, and the restored source turns it green."
