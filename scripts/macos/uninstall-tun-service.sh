#!/usr/bin/env bash
# Removes the native-TUN service installed by install-tun-service.sh.
#
# It stops the daemon, removes the launchd definition, and deletes the install
# directory - which contains the owner record, the configuration and the binaries.
# The tunnel is stopped by the supervisor's SIGTERM handler, which kills the core's
# process group, so the utun interface and its routes are released before the files
# disappear.
#
# It does NOT touch the GUI, its preferences, or any Network Extension profile: the
# two product forms share no identifier, no App Group and no data directory.
set -euo pipefail

if [ "$(id -u)" -ne 0 ]; then
  echo "error: run this with sudo" >&2
  exit 1
fi

INSTALL_DIR="/Library/Application Support/JiejieBox"
LABEL="io.jiejie.tun-service"
PLIST="/Library/LaunchDaemons/${LABEL}.plist"

echo "== stopping ${LABEL} =="
launchctl bootout "system/${LABEL}" >/dev/null 2>&1 || true
# Give the supervisor's SIGTERM handler a moment to stop the core and close the
# utun; KeepAlive is gone with the bootout, so it will not come back.
sleep 1

rm -f "$PLIST"
if [ -d "$INSTALL_DIR" ]; then
  rm -rf "$INSTALL_DIR"
fi

echo "removed. Check that no utun from the core remains:"
ifconfig -l | tr ' ' '\n' | grep '^utun' || echo "  (no utun interfaces)"
