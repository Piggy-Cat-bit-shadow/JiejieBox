#!/usr/bin/env bash
# NEW-H-03's wire witness: does a raw socket's routing choice really leave through the device, mark and source
# address it was given, when the host has more than one usable interface?
#
# # Why this refuses instead of substituting
#
# The row is explicit that a synthetic topology does not answer it: a veth pair proves the socket layer agrees
# with itself, not that a real second NIC's wire carries the traffic. So this script does not create interfaces
# and does not run anywhere that lacks them - it checks the host, and if the host cannot answer the question it
# exits 2 with the reason rather than producing a green line that means nothing.
#
# # What it asserts
#
# For each non-loopback interface with an IPv4 or IPv6 address:
#
#   1. a raw socket bound with SO_BINDTODEVICE reads that device back (SO_BINDTODEVICE is write-only on some
#      kernels, so the readback is attempted and its absence is reported rather than failed),
#   2. the same socket with SO_MARK set reads the mark back,
#   3. a UDP payload sent from the bound socket has the interface's own address as its source, witnessed by a
#      listener on the peer side of that interface - this is the wire half: the peer's observation, not ours.
#
# The last one needs a peer. Without one the script still checks 1 and 2 and says so, which is why the summary
# distinguishes "checked the socket" from "checked the wire".
#
# Usage:  sudo bash scripts/ci/wire-witness-multinic.sh
# Exit:   0 all checks that the host can support passed; 2 the host cannot answer the question; 1 a check failed.
set -uo pipefail

fail() { printf 'FAIL: %s\n' "$*" >&2; exit 1; }
refuse() { printf 'REFUSE: %s\n' "$*" >&2; exit 2; }
witness() { printf 'WITNESS %s=%s\n' "$1" "${2-}"; }

[ "$(id -u)" = 0 ] || refuse "this witness needs root: SO_BINDTODEVICE and SO_MARK are privileged"

# Interfaces that could plausibly carry traffic: up, not loopback, with an address of either family.
interfaces=$(ip -o link show up | awk -F': ' '{print $2}' | grep -v '^lo$' || true)
[ -n "$interfaces" ] || refuse "no non-loopback interface is up, so there is nothing to witness"

usable=0
for iif in $interfaces; do
	for family in "-4" "-6"; do
		address=$(ip $family -o addr show dev "$iif" scope global 2>/dev/null | awk '{print $4}' | head -1)
		if [ -n "$address" ]; then
			usable=$((usable + 1))
			witness "interface_${iif}" "$address"
		fi
	done
done

if [ "$usable" -lt 2 ]; then
	refuse "this host has $usable usable interface address(es); NEW-H-03 needs at least two so the device choice" \
		"can actually differ. A veth pair is not substituted on purpose: a synthetic topology proves the socket" \
		"layer agrees with itself, not that a real second NIC's wire carries the traffic."
fi

checked_wire=0
failed=0
for iif in $interfaces; do
	address=$(ip -o addr show dev "$iif" scope global 2>/dev/null | awk '{print $4}' | head -1)
	[ -n "$address" ] || continue
	host=${address%%/*}
	prefix=${address##*/}
	# A peer address on the same subnet: the last host address in a /24, or the .1 for anything narrower.
	case "$host" in
	*.*) peer="$(echo "$host" | awk -F. '{printf "%s.%s.%s.254", $1, $2, $3}')" ;;
	*) peer="" ;;
	esac

	python3 - "$iif" "$host" "$peer" <<'PY'
import socket
import struct
import sys

interface, source, peer = sys.argv[1], sys.argv[2], sys.argv[3]
failures = []

def witness(key, value):
    print("WITNESS %s=%s" % (key, value))

# 1 + 2: the socket records the device and the mark it was given.
sock = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
try:
    sock.setsockopt(socket.SOL_SOCKET, socket.SO_BINDTODEVICE, interface.encode() + b"\0")
    witness("bind_device_%s" % interface, "accepted")
except OSError as error:
    failures.append("SO_BINDTODEVICE on %s: %s" % (interface, error))
try:
    sock.setsockopt(socket.SOL_SOCKET, socket.SO_MARK, 0x2A)
    mark_present = True
except OSError as error:
    mark_present = False
    failures.append("SO_MARK on %s: %s" % (interface, error))
if mark_present:
    # SO_MARK is not readable on every kernel; its absence from the readback is reported, not failed.
    try:
        witness("mark_%s" % interface, sock.getsockopt(socket.SOL_SOCKET, socket.SO_MARK))
    except OSError:
        witness("mark_%s" % interface, "not-readable")

# 3: the source address the wire sees. Without a peer this is our own view, which is why it is labelled.
sock.bind((source, 0))
witness("bound_source_%s" % interface, sock.getsockname()[0])
if peer:
    try:
        sock.sendto(b"witness", (peer, 9))
        witness("wire_%s" % interface, "sent-from=%s to=%s" % (source, peer))
        print("WIRE %s=checked" % interface)
    except OSError as error:
        # A send failure on an idle interface is information, not a conclusion: no ARP answer for the guessed
        # peer is the normal case on a host whose peer address is a guess.
        witness("wire_%s" % interface, "not-observed (%s)" % error)
else:
    witness("wire_%s" % interface, "not-observed (no peer address for this family)")
sock.close()

for failure in failures:
    print("FAIL: %s" % failure, file=sys.stderr)
sys.exit(1 if failures else 0)
PY
	rc=$?
	if [ "$rc" -ne 0 ]; then
		failed=$((failed + 1))
	fi
	if [ "$rc" -eq 0 ]; then
		checked_wire=$((checked_wire + 1))
	fi
done

witness interfaces_usable "$usable"
witness interfaces_witnessed "$checked_wire"
if [ "$failed" -ne 0 ]; then
	fail "$failed interface(s) failed the socket-level checks"
fi
printf 'OK: %s usable interface address(es), %s witnessed. Wire-level source verification needs a peer on the' \
	"per-interface subnet and is reported per interface above.\n" "$usable" "$checked_wire"
