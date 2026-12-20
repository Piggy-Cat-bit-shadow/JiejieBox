# Round35 combination validation — OPEN26 packet-destination guard

## 0. Candidate

- Isolated branch/worktree: `p3/main-routing-r26-guard` at `C:\Deepseek\.worktrees\p3-main-routing-r26-guard`
- Base: **`a37347ecd83f3d7ddaa3c89de9375e2c2f6de8c6`** (current r25 head with protocol batch + guard merge `803914e4d3`)
- **New commit: `b33241fe5deaf627da508b231deb634043ef8854`**
  `fix(route): close guard combo-validation gaps and cache stamps`
  (amended test-only from `39bcc7b4ad`; product diff unchanged)
- No push; no pin/source-lock/workflow changes. Worktree clean after commit.
- Evidence directory: `C:\Deepseek\logs\lane-main-routing-r26-guard\evidence\`

## 1. What was found by the required combination validation

Three real gaps were found and fixed; the read-waiter/batch-copy check found no bug; the
large-rule stamp traversal was measured and was not acceptable, so it was optimized.

### 1.1 FakeIP + reply NAT bidirectional data flow — **bug found, fixed**

**Symptom (red on a373):** a real TUN-shaped FakeIP packet flow through the guard used the
FakeIP store to map `198.18.0.5` → `fakeip-guard.example`, the guard resolved/pinned the
dial address to `127.0.0.1`, sent the packet to a real loopback UDP echo server and received
the echo. The reply reached the app with source `127.0.0.1` (the concrete server address)
instead of source `198.18.0.5` (the placeholder the app addressed).

**Root cause:** the guard correctly returns the concrete pinned address for the domain, but
the outer `fakeIPNATPacketConn` saw that concrete address as an address the app had
addressed directly, recorded it in `directDestinations`, and therefore did not rewrite the
reply source back to the FakeIP origin.

**Fix:**
- `packetDestinationGuard` records the original FakeIP placeholder (`lastFakeIPOrigin` /
  assessment / cache entry). It is propagated through the default-DNS evidence retry.
- `LastReadFakeIPOrigin()` tells the outer FakeIP reply NAT that the just-authorised read
  was a FakeIP placeholder mapped to a domain and pinned to a concrete address.
- `fakeIPNATPacketConn` has a read-origin observer. A guard-pinned FakeIP read is passed to
  the outbound as the concrete address but is **not** entered into `directDestinations`, so
  `rewriteWriteDestination` maps its reply back to `c.origin`.
- `routePacketConnection` wires the guard pointer into the FakeIP NAT wrapper after the
  trackers are wrapped. Existing direct-address full-cone behavior and FakeIP unit tests are
  unchanged when no observer is installed.

**Test:** `TestPacketDestinationGuardFakeIPReplyNATBidirectional` in
`route/packet_destination_guard_fakeip_e2e_test.go`.
It drives production `routePacketConnection` with `InboundType=tun`, `UoTDatagramDestinations`,
the existing FakeIP store/transport fixture, a real UDP echo server, and a bidirectional
in-memory app-side packet conn. It asserts the echo payload and reply source = FakeIP.
- Red a373: `evidence/r35-validation-red-a373.log` (reply source 127.0.0.1 != 198.18.0.5).
- Green b332: included in `evidence/r35-final-targeted-tests.log`.

### 1.2 Selector switch and provider same-tag generation change — **bug found, fixed**

**Symptom (red on a373):** after a cache-hit authorization for a domain,
- a selector switching `A -> B` still returned `permitted=true` from the cached entry;
- replacing the outbound object behind the same tag (`provider` style) also still returned
  the cached `permitted=true`, even when the DNS answer had changed to a rejected address.

**Root cause:** the decision stamp included rule + DNS generations but not outbound topology
state. `authorize` returned the cached destination before any current chain comparison.

**Fix:** `packetDestinationGuardStamp.outboundStamp` is computed from:
- session chain object identities and their `DialPathRevision()` if implemented (the real
  `protocol/group.Selector` implements `DialPathRevision()` and advances it on a switch or a
  provider refresh that changes the selected object);
- pointer identity of the current `router.outbound.Outbound(tag)` for each session chain tag
  (detects a provider replacing an object under the same tag, including a real
  `adapter/outbound.Manager.ReplaceOwned` publication);
- pointer identity of the current default outbound.

Any change invalidates the cache entry and forces a fresh rule walk/outbound-chain compare.
A selector switch to a different member is rejected against the session's fixed chain;
a same-tag provider refresh is re-authorised from the fresh policy rather than served from
the old stamp.

**Tests:**
- `TestPacketDestinationGuardSelectorSwitchInvalidatesCachedAuthorization` (selector stub
  with real `DialPathRevision` contract; red a373, green b332).
- `TestPacketDestinationGuardProviderSameTagGenerationInvalidatesCache` (map-backed manager
  pointer replacement; red a373, green b332).
- `TestPacketDestinationGuardProviderRealManagerSameTagReplacementInvalidatesCache` — uses
  the real production `adapter/outbound.Manager`, `Create`, and `ReplaceOwned` under the same
  tag; asserts old/new object identity differs and cache is invalidated; red on a373
  (`evidence/r35-real-manager-provider-red-a373.log`), green on b332.

### 1.3 Read waiter and batch copy actual entry paths — **no bug found**

Tests in `route/packet_destination_guard_copy_paths_test.go` (`TestPacketDestinationGuardActualCopyWaiterPathsDoNotBypass`):
- Poison positive controls implement the real `N.PacketReadWaiter` / `N.PacketBatchReadWaiter`
  surfaces and return a forbidden destination directly from their waiter. Calling the real
  `bufio.CopyPacket` on the **unguarded** source delivers that poison packet and increments
  the waiter counters — proving the fixture would bypass a guard that exposed those surfaces.
- Guarded source through the real `bufio.CopyPacket` (read-waiter case) and
  `bufio.CopyPacketWithCounters` (route copy-loop entry; batch-reader case):
  - the guard hides both waiter creators; `CreatePacketReadWaiter` /
    `CreatePacketBatchReadWaiter` fall back;
  - the allowed datagram is delivered; the forbidden datagram is dropped;
  - the underlying poison waiter counters are 0 and no batch writer call occurs for the
    guarded path.
- This test passes on a373 too (the guard already embedded the narrow `N.PacketConn`).
  No production change was needed for this item.

### 1.4 Large-rule-set per-packet stamp overhead — **measured, not acceptable; fixed**

**Methodology:** Windows 11 x64, AMD Ryzen 7 4800H (16 logical CPUs), `CGO_ENABLED=0`,
Windows release tags, `go test -tags ... -run '^$' -bench '^BenchmarkPacketDestinationGuardCacheHitRules$' -benchmem -benchtime=500ms -count=5 ./route`.
Benchmark uses a fixed guard clock so the 1s decision TTL cannot turn a repeat into a miss,
primes the cache once, then measures steady-state cache-hit `permits` for a fixed IP
destination with rule slices of 0/100/1000/5000 rules (each rule has a real compiled
`RuleActionRoute`; the pre-fix code fingerprinted every rule + action string on every call).

**Before (`a373`, `evidence/r35-bench-before-a373-final.log`), median of 5:**

| rules | ns/op | B/op | allocs/op |
|---:|---:|---:|---:|
| 0 | 165.5 | 40 | 3 |
| 100 | 23,114 | 4,040 | 303 |
| 1,000 | 224,294 | 40,040 | 3,003 |
| 5,000 | 1,174,184 | 200,041 | 15,003 |

**After (`b332`, `evidence/r35-bench-after-final.log`), median of 5:**

| rules | ns/op | B/op | allocs/op |
|---:|---:|---:|---:|
| 0 | 189.1 | 40 | 3 |
| 100 | 221.7 | 64 | 4 |
| 1,000 | 225.6 | 64 | 4 |
| 5,000 | 229.9 | 64 | 4 |

Ratio (median): 100 rules **~104x**; 1,000 rules **~994x**; 5,000 rules **~5,107x**.
Per-packet steady-state overhead is now ~0.22–0.23 microseconds and essentially flat to
5,000 rules (~+40 ns vs 0 rules); pre-fix it was linear and reached 1.17 ms/packet at
5,000 rules. The 0-rule case is ~24 ns (14%) slower due to clock + cache identity check;
accepted for the massive large-rule improvement.

**Fix:** `Router` caches the O(rules) rule/action fingerprint in
`packetGuardRuleStampCache`, keyed by `packetGuardEpoch` +
`reflect.ValueOf(r.rules).Pointer()` + length, with a 1s expiry. The epoch advances on
rule-set callbacks/`ResetNetwork`; a new slice (tests or config publication) changes the
data pointer/length and is detected immediately. In-place mutation with the same slice
pointer and no callback is bounded by the same 1s TTL as the decision memo itself (same
previously disclosed boundary). Unchanged guards continue to recompute after the stamp
cache expires. The perf helper is in `route/packet_destination_guard_bench_test.go`.

## 2. Verification

- **Red baseline a373**: `evidence/r35-validation-red-a373.log` — FakeIP reply-NAT,
  selector switch, provider same-tag generation fail; copy-path suite passes;
  `evidence/r35-real-manager-provider-red-a373.log` adds the real Manager replacement red.
- **Green final b332 focused**: `evidence/r35-final-targeted-tests.log` — all guard/Open26/
  adversarial/FakeIP/copy/topology/real-Manager tests PASS (exit 0, 2.497s).
- **Green final race**: `evidence/r35-final-race.log` — same set under `-race` PASS
  (7.992s, exit 0).
- **Final full route** on b332: `evidence/r35-final-route-full.log` — **PASS**,
  `ok github.com/sagernet/sing-box/route 460.406s`, exit 0.
- Earlier Round33/34 red/green evidence remains in the same directory; all prior guard
  tests continue to pass.

## 3. Declared boundaries (unchanged / nonblocking)

- Remote-resolving outbounds still receive locally pinned IPs for guarded domain datagrams
  (the security binding requires the actual sent address; this is a deliberate behavior
  change documented in the Round33 report).
- Same-policy in-place rule/action mutation with no callback is bounded by the decision TTL
  (1s); the stamp cache uses the same TTL.
- Fixed-outbound session policy remains all-or-nothing on mixed candidate sets (documented
  and accepted in earlier reviews).
- Per-packet rule *walking on cache miss* remains O(rules) as ordinary route policy; the
  measured optimization removes the per-cache-hit O(rules) stamp traversal.
- No OS-level TUN/netfilter device test was added; the FakeIP path is exercised through
  production `routePacketConnection` with real loopback UDP sockets and the existing FakeIP
  store/transport fixtures.
