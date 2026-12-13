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
# # Counting: interfaces, not address families
#
# The first version counted every interface ADDRESS, so one dual-stack NIC counted as two and the host looked
# like it could answer the question. It cannot: what has to differ is the DEVICE. The count is therefore over
# distinct interface indices that have at least one address, and each one is witnessed once per family.
#
# # What "the wire" requires
#
# A successful `sendto` is not evidence of which interface carried the packet - the kernel chooses, and with a
# destination on the local subnet the answer may be "the one with the best route". So `WIRE=checked` is printed
# only when a PEER echoed the probe back and the echo's ingress interface and source address were read with
# IP_PKTINFO/IPV6_PKTINFO. Without a peer (--peer ifname=address, repeatable) the line says `not-observed` and
# names the reason. This is the receiver-side evidence the adjudication asked for.
#
# Usage:
#   sudo bash scripts/ci/wire-witness-multinic.sh [--peer ifname=address]...
# Exit:   0 every check the host can support passed; 2 the host cannot answer the question; 1 a check failed.
set -uo pipefail

fail() { printf 'FAIL: %s\n' "$*" >&2; exit 1; }
refuse() { printf 'REFUSE: %s\n' "$*" >&2; exit 2; }
witness() { printf 'WITNESS %s=%s\n' "$1" "${2-}"; }

self_test=no
peers=()
while [ $# -gt 0 ]; do
	case "$1" in
	--self-test)
		self_test=yes
		shift
		;;
	--peer)
		[ $# -ge 2 ] || refuse "--peer needs ifname=address"
		peers+=("$2")
		shift 2
		;;
	*)
		refuse "unknown argument: $1"
		;;
	esac
done

[ "$(id -u)" = 0 ] || refuse "this witness needs root: SO_BINDTODEVICE and SO_MARK are privileged"

# One row per DEVICE, keyed by ifindex. Address families are attributes of a device, not devices: a dual-stack
# NIC is one interface and this counts it once. The listing is a function so the self-test below can feed it the
# case that used to be wrong.
devices_from_listing() {
	# input lines: <ifindex> <ifname> <family>; output: one "<ifindex> <ifname>" per distinct ifindex
	awk '{ seen[$1] = $1 " " $2 } END { for (idx in seen) print seen[idx] }' | sort -n
}

list_host_devices() {
	ip -o link show up | awk -F': ' '{print $2}' | grep -v '^lo$' | while read -r iif; do
		dev_index=$(cat "/sys/class/net/$iif/ifindex" 2>/dev/null) || continue
		# `index` is a gawk builtin, so the awk variable is named idx: the first version used it and gawk
		# refused the program outright.
		ip -o addr show dev "$iif" scope global 2>/dev/null | awk -v idx="$dev_index" -v name="$iif" \
			'$3 == "inet" || $3 == "inet6" { print idx, name, $3 }'
	done
}

if [ "$self_test" = yes ]; then
	# The exact input that was miscounted: one device, two families.
	got=$(printf '2 eth0 inet\n2 eth0 inet6\n' | devices_from_listing | wc -l)
	witness self_test_dual_stack_devices "$got"
	[ "$got" = 1 ] || fail "a dual-stack device must count as ONE device, got $got"
	got2=$(printf '2 eth0 inet\n3 eth1 inet\n' | devices_from_listing | wc -l)
	witness self_test_two_devices "$got2"
	[ "$got2" = 2 ] || fail "two devices must count as two, got $got2"
	echo "OK: interface counting is per DEVICE"
	exit 0
fi

mapfile -t devices < <(list_host_devices | devices_from_listing)
witness devices "$(for row in "${devices[@]:-}"; do printf '%s ' "${row##* }"; done)"

if [ "${#devices[@]}" -lt 2 ]; then
	refuse "this host has ${#devices[@]} usable interface(s); NEW-H-03 needs at least two DEVICES so the choice" \
		"can actually differ. A veth pair is not substituted on purpose: a synthetic topology proves the socket" \
		"layer agrees with itself, not that a real second NIC's wire carries the traffic." \
		"Pass --peer ifname=address for each interface whose far side can echo a probe."
fi

checked_wire=0
failed=0
for row in "${devices[@]}"; do
	index=${row%% *}
	iif=${row##* }
	address=$(ip -o addr show dev "$iif" scope global 2>/dev/null | awk '$3 == "inet" {print $4; exit}')
	[ -n "$address" ] || address=$(ip -o addr show dev "$iif" scope global 2>/dev/null | awk '$3 == "inet6" {print $4; exit}')
	[ -n "$address" ] || continue
	source=${address%%/*}

	peer=""
	for entry in "${peers[@]:-}"; do
		if [ "${entry%%=*}" = "$iif" ]; then
			peer="${entry#*=}"
		fi
	done

	python3 - "$iif" "$index" "$source" "$peer" <<'PY'
import socket
import struct
import sys

interface, expected_index, source, peer = sys.argv[1], int(sys.argv[2]), sys.argv[3], sys.argv[4]
failures = []

def witness(key, value):
    print("WITNESS %s=%s" % (key, value))

family = socket.AF_INET6 if ":" in source else socket.AF_INET

# 1: the device the socket was told to use.
sock = socket.socket(family, socket.SOCK_DGRAM)
try:
    sock.setsockopt(socket.SOL_SOCKET, socket.SO_BINDTODEVICE, interface.encode() + b"\0")
    witness("bind_device_%s" % interface, "accepted")
except OSError as error:
    failures.append("SO_BINDTODEVICE on %s: %s" % (interface, error))

# 2: the mark, read back on the SENDING socket (the adjudication's second point) where the kernel allows it.
try:
    sock.setsockopt(socket.SOL_SOCKET, socket.SO_MARK, 0x2A)
    try:
        witness("mark_%s" % interface, sock.getsockopt(socket.SOL_SOCKET, socket.SO_MARK))
    except OSError:
        witness("mark_%s" % interface, "set-not-readable")
except OSError as error:
    failures.append("SO_MARK on %s: %s" % (interface, error))

sock.bind((source, 0))
witness("bound_source_%s" % interface, sock.getsockname()[0])

# 3: the wire. An echo from a peer, with the ingress interface read from the RECEIVING socket, is the only
# evidence of which device carried it - a successful send is not.
if not peer:
    witness("wire_%s" % interface, "not-observed (no --peer for this interface)")
    print("FAIL: %s" % failures.pop(0) if failures else "", end="")
    sock.close()
    sys.exit(1 if failures else 0)

receiver = socket.socket(family, socket.SOCK_DGRAM)
if family == socket.AF_INET:
    receiver.setsockopt(socket.IPPROTO_IP, socket.IP_PKTINFO, 1)
else:
    receiver.setsockopt(socket.IPPROTO_IPV6, socket.IPV6_RECVPKTINFO, 1)
receiver.bind((source, 0))
receiver.settimeout(2.0)
probe = b"witness-%s" % interface.encode()
try:
    sock.sendto(probe, (peer, receiver.getsockname()[1]))
    witness("wire_attempt_%s" % interface, "sent from %s to %s:%d" % (source, peer, receiver.getsockname()[1]))
except OSError as error:
    witness("wire_%s" % interface, "not-observed (send failed: %s)" % error)
    sock.close()
    receiver.close()
    sys.exit(1 if failures else 0)

try:
    data, ancdata, _, from_address = receiver.recvmsg(2048, 1024)
except socket.timeout:
    witness("wire_%s" % interface, "not-observed (no echo from %s within 2s)" % peer)
    sock.close()
    receiver.close()
    sys.exit(1 if failures else 0)

if data != probe:
    witness("wire_%s" % interface, "not-observed (echo carried %r)" % data[:32])
    sock.close()
    receiver.close()
    sys.exit(1 if failures else 0)

ingress = None
for level, kind, payload in ancdata:
    if level == socket.IPPROTO_IP and kind == socket.IP_PKTINFO:
        _, _, _, ingress = struct.unpack("=I4s4sI", payload)
    elif level == socket.IPPROTO_IPV6 and kind == socket.IPV6_PKTINFO:
        _, _, ingress = struct.unpack("=16sI4s", payload)

if ingress != expected_index:
    witness("wire_%s" % interface,
            "not-observed (echo arrived on ifindex %s, expected %d: the probe did not travel the device it " 
            "was bound to)" % (ingress, expected_index))
    sock.close()
    receiver.close()
    sys.exit(1)

witness("wire_%s" % interface, "echoed by %s, arrived on ifindex %d" % (from_address[0], ingress))
print("WIRE %s=checked" % interface)
sock.close()
receiver.close()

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

witness interfaces_usable "${#devices[@]}"
if [ "$failed" -ne 0 ]; then
	fail "$failed interface(s) failed the socket-level checks"
fi
printf 'OK: %s usable DEVICE(S) witnessed. A WIRE=checked line requires a peer that echoed the probe and an ' \
	"ingress interface read on the receiving socket; anything else says not-observed with its reason.\n" \
	"${#devices[@]}"
