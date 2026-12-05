#!/usr/bin/env bash
# Installs the certificate-free native-TUN service for the Jiejie macOS client.
#
# WHAT THIS DOES, AND WHY IT NEEDS THE ADMINISTRATOR
#
#   It is the one-time "administrator explicitly names the owner" action. It:
#     1. creates /Library/Application Support/JiejieBox (root:wheel, 0755 - the GUI
#        must be able to stat the record, not read it),
#     2. copies the product core and the supervisor there, ad-hoc signs them (arm64
#        macOS refuses to execute unsigned binaries), mode 0755,
#     3. writes the owner record naming the invoking login user, root-only,
#     4. installs and starts a launchd system daemon for the supervisor.
#
#   Nothing here needs an Apple Developer certificate. The signature is ad-hoc and
#   exists because the kernel requires *a* signature, not because anything trusts
#   the signer. Authority comes from root + the owner record + the socket's owner.
#
#   The Core runs as root because it creates an utun interface and installs routes;
#   the GUI stays an ordinary user process. The supervisor NEVER accepts a command
#   from a process whose uid is not the recorded one.
#
# USAGE
#   sudo ./scripts/macos/install-tun-service.sh \
#       --binary dist/sing-box-darwin-arm64 \
#       --supervisor dist/jiejie-tun-service-darwin-arm64 \
#       --config /path/to/tun-config.json
#
#   The configuration must be a native-TUN configuration (`"type": "tun"` inbound,
#   no Network Extension). It is copied root-only; it is not read by the GUI.
set -euo pipefail

usage() {
  cat >&2 <<'EOF'
usage: sudo install-tun-service.sh --binary <sing-box> --supervisor <jiejie-tun-service> --config <config.json> [--user <login>]

  --binary      product core to supervise (arm64 sing-box)
  --supervisor  jiejie-tun-service binary
  --config      native TUN configuration for the core
  --user        login user allowed to control the service (default: $SUDO_USER)
EOF
  exit 2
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
done

OWNER_UID="$(id -u "$OWNER_USER")"
OWNER_GID="$(id -g "$OWNER_USER")"

INSTALL_DIR="/Library/Application Support/JiejieBox"
LABEL="io.jiejie.tun-service"
PLIST="/Library/LaunchDaemons/${LABEL}.plist"

echo "== installing for $OWNER_USER ($OWNER_UID:$OWNER_GID) =="
install -d -o root -g wheel -m 0755 "$INSTALL_DIR"
# Keep the directory traversable by the owner but not writable by anyone but root:
# a writable directory would let the owner replace the socket name.
chmod 0755 "$INSTALL_DIR"

install -o root -g wheel -m 0755 "$BINARY" "$INSTALL_DIR/sing-box"
install -o root -g wheel -m 0755 "$SUPERVISOR" "$INSTALL_DIR/jiejie-tun-service"
install -o root -g wheel -m 0600 "$CONFIG" "$INSTALL_DIR/config.json"

# arm64 macOS refuses to exec a completely unsigned binary. Ad-hoc is enough for
# the kernel; no gatekeeper policy, certificate or notarization is involved.
for target in "$INSTALL_DIR/sing-box" "$INSTALL_DIR/jiejie-tun-service"; do
  if command -v codesign >/dev/null 2>&1; then
    codesign --force --sign - --timestamp=none "$target" >/dev/null
    codesign --verify --strict "$target"
  fi
done

# The owner record. `install-owner` refuses to run as non-root, refuses to
# overwrite unless told to, and writes 0600 atomically.
"$INSTALL_DIR/jiejie-tun-service" install-owner \
  --owner-record "$INSTALL_DIR/owner.json" \
  --uid "$OWNER_UID" --gid "$OWNER_GID" --user "$OWNER_USER"
chown root:wheel "$INSTALL_DIR/owner.json"
chmod 0600 "$INSTALL_DIR/owner.json"

cat > "$PLIST" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key><string>${LABEL}</string>
  <key>ProgramArguments</key>
  <array>
    <string>${INSTALL_DIR}/jiejie-tun-service</string>
    <string>run</string>
    <string>-socket</string><string>${INSTALL_DIR}/command.sock</string>
    <string>-owner-record</string><string>${INSTALL_DIR}/owner.json</string>
    <string>-config</string><string>${INSTALL_DIR}/config.json</string>
    <string>-binary</string><string>${INSTALL_DIR}/sing-box</string>
  </array>
  <key>RunAtLoad</key><true/>
  <key>KeepAlive</key><true/>
  <key>ProcessType</key><string>Interactive</string>
  <key>StandardErrorPath</key><string>/var/log/jiejie-tun-service.log</string>
</dict>
</plist>
EOF
chown root:wheel "$PLIST"
chmod 0644 "$PLIST"

# Replace a previous daemon if there is one; bootstrap the new definition.
launchctl bootout "system/${LABEL}" >/dev/null 2>&1 || true
launchctl bootstrap system "$PLIST"
launchctl kickstart -k "system/${LABEL}"
sleep 1
launchctl print "system/${LABEL}" | sed -n '1,12p'

echo
echo "installed. Control socket: $INSTALL_DIR/command.sock"
echo "A native-TUN Release build uses this backend by default. Other builds need"
echo "the JiejieNativeTunService Info.plist key (or -JiejieNativeTun) to select it."
echo "Uninstall: sudo ./scripts/macos/uninstall-tun-service.sh"
