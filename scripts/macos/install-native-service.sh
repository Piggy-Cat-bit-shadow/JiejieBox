#!/usr/bin/env bash
# Installs the native-TUN service from the DMG's Service/ payload.
#
# Usage:
#   sudo ./install-native-service.sh --config <config.json> [--user <login>]
#   ./install-native-service.sh --print-paths
#
# The DMG ships this script next to the two binaries it installs:
#
#   Service/
#       jiejie-tun-service
#       sing-box
#       install-native-service.sh   <- this file
#       install-tun-service.sh      <- the root-owned launchd install
#       uninstall-tun-service.sh
#       verify-tun-service.sh
#       config.example.json
#
# `--print-paths` exists so the packaging check can prove that the package
# resolves ITS OWN binaries rather than whatever happens to be in the developer
# checkout. It performs no privileged action.
set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
binary="$here/sing-box"
supervisor="$here/jiejie-tun-service"
low_level="$here/install-tun-service.sh"
config=""
owner_user="${SUDO_USER:-}"
print_paths=0

usage() {
  cat >&2 <<'EOF'
usage: sudo install-native-service.sh --config <config.json> [--user <login>]
       install-native-service.sh --print-paths

  --config       native-TUN configuration (type "tun" inbound, no Network Extension)
  --user         login user allowed to control the service (default: $SUDO_USER)
  --print-paths  print the resolved package paths and exit; no root required
EOF
  exit 2
}

while [ "$#" -gt 0 ]; do
  case "$1" in
    --config) config="${2:-}"; shift 2 ;;
    --user) owner_user="${2:-}"; shift 2 ;;
    --print-paths) print_paths=1; shift ;;
    -h|--help) usage ;;
    *) echo "unknown argument: $1" >&2; usage ;;
  esac
done

if [ "$print_paths" -eq 1 ]; then
  echo "package_dir=$here"
  echo "binary=$binary"
  echo "supervisor=$supervisor"
  echo "installer=$low_level"
  for path in "$binary" "$supervisor" "$low_level"; do
    [ -f "$path" ] || { echo "error: package entry is missing: $path" >&2; exit 1; }
    [ -x "$path" ] || { echo "error: package entry is not executable: $path" >&2; exit 1; }
  done
  exit 0
fi

if [ "$(id -u)" -ne 0 ]; then
  echo "error: run this with sudo; the owner record and the launchd daemon are administrator objects" >&2
  exit 1
fi
if [ -z "$config" ]; then
  usage
fi
if [ ! -f "$config" ]; then
  echo "error: --config is not a file: $config" >&2
  exit 1
fi
if [ -z "$owner_user" ] || [ "$owner_user" = "root" ]; then
  echo "error: pass --user <login> or run through sudo as the login user; a root-controlled service must not be owned by root" >&2
  exit 1
fi
if [ ! -f "$binary" ] || [ ! -f "$supervisor" ] || [ ! -f "$low_level" ]; then
  echo "error: this package is incomplete; expected sing-box, jiejie-tun-service and install-tun-service.sh beside $0" >&2
  exit 1
fi

exec "$low_level" \
  --binary "$binary" \
  --supervisor "$supervisor" \
  --config "$config" \
  --user "$owner_user"
