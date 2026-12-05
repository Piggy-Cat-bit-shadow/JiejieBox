#!/usr/bin/env bash
# Verifies the installed native-TUN service from the ordinary user's side.
#
# Run this ON the Mac after `sudo install-tun-service.sh ...`, as the login user
# that owns the service (not with sudo, except for the optional negative case).
# It is non-destructive: it never starts or stops the tunnel.
#
# What it proves, and what each check is evidence OF:
#
#   1. launchd knows the unit and it is running          -> the service is the one
#                                                           an administrator installed
#   2. install dir / owner record / socket ownership     -> the three-fact identity
#      and mode                                            boundary is physically right
#   3. this user's status request is answered            -> a GUI-equivalent process
#                                                           can reach the service
#   4. (optional) another user is refused                -> the socket owner + peer
#                                                           check actually exclude others
#
# Usage:
#   ./verify-tun-service.sh
#   ./verify-tun-service.sh --other-user nobody    # needs sudo
#
# Exit code is 0 only when every check that could run passed.
set -uo pipefail

INSTALL_DIR="/Library/Application Support/JiejieBox"
LABEL="io.jiejie.tun-service"
SOCKET="$INSTALL_DIR/command.sock"
OWNER_RECORD="$INSTALL_DIR/owner.json"
SUPERVISOR="$INSTALL_DIR/jiejie-tun-service"

OTHER_USER=""
while [ "$#" -gt 0 ]; do
    case "$1" in
        --other-user) OTHER_USER="${2:-}"; shift 2 ;;
        -h|--help) sed -n '2,30p' "$0"; exit 0 ;;
        *) echo "unknown argument: $1" >&2; exit 2 ;;
    esac
done

failures=0
pass() { echo "PASS: $*"; }
fail() { echo "FAIL: $*"; failures=$((failures + 1)); }
info() { echo "INFO: $*"; }

echo "== 1. launchd unit =="
if launchctl print "system/${LABEL}" >/tmp/jiejie-launchctl.out 2>&1; then
    pass "launchctl print system/${LABEL} exists"
    sed -n '1,6p' /tmp/jiejie-launchctl.out
else
    fail "launchctl print system/${LABEL} does not exist; the service is not installed (run the installer as administrator)"
fi
rm -f /tmp/jiejie-launchctl.out

echo "== 2. ownership and modes =="
if [ -d "$INSTALL_DIR" ]; then
    stat -f '  dir   %Su:%Sg %Sp %N' "$INSTALL_DIR"
else
    fail "$INSTALL_DIR is missing"
fi
if [ -f "$OWNER_RECORD" ]; then
    stat -f '  record %Su:%Sg %Sp %N' "$OWNER_RECORD"
    record_mode="$(stat -f '%Sp' "$OWNER_RECORD")"
    case "$record_mode" in
        *------*) pass "owner record is owner-only ($record_mode)" ;;
        *) fail "owner record mode $record_mode is not owner-only" ;;
    esac
else
    fail "$OWNER_RECORD is missing"
fi
if [ -S "$SOCKET" ]; then
    stat -f '  socket %Su:%Sg %Sp %N' "$SOCKET"
    socket_mode="$(stat -f '%Sp' "$SOCKET")"
    socket_owner="$(stat -f '%Su' "$SOCKET")"
    case "$socket_mode" in
        *------*) pass "socket is owner-only ($socket_mode, owner $socket_owner)" ;;
        *) fail "socket mode $socket_mode is not owner-only" ;;
    esac
    if [ "$socket_owner" != "$(id -un)" ]; then
        fail "socket is owned by $socket_owner, not by the invoking user $(id -un)"
    fi
else
    fail "$SOCKET is missing or is not a socket"
fi

echo "== 3. a normal process of this user reaches the service =="
if [ -x "$SUPERVISOR" ]; then
    answer="$("$SUPERVISOR" status -socket "$SOCKET" 2>&1)"
    case "$answer" in
        *'"ok":true'*) pass "status answered over the authenticated socket: $answer" ;;
        *) fail "status request failed: $answer" ;;
    esac
else
    fail "$SUPERVISOR is missing"
fi

echo "== 4. another local user is refused =="
if [ -z "$OTHER_USER" ]; then
    info "skipped (pass --other-user <name> with sudo to run it)"
elif [ "$OTHER_USER" = "$(id -un)" ]; then
    fail "--other-user must name a different account"
elif ! sudo -n true 2>/dev/null; then
    info "skipped: this run needs sudo to switch users (no passwordless sudo)"
else
    if sudo -n -u "$OTHER_USER" "$SUPERVISOR" status -socket "$SOCKET" >/tmp/jiejie-other.out 2>&1; then
        fail "another user ($OTHER_USER) was answered: $(cat /tmp/jiejie-other.out)"
    else
        pass "another user ($OTHER_USER) was refused: $(head -1 /tmp/jiejie-other.out)"
    fi
    rm -f /tmp/jiejie-other.out
fi

echo
if [ "$failures" -ne 0 ]; then
    echo "FAIL: $failures check(s) failed."
    exit 1
fi
echo "PASS: the installed service satisfies the owner-only boundary from this user's side."
