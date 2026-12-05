#!/bin/bash
# A-line macOS channel probe.
#
# Records what the self-hosted Mac runner can and cannot do as a non-root,
# non-interactive process: identity and admin group, passwordless sudo, the launchd
# session, Xcode/Swift, whether a non-root process may open an utun control socket,
# whether SMAppService.daemon accepts an ad-hoc signed bundle with a LaunchDaemons
# plist, and whether `osascript ... with administrator privileges` can complete
# without a password sheet.
#
# This script is EVIDENCE, not a gate. It always exits 0: a probe that turns red
# because the host lacks a capability would only teach us to stop probing. The
# product gates in this workflow stay hard gates.
#
# It prints one `PROBE key=value` line per answer and keeps the raw output above it,
# so a log alone is enough to re-derive the table in the A report.

set -u
# This script is EVIDENCE, never a gate: turn off the -e the workflow's bash
# starts with, so one unexpected non-zero command cannot skip the product steps
# behind it. Every probe is expected to end with exit 0.
set +e

say() { printf '%s\n' "$*"; }
probe() { printf 'PROBE %s=%s\n' "$1" "${2-}"; }

# macOS ships no `timeout(1)`. A password sheet is exactly what could hang this
# probe forever, so run the interactive candidates under our own alarm.
run_with_timeout() {
    local seconds="$1"
    shift
    "$@" &
    local pid=$!
    (
        sleep "$seconds"
        kill -9 "$pid" 2>/dev/null
    ) &
    local watcher=$!
    wait "$pid"
    local rc=$?
    kill "$watcher" 2>/dev/null
    wait "$watcher" 2>/dev/null
    return "$rc"
}

say "== host =="
sw_vers || true
uname -a || true
sysctl -n hw.model 2>/dev/null || true
sysctl -n machdep.cpu.brand_string 2>/dev/null || true

say "== identity =="
id || true
say "groups: $(id -Gn)"
CONSOLE_USER="$(stat -f '%Su' /dev/console 2>/dev/null || echo unknown)"
probe console_user "$CONSOLE_USER"
probe runner_user "$(id -un)"
probe runner_uid "$(id -u)"
if id -Gn | tr ' ' '\n' | grep -qx admin; then probe in_admin_group yes; else probe in_admin_group no; fi
say "logged-in users:"; who || true

say "== sudo =="
if sudo -n true 2>/dev/null; then
    probe sudo_nopasswd yes
    say "sudo -n works"
    sudo -n id -u 2>/dev/null && probe sudo_uid "$(sudo -n id -u 2>/dev/null)" || true
else
    probe sudo_nopasswd no
    say "sudo -n failed: $?"
fi

say "== launchd session =="
probe launchd_manager "$(launchctl managername 2>/dev/null || echo none)"
if launchctl print "gui/$(id -u)" >/dev/null 2>&1; then probe gui_domain yes; else probe gui_domain no; fi
if launchctl print "system" >/dev/null 2>&1; then probe system_domain yes; else probe system_domain no; fi

say "== toolchain =="
probe xcode "$(xcodebuild -version 2>/dev/null | tr '\n' ' ' || echo none)"
probe swiftc "$(swiftc --version 2>/dev/null | head -1 || echo none)"
probe cc "$(cc --version 2>/dev/null | head -1 || echo none)"

say "== file ownership boundary =="
for d in /Library /Library/LaunchDaemons /Library/Application\ Support; do
    if [ -w "$d" ]; then probe "writable_$(echo "$d" | tr ' /' '__')" yes; else probe "writable_$(echo "$d" | tr ' /' '__')" no; fi
    ls -ld "$d" 2>/dev/null || true
done

say "== utun control socket as this user =="
UTUN_SRC="/tmp/utunprobe.$$.c"
cat > "$UTUN_SRC" <<'EOF'
#include <stdio.h>
#include <errno.h>
#include <string.h>
#include <sys/socket.h>
#include <sys/ioctl.h>
#include <unistd.h>
#include <sys/sys_domain.h>
#include <sys/kern_control.h>
#include <net/if_utun.h>

int main(void) {
    int fd = socket(PF_SYSTEM, SOCK_DGRAM, SYSPROTO_CONTROL);
    if (fd < 0) { printf("socket(PF_SYSTEM) errno=%d (%s)\n", errno, strerror(errno)); return 0; }
    struct ctl_info info;
    memset(&info, 0, sizeof(info));
    strncpy(info.ctl_name, UTUN_CONTROL_NAME, sizeof(info.ctl_name) - 1);
    if (ioctl(fd, CTLIOCGINFO, &info) < 0) {
        printf("CTLIOCGINFO errno=%d (%s)\n", errno, strerror(errno));
        close(fd);
        return 0;
    }
    struct sockaddr_ctl addr;
    memset(&addr, 0, sizeof(addr));
    addr.sc_id = info.ctl_id;
    addr.sc_len = sizeof(addr);
    addr.sc_family = AF_SYSTEM;
    addr.ss_sysaddr = AF_SYS_CONTROL;
    addr.sc_unit = 0;
    int rc = connect(fd, (struct sockaddr *)&addr, sizeof(addr));
    if (rc < 0) printf("connect(utun) errno=%d (%s)\n", errno, strerror(errno));
    else printf("connect(utun) ok\n");
    close(fd);
    return 0;
}
EOF
if cc -o /tmp/utunprobe "$UTUN_SRC" 2>/tmp/utunprobe.build.log; then
    UTUN_OUT="$(/tmp/utunprobe 2>&1 || true)"
    say "$UTUN_OUT"
    case "$UTUN_OUT" in
        *"connect(utun) ok"*) probe utun_nonroot open ;;
        *"errno=1 "*|*"errno=1)"*) probe utun_nonroot eperm ;;
        *) probe utun_nonroot "$(printf '%s' "$UTUN_OUT" | tr ' ' '_')" ;;
    esac
else
    say "cc failed:"; cat /tmp/utunprobe.build.log || true
    probe utun_nonroot compile_failed
fi
rm -f "$UTUN_SRC" /tmp/utunprobe /tmp/utunprobe.build.log

say "--- ifconfig create (expected to need root) ---"
if ifconfig utun99 create >/tmp/ifconfig.out 2>&1; then
    probe ifconfig_create ok
    ifconfig utun99 destroy 2>/dev/null || true
else
    say "$(cat /tmp/ifconfig.out)"
    probe ifconfig_create failed
fi
rm -f /tmp/ifconfig.out

say "== scutil baseline (no product installed) =="
scutil --dns 2>/dev/null | head -20 || true

say "== SMAppService.daemon with an ad-hoc signature =="
WORK="$(mktemp -d /tmp/a-smappservice.XXXXXX)"
APP="$WORK/AProbe.app"
mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Library/LaunchDaemons"
cat > "$APP/Contents/Info.plist" <<'EOF'
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
  <key>CFBundleIdentifier</key><string>io.jiejie.aprobe</string>
  <key>CFBundleExecutable</key><string>AProbe</string>
  <key>CFBundleName</key><string>AProbe</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleShortVersionString</key><string>1.0</string>
  <key>CFBundleVersion</key><string>1</string>
  <key>LSMinimumSystemVersion</key><string>13.0</string>
</dict></plist>
EOF
cat > "$APP/Contents/Library/LaunchDaemons/io.jiejie.aprobe.daemon.plist" <<'EOF'
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
  <key>Label</key><string>io.jiejie.aprobe.daemon</string>
  <key>BundleProgram</key><string>Contents/MacOS/AProbed</string>
  <key>MachServices</key><dict><key>io.jiejie.aprobe.daemon</key><true/></dict>
  <key>RunAtLoad</key><true/>
  <key>AssociatedBundleIdentifiers</key><array><string>io.jiejie.aprobe</string></array>
</dict></plist>
EOF
cat > "$WORK/main.swift" <<'EOF'
import Foundation
import ServiceManagement

let service = SMAppService.daemon(plistName: "io.jiejie.aprobe.daemon.plist")
print("status.before=\(service.status.rawValue)")
do {
    try service.register()
    print("register=ok")
} catch {
    let ns = error as NSError
    print("register=error \(ns.domain)/\(ns.code): \(error.localizedDescription)")
}
print("status.after=\(service.status.rawValue)")
EOF
cat > "$WORK/unreg.swift" <<'EOF'
import Foundation
import ServiceManagement

let service = SMAppService.daemon(plistName: "io.jiejie.aprobe.daemon.plist")
do {
    try service.unregister()
    print("unregister=ok")
} catch {
    let ns = error as NSError
    print("unregister=error \(ns.domain)/\(ns.code): \(error.localizedDescription)")
}
print("status.after.unregister=\(service.status.rawValue)")
EOF
printf 'int main(){return 0;}\n' > "$WORK/probed.c"
if cc -o "$APP/Contents/MacOS/AProbed" "$WORK/probed.c" &&
    swiftc -o "$APP/Contents/MacOS/AProbe" "$WORK/main.swift" >/tmp/aprobe.build.log 2>&1; then
    codesign --force --sign - "$APP/Contents/MacOS/AProbed" >/dev/null 2>&1 || true
    codesign --force --sign - "$APP" >/dev/null 2>&1 || true
    say "--- codesign -dv ---"
    codesign -dv "$APP" 2>&1 | head -12 || true
    say "--- register ---"
    REG_OUT="$(run_with_timeout 60 "$APP/Contents/MacOS/AProbe" 2>&1 || echo "AProbe exit=$?")"
    say "$REG_OUT"
    case "$REG_OUT" in
        *"register=error"*) probe smappservice_adhoc_register rejected ;;
        *"register=ok"*) probe smappservice_adhoc_register accepted ;;
        *) probe smappservice_adhoc_register unknown ;;
    esac
    # SMAppService may additionally require the app to live in /Applications.
    # The runner user is in the admin group, so /Applications is writable without
    # sudo on this host; retry from there to tell "ad-hoc rejected" apart from
    # "wrong location rejected".
    if [ -w /Applications ]; then
        APPS_APP="/Applications/AProbe-$$.app"
        rm -rf "$APPS_APP"
        if cp -R "$APP" "$APPS_APP"; then
            codesign --force --sign - "$APPS_APP" >/dev/null 2>&1 || true
            say "--- retry from /Applications ---"
            REG_APPS="$(run_with_timeout 60 "$APPS_APP/Contents/MacOS/AProbe" 2>&1 || echo "AProbe exit=$?")"
            say "$REG_APPS"
            case "$REG_APPS" in
                *"register=ok"*) probe smappservice_applications accepted ;;
                *"register=error"*) probe smappservice_applications rejected ;;
                *) probe smappservice_applications unknown ;;
            esac
            rm -rf "$APPS_APP"
        else
            probe smappservice_applications copy_failed
        fi
    else
        probe smappservice_applications /Applications_not_writable
    fi
    say "--- launchctl print system/io.jiejie.aprobe.daemon ---"
    launchctl print system/io.jiejie.aprobe.daemon 2>&1 | head -8 || true
    say "--- unregister ---"
    if swiftc -o "$WORK/AUnreg" "$WORK/unreg.swift" >>/tmp/aprobe.build.log 2>&1; then
        run_with_timeout 60 "$WORK/AUnreg" 2>&1 || true
    fi
else
    say "probe app build failed:"; cat /tmp/aprobe.build.log || true
    probe smappservice_adhoc_register build_failed
fi
rm -rf "$WORK" /tmp/aprobe.build.log

say "== osascript administrator privileges (non-interactive outcome) =="
# `with administrator privileges` needs the security agent and a password. Run it
# with a timeout so a password sheet can never hang the runner; the outcome is the
# evidence.
if run_with_timeout 20 osascript -e 'do shell script "id -u" with administrator privileges' >/tmp/osascript.out 2>&1; then
    say "$(cat /tmp/osascript.out)"
    probe osascript_admin ok
else
    say "$(cat /tmp/osascript.out 2>/dev/null || true)"
    probe osascript_admin unavailable
fi
rm -f /tmp/osascript.out
security authorizationdb read system.privilege.admin 2>&1 | head -20 || true

say "== installed native-TUN service (if any) =="
# A non-root probe cannot install the service, but it can record whether one is
# installed and, if so, run the same checks an authorized Mac would run.
NATIVE_DIR="/Library/Application Support/JiejieBox"
if [ -f "$NATIVE_DIR/owner.json" ]; then
    ./scripts/macos/verify-tun-service.sh 2>&1 | sed 's/^/  /'
else
    probe native_tun_service_installed no
    if launchctl print system/io.jiejie.tun-service >/dev/null 2>&1; then
        probe native_tun_launchd present
    else
        probe native_tun_launchd absent
    fi
    say "not installed here. On an authorized Mac:"
    say "  sudo ./scripts/macos/install-tun-service.sh --binary <sing-box> --supervisor <jiejie-tun-service> --config <tun.json>"
    say "  ./scripts/macos/verify-tun-service.sh --other-user nobody"
fi
say "== end of probe =="
exit 0
