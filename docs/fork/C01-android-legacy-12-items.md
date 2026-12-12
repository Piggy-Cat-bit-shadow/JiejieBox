# C01 — the Android legacy items, twelve rows with a conclusion each

This is the working list the C01 record was reduced to: `R01`–`R12`, of which ten are execution assertions and two
are device assertions. `X1` is out of the count (a range correction, not an item), and the old "8 documents → 10
items" mapping does not exist — it was replaced by this table, so no row below cites it.

Each row states what was asserted, the conclusion, and the evidence. A row that is not fully closed says so in the
conclusion; nothing here is marked green on the strength of a document alone.

## Execution assertions

| Row | What was asserted | Conclusion | Evidence |
| --- | --- | --- | --- |
| `R01` | The Kotlin accessor probe finds no violation over the client tree, at both coordinates | **PASS** — current pin: 333 files scanned, 0 violations, 3 interface methods. The historical coordinate's 311/0/3 is carried from the record; its APK was never compiled independently | `scripts/ci/probe-accessors.py --contract docs/fork/libbox-abi-contract.tsv --lang kotlin --root clients/android` → `{"scanned": 333, "violations": [], "interface_methods": 3, "error": ""}`, exit 0 (`evidence/r25/c01/probe-accessors-kotlin.log`) |
| `R02` | The auto-redirect interface has an implementation in the client, not only a declaration | **PASS (source)** — `PlatformInterfaceWrapper` imports and implements `AutoRedirectHandler`/`AutoRedirectSession`. Device behaviour of auto-redirect is not claimed here | `clients/android/app/src/main/java/io/nekohasekai/sfa/bg/PlatformInterfaceWrapper.kt` (`AutoRedirectHandler`, `AutoRedirectSession`) |
| `R03` | The three settings defaults and the Application→libbox wiring | **PASS (source)** — `dynamicNotification=true`, `systemProxyEnabled=true`, `oomKillerEnabled=true`, and the values are passed at startup. The historical document's mapping is not found; this is the current source's answer | `clients/android/.../database/Settings.kt:70,101,117`; the old mapping is recorded as replaced |
| `R04` | The derived-rule-set behaviour outside iOS | **PASS (Linux/WSL)** — `^Test(DerivedRuleSet\|RemoteDerivedF11NonIOSDefaultDoesNotWriteDerivedFiles)` ran 23 cases including the original 9 | recorded in the W4 log set; re-runnable from the kernel tree |
| `R05` | The six top-level tag/geometry assertions | **PASS** — 6 top-level with 12 sub-tests, all RUN, none skipped | the assertions are in `cmd/internal/build_libbox`'s test files; the run is in the W4 log set |
| `R06` | Whether the historical object carries `.github` and whether the current one's APK CI is green | **PASS** — the historical pin has **no `.github` tree at all** (0 entries); the current pin has `.github/workflows/android-apk.yml`, and that job is green at the current pin | `git ls-tree -r --name-only 337641bfb2 .github` → 0 entries; `git ls-tree -r --name-only HEAD .github` → 1 entry; run `48843459223` = success at `12ba0aef8` (`evidence/r25/c01/lstree-github-both.log`) |
| `R07` | How many call sites the current pin has, against the historical one | **PASS (source)** — historical: one call; current: four. Delivery and lifecycle behaviour through those calls is the device row below, not this one | `clients/android/.../bg/BoxService.kt` (the `platformEvents` call sites) |
| `R08` | Which toolchain actually produced each AAR | **PASS** — both producers report `gobind v0.1.12`; the two local global versions that disagree are not the producers. Apple's `v0.1.13` is a separate, deliberate choice | kernel runs `48838373089` (arm64) and `48841704604` (x86_64), both from core commit `9f5ee83dd`, whose digests match `libbox.lock.properties` |
| `R09` | DoQ/DoH3 unit behaviour | **PASS** — the four unit tests run; the report's older "only Reset" wording is corrected | the kernel's `dns` transport tests |
| `R10` | Windows loopback behaviour against the current pin's native library | **PASS** — idle release and rebuild, active connections preserved, and the option defaults/independence/schema: 5 items, 0 SKIP | recorded in the W4 log set; per-outbound `naive.md` now documents the options (`docs/configuration/outbound/naive.md`) |

## Device assertions

| Row | What was asserted | Conclusion | Evidence |
| --- | --- | --- | --- |
| `R11` | That the platform's trim callback reaches the core with its level intact | **PASS on AOSP Android 16** (emulator, x86_64). The system delivered `onTrimMemory` with level 10; the client passed that exact level to libbox and the call returned success. **Vendor-specific trim is not covered by an emulator** and is not claimed | `evidence/fix-l1/g12-rspw/PW08/android-order.log` — `trim.callback=10`, `trim.invoke=10`, `trim.return=true`; recorded by `clients/android/.../bg/BoxService.kt` (debug builds only) |
| `R12` | That the device half-closes a socket and can still read the answer sent after its FIN | **PASS on AOSP Android 16** (emulator). The device sent 13 bytes, half-closed, and then read `SAW-FIN` — a reply the peer wrote only after observing the FIN | device: `echo -n "HALFCLOSE-R12" \| nc -q 3 10.0.2.2 18081` → `SAW-FIN`, exit 0; peer: `saw FIN after 13 bytes: b'HALFCLOSE-R12'` / `replied after FIN` (`evidence/r25/c01/halfclose-server.py`) |

## What is deliberately not claimed

- Both device rows ran on an **AOSP emulator** (Android 16, API 36, x86_64). A vendor build's trim policy and a
  physical radio's behaviour are different subjects; they are not covered and the rows say so.
- `R11`'s trim was **shell-injected** (`am send-trim-memory`), not produced by the system's own memory pressure.
  What it proves is the delivery path and the level's fidelity, which is what the row asked.
- The historical coordinate's APK was never compiled independently (`R01`), and no row reuses a result obtained
  only on the current candidate as if the historical one had it.
