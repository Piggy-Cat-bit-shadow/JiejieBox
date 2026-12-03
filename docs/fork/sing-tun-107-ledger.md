# sing-tun 107-commit adjudication → 53 `DEFERRED` rows → 42 logical items

Stage-1 register for the sing-tun fork this tree consumes. **Read-only analysis**: nothing in
this document changes a pin, a workflow or a product file.

The fork's `FORK.md` and this repository's `KNOWLEDGE/BASELINE.md` both described the fork as a
six-file / zero-Go-difference fork. That was true of the `sync/*` branches it was written on, and
false of `dev`: the merge that produced the current line is a 160-file upstream sync, and 53 of the
107 adjudicated upstream commits were deliberately deferred. This file is the per-item list those
two claims were missing. The two documents now point here instead of restating the old count.

| | |
| --- | --- |
| Adjudication source | `C:\Deepseek\.audit-kernel-0.1.58\mergereport\sing-tun-adjudication.tsv`, 107 rows, 53 `DEFERRED-*` |
| Upstream base | `f1dd9d4d8bb9` (`SagerNet/sing-tun` `dev`) |
| Merge commit | `586d2d0bc32f` — parents `f13bd4869eab` and `f1dd9d4d8bb9` |
| Merge delta | **160 files changed, 14452 insertions(+), 5518 deletions(-)** |
| Current pin | `b9fa95ba62b7` (`release/source-lock.json`; `go.mod` replace) |
| Pin delta vs `f1dd9d4` | **162 files changed, 16516 insertions(+), 3953 deletions(-)** |
| Merge → pin | **65 files changed, 4725 insertions(+), 1096 deletions(-)** |
| Logical items | 42 (53 rows; duplicate subjects collapse — see §2) |
| Disposition | Closed 15 · kept for B2 24 · kept for B3 1 · Hako-TUN 2 |

**Ancestry is not content.** `586d2d0` has `f1dd9d4` as a second parent, and the tree still
differs from it by 160 files. The same mistake was made in the consuming repository, where
`7347a794c2` is a `-s ours` merge: neither merge makes the intervening upstream work present.
The only check that answers "is it in the tree" is a tree diff, not `merge-base --is-ancestor`.

**Why the pin's delta is smaller than the merge's.** `1299ec2` (the B2-1 auto-redirect work)
replaced the fork's older redirect backend with upstream's: six files are byte-identical to
`f1dd9d4` again (`nfqueue_linux.go`, `redirect_nftables.go`, `redirect_nftables_exprs.go`,
`redirect_route_linux.go`, `redirect_route_bypass_android.go`, `redirect_server.go`), and
`redirect_iptables.go` / `redirect_nftables_rules.go` keep only small local additions. A reader
who computes the delta against the pin therefore gets 162, not the merge's 160; both numbers are
correct statements about different commits, and both are pinned by the assertion script.

---

## 1. Counting rule

The adjudication collapsed 107 upstream commits into 53 `DEFERRED` rows by subject. Those 53 rows
collapse further into **42 logical items** because six subjects were rewritten on the upstream side
and appear twice:

| Logical item | Rows | Why they are one item |
| --- | --- | --- |
| `R1` | `03baa70d`, `cbdec1b7` | same "marks clashing with other programs" change, re-landed |
| `R2` | `03bc555b`, `294efeca`, `63a3ceea`, `bec2c394` | link-local DNS hijack + DNS hijack loop: one mechanism, two rewrites |
| `R5` | `111dc3d1`, `333a5637` | strict_route disabled-family, src/dst half |
| `R7` | `16ce82e4`, `a17d902b` | "capture traffic marked by other programs", mark semantics |
| `R8` | `17ed9a76`, `9e8bffad` | mid-stream bypassed TCP reset |
| `R18` | `e2a9a87d`, `fb47f7f9` | default marks and mark masks |
| `G3` | `4d94cd8f`, `ba4c6edb` | ICMP forwarder answering pings it cannot forward |
| `G7` | `9c1abb53`, `d59a0b9a` | UDP NAT reply refresh (v4 + v6/batch) |
| `T1` | `3e50d142`, `78e734ea` | uid rules silently ignored (read-back + two lines) |

Everything else is 1 row → 1 item. `53 − 11 = 42`.

---

## 2. The 53 source rows → 42 items

| Upstream commit | Adjudication | Subject | Item |
| --- | --- | --- | --- |
| 03baa70d | DEFERRED-REDIRECT-DNS | Fix auto-redirect marks clashing with other programs | R1 |
| 03bc555b | DEFERRED-REDIRECT-DNS | Fix auto-redirect not hijacking DNS from link-local sources | R2 |
| 0ec7ffa5 | DEFERRED-REDIRECT-DNS | Keep forwarding sysctls enabled after auto-redirect close | R3 |
| 0f4b0469 | DEFERRED-REDIRECT-DNS | Remove DNS server change detection from default interface monitor | R4 |
| 111dc3d1 | DEFERRED-REDIRECT-DNS | Fix strict_route rejecting local traffic of the disabled family | R5 |
| 14a10cb3 | DEFERRED-REDIRECT-DNS | Fix auto-redirect link-local DNS destination and address set precedence | R6 |
| 16ce82e4 | DEFERRED-REDIRECT-DNS | Fix auto-redirect not capturing traffic marked by other programs | R7 |
| 17ed9a76 | DEFERRED-REDIRECT-DNS | Fix auto-redirect resetting bypassed TCP connections picked up mid-stream | R8 |
| 1a0d98f6 | DEFERRED-FLOW | Fix go stack reassembling fragments of forwarded flows | F1 |
| 1c2bf98c | DEFERRED-REDIRECT-DNS | Fix auto-redirect reject on Linux before 5.9 | R9 |
| 1d66398e | DEFERRED-REDIRECT-DNS | Fix auto-redirect overwriting marks of other programs | R10 |
| 27fb37e7 | DEFERRED-GO-STACK | Fix system stack TCP keepalive probes every 15 seconds | G1 |
| 294efeca | DEFERRED-REDIRECT-DNS | Fix auto-redirect not hijacking DNS from link-local sources | R2 |
| 29fff67f | DEFERRED-POLLER-PROFILE | Apply BufferProfile to engine, ring, and NAT capacities | P1 |
| 333a5637 | DEFERRED-REDIRECT-DNS | Fix strict_route rejecting local traffic of the disabled family | R5 |
| 3e50d142 | DEFERRED-TUN | Fix uid rules silently ignored on Linux before 4.10 | T1 |
| 4aac76d0 | DEFERRED-REDIRECT-DNS | Fix default interface detection with multipath or blackhole default routes | R11 |
| 4d0b4863 | DEFERRED-GO-STACK | Fix go stack keeping references into released read and arena buffers | G2 |
| 4d94cd8f | DEFERRED-GO-STACK | Fix ICMP forwarder answering pings it cannot forward | G3 |
| 5cc53626 | DEFERRED-GO-STACK | Fix darwin packet tests assuming IPv6 fragment ordering and default receive buffer | G4 |
| 63a3ceea | DEFERRED-REDIRECT-DNS | Fix auto-redirect DNS hijack loop and link-local DNS redirect | R2 |
| 65372cf4 | DEFERRED-ICMP | Pass control function directly to ping.NewPort | I1 |
| 6736ad2c | DEFERRED-REDIRECT-DNS | Enable IP forwarding for auto-redirect | R12 |
| 7247a83c | DEFERRED-REDIRECT-DNS | Fix auto-redirect forwarded packets dropped by rp_filter | R13 |
| 78e734ea | DEFERRED-TUN | Fix uid rules silently ignored on Linux before 4.10 | T1 |
| 79612146 | DEFERRED-GO-STACK | Fix system stack looping packets of unknown protocols | G5 |
| 8e272a17 | DEFERRED-REDIRECT-DNS | Fix auto-redirect failing without nft_fib or nft_queue modules | R14 |
| 8e45dda6 | DEFERRED-REDIRECT-DNS | Fix interface monitor overhead with large routing tables | R15 |
| 9277f931 | DEFERRED-GO-STACK | Fix system stack TCP sessions expiring on the UDP timeout | G6 |
| 9c1abb53 | DEFERRED-GO-STACK | Refresh UDP NAT sessions on replies | G7 |
| 9e8bffad | DEFERRED-REDIRECT-DNS | Fix auto-redirect resetting bypassed TCP connections picked up mid-stream | R8 |
| a17d902b | DEFERRED-REDIRECT-DNS | Fix auto-redirect not capturing traffic marked by other programs | R7 |
| a597627e | DEFERRED-GO-STACK | Fix system stack UDP writer ignoring headroom of downstream buffers | G8 |
| adc31e26 | DEFERRED-TUN | Disable DNS over TLS on the TUN link for systemd-resolved | T2 |
| aff04d83 | DEFERRED-REDIRECT-DNS | Fix iptables strict route rejecting the disabled family with port unreachable | R16 |
| ba4c6edb | DEFERRED-GO-STACK | Fix ICMP forwarder answering pings it cannot forward | G3 |
| bd12fb60 | DEFERRED-REDIRECT-DNS | Fix iptables auto-redirect keeping foreign mark bits on Linux | R17 |
| bec2c394 | DEFERRED-REDIRECT-DNS | Fix auto-redirect DNS hijack loop and link-local DNS redirect | R2 |
| ca894db4 | DEFERRED-TUN | Fix panic on IPv4-only /32 tun address with DNS enabled | T3 |
| cbdec1b7 | DEFERRED-REDIRECT-DNS | Fix auto-redirect marks clashing with other programs | R1 |
| ce11438f | DEFERRED-TUN | Ignore unsupported TUN UDP offload | T4 |
| d59a0b9a | DEFERRED-GO-STACK | Refresh UDP NAT sessions on replies | G7 |
| d616bd23 | DEFERRED-POLLER-PROFILE | Add native socket poller, Ethernet framing, and virtio offload to memory tun | P2 |
| dcdf1d3b | DEFERRED-ICMP | Share unconnected ICMP sockets per address family in ping port | I2 |
| e2a9a87d | DEFERRED-REDIRECT-DNS | Fix auto-redirect default marks and mark masks on Linux | R18 |
| e304e81b | DEFERRED-GO-STACK | Add OpenUDPSession to Go stack | G9 |
| e33a43bd | DEFERRED-GO-STACK | Fix go stack engine sleeping on recoverable read errors | G10 |
| e7af358a | DEFERRED-ICMP | Fix unbounded ICMP sockets in ping port | I3 |
| ed73db7c | DEFERRED-GO-STACK | Fix splice scratch vectors pointing into unmapped slabs | G11 |
| f1dd9d4d | DEFERRED-REDIRECT-DNS | Unify auto-redirect route address sets by family and rewrite hijacked DNS destinations | R19 |
| f2ddcd30 | DEFERRED-REDIRECT-DNS | Fix Darwin interface state monitoring and export InterfaceChanged | R20 |
| fb47f7f9 | DEFERRED-REDIRECT-DNS | Fix auto-redirect default marks and mark masks | R18 |
| ffa64c22 | DEFERRED-TUN | Keep weak host send disabled after TUN close on Windows | T5 |

---

## 3. The 42 items: mechanism, disposition, evidence anchor

Legend.

- **Closed (X-nn)** — no further work in B2/B3. The behaviour is either already in the pinned tree
  (`X-02`), reached by the fork's own mechanism (`X-03`), deliberately not adopted (`X-04`), or was
  fixed by a pin this round consumed (`X-05`).
- **Kept (B2-nn / B3-nn)** — owned by that batch; the B line does not implement it here. The batch
  handoff carries the red/green evidence.
- **Hako (H-nn)** — owned by the Hako-TUN project (T02/T03); the B line only owns the consumption
  and acceptance interface.

Anchors name a symbol rather than a line where the line moves between the recheck pin and the
current pin. "ZERO" means `git grep` at the pin returns nothing, which is the evidence. B1's
per-item line numbers are in `交接/B1-历史债务重核与分包-20261203.md` §5.1–5.2; the pin-level
facts below were re-checked at `583a76e`.

| Item | Mechanism | Disposition | Evidence anchor (pin `583a76e` unless stated) |
| --- | --- | --- | --- |
| R1 | Default auto-redirect marks collided with other programs' low bits | Closed (X-05) | `redirect.go:19-22` — input/output/reset/tproxy defaults are `0x04000000`/`0x08000000`/`0x10000000`/`0x0c000000`; fixed by `1bfba90`, pinned by `d99a6d3`; B1 host `TestAutoRedirectDefaultMarksAvoidForeignBits` PASS. B2-1 deliberately kept this value. |
| R2 | Link-local / IPv6 DNS was not hijacked by the iptables path | Kept (B2-01) | `redirect_dns.go` — `dnsHijackHandler` (added by `1299ec2`, consumed as `583a76e`); B2-1 netns tests PASS. |
| R3 | Close restored forwarding sysctls / never enabled them | Kept (B2-03) | `enableForwarding` ZERO at pin; `redirect_linux.go` `Close` writes no `/proc/sys`. |
| R4 | Default-interface monitor still reacts to DNS-server changes | Kept (B2-04) | `monitor_shared.go:180` still `!slices.Equal(oldDNSServers, dnsServers)`; `dnsinfo/` package still present. |
| R5 | strict_route rejected local traffic of the disabled family | Closed (X-02) | `redirect_nftables.go: nftablesUnreachableFamily`, `redirect_linux.go: preroutingReject`; fork already had it (B1 §5.6 X-02). |
| R6 | Linux ignored the dynamic `RouteAddressSet` | Kept (B2-01) | `redirect_linux.go: loadRouteAddressSets` / `UpdateRouteAddressSet`, `redirect_nftables.go: nftablesUpdateRouteAddressSet` (added by `1299ec2`). |
| R7 | Traffic marked by other programs was not captured; external marks could be read as our verdict | Kept (B2-02) | `redirect_linux.go: configureMarks`; `redirect_nftables_exprs.go: packetMarkMask`; whole-value input/reset write, exact match, DNS rules carry input mark (B2-1 §2). |
| R8 | A bypassed TCP flow picked up mid-stream was judged new and RST | Kept (B2-03) | `redirect_iptables.go:427` now uses upstream's `conntrack ! --ctstate NEW,RELATED` rule, but the nftables/judge path keeps the fork's first-packet determination (B2-1 §3.1): the upstream end state is not reached. |
| R9 | auto-redirect reject failed on Linux < 5.9 | Closed (X-02) | `redirect_linux.go` reject probe (`preroutingReject`; nftables rule fallback). Already present. |
| R10 | auto-redirect overwrote other programs' marks | Closed (X-02) | `redirect_nftables_exprs.go: nftablesMarkSet` (`^mask`); `nfqueue_linux.go: setVerdict` preserves foreign bits. Already present. |
| R11 | Multipath / blackhole default routes were taken as the default interface | Kept (B2-04) | `monitor_linux_default.go: checkUpdate` only skips `route.Dst != nil`; no `RTN_UNICAST` filter, no `MultiPath` / `RTNH_F_DEAD` handling. |
| R12 | IP forwarding was never enabled for auto-redirect | Kept (B2-03) | `enableForwarding` ZERO at pin; no `/proc/sys/net/ipv4/ip_forward` write anywhere. |
| R13 | Forwarded packets were dropped by strict rp_filter | Kept (B2-03) | `tun_linux.go` raises only the TUN device's own `rp_filter`; no `conf/*/rp_filter = 0` write for the forwarding path. |
| R14 | auto-redirect failed when nft_fib / nft_queue were missing | Closed (X-03) | fib missing → address-set-only path; queue missing → `initializeBackend` falls back to iptables (`redirect_linux.go`). Residual (nftables-only host) recorded in B1 §5.6 X-03. |
| R15 | Interface monitor refreshed on every netlink message | Kept (B2-04) | `isNetworkUpdate` ZERO at pin; `monitor_linux.go: loopRead` refreshes on every message. |
| R16 | iptables strict_route rejected with port-unreachable | Kept (B2-03) | `redirect_iptables.go:788-816` — `rejectWith` is `icmp-net-unreachable` / `icmp6-no-route`, but that arrived only because `1299ec2` adopted upstream's file. **Source-level only; no netns rule dump yet**, so the item stays with B2-03. |
| R17 | iptables auto-redirect dropped foreign mark bits | Closed (X-02) | `redirect_iptables.go` `--set-xmark` / `CONNMARK --restore-mark` with the union mask. Already present (B1 §5.6 X-02). |
| R18 | One union mark mask; overlapping marks cleared each other | Kept (B2-02) | `redirect_linux.go: configureMarks`, `packetMarkMask`, `outputMarkMask`; per-mark mask on packet and conntrack writes (B2-1 §2). |
| R19 | Route address sets were stored but unused; hijacked DNS destinations were not rewritten | Kept (B2-01) | `redirect_linux.go: routeAddresses`; `redirect_dns.go: dnsHijackHandler`; nftables named sets 1–8. |
| R20 | Darwin monitor only saw route messages | Kept (B2-04) | `monitor_darwin.go:103` only `*route.RouteMessage`; exported `InterfaceChanged` ZERO at pin (only `defaultInterfaceChanged`). |
| G1 | System stack accepted TCP with Go's default 15 s keepalive | Kept (B2-06) | `stack_system.go` `start()` uses a bare `net.ListenConfig`; `KeepAliveConfig` ZERO in that file. |
| G2 | Go stack kept references into released read/arena buffers | Kept (B2-07) | `stack_go_engine.go: releaseReadBuffers` clears; per-path clear is not confirmed (B1 §5.1 B2-07 asks for re-characterisation first). |
| G3 | ICMP forwarder answered pings it could not forward | Kept (B2-06) | `stack_gvisor_icmp.go` `case ActionReject, ActionDrop: return true`, then falls back to local echo. |
| G4 | Darwin packet tests assumed IPv6 fragment ordering | Closed (X-04) | Test-only assertions; the fork has no such file and no runtime difference. Not adopted. |
| G5 | System stack looped packets of unknown protocols | Closed (X-03) | `stack_system.go: processIPv4/6` named `writeBack` return stays false when the switch misses. Equivalent. |
| G6 | System stack TCP sessions expired on the UDP timeout | Closed (X-05) | `stack_system.go: tcpNATIdleTimeout`; fixed by `1bfba90`; B1 host `TestTCPNatKeepsALiveSessionPastTheUDPTimeout` PASS. |
| G7 | UDP NAT sessions were not refreshed on replies | Closed (X-05) | `udp_nat.go: refreshLifetime` on the reply path; fixed by `1bfba90`; B1 host `TestUDPNatRepliesKeepTheSessionAlive` PASS. |
| G8 | System stack UDP writer ignored downstream headroom | Kept (B2-06) | `stack_system.go: preparePacket` writes via `buffer.ExtendHeader`, no `ReadWaitOptions{FrontHeadroom}.Copy`. |
| G9 | `OpenUDPSession` missing from the Go stack | Kept (B3-08) | `OpenUDPSession` ZERO at pin; no consumer in this tree. Recorded only — B3-08 does not add the API. |
| G10 | Engine slept on recoverable read errors | Hako (H-02) | `stack_go_engine.go: readRetry.Wait()`; `setDeviceReadEnabled` ZERO. Hako-TUN T03 owns it. |
| G11 | Splice scratch vectors pointed into unmapped slabs | Hako (H-01) | `stack_go_splice.go` `writeVector`/`readVector` leave scratch slices uncleared per I/O; only `releaseReadBuffers` clears. Hako-TUN T02 owns it. |
| T1 | uid rules silently ignored on Linux < 4.10 | Closed (X-02) | `tun_linux.go:1217` reads the installed uid-range rule back; `:1226` fails closed when the kernel dropped it. Already present. |
| T2 | systemd-resolved link kept global DoT on | Kept (B2-05) | `dnsovertls` ZERO at pin; `tun_linux.go: setSearchDomainForSystemdResolved` sends only `domain`/`default-route`/`dns`. |
| T3 | Panic on an IPv4-only /32 TUN address with DNS enabled | Closed (X-05) | `tun.go` derives the DNS address per family instead of indexing `Inet6Address[0]`; fixed by `1bfba90`; B1 host `TestInet4DNSAddressWithoutAnIPv6FallbackIsAnError` PASS. |
| T4 | Unsupported TUN UDP offload was fatal | Closed (X-03) | `tun_linux.go: setUDPOffload` failure is a warning plus `disableUDPGRO`. Equivalent. |
| T5 | Windows weak host send was re-enabled on TUN close | Kept (B2-05) | `tun_interface_windows.go: restoreWeakHostSend` still called from `tun_windows.go` `Close`. |
| I1 | ping.NewPort took a destination-keyed control function | Closed (X-04) | `ping/port.go: controlFunc func(destination netip.Addr) control.Func` — API shape only, no behaviour difference. Not adopted. |
| I2 | ICMP sockets were not shared per address family | Kept (B2-08) | `familyEndpoint` ZERO at pin; `ping/port.go` still `ConnectDestination` per flow. Exported API with no in-tree caller (B1 §5). |
| I3 | ICMP sockets were unbounded | Kept (B2-08) | `maxSize` / `evictFlowLocked` ZERO at pin; no flow ceiling. |
| P1 | `BufferProfile` was not applied to engine/ring/NAT capacities | Kept (B2-10) | `BufferProfile` ZERO at pin; only compile-time profile constants. |
| P2 | Memory TUN had no native poller / Ethernet framing / virtio offload | Kept (B2-10) | `stack_go_io_memory.go: goMemoryIO` is timer/channel driven; no poller or virtio. |
| F1 | Go stack reassembled fragments of forwarded flows | Closed (X-03) | `flow_fragment.go: classifyFragment` — first fragment builds the table, later fragments follow it, 30 s / 4096 bounds. Equivalent. |

---

## 4. Roll-up

| Disposition | Count | Items |
| --- | --- | --- |
| Closed (X-02) | 5 | R5, R9, R10, R17, T1 |
| Closed (X-03) | 4 | R14, G5, T4, F1 |
| Closed (X-04) | 2 | G4, I1 |
| Closed (X-05) | 4 | R1, G6, G7, T3 |
| Kept — B2 | 24 | R2, R3, R4, R6, R7, R8, R11, R12, R13, R15, R16, R18, R19, R20, G1, G2, G3, G8, T2, T5, I2, I3, P1, P2 |
| Kept — B3 | 1 | G9 |
| Hako-TUN | 2 | G10, G11 |
| **Total** | **42** | |

Batch split inside the kept set: B2-01 {R2, R6, R19}, B2-02 {R7, R18}, B2-03 {R3, R8, R12, R13,
R16}, B2-04 {R4, R11, R15, R20}, B2-05 {T2, T5}, B2-06 {G1, G3, G8}, B2-07 {G2}, B2-08 {I2, I3},
B2-10 {P1, P2}; B3-08 {G9}; Hako {G10, G11}.

What the current pin already carries beyond B1's recheck:

- `1bfba90` (+ `d99a6d3`) closed X-05: R1, G6, G7, T3. B1 re-ran the six host tests that pin them.
- `1299ec2` (merged as `583a76e`) closed B2-01 and B2-02: R2, R6, R19, R7, R18. B2-1's netns red/green
  is the evidence; the old pin fails the dynamic-address-set test, the new one passes.
- R16 entered the tree with the same commit (upstream's `redirect_iptables.go`) but has no netns
  rule-dump evidence yet, so it is deliberately **not** counted closed.
- R8 is only half-affected: the iptables path now has upstream's conntrack rule, the nftables/judge
  path keeps the fork's first-packet determination.

---

## 5. The two documents this corrects

**sing-tun `FORK.md`.** Its "Changed files vs upstream base … no other file" rows describe the
historical `sync/*` branches and were being read as the present delta. Correction committed on
branch `wt/b3-4-fork-notice` in the fork (`7ba0178`): a "Current state" section states the
`586d2d0` merge delta (160 files), the pin delta (156 files), what each pin commit added, and
points here. The historical provenance tables are left intact and marked historical.

**`KNOWLEDGE/BASELINE.md`.** The 0.1.59 section describes tree tip `574533d3` and pin
`586d2d0bc32f`, and its sing-tun row says "零 Go 差异". That wording is superseded: `586d2d0` is a
160-file tree delta from `f1dd9d4` even though it has `f1dd9d4` as a parent, and the pin this tree
consumes is `583a76efd6b7` (156 files). Per this stage's scope only a pointer was corrected — the
knowledge base was not refreshed.

---

## 6. Re-checking this ledger

`docs/fork/sing-tun-107-ledger-check.sh` is the mechanical check. It reads the pin from `go.mod`
and `release/source-lock.json`, resolves the fork repository (`SING_TUN_REPO`, `../sing-tun`,
`C:\Deepseek\sing-tun`), and fails when any of these drifts:

- the pin is not `583a76efd6b7` (pin moved → this ledger is stale and must be re-written);
- `git diff --shortstat f1dd9d4d8bb9 586d2d0` is not `160 files changed, 14452 insertions(+), 5518 deletions(-)`;
- `git diff --shortstat f1dd9d4d8bb9 <pin>` is not `156 files changed, 14989 insertions(+), 4167 deletions(-)`;
- `git diff --shortstat 586d2d0 <pin>` is not `24 files changed, 2374 insertions(+), 486 deletions(-)`;
- `586d2d0`'s parent list no longer contains `f1dd9d4`;
- this file no longer has 53 source rows or 42 item rows;
- the disposition buckets are no longer Closed 15 / B2 24 / B3 1 / Hako 2.

The script exits 2, not 0, when the fork repository cannot be found: "I could not look" must never
read as "it is fine".

---

## 7. Not provable here

- **Kernel behaviour.** Every "Kept" anchor is a source fact at a commit. Only B2-1's netns suite
  (dynamic address set, nftables DNS hijack rules, iptables rules + judge filter) executed
  privileged kernel paths; the remaining items have no netns/device run in this batch.
- **Device / platform.** Android root auto-redirect, Windows weak-host-send, macOS interface
  monitoring and iOS Network Extension cannot be run on this host.
- **The 53-row source itself.** The adjudication TSV is an external audit artifact
  (`.audit-kernel-0.1.58/mergereport/`); this ledger preserves its rows but cannot re-derive the
  decision column for rows that were not re-audited. The 42-item re-adjudication is
  `selltun-107-ledger.md`, whose method was source reading (`HOST-TEST-RUN = 0`); B1 turned 13 of
  those into executed host tests (the X-05 set and G6/G7/T3/R1), and B2-1 added the privileged
  netns run for the redirect family.
