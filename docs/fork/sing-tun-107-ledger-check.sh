#!/usr/bin/env bash
#
# Assert that docs/fork/sing-tun-107-ledger.md still describes the tree it claims to describe.
#
# The ledger says the sing-tun merge carried 160 files, the consumed pin carries 184, and the pin
# added 92 more; that the 53 deferred admission rows collapse into 42 items; that those items split
# 15 closed at B1 / 5 closed by B2-1 / 11 by B2-2 / 4 by B2-3 / 7 open; and that every item's
# evidence anchor resolves at the pin. Every one of those numbers and anchors is hardcoded here ON
# PURPOSE: when the pin moves or the fork's history is rewritten, this script fails instead of
# letting the ledger quietly describe a tree nobody ships. A failing number is not a bug in the
# script; it means the ledger has to be re-adjudicated against the new pin.
#
# The script also fails when the superseded pin string or the superseded file counts reappear in
# the ledger: a rewrite that fixes the header but leaves 閹?-閹? describing the previous pin is the
# exact defect this check exists for.
#
# Usage:
#   docs/fork/sing-tun-107-ledger-check.sh [--ledger FILE]
#
# The fork repository is found via $SING_TUN_REPO, then ../sing-tun, then the audit machine's
# checkout. Finding no unreadable repository is exit 2 ("I could not look"), never exit 0.
#
# Exit codes: 0 all assertions hold; 1 drift; 2 environment (no git, no fork repo, no ledger).

set -eu

script_dir="$(cd "$(dirname "$0")" && pwd)"
root="$(cd "$script_dir/../.." && pwd)"
ledger="$root/docs/fork/sing-tun-107-ledger.md"

while [ $# -gt 0 ]; do
	case "$1" in
	--ledger)
		ledger="$2"
		shift 2
		;;
	*)
		echo "unknown argument: $1" >&2
		exit 2
		;;
	esac
done

fail_env() {
	echo "ENVIRONMENT: $*" >&2
	exit 2
}

fail() {
	echo "DRIFT: $*" >&2
	exit 1
}

command -v git >/dev/null 2>&1 || fail_env "git is not on PATH"
[ -f "$ledger" ] || fail_env "ledger not found: $ledger"

# --- the pin this ledger was written against -------------------------------------------------

[ -f "$root/go.mod" ] || fail_env "go.mod not found under $root"
[ -f "$root/release/source-lock.json" ] || fail_env "release/source-lock.json not found under $root"

expected_pin="499a8eb5a40f"
upstream_base="f1dd9d4d8bb9"
merge_commit="586d2d0bc32f"
# The fork commits the ledger's per-item columns name: B1's recheck pin and pin fix, then the three
# batch commits and their merges. Losing one of them means the evidence chain is no longer readable.
evidence_commits="d99a6d39 1bfba90 1299ec2 8f17b1f 9eb6a66 38588a5"

replace_line="$(grep -E '^replace github\.com/sagernet/sing-tun =>' "$root/go.mod" || true)"
[ -n "$replace_line" ] || fail "go.mod has no sing-tun replace directive"
go_mod_pin="$(printf '%s\n' "$replace_line" | sed -E 's/.*-([0-9a-f]{12})$/\1/')"
[ -n "$go_mod_pin" ] || fail "cannot parse the pin out of: $replace_line"
if [ "$go_mod_pin" != "$expected_pin" ]; then
	fail "go.mod pins sing-tun $go_mod_pin, the ledger was written for $expected_pin"
fi

lock_pin="$(grep -A2 '"module": "github.com/sagernet/sing-tun"' "$root/release/source-lock.json" |
	sed -n 's/.*"pinned": "\([0-9a-f]*\)".*/\1/p' | head -n 1)"
if [ "$lock_pin" != "$expected_pin" ]; then
	fail "release/source-lock.json pins sing-tun '$lock_pin', the ledger was written for $expected_pin"
fi
echo "PASS pin: go.mod and source-lock.json both pin sing-tun $expected_pin"

# --- the fork repository ---------------------------------------------------------------------

fork_repo=""
for candidate in "${SING_TUN_REPO:-}" "$root/../sing-tun" /c/Deepseek/sing-tun "C:/Deepseek/sing-tun"; do
	[ -n "$candidate" ] || continue
	if [ -d "$candidate/.git" ] || [ -f "$candidate/.git" ]; then
		fork_repo="$candidate"
		break
	fi
done
[ -n "$fork_repo" ] || fail_env "sing-tun checkout not found; set SING_TUN_REPO to its path"
echo "PASS repo: $fork_repo"

# Reading a checkout owned by another account fails with "dubious ownership" unless the path is
# trusted. Try the trusted form first, and treat "cannot read at all" as environment (exit 2), so a
# permission problem is never reported as a missing commit.
fork_git_prefixed=1
if git -c safe.directory="$fork_repo" -C "$fork_repo" rev-parse --git-dir >/dev/null 2>&1; then
	fork_git_prefixed=1
elif git -C "$fork_repo" rev-parse --git-dir >/dev/null 2>&1; then
	fork_git_prefixed=0
else
	fail_env "git cannot read $fork_repo (unsafe ownership?); trust the path or set SING_TUN_REPO"
fi

fg() {
	if [ "$fork_git_prefixed" = 1 ]; then
		git -c safe.directory="$fork_repo" -C "$fork_repo" "$@"
	else
		git -C "$fork_repo" "$@"
	fi
}

for sha in $upstream_base "$merge_commit" "$expected_pin" $evidence_commits; do
	fg cat-file -e "${sha}^{commit}" 2>/dev/null || fail "commit $sha is missing from $fork_repo"
done
echo "PASS evidence: base, merge, pin and the six evidence commits resolve"

shortstat() {
	fg diff --shortstat "$1" "$2" |
		sed -e 's/^[[:space:]]*//' -e 's/[[:space:]]\{1,\}/ /g'
}

expect_shortstat() {
	label="$1"
	from="$2"
	to="$3"
	expected="$4"
	actual="$(shortstat "$from" "$to")"
	if [ "$actual" != "$expected" ]; then
		fail "$label: expected '$expected', got '$actual'"
	fi
	echo "PASS delta $label: $actual"
}

# The merge that the two documents described as "zero difference".
expect_shortstat "f1dd9d4..586d2d0 (the merge)" "$upstream_base" "$merge_commit" \
	"160 files changed, 14452 insertions(+), 5518 deletions(-)"
# The commit this tree consumes.
expect_shortstat "f1dd9d4..$expected_pin (the pin)" "$upstream_base" "$expected_pin" \
	"184 files changed, 23148 insertions(+), 4004 deletions(-)"
# What the pin added on top of the merge.
expect_shortstat "586d2d0..$expected_pin" "$merge_commit" "$expected_pin" \
	"92 files changed, 11372 insertions(+), 1162 deletions(-)"

# Ancestry is not content: f1dd9d4 must be a parent AND the tree must still differ.
if ! fg rev-list --parents -n 1 "$merge_commit" | grep -q " $upstream_base"; then
	fail "586d2d0 is no longer grafted onto f1dd9d4"
fi
echo "PASS graft: 586d2d0 lists f1dd9d4d8bb9 as a parent"

# The ledger's inheritance argument: the batch commits named in 閹? are ancestors of the pin, so
# their evidence chain is still readable at the pin. The rows measured at 38588a5 are not re-measured
# at a later pin - the Hako T02-T07 merges sit on top of it - so the claim is ancestry, not tree
# equality. If one of those commits stops being an ancestor, "inherit" in 閹? becomes a lie.
for commit in 38588a5 9eb6a66614ee; do
	if ! fg merge-base --is-ancestor "$commit" "$expected_pin"; then
		fail "$commit is no longer an ancestor of $expected_pin; the ledger's inherited rows cannot be traced"
	fi
done
echo "PASS inherit: 38588a5 and 9eb6a66 are ancestors of $expected_pin"

if ! fg diff --quiet 9eb6a66614ee "$expected_pin" -- \
	redirect_linux.go redirect_iptables.go redirect_nftables.go redirect_nftables_exprs.go \
	redirect_nftables_rules.go redirect_dns.go nfqueue_linux.go monitor_linux.go \
	monitor_linux_default.go monitor_darwin.go monitor_darwin_rib.go monitor_shared.go \
	monitor_windows.go tun_linux.go tun_windows.go tun_interface_windows.go; then
	fail "a B2-1/B2-2 evidence path changed after 9eb6a66; the ledger's inherited rows need a rerun"
fi
echo "PASS inherit: the B2-1/B2-2 evidence paths are unchanged at the pin"

# --- the ledger's own counts -----------------------------------------------------------------

source_rows="$(grep -cE '^\| [0-9a-f]{8} \| DEFERRED-' "$ledger" || true)"
if [ "$source_rows" != "53" ]; then
	fail "the 53-row table has $source_rows rows"
fi
echo "PASS rows: 53 source rows"

item_rows="$(grep -cE '^\| [RGTIPF][0-9]+ \|' "$ledger" || true)"
if [ "$item_rows" != "42" ]; then
	fail "the item table has $item_rows rows, want 42"
fi
echo "PASS rows: 42 items"

count_status() {
	awk -F'|' -v want="$1" '
		$0 ~ /^\| [RGTIPF][0-9]+ \|/ {
			s = $4
			gsub(/^[ \t]+|[ \t]+$/, "", s)
			if (s == want) n++
		}
		END { print n + 0 }
	' "$ledger"
}

check_status() {
	label="$1"
	want="$2"
	expected="$3"
	actual="$(count_status "$want")"
	if [ "$actual" != "$expected" ]; then
		fail "final status $label: expected $expected items, got $actual"
	fi
	echo "PASS status $label: $actual"
}

check_status "closed-by-B1" 'closed-by-B1' 15
check_status "closed-by-B2-1" 'closed-by-B2-1' 5
check_status "closed-by-B2-2" 'closed-by-B2-2' 11
check_status "closed-by-B2-3" 'closed-by-B2-3' 4
check_status "open" 'open' 7

unknown_status="$(awk -F'|' '
	$0 ~ /^\| [RGTIPF][0-9]+ \|/ {
		s = $4
		gsub(/^[ \t]+|[ \t]+$/, "", s)
		if (s != "closed-by-B1" && s != "closed-by-B2-1" && s != "closed-by-B2-2" &&
			s != "closed-by-B2-3" && s != "open") n++
	}
	END { print n + 0 }
' "$ledger")"
if [ "$unknown_status" != "0" ]; then
	fail "$unknown_status item rows carry a status that is not one of the five tokens"
fi
echo "PASS status: every item row uses one of the five tokens"

# The superseded pin's shortstats must not come back. These literals are the previous
# adjudication's numbers; a ledger that still carries them is describing the old pin again.
# The superseded PIN STRING is deliberately not in this list: the ledger keeps a dated note that
# records the move, and the strict "Current pin" cell assertion below is what makes a stale
# declaration fail. A blanket grep would forbid recording history at all.
for stale in "583a76e" "156 files changed" "14989 insertions" "2374 insertions" \
	"182 files changed" "22377 insertions" "90 files changed" "10601 insertions"; do
	if grep -qF -e "$stale" "$ledger"; then
		fail "the ledger still contains the superseded value '$stale'"
	fi
done
# The two phrases the review named: describing the batch tree as the pin tree, and the pre-Hako
# The three phrases the review named: describing the batch tree as the pin tree, the original tree
# identity sentence, and the pre-Hako 65-file shortstat. Each is a regression a hand edit can
# re-introduce, so each must exit 1 on its own.
if grep -qF "the pin's own tree" "$ledger"; then
	fail "the ledger still calls the batch tree the pin's tree"
fi
# A shorter spelling of the same wrong claim ("the pinned tree for this ledger") slipped past the
# full-sentence assertion that HK-P1-02 added, so the gate now matches the phrase itself and also
# requires the ledger to actually name the pin it describes.
if grep -qE "pinned tree (for|of) this ledger" "$ledger"; then
	fail "the ledger still calls the batch tree the ledger's pinned tree"
fi
if ! grep -qF "$expected_pin" "$ledger"; then
	fail "the ledger never names the pin it is supposed to describe ($expected_pin)"
fi
# Field-level: the pin DECLARATION row must carry the pin the tree consumes. A blanket grep is not
# enough - the pin also appears in the anchor table and in the inherited-evidence prose, so a ledger
# whose "Current pin" row was edited to the previous pin still satisfied every other assertion
# (HK-R6-01). Historical sections may keep naming b9fa95b as the batch-tree identity.
# The declaration must be UNIQUE: a second row (the same value or a conflicting one) let a reader
# take whichever they read first, and `grep -m1` silently followed the first (HK-R6-01, round 8).
declared_rows="$(grep -c '^| Current pin |' "$ledger" || true)"
if [ "$declared_rows" != "1" ]; then
	fail "the ledger has $declared_rows 'Current pin' rows, exactly one is required"
fi
# Parse the VALUE CELL, not the whole row: the row may cite history in a parenthetical, and the
# declaration is whatever 12-hex value opens that cell. A cell that opens with the old pin and
# mentions the current one later is still a wrong declaration (HK-R6-01, round 9).
declared_cell="$(grep '^| Current pin |' "$ledger" | sed -E 's/^\|[^|]*\|([^|]*)\|.*$/\1/')"
declared_cell="$(printf '%s' "$declared_cell" | sed -E 's/^[[:space:]]+//')"
# An over-long hex run is a malformed pin, not a pin with a suffix: prefix matching would accept
# `45ebbd2a6c2e0` as `45ebbd2a6c2e` (HK-R6-01, round 10).
if printf '%s' "$declared_cell" | grep -qE '[0-9a-fA-F]{13,}'; then
	fail "the 'Current pin' value cell carries an over-long hex run: $declared_cell"
fi
# The cell must OPEN with the pin (optionally backticked) followed by non-hex text; punctuation or
# a different token before it is a different declaration, not a formatting variation.
# Backticks must be PAIRED: a cell with only an opening or only a closing backtick is malformed, and
# the optional-on-both-sides form accepted it (HK-R6-01, round 11). Two strict alternatives: a fully
# backticked token, or a bare one.
declared_pin="$(printf '%s' "$declared_cell" | sed -nE 's/^`([0-9a-f]{12})`([^0-9a-fA-F`].*)?$/\1/p')"
if [ -z "$declared_pin" ]; then
	declared_pin="$(printf '%s' "$declared_cell" | sed -nE 's/^([0-9a-f]{12})([^0-9a-fA-F`].*)?$/\1/p')"
fi
if [ -z "$declared_pin" ]; then
	fail "the 'Current pin' value cell must open with a backticked 12-hex pin: $declared_cell"
fi
if [ "$declared_pin" != "$expected_pin" ]; then
	fail "the ledger declares Current pin $declared_pin, the tree consumes $expected_pin"
fi

if grep -qF "executed against the pinned tree for this ledger" "$ledger"; then
	fail "the ledger still calls the batch tree the ledger's pinned tree"
fi
if grep -qF "65 files changed, 4725 insertions(+), 1096 deletions(-)" "$ledger"; then
	fail "the ledger still carries the pre-Hako merge-to-pin shortstat"
fi
echo "PASS stale identity phrases are absent"
echo "PASS stale: the superseded pin and file counts are gone"

# The final numbers must also be present in the prose a reader trusts, not only in this script.
grep -qF "160 files changed, 14452 insertions(+), 5518 deletions(-)" "$ledger" ||
	fail "the ledger no longer states the merge delta"
grep -qF "184 files changed, 23148 insertions(+), 4004 deletions(-)" "$ledger" ||
	fail "the ledger no longer states the pin delta"
grep -qF "92 files changed, 11372 insertions(+), 1162 deletions(-)" "$ledger" ||
	fail "the ledger no longer states the merge-to-pin delta"
echo "PASS prose: the three deltas are written down"

# --- the 42 item anchors ---------------------------------------------------------------------
#
# One literal per row, read at the pin, plus the token the ledger's own row must name. `sym` must
# be present in the named paths; `absent` is the evidence for an open or deliberately-not-adopted
# row and must still return nothing. A row whose anchor moved because the code was rewritten (not
# merely moved) fails here on purpose; so does a ledger row whose evidence column names a different
# symbol than the one this check proves exists.
anchor_rows=0
while IFS='|' read -r item kind pattern paths token; do
	case "$item" in
	'' | '#'*) continue ;;
	esac
	# shellcheck disable=SC2086 # the paths column is a deliberate word list
	if [ "$kind" = "sym" ]; then
		if ! fg grep -q -F -e "$pattern" "$expected_pin" -- $paths; then
			fail "$item: '$pattern' is missing from $paths at $expected_pin"
		fi
	elif [ "$kind" = "absent" ]; then
		if fg grep -q -F -e "$pattern" "$expected_pin" -- $paths; then
			fail "$item: '$pattern' still exists in $paths at $expected_pin; the ledger calls it absent"
		fi
	else
		fail "$item: unknown anchor kind '$kind'"
	fi
	row_text="$(grep -E "^\| $item \|" "$ledger" | head -n 1 || true)"
	[ -n "$row_text" ] || fail "$item has no row in the item table"
	if ! printf '%s' "$row_text" | grep -qF -e "$token"; then
		fail "$item's ledger row does not name '$token'"
	fi
	anchor_rows=$((anchor_rows + 1))
done <<'ANCHORS'
R1|sym|= 0x04000000|redirect.go|0x04000000
R2|sym|func (h *dnsHijackHandler) JudgeFlow|redirect_dns.go|dnsHijackHandler
R3|sym|func (r *autoRedirect) enableForwarding()|redirect_linux.go|enableForwarding
R4|sym|InterfaceChanged(oldInterface, newInterface)|monitor_shared.go|InterfaceChanged
R5|sym|func (r *autoRedirect) nftablesUnreachableFamily()|redirect_nftables_rules.go|nftablesUnreachableFamily
R6|sym|func (r *autoRedirect) UpdateRouteAddressSet()|redirect_linux.go|UpdateRouteAddressSet
R7|sym|func (r *autoRedirect) configureMarks(enableTProxy bool)|redirect_linux.go|configureMarks
R8|sym|--ctstate|redirect_iptables.go|--ctstate NEW,RELATED
R9|sym|r.preroutingReject = true|redirect_linux.go|preroutingReject
R10|sym|^markMask|redirect_nftables_exprs.go|nftablesMarkSet
R11|sym|RTN_UNICAST|monitor_linux_default.go|RTN_UNICAST
R12|sym|/proc/sys/net/ipv4/ip_forward|redirect_linux.go|ip_forward
R13|sym|rp_filter|redirect_linux.go|rp_filter
R14|sym|missing nft_fib_inet kernel module|redirect_linux.go|nft_fib
R15|sym|isNetworkUpdate|monitor_linux.go|isNetworkUpdate
R16|sym|icmp-net-unreachable|redirect_iptables.go|icmp-net-unreachable
R17|sym|CONNMARK|redirect_iptables.go|--set-xmark
R18|sym|outputMarkMask|redirect_linux.go|ctMarkMask
R19|sym|func (r *autoRedirect) loadRouteAddressSets()|redirect_linux.go|loadRouteAddressSets
R20|sym|func InterfaceChanged(|monitor.go|InterfaceChanged
G1|sym|func systemListenConfig(|stack_system.go|systemListenConfig
G2|sym|clear(e.frames[:count])|stack_go_engine.go|clear(e.frames[:count])
G3|sym|ICMPErrorNoRoute|stack_gvisor_icmp.go|ICMPErrorNoRoute
G4|absent|TestDarwinPacket|.|TestDarwinPacket
G5|sym|func (s *System) processIPv4(|stack_system.go|writeBack
G6|sym|tcpNATIdleTimeout|stack_system.go|tcpNATIdleTimeout
G7|sym|func (c *UDPNatConn) refreshLifetime()|udp_nat.go|refreshLifetime
G8|sym|ReadWaitOptions{FrontHeadroom: w.FrontHeadroom()}|stack_system.go|ReadWaitOptions{FrontHeadroom}
G9|absent|OpenUDPSession|.|OpenUDPSession
G10|sym|readRetry.Wait()|stack_go_engine.go|readRetry.Wait()
G10|absent|setDeviceReadEnabled|.|setDeviceReadEnabled
G11|sym|writeVector|stack_go_splice.go|writeVector
T1|sym|uidRangeChecked|tun_linux.go|uidRangeChecked
T2|sym|dnsovertls|tun_linux.go|dnsovertls
T3|sym|DNSServerAddress()|tun.go|DNSServerAddress
T4|sym|setUDPOffload|tun_linux.go|setUDPOffload
T5|absent|restoreWeakHostSend|.|restoreWeakHostSend
I1|sym|controlFunc func(destination netip.Addr)|ping/port.go|controlFunc
I2|absent|familyEndpoint|.|familyEndpoint
I2|sym|ConnectDestination|ping/port.go|ConnectDestination
I3|absent|maxSize|ping/|maxSize
P1|absent|BufferProfile|.|BufferProfile
P2|sym|type goMemoryIO struct|stack_go_io_memory.go|goMemoryIO
F1|sym|func (r *portReturn) classifyFragment(|flow_fragment.go|classifyFragment
ANCHORS

# 42 rows, plus the two extra assertions for G10 and I2.
if [ "$anchor_rows" != "44" ]; then
	fail "the anchor table ran $anchor_rows assertions, want 44 (42 items + G10/I2 second assertions)"
fi
echo "PASS anchors: 42/42 item rows resolve at $expected_pin (44 assertions)"

echo "PASS: sing-tun-107 ledger matches pin $expected_pin 闁?deltas 160/184/92 files, 53 source rows," \
	"42 items split 15 closed at B1 / 5 by B2-1 / 11 by B2-2 / 4 by B2-3 / 7 open, all 42 anchors at the pin"
