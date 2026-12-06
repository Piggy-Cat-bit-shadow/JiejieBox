#!/usr/bin/env sh
# Run one data-plane test from ./e2e inside a namespace that owns a REAL TUN device and a
# 1280-MTU veth pair (audit Q17).
#
# # Why this exists
#
# The e2e TUN harness (e2e/tun_chain_test.go, e2e/tun_udp_detour_test.go) drives a memory TUN and
# says in its own header that the device half - a real utun, a route table entry, a network
# namespace - needs root and is therefore unverified. That conclusion was re-checked in round 06 and
# is wrong on Linux with user namespaces: `unshare -Urnm` gives an unprivileged user a namespace
# where it IS root with CAP_NET_ADMIN, `ip tuntap add` creates a TUN device, `/dev/net/tun` is
# world-writable, and a veth pair can be created at MTU 1280. So the device half is testable here;
# what was missing was the runner, not the privilege.
#
# # Usage
#
#   scripts/ci/tun-netns.sh                       # the device-half test, run verbosely
#   scripts/ci/tun-netns.sh 'TestMyRealDeviceChain'
#   scripts/ci/tun-netns.sh --self-check          # can THIS host run the gate? (--check is an alias)
#
# The pattern is handed to `go test -run`. The default is the Q17 device-half test
# (e2e/tun_real_device_narrow_mtu_test.go), which needs SINGBOX_REAL_TUN_DEVICE=1 to run at all -
# this script exports it, because the namespace IT builds is the precondition that variable asserts.
# A test that skips reports SKIP here rather than a silent pass: `-v` is always on, and a run whose
# only outcome is SKIP (or `no tests to run`) is rejected with a nonzero exit. `go test` exits 0 in
# both of those cases, so without that check the gate would be green while nothing executed.
#
# # Self-check (hosted runners)
#
# `--self-check` answers "would the run below be a real run", not "does the repository contain a
# test". It checks /dev/net/tun, iproute2 and the go toolchain, then CREATES the same kernel objects
# the run creates (a TUN device and a 1280-MTU veth pair) through the same mechanism the run uses:
# root in the current namespace, or an unprivileged `unshare -Urnm` namespace. A host that cannot do
# that fails the run for an environment reason, so the check turns that into an explicit nonzero exit
# with the capability boundary printed. The CI workflow calls it before the real run; a runner
# without TUN must not skip the device test and call the skip green.
#
# # What the namespace contains
#
#   lo up
#   tun0        a real TUN device (the device half the harness needs)
#   va / vb     a veth pair, both ends at MTU 1280
#   va          10.20.0.1/24, vb 10.20.0.2/24
#
# Nothing is configured on tun0 beyond "up": the test owns its addressing, exactly as a product
# would. The script does not touch the host's network outside the namespace it creates: on the
# unprivileged path everything is destroyed when the namespace exits; on the root path (the hosted
# runner path) the objects are created and destroyed in the current namespace, which is an ephemeral
# VM there.
#
# The veth pair is NOT crossed by the device-half test: both ends are in this same namespace, and the
# kernel delivers traffic for a local address without sending it out of that interface (the `local`
# routing table wins). Crossing it needs the peer end in its own namespace, which is recorded as the
# remaining half in the ledger rather than faked.

set -eu

root=$(cd "$(dirname "$0")/../.." && pwd)

# Interface names are bounded by IFNAMSIZ (15 characters), so these are deliberately short.
probe_tun=tunprobe0
probe_va=vprobe-a0
probe_vb=vprobe-b0

usage() {
	cat <<'EOF'
tun-netns: run the Q17 real-TUN e2e test inside a namespace that owns a TUN device and a veth pair.

usage:
  scripts/ci/tun-netns.sh [--self-check] [TEST_PATTERN]

  TEST_PATTERN   handed to `go test -run` (default: TestTunRealDevice)
  --self-check   probe whether THIS host can run the gate and exit nonzero if it cannot
  --check        alias for --self-check
  -h, --help     print this text

The run executes as root in the current namespace when uid is 0, and inside `unshare -Urnm`
otherwise. On a hosted Ubuntu runner run it through sudo: the distribution's AppArmor policy may
refuse unprivileged user namespaces even though this host's WSL kernel allows them.
EOF
}

mode=run
case "${1:-}" in
	--self-check|--check)
		mode=check
		shift
		;;
	--help|-h)
		usage
		exit 0
		;;
esac
pattern=${1:-'TestTunRealDevice'}
if [ "$mode" = run ]; then
	case "$pattern" in
		-*)
			printf 'tun-netns: unknown option: %s\n' "$pattern" >&2
			usage >&2
			exit 2
			;;
	esac
fi

if [ -z "${GOPATH:-}" ]; then
	# Go's own default, and where `go install` puts binaries the PATH fallback below expects. The
	# previous fallback (a separate ~/gopath) silently created a second, empty module cache.
	GOPATH="$HOME/go"
	export GOPATH
fi
if ! command -v go >/dev/null 2>&1; then
	PATH="$HOME/go/bin:/usr/local/go/bin:$PATH"
	export PATH
fi

die() {
	printf 'tun-netns: ERROR: %s\n' "$*" >&2
	exit 1
}

# Remove objects the root-path self-check created. The unprivileged path needs no cleanup: its
# namespace (and everything in it) is destroyed when the probe's `unshare` exits.
cleanup_probe() {
	ip link del "$probe_va" 2>/dev/null || true
	ip link del "$probe_tun" 2>/dev/null || true
}

self_check() {
	status=0
	pass() { printf '  PASS %s\n' "$*"; }
	fail() { printf '  FAIL %s\n' "$*" >&2; status=1; }

	printf 'tun-netns self-check: can this host run the real /dev/net/tun test?\n'
	printf '  host: %s\n' "$(uname -srm)"
	printf '  user: uid=%s gid=%s\n' "$(id -u)" "$(id -g)"

	if [ -c /dev/net/tun ]; then
		pass "/dev/net/tun is a character device: $(ls -l /dev/net/tun 2>/dev/null | tr -s ' ')"
	else
		fail "/dev/net/tun is absent or not a character device; the kernel TUN driver is unavailable"
	fi
	if command -v ip >/dev/null 2>&1; then
		pass "iproute2 present: $(ip -V 2>/dev/null | head -n 1)"
	else
		fail "iproute2 (ip) is not on PATH"
	fi
	if command -v go >/dev/null 2>&1; then
		pass "go toolchain present: $(go version 2>/dev/null || echo 'go version failed')"
	else
		fail "no go toolchain on PATH (set PATH or install go)"
	fi

	if [ "$status" -eq 0 ] && [ "$(id -u)" -ne 0 ]; then
		if unshare -Urnm --propagation private true 2>/dev/null; then
			pass "unprivileged user+network namespaces are permitted"
		else
			fail "unprivileged user+network namespaces are refused and uid is not 0; run this script through sudo"
		fi
	fi

	# A capability mask is not evidence: a container can expose CAP_NET_ADMIN and still have no
	# usable /dev/net/tun. The probe creates the objects instead of inferring them.
	if [ "$status" -eq 0 ]; then
		if [ "$(id -u)" -eq 0 ]; then
			trap cleanup_probe EXIT
			cleanup_probe
			if ip tuntap add dev "$probe_tun" mode tun 2>/dev/null &&
				ip link set "$probe_tun" up 2>/dev/null &&
				ip link add "$probe_va" type veth peer name "$probe_vb" 2>/dev/null &&
				ip link set "$probe_va" mtu 1280 up 2>/dev/null &&
				ip link set "$probe_vb" mtu 1280 up 2>/dev/null; then
				pass "root: created a real TUN device and a 1280-MTU veth pair in the current namespace"
			else
				fail "uid is 0 but the kernel refused a TUN device or a veth pair; /dev/net/tun is present but not usable here"
			fi
			cleanup_probe
		else
			if unshare -Urnm --propagation private sh -c '
set -eu
ip link set lo up
ip tuntap add dev '"$probe_tun"' mode tun
ip link set '"$probe_tun"' up
ip link add '"$probe_va"' type veth peer name '"$probe_vb"'
ip link set '"$probe_va"' mtu 1280 up
ip link set '"$probe_vb"' mtu 1280 up
' 2>/dev/null; then
				pass "unprivileged user namespace: created a real TUN device and a 1280-MTU veth pair"
			else
				fail "unshare -Urnm cannot create a TUN device and a 1280-MTU veth pair here"
			fi
		fi
	fi

	if [ "$status" -ne 0 ]; then
		printf 'tun-netns self-check: FAIL - this host cannot run the gate; a run here would fail for an environment reason and must not be reported as green\n' >&2
		exit 1
	fi
	printf 'tun-netns self-check: PASS\n'
}

if [ "$mode" = check ]; then
	self_check
	exit 0
fi

if ! command -v go >/dev/null 2>&1; then
	die "no go toolchain found (set PATH or install go)"
fi

# Inside the namespace the test binary must be able to open /dev/net/tun as the namespace root.
# Capabilities inside a user namespace are not the host's, so this is safe to run unprivileged.
inner='
set -eu
ip link set lo up
ip tuntap add dev tun0 mode tun
ip link set tun0 up
ip link add va type veth peer name vb
ip link set va mtu 1280 up
ip link set vb mtu 1280 up
ip addr add 10.20.0.1/24 dev va
ip addr add 10.20.0.2/24 dev vb
cd '"$root"'
SINGBOX_REAL_TUN_DEVICE=1
export SINGBOX_REAL_TUN_DEVICE
exec go test -count=1 -v -timeout 300s -tags with_quic -run '"$pattern"' ./e2e/
'

log=$(mktemp "${TMPDIR:-/tmp}/tun-netns.XXXXXX")
trap 'rm -f "$log"' EXIT
status=0

if [ "$(id -u)" -eq 0 ]; then
	sh -c "$inner" >"$log" 2>&1 || status=$?
elif unshare -Urnm --propagation private true 2>/dev/null; then
	unshare -Urnm --propagation private sh -c "$inner" >"$log" 2>&1 || status=$?
else
	die "this kernel refuses an unprivileged user+network namespace. Re-check with: unshare -Urnm sh -c 'ip tuntap add dev tun0 mode tun'. On a hosted runner run this script through sudo."
fi

cat "$log"
if [ "$status" -ne 0 ]; then
	die "the go test command failed (exit $status); the log above is the evidence"
fi
# `go test` also exits 0 when every matched test SKIPPED or when the pattern matched nothing. A
# device test that did not execute is not a pass, so the gate requires an executed `--- PASS:` and
# refuses any SKIP under the same pattern.
if ! grep -q '^--- PASS: ' "$log" || grep -q '^--- SKIP: ' "$log"; then
	die "go test exited 0 but no test PASSED under -run '$pattern' (a SKIP or 'no tests to run' is not a pass); the log above is the evidence"
fi
printf 'tun-netns: PASS - %s\n' "$pattern"
