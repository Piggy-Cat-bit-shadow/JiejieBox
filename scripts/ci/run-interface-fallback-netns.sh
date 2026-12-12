#!/usr/bin/env bash
# DS05's interface-fallback acceptance, on real veth pairs in real network namespaces.
#
# Three cheaper models were measured and each one was wrong (see the test file's header), so this builds the
# topology a dead primary path actually is: the client has two interfaces, the FALLBACK peer runs the only TCP
# server, and the primary peer cannot answer for that address because it lives in a different namespace.
#
# Run from Windows:
#   wsl.exe --user root --exec env PATH=/usr/local/go/bin:/usr/sbin:/usr/bin:/sbin:/bin \
#     bash scripts/ci/run-interface-fallback-netns.sh /mnt/c/Deepseek/.worktrees/debtclose
#
# Exits 0 only when the fallback case passes; the test itself skips if DS05_NETNS_ENDPOINT is absent, so an
# ordinary `go test ./common/dialer` is unaffected.
set -euo pipefail

if [[ ${1:-} == --inside ]]; then
	scratch=$2
	client_net=$(readlink /proc/self/ns/net)
	unshare --net sleep infinity &
	peer=$!
	unshare --net sleep infinity &
	primary_peer=$!
	server=
	cleanup() {
		if [[ -n $server ]]; then kill "$server" 2>/dev/null || true; fi
		kill "$peer" "$primary_peer" 2>/dev/null || true
		wait "$peer" 2>/dev/null || true
		wait "$primary_peer" 2>/dev/null || true
	}
	trap cleanup EXIT

	# The peers must be in their own namespaces before any link is moved into them.
	wait_for_peer() {
		local pid=$1 peer_net=
		for _ in {1..100}; do
			peer_net=$(readlink "/proc/$pid/ns/net" || true)
			if [[ -n $peer_net && $peer_net != "$client_net" ]]; then return; fi
			sleep 0.02
		done
		return 1
	}
	wait_for_peer "$peer"
	wait_for_peer "$primary_peer"

	ip link add ds05p type veth peer name ds05pp
	ip link add ds05f type veth peer name ds05fp
	ip link set ds05pp netns "$primary_peer"
	ip link set ds05fp netns "$peer"
	ip address add 10.233.10.1/30 dev ds05p
	ip address add 10.233.20.1/30 dev ds05f
	ip link set ds05p up
	ip link set ds05f up
	nsenter -t "$primary_peer" -n ip address add 10.233.10.2/30 dev ds05pp
	nsenter -t "$peer" -n ip address add 10.233.20.2/30 dev ds05fp
	nsenter -t "$primary_peer" -n ip link set ds05pp up
	nsenter -t "$peer" -n ip link set ds05fp up

	# A route lookup can synthesize an on-link route, so the Go test dials the primary as its own control
	# rather than trusting the routing table to say the path is dead.
	ip route get 10.233.20.2 oif ds05f || true

	nsenter -t "$peer" -n python3 - "$scratch/port" <<'PY' &
import pathlib
import socket
import sys

with socket.socket() as listener:
    listener.bind(("10.233.20.2", 0))
    listener.listen()
    pathlib.Path(sys.argv[1]).write_text(str(listener.getsockname()[1]))
    while True:
        client, remote = listener.accept()
        with client:
            client.sendall((remote[0] + "\n").encode())
PY
	server=$!
	for _ in {1..100}; do
		if [[ -s $scratch/port ]] && kill -0 "$server" 2>/dev/null; then break; fi
		sleep 0.02
	done
	[[ -s $scratch/port ]]
	endpoint="10.233.20.2:$(cat "$scratch/port")"
	run_case() {
		local binary=$1 pattern=$2 label=$3
		echo "== $label"
		DS05_NETNS_ENDPOINT="$endpoint" "$scratch/$binary" -test.v -test.timeout=40s \
			-test.count="${DS05_NETNS_RUNS:-3}" -test.run="$pattern"
	}
	run_case dialer.test '^TestTheFallbackInterfaceCarriesRealVethTraffic$' "dialer: the interface fallback itself"
	run_case group.test '^TestOneFlowSpendsItsBudgetAcrossTheFourLayers$' "group: one flow across the four layers"
	exit
fi

[[ $EUID == 0 ]] || { echo 'run as root in WSL: the fixture creates temporary network namespaces' >&2; exit 1; }
repo=$(realpath "${1:-.}")
cd "$repo"
[[ -f release/DEFAULT_BUILD_TAGS_OTHERS && -d common/dialer ]] || {
	echo "not the kernel repository: $repo" >&2
	exit 1
}
scratch=$(mktemp -d)
trap 'rm -f -- "$scratch/dialer.test" "$scratch/group.test" "$scratch/port"; rmdir -- "$scratch"' EXIT
export GOTOOLCHAIN=local CGO_ENABLED=0
go test -c -mod=readonly -buildvcs=false -tags "$(<release/DEFAULT_BUILD_TAGS_OTHERS)" \
	-o "$scratch/dialer.test" ./common/dialer
go test -c -mod=readonly -buildvcs=false -tags "$(<release/DEFAULT_BUILD_TAGS_OTHERS)" \
	-o "$scratch/group.test" ./protocol/group
unshare --net bash "$0" --inside "$scratch"
