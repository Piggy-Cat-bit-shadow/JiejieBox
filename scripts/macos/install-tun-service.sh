#!/usr/bin/env bash
# Installs the certificate-free native-TUN service for the Jiejie macOS client.
#
# WHAT THIS DOES, AND WHY IT NEEDS THE ADMINISTRATOR
#
#   It is the one-time "administrator explicitly names the owner" action. It:
#     1. validates the request and the existing installation BEFORE writing,
#     2. takes the PRE-EXISTING launchd job's real state and stops it, confirming
#        the stop, before staging anything; an unreadable or unconfirmed state
#        aborts with zero writes,
#     3. stages the product core, the supervisor, the configuration, the owner
#        record and the launchd definition together,
#     4. swaps the staged files into place as one upgrade, rolling the previous
#        files back if any step after the first swap fails,
#     5. starts the launchd daemon against the new definition.
#
#   Nothing here needs an Apple Developer certificate. The signature is ad-hoc and
#   exists because the kernel requires *a* signature, not because anything trusts
#   the signer. Authority comes from root + the owner record + the socket's owner.
#
#   The Core runs as root because it creates an utun interface and installs routes;
#   the GUI stays an ordinary user process. The supervisor NEVER accepts a command
#   from a process whose uid is not the recorded one.
#
# SAME-OWNER UPGRADE
#
#   Running this again with the same owner is an upgrade: the existing owner record
#   is the trust anchor and is left untouched, and the new core/supervisor/config
#   replace the old ones after every input has been verified. A run naming a
#   DIFFERENT owner is refused before anything is written; changing the owner is an
#   explicit uninstall + install, never a side effect of an upgrade.
#
#   A failed upgrade leaves the previous installation usable: files staged but not
#   yet swapped are discarded, and files already swapped are restored from a
#   hardlinked backup. The previous launchd job was stopped before the first swap,
#   so it is restarted after every affected path was restored - and only then. A
#   failed fresh install deletes the files it created and names any path it could
#   not delete; it never asks the operator to bootstrap this run's own definition.
#   Neither does a launchd refusal: the retry command is printed only after cleanup
#   has stopped the job and settled every file. If the replacement job cannot be
#   confirmed gone, nothing is touched and the printed recovery says, path by path,
#   what has a previous file to restore and what this run created and must delete -
#   a fresh install has no previous files, so it is never told to copy any.
#
# USAGE
#   sudo ./scripts/macos/install-tun-service.sh \
#       --binary dist/sing-box-darwin-arm64 \
#       --supervisor dist/jiejie-tun-service-darwin-arm64 \
#       --config /path/to/tun-config.json
#
#   The configuration must be a native-TUN configuration (`"type": "tun"` inbound,
#   no Network Extension). It is copied root-only; it is not read by the GUI.
#
# TEST INJECTION
#
#   JIEJIE_INSTALL_DIR and JIEJIE_PLIST override the two absolute target paths so
#   `scripts/ci/test-macos-service-install.sh` can run the real script against a
#   fixture. sudo does not forward these variables; production always uses the
#   defaults below, which are the paths the GUI and the packaging checks expect.
set -euo pipefail

usage() {
  cat >&2 <<'EOF'
usage: sudo install-tun-service.sh --binary <sing-box> --supervisor <jiejie-tun-service> --config <config.json> [--user <login>]

  --binary      product core to supervise (arm64 sing-box)
  --supervisor  jiejie-tun-service binary
  --config      native TUN configuration for the core
  --user        login user allowed to control the service (default: $SUDO_USER)

Re-running with the same owner is an upgrade. A different owner is refused
before anything is written.
EOF
  exit 2
}

die() {
  echo "error: $*" >&2
  exit 1
}

BINARY=""
SUPERVISOR=""
CONFIG=""
OWNER_USER="${SUDO_USER:-}"

while [ "$#" -gt 0 ]; do
  case "$1" in
    --binary) BINARY="${2:-}"; shift 2 ;;
    --supervisor) SUPERVISOR="${2:-}"; shift 2 ;;
    --config) CONFIG="${2:-}"; shift 2 ;;
    --user) OWNER_USER="${2:-}"; shift 2 ;;
    -h|--help) usage ;;
    *) echo "unknown argument: $1" >&2; usage ;;
  esac
done

LABEL="io.jiejie.tun-service"
INSTALL_DIR="${JIEJIE_INSTALL_DIR:-/Library/Application Support/JiejieBox}"
PLIST="${JIEJIE_PLIST:-/Library/LaunchDaemons/${LABEL}.plist}"
OWNER_RECORD="$INSTALL_DIR/owner.json"
CONFIG_TARGET="$INSTALL_DIR/config.json"
CORE_TARGET="$INSTALL_DIR/sing-box"
SUPERVISOR_TARGET="$INSTALL_DIR/jiejie-tun-service"

# Staging and backup paths are created only after every preflight check passed.
staging=""
backup=""
plist_backup=""
created_install_dir=0
# launchd_stopped is 1 ONLY when a pre-existing job was booted out and its
# absence confirmed before the first swap. It is not a "we touched launchd"
# flag: it answers "was there a previous job that cleanup must put back?".
launchd_stopped=0
# Set immediately before the replacement job is bootstrapped. From then on a
# loaded job may exist even if the bootstrap call itself failed.
job_activation_attempted=0
# Why launchd refused the replacement definition, if it did. The retry command is
# deliberately NOT printed where the failure is detected: cleanup has to stop the
# job and settle every file first, because for a fresh install the definition such
# a command would name is deleted before the run is over.
activation_failure=""
swapping=0
core_swapped=0
supervisor_swapped=0
config_swapped=0
owner_swapped=0
plist_swapped=0
# Paths this run created (no previous file) and removed, and paths it created
# but could not remove. They are reported separately from the kept backups:
# a created path must be DELETED on failure, never "restored" and never
# bootstrapped as if it were the previous definition.
created_removed_list=""
created_kept_list=""

# restore_path puts one active path back to what it was before the swap: the
# backup if there was an old file, nothing if the file is new in this install.
#
# A restore that FAILS is not something to swallow: the caller keeps the backup
# and says where it is. Deleting the backup after a failed restore is how an
# upgrade that went wrong also destroys the material needed to put it right.
rollback_failed=0
restore_path() { # active path, backup path
  if [ ! -e "$2" ]; then
    # No backup: this path is NEW in this install, so a rollback deletes it.
    if [ ! -e "$1" ]; then
      return
    fi
    if rm -f "$1"; then
      created_removed_list="${created_removed_list}${1}"$'\n'
    else
      rollback_failed=1
      created_kept_list="${created_kept_list}${1}"$'\n'
      echo "error: ROLLBACK FAILED removing $1, which this install created" >&2
      echo "       it is still at: $1" >&2
    fi
    return
  fi
  # The core, config, supervisor and owner record are backed up with a
  # same-directory HARDLINK (see the backup loop below), so the backup and the
  # active name can still be the same inode. A rename in that case fails with
  # "are the same file" and would turn a recoverable swap failure into a
  # destroyed installation; here the active name already points at the old
  # inode, so dropping the backup name is the whole restore.
  if [ "$1" -ef "$2" ]; then
    if ! rm -f "$2"; then
      rollback_failed=1
      echo "error: ROLLBACK FAILED dropping the backup name $2" >&2
    fi
    return
  fi
  # Copy the bytes back rather than renaming, so this works for a copied backup
  # (the launchd plist) and for a hardlinked one that has diverged, and verify
  # what landed before the only copy of the old file is removed.
  if ! cp -p "$2" "$1" || ! cmp -s "$1" "$2"; then
    rollback_failed=1
    echo "error: ROLLBACK FAILED restoring $1 from $2" >&2
    return
  fi
  if ! rm -f "$2"; then
    rollback_failed=1
    echo "error: ROLLBACK FAILED removing the activated backup $2" >&2
  fi
}

# launchd_job_state answers the only question a rollback may not guess about:
# is the job loaded right now? `launchctl print` failing is NOT proof of absence -
# it fails for permissions and transport reasons too - so only its documented
# "Could not find service" error is `absent`; every other failure is `unknown`.
launchd_job_state() {
  local out
  if out="$(launchctl print "system/${LABEL}" 2>&1)"; then
    printf 'loaded\n'
    return 0
  fi
  case "$out" in
    *"Could not find service"*|*"could not find service"*)
      printf 'absent\n' ;;
    *)
      printf 'unknown\n' ;;
  esac
}

restart_previous_job() {
  if ! launchctl bootstrap system "$PLIST"; then
    echo "error: the previous installation was restored, but launchd did not load it;" >&2
    echo "       run: sudo launchctl bootstrap system '$PLIST'" >&2
    return 1
  fi
  if ! launchctl kickstart -k "system/${LABEL}"; then
    echo "error: the previous installation was restored and loaded, but launchd did not start it;" >&2
    echo "       run: sudo launchctl kickstart -k 'system/${LABEL}'" >&2
    return 1
  fi
  return 0
}

cleanup() {
  local status=$?
  set +e
  local stop_verified=1
  local state_after_stop=""
  if [ "$swapping" -eq 1 ]; then
    # A rollback must not mutate payload files while a job is running against
    # them. The previous job was already stopped (and its absence confirmed)
    # before the first swap; here the only job that can be loaded is the
    # replacement this run bootstrapped. Take it down and CONFIRM the state
    # before deciding whether any file may be touched.
    if [ "$job_activation_attempted" -eq 1 ]; then
      launchctl bootout "system/${LABEL}" >/dev/null 2>&1 || true
      state_after_stop="$(launchd_job_state)"
      if [ "$state_after_stop" != "absent" ]; then
        stop_verified=0
      fi
    fi
    if [ "$stop_verified" -eq 0 ]; then
      # No copy, delete or bootstrap is printed as runnable here: each one is
      # gated behind confirming the job is gone, because copying over a job
      # that is still loaded (or in a state we could not determine) is how the
      # payload and the report both become false.
      #
      # The recovery block is PER PATH and describes the real state: a path with
      # a previous file is restored, a path this run created is deleted. A fresh
      # install has no previous files at all, so it must never be handed a copy
      # from the backup directory - that directory is empty, the copy would leave
      # the failed install exactly where it was, and no service is left to start.
      local any_backup=0 created_paths="" name active swapped
      for name in sing-box jiejie-tun-service config.json owner.json; do
        case "$name" in
          sing-box) active="$CORE_TARGET"; swapped="$core_swapped" ;;
          jiejie-tun-service) active="$SUPERVISOR_TARGET"; swapped="$supervisor_swapped" ;;
          config.json) active="$CONFIG_TARGET"; swapped="$config_swapped" ;;
          owner.json) active="$OWNER_RECORD"; swapped="$owner_swapped" ;;
        esac
        if [ "$swapped" -ne 1 ]; then
          continue
        fi
        if [ -e "$backup/$name" ]; then
          any_backup=1
        elif [ -e "$active" ]; then
          created_paths="${created_paths}${active}"$'\n'
        fi
      done
      if [ "$plist_swapped" -eq 1 ]; then
        if [ -e "$plist_backup" ]; then
          any_backup=1
        elif [ -e "$PLIST" ]; then
          created_paths="${created_paths}${PLIST}"$'\n'
        fi
      fi
      echo "error: could not stop system/${LABEL} or confirm that it is gone." >&2
      echo "       the running job was left on the NEW payload and no file was restored over it." >&2
      if [ "$any_backup" -eq 1 ]; then
        echo "       the installation is at the NEW version and coherent; the previous files are kept in: $backup" >&2
        [ -e "$plist_backup" ] && echo "       the previous launchd definition is kept in: $plist_backup" >&2
      else
        echo "       the installation is at the NEW version and coherent; every file in it was created by this run, so there are no previous files." >&2
      fi
      echo "       nothing may be copied, deleted or bootstrapped until the job is confirmed gone." >&2
      if [ "$state_after_stop" = "loaded" ]; then
        echo "       the job is still loaded. stop it, then confirm it is gone:" >&2
        echo "         sudo launchctl bootout 'system/${LABEL}'" >&2
        echo "         sudo launchctl print 'system/${LABEL}'   # continue only when this reports \"Could not find service\"" >&2
      else
        echo "       the job state could not be determined. check it first:" >&2
        echo "         sudo launchctl print 'system/${LABEL}'   # loaded -> stop it; \"Could not find service\" -> continue" >&2
        echo "         sudo launchctl bootout 'system/${LABEL}' # only if the print above says the job is loaded" >&2
        echo "         sudo launchctl print 'system/${LABEL}'   # continue only when this reports \"Could not find service\"" >&2
      fi
      if [ "$any_backup" -eq 1 ]; then
        echo "       only after the job is confirmed absent, restore the previous files:" >&2
        if [ -n "$(find "$backup" -type f 2>/dev/null | head -1)" ]; then
          echo "         sudo cp -a '$backup/.' '$INSTALL_DIR'/" >&2
        fi
        if [ "$plist_swapped" -eq 1 ] && [ -e "$plist_backup" ]; then
          echo "         sudo cp -p '$plist_backup' '$PLIST'" >&2
        fi
        if [ -n "$created_paths" ]; then
          echo "       then delete every path this run created (it has no previous file):" >&2
          while IFS= read -r active; do
            [ -n "$active" ] || continue
            echo "         sudo rm -f '$active'" >&2
          done <<< "$created_paths"
        fi
        echo "       do not bootstrap anything until every copy and delete above has succeeded and been verified;" >&2
        echo "       then re-run this installer." >&2
      else
        echo "       only after the job is confirmed absent, delete the files this run created." >&2
        echo "       there are no previous files to restore, so nothing may be copied back:" >&2
        while IFS= read -r active; do
          [ -n "$active" ] || continue
          echo "         sudo rm -f '$active'" >&2
        done <<< "$created_paths"
        echo "         sudo rmdir '$backup'   # this run's empty backup directory" >&2
        if [ "$created_install_dir" -eq 1 ]; then
          echo "         sudo rmdir '$INSTALL_DIR'   # only if nothing else remains" >&2
        fi
        echo "       do not bootstrap anything until every delete above has succeeded and been verified;" >&2
        echo "       after those deletes nothing this run created remains; there is no previous service to start." >&2
      fi
      [ -n "$staging" ] && rm -rf "$staging"
      exit "$status"
    fi
    # Reverse activation order: the launchd definition first, then the files it
    # points at.
    if [ "$plist_swapped" -eq 1 ]; then restore_path "$PLIST" "$plist_backup"; fi
    if [ "$owner_swapped" -eq 1 ]; then restore_path "$OWNER_RECORD" "$backup/owner.json"; fi
    if [ "$config_swapped" -eq 1 ]; then restore_path "$CONFIG_TARGET" "$backup/config.json"; fi
    if [ "$supervisor_swapped" -eq 1 ]; then restore_path "$SUPERVISOR_TARGET" "$backup/jiejie-tun-service"; fi
    if [ "$core_swapped" -eq 1 ]; then restore_path "$CORE_TARGET" "$backup/sing-box"; fi
    if [ "$rollback_failed" -eq 0 ]; then
      if [ "$launchd_stopped" -eq 1 ]; then
        # Restart only after EVERY affected path was restored; restart_previous_job
        # reports a bootstrap or kickstart failure instead of swallowing it. A
        # previous job can only be loaded from a definition that still exists: if
        # this run created the plist and the rollback removed it, there is nothing
        # to bootstrap and no command may be offered for it.
        if [ -e "$PLIST" ]; then
          if restart_previous_job; then
            echo "error: the upgrade did not complete; the previous installation was restored" >&2
          fi
        else
          echo "error: the install did not complete; this run created the launchd definition and removed it, so there is no previous job to load" >&2
        fi
      elif [ "$record_present" -eq 0 ]; then
        # The final state is known here: every path this run created has just
        # been removed and the job is confirmed absent. Only now may the reason
        # be reported, and it carries no runnable command, because the plist and
        # the payload such a command would address no longer exist.
        if [ -n "$activation_failure" ]; then
          echo "error: $activation_failure; the install did not complete" >&2
        else
          echo "error: the install did not complete" >&2
        fi
        echo "       every file this run created was removed and no service was left loaded" >&2
      else
        echo "error: the upgrade did not complete; the previous installation was restored (no service was loaded at the start, so none was started)" >&2
      fi
    fi
  fi
  # A failure before the first swap (staging, signing, owner record) left the
  # previous job stopped during preflight; put it back, because the active files
  # were never touched.
  if [ "$status" -ne 0 ] && [ "$swapping" -eq 0 ] && [ "$launchd_stopped" -eq 1 ]; then
    if restart_previous_job; then
      echo "error: the install did not complete; the previous installation was restarted" >&2
    fi
  fi
  # The backup is the ONLY way to finish a failed rollback by hand, so it
  # survives exactly when the rollback did not: a clean run or a complete
  # restore removes it, a partial one keeps it and names it.
  if [ "$rollback_failed" -eq 1 ]; then
    kept_plist=0
    if [ "$plist_swapped" -eq 1 ] && [ -e "$plist_backup" ]; then kept_plist=1; fi
    plist_created_kept=0
    if [ "$plist_swapped" -eq 1 ] && [ ! -e "$plist_backup" ] && [ -e "$PLIST" ]; then plist_created_kept=1; fi
    if [ "$record_present" -eq 0 ]; then
      echo "error: this fresh install failed and could NOT remove every file it created." >&2
    else
      echo "error: the previous installation could NOT be fully restored." >&2
    fi
    if [ "$job_activation_attempted" -eq 1 ]; then
      echo "       the service is DOWN: the replacement job was stopped and confirmed gone, and" >&2
      echo "       it was not started, because starting it against a half-restored payload is" >&2
      echo "       worse than leaving it off." >&2
    elif [ "$launchd_stopped" -eq 1 ]; then
      echo "       the service is DOWN: the previous job was stopped before the swap and was" >&2
      echo "       not restarted, because starting it against a half-restored payload is" >&2
      echo "       worse than leaving it off." >&2
    else
      echo "       no job was loaded by this run and none was started." >&2
    fi
    [ -n "$backup" ] && echo "       files kept in: $backup" >&2
    if [ "$kept_plist" -eq 1 ]; then
      echo "       previous launchd definition kept in: $plist_backup" >&2
    fi
    if [ -n "$created_removed_list" ]; then
      echo "       this run's created files that were removed:" >&2
      while IFS= read -r removed_path; do
        [ -n "$removed_path" ] || continue
        echo "         $removed_path" >&2
      done <<< "$created_removed_list"
    fi
    if [ -n "$created_kept_list" ]; then
      echo "       this run created these paths and could NOT remove them:" >&2
      while IFS= read -r created_path; do
        [ -n "$created_path" ] || continue
        echo "         $created_path" >&2
        echo "         remove it with: sudo rm -f '$created_path'" >&2
      done <<< "$created_kept_list"
      echo "       these are NOT previous installation files; do not bootstrap them." >&2
    fi
    if [ "$kept_plist" -eq 1 ] || [ -n "$backup" ]; then
      echo "       the job is confirmed gone; finish the rollback in this order:" >&2
      if [ -n "$backup" ] && [ -n "$(find "$backup" -type f 2>/dev/null | head -1)" ]; then
        echo "         sudo cp -a '$backup/.' '$INSTALL_DIR'/" >&2
      fi
      if [ "$kept_plist" -eq 1 ]; then
        echo "         sudo cp -p '$plist_backup' '$PLIST'" >&2
      fi
      if [ "$plist_created_kept" -eq 1 ]; then
        echo "         sudo rm -f '$PLIST'" >&2
      fi
      echo "       do not bootstrap any job until every copy and delete above has succeeded" >&2
      echo "       and been verified; then re-run this installer, which re-checks before starting." >&2
    fi
  else
    [ -n "$backup" ] && rm -rf "$backup"
    [ -n "$plist_backup" ] && rm -f "$plist_backup"
  fi
  [ -n "$staging" ] && rm -rf "$staging"
  if [ "$created_install_dir" -eq 1 ] && [ "$rollback_failed" -eq 0 ]; then
    rmdir "$INSTALL_DIR" 2>/dev/null || true
  fi
  exit "$status"
}
trap cleanup EXIT

# --- 1. Preflight: no writes until every check below has passed. -------------

if [ "$(id -u)" -ne 0 ]; then
  echo "error: run this with sudo; the owner record and the launchd daemon are administrator objects" >&2
  exit 1
fi
if [ -z "$BINARY" ] || [ -z "$SUPERVISOR" ] || [ -z "$CONFIG" ]; then
  usage
fi
if [ -z "$OWNER_USER" ] || [ "$OWNER_USER" = "root" ]; then
  echo "error: pass --user <login>; a root-controlled service must not be owned by root" >&2
  exit 1
fi
for file in "$BINARY" "$SUPERVISOR" "$CONFIG"; do
  if [ ! -f "$file" ]; then
    echo "error: not a file: $file" >&2
    exit 1
  fi
  if [ ! -r "$file" ]; then
    echo "error: not readable: $file" >&2
    exit 1
  fi
  if [ ! -s "$file" ]; then
    echo "error: staged input is empty: $file" >&2
    exit 1
  fi
done

OWNER_UID="$(id -u "$OWNER_USER")"
OWNER_GID="$(id -g "$OWNER_USER")"
case "$OWNER_UID" in ''|*[!0-9]*) die "cannot resolve a numeric uid for $OWNER_USER" ;; esac
case "$OWNER_GID" in ''|*[!0-9]*) die "cannot resolve a numeric gid for $OWNER_USER" ;; esac

# stat is the only way to prove that the directory and the files the next run
# will replace are still administrator-owned. Fail closed if it is unavailable.
path_owner_mode() {
  if [ "$(uname -s)" = "Darwin" ]; then
    stat -f '%u:%g:%Lp' "$1"
  else
    stat -c '%u:%g:%a' "$1"
  fi
}

require_root_owned() { # path, description
  local info uid mode
  info="$(path_owner_mode "$1")" || die "cannot stat $2 $1; refusing to touch an unverified installation"
  uid="${info%%:*}"
  mode="${info##*:}"
  if [ "$uid" != "0" ]; then
    die "$2 $1 is owned by uid $uid, not root; refusing to replace an installation another user controls"
  fi
  case "$mode" in
    ''|*[!0-7]*) die "$2 $1 has an unreadable mode '$mode'" ;;
  esac
  if [ $((0$mode & 022)) -ne 0 ]; then
    die "$2 $1 has mode $mode; group/other must not be able to write it"
  fi
}

if [ -L "$INSTALL_DIR" ]; then
  die "$INSTALL_DIR is a symlink; refusing to install through it"
fi
if [ -e "$INSTALL_DIR" ] && [ ! -d "$INSTALL_DIR" ]; then
  die "$INSTALL_DIR exists and is not a directory"
fi
install_parent="$(dirname "$INSTALL_DIR")"
[ -d "$install_parent" ] || die "the parent directory of $INSTALL_DIR does not exist: $install_parent"
if [ -d "$INSTALL_DIR" ]; then
  require_root_owned "$INSTALL_DIR" "install directory"
fi
for target in "$CORE_TARGET" "$SUPERVISOR_TARGET" "$CONFIG_TARGET" "$OWNER_RECORD"; do
  if [ -L "$target" ]; then
    die "$target is a symlink; refusing to replace it"
  fi
  if [ -e "$target" ] && [ ! -f "$target" ]; then
    die "$target exists and is not a regular file"
  fi
  if [ -f "$target" ]; then
    require_root_owned "$target" "installed file"
  fi
done
if [ -L "$PLIST" ]; then
  die "$PLIST is a symlink; refusing to replace it"
fi
if [ -e "$PLIST" ] && [ ! -f "$PLIST" ]; then
  die "$PLIST exists and is not a regular file"
fi
if [ -f "$PLIST" ]; then
  require_root_owned "$PLIST" "launchd definition"
fi
[ -d "$(dirname "$PLIST")" ] || die "the launchd directory does not exist: $(dirname "$PLIST")"

# The owner record is the upgrade decision. Same owner: upgrade in place and keep
# the anchor byte-for-byte. Different or unreadable: refuse BEFORE any write.
record_present=0
if [ -f "$OWNER_RECORD" ]; then
  record_uid="$(sed -n 's/^[[:space:]]*"uid"[[:space:]]*:[[:space:]]*\([0-9][0-9]*\).*/\1/p' "$OWNER_RECORD")"
  record_gid="$(sed -n 's/^[[:space:]]*"gid"[[:space:]]*:[[:space:]]*\([0-9][0-9]*\).*/\1/p' "$OWNER_RECORD")"
  if [ -z "$record_uid" ] || [ -z "$record_gid" ]; then
    die "$OWNER_RECORD exists but is not a readable owner record; refusing to overwrite it"
  fi
  if [ "$record_uid" != "$OWNER_UID" ] || [ "$record_gid" != "$OWNER_GID" ]; then
    die "refusing to change the service owner: $OWNER_RECORD names uid=$record_uid gid=$record_gid, this run names uid=$OWNER_UID gid=$OWNER_GID; uninstall first if that is intended"
  fi
  record_present=1
fi

# Disk space for the staged payload, the backup of the current files, and slack.
input_bytes=$(( $(wc -c < "$BINARY") + $(wc -c < "$SUPERVISOR") + $(wc -c < "$CONFIG") ))
existing_bytes=0
for file in "$CORE_TARGET" "$SUPERVISOR_TARGET" "$CONFIG_TARGET" "$OWNER_RECORD" "$PLIST"; do
  if [ -f "$file" ]; then
    existing_bytes=$((existing_bytes + $(wc -c < "$file")))
  fi
done
required_kb=$(( (input_bytes + existing_bytes + 1023) / 1024 + 8192 ))
space_dir="$install_parent"
[ -d "$INSTALL_DIR" ] && space_dir="$INSTALL_DIR"
available_kb="$(df -Pk "$space_dir" 2>/dev/null | awk 'NR > 1 { value = $4 } END { print value }')"
case "$available_kb" in
  ''|*[!0-9]*) die "cannot determine free space for $space_dir; refusing to start an upgrade" ;;
esac
if [ "$available_kb" -lt "$required_kb" ]; then
  die "not enough free space in $space_dir: ${available_kb} KiB available, ${required_kb} KiB needed"
fi

# --- 1b. The job's REAL state, before this run writes anything. --------------
#
# The job must not be left running on a half-swapped payload: a swap can fail
# after the core has been replaced, and an old job booted from the old plist
# keeps executing the new core from the same path. So the previous job is
# stopped HERE, before staging, and its absence is CONFIRMED. If the state
# cannot be determined, or the stop cannot be confirmed, this run writes
# nothing at all: the payload and whatever the old job is running stay exactly
# as they were.
entered_job_state="$(launchd_job_state)"
case "$entered_job_state" in
  loaded)
    if ! launchctl bootout "system/${LABEL}" >/dev/null 2>&1; then
      if [ "$(launchd_job_state)" != "absent" ]; then
        die "could not stop system/${LABEL}; refusing to touch the installation and writing nothing (check: sudo launchctl print 'system/${LABEL}')"
      fi
    fi
    if [ "$(launchd_job_state)" != "absent" ]; then
      die "could not confirm that system/${LABEL} is gone after bootout; refusing to touch the installation and writing nothing (check: sudo launchctl print 'system/${LABEL}')"
    fi
    launchd_stopped=1
    ;;
  absent)
    launchd_stopped=0
    ;;
  *)
    die "cannot determine whether system/${LABEL} is loaded; refusing to touch the installation and writing nothing (check: sudo launchctl print 'system/${LABEL}')"
    ;;
esac

# --- 2. Stage: every write lands in a private directory first. ---------------

if [ ! -d "$INSTALL_DIR" ]; then
  install -d -o root -g wheel -m 0755 "$INSTALL_DIR" || die "cannot create $INSTALL_DIR"
  created_install_dir=1
fi
chmod 0755 "$INSTALL_DIR"
staging="$INSTALL_DIR/.install.$$"
backup="$INSTALL_DIR/.backup.$$"
plist_backup="$(dirname "$PLIST")/.${LABEL}.plist.backup.$$"
install -d -o root -g wheel -m 0700 "$staging" || die "cannot create the staging directory $staging"
install -d -o root -g wheel -m 0700 "$backup" || die "cannot create the backup directory $backup"

install -o root -g wheel -m 0755 "$BINARY" "$staging/sing-box" || die "cannot stage the core"
install -o root -g wheel -m 0755 "$SUPERVISOR" "$staging/jiejie-tun-service" || die "cannot stage the supervisor"
install -o root -g wheel -m 0600 "$CONFIG" "$staging/config.json" || die "cannot stage the configuration"

# Staged input integrity: the copy must be byte-identical to the input, so a
# truncated or short read is caught before it can replace a working core.
cmp -s "$BINARY" "$staging/sing-box" || die "the staged core does not match $BINARY"
cmp -s "$SUPERVISOR" "$staging/jiejie-tun-service" || die "the staged supervisor does not match $SUPERVISOR"
cmp -s "$CONFIG" "$staging/config.json" || die "the staged configuration does not match $CONFIG"

# arm64 macOS refuses to exec a completely unsigned binary. Ad-hoc is enough for
# the kernel; no gatekeeper policy, certificate or notarization is involved. Sign
# the staged copies, so a signing failure cannot have touched the active files.
if command -v codesign >/dev/null 2>&1; then
  for target in "$staging/sing-box" "$staging/jiejie-tun-service"; do
    codesign --force --sign - --timestamp=none "$target" >/dev/null || die "ad-hoc signing failed: $target"
    codesign --verify --strict "$target" || die "ad-hoc signature verification failed: $target"
  done
fi

# The owner record. On a fresh install, `install-owner` writes it into the staging
# directory; an upgrade keeps the existing anchor untouched. It refuses to run as
# non-root and writes 0600 atomically.
if [ "$record_present" -eq 0 ]; then
  "$staging/jiejie-tun-service" install-owner \
    --owner-record "$staging/owner.json" \
    --uid "$OWNER_UID" --gid "$OWNER_GID" --user "$OWNER_USER" \
    || die "writing the owner record failed"
  chown root:wheel "$staging/owner.json" || die "cannot own the staged owner record"
  chmod 0600 "$staging/owner.json" || die "cannot restrict the staged owner record"
fi

cat > "$staging/plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key><string>${LABEL}</string>
  <key>ProgramArguments</key>
  <array>
    <string>${SUPERVISOR_TARGET}</string>
    <string>run</string>
    <string>-socket</string><string>${INSTALL_DIR}/command.sock</string>
    <string>-owner-record</string><string>${OWNER_RECORD}</string>
    <string>-config</string><string>${CONFIG_TARGET}</string>
    <string>-binary</string><string>${CORE_TARGET}</string>
  </array>
  <key>RunAtLoad</key><true/>
  <key>KeepAlive</key><true/>
  <key>ProcessType</key><string>Interactive</string>
  <key>StandardErrorPath</key><string>/var/log/jiejie-tun-service.log</string>
</dict>
</plist>
EOF
chown root:wheel "$staging/plist" || die "cannot own the staged launchd definition"
chmod 0644 "$staging/plist" || die "cannot set the staged launchd definition mode"

# --- 3. Back up the active files, then swap. --------------------------------

for name in sing-box jiejie-tun-service config.json owner.json; do
  if [ -f "$INSTALL_DIR/$name" ]; then
    # Same-directory hardlink: the old inode stays alive while the active name is
    # replaced, so a rollback is a rename, not a second copy.
    if ! ln -f "$INSTALL_DIR/$name" "$backup/$name" 2>/dev/null; then
      cp -p "$INSTALL_DIR/$name" "$backup/$name" || die "cannot back up $INSTALL_DIR/$name"
    fi
  fi
done
if [ -f "$PLIST" ]; then
  cp -p "$PLIST" "$plist_backup" || die "cannot back up $PLIST"
fi

swapping=1
core_swapped=1
mv -f "$staging/sing-box" "$CORE_TARGET" || die "cannot replace $CORE_TARGET"
supervisor_swapped=1
mv -f "$staging/jiejie-tun-service" "$SUPERVISOR_TARGET" || die "cannot replace $SUPERVISOR_TARGET"
config_swapped=1
mv -f "$staging/config.json" "$CONFIG_TARGET" || die "cannot replace $CONFIG_TARGET"
if [ "$record_present" -eq 0 ]; then
  owner_swapped=1
  mv -f "$staging/owner.json" "$OWNER_RECORD" || die "cannot replace $OWNER_RECORD"
fi
plist_swapped=1
mv -f "$staging/plist" "$PLIST" || die "cannot replace $PLIST"

# --- 4. Start launchd against the new definition. ---------------------------
#
# The pre-existing job (if any) is already stopped and confirmed gone, so a
# failure from here on has at most the NEW job loaded. job_activation_attempted
# tells cleanup that it must take that job down, and launchd_stopped tells it
# whether there is a previous job to restart after the files are restored.
#
# A launchd refusal is recorded, not reported with a retry command: cleanup has
# not yet stopped the job or settled the payload, and on a fresh install it
# removes the definition and the core this failure just created. The command is
# printed only after cleanup knows the final state (and, for a fresh install,
# there is nothing left to start and no command is printed at all).
job_activation_attempted=1
if ! launchctl bootstrap system "$PLIST"; then
  activation_failure="launchd refused the new definition"
  exit 1
fi
if ! launchctl kickstart -k "system/${LABEL}"; then
  activation_failure="launchd could not start the new definition"
  exit 1
fi
sleep 1
# Diagnostics only: a failure to print the unit must not roll back an install
# whose bootstrap and kickstart already succeeded.
launchctl print "system/${LABEL}" 2>/dev/null | sed -n '1,12p' || true

swapping=0

echo
echo "installed. Control socket: $INSTALL_DIR/command.sock"
echo "A native-TUN Release build uses this backend by default. Other builds need"
echo "the JiejieNativeTunService Info.plist key (or -JiejieNativeTun) to select it."
echo "Uninstall: sudo ./scripts/macos/uninstall-tun-service.sh"
