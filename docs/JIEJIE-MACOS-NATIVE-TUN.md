# macOS native TUN without a certificate: the privileged-service chain

This document describes the certificate-free macOS native-TUN prototype in this
tree. It is deliberately narrow: it establishes the **authorization and
ownership** boundary and the **reachable native-utun entry**, and it says which
parts still need a privileged Mac.

## 1. What exists

| Piece | Path | Runs as |
| --- | --- | --- |
| Owner record + peer identity + owner-only socket | `common/localpeer` | library |
| Supervisor daemon | `cmd/jiejie-tun-service` | root (via launchd) |
| Core that creates utun | the existing `sing-box` binary, `run -c <config>` | child of the supervisor |
| Installer / uninstaller | `scripts/macos/install-tun-service.sh`, `uninstall-tun-service.sh` | administrator |
| Release installer (DMG payload) | `scripts/macos/install-native-service.sh` | administrator |
| GUI seam | `sing-box-for-apple` `Library/Network/ExtensionProfile.swift` (`NativeTunService`) | ordinary user |

## Release variant

The GitHub Release does **not** carry the native DMG. The Apple `SFM.Native` scheme (target
`SFM.System`, compiled with `JIEJIE_NATIVE_TUN`) still builds the native product by default in
`client-apple.yml`, and that job verifies the image, but the DMG was removed from the public asset
contract: `public_asset_names` derives no `.dmg` name, both release entries call the Apple workflow
with `build_macos: false`, and `check-upload` refuses any `.dmg` that reaches a staging directory.
To get a native DMG, build it from the Apple job's own artifact (or locally with
`scripts/ci/build-macos-dmg.sh`) - it is a verified build product, not a download on the Release
page. It does not need `-JiejieNativeTun`, and it does not create a
`NETunnelProviderManager`.

| Identity | Native Release | SFM / TestFlight (NE) |
| --- | --- | --- |
| Apple scheme | `SFM.Native` | `SFM` |
| Bundle id | `io.nekohasekai.sfamt.native` | `<base>` (the App Store record) |
| Backend selection | compiled in | NEVPNManager only |
| Privileged peer | launchd `io.jiejie.tun-service` | System Extension / RootHelper |
| Data directory | `/Library/Application Support/JiejieBox` (service) + per-user fallback | App Group container |
| Update channel | `native-release` (declared, updater disabled) | upstream channel disabled |
| DMG payload | `SFM.app` + `Service/` | signed TestFlight app, no DMG |

The DMG's `Service/` folder contains `jiejie-tun-service`, `sing-box`,
`install-native-service.sh`, `install-tun-service.sh`,
`uninstall-tun-service.sh`, `verify-tun-service.sh` and `config.example.json`.
`install-native-service.sh` resolves the binaries beside itself, so a mounted
DMG is self-contained. It still needs the administrator's approval; nothing in
the GUI installs a daemon silently.


Install layout:

```
/Library/Application Support/JiejieBox/          root:wheel 0755
    owner.json                                   root:wheel 0600   (the trust anchor)
    command.sock                                 0600, owned by the recorded uid
    config.json                                  root:wheel 0600
    sing-box, jiejie-tun-service                 root:wheel 0755 (ad-hoc signed)
/Library/LaunchDaemons/io.jiejie.tun-service.plist
```

## 2. Why the utun path is reachable here

`protocol/tun/inbound.go` chooses the native path when no platform interface is
registered:

```go
platformInterface := service.FromContext[adapter.PlatformInterface](ctx)
usePlatformInterface := platformInterface != nil && platformInterface.UsePlatformInterface()
...
if t.usePlatformInterface { t.platformInterface.OpenInterface(...) } else { tun.New(tunOptions) }
```

`experimental/libbox` registers `platformInterfaceWrapper`, whose
`UsePlatformInterface()` returns a constant `true` — so **an app embedding Libbox**
always takes the platform path (the Network Extension hands it a packet-flow
socket). The `sing-box` **CLI** registers no platform interface, so the same core
reached through `sing-box run` takes `tun.New` and creates a real utun. That is
the entry this prototype supervises. Making the in-app Libbox path native needs a
second, non-NE `PlatformInterface` implementation; it is not required for this
chain and is left open.

## 3. The authorization boundary

No certificate is involved. Authority comes from three facts that must agree:

1. **Owner record** — written once by the administrator
   (`jiejie-tun-service install-owner --uid <login>`), root-owned, mode 0600, and
   refused by `SaveOwnerRecord` if it already exists unless `replace` is explicit.
   A root service refuses a record whose on-disk owner is not root.
2. **Socket ownership** — the daemon binds `command.sock`, chmods it 0600 and, as
   root, chowns it to the recorded uid. The kernel then refuses `connect(2)` from
   every other user.
3. **Peer credentials** — after `accept(2)` the daemon reads
   `getpeereid`/`LOCAL_PEERCRED` (uid, gid) and `LOCAL_PEERPID`, and refuses the
   connection unless the uid is the recorded one. A refused connection is closed
   and the accept loop continues; it is never surfaced to the listener's consumer
   as an accept error (gRPC treats those as fatal).

What this **does not** claim: the peer's code signature (cdhash/designated
requirement) is not pinned. Every process running as the recorded uid can drive
the service — that is the same trust the user's own login session already has,
and it is weaker than a cdhash pin. Pinning a cdhash would be layered on top of
this, not a replacement for it, and needs a refresh on every build.

## 4. Data ownership

The service owns the install directory and the configuration. The GUI does not
read the configuration and cannot write the directory: it only stats
`owner.json` to learn whether the service is installed, and connects to the
socket. There is no App Group and no shared container, so the
`FilePath` per-process fallback (which silently gives a non-App-Group GUI and a
root service different directories) is not used by this path at all: the
service's base is fixed at install time and the GUI never needs the same files.

## 5. Control protocol

Newline-delimited JSON over the authenticated socket:

```json
{"command":"status"}   -> {"ok":true,"state":"running","pid":1234,"uid":501}
{"command":"start"}    -> starts `sing-box run -c config.json`
{"command":"stop"}     -> SIGTERM to the core's process group, SIGKILL after 10 s
```

`start` reports `ok:false` when the core exits within 300 ms, with the core's
error — on a non-root host that is the utun capability failure, and it must not be
reported as a running tunnel.

The eventual replacement is the kernel's `daemon.StartedService` command server
(the protocol the Apple GUI already speaks through Libbox); it needs a native
`PlatformInterface` on the service side and a `managed_service` start entry, which
is the next integration step.

## 6. What is verified where

- **macOS CI as a normal user** (`client-macos.yml`, `A-line native TUN tests`):
  owner-record validation, mode/owner assertions, peer-credential reads, refusal
  and continue-on-refusal, stale-socket recovery, world-writable-directory
  refusal, supervisor start/stop, and the full socket round trip.
- **BLOCKED without root**: `tun.New` creating an utun, route installation, the
  first packet, route/DNS rollback on stop. The probe (`scripts/ci/a-mac-probe.sh`)
  records the exact errno this host returns for the utun control socket.
- **BLOCKED without a desktop session**: the `osascript ... with administrator
  privileges` prompt and the SMAppService approval UI.
