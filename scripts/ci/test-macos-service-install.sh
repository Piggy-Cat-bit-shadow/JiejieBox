#!/usr/bin/env bash
# Behavioural tests for scripts/macos/install-tun-service.sh.
#
# Usage: test-macos-service-install.sh
# Exit: 0 = every case behaved as required, 1 = a case did not.
#
# # The failure this exists to prevent
#
# The installer copied the new core and config over the active files and only
# THEN called `jiejie-tun-service install-owner`. On the second run with the same
# owner the record already existed, `install-owner` exited 1, and the script
# stopped there: the active core and config had already been replaced, while
# launchd was never restarted and no owner record was rewritten. The user was
# left with a half-installed mix of old and new files and an error message that
# looked like "nothing happened" (A-DMG-01).
#
# # What this suite runs
#
# It executes the REAL installer (no copy with its paths text-substituted) against
# a fixture. Two environment variables override the absolute target paths, and a
# mock PATH supplies the privileged commands (id, install, chown, codesign,
# launchctl, sleep, stat, mv, rm). The cases are the upgrade lifecycle, in order:
#
#   1. fresh install
#   2. same-owner install (upgrade) - must succeed, keep the anchor, restart
#   3. copy failure while staging - the old install must be untouched, retry works
#   4. swap failure mid-activation - the old files must be restored, retry works
#   5. different owner - must refuse before writing anything
#   6. active directory not root-owned - must refuse before writing anything
#   7. rollback that cannot restore - must keep the backup, not claim success
#   8/9. rollback after launchd was touched, with core / plist restore failures
#   10. a job that cannot be stopped - no file restored underneath it
#   11. a job loaded at entry - bootout BEFORE the first swap, then restore
#   12. a job absent at entry - no bootout, and no previous job restarted
#   13. a fresh install failure - delete what it created, name what it could not
#   14. bootout failure at entry - zero writes, zero copies, zero bootstrap
#   15. `launchctl print` fails with another error - state UNKNOWN, zero writes
#   16. the same, during cleanup - not treated as stopped
#   17/18. bootstrap / kickstart of the restored installation fails - reported
#   19/20. a fresh activation failure prints no command for the removed definition
#   21/22. a fresh install whose job cannot be stopped is told to delete, not copy
#
# Case 3's injected failure is in the staging copy; case 4's is the first swap,
# which is the harder property: files have already been replaced and must be
# rolled back. The launchctl mock models loaded/absent state and distinguishes
# "could not find service" (absent) from every other print failure (unknown).
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
root="$(cd "$script_dir/../.." && pwd)"
# JIEJIE_TEST_SUBJECT exists for the red-evidence run: it points the same suite
# at a pre-fix copy of the installer, whose absolute paths were made overridable.
# CI never sets it.
subject="${JIEJIE_TEST_SUBJECT:-$root/scripts/macos/install-tun-service.sh}"
[ -f "$subject" ] || { echo "FAIL: missing $subject" >&2; exit 1; }

work="$(mktemp -d "${TMPDIR:-/tmp}/jiejie-install-test.XXXXXX")"
trap 'rm -rf "$work"' EXIT

installed="$work/installed"
launchd_dir="$work/LaunchDaemons"
plist="$launchd_dir/io.jiejie.tun-service.plist"
core="$work/sing-box"
supervisor="$work/jiejie-tun-service"
config="$work/config.json"
calls="$work/calls.log"
launchctl_log="$work/launchctl.log"
mkdir -p "$launchd_dir"
: > "$calls"
: > "$launchctl_log"

pass=0
fail=0
ok() { echo "  PASS: $1"; pass=$((pass + 1)); }
bad() { echo "  FAIL: $1" >&2; fail=$((fail + 1)); }

expect_status() { # name want command...
  local name="$1" want="$2"; shift 2
  local out got=0
  out="$("$@" 2>&1)" || got=$?
  if [ "$got" -eq "$want" ]; then
    ok "$name"
  else
    bad "$name (exit $got, wanted $want)"
    printf '%s\n' "$out" | sed 's/^/        | /' >&2
  fi
}

expect_content() { # name path expected
  if [ -f "$2" ] && [ "$(cat "$2")" = "$3" ]; then
    ok "$1"
  else
    bad "$1 ($2 is '$(cat "$2" 2>/dev/null || echo '<missing>')', wanted '$3')"
  fi
}

expect_clean() { # name
  local leftovers
  leftovers="$(find "$installed" -maxdepth 1 \( -name '.install.*' -o -name '.backup.*' \) 2>/dev/null)"
  if [ -z "$leftovers" ]; then
    ok "$1"
  else
    bad "$1 (left behind: $leftovers)"
  fi
}

expect_launchctl_calls() { # name count
  local got
  got="$(wc -l < "$launchctl_log" | tr -d ' ')"
  if [ "$got" = "$2" ]; then
    ok "$1"
  else
    bad "$1 (launchctl calls = $got, wanted $2)"
    sed 's/^/        | /' "$launchctl_log" >&2
  fi
}

# A per-run marker, so assertions about one case never read another case's
# launchctl or install calls.
launchctl_mark() { wc -l < "$launchctl_log" | tr -d ' '; }
calls_mark() { wc -l < "$calls" | tr -d ' '; }
after_mark() { # logfile mark
  tail -n +$(( $2 + 1 )) "$1" 2>/dev/null || true
}
job_loaded() { printf 'loaded' > "$launchctl_log.state"; }
job_absent() { rm -f "$launchctl_log.state"; }

expect_clean_at() { # name dir
  local leftovers
  leftovers="$(find "$2" -maxdepth 1 \( -name '.install.*' -o -name '.backup.*' \) 2>/dev/null || true)"
  if [ -z "$leftovers" ]; then
    ok "$1"
  else
    bad "$1 (left behind: $leftovers)"
  fi
}

# Fixed-string output assertions. `line_of` returns the 1-based line number of the
# first match (empty when absent), so a case can prove that a command is printed
# only AFTER the state it depends on was established.
line_of() { # output fixed-string
  printf '%s\n' "$1" | grep -nF "$2" | head -1 | cut -d: -f1
}

expect_contains() { # name output fixed-string
  if printf '%s\n' "$2" | grep -qF "$3"; then
    ok "$1"
  else
    bad "$1 (missing: $3)"
    printf '%s\n' "$2" | sed 's/^/        | /' >&2
  fi
}

expect_absent() { # name output fixed-string
  if printf '%s\n' "$2" | grep -qF "$3"; then
    bad "$1 (printed: $3)"
    printf '%s\n' "$2" | sed 's/^/        | /' >&2
  else
    ok "$1"
  fi
}

# --- fixture -----------------------------------------------------------------

bin="$work/bin"
mkdir -p "$bin"

cat > "$bin/id" <<'SH'
#!/usr/bin/env bash
# `id -u` (root check) says 0; `id -u <user>` / `id -g <user>` name the fixture owner.
case "${1:-}" in
  -u) if [ "$#" -eq 1 ]; then echo 0; else echo 501; fi ;;
  -g) if [ "$#" -eq 1 ]; then echo 0; else echo 20; fi ;;
  *) echo 501 ;;
esac
SH

cat > "$bin/install" <<'SH'
#!/usr/bin/env bash
# Mock of install(1): creates directories / copies files with the requested mode,
# logs every call, and can fail one destination on demand (mid-copy failure).
set -eu
dir=0
mode=""
args=()
while [ "$#" -gt 0 ]; do
  case "$1" in
    -d) dir=1; shift ;;
    -o|-g) shift 2 ;;
    -m) mode="$2"; shift 2 ;;
    *) args+=("$1"); shift ;;
  esac
done
if [ "$dir" -eq 1 ]; then
  for target in ${args[@]+"${args[@]}"}; do
    mkdir -p "$target"
    [ -n "$mode" ] && chmod "$mode" "$target"
    printf 'install -d %s\n' "$target" >> "$JIEJIE_TEST_CALLS"
  done
  exit 0
fi
source_path="${args[0]}"
target_path="${args[1]}"
if [ "${JIEJIE_TEST_FAIL_INSTALL:-}" = "$(basename "$target_path")" ]; then
  echo "install: simulated failure writing $target_path" >&2
  exit 1
fi
cp "$source_path" "$target_path"
[ -n "$mode" ] && chmod "$mode" "$target_path"
printf 'install %s -> %s\n' "$source_path" "$target_path" >> "$JIEJIE_TEST_CALLS"
SH

cat > "$bin/chown" <<'SH'
#!/usr/bin/env bash
exit 0
SH

cat > "$bin/codesign" <<'SH'
#!/usr/bin/env bash
exit 0
SH

cat > "$bin/sleep" <<'SH'
#!/usr/bin/env bash
exit 0
SH

cat > "$bin/launchctl" <<'SH'
#!/usr/bin/env bash
# Records every call and MODELS the loaded state, because the installer has to
# confirm that a bootout actually removed the job before it mutates payload
# files. State lives in $JIEJIE_TEST_LAUNCHCTL.state ("loaded" / absent).
#   JIEJIE_TEST_FAIL_BOOTOUT_ALWAYS=1  every bootout fails and the job stays loaded
#   JIEJIE_TEST_FAIL_BOOTOUT=1         bootout fails once this run bootstrapped
#   JIEJIE_TEST_FAIL_KICKSTART_NEW=1   one-shot kickstart failure of the NEW job
#   JIEJIE_TEST_FAIL_KICKSTART_AT=N    the Nth kickstart of this run fails
#   JIEJIE_TEST_FAIL_BOOTSTRAP_AT=N    the Nth bootstrap of this run fails
#   JIEJIE_TEST_PRINT_UNKNOWN=1        print fails with a non-"could not find" error
#   JIEJIE_TEST_PRINT_UNKNOWN_AFTER_BOOTSTRAP=1
#                                      the same, but only after this run bootstrapped
printf '%s\n' "$*" >> "$JIEJIE_TEST_LAUNCHCTL"
printf 'launchctl %s\n' "$*" >> "$JIEJIE_TEST_CALLS"
state="$JIEJIE_TEST_LAUNCHCTL.state"
count_of() { local file="$1" n=0; [ -f "$file" ] && n="$(cat "$file")"; printf '%s' "$n"; }
case "${1:-}" in
  bootstrap)
    n=$(( $(count_of "$JIEJIE_TEST_LAUNCHCTL.bootstrap-count") + 1 ))
    printf '%s' "$n" > "$JIEJIE_TEST_LAUNCHCTL.bootstrap-count"
    if [ "${JIEJIE_TEST_FAIL_BOOTSTRAP_AT:-}" = "$n" ]; then
      echo "launchctl: simulated bootstrap failure" >&2
      exit 1
    fi
    printf 'loaded' > "$state"
    : > "$JIEJIE_TEST_LAUNCHCTL.bootstrapped"
    exit 0
    ;;
  bootout)
    if [ "${JIEJIE_TEST_FAIL_BOOTOUT_ALWAYS:-}" = 1 ]; then
      echo "launchctl: simulated bootout failure" >&2
      exit 1
    fi
    if [ "${JIEJIE_TEST_FAIL_BOOTOUT:-}" = 1 ] && [ -e "$JIEJIE_TEST_LAUNCHCTL.bootstrapped" ]; then
      echo "launchctl: simulated bootout failure" >&2
      exit 1
    fi
    rm -f "$state"
    exit 0
    ;;
  print)
    if [ "${JIEJIE_TEST_PRINT_UNKNOWN:-}" = 1 ]; then
      echo "launchctl: operation not permitted" >&2
      exit 1
    fi
    if [ "${JIEJIE_TEST_PRINT_UNKNOWN_AFTER_BOOTSTRAP:-}" = 1 ] && [ -e "$JIEJIE_TEST_LAUNCHCTL.bootstrapped" ]; then
      echo "launchctl: operation not permitted" >&2
      exit 1
    fi
    [ -f "$state" ] && exit 0
    echo "Could not find service \"${2:-}\" in domain for system" >&2
    exit 1
    ;;
  kickstart)
    n=$(( $(count_of "$JIEJIE_TEST_LAUNCHCTL.kickstart-count") + 1 ))
    printf '%s' "$n" > "$JIEJIE_TEST_LAUNCHCTL.kickstart-count"
    if [ "${JIEJIE_TEST_FAIL_KICKSTART_AT:-}" = "$n" ]; then
      echo "launchctl: simulated kickstart failure" >&2
      exit 1
    fi
    if [ "${JIEJIE_TEST_FAIL_KICKSTART_NEW:-}" = 1 ]; then
      if [ ! -e "$JIEJIE_TEST_LAUNCHCTL.kickstart-failed" ]; then
        : > "$JIEJIE_TEST_LAUNCHCTL.kickstart-failed"
        echo "launchctl: simulated kickstart failure" >&2
        exit 1
      fi
    fi
    exit 0
    ;;
esac
exit 0
SH

cat > "$bin/stat" <<'SH'
#!/usr/bin/env bash
# The fixture files are owned by the test user, so stat lies about the target
# installation: root:wheel 0755. JIEJIE_TEST_STAT_BAD_PATH selects one path that
# is reported as owned by uid 501, for the ownership-refusal case.
set -eu
case "${1:-}" in
  -f|-c) format="$2"; path="$3" ;;
  *) echo "stat: unsupported invocation: $*" >&2; exit 2 ;;
esac
: "$format"
if [ -n "${JIEJIE_TEST_STAT_BAD_PATH:-}" ] && [ "$path" = "$JIEJIE_TEST_STAT_BAD_PATH" ]; then
  echo "501:20:755"
else
  echo "0:0:755"
fi
SH

cat > "$bin/mv" <<'SH'
#!/usr/bin/env bash
# Real mv, except one staged file can fail to activate, and one backup file can
# fail to be restored. Only a source under a .install.* staging directory fails
# to activate, and only a source under a .backup.* directory fails to restore,
# so each injected fault exercises exactly the branch it names.
set -eu
target=""
staged=""
backup=""
for arg in "$@"; do
  target="$arg"
  case "$arg" in
    */.install.*/*) staged="$arg" ;;
    */.backup.*/*) backup="$arg" ;;
  esac
done
if [ -n "$staged" ] && [ -z "$backup" ] && [ "${JIEJIE_TEST_FAIL_ACTIVATE:-}" = "$(basename "$target")" ]; then
  echo "mv: simulated failure activating $target" >&2
  exit 1
fi
if [ -n "$backup" ] && [ "${JIEJIE_TEST_FAIL_RESTORE:-}" = "$(basename "$target")" ]; then
  echo "mv: simulated failure restoring $target" >&2
  exit 1
fi
printf 'mv %s\n' "$target" >> "$JIEJIE_TEST_CALLS"
exec "$JIEJIE_TEST_REAL_MV" "$@"
SH

cat > "$bin/rm" <<'SH'
#!/usr/bin/env bash
# Real rm, except one exact path can fail to be removed, for the fresh-install
# failure whose cleanup must delete its own plist but cannot.
set -eu
last=""
for arg in "$@"; do
  case "$arg" in -*) ;; *) last="$arg" ;; esac
done
if [ -n "${JIEJIE_TEST_FAIL_RM_PATH:-}" ] && [ "$last" = "$JIEJIE_TEST_FAIL_RM_PATH" ]; then
  echo "rm: simulated failure removing $last" >&2
  exit 1
fi
exec "$JIEJIE_TEST_REAL_RM" "$@"
SH

# The rollback copies a backup back over the active path (cp -p), because a
# hardlinked backup and the active name can be the same inode where a rename
# cannot work. Case 7 injects its fault here.
cat > "$bin/cp" <<'SH'
#!/usr/bin/env bash
# Real cp, except a backup source can fail to be restored.
set -eu
target=""
backup=""
for arg in "$@"; do
  target="$arg"
  case "$arg" in
    */.backup.*/*) backup="$arg" ;;
    *.plist.backup.*) backup="$arg" ;;
  esac
done
if [ -n "$backup" ] && [ "${JIEJIE_TEST_FAIL_RESTORE:-}" = "$(basename "$target")" ]; then
  echo "cp: simulated failure restoring $target" >&2
  exit 1
fi
exec "$JIEJIE_TEST_REAL_CP" "$@"
SH

chmod +x "$bin"/*
real_mv="$(command -v mv)"
real_cp="$(command -v cp)"
real_rm="$(command -v rm)"

cat > "$supervisor" <<'SH'
#!/usr/bin/env bash
# Fixture supervisor: implements only install-owner, matching the real command's
# refusal to overwrite an existing record without --replace.
set -eu
[ "${1:-}" = install-owner ] || { echo "unexpected supervisor command: $*" >&2; exit 2; }
shift
record=""
uid=""
gid=""
user=""
replace=0
while [ "$#" -gt 0 ]; do
  case "$1" in
    --owner-record) record="$2"; shift 2 ;;
    --uid) uid="$2"; shift 2 ;;
    --gid) gid="$2"; shift 2 ;;
    --user) user="$2"; shift 2 ;;
    --replace) replace=1; shift ;;
    *) echo "unexpected install-owner argument: $1" >&2; exit 2 ;;
  esac
done
[ -n "$record" ] && [ -n "$uid" ] || { echo "missing owner record/uid" >&2; exit 2; }
if [ -e "$record" ] && [ "$replace" -ne 1 ]; then
  echo "localpeer: invalid owner record: $record already exists" >&2
  exit 1
fi
printf '{\n  "uid": %s,\n  "gid": %s,\n  "user_name": "%s",\n  "recorded_at": "2026-12-06T00:00:00Z",\n  "version": 1\n}\n' \
  "$uid" "$gid" "$user" > "$record"
chmod 0600 "$record"
SH
chmod +x "$supervisor"

run_install() {
  # Each run gets its own one-shot kickstart fault and its own launchd
  # per-run sentinels: the sentinel is what makes an injected failure fire
  # exactly once and scope it to this run, and it must not leak into the next
  # case (a leaked sentinel makes a following case succeed unexpectedly).
  local dir="${run_dir:-$installed}"
  local pl="${run_plist:-$plist}"
  local cl="${run_calls:-$calls}"
  local ll="${run_launchctl_log:-$launchctl_log}"
  rm -f "$ll.kickstart-failed" 2>/dev/null || true
  rm -f "$ll.bootstrapped" 2>/dev/null || true
  rm -f "$ll.bootstrap-count" 2>/dev/null || true
  rm -f "$ll.kickstart-count" 2>/dev/null || true
  PATH="$bin:$PATH" \
  JIEJIE_INSTALL_DIR="$dir" \
  JIEJIE_PLIST="$pl" \
  JIEJIE_TEST_CALLS="$cl" \
  JIEJIE_TEST_LAUNCHCTL="$ll" \
  JIEJIE_TEST_REAL_MV="$real_mv" \
  JIEJIE_TEST_REAL_CP="$real_cp" \
  JIEJIE_TEST_REAL_RM="$real_rm" \
  JIEJIE_TEST_FAIL_INSTALL="${JIEJIE_TEST_FAIL_INSTALL:-}" \
  JIEJIE_TEST_FAIL_ACTIVATE="${JIEJIE_TEST_FAIL_ACTIVATE:-}" \
  JIEJIE_TEST_STAT_BAD_PATH="${JIEJIE_TEST_STAT_BAD_PATH:-}" \
  JIEJIE_TEST_FAIL_RESTORE="${JIEJIE_TEST_FAIL_RESTORE:-}" \
  JIEJIE_TEST_FAIL_KICKSTART_NEW="${JIEJIE_TEST_FAIL_KICKSTART_NEW:-}" \
  JIEJIE_TEST_FAIL_KICKSTART_AT="${JIEJIE_TEST_FAIL_KICKSTART_AT:-}" \
  JIEJIE_TEST_FAIL_BOOTSTRAP_AT="${JIEJIE_TEST_FAIL_BOOTSTRAP_AT:-}" \
  JIEJIE_TEST_FAIL_BOOTOUT="${JIEJIE_TEST_FAIL_BOOTOUT:-}" \
  JIEJIE_TEST_FAIL_BOOTOUT_ALWAYS="${JIEJIE_TEST_FAIL_BOOTOUT_ALWAYS:-}" \
  JIEJIE_TEST_FAIL_RM_PATH="${JIEJIE_TEST_FAIL_RM_PATH:-}" \
  JIEJIE_TEST_PRINT_UNKNOWN="${JIEJIE_TEST_PRINT_UNKNOWN:-}" \
  JIEJIE_TEST_PRINT_UNKNOWN_AFTER_BOOTSTRAP="${JIEJIE_TEST_PRINT_UNKNOWN_AFTER_BOOTSTRAP:-}" \
  bash "$subject" \
    --binary "$core" --supervisor "$supervisor" --config "$config" --user audit
}

# A second, entirely empty installation, for the fresh-install failure cases.
# It has its own launchd state and call logs so nothing from the upgrade
# sequence leaks into it.
fresh_root="$work/fresh"
fresh_installed="$fresh_root/installed"
fresh_launchd_dir="$fresh_root/LaunchDaemons"
fresh_plist="$fresh_launchd_dir/io.jiejie.tun-service.plist"
fresh_calls="$work/fresh-calls.log"
fresh_launchctl_log="$work/fresh-launchctl.log"
mkdir -p "$fresh_launchd_dir"
: > "$fresh_calls"
: > "$fresh_launchctl_log"
run_fresh_install() {
  run_dir="$fresh_installed" \
  run_plist="$fresh_plist" \
  run_calls="$fresh_calls" \
  run_launchctl_log="$fresh_launchctl_log" \
  run_install
}
fresh_launchctl_mark() { wc -l < "$fresh_launchctl_log" | tr -d ' '; }

# Empty the fresh fixture again. Some failures deliberately leave the NEW files
# in place (an unconfirmed stop), so a later case must not inherit an install
# directory that already has an owner record - it would stop being a fresh
# install and exercise the upgrade path by accident.
reset_fresh() {
  rm -rf "$fresh_installed" "$fresh_plist"
  rm -f "$fresh_launchctl_log".*
  mkdir -p "$fresh_launchd_dir"
  : > "$fresh_calls"
  : > "$fresh_launchctl_log"
}

# --- 1. fresh install --------------------------------------------------------

echo "== 1. fresh install =="
printf 'core-v1' > "$core"
printf 'config-v1' > "$config"
expect_status "a fresh install succeeds" 0 run_install
expect_content "the installed core is the requested core" "$installed/sing-box" "core-v1"
expect_content "the installed config is the requested config" "$installed/config.json" "config-v1"
if grep -q '"uid": 501' "$installed/owner.json" 2>/dev/null; then
  ok "the owner record names the requested owner"
else
  bad "the owner record does not name uid 501"
fi
[ -f "$plist" ] && ok "the launchd definition was installed" || bad "the launchd definition is missing"
expect_launchctl_calls "launchd was bootstrapped and kicked" 4
expect_clean "no staging or backup directory is left behind"

# --- 2. same owner: upgrade --------------------------------------------------

echo
echo "== 2. same-owner reinstall (upgrade) =="
record_before="$(cat "$installed/owner.json")"
printf 'core-v2' > "$core"
printf 'config-v2' > "$config"
expect_status "an upgrade with the same owner succeeds" 0 run_install
expect_content "the upgrade replaced the core" "$installed/sing-box" "core-v2"
expect_content "the upgrade replaced the config" "$installed/config.json" "config-v2"
if [ "$(cat "$installed/owner.json")" = "$record_before" ]; then
  ok "the upgrade left the owner record (trust anchor) untouched"
else
  bad "the upgrade rewrote the owner record"
fi
expect_launchctl_calls "the upgrade restarted the daemon" 10
expect_clean "the upgrade left no staging or backup directory"

# --- 3. copy failure while staging ------------------------------------------

echo
echo "== 3. a staging copy failure leaves the previous install intact =="
printf 'core-v3' > "$core"
printf 'config-v3' > "$config"
failure_out=""
failure_rc=0
failure_out="$(JIEJIE_TEST_FAIL_INSTALL=config.json run_install 2>&1)" || failure_rc=$?
if [ "$failure_rc" -ne 0 ] && printf '%s' "$failure_out" | grep -qF "cannot stage the configuration"; then
  ok "the failing install exits non-zero and names the staging failure"
else
  bad "the failing install did not fail the way it should (exit $failure_rc)"
  printf '%s\n' "$failure_out" | sed 's/^/        | /' >&2
fi
expect_content "the previous core is still active after the failed copy" "$installed/sing-box" "core-v2"
expect_content "the previous config is still active after the failed copy" "$installed/config.json" "config-v2"
expect_launchctl_calls "the failed copy did not restart the daemon" 15
expect_clean "the failed copy removed its staging directory"
expect_status "a retry after the failed copy succeeds" 0 run_install
expect_content "the retry installed the new core" "$installed/sing-box" "core-v3"
expect_content "the retry installed the new config" "$installed/config.json" "config-v3"
expect_launchctl_calls "the retry restarted the daemon" 21

# --- 4. swap failure mid-activation -----------------------------------------

echo
echo "== 4. a mid-swap failure restores the previous files =="
printf 'core-v4' > "$core"
printf 'config-v4' > "$config"
failure_out=""
failure_rc=0
failure_out="$(JIEJIE_TEST_FAIL_ACTIVATE=config.json run_install 2>&1)" || failure_rc=$?
if [ "$failure_rc" -ne 0 ] && printf '%s' "$failure_out" | grep -qF "the previous installation was restored"; then
  ok "the failing swap exits non-zero and reports the rollback"
else
  bad "the failing swap did not roll back as required (exit $failure_rc)"
  printf '%s\n' "$failure_out" | sed 's/^/        | /' >&2
fi
expect_content "the rolled-back core is the previous core" "$installed/sing-box" "core-v3"
expect_content "the previous config survived the failed swap" "$installed/config.json" "config-v3"
expect_launchctl_calls "the failed swap did not restart the daemon" 26
expect_clean "the failed swap removed its staging and backup directories"
expect_status "a retry after the failed swap succeeds" 0 run_install
expect_content "the retry installed the new core after the rollback" "$installed/sing-box" "core-v4"
expect_content "the retry installed the new config after the rollback" "$installed/config.json" "config-v4"
expect_launchctl_calls "the retry after the rollback restarted the daemon" 32

# --- 5. different owner ------------------------------------------------------

echo
echo "== 5. a different owner is refused without touching the install =="
printf '{\n  "uid": 999,\n  "gid": 20,\n  "user_name": "other",\n  "version": 1\n}\n' > "$installed/owner.json"
printf 'core-v5' > "$core"
failure_out=""
failure_rc=0
failure_out="$(run_install 2>&1)" || failure_rc=$?
if [ "$failure_rc" -ne 0 ] && printf '%s' "$failure_out" | grep -qF "refusing to change the service owner"; then
  ok "the different-owner run is refused by name"
else
  bad "the different-owner run was not refused as required (exit $failure_rc)"
  printf '%s\n' "$failure_out" | sed 's/^/        | /' >&2
fi
expect_content "the refused run did not replace the active core" "$installed/sing-box" "core-v4"
expect_content "the refused run did not replace the active config" "$installed/config.json" "config-v4"
if grep -q '"uid": 999' "$installed/owner.json"; then
  ok "the refused run did not rewrite the owner record"
else
  bad "the refused run rewrote the owner record"
fi
expect_launchctl_calls "the refused run did not restart the daemon" 32
expect_clean "the refused run wrote nothing"

# Restore the owner the service was installed for; the upgrade must now work.
printf '{\n  "uid": 501,\n  "gid": 20,\n  "user_name": "audit",\n  "version": 1\n}\n' > "$installed/owner.json"
expect_status "the install succeeds again once the owner record matches" 0 run_install
expect_content "the recovered upgrade installed the new core" "$installed/sing-box" "core-v5"
expect_launchctl_calls "the recovered upgrade restarted the daemon" 38

# --- 6. active directory not root-owned -------------------------------------

echo
echo "== 6. an installation another user controls is refused =="
printf 'core-v6' > "$core"
failure_out=""
failure_rc=0
failure_out="$(JIEJIE_TEST_STAT_BAD_PATH="$installed" run_install 2>&1)" || failure_rc=$?
if [ "$failure_rc" -ne 0 ] && printf '%s' "$failure_out" | grep -qF "owned by uid 501, not root"; then
  ok "the non-root-owned install directory is refused by name"
else
  bad "the non-root-owned install directory was not refused as required (exit $failure_rc)"
  printf '%s\n' "$failure_out" | sed 's/^/        | /' >&2
fi
expect_content "the refused run left the active core alone" "$installed/sing-box" "core-v5"
expect_launchctl_calls "the refused run did not restart the daemon" 38

# --- 7. rollback that cannot restore must keep the backup --------------------

echo
echo "== 7. a failed rollback keeps the backup instead of destroying it =="
# Two faults at once: the swap dies part-way (so the rollback runs) and the
# restore of the old core fails. The installer must NOT claim the previous
# installation was restored, must exit non-zero, and must keep the backup it
# would otherwise have deleted - that directory is the only way an operator can
# finish the rollback by hand.
printf 'core-v7' > "$core"
rollback_out=""
rollback_rc=0
rollback_out="$(JIEJIE_TEST_FAIL_ACTIVATE=config.json JIEJIE_TEST_FAIL_RESTORE=sing-box run_install 2>&1)" || rollback_rc=$?
if [ "$rollback_rc" -ne 0 ]; then
  ok "a failed rollback exits non-zero"
else
  bad "a failed rollback exited 0"
fi
if printf '%s' "$rollback_out" | grep -qF "could NOT be fully restored"; then
  ok "the failed rollback says so by name"
else
  bad "the failed rollback was not reported as such"
  printf '%s\n' "$rollback_out" | sed 's/^/        | /' >&2
fi
if printf '%s' "$rollback_out" | grep -qF "the previous installation was restored"; then
  bad "the failed rollback still claimed the previous installation was restored"
else
  ok "the failed rollback does not claim a restore it did not perform"
fi
kept_backups="$(find "$installed" -maxdepth 1 -name '.backup.*' -type d 2>/dev/null | wc -l | tr -d ' ')"
if [ "$kept_backups" -ge 1 ]; then
  ok "the backup survives a failed rollback"
  kept_core="$(find "$installed" -maxdepth 2 -path '*/\.backup.*/sing-box' -type f 2>/dev/null | head -1)"
  if [ -n "$kept_core" ] && [ "$(cat "$kept_core" 2>/dev/null)" = "core-v5" ]; then
    ok "the surviving backup holds the previous core"
  else
    bad "the surviving backup does not hold the previous core (found: ${kept_core:-none})"
  fi
  if printf '%s' "$rollback_out" | grep -qF "finish the rollback in this order:"; then
    ok "the failure names the recovery command"
  else
    bad "the failure does not name a recovery command"
  fi
  if printf '%s' "$rollback_out" | grep -qF "do not bootstrap any job until every copy"; then
    ok "the failed rollback gates the restart on every restore"
  else
    bad "the failed rollback does not gate the restart on the restores"
  fi
  if printf '%s' "$rollback_out" | grep -qF "sudo launchctl bootstrap"; then
    bad "the failed rollback printed a bootstrap command"
  else
    ok "the failed rollback prints no bootstrap command"
  fi
else
  bad "the backup was deleted after a failed rollback"
fi
# Clean the fixture so the suite can keep running from a known state.
find "$installed" -maxdepth 1 -name '.backup.*' -type d -exec rm -rf {} + 2>/dev/null || true

# --- 8/9. rollback after launchd was touched --------------------------------
#
# The harder half of A-DMG-01: the swaps completed and the job was restarted, so
# a rollback has to take the replacement job down BEFORE it mutates the payload,
# and must not start the previous job at all when a restore failed - starting a
# daemon against a half-restored payload is worse than leaving it stopped.

# 8. the core cannot be restored after the job was restarted
echo
echo "== 8. a post-activation core restore failure leaves the service down =="
job_loaded
printf 'core-v8' > "$core"
before_calls="$(wc -l < "$launchctl_log" | tr -d ' ')"
post_core_out=""
post_core_rc=0
# Fail the restore of the core only. The swaps all succeed, so launchd is
# touched and the rollback runs from cleanup.
post_core_out="$(JIEJIE_TEST_FAIL_KICKSTART_NEW=1 JIEJIE_TEST_FAIL_RESTORE=sing-box run_install 2>&1)" || post_core_rc=$?
if [ "$post_core_rc" -ne 0 ]; then ok "the post-activation core failure exits non-zero"; else bad "the post-activation core failure exited 0"; fi
if printf '%s' "$post_core_out" | grep -qF "the service is DOWN"; then
  ok "a failed post-activation rollback says the service was left down"
else
  bad "a failed post-activation rollback did not say the service is left down"
  printf '%s\n' "$post_core_out" | sed 's/^/        | /' >&2
fi
if printf '%s' "$post_core_out" | grep -qF "starting it against a"; then
  ok "the failure explains why the service was not restarted"
else
  bad "the failure does not explain why the service was left stopped"
fi
# The tail of the launchctl log after the mutation must contain no bootstrap and
# no kickstart: those are exactly what would start a broken installation.
# Everything after the failed kickstart of the NEW job is the rollback itself.
last_kick="$(grep -n 'kickstart' "$launchctl_log" | tail -1 | cut -d: -f1)"
tail_calls="$(tail -n +$((last_kick + 1)) "$launchctl_log" 2>/dev/null || true)"
if printf '%s' "$tail_calls" | grep -qE '^bootstrap '; then
  bad "the failed rollback still bootstrapped a job"
  printf '%s\n' "$tail_calls" | sed 's/^/        | /' >&2
else
  ok "the failed rollback bootstrapped nothing"
fi
if printf '%s' "$tail_calls" | grep -q '^kickstart'; then
  bad "the failed rollback still kickstarted a job"
else
  ok "the failed rollback kickstarted nothing"
fi
if printf '%s' "$tail_calls" | grep -q 'bootout'; then
  ok "the failed rollback took the replacement job down before restoring"
else
  bad "the failed rollback did not bootout before restoring"
fi
if printf '%s' "$post_core_out" | grep -qF "the job is confirmed gone"; then
  ok "the recovery instructions state the job is already stopped"
else
  bad "the recovery instructions do not state the job is already stopped"
fi
if printf '%s' "$post_core_out" | grep -qF "sudo launchctl bootstrap"; then
  bad "the failed rollback printed a bootstrap command"
else
  ok "the failed rollback prints no bootstrap command"
fi
# Order matters: the confirmed-absent statement must precede the payload copy,
# and the restart must be gated on every restore having succeeded.
confirm_line="$(printf '%s\n' "$post_core_out" | grep -n "the job is confirmed gone" | head -1 | cut -d: -f1)" || true
copy_line="$(printf '%s\n' "$post_core_out" | grep -n "cp -a '" | head -1 | cut -d: -f1)" || true
gate_line="$(printf '%s\n' "$post_core_out" | grep -n "do not bootstrap any job until every copy" | head -1 | cut -d: -f1)" || true
if [ -n "$confirm_line" ] && [ -n "$copy_line" ] && [ "$confirm_line" -lt "$copy_line" ] &&
   [ -n "$gate_line" ] && [ "$gate_line" -gt "$copy_line" ]; then
  ok "the recovery instructions stop, then copy, then gate the restart"
else
  bad "the recovery instructions are out of order (confirm=$confirm_line copy=$copy_line gate=$gate_line)"
fi
kept_core="$(find "$installed" -maxdepth 2 -path '*/.backup.*/sing-box' -type f 2>/dev/null | head -1)"
if [ -n "$kept_core" ] && [ "$(cat "$kept_core" 2>/dev/null)" = "core-v7" ]; then
  # core-v7, not core-v5: case 7 could not restore the core either, so the active
  # core when case 8 ran was already the un-restored v7. The backup must hold exactly
  # what was active before this install.
  ok "the previous core survives in the kept backup"
else
  bad "the previous core did not survive (found: ${kept_core:-none}, content: $(cat "$kept_core" 2>/dev/null || echo unreadable))"
fi
find "$installed" -maxdepth 1 -name '.backup.*' -type d -exec rm -rf {} + 2>/dev/null || true

# 9. the previous launchd definition cannot be restored
echo
echo "== 9. a plist restore failure names the kept definition =="
job_loaded
printf 'core-v9' > "$core"
before_calls="$(wc -l < "$launchctl_log" | tr -d ' ')"
post_plist_out=""
post_plist_rc=0
post_plist_out="$(JIEJIE_TEST_FAIL_KICKSTART_NEW=1 JIEJIE_TEST_FAIL_RESTORE='io.jiejie.tun-service.plist' run_install 2>&1)" || post_plist_rc=$?
if [ "$post_plist_rc" -ne 0 ]; then ok "the plist restore failure exits non-zero"; else bad "the plist restore failure exited 0"; fi
if printf '%s' "$post_plist_out" | grep -qF "previous launchd definition kept in:"; then
  ok "the kept launchd definition is named"
else
  bad "the kept launchd definition is not named"
  printf '%s\n' "$post_plist_out" | sed 's/^/        | /' >&2
fi
if printf '%s' "$post_plist_out" | grep -qF "sudo cp -p"; then
  ok "the recovery instructions restore the previous launchd definition"
else
  bad "the recovery instructions do not restore the previous launchd definition"
fi
if printf '%s' "$post_plist_out" | grep -qF "sudo launchctl bootstrap"; then
  bad "the plist restore failure printed a bootstrap command"
else
  ok "the plist restore failure prints no bootstrap command"
fi
kept_plist="$(find "$(dirname "$plist")" -maxdepth 1 -name '.io.jiejie.tun-service.plist.backup.*' -type f 2>/dev/null | head -1)"
if [ -n "$kept_plist" ]; then
  ok "the previous launchd definition survives in a kept backup"
else
  bad "the previous launchd definition was deleted after a failed restore"
fi
last_kick="$(grep -n 'kickstart' "$launchctl_log" | tail -1 | cut -d: -f1)"
tail_calls="$(tail -n +$((last_kick + 1)) "$launchctl_log" 2>/dev/null || true)"
if printf '%s' "$tail_calls" | grep -qE '^bootstrap '; then
  bad "the plist restore failure still bootstrapped a job"
  printf '%s\n' "$tail_calls" | sed 's/^/        | /' >&2
else
  ok "the plist restore failure bootstrapped nothing"
fi
find "$installed" -maxdepth 1 -name '.backup.*' -type d -exec rm -rf {} + 2>/dev/null || true
find "$(dirname "$plist")" -maxdepth 1 -name '.io.jiejie.tun-service.plist.backup.*' -type f -delete 2>/dev/null || true

# --- 10. a job that cannot be stopped is not restored underneath ------------
#
# Codex round 6 measured the false report this case exists to prevent: cleanup
# ignored a failed bootout, restored files over the running job and then claimed
# the service was DOWN. If the stop cannot be confirmed, the payload must be
# left alone and the installation reported as the NEW, coherent one.

echo
echo "== 10. a failed bootout leaves the payload alone and says so =="
job_loaded
printf 'core-v10' > "$core"
before_calls="$(wc -l < "$launchctl_log" | tr -d ' ')"
stuck_out=""
stuck_rc=0
stuck_out="$(JIEJIE_TEST_FAIL_KICKSTART_NEW=1 JIEJIE_TEST_FAIL_BOOTOUT=1 run_install 2>&1)" || stuck_rc=$?
if [ "$stuck_rc" -ne 0 ]; then ok "the unstoppable-job failure exits non-zero"; else bad "the unstoppable-job failure exited 0"; fi
if printf '%s' "$stuck_out" | grep -qF "could not stop system/"; then
  ok "the failure names the job it could not stop"
else
  bad "the failure does not name the job it could not stop"
  printf '%s\n' "$stuck_out" | sed 's/^/        | /' >&2
fi
if printf '%s' "$stuck_out" | grep -qF "no file was restored over it"; then
  ok "the failure says the payload was left untouched"
else
  bad "the failure does not say the payload was left untouched"
fi
if printf '%s' "$stuck_out" | grep -qF "the service is DOWN"; then
  bad "the unstoppable-job path still claimed the service is DOWN"
else
  ok "the unstoppable-job path does not claim the service is DOWN"
fi
# The NEW core must still be the active one: nothing was restored underneath the
# running job, so the installation stays coherent at the new version.
expect_content "the new core is still the active one" "$installed/sing-box" "core-v10"
if [ -f "$installed/.backup."* ] 2>/dev/null; then
  :
fi
kept_backups="$(find "$installed" -maxdepth 1 -name '.backup.*' -type d 2>/dev/null | wc -l | tr -d ' ')"
if [ "$kept_backups" -ge 1 ]; then
  ok "the previous files are kept for a manual rollback"
else
  bad "the previous files were deleted although the job could not be stopped"
fi
# Recovery order in this path too: stop first, then copy, and only behind an
# explicit "confirmed absent" gate. The printed block must not hand the operator
# a bootstrap command that would run against a job whose stop failed.
boot_line="$(printf '%s\n' "$stuck_out" | grep -n "launchctl bootout" | head -1 | cut -d: -f1)" || true
gate_line="$(printf '%s\n' "$stuck_out" | grep -n "continue only when this reports" | head -1 | cut -d: -f1)" || true
copy_line="$(printf '%s\n' "$stuck_out" | grep -n "cp -a '" | head -1 | cut -d: -f1)" || true
if [ -n "$boot_line" ] && [ -n "$copy_line" ] && [ "$boot_line" -lt "$copy_line" ]; then
  ok "the manual rollback stops the job before copying"
else
  bad "the manual rollback copies before stopping (boot=$boot_line copy=$copy_line)"
fi
if [ -n "$gate_line" ] && [ -n "$copy_line" ] && [ "$gate_line" -lt "$copy_line" ]; then
  ok "the manual rollback gates the copy on a confirmed-absent job"
else
  bad "the manual rollback copies without a confirmed-absent gate (gate=$gate_line copy=$copy_line)"
fi
if printf '%s' "$stuck_out" | grep -qF "sudo launchctl bootstrap"; then
  bad "the stop-failure path printed a bootstrap command"
else
  ok "the stop-failure path prints no bootstrap command"
fi
if printf '%s' "$stuck_out" | grep -qF "the job state could not be determined"; then
  bad "the loaded job was reported as an undeterminable state"
else
  ok "the loaded job is reported as loaded, not as undeterminable"
fi
find "$installed" -maxdepth 1 -name '.backup.*' -type d -exec rm -rf {} + 2>/dev/null || true
rm -f "$launchctl_log.state"

# --- 11. a job loaded at entry is stopped BEFORE the first swap --------------
#
# Codex round 7 reproduced this: a pre-activation failure (the config cannot be
# activated) left the OLD job running on a MIXED payload - the new core had
# already replaced the old one, launchd had never been touched, and cleanup
# claimed the old job was still the coherent previous installation. The job must
# be booted out, and its absence confirmed, before any active file changes; if
# the run then fails, the previous files are restored and the old job restarted.

echo
echo "== 11. a loaded job is stopped before the first swap =="
job_loaded
printf 'core-v11' > "$core"
printf 'config-v11' > "$config"
ll_mark="$(launchctl_mark)"
call_mark="$(calls_mark)"
loaded_out=""
loaded_rc=0
loaded_out="$(JIEJIE_TEST_FAIL_ACTIVATE=config.json run_install 2>&1)" || loaded_rc=$?
loaded_calls="$(after_mark "$launchctl_log" "$ll_mark")"
loaded_install_calls="$(after_mark "$calls" "$call_mark")"
if [ "$loaded_rc" -ne 0 ]; then ok "the loaded-job pre-activation failure exits non-zero"; else bad "the loaded-job pre-activation failure exited 0"; fi
if printf '%s' "$loaded_out" | grep -qF "the previous installation was restored" &&
   printf '%s' "$loaded_out" | grep -qF "did not complete"; then
  ok "the loaded-job failure reports the previous installation was restored"
else
  bad "the loaded-job failure does not report a restored previous installation"
  printf '%s\n' "$loaded_out" | sed 's/^/        | /' >&2
fi
if [ "$(printf '%s\n' "$loaded_calls" | sed -n '1p')" = "print system/io.jiejie.tun-service" ] &&
   [ "$(printf '%s\n' "$loaded_calls" | sed -n '2p')" = "bootout system/io.jiejie.tun-service" ] &&
   [ "$(printf '%s\n' "$loaded_calls" | sed -n '3p')" = "print system/io.jiejie.tun-service" ]; then
  ok "the job state was read, then bootout, then confirmed before staging"
else
  bad "the job was not stopped and confirmed before staging"
  printf '%s\n' "$loaded_calls" | sed 's/^/        | /' >&2
fi
boot_at="$(printf '%s\n' "$loaded_install_calls" | grep -n '^launchctl bootout' | head -1 | cut -d: -f1)" || true
core_swap_at="$(printf '%s\n' "$loaded_install_calls" | grep -n '^mv .*/sing-box$' | head -1 | cut -d: -f1)" || true
if [ -n "$boot_at" ] && [ -n "$core_swap_at" ] && [ "$boot_at" -lt "$core_swap_at" ]; then
  ok "the bootout happened before the core was replaced"
else
  bad "the core was replaced before the bootout (bootout=$boot_at core=$core_swap_at)"
  printf '%s\n' "$loaded_install_calls" | sed 's/^/        | /' >&2
fi
if printf '%s' "$loaded_calls" | grep -qE '^(bootstrap|kickstart) '; then
  ok "the previous job was restarted after the restore"
else
  bad "the previous job was not restarted after the restore"
  printf '%s\n' "$loaded_calls" | sed 's/^/        | /' >&2
fi
expect_content "the loaded-job rollback restored the previous core" "$installed/sing-box" "core-v10"
expect_content "the loaded-job rollback restored the previous config" "$installed/config.json" "config-v4"
[ -f "$launchctl_log.state" ] && ok "the previous job is loaded again" || bad "the previous job was not loaded again"
expect_clean "the loaded-job rollback left no staging or backup directory"

# --- 12. a job absent at entry is not booted out and is not restarted ---------
#
# The same upgrade, but nothing was loaded when the run started. There is
# nothing to bootout before the swap and, when the swap fails, no previous job
# may be started: a bootstrap/kickstart here would create the service the user
# did not have.

echo
echo "== 12. a job absent at entry is neither booted out nor restarted =="
job_absent
printf 'core-v12' > "$core"
printf 'config-v12' > "$config"
ll_mark="$(launchctl_mark)"
absent_out=""
absent_rc=0
absent_out="$(JIEJIE_TEST_FAIL_ACTIVATE=config.json run_install 2>&1)" || absent_rc=$?
absent_calls="$(after_mark "$launchctl_log" "$ll_mark")"
if [ "$absent_rc" -ne 0 ]; then ok "the absent-job pre-activation failure exits non-zero"; else bad "the absent-job pre-activation failure exited 0"; fi
if printf '%s' "$absent_out" | grep -qF "no service was loaded at the start, so none was started"; then
  ok "the absent-job failure says no service was started"
else
  bad "the absent-job failure does not say no service was started"
  printf '%s\n' "$absent_out" | sed 's/^/        | /' >&2
fi
if [ "$(printf '%s\n' "$absent_calls" | wc -l | tr -d ' ')" = "1" ] &&
   [ "$(printf '%s\n' "$absent_calls")" = "print system/io.jiejie.tun-service" ]; then
  ok "an absent job is read once and never booted out"
else
  bad "an absent job produced bootout/bootstrap/kickstart calls"
  printf '%s\n' "$absent_calls" | sed 's/^/        | /' >&2
fi
if printf '%s' "$absent_calls" | grep -qE '^(bootout|bootstrap|kickstart) '; then
  bad "the absent-job rollback booted, loaded or started a job"
else
  ok "the absent-job rollback started nothing"
fi
expect_content "the absent-job rollback restored the previous core" "$installed/sing-box" "core-v10"
expect_content "the absent-job rollback restored the previous config" "$installed/config.json" "config-v4"
[ ! -f "$launchctl_log.state" ] && ok "the job stayed absent" || bad "a job was loaded although none was present at entry"
# A successful run against an absent job still installs and starts the NEW
# definition - that is activation, not a restart of the previous job.
ll_mark="$(launchctl_mark)"
expect_status "the upgrade with an absent job succeeds" 0 run_install
absent_ok_calls="$(after_mark "$launchctl_log" "$ll_mark")"
if printf '%s' "$absent_ok_calls" | grep -q '^bootout '; then
  bad "the successful absent-job upgrade booted a job out"
else
  ok "the successful absent-job upgrade did not boot a job out"
fi
if printf '%s' "$absent_ok_calls" | grep -qE '^bootstrap ' && printf '%s' "$absent_ok_calls" | grep -q '^kickstart '; then
  ok "the successful absent-job upgrade loaded and started the new definition"
else
  bad "the successful absent-job upgrade did not start the new definition"
fi
expect_content "the absent-job upgrade installed the new core" "$installed/sing-box" "core-v12"

# --- 13. a fresh install that fails must delete what it created --------------
#
# Codex round 7 reproduced this: with no previous plist, a kickstart failure and
# a plist that cannot be removed, the message said "the previous definition is
# already back" and told the operator to bootstrap a NEW definition whose core
# had just been deleted. Created paths are deleted on failure, the kept path is
# named with an executable rm, and no bootstrap is printed.

echo
echo "== 13. a fresh install failure names what it could not delete =="
printf 'core-f13' > "$core"
printf 'config-f13' > "$config"
job_absent
ll_mark="$(fresh_launchctl_mark)"
fresh_out=""
fresh_rc=0
fresh_out="$(JIEJIE_TEST_FAIL_KICKSTART_NEW=1 JIEJIE_TEST_FAIL_RM_PATH="$fresh_plist" run_fresh_install 2>&1)" || fresh_rc=$?
fresh_calls_slice="$(after_mark "$fresh_launchctl_log" "$ll_mark")"
if [ "$fresh_rc" -ne 0 ]; then ok "the fresh install failure exits non-zero"; else bad "the fresh install failure exited 0"; fi
if printf '%s' "$fresh_out" | grep -qF "this fresh install failed and could NOT remove"; then
  ok "the fresh install failure is reported as a fresh install"
else
  bad "the fresh install failure is reported as a previous installation"
  printf '%s\n' "$fresh_out" | sed 's/^/        | /' >&2
fi
if printf '%s' "$fresh_out" | grep -qF "$fresh_plist" &&
   printf '%s' "$fresh_out" | grep -qF "remove it with: sudo rm -f '$fresh_plist'"; then
  ok "the kept plist is named with an executable delete command"
else
  bad "the kept plist is not named with an executable delete command"
  printf '%s\n' "$fresh_out" | sed 's/^/        | /' >&2
fi
if printf '%s' "$fresh_out" | grep -qF "sudo launchctl bootstrap"; then
  bad "the fresh install failure printed a bootstrap command"
else
  ok "the fresh install failure prints no bootstrap command"
fi
if printf '%s' "$fresh_out" | grep -qF "these are NOT previous installation files"; then
  ok "the created plist is identified as this run's, not a previous definition"
else
  bad "the created plist is not distinguished from a previous definition"
fi
if printf '%s' "$fresh_out" | grep -qF "this run's created files that were removed:" &&
   printf '%s' "$fresh_out" | grep -qF "$fresh_installed/sing-box"; then
  ok "the removed core is listed explicitly"
else
  bad "the removed core is not listed"
  printf '%s\n' "$fresh_out" | sed 's/^/        | /' >&2
fi
[ ! -e "$fresh_installed/sing-box" ] && ok "the new core was removed" || bad "the new core was left behind"
[ ! -e "$fresh_installed/config.json" ] && ok "the new config was removed" || bad "the new config was left behind"
[ ! -e "$fresh_installed/jiejie-tun-service" ] && ok "the new supervisor was removed" || bad "the new supervisor was left behind"
[ ! -e "$fresh_installed/owner.json" ] && ok "the new owner record was removed" || bad "the new owner record was left behind"
[ -f "$fresh_plist" ] && ok "the unremovable plist is still there" || bad "the plist disappeared although rm was made to fail"
last_boot_line="$(printf '%s\n' "$fresh_calls_slice" | grep -n '^bootout ' | tail -1 | cut -d: -f1)" || true
after_boot="$(printf '%s\n' "$fresh_calls_slice" | tail -n "+$((last_boot_line + 1))")"
if printf '%s' "$fresh_calls_slice" | grep -qE '^bootstrap ' &&
   ! printf '%s' "$after_boot" | grep -qE '^(bootstrap|kickstart) '; then
  ok "the failed fresh install did not reload a job after stopping"
else
  bad "the failed fresh install reloaded a job after stopping"
  printf '%s\n' "$fresh_calls_slice" | sed 's/^/        | /' >&2
fi

# --- 14. a bootout failure at entry writes nothing at all --------------------
#
# The real state is taken BEFORE staging precisely so that a stop that cannot
# be performed or confirmed costs zero writes: no staging directory, no backup,
# no swap, no bootstrap.

echo
echo "== 14. a preflight bootout failure writes nothing =="
job_loaded
printf 'core-v14' > "$core"
printf 'config-v14' > "$config"
ll_mark="$(launchctl_mark)"
call_mark="$(calls_mark)"
early_out=""
early_rc=0
early_out="$(JIEJIE_TEST_FAIL_BOOTOUT_ALWAYS=1 run_install 2>&1)" || early_rc=$?
early_calls="$(after_mark "$launchctl_log" "$ll_mark")"
early_install_calls="$(after_mark "$calls" "$call_mark")"
if [ "$early_rc" -ne 0 ]; then ok "the preflight bootout failure exits non-zero"; else bad "the preflight bootout failure exited 0"; fi
if printf '%s' "$early_out" | grep -qF "could not stop system/io.jiejie.tun-service"; then
  ok "the preflight failure names the job it could not stop"
else
  bad "the preflight failure does not name the job it could not stop"
  printf '%s\n' "$early_out" | sed 's/^/        | /' >&2
fi
if printf '%s' "$early_out" | grep -qF "writing nothing"; then
  ok "the preflight failure says nothing was written"
else
  bad "the preflight failure does not say nothing was written"
fi
expect_clean_at "the preflight failure created no staging or backup directory" "$installed"
if printf '%s' "$early_install_calls" | grep -qE '^(install|mv) '; then
  bad "the preflight failure copied or replaced a file"
  printf '%s\n' "$early_install_calls" | sed 's/^/        | /' >&2
else
  ok "the preflight failure copied and replaced nothing"
fi
if printf '%s' "$early_calls" | grep -qE '^(bootstrap|kickstart) '; then
  bad "the preflight failure loaded or started a job"
else
  ok "the preflight failure loaded and started nothing"
fi
expect_content "the preflight failure left the active core alone" "$installed/sing-box" "core-v12"
[ -f "$launchctl_log.state" ] && ok "the still-loaded job was not reported as stopped" || bad "the still-loaded job state was discarded"

# --- 15. a print failure that is not "could not find" is UNKNOWN -------------
#
# `launchctl print` exiting non-zero is not proof the job is absent: it fails
# for permissions too. Only the documented "Could not find service" is absence;
# anything else must abort with zero writes rather than guess.

echo
echo "== 15. an undeterminable job state aborts with zero writes =="
job_loaded
printf 'core-v15' > "$core"
printf 'config-v15' > "$config"
ll_mark="$(launchctl_mark)"
call_mark="$(calls_mark)"
unknown_out=""
unknown_rc=0
unknown_out="$(JIEJIE_TEST_PRINT_UNKNOWN=1 run_install 2>&1)" || unknown_rc=$?
unknown_calls="$(after_mark "$launchctl_log" "$ll_mark")"
unknown_install_calls="$(after_mark "$calls" "$call_mark")"
if [ "$unknown_rc" -ne 0 ]; then ok "the undeterminable-state run exits non-zero"; else bad "the undeterminable-state run exited 0"; fi
if printf '%s' "$unknown_out" | grep -qF "cannot determine whether system/io.jiejie.tun-service is loaded"; then
  ok "the undeterminable state is named as such"
else
  bad "the undeterminable state is not named"
  printf '%s\n' "$unknown_out" | sed 's/^/        | /' >&2
fi
if [ "$(printf '%s\n' "$unknown_calls" | wc -l | tr -d ' ')" = "1" ] &&
   [ "$(printf '%s\n' "$unknown_calls")" = "print system/io.jiejie.tun-service" ]; then
  ok "the unknown state was read once and then abandoned"
else
  bad "the unknown state led to further launchctl calls"
  printf '%s\n' "$unknown_calls" | sed 's/^/        | /' >&2
fi
expect_clean_at "the unknown state created no staging or backup directory" "$installed"
if printf '%s' "$unknown_install_calls" | grep -qE '^(install|mv) '; then
  bad "the unknown state copied or replaced a file"
else
  ok "the unknown state copied and replaced nothing"
fi
expect_content "the unknown state left the active core alone" "$installed/sing-box" "core-v12"
[ -f "$launchctl_log.state" ] && ok "the unknown state left the job untouched" || bad "the unknown state discarded the job"

# --- 16. a state that cannot be determined during cleanup is not "absent" ----
#
# After the replacement job is booted out, if `print` fails for a reason other
# than "Could not find service", the stop is NOT verified: no file is restored,
# the printed block asks the operator to determine the state first, and it
# prints no bootstrap.

echo
echo "== 16. an undeterminable cleanup state is not treated as stopped =="
job_loaded
printf 'core-v16' > "$core"
printf 'config-v16' > "$config"
ll_mark="$(launchctl_mark)"
cleanup_unknown_out=""
cleanup_unknown_rc=0
cleanup_unknown_out="$(JIEJIE_TEST_FAIL_KICKSTART_NEW=1 JIEJIE_TEST_PRINT_UNKNOWN_AFTER_BOOTSTRAP=1 run_install 2>&1)" || cleanup_unknown_rc=$?
if [ "$cleanup_unknown_rc" -ne 0 ]; then ok "the undeterminable-cleanup failure exits non-zero"; else bad "the undeterminable-cleanup failure exited 0"; fi
if printf '%s' "$cleanup_unknown_out" | grep -qF "the job state could not be determined"; then
  ok "the cleanup distinguishes an undeterminable state"
else
  bad "the cleanup calls an undeterminable state stopped or loaded"
  printf '%s\n' "$cleanup_unknown_out" | sed 's/^/        | /' >&2
fi
if printf '%s' "$cleanup_unknown_out" | grep -qF "the job is still loaded"; then
  bad "the undeterminable state was reported as loaded"
else
  ok "the undeterminable state is not reported as loaded"
fi
if printf '%s' "$cleanup_unknown_out" | grep -qF "sudo launchctl print 'system/io.jiejie.tun-service'"; then
  ok "the printed block asks for the state to be determined first"
else
  bad "the printed block does not ask for the state to be determined"
fi
if printf '%s' "$cleanup_unknown_out" | grep -qF "sudo launchctl bootstrap"; then
  bad "the undeterminable state printed a bootstrap command"
else
  ok "the undeterminable state printed no bootstrap command"
fi
expect_content "the undeterminable state restored nothing" "$installed/sing-box" "core-v16"
kept_backups="$(find "$installed" -maxdepth 1 -name '.backup.*' -type d 2>/dev/null | wc -l | tr -d ' ')"
if [ "$kept_backups" -ge 1 ]; then
  ok "the undeterminable state kept the previous files"
else
  bad "the undeterminable state deleted the previous files"
fi
find "$installed" -maxdepth 1 -name '.backup.*' -type d -exec rm -rf {} + 2>/dev/null || true

# --- 17/18. a failed restart of the previous installation is reported --------
#
# Restarting is allowed only after every restore landed, but bootstrap and
# kickstart can still fail there. Both must be reported with the exact command,
# not swallowed.

echo
echo "== 17. a recovery bootstrap failure is reported =="
job_loaded
printf 'core-v17' > "$core"
printf 'config-v17' > "$config"
restore_boot_out=""
restore_boot_rc=0
restore_boot_out="$(JIEJIE_TEST_FAIL_KICKSTART_NEW=1 JIEJIE_TEST_FAIL_BOOTSTRAP_AT=2 run_install 2>&1)" || restore_boot_rc=$?
if [ "$restore_boot_rc" -ne 0 ]; then ok "the recovery bootstrap failure exits non-zero"; else bad "the recovery bootstrap failure exited 0"; fi
if printf '%s' "$restore_boot_out" | grep -qF "launchd did not load it" &&
   printf '%s' "$restore_boot_out" | grep -qF "run: sudo launchctl bootstrap system"; then
  ok "the recovery bootstrap failure is reported with the command"
else
  bad "the recovery bootstrap failure is not reported"
  printf '%s\n' "$restore_boot_out" | sed 's/^/        | /' >&2
fi
expect_content "the recovery bootstrap failure still restored the previous core" "$installed/sing-box" "core-v16"
[ ! -f "$launchctl_log.state" ] && ok "no job is loaded after the failed recovery bootstrap" || bad "a job was reported loaded after the failed bootstrap"

echo
echo "== 18. a recovery kickstart failure is reported =="
job_loaded
printf 'core-v18' > "$core"
printf 'config-v18' > "$config"
restore_kick_out=""
restore_kick_rc=0
restore_kick_out="$(JIEJIE_TEST_FAIL_KICKSTART_NEW=1 JIEJIE_TEST_FAIL_KICKSTART_AT=2 run_install 2>&1)" || restore_kick_rc=$?
if [ "$restore_kick_rc" -ne 0 ]; then ok "the recovery kickstart failure exits non-zero"; else bad "the recovery kickstart failure exited 0"; fi
if printf '%s' "$restore_kick_out" | grep -qF "launchd did not start it" &&
   printf '%s' "$restore_kick_out" | grep -qF "run: sudo launchctl kickstart -k"; then
  ok "the recovery kickstart failure is reported with the command"
else
  bad "the recovery kickstart failure is not reported"
  printf '%s\n' "$restore_kick_out" | sed 's/^/        | /' >&2
fi
expect_content "the recovery kickstart failure still restored the previous core" "$installed/sing-box" "core-v16"
[ -f "$launchctl_log.state" ] && ok "the recovered job is loaded" || bad "the recovered job is not loaded"

# --- 19/20. a fresh activation failure must not name a removed definition -----
#
# Codex round 8 measured this: with an empty installation, a bootstrap failure
# printed "retry with: sudo launchctl bootstrap <plist>" at the point of failure,
# and cleanup then deleted that plist and the core. The same happened for a
# kickstart failure. A command may be printed only once the final job and file
# state is known; a fresh install that fails activation has nothing left to
# start, so it must be given no command at all.

echo
echo "== 19. a fresh install whose bootstrap fails names no removed definition =="
reset_fresh
printf 'core-f19' > "$core"
printf 'config-f19' > "$config"
fresh_boot_out=""
fresh_boot_rc=0
fresh_boot_out="$(JIEJIE_TEST_FAIL_BOOTSTRAP_AT=1 run_fresh_install 2>&1)" || fresh_boot_rc=$?
if [ "$fresh_boot_rc" -ne 0 ]; then ok "the fresh bootstrap failure exits non-zero"; else bad "the fresh bootstrap failure exited 0"; fi
expect_contains "the fresh bootstrap failure names the refused definition" "$fresh_boot_out" "launchd refused the new definition"
expect_contains "the fresh bootstrap failure states the final state" "$fresh_boot_out" "every file this run created was removed and no service was left loaded"
expect_absent "the fresh bootstrap failure prints no launchctl command" "$fresh_boot_out" "sudo launchctl"
expect_absent "the fresh bootstrap failure prints no retry command" "$fresh_boot_out" "retry with:"
expect_absent "the fresh bootstrap failure does not name the deleted definition" "$fresh_boot_out" "$fresh_plist"
[ ! -e "$fresh_plist" ] && ok "the failed bootstrap left no definition behind" || bad "the failed bootstrap left its definition behind"
[ ! -e "$fresh_installed/sing-box" ] && ok "the failed bootstrap left no core behind" || bad "the failed bootstrap left its core behind"
expect_clean_at "the failed bootstrap left no staging or backup directory" "$fresh_installed"

echo
echo "== 20. a fresh install whose kickstart fails names no removed job =="
reset_fresh
printf 'core-f20' > "$core"
printf 'config-f20' > "$config"
fresh_kick_out=""
fresh_kick_rc=0
fresh_kick_out="$(JIEJIE_TEST_FAIL_KICKSTART_NEW=1 run_fresh_install 2>&1)" || fresh_kick_rc=$?
if [ "$fresh_kick_rc" -ne 0 ]; then ok "the fresh kickstart failure exits non-zero"; else bad "the fresh kickstart failure exited 0"; fi
expect_contains "the fresh kickstart failure names the refused start" "$fresh_kick_out" "launchd could not start the new definition"
expect_contains "the fresh kickstart failure states the final state" "$fresh_kick_out" "every file this run created was removed and no service was left loaded"
expect_absent "the fresh kickstart failure prints no launchctl command" "$fresh_kick_out" "sudo launchctl"
expect_absent "the fresh kickstart failure prints no retry command" "$fresh_kick_out" "retry with:"
expect_absent "the fresh kickstart failure does not name the deleted definition" "$fresh_kick_out" "$fresh_plist"
[ ! -e "$fresh_plist" ] && ok "the failed kickstart left no definition behind" || bad "the failed kickstart left its definition behind"
[ ! -e "$fresh_installed/sing-box" ] && ok "the failed kickstart left no core behind" || bad "the failed kickstart left its core behind"
expect_clean_at "the failed kickstart left no staging or backup directory" "$fresh_installed"

# --- 21/22. a fresh install whose job cannot be stopped tells the truth ------
#
# Codex round 8 measured this: with an empty installation and an unconfirmed stop,
# the recovery block said "restore the previous files" and printed a copy from an
# EMPTY backup directory, and never said to delete the files this run had created.
# Executing it left the failed fresh install exactly where it was. The block is now
# per path and behind the confirmed-absent gate: a path with a previous file is
# restored, a path this run created is deleted, and a fresh install is never told
# to copy old files, to bootstrap, or to restart a service that does not exist.

echo
echo "== 21. a fresh install with an unconfirmed stop offers deletes, not copies =="
reset_fresh
printf 'core-f21' > "$core"
printf 'config-f21' > "$config"
fresh_stuck_out=""
fresh_stuck_rc=0
fresh_stuck_out="$(JIEJIE_TEST_FAIL_KICKSTART_NEW=1 JIEJIE_TEST_FAIL_BOOTOUT=1 run_fresh_install 2>&1)" || fresh_stuck_rc=$?
if [ "$fresh_stuck_rc" -ne 0 ]; then ok "the fresh unconfirmed stop exits non-zero"; else bad "the fresh unconfirmed stop exited 0"; fi
expect_contains "the fresh unconfirmed stop is reported" "$fresh_stuck_out" "could not stop system/"
expect_contains "the still-loaded job is reported as loaded" "$fresh_stuck_out" "the job is still loaded"
expect_contains "the delete of the created core is printed" "$fresh_stuck_out" "sudo rm -f '$fresh_installed/sing-box'"
expect_contains "the delete of the created definition is printed" "$fresh_stuck_out" "sudo rm -f '$fresh_plist'"
expect_contains "the created files are identified as this run's" "$fresh_stuck_out" "there are no previous files to restore"
expect_absent "no previous-file restore is suggested" "$fresh_stuck_out" "restore the previous files"
expect_absent "no copy from the empty backup is suggested" "$fresh_stuck_out" "cp -a"
expect_absent "no copy of a previous definition is suggested" "$fresh_stuck_out" "cp -p"
expect_absent "the empty backup is not offered as holding previous files" "$fresh_stuck_out" "previous files are kept in:"
expect_absent "no re-run is suggested while the job may still be loaded" "$fresh_stuck_out" "re-run this installer"
expect_absent "no bootstrap command is printed" "$fresh_stuck_out" "sudo launchctl bootstrap"
expect_absent "no kickstart command is printed" "$fresh_stuck_out" "sudo launchctl kickstart"
stop_line="$(line_of "$fresh_stuck_out" "launchctl bootout")" || true
gate_line="$(line_of "$fresh_stuck_out" "only after the job is confirmed absent")" || true
delete_line="$(line_of "$fresh_stuck_out" "sudo rm -f '$fresh_installed/sing-box'")" || true
if [ -n "$stop_line" ] && [ -n "$gate_line" ] && [ -n "$delete_line" ] &&
   [ "$stop_line" -lt "$gate_line" ] && [ "$gate_line" -lt "$delete_line" ]; then
  ok "the delete is gated behind stopping and confirming the job is gone"
else
  bad "the delete is not gated behind the confirmed stop (stop=$stop_line gate=$gate_line delete=$delete_line)"
fi
expect_content "nothing was deleted while the job could not be stopped" "$fresh_installed/sing-box" "core-f21"
[ -e "$fresh_plist" ] && ok "the definition was left in place while the job could not be stopped" || bad "the definition was deleted while the job could not be stopped"

echo
echo "== 22. a fresh install with an undeterminable cleanup state offers deletes =="
reset_fresh
printf 'core-f22' > "$core"
printf 'config-f22' > "$config"
fresh_unknown_out=""
fresh_unknown_rc=0
fresh_unknown_out="$(JIEJIE_TEST_FAIL_KICKSTART_NEW=1 JIEJIE_TEST_PRINT_UNKNOWN_AFTER_BOOTSTRAP=1 run_fresh_install 2>&1)" || fresh_unknown_rc=$?
if [ "$fresh_unknown_rc" -ne 0 ]; then ok "the fresh undeterminable-state failure exits non-zero"; else bad "the fresh undeterminable-state failure exited 0"; fi
expect_contains "the undeterminable state is named" "$fresh_unknown_out" "the job state could not be determined"
expect_absent "the undeterminable state is not reported as loaded" "$fresh_unknown_out" "the job is still loaded"
expect_contains "the state must be determined with print first" "$fresh_unknown_out" "sudo launchctl print 'system/io.jiejie.tun-service'"
expect_contains "the delete of the created core is printed" "$fresh_unknown_out" "sudo rm -f '$fresh_installed/sing-box'"
expect_contains "the delete of the created definition is printed" "$fresh_unknown_out" "sudo rm -f '$fresh_plist'"
expect_contains "the created files are identified as this run's" "$fresh_unknown_out" "there are no previous files to restore"
expect_absent "no previous-file restore is suggested" "$fresh_unknown_out" "restore the previous files"
expect_absent "no copy from the empty backup is suggested" "$fresh_unknown_out" "cp -a"
expect_absent "no copy of a previous definition is suggested" "$fresh_unknown_out" "cp -p"
expect_absent "the empty backup is not offered as holding previous files" "$fresh_unknown_out" "previous files are kept in:"
expect_absent "no re-run is suggested while the state is unknown" "$fresh_unknown_out" "re-run this installer"
expect_absent "no bootstrap command is printed" "$fresh_unknown_out" "sudo launchctl bootstrap"
expect_absent "no kickstart command is printed" "$fresh_unknown_out" "sudo launchctl kickstart"
print_line="$(line_of "$fresh_unknown_out" "sudo launchctl print")" || true
gate_line="$(line_of "$fresh_unknown_out" "only after the job is confirmed absent")" || true
delete_line="$(line_of "$fresh_unknown_out" "sudo rm -f '$fresh_installed/sing-box'")" || true
if [ -n "$print_line" ] && [ -n "$gate_line" ] && [ -n "$delete_line" ] &&
   [ "$print_line" -lt "$gate_line" ] && [ "$gate_line" -lt "$delete_line" ]; then
  ok "the delete is gated behind determining the job is gone"
else
  bad "the delete is not gated behind the state check (print=$print_line gate=$gate_line delete=$delete_line)"
fi
expect_content "nothing was deleted while the job state was undeterminable" "$fresh_installed/sing-box" "core-f22"
[ -e "$fresh_plist" ] && ok "the definition was left in place while the state was undeterminable" || bad "the definition was deleted while the state was undeterminable"

echo
echo "test-macos-service-install: $pass passed, $fail failed"
[ "$fail" -eq 0 ] || exit 1
