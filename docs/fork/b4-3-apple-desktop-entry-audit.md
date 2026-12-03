# B4-3 audit: Apple product entry points, the naive engine lease, and the desktop pin

**Date:** 2026-12-03. **Batch:** B4-3 (native/client, final). **Audit only:** no product source,
no pin, no workflow and no client pointer was changed by this batch.

**Identity.** Core worktree `bb9079486012eaf48c453c3f40c0761eeb1afe7f` (`wt/b4-3`).
`clients/apple` `cb56592ece39c520cc06cb1b870b29bf002ef65f` (== its `origin/main`, == the superproject
gitlink). `clients/android` `337641bfb237d6edcdec0b8de7d65873844c2605`. `clients/desktop`
`cbd27f73d7ad0e94e1732ff0f06d1eb41f4f0d46`. Cronet pin `956013155a1e`, naiveproxy gitlink
`0ca66a00765564593eb4d2e6d061fe950ac7cce2`.

This file is the durable record; the full acceptance steps, blocking conditions and command logs
are in the B4-3 handoff and `证据-B4-3/` in the coordination workspace.

## 1. B4-05 Apple: six entry points

| # | Item | Entry (client at the pin) | Current behaviour | Verdict |
|---|---|---|---|---|
| 1 | auto-route off: TUN DNS / network configuration | `Library/Network/ExtensionPlatformInterface.swift:84` gate; MTU `:104`, DNS `:106-116`, IPv4 `:118-193`, IPv6 `:195-263`, `matchDomains` `:265-272`; the only construction site `:83`, installed at `:311` | With `auto_route=false` the whole block is skipped, so the `NEPacketTunnelNetworkSettings` installed for the session carries **no addresses, no routes, no DNS and no MTU**. The core computes all of them regardless of `auto_route` (`protocol/tun/inbound.go:319,438,442,457`; effective DNS mode `experimental/libbox/tun.go:140`), and `dns_mode=hijack` with `auto_route=false` resolves to hijack (`sing-tun tun.go:140`), so the client drops values the core intended. Gate present since the 2023-06-29 import boundary (`f441b89`), i.e. inherited, not a fork regression | **MISSING** (source-provable) |
| 2 | remote profile auto-update in the NE | app only: `ApplicationLibrary/Service/ProfileUpdateTask.swift:8,23,28` (`Timer` on `RunLoop.main`, armed at macOS launch `MacLibrary/ApplicationDelegate.swift:64` and when a profile is created/edited `EditProfileViewModel.swift:82`, `NewProfileViewModel.swift:242`); iOS relaunch path is the background refresh only, registered at `SFI/ApplicationDelegate.swift:75` (`UIProfileUpdateTask.swift:12,18,94`) | The scheduler, the `BGTaskScheduler` registration and the identifiers live in the **app** (`SFI/Info.plist:7-10,89-93`). The extension targets have no updater at all (no match for `updateProfiles`/`ProfileUpdateTask`); `Extension/Info.plist` has no background-task keys. After a relaunch the in-process timer is not re-armed (no iOS launch call site), so the only path left is opportunistic `BGAppRefreshTask`; a force-quit app means no update at all while the tunnel keeps running. The apply half is also outside-in: `Profile+Update.swift:317,487` need `ExtensionProfile.load()` (`NETunnelProviderManager`), which the NE cannot use on itself | **MISSING** |
| 3 | root helper update package by `FileHandle` | client `ApplicationLibrary/Service/UpdateManager.swift:131` passes `pkgURL.path`; protocol `Library/Network/RootHelperXPC.swift:163`; helper `HelperService/RootHelperService.swift:276`; installer `HelperService/UpdateInstaller.swift:11,23` (`copyItem(atPath:)`) | The helper is root and receives a **path**; it copies whatever the path resolves to at copy time, after the app's download-to-temp step and after the connection. No `FileHandle` class is configured for the selector (`RootHelperXPC.swift:167-195`) | **MISSING** |
| 4 | helper XPC process paths | `Library/Network/ShellHelperXPC.swift:56,58,67,73` (`processPaths` coded), `:136-142` (interface classes); `ConnectionOwnerLookup.swift:33`; helpers `HelperService/RootHelperService.swift:98`, `JailbreakDaemon/IOSRootHelperService.swift:99`; consumers `ExtensionPlatformInterface.swift:383,402` | Implemented end to end on both helper paths (macOS standalone and jailbreak), documented as a supported feature. Introduced by `60074f6` / `1675552`, both ancestors of the pin | **IMPLEMENTED** |
| 5 | jailbreak package compatibility | `Jailbreak/package.sh:8-10,13,35-36,67-68,81,210-211`; `JailbreakDaemon/io.nekohasekai.sfajb.helper.plist:7-11`; entitlements `Jailbreak/App.plist:13,17-19`, `Jailbreak/Extension.plist:17,21-23`; roothide/rootless `Library/Shared/JailbreakConfiguration.swift:5,13,15,23,25`; iOS XPC bridge `XPCMachServiceBridge.swift:8,27`; UI reachable at `SettingView.swift:184` | Rootless (`/var/jb`, `iphoneos-arm64`) and roothide (no prefix, `iphoneos-arm64e`) packages are both produced; the daemon label/mach service matches the app and extension entitlements and `AppConfiguration.rootHelperMachService`; all prior jailbreak fixes (`5b2194b`, `0065aa4`, `e44e2b8`, `bccb2db`, `6af2b22`) are ancestors of the pin. Residual: `JailbreakHelperManager.bundledVersion` (`JailbreakHelperManager.swift:10`) has **no caller**, so a stale daemon with a different version still displays as "Running" | **IMPLEMENTED** (packaging unverified; one narrow residual) |
| 6 | iOS rule-set startup peak | `route/rule/rule_set_mmap_ios.go:21,24`; `route/rule/rule_set_local.go:64,296-302`; `route/rule/rule_set_remote.go:208,645,654-658`; derived artifact `route/rule/rule_set_derived.go:3`; `common/srs/mmap.go:299` | Transient mmap on iOS is implemented, and the derived-artifact cache skips both the parse and the write on a warm load. No peak measurement exists: the only harness is `route/rule/rule_set_derived_measure_unix_test.go` (`//go:build unix`, one process per sample) and the `scripts/r-measure.sh` its header names is absent from this tree. On Windows the product flag is false (`rule_set_mmap_stub.go:14`) and the harness cannot build, so this host cannot execute the path at all | **IMPLEMENTED** (peak unmeasured) |

Minimal change shape (not applied: this batch may not touch Swift):

1. Hoist address, MTU and DNS construction out of the `getAutoRoute()` gate; keep the
   default/sub-range/default-route *selection* gated. Explicit `route_address` and
   `dns_mode != disabled` are already effective-mode decisions made by the core, so the client
   should install what the core reports. The existing `logInstalledSettings` line is the
   observability hook (`dns=`, `ipv4=`, `auto_route=`).
2. Add an in-NE scheduler in `ExtensionProvider` (armed on `startTunnel`, cancelled on
   `stopTunnel`) that runs the existing prepare/apply batch and reloads through the NE's own
   `startService(isReload:)`; the NE needs its own "is this the selected profile / which instance"
   answer (`tunnelSessionID`), because the current helpers are the app's view of the tunnel.
   Keep the app-side `BGAppRefreshTask` as the not-running fallback. This is a product decision
   (battery/network wakeups), not a mechanical move.
3. `installUpdatePackage(fileHandle: FileHandle, ...)`: the app opens the downloaded package and
   passes the descriptor; the helper copies from the descriptor and closes it. `RootHelperXPC`
   must declare `FileHandle` for argument 0. This removes the path re-resolution between the app's
   download and the root helper's copy.
4. No change. 5. No change required for the packaging pipeline; optionally surface the version
   mismatch (`bundledVersion` vs `status()`), which is the only source-visible compatibility gap.
6. No change to the mechanism; add the device measurement only.

Acceptance (all `BLOCKED_BY_ENVIRONMENT` on this host: no macOS, no Xcode, no iOS device):

- (1) macOS: `auto_route=false` + `dns_mode=hijack` (or an explicit `route_address`), read the NE
  log line `[tunnel] installed ... dns=<addr> ... ipv4=<n>/<m>` - today `dns=none`, `ipv4=0/0`.
  Falsified by that line changing.
- (2) iOS: force-quit the app, keep the tunnel up past `auto_update_interval`, observe the NE apply
  the new body (log + body digest). Falsified by "no update happens today" reproducing after the
  change.
- (3) macOS: open the package through the XPC call, then replace/remove the path - a path-based
  helper installs the replaced file or fails, a descriptor-based helper installs the opened one.
- (4) macOS standalone / jailbreak device: a `process_path` rule matches a real flow.
- (5) macOS with `xcodebuild`, `ldid`, `dpkg-deb`: build both debs, install on rootless and
  roothide devices, `Jailbreak` page reports Running, shell/bridge work.
- (6) iPhone + Instruments: cold-start the NE with a large rule-set; peak physical footprint, the
  SRSM appears as a mapped file in `vmmap`, and a warm reload does not re-parse.

## 2. B4-03 naive native delivery: the engine lease is already implemented

`protocol/naive/engine_lifecycle.go` (added by `eff955264`, hardened by `0bd4f067c`, `7659a5054`,
`adfe5f0fb`) owns on-demand start, single-start under concurrency, retry after a failed start,
terminal close, idle release only with zero users, and "never close an engine under a running
native call". The lease/retire tests are the contract, and they exist in this tree.

**Measured on this host (Go 1.27.4, Windows):**

```
go test ./protocol/naive -run 'Lease|Retire|Engine'                       # exit 0, "no tests to run"
go test -tags 'with_naive_outbound,with_purego' ./protocol/naive \
        -run 'Lease|Retire|Engine' -count=1 -v                            # exit 0, 33 PASS, 0 FAIL, 0 SKIP
```

The literal command in the batch brief is green but proves nothing: without `with_naive_outbound`
every file in the package is excluded and Go reports `[no tests to run]`. With the production tags
the tests load the pinned Windows archive from `GOMODCACHE`; its SHA256 is
`556af7ae15fd405133415215f963a3a040431ffa3acb6907bf470cbc34a53c3b` (9889792 bytes), exactly the
`release/cronet-provenance-windows.txt` line, and `verify-cronet-provenance.sh windows` PASSes. So
the 33 tests ran against the same bytes the release would link - not against a rebuilt copy.

**Alignment with the B4-1 rebuild contract (no new obligation):** the lease is Go-side; it neither
changes nor proves the native source. B4-1 still owns the five-slice rebuild, the write of
run/attempt/toolchain/bytes into a machine-readable record, and the non-reproducibility policy
(the same native source produced different Windows bytes: 9889280 vs 9889792). After any rebuild
this suite must be re-run against the new DLL and the Windows manifest re-recorded with
`--record`, because the bytes change even when the source does not.

## 3. B4-07 Desktop pin: recommendation is not to consume in this batch

`clients/desktop` is 5 commits behind its `origin/main` `7b682595fa982d1393cba14fb2edf24bf04eda4b`
(4 upstream commits by the upstream author + 1 fork merge `7b68259`). The ancestry table is true,
but the **net content delta is 6 files, all Linux packaging** (`git diff --name-status`):
`build/io.nekohasekai.sfl.metainfo.xml`, the four `build/linux-after-*.sh` scripts, and three
`packageName: sfl` additions under the deb/rpm/pacman sections of `electron-builder.yml`.
`version.json` is **unchanged** at the tip - `7b68259` resolved it back to the fork's
`0.1.5` / `go1.27.4` even though its second parent carried upstream's `1.14.6` / `go1.26.11` - so
the "version record is behind" half of the B4 finding is not true of the net tree. The nested
`dashboard` gitlink is `63a68d8cb2a7e18494b4022c70bbef2e5753014e` on **both** sides, and that
commit is the dashboard's own `origin/main`: the "update dashboard first" ordering is vacuously
satisfied here, and B1's "dashboard pin follows" is not true of this range.

Recommendation: **do not consume now.** The only desktop artifact this repository ships is the
Windows installer, whose content the delta does not touch; the entry is `report` policy, so
`release-freeze.py verify --strict` does not fail a behind `report` row (it fails only
diverged/missing/unknown/skipped, `release-freeze.py:570-591`); and the desktop workflow's gate 1
requires the candidate to belong to the `v<version>` release (`v0.1.60` does not exist yet:
`git describe` is `v0.1.59-114-gbb9079486`), so a consumed-but-unbuilt pin would be an
unverifiable state, not a verified one.

If it is consumed anyway (release window, or a product decision to ship Linux packaging), the
order is Desktop -> kernel (Dashboard needs no move), all in one integration commit:
`git update-index --cacheinfo 160000 7b682595... clients/desktop`, then
`release-freeze.py snapshot`, then commit with the new `release/source-lock.json`. Gates to re-run:

1. `release-freeze.py verify --strict` with `submodules: recursive` (the nested dashboard pin is
   only readable where `clients/desktop` is checked out; without it the run is `PASS-PARTIAL`).
2. `check-libbox-abi.sh --pin-only` (Apple/Android expectations; proves the desktop move did not
   disturb the two client pins the ABI contract pins).
3. `.github/workflows/client-desktop-windows.yml` on the commit that records the new gitlink;
   internally it runs `check-desktop-source-identity.sh`, `prepare-desktop-client.sh`
   (`HEAD:clients/desktop` must equal the client checkout), `verify-desktop-identity-consistency.py`,
   `verify-desktop-package-integrity.cjs` and `verify-desktop-daemon-provenance.py`.
4. `release-artifacts.sh desktop` + `release-artifacts.sh verify --desktop-dir ... --version ...`
   on the resulting run.

The note on this entry in `release/dependencies.json` was stale (it described an older hold at
`a658231` with main at `1bd68313`); it now records the facts above.
