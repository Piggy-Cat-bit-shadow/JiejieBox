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
| Current pin | `499a8eb5a40f` (`release/source-lock.json`; `go.mod` replace) |
| Pin delta vs `f1dd9d4` | **184 files changed, 23148 insertions(+), 4004 deletions(-)** |
| Merge → pin | **92 files changed, 11372 insertions(+), 1162 deletions(-)** |
| Logical items | 42 (53 rows; duplicate subjects collapse — see §2) |
| Final status after B2-1/B2-2/B2-3 | Closed at B1 15 · closed by B2-1 5 · by B2-2 11 · by B2-3 4 · open 7 |

**Ancestry is not content.** `586d2d0` has `f1dd9d4` as a second parent, and the tree still
differs from it by 160 files. The same mistake was made in the consuming repository, where
`7347a794c2` is a `-s ours` merge: neither merge makes the intervening upstream work present.
The only check that answers "is it in the tree" is a tree diff, not `merge-base --is-ancestor`.

**Why the pin's delta is smaller than the merge's.** `1299ec2` (the B2-1 auto-redirect work)
replaced the fork's older redirect backend with upstream's: six files are byte-identical to
`f1dd9d4` again (`nfqueue_linux.go`, `redirect_nftables.go`, `redirect_nftables_exprs.go`,
`redirect_route_linux.go`, `redirect_route_bypass_android.go`, `redirect_server.go`), and
`redirect_iptables.go` / `redirect_nftables_rules.go` keep only small local additions. A reader
who computes the delta against the pin therefore gets 184, not the merge's 160; both numbers are
correct statements about different commits, and both are pinned by the assertion script.

> **2026-12-06 pin re-adjudication (499a8eb5a40f).** The pin moved from `45ebbd2a6c2e` by two
> commits, both additive: `061ebfc` carries the two lane-only socket-path suites into `dev` and
> `499a8eb` adds Go-stack UDP-multicast forwarding. The merge's 160-file delta is unchanged; the
> pin's own delta grows from 182 to **184 files / +23148 −4004**, and the merge-to-pin delta from 90
> to **92 files / +11372 −1162**. All 42 item anchors and the five status buckets still resolve at
> the new pin, so no row needed re-adjudication; only the numbers did. The old pin string and the
> old shortstats are now in the check script's "must not reappear" list.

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

## 3. The 42 items at the final pin

Every row ends in exactly one of five states.

- **`closed-by-B1`** — B1 closed it while re-checking the fork at `d99a6d3` (or at `1bfba90` for the
  pin fixes that batch consumed), under X-02 (the fork already has the behaviour), X-03 (the fork's
  own mechanism reaches the same goal), X-04 (deliberately not adopted) or X-05 (fixed by a pin this
  branch consumes). No B2 batch owed work.
- **`closed-by-B2-1` / `-B2-2` / `-B2-3`** — that batch implemented or evidenced it and closed it.
  The "Landed in" column names the fork commit carrying the code: `1299ec2` (B2-1), `8f17b1f`
  (B2-2), `38588a5` (B2-3). Two rows arrived with an earlier commit but were closed by B2-2's
  evidence; they say so.
- **`open`** — not implemented. The last column names the dependency and who owns it.

**Every anchor in the evidence column was resolved at `b9fa95b`.** The kinds mean:

- `run @b9fa95b` — executed against the batch tree (b9fa95b), which is an ancestor of this pin, not against the pin tree itself. Privileged netns suites:
  `证据-P1-1/final-pin-netns.log` (three redirect-rule cases, two monitor cases). Host suites:
  `证据-P1-1/final-pin-unit.log` (twenty-three cases, including the real-kernel keepalive timer).
  A netns case that asserts a row's rule text counts, even where that row's closure is source-level.
- `source @b9fa95b` — the closure is source-level by design (X-02/X-03/X-04); the named symbol is
  read at the pin.
- `inherit <tree>` — executed against an earlier batch tree whose path is byte-identical at the
  pin. The three merges are `--no-ff` merges of linear children, so each merge's tree equals its
  child's tree: B2-1's merge tree is `1299ec2`'s (`b55af05e`), B2-2's is `8f17b1f`'s (`dd56c1fc`),
  and the batch merge's is `38588a5`'s (`54cbb006`). The pin now carries the Hako T02–T07 merges on top of it, so these rows are inherited by ancestry: their measurements are at 38588a5, not re-run at the pin. The B2 evidence is
  still readable from the pin, and `git diff 9eb6a66 fe303735201b -- <B2-2 paths>` is empty
  (only stack/flow files moved), as is `git diff 1299ec2 b9fa95b -- <B2-1 paths>`.
- `absent @b9fa95b` / `gap @b9fa95b` — the pin still shows the missing API or the unfixed shape;
  that absence is the evidence for an `open` row.

Seventeen rows carry a pinned execution of their own. Seven inherit a batch run through a path the
pin proves identical. Eleven are source-level closures whose anchor is re-read at the pin — two of
them, R10 and R17, also have their rule text asserted by the netns run. Seven are open because the
code is absent, not because evidence went stale: **no row currently needs a rerun**.

| Item | Mechanism | Final status | Landed in | Evidence at `b9fa95b` | Residual / dependency |
| --- | --- | --- | --- | --- | --- |
| R1 | Default auto-redirect marks collided with other programs' low bits | closed-by-B1 | `d99a6d3` (`1bfba90`) | `redirect.go:19-22`: input/output/reset/tproxy defaults `0x04000000`/`0x08000000`/`0x10000000`/`0x0c000000`; `TestAutoRedirectDefaultMarksAvoidForeignBits` **run @b9fa95b**. B2-1 kept these values instead of upstream's `0x2023`. | none. |
| R2 | Link-local / IPv6 DNS was not hijacked by the iptables path | closed-by-B2-1 | `1299ec2` | `redirect_dns.go:17,86-143` (`isIPTablesDNSHijackSource`, `dnsHijackHandler`); `TestNetnsNFTablesDNSHijackRules` and `TestNetnsIPTablesDNSAndMarkRules` **run @b9fa95b**. | A real 169.254/fe80 topology and the Android device path are not runnable here (B2-11 owns the device half). |
| R3 | Close restored forwarding sysctls / never enabled them | closed-by-B2-2 | `8f17b1f` | `redirect_linux.go:682-732` (`enableForwarding` writes `ip_forward`, every `conf/*/rp_filter`, IPv6 `conf/all/forwarding`; `Close` restores nothing); netns forwarding A/B/D was red on the B2-1 tree and green on B2-2's — **inherit 9eb6a66**, `redirect_linux.go` unchanged since. | Host-wide sysctls stay on after close by decision; no further action. |
| R4 | Default-interface monitor still reacted to DNS-server changes | closed-by-B2-2 | `8f17b1f` | `monitor_shared.go:183` compares only `InterfaceChanged`; `monitor_darwin.go` DNS watcher and `dnsinfo/` deleted; `monitor_windows.go` registry DNS comparison gone (main-repo watcher in `ce090e2c9`). **inherit 9eb6a66**. | The Windows registry watcher is main-repo code and was tested by B2-2, not here. |
| R5 | strict_route rejected local traffic of the disabled family | closed-by-B1 | fork already had it (X-02) | `redirect_nftables_rules.go:1215` (`nftablesUnreachableFamily`), `redirect_linux.go:581-586` (`preroutingReject`); **source @b9fa95b**. | none. |
| R6 | Linux ignored the dynamic `RouteAddressSet` | closed-by-B2-1 | `1299ec2` | `redirect_linux.go:272-292` (`UpdateRouteAddressSet`), `redirect_nftables.go:418` (`nftablesUpdateRouteAddressSet`); `TestNetnsRouteAddressSetReachesNFTables` **run @b9fa95b** (nftables elements followed `10.10.0.0/16` → `192.168.0.0/16`). | none. |
| R7 | Traffic marked by other programs was not captured; marks were not verdicts | closed-by-B2-1 | `1299ec2` | `redirect_linux.go:635-680` (`configureMarks`, `packetMarkMask`), `redirect_iptables.go:385-458` (whole-value input/reset write, exact match, per-mark connmark masks), `nfqueue_linux.go:137` (`setVerdict`); `TestNetnsIPTablesDNSAndMarkRules` **run @b9fa95b**. | The packet-level 7/7 mark run is B2-2's (§5.9); the mark code is unchanged since `1299ec2`. |
| R8 | A bypassed TCP flow picked up mid-stream was judged new and RST | closed-by-B2-2 | `1299ec2` (upstream `9e8bffad`/`17ed9a76`), closed by B2-2 | `redirect_iptables.go:427` (`-m conntrack ! --ctstate NEW,RELATED -j RETURN`), `redirect_nftables.go:646` (`CtStateBitNEW|CtStateBitRELATED`); B2-2 §5.2 matrix: `pin=1 new=1`, old SYN/ACK test `0`. | Rule-level only: an end-to-end half-open TCP pickup has no run at any pin. |
| R9 | auto-redirect reject failed on Linux < 5.9 | closed-by-B1 | fork already had it (X-02) | `redirect_linux.go:581-586`: `Reject` probe in prerouting sets `preroutingReject`; when it fails, reject moves to the input/forward chains (`redirect_nftables.go:125-147`). **source @b9fa95b**. | Older-kernel fallback not exercised on a real pre-5.9 kernel. |
| R10 | auto-redirect overwrote other programs' marks | closed-by-B1 | fork already had it (X-02) | `redirect_nftables_exprs.go:49-65` (`nftablesMarkSet` masks with `^markMask`, foreign bits preserved); `TestNetnsNFTablesDNSHijackRules` asserts the input-mark write **run @b9fa95b**. | none. |
| R11 | Multipath / blackhole default routes were taken as the default interface | closed-by-B2-2 | `8f17b1f` | `monitor_linux_default.go` (`RTN_UNICAST`, first live multipath nexthop, stop on first hit); `TestNetnsDefaultInterfaceSkipsBlackholeAndMultipathDefaults` **run @b9fa95b**. | none on Linux; no equivalent exists for Darwin/Windows. |
| R12 | IP forwarding was never enabled for auto-redirect | closed-by-B2-2 | `8f17b1f` | `redirect_linux.go:698-732` writes `/proc/sys/net/ipv4/ip_forward=1` and IPv6 `conf/all/forwarding=1`; netns A/B was red (`ip_forward=0`) and green (`1`) on B2-2's tree — **inherit 9eb6a66**. | none. |
| R13 | Forwarded packets were dropped by strict rp_filter | closed-by-B2-2 | `8f17b1f` | same `enableForwarding`: every `/proc/sys/net/ipv4/conf/*/rp_filter` (including `default`) is set to `0`; netns B3 read `all=2 b2tun=2 default=2` before and `0` after — **inherit 9eb6a66**. | none. |
| R14 | auto-redirect failed when nft_fib / nft_queue were missing | closed-by-B1 | fork's own mechanism (X-03) | `redirect_linux.go:587-599`: missing `nft_fib` degrades to address-set-only exclusion; a missing `nft_queue` errors out of `initializeNFTables` and `initializeBackend` (`:359-368`) falls back to iptables. **source @b9fa95b**. | A host with nftables but without iptables still cannot fall back; recorded, not a B2 task. |
| R15 | Interface monitor refreshed on every netlink message | closed-by-B2-2 | `8f17b1f` | `monitor_linux.go` (`isNetworkUpdate`: only `Dst_len == 0` routes and non-route events wake); `TestNetnsNetworkUpdateMonitorWakesOnlyForDefaultRoutes` **run @b9fa95b**. | Deliberate narrowing versus upstream's device-route wake; documented in-code. |
| R16 | iptables strict_route rejected with port-unreachable | closed-by-B2-2 | `1299ec2` (upstream `aff04d83`), closed by B2-2 | `redirect_iptables.go:788` (`rejectWith := "icmp-net-unreachable"`); B2-2 §5.3 netns rule dump: old pin `icmp-port-unreachable`, current `icmp-net-unreachable`. | none. |
| R17 | iptables auto-redirect dropped foreign mark bits | closed-by-B1 | fork already had it (X-02) | `redirect_iptables.go:443-458` (`MARK --set-xmark <mark>/<mask>`, `CONNMARK` restore with per-mark masks); `TestNetnsIPTablesDNSAndMarkRules` asserts `--set-xmark 0x4000000/0xffffffff`, `0x8000000/0x8000000`, `0x4000000/0xc000000` **run @b9fa95b**. | none. |
| R18 | One union mark mask; overlapping marks cleared each other | closed-by-B2-1 | `1299ec2` | `redirect_linux.go:635-680` (`configureMarks`, per-mark `packetMarkMask` / `outputMarkMask` / `ctMarkMask`), `redirect_nftables_exprs.go:49-65`; `TestNetnsIPTablesDNSAndMarkRules` **run @b9fa95b**. | none. |
| R19 | Route address sets were stored but unused; hijacked DNS destinations were not rewritten | closed-by-B2-1 | `1299ec2` | `redirect_linux.go:150-292` (`loadRouteAddressSets`, `UpdateRouteAddressSet`), `redirect_dns.go:93-143` (`shouldRewrite`, `NewDNSPacket`, `NewConnectionEx`); `TestNetnsRouteAddressSetReachesNFTables` **run @b9fa95b**. | none. |
| R20 | Darwin monitor only saw route messages; `InterfaceChanged` not exported | closed-by-B2-2 | `8f17b1f` | `monitor.go:54` exports `InterfaceChanged`; `monitor_darwin_rib.go` classifies by wire type (route, interface, address, interface2); `TestDarwinNetworkUpdateClassifiesInterfaceAndAddressMessages`, `TestDarwinInterfaceMessageLeadsToInterfaceChanged`, `TestInterfaceChangedDetectsEachObservableField` **run @b9fa95b**. | macOS Wi-Fi/address-change runtime is `BLOCKED_BY_ENVIRONMENT` (no macOS host). |
| G1 | System stack accepted TCP with Go's default 15 s keepalive | closed-by-B2-3 | `38588a5` | `stack_system.go:236` (`systemListenConfig`: Enable, 2 h idle, 75 s interval, 9 probes); `TestSystemListenConfigUsesTheLongIdleKeepAlive` and the real-kernel timer `TestSystemStackTCPKeepAliveUsesTheTwoHourIdle` **run @b9fa95b**. | macOS/Windows runtime timers are `BLOCKED_BY_ENVIRONMENT`. |
| G2 | Go stack kept references into released read/arena buffers | closed-by-B2-3 | `38588a5` | `stack_go_engine.go:488-499,732` (`clear(e.frames[:count])`, scratch clears), `stack_go_udp.go:383-419`, `stack_go_socket_linux.go:99,156` (`defer b.reset()`); `TestGoEngineClearsTheProcessedReadFrames`, `TestGoPacketBatchIOSendClearsItsVectors`, `TestGoPacketBatchIOReceiveClearsItsVectors` **run @b9fa95b**. | The Hako T02/T05 joint regression (per-I/O splice cleanup, slab reclaim) is still empty; `stack_go_splice.go` changed by the Hako T02 lane (+10 lines: per-I/O scratch clears), which is the splice half of the same ownership question. |
| G3 | ICMP forwarder answered pings it could not forward | closed-by-B2-3 | `38588a5` | `stack_go_engine.go:878-886` (only a local-stack verdict may answer an echo), `stack_gvisor_icmp.go:241` (`ICMPErrorNoRoute`); `TestICMPForwarderDoesNotAnswerAPingItCannotForward`, `TestICMPForwarderSendsUnreachableForARejectedFlow` **run @b9fa95b**. | The gVisor `ICMPForwarder` has no product-level harness; the unit cases are the evidence. |
| G4 | Darwin packet tests assumed IPv6 fragment ordering | closed-by-B1 | not adopted (X-04) | `TestDarwinPacket` **absent @b9fa95b**: the fork carries no such test and no runtime difference. | Test-only; nothing to adopt. |
| G5 | System stack looped packets of unknown protocols | closed-by-B1 | fork equivalent (X-03) | `stack_system.go:709-760` (`processIPv4/6` return `writeBack=false` unless a protocol branch handled the packet). **source @b9fa95b**. | none. |
| G6 | System stack TCP sessions expired on the UDP timeout | closed-by-B1 | `d99a6d3` (`1bfba90`) | `stack_system.go:42` (`tcpNATIdleTimeout = 2h`), `:46` (`newSystemTCPNat`); `TestTCPNatKeepsALiveSessionPastTheUDPTimeout`, `TestTCPNatTimeoutIsNotTheUDPTimeout` **run @b9fa95b**. | none. |
| G7 | UDP NAT sessions were not refreshed on replies | closed-by-B1 | `d99a6d3` (`1bfba90`) | `udp_nat.go:811,825` (`refreshLifetime` on the reply path); `TestUDPNatRepliesKeepTheSessionAlive` **run @b9fa95b**. | none. |
| G8 | System stack UDP writer ignored downstream headroom | closed-by-B2-3 | `38588a5` | `stack_system.go:1055-1060` and `:1149` (`N.ReadWaitOptions{FrontHeadroom}.Copy` before `ExtendHeader`); `TestSystemUDPWriterCopiesWhenTheBufferHasNoHeadroom`, `TestSystemUDPWriterReusesABufferWithEnoughHeadroom` **run @b9fa95b**. | none. |
| G9 | `OpenUDPSession` missing from the Go stack | open | — | `OpenUDPSession` **absent @b9fa95b**; no in-tree consumer. | Upstream sing-box sync; B3-08 recorded it only and did not add the API. |
| G10 | Engine slept on recoverable read errors | open | — | `stack_go_engine.go:285,321` still `readRetry.Wait()`; `setDeviceReadEnabled` **absent @b9fa95b** — **gap @b9fa95b**. | Hako-TUN T03 owns it. |
| G11 | Splice scratch vectors pointed into unmapped slabs | open | — | `stack_go_splice.go:339,412` (`writeVector`/`readVector`) keep per-I/O scratch unclear — **gap @b9fa95b**. | Hako-TUN T02 owns it. |
| T1 | uid rules silently ignored on Linux < 4.10 | closed-by-B1 | fork already had it (X-02) | `tun_linux.go:1198-1226` (`uidRangeChecked`: read the installed uid-range rule back, fail closed when the kernel dropped it). **source @b9fa95b**. | none. |
| T2 | systemd-resolved link kept global DoT on | closed-by-B2-2 | `8f17b1f` | `tun_linux.go:1333` issues `resolvectl dnsovertls <link> no` first; `TestSystemdResolvedDisablesDoTForTheTUNLink`, `TestSystemdResolvedDoTIsNotRequiredWhenTheCommandIsMissing` **run @b9fa95b**. | Executed with a fake `resolvectl` recording argv; the real resolved link state was not observed. |
| T3 | Panic on an IPv4-only /32 TUN address with DNS enabled | closed-by-B1 | `d99a6d3` (`1bfba90`) | `tun.go:167-225` (`DNSServerAddress` derives per family instead of indexing `Inet4Address[0]`); `TestInet4DNSAddressWithoutAnIPv6FallbackIsAnError`, `TestInet4DNSAddressKeepsEveryDerivableShape` **run @b9fa95b**. | none. |
| T4 | Unsupported TUN UDP offload was fatal | closed-by-B1 | fork's own mechanism (X-03) | `tun_linux.go:257-260`: `setUDPOffload` failure is a warning, and the TUN keeps working. **source @b9fa95b**. | none. |
| T5 | Windows weak host send was re-enabled on TUN close | closed-by-B2-2 | `8f17b1f` | `restoreWeakHostSend` **absent @b9fa95b** (B2-2 matrix: `restoreWeakHostSend pin=2 new=0`, `weakHostSendDisabled pin=5 new=0`); `GOOS=windows go build ./...` was 0. | Windows runtime adapter state is `BLOCKED_BY_ENVIRONMENT`. |
| I1 | `ping.NewPort` took a destination-keyed control function | closed-by-B1 | not adopted (X-04) | `ping/port.go:23` still `controlFunc func(destination netip.Addr) control.Func`; API shape only, no behaviour difference. **source @b9fa95b**. | An upstream-shaped API change was declined; no consumer needs it. |
| I2 | ICMP sockets were not shared per address family | open | — | `familyEndpoint` **absent @b9fa95b**; `ping/port.go` still connects per flow (`ConnectDestination`, `:158-162`). | B2-08 recorded a deliberate non-adoption: zero in-tree callers and the only product consumer is the main repo's `protocol/direct`; the upstream fix changes `NewPort`'s signature (and `dcdf1d3` is a 758-line rewrite). Closing needs the consumer decision plus that API change. |
| I3 | ICMP sockets were unbounded | open | — | no `maxSize` and no `evict*` in `ping/` at `b9fa95b` — **absent @b9fa95b**; the per-flow `Destination` is only swept on close. | Same dependency as I2; upstream `e7af358` adds `maxSize` to the public signature, so the cap and the signature land together with the consumer. |
| P1 | `BufferProfile` was not applied to engine/ring/NAT capacities | open | — | `BufferProfile` **absent @b9fa95b**; only compile-time profile constants exist (`stack_go_profile_*.go`). | B2-10 decision: no fixed PPS/latency/allocation baseline exists, so no default was changed and no code was written. |
| P2 | Memory TUN had no native poller / Ethernet framing / virtio offload | open | — | `stack_go_io_memory.go:13` `goMemoryIO` is still timer/channel driven — **gap @b9fa95b**. | Same B2-10 baseline dependency as P1. |
| F1 | Go stack reassembled fragments of forwarded flows | closed-by-B1 | fork's own mechanism (X-03) | `flow_fragment.go:117` (`classifyFragment`) and `flow_dispatch.go:1300`: the first fragment builds the table, later fragments follow it, with 30 s / 4096 bounds. **source @b9fa95b**. | none. |

---

## 4. Roll-up after the three batches

| Final status | Count | Items |
| --- | --- | --- |
| `closed-by-B1` | 15 | R1, R5, R9, R10, R14, R17, G4, G5, G6, G7, T1, T3, T4, I1, F1 |
| `closed-by-B2-1` (`1299ec2`) | 5 | R2, R6, R7, R18, R19 |
| `closed-by-B2-2` (`8f17b1f`) | 11 | R3, R4, R8, R11, R12, R13, R15, R16, R20, T2, T5 |
| `closed-by-B2-3` (`38588a5`) | 4 | G1, G2, G3, G8 |
| `open` | 7 | G9, G10, G11, I2, I3, P1, P2 |
| **Total** | **42** | |

Batch split inside the closed set: B2-01 {R2, R6, R19}, B2-02 {R7, R18}, B2-03 {R3, R8, R12, R13,
R16}, B2-04 {R4, R11, R15, R20}, B2-05 {T2, T5}, B2-06 {G1, G3, G8}, B2-07 {G2}. Left open by
decision: B2-08 {I2, I3}, B2-10 {P1, P2}, B3-08 {G9}, Hako {G10, G11}.

What the final pin carries, batch by batch:

- `1bfba90` (consumed as `d99a6d3`) closed X-05: R1, G6, G7, T3. B1 re-ran the six host tests that
  pin them; the fork cases are re-run at the pin here.
- `1299ec2` (B2-1) closed B2-01 and B2-02: R2, R6, R19, R7, R18. Its netns red/green is the
  evidence — the old pin fails the dynamic-address-set test and reports 1/12 nftables and 1/7
  iptables rules where the new tree reports 12/12 and 7/7. The same commit adopted upstream's
  `redirect_iptables.go`, which is where R8's conntrack rule and R16's reject reason entered the
  tree; B2-2 supplied their red/green and closed them.
- `8f17b1f` (B2-2) closed B2-03, B2-04 and B2-05: R3, R4, R12, R13, R11, R15, R20, T2, T5 (plus the
  two rows above). Forwarding, rp_filter, the monitor filter and the Darwin/Windows details all
  have an executed case in `证据-B2-2/`.
- `38588a5` (B2-3) closed B2-06 and B2-07: G1, G2, G3, G8. It is an ancestor of the pin
  (`54cbb006`) and the Hako merges sit on top, so those cases are inherited at their original tree; the same suites were re-run
  for this ledger.
- The seven open rows are not leftovers of scheduling: B2-08 looked at `ping/port.go` and recorded a
  reasoned non-adoption, B2-10 looked at the profile and poller items and found no baseline that
  would justify changing a default, B3-08 recorded `OpenUDPSession` as an upstream-sync item, and
  T02/T03 belong to Hako-TUN.

The state this replaces: before B2, the ledger's roll-up was "Closed 15 · B2 24 · B3 1 · Hako 2" and
its §3 defaulted every anchor to the B2-1 pin. Twenty of the 24 B2 rows are now closed with a
commit and a case; the remaining four are I2, I3 (B2-08), P1, P2 (B2-10), and the B3/Hako rows are
open by ownership.

---

## 5. The two documents this corrects

**sing-tun `FORK.md`.** The file in the pinned tree still describes the historical `sync/*` branches
(the "Changed files vs upstream base … no other file" claim), because the correction lives on the
unmerged fork branch `wt/b3-4-fork-notice` (`7ba0178`) and is not an ancestor of `b9fa95b`. That
branch's "Current state" text was written for an earlier pin, so neither version states the delta
this tree consumes. Merging or rewriting it is a fork-side action for the integrator; this ledger is
the authoritative statement: `586d2d0` is a 160-file tree delta from `f1dd9d4`, and the consumed pin
`499a8eb5a40f` is a 184-file delta from the same base.

**`KNOWLEDGE/BASELINE.md`.** Its 0.1.59 section describes tree tip `574533d3` and pin `586d2d0bc32f`,
and its sing-tun row says "零 Go 差异". The 2026-12-03 pointer correction under it was written
against an earlier pin: it names an earlier tree tip and pin, and its disposition split (closed 15 /
B2 24 / B3 1 / Hako 2) predates all three B2 batches. Both are superseded by §3 and §4 above. Per
the repository's rule that a development change does not refresh the knowledge base, only that
pointer exists; refreshing it is a separate maintenance operation.

---

## 6. Re-checking this ledger

`docs/fork/sing-tun-107-ledger-check.sh` is the mechanical check. It reads the pin from `go.mod` and
`release/source-lock.json`, resolves the fork repository (`SING_TUN_REPO`, `../sing-tun`,
`C:\Deepseek\sing-tun`), and fails when any of these drifts:

- the pin is not `499a8eb5a40f` in either `go.mod` or `release/source-lock.json` (pin moved → this
  ledger is stale and must be re-adjudicated);
- `git diff --shortstat f1dd9d4d8bb9 586d2d0` is not `160 files changed, 14452 insertions(+), 5518 deletions(-)`;
- `git diff --shortstat f1dd9d4d8bb9 <pin>` is not `184 files changed, 23148 insertions(+), 4004 deletions(-)`;
- `git diff --shortstat 586d2d0 <pin>` is not `92 files changed, 11372 insertions(+), 1162 deletions(-)`;
- `586d2d0`'s parent list no longer contains `f1dd9d4`, or the batch commits (`1299ec2`, `8f17b1f`,
  `38588a5`, `9eb6a66`, `d99a6d3`) are missing from the fork;
- this file no longer has 53 source rows or 42 item rows;
- the five final-status buckets are no longer 15 / 5 / 11 / 4 / 7, or an item row carries a status
  that is not one of the five tokens;
- any item's evidence anchor no longer resolves at the pin: each of the 42 rows has one literal
  symbol that must be found in its named file at `b9fa95b`, and the rows marked absent must still
  return nothing (that is the whole point of an absence being the evidence);
- this file contains the superseded pin or the superseded file counts again — the check fails on
  the old pin string and on the old pin-delta shortstat, so a partial rewrite cannot pass;
- the three deltas are no longer written in the prose a reader trusts, not only in the script.

The script exits 2, not 0, when the fork repository cannot be found: "I could not look" must never
read as "it is fine".

---

## 7. Not provable here

- **Kernel behaviour.** The redirect-rule and monitor cases were executed at the pin in a private
  netns (`证据-P1-1/final-pin-netns.log`), and the host cases in `证据-P1-1/final-pin-unit.log`.
  Forwarding and rp_filter (R3, R12, R13) are inherited from B2-2's netns run because
  `redirect_linux.go` is byte-identical at the pin, not re-executed here: that run needs a product
  binary built from the main repository.
- **End-to-end R8.** The conntrack rule is asserted at the rule level; a real half-open TCP pickup
  has no run at any pin.
- **Device / platform.** Android root auto-redirect and the device rules (B2-11), Windows weak-host
  send, macOS interface monitoring and iOS Network Extension cannot be run on this host.
- **Resolved service state.** T2 is proven at the command level (argv order against a fake
  `resolvectl`); the real systemd-resolved link state was not observed.
- **The B2-10 baseline.** P1 and P2 remain open because no fixed-load CPU/latency/allocation
  baseline exists; without it, changing a capacity default is a regression risk, not a fix.
- **The 53-row source itself.** The adjudication TSV is an external audit artifact
  (`.audit-kernel-0.1.58/mergereport/`); this ledger preserves its rows but cannot re-derive the
  decision column for rows that were not re-audited.
