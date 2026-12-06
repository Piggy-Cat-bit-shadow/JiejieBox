#!/usr/bin/env bash
# Installs the certificate-free native-TUN service for the Jiejie macOS client.
#
# WHAT THIS DOES, AND WHY IT NEEDS THE ADMINISTRATOR
#
#   It is the one-time "administrator explicitly names the owner" action. It:
#     1. validates the request and the existing installation BEFORE writing,
#     2. stages the product core, the supervisor, the configuration, the owner
#        record and the launchd definition together,
#     3. swaps the staged files into place as one upgrade, rolling the previous
#        files back if any step after the first swap fails,
#     4. restarts the launchd daemon against the new definition.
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
#   hardlinked backup. The previous launchd daemon is restarted if it was stopped.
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
launchd_stopped=0
swapping=0
core_swapped=0
supervisor_swapped=0
config_swapped=0
owner_swapped=0
plist_swapped=0

# restore_path puts one active path back to what it was before the swap: the
# backup if there was an old file, nothing if the file is new in this install.
#
# A restore that FAILS is not something to swallow: the caller keeps the backup
# and says where it is. Deleting the backup after a failed restore is how an
# upgrade that went wrong also destroys the material needed to put it right.
rollback_failed=0
restore_path() { # active path, backup path
  if [ ! -e "$2" ]; then
    if ! rm -f "$1"; then
      rollback_failed=1
      echo "error: ROLLBACK FAILED removing $1, which this install created" >&2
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

cleanup() {
  local status=$?
  set +e
  local stop_verified=0
  if [ "$swapping" -eq 1 ]; then
    # A rollback must not mutate payload files while a job is running against
    # them, and it must not (re)start anything until the payload is whole. So:
    # first take the replacement job down (whether or not we got as far as
    # bootstrapping it - an already-loaded job is exactly the state that broke
    # the first recovery attempt), then restore files, then start the old job
    # only if every restore actually landed.
    if [ "$launchd_stopped" -eq 1 ]; then
      launchctl bootout "system/${LABEL}" >/dev/null 2>&1 || true
      # A failed bootout is not a stopped job. Confirm the absence before
      # touching the payload: if the job is still loaded, restoring files would
      # rewrite the files it is running from AND we would report a "down"
      # service that is in fact still up.
      if ! launchctl print "system/${LABEL}" >/dev/null 2>&1; then
        stop_verified=1
      fi
      if [ "$stop_verified" -eq 0 ]; then
        echo "error: could not stop system/${LABEL}; the running job was left on the" >&2
        echo "       NEW payload and no file was restored over it." >&2
        echo "       the installation is at the NEW version and coherent; the" >&2
        echo "       previous files are kept in: $backup" >&2
        [ -e "$plist_backup" ] && echo "       the previous launchd definition is kept in: $plist_backup" >&2
        echo "       to roll back by hand: stop it first, then restore:" >&2
        echo "         sudo launchctl bootout 'system/${LABEL}'" >&2
        echo "         sudo cp -a '$backup/.' '$INSTALL_DIR'/" >&2
        [ -e "$plist_backup" ] && echo "         sudo cp -p '$plist_backup' '$PLIST'" >&2
        echo "         sudo launchctl bootstrap system '$PLIST'" >&2
        [ -n "$staging" ] && rm -rf "$staging"
        exit "$status"
      fi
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
        if ! launchctl bootstrap system "$PLIST" >/dev/null 2>&1; then
          echo "error: the previous installation was restored but launchd did not restart it;" >&2
          echo "       run: sudo launchctl bootstrap system '$PLIST'" >&2
        else
          launchctl kickstart -k "system/${LABEL}" >/dev/null 2>&1 || true
        fi
      fi
      echo "error: the upgrade did not complete; the previous installation was restored" >&2
    fi
  fi
  # The backup is the ONLY way to finish a failed rollback by hand, so it
  # survives exactly when the rollback did not: a clean run or a complete
  # restore removes it, a partial one keeps it and names it.
  if [ "$rollback_failed" -eq 1 ]; then
    kept_plist=0
    if [ "$plist_swapped" -eq 1 ] && [ -e "$plist_backup" ]; then kept_plist=1; fi
    echo "error: the previous installation could NOT be fully restored." >&2
    if [ "$launchd_stopped" -eq 1 ] && [ "$stop_verified" -eq 1 ]; then
      echo "       the service is DOWN: it was stopped and was not restarted, because" >&2
      echo "       starting it against a half-restored payload is worse than leaving it off." >&2
    else
      echo "       this run never stopped the service (the failure happened before" >&2
      echo "       launchd was touched), so whatever was loaded is still loaded." >&2
    fi
    echo "       files kept in: $backup" >&2
    if [ "$kept_plist" -eq 1 ]; then
      echo "       previous launchd definition kept in: $plist_backup" >&2
    else
      echo "       the previous launchd definition is already back at: $PLIST" >&2
    fi
    # Stop before copying: copying under a running job is exactly the mistake
    # this whole block exists to prevent. Copy, then start.
    echo "       recover with:" >&2
    echo "         sudo launchctl bootout 'system/${LABEL}' 2>/dev/null || true" >&2
    echo "         sudo cp -a '$backup/.' '$INSTALL_DIR'/" >&2
    if [ "$kept_plist" -eq 1 ]; then
      echo "         sudo cp -p '$plist_backup' '$PLIST'" >&2
    fi
    echo "         sudo launchctl bootstrap system '$PLIST'" >&2
    echo "       then re-run this installer if you want the new version." >&2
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

# --- 4. Restart launchd. On failure the restored files are put back. --------

launchd_stopped=1
launchctl bootout "system/${LABEL}" >/dev/null 2>&1 || true
launchctl bootstrap system "$PLIST" || die "launchd refused the new definition"
launchctl kickstart -k "system/${LABEL}" || die "launchd could not start the new definition"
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
