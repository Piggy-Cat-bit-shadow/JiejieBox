# Historical release certificate — 2026-10-11 snapshot

> **历史材料，不是当前发布证书或检查表。** 本文件最后实质更新于 2026-10-11（`ad824f6092`）；下面写的 "current `testing`"、未完成的 Apple 手工验证、Linux goroutine 泄漏和旧验证范围都指当时的修订。之后的发布已经有多轮正式 release、签名/上传与设备/TUN 证据，不能据本文判断今天的发布可否进行。保留原文是为了记录旧缺口、失败判断和当时的推理链。当前入口是 [Release 构建指引](RELEASE-WINDOWS.md)、[TestFlight 入口](TESTFLIGHT-GITHUB.md) 与 [CI/发布知识](../KNOWLEDGE/modules/ci-release.md)。

The evidence behind the current `testing` tree, what it covers, and what it does not.

A certificate that lists only what passes is a marketing document. Each row below says how the claim
was checked and on what, and the rows that are NOT verified say so.

## Verdict

    NOT READY FOR A STABLE MILESTONE

The two blockers are environmental rather than code defects, and neither can be closed from the
development environment:

1. **No real data plane has ever been exercised.** No TUN, no root, no Linux, no Apple
   NetworkExtension. L0 route exclusion, L2 splice, the flow table, DNS hijack on a real device,
   FakeIP on a real device and network transitions have zero executed evidence. Round 3 established
   what the pinned sing-tun does with a bypass verdict *in process*; that is not the same as a device.
2. **The Apple products are built and signed by a manual workflow that has not run against this
   tree.** The last green Apple run predates Rounds 2 and 3.

Everything else below is either verified here or named as outstanding.

## Verified in this environment

| Area | Evidence | Where |
| --- | --- | --- |
| Builds | linux/amd64, windows/amd64, freebsd/amd64, darwin/arm64+low_memory; the production darwin/arm64 binary builds with the default tag profile and reports its revision | `scripts/ci/verify-upstream-assumptions.sh`, `.github/workflows/verify.yml` |
| Race | `-race` green on the fork's own packages: trafficclass, trafficsched, dialer, direct, tun, route, option | CI step, and locally |
| Pinned-upstream assumptions | Fifteen tripwires, one of them new this round, plus the compile-time inventory | `scripts/ci/verify-upstream-assumptions.sh`, `docs/UPSTREAM-SYNC.md` |
| Direct semantics | Profile completeness, zero-value refusal, family-strategy exception, four-layer FakeIP guard, verdict attribution | `common/dialer`, `protocol/direct`, `protocol/tun`, `route` |
| Native bypass truth | Behavioural trace: `ActionBypass` is not honoured by any TUN stack, and a `NewTracker` on one is never called for TCP | `docs/fork/native-bypass-trace.md` |
| Fast-path cost | Eligibility 15-17 ns / 0 allocs; end-to-end pre-match 135 ns / 48 B / 2 allocs for both verdicts | `route/bypass_capability_cost_test.go` |
| Tracker lifecycle | 100 connections through the real binary: 100 rows while held, 0 after both ends close | `scripts/ci/measure-client-baseline.sh` |
| Memory shape | Two cycles of 100 connections: ~20-40 KB retained per live connection, +1.6 MiB between cycles (below the leak threshold), idle RSS ~43 MiB on macOS arm64 | same |
| Scheduler | Aggregate shaping, no over-admission, high-priority coverage, goroutine lifecycle, transition release | `common/trafficsched` |
| Traffic class | Per-flow classification, whole-token matching, lane mapping | `common/trafficclass`, `route` |
| MASQUE, Naive, protocols | Their packages' suites, in the affected-package run and in CI | CI |
| Platform-independent eligibility tests | The self-address guard differs by platform on purpose (upstream's "Fix routing loop to exact TUN address on darwin"), and the tests now assert the invariant rather than one platform's answer; verified by forcing the non-Darwin branch locally | `protocol/direct` |
| Config and schema | `route.traffic_scheduler` round-trips, absent stays byte-identical, `docs/schema.json` regenerated | `option` |
| Pinned dependency tree | Every module path cronet-go publishes is pinned to the fork, and the parity rule is a prefix rule so a new platform cannot be missed | `scripts/ci/check-go-module-integrity.sh` |
| v4-mapped policy comparisons | Four symptoms (DNS hijack, FakeIP guard, route sets, router metadata) asserted end to end through the real stack, with two mutations proving they bite | `protocol/tun/mapped_address_test.go`, `adapter/judge_flow_mapped_test.go` |

## Not verified

| Area | Why not | Procedure |
| --- | --- | --- |
| L0 route exclusion on a real OS | needs root and a routing table you can change | `docs/fork/real-tun-validation.md` §1 |
| L2 handover accepted/rejected per flow | needs a real TUN. Both transports ARE instrumented as of the handover-diagnostics rename (`SpliceDiagnostics` for UDP sessions, `TCPSpliceDiagnostics` for TCP streams), but what they count is the handover being accepted by sing-tun, not a kernel splice that moved bytes - so "did this flow's splice actually work" still cannot be read off a device | §2 |
| Whether `unix.Splice()` runs at all | proved on Linux by the fork's `linux-splice-proof` workflow on real loopback TCP sockets; NOT proved here, because this table is about the device data plane | `sing` fork `common/bufio` `TestActualLinuxSplice*` |
| L2 versus L3 under latency and a bandwidth cap | needs netem, which needs root | §3 |
| Tracker correctness under L2 | needs §2 first | §4 |
| UDP on a real device | needs a real TUN | §5 |
| DNS and FakeIP on a real device, including the control | needs a real TUN | §6 |
| Network transitions | needs interfaces you can take down | §7 |
| Apple NetworkExtension | needs a signed build and a device | §8 |
| Startup and idle memory under a TUN client | the TUN stack, route mirror and flow table are not in the SOCKS baseline | §8 |

## Known limitation, recorded rather than hidden

`github.com/sagernet/cronet-go/lib/linux_amd64` does not link under a `-race` build on ubuntu-latest
(`skipping incompatible ... cannot find -l:libcronet.a`). The archive is a well-formed x86-64 static
library - 2736 ELF64/EM_X86_64 relocatable members, verified by parsing every member's header - and the
fork's copy is byte-identical to upstream's at this pin, so this is a property of what is published
rather than of the pin. **No product is affected**: the Linux product ships
`release/DEFAULT_BUILD_TAGS_OTHERS`, which has no `with_naive_outbound`, so no Linux build links cronet.
The Verify workflow therefore runs the configuration surface under the server profile, which is what
Linux ships. A Linux *client* with the Naive outbound would need this resolved first.

## Found while adding load balancing: a pre-existing Linux goroutine leak

`dns/transport/local.(*DBusResolvedResolver).loopUpdateStatus` never returns. It ranges over a
channel registered with `t.systemBus.Signal(signalChan)` (`local_resolved_linux.go:347-349`), and
nothing closes that channel: `Close()` cancels the update context, unregisters the callbacks and
closes the system bus (`:216`), but the range stays blocked for the life of the process.

It is unconditional on that path - not a race, not load-dependent - and it is in the DNS transport
rather than in anything this feature touches. It was found by running the `test/` module on a
Linux runner for the first time; the module's `TestMain` fails the run on it, so the loadbalance
box-level tests stay out of push CI until it is fixed, with the reproduction and the reasoning
recorded in `.github/workflows/verify.yml`.

The fix is a close of the signal channel in `Close()` (and a `sync.Once` around the loop's
teardown). It is not made here because this machine cannot execute that path: the D-Bus resolver
only exists on Linux with systemd-resolved present, so the fix would ship unverified.

## Release blockers, exactly

1. **A real-TUN run of §1, §2, §4, §6 and §7**, on Linux with root, with the results recorded here.
   Until then the fork's central architectural claims about L0 and L2 are argued from code.
2. **A real-TUN run that reads the handover diagnostics**, now that both transports report them.
   The counters answer "was the handover accepted, and if not where did the decision end". They do
   not answer "did the kernel splice move the bytes", which is why the fork also carries a Linux
   runtime proof of `unix.Splice()` itself (`linux-splice-proof`). A device report that treats
   acceptance as a splice that worked would still be reading a number that means something else.
3. **An Apple manual validation run**, because that is the product environment and no CI can stand in
   for it.
4. **A green push-triggered `Verify` run** on the commit being released. Its first run failed and the
   failure was real: it was the first Linux build in this repository to link cronet, and the pin
   delivered upstream's archive, which does not link. That is fixed; the next run is what confirms the
   Linux link rather than a rerun until it passes.

## What is not a blocker

- **`ActionBypass` being inert in TUN mode.** It is documented, traced, and costs nothing measurable;
  the eligibility model that decides it is correct where it is honoured, which is Linux
  `auto_redirect`.
- **The absence of a native tracker bridge.** Rejected on evidence, with the reason recorded.
- **The fork's feature density.** Every feature listed above has a test surface and an owner in the
  upstream-sync inventory.
