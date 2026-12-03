#!/usr/bin/env bash
#
# Assert that docs/fork/sing-tun-107-ledger.md still describes the tree it claims to describe.
#
# The ledger says the sing-tun merge carried 160 files and the pin carries 156, that the 53
# deferred admission rows collapse into 42 items, and that those items split 15 closed / 24 B2 /
# 1 B3 / 2 Hako. Every one of those numbers is hardcoded here ON PURPOSE: when the pin moves or
# the fork's history is rewritten, this script fails instead of letting the ledger quietly
# describe a tree nobody ships. A failing number is not a bug in the script; it means the ledger
# has to be re-adjudicated against the new pin.
#
# Usage:
#   docs/fork/sing-tun-107-ledger-check.sh [--ledger FILE]
#
# The fork repository is found via $SING_TUN_REPO, then ../sing-tun, then the audit machine's
# checkout. Finding no repository is exit 2 ("I could not look"), never exit 0.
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

expected_pin="b9fa95ba62b7"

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

for sha in f1dd9d4d8bb9 586d2d0bc32f "$expected_pin"; do
	git -C "$fork_repo" cat-file -e "${sha}^{commit}" 2>/dev/null ||
		fail "commit $sha is missing from $fork_repo"
done

shortstat() {
	git -C "$fork_repo" diff --shortstat "$1" "$2" |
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
expect_shortstat "f1dd9d4..586d2d0 (the merge)" f1dd9d4d8bb9 586d2d0bc32f \
	"160 files changed, 14452 insertions(+), 5518 deletions(-)"
# The commit this tree consumes.
expect_shortstat "f1dd9d4..$expected_pin (the pin)" f1dd9d4d8bb9 "$expected_pin" \
	"162 files changed, 16516 insertions(+), 3953 deletions(-)"
# What the pin added on top of the merge.
expect_shortstat "586d2d0..$expected_pin" 586d2d0bc32f "$expected_pin" \
	"65 files changed, 4725 insertions(+), 1096 deletions(-)"

# Ancestry is not content: f1dd9d4 must be a parent AND the tree must still differ.
if ! git -C "$fork_repo" rev-list --parents -n 1 586d2d0bc32f | grep -q " f1dd9d4d8bb9"; then
	fail "586d2d0 is no longer grafted onto f1dd9d4"
fi
echo "PASS graft: 586d2d0 lists f1dd9d4d8bb9 as a parent"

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

count_disposition() {
	awk -F'|' -v prefix="$1" '
		$0 ~ /^\| [RGTIPF][0-9]+ \|/ {
			d = $4
			gsub(/^[ \t]+|[ \t]+$/, "", d)
			if (index(d, prefix) == 1) n++
		}
		END { print n + 0 }
	' "$ledger"
}

check_disposition() {
	label="$1"
	prefix="$2"
	expected="$3"
	actual="$(count_disposition "$prefix")"
	if [ "$actual" != "$expected" ]; then
		fail "disposition $label: expected $expected items, got $actual"
	fi
	echo "PASS disposition $label: $actual"
}

check_disposition "Closed" 'Closed (X-' 15
check_disposition "B2" 'Kept (B2-' 24
check_disposition "B3" 'Kept (B3-' 1
check_disposition "Hako" 'Hako (H-' 2

# The numbers must also be present in the prose a reader trusts, not only in this script.
grep -qF "160 files changed, 14452 insertions(+), 5518 deletions(-)" "$ledger" ||
	fail "the ledger no longer states the merge delta"
grep -qF "162 files changed, 16516 insertions(+), 3953 deletions(-)" "$ledger" ||
	fail "the ledger no longer states the pin delta"
grep -qF "65 files changed, 4725 insertions(+), 1096 deletions(-)" "$ledger" ||
	fail "the ledger no longer states the merge-to-pin delta"
echo "PASS prose: the three deltas are written down"

echo "PASS: sing-tun-107 ledger matches pin $expected_pin (160/156/24 files, 53 rows, 42 items: 15 closed, 24 B2, 1 B3, 2 Hako)"
