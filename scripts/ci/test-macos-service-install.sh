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
# launchctl, sleep, stat, mv). The cases are the upgrade lifecycle, in order:
#
#   1. fresh install
#   2. same-owner install (upgrade) - must succeed, keep the anchor, restart
#   3. copy failure while staging - the old install must be untouched, retry works
#   4. swap failure mid-activation - the old files must be restored, retry works
#   5. different owner - must refuse before writing anything
#   6. active directory not root-owned - must refuse before writing anything
#
# Case 3's injected failure is in the staging copy; case 4's is the first swap,
# which is the harder property: files have already been replaced and must be
# rolled back.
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
# Records every call and MODELS the loaded state, because the installer now has
# to confirm that a bootout actually removed the job before it mutates payload
# files. State lives in $JIEJIE_TEST_LAUNCHCTL.state ("loaded" / absent).
#   JIEJIE_TEST_FAIL_BOOTOUT=1     bootout fails and the job stays loaded
#   JIEJIE_TEST_FAIL_KICKSTART_NEW one-shot kickstart failure of the NEW job
printf '%s\n' "$*" >> "$JIEJIE_TEST_LAUNCHCTL"
state="$JIEJIE_TEST_LAUNCHCTL.state"
case "${1:-}" in
  bootstrap)
    printf 'loaded' > "$state"
    exit 0
    ;;
  bootout)
    if [ "${JIEJIE_TEST_FAIL_BOOTOUT:-}" = 1 ]; then
      echo "launchctl: simulated bootout failure" >&2
      exit 1
    fi
    rm -f "$state"
    exit 0
    ;;
  print)
    [ -f "$state" ] && exit 0
    echo "launchctl: no such service" >&2
    exit 1
    ;;
  kickstart)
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
exec "$JIEJIE_TEST_REAL_MV" "$@"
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
  # Each run gets its own one-shot kickstart fault: the sentinel is what makes the
  # injected failure fire exactly once, and it must not leak into the next case (a
  # leaked sentinel makes a following case succeed unexpectedly).
  rm -f "$launchctl_log.kickstart-failed" 2>/dev/null || true
  PATH="$bin:$PATH" \
  JIEJIE_INSTALL_DIR="$installed" \
  JIEJIE_PLIST="$plist" \
  JIEJIE_TEST_CALLS="$calls" \
  JIEJIE_TEST_LAUNCHCTL="$launchctl_log" \
  JIEJIE_TEST_REAL_MV="$real_mv" \
  JIEJIE_TEST_REAL_CP="$real_cp" \
  JIEJIE_TEST_FAIL_INSTALL="${JIEJIE_TEST_FAIL_INSTALL:-}" \
  JIEJIE_TEST_FAIL_ACTIVATE="${JIEJIE_TEST_FAIL_ACTIVATE:-}" \
  JIEJIE_TEST_STAT_BAD_PATH="${JIEJIE_TEST_STAT_BAD_PATH:-}" \
  JIEJIE_TEST_FAIL_RESTORE="${JIEJIE_TEST_FAIL_RESTORE:-}" \
  JIEJIE_TEST_FAIL_KICKSTART_NEW="${JIEJIE_TEST_FAIL_KICKSTART_NEW:-}" \
  JIEJIE_TEST_FAIL_BOOTOUT="${JIEJIE_TEST_FAIL_BOOTOUT:-}" \
  bash "$subject" \
    --binary "$core" --supervisor "$supervisor" --config "$config" --user audit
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
expect_launchctl_calls "the upgrade restarted the daemon" 8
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
expect_launchctl_calls "the failed copy did not restart the daemon" 8
expect_clean "the failed copy removed its staging directory"
expect_status "a retry after the failed copy succeeds" 0 run_install
expect_content "the retry installed the new core" "$installed/sing-box" "core-v3"
expect_content "the retry installed the new config" "$installed/config.json" "config-v3"
expect_launchctl_calls "the retry restarted the daemon" 12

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
expect_launchctl_calls "the failed swap did not restart the daemon" 12
expect_clean "the failed swap removed its staging and backup directories"
expect_status "a retry after the failed swap succeeds" 0 run_install
expect_content "the retry installed the new core after the rollback" "$installed/sing-box" "core-v4"
expect_content "the retry installed the new config after the rollback" "$installed/config.json" "config-v4"
expect_launchctl_calls "the retry after the rollback restarted the daemon" 16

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
expect_launchctl_calls "the refused run did not restart the daemon" 16
expect_clean "the refused run wrote nothing"

# Restore the owner the service was installed for; the upgrade must now work.
printf '{\n  "uid": 501,\n  "gid": 20,\n  "user_name": "audit",\n  "version": 1\n}\n' > "$installed/owner.json"
expect_status "the install succeeds again once the owner record matches" 0 run_install
expect_content "the recovered upgrade installed the new core" "$installed/sing-box" "core-v5"
expect_launchctl_calls "the recovered upgrade restarted the daemon" 20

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
expect_launchctl_calls "the refused run did not restart the daemon" 20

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
  if printf '%s' "$rollback_out" | grep -qF "recover with:"; then
    ok "the failure names the recovery command"
  else
    bad "the failure does not name a recovery command"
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
if printf '%s' "$post_core_out" | grep -qF "sudo launchctl bootout 'system/"; then
  ok "the recovery instructions handle the job's loaded state"
else
  bad "the recovery instructions do not handle the job's loaded state"
fi
# Order matters: stopping first is the whole point. Assert bootout appears before
# the payload copy in the printed block.
order_line="$(printf '%s\n' "$post_core_out" | grep -n "recover with:" | head -1 | cut -d: -f1)"
boot_line="$(printf '%s\n' "$post_core_out" | grep -n "launchctl bootout" | head -1 | cut -d: -f1)"
copy_line="$(printf '%s\n' "$post_core_out" | grep -n "cp -a '" | head -1 | cut -d: -f1)"
if [ -n "$boot_line" ] && [ -n "$copy_line" ] && [ "$boot_line" -lt "$copy_line" ]; then
  ok "the recovery instructions stop the job before copying anything"
else
  bad "the recovery instructions copy before stopping (boot=$boot_line copy=$copy_line recover=$order_line)"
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
# Recovery order in this path too: stop first, then copy.
boot_line="$(printf '%s\n' "$stuck_out" | grep -n "launchctl bootout" | head -1 | cut -d: -f1)"
copy_line="$(printf '%s\n' "$stuck_out" | grep -n "cp -a '" | head -1 | cut -d: -f1)"
if [ -n "$boot_line" ] && [ -n "$copy_line" ] && [ "$boot_line" -lt "$copy_line" ]; then
  ok "the manual rollback stops the job before copying"
else
  bad "the manual rollback copies before stopping (boot=$boot_line copy=$copy_line)"
fi
find "$installed" -maxdepth 1 -name '.backup.*' -type d -exec rm -rf {} + 2>/dev/null || true
rm -f "$launchctl_log.state"

echo
echo "test-macos-service-install: $pass passed, $fail failed"
[ "$fail" -eq 0 ] || exit 1
