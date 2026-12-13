#!/usr/bin/env bash
# PW08's missing half: the order Android ACTUALLY delivers the platform facts in, captured from the device.
#
# # What the Go side already proves, and what it cannot
#
# `common/runtimecoord` recomputes the device level from facts, and the table in
# platform_events_order_test.go proves that eight orders converge. What no unit test can prove is which order a
# real Android build produces: the trim callback, the lifecycle callback and the screen broadcast come from
# different parts of the framework, and the row's remaining half is that sequence as the device delivered it.
#
# # What this captures
#
# The client logs each fact as it arrives. This script starts from a clean log, drives the app, then reduces the
# captured lines to the ORDER of the facts and prints it. The reduction is a pure function (`normalise`) so a
# synthetic log can prove the parser before a device is attached - a parser that has never been run against a
# sample is not a witness.
#
# Usage:
#   scripts/ci/pw08-android-order.sh --package <application-id> [--seconds 25] [--out <file>]
#   scripts/ci/pw08-android-order.sh --self-test
#
# Exit: 0 the order was captured and matches a known sequence; 1 the capture ran but the order did not match;
#       2 no device is attached, so the question cannot be answered here.
set -uo pipefail

fail() { printf 'FAIL: %s\n' "$*" >&2; exit 1; }
refuse() { printf 'REFUSE: %s\n' "$*" >&2; exit 2; }

# normalise reads logcat lines and prints the facts in the order they appear, one per line.
#
# The client's tags are its own; what this keys on is the CLAIM each line makes, not the tag, so a renamed tag
# does not silently empty the capture - an empty capture is reported as empty rather than as a pass.
normalise() {
	awk '
		/platform-fact/ {
			# The client records the line itself: pid, monotonic clock, event, value. Only INVOKE rows are facts, so a
			# callback that was dropped before reaching the core (`trim.dropped`) does not become one.
			if ($0 !~ /\.invoke=/) next;
			if ($0 ~ /trim\.invoke=/) {
				level = $0
				sub(/^.*trim\.invoke=/, "", level)
				sub(/[^0-9].*$/, "", level)
				if (level == "15") print "trim:critical"
				else print "trim:progressive"
				next
			}
			if ($0 ~ /screen\.on\.invoke=true/)  { print "screen:on"; next }
			if ($0 ~ /screen\.on\.invoke=false/) { print "screen:off"; next }
			if ($0 ~ /screen\.seed\.invoke=/)    { next }
			if ($0 ~ /app\.foreground\.invoke=true/)  { print "app:foreground"; next }
			if ($0 ~ /app\.foreground\.invoke=false/) { print "app:background"; next }
			if ($0 ~ /app\.foreground\.seed\.invoke=/) { next }
			if ($0 ~ /device\.wake\.invoke=/)    { print "device:wake"; next }
			next;
		}
	'
}

# The orders the convergence table covers, as strings the captured sequence is compared against.
known_orders() {
	cat <<'EOF'
trim:progressive screen:off
screen:off trim:progressive
app:background screen:off trim:progressive
screen:off app:background trim:progressive
trim:progressive trim:progressive screen:off
trim:progressive trim:critical screen:off
screen:off screen:on app:background app:foreground trim:progressive
trim:critical app:background app:foreground trim:progressive
EOF
}

if [ "${1:-}" = "--self-test" ]; then
	synthetic=$(cat <<'EOF'
12-12 23:30:13.402  5627  5659 D BoxService: platform-fact pid=5627 t=76263540800ns app.foreground.invoke=false
12-12 23:30:13.403  5627  5659 D BoxService: platform-fact pid=5627 t=76264749400ns app.foreground.return=true
12-12 23:30:12.869  5627  5750 D BoxService: platform-fact pid=5627 t=75731009600ns screen.on.invoke=false
12-12 23:30:20.755  5627  5659 D BoxService: platform-fact pid=5627 t=83616669200ns trim.invoke=10
12-12 23:30:20.756  5627  5659 D BoxService: platform-fact pid=5627 t=83617196200ns trim.return=true
12-12 23:30:21.000  5627  5659 D BoxService: platform-fact pid=5627 t=83620000000ns trim.callback=15
EOF
)
	got=$(printf '%s\n' "$synthetic" | normalise | tr '\n' ' ' | sed 's/ $//')
	want="app:background screen:off trim:progressive"
	printf 'WITNESS self_test_sequence=%s\n' "$got"
	[ "$got" = "$want" ] || fail "the parser produced '$got', want '$want'"
	# A line that carries none of the facts must not become a fact.
	other=$(printf '12-12 10:00:00.400  1234  1234 I SomeTag: hello\n' | normalise | tr '\n' ' ')
	[ -z "$other" ] || fail "an unrelated line became a fact: '$other'"
	echo "OK: the parser reduces a synthetic log to the fact order"
	exit 0
fi

package=""
seconds=25
out=""
while [ $# -gt 0 ]; do
	case "$1" in
	--package) package="${2:?--package needs a value}"; shift 2 ;;
	--seconds) seconds="${2:?--seconds needs a value}"; shift 2 ;;
	--out) out="${2:?--out needs a value}"; shift 2 ;;
	*) refuse "unknown argument: $1" ;;
	esac
done
[ -n "$package" ] || refuse "--package is required (the client's application id)"
command -v adb >/dev/null 2>&1 || refuse "adb is not on PATH"
[ -n "$(adb devices | awk 'NR>1 && $2 == "device" {print $1; exit}')" ] ||
	refuse "no device is attached: 'adb devices' lists none. The delivery order is a device fact; an emulator or a" \
		"real device has to be present, and a unit test cannot stand in for it."

out="${out:-evidence/fix-l1/g12-rspw/PW08/android-order.log}"
mkdir -p "$(dirname "$out")"

echo "== clearing logcat"
adb logcat -c || fail "could not clear logcat"
echo "== launching $package"
adb shell monkey -p "$package" -c android.intent.category.LAUNCHER 1 >/dev/null 2>&1 ||
	fail "could not launch $package: is it installed on the device?"
# Android 16 REFUSES a trim injection that is not lower than the process's current level, and the process may
# already sit at RUNNING_CRITICAL after being backgrounded. So the level is read and recorded first: an injection
# that was refused and one that was delivered must never look the same in the capture.
process_pid="$(adb shell pidof "$package" 2>/dev/null | tr -d '\r')"
[ -n "$process_pid" ] || fail "no process for $package: is the core running?"
current_level="$(adb shell dumpsys activity processes 2>/dev/null |
	awk -v pid="$process_pid" '$0 ~ "ProcessRecord.*" pid ":" {found=1} found && /trimMemoryLevel=/ {print; exit}' |
	sed -n 's/.*trimMemoryLevel=\([0-9]*\).*/\1/p')"
printf 'WITNESS target_pid=%s\n' "$process_pid"
printf 'WITNESS trim_level_before=%s\n' "${current_level:-unknown}"

echo "== capturing for ${seconds}s"
deadline=$((SECONDS + seconds))
while [ "$SECONDS" -lt "$deadline" ]; do
	# The screen/lifecycle facts arrive from the framework, so the capture drives the same thing a user does:
	# the screen goes off and comes back while the app is installed.
	adb shell input keyevent KEYCODE_SLEEP >/dev/null 2>&1
	sleep 2
	adb shell input keyevent KEYCODE_WAKEUP >/dev/null 2>&1
	sleep 2
	# The injection's exit code and raw output are kept: a refused injection prints an IllegalArgumentException
	# and exits non-zero, and the row has to be able to tell that apart from a delivered fact.
	if [ -n "${current_level:-}" ] && [ "$current_level" -ge 10 ] 2>/dev/null; then
		# Android refuses RUNNING_LOW at this level. Saying so is better than a wall of rc=255 lines that look
		# like a broken capture: the fact is undeliverable by INJECTION until the process is fresh (level 0).
		printf 'WITNESS trim_injection=skipped current_level=%s reason=must-be-lower-than-current\n' \
			"$current_level"
		sleep 1
		continue
	fi
	injection="$(adb shell "am send-trim-memory $package RUNNING_LOW; echo rc=\$?" 2>&1)"
	injection_rc="$(printf '%s\n' "$injection" | sed -n 's/^rc=//p' | tr -d '\r')"
	printf 'WITNESS trim_injection=RUNNING_LOW rc=%s raw=%s\n' "${injection_rc:-unknown}" \
		"$(printf '%s' "$injection" | head -1 | tr -d '\r')"
	sleep 1
done

adb logcat -d -v threadtime >"$out" || fail "could not read the log"
sequence=$(normalise <"$out" | tr '\n' ' ' | sed 's/ $//')
printf 'WITNESS captured_sequence=%s\n' "$sequence"
printf 'WITNESS captured_raw=%s\n' "$out"
if [ -z "$sequence" ]; then
	fail "the capture contains no platform facts: the client did not log them, or the package is not the one that ran"
fi

if printf '%s\n' "$(known_orders)" | grep -Fxq "$sequence"; then
	printf 'WITNESS order_matches_a_known_table_row=yes\n'
	exit 0
fi
printf 'WITNESS order_matches_a_known_table_row=no\n'
printf 'WITNESS note=%s\n' "the observed order is not one of the table's rows; that is information, not a failure of" \
	"the client, and the row must say which order the device actually produced"
exit 1
