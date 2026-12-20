# Round36 — OPEN26 FakeIP reply attribution and outbound-generation contract

## 0. Candidate

- Base: **`b7fd40303019ea717819449411c56c0df97557cb`** (main early-batch candidate; includes the b332 guard work)
- Isolated branch: **`p3/main-routing-r26-guard-r36`**
- Worktree: `C:\Deepseek\.worktrees\r36-guard`
- **New commit: `a71ed32695e16d3b2afdceb3e4374c92e8b0388b`** (amended from `4288853fed47dfeedda4be2d0724f12d4b8e03bf` with the UpdateDestination conflict safety check + regression test)
  `fix(route): attribute FakeIP replies per endpoint and pin outbound generation`
- No push; no pin/source-lock/workflow changes; shared r25 worktree untouched.
- Evidence: `C:\Deepseek\logs\lane-main-routing-r26-guard\evidence\`

The original isolated branch `p3/main-routing-r26-guard` has the same product commit as
`79cdbfd8ef` on its old a373 base. The final candidate is the cherry-pick onto b7fd in
the r36 worktree above.

## 1. FakeIP reply attribution — replaced IP-only directness with bounded endpoint attribution

### Root redesign

Removed the IP-only `directDestinations` map and the session-origin/session-observer
reply heuristic from the guarded path.

- **Guard read attribution:** `packetDestinationGuard.ReadPacket` now records
  `lastReadOriginalDestination` — the destination the application actually addressed
  (FakeIP A:port, direct IP:port, …) before the guard translated it to the authorised
  concrete endpoint. `LastReadOriginalDestination()` is the per-read observer installed
  by `routePacketConnection` on the outer FakeIP NAT when a guard exists. The previous
  `LastReadFakeIPOrigin`/session-level observer is no longer used by `fakeIPNATPacketConn`.
- **Return map:** `fakeIPNATPacketConn` owns a bounded LRU of
  `actual remote endpoint (address + port) -> original request identity (full
  M.Socksaddr)` entries. Every upload read path records its own entry:
  - guarded path: guard returns concrete X and observer supplies original A/direct;
  - non-guard path: the wrapper sees the original before its legacy FakeIP→destination
    transform; after `UpdateDestination` the origin's domain entries are re-keyed to the
    resolved concrete endpoint.
  The read paths covered are `ReadPacket`, `ReadFrom`, `WaitReadPacket`,
  `WaitReadPackets`, `WaitReadConnectedPackets`; write paths are `WritePacket`, `WriteTo`,
  and the packet batch writer.
- **Reply attribution:** `rewriteWriteDestination` looks up the actual remote endpoint
  and returns its exact original identity. FakeIP A and direct IP sharing the same IP
  but different ports are distinct endpoint keys; interleaved FakeIP A/B are distinct
  original identities; the old session `c.origin` is not used to guess when a mapping
  exists.
- **Conflict = explicit rejection:** if an endpoint already belongs to another original
  identity (two FakeIPs resolving to the exact same IP:port, or a direct IP request to an
  endpoint already owned by a FakeIP request), `recordReturnMapping` refuses the new
  upload before the outbound sees it. The first mapping is not overwritten. After
  `UpdateDestination`, a conflict is retained as a tombstone and replies for that
  endpoint are refused rather than attributed.
- **Bounded/lifecycle:** capacity **512** shared LRU entries per session, idle TTL
  **2 minutes**, pruned on access, LRU eviction on overflow, and full clear on `Close`.
  An evicted/expired endpoint is never guessed back to the session origin when the
  session has used any non-origin identity; its reply is refused. The only remaining
  legacy fallback is for a single-target session that has never used a non-origin
  identity (preserves existing unsolicited/foreign-source FakeIP behavior).
- **Ordinary paths:** existing FakeIP single-target tests (`fakeip_conn_test.go`) pass,
  including the direct-source exception; new tests exercise the actual waiter and batch
  reader/writer entry points.

### Required tests and behavior

New tests:
- `TestFakeIPReturnMappingFakeIPAndDirectIPSameAddressDifferentPorts` — session sends
  FakeIP A → concrete X; then direct X on a different port; then FakeIP A again. All
  three replies carry the correct original source (the third is the reviewer's exact
  counterexample).
- `TestFakeIPReturnMappingTwoFakeIPsInterleaved` — FakeIP A and B (same resolved IP,
  different ports) interleaved; each reply attributes to its own FakeIP.
- `TestFakeIPReturnMappingSameRemoteEndpointAliasConflictIsRejected` — two FakeIPs map
  to the same exact remote endpoint; the second upload is explicitly rejected and no
  reply/leak occurs (first reply already correct).
- `TestFakeIPNATReturnMapBoundedTTLAndCloseReclaims` — 576 distinct endpoints → map stays
  at 512, oldest evicted reply is refused, recent endpoint maps; advancing the wrapper
  clock past the TTL prunes the entry and refuses its reply; `Close()` clears the map.
- `TestFakeIPNATSingleTargetWaiterAndBatchPaths` — single-target `WaitReadPacket` and
  batch `WaitReadPackets` + `WritePacketBatch` both preserve the original source mapping.
- `TestFakeIPNATUpdateDestinationRekeysOriginAndRejectsEndpointAlias` — after an origin
  upload and `UpdateDestination`, its domain-keyed attribution is re-keyed to the resolved
  endpoint; a direct request to that exact endpoint is refused and the original FakeIP
  identity still owns the reply mapping.
- Existing R35 `TestPacketDestinationGuardFakeIPReplyNATBidirectional` continues to pass.

Red on b7fd (the old IP-only map/session-origin/session-observer code):
`evidence/r36-red-b7fd.log`:
- same-address/different-ports: third FakeIP reply was sourced from concrete
  `127.0.0.1` instead of FakeIP `198.18.0.7`;
- two FakeIPs interleaved: second FakeIP reply came from concrete IP;
- alias conflict: no explicit rejection (upload was delivered);
- generation receiver test: old receiver count became 2 instead of 1.

## 2. Outbound generation contract — chosen fail-closed contract

**Contract chosen: a live packet session is pinned to the exact outbound generation
objects that established its handler. Same-tag provider replacement does not retarget
that session, and it does not expand the old generation's authority to new per-datagram
destinations.**

- `compareSessionOutbound` still compares tags/chain shape, and now additionally requires
  the resolved chain object at every position to be pointer-identical to
  `sessionChainObjects[index]` (the objects bound when the session was created).
- The outbound-topology stamp (selector revision, manager per-tag pointer, default
  pointer) still invalidates the authorization cache on replacement. Re-evaluation then
  selects the new object pointer, fails the generation identity check, and the guard
  drops the datagram.
- Already-dispatched datagrams that were already handed to the old outbound handler are
  not recalled. The old handler remains alive only while its existing session/lease is
  held; the next datagram in that session is refused. New sessions use the new
  generation.
- `TestPacketDestinationGuardGenerationPinnedToOldOutboundReceiver` uses the real
  production `adapter/outbound.Manager.Create`/`ReplaceOwned` path and two real loopback
  UDP receivers. First datagram reaches old receiver (old count 1); after same-tag
  replacement of the outbound object, a new per-datagram destination must not reach
  either the old receiver (stays 1) or the new receiver (0). On b7fd the old receiver
  count became 2 (`evidence/r36-red-b7fd.log`), demonstrating the old tag-only comparison.

## 3. Verification on final SHA `4288853fed`

- Focused suite: `evidence/r36-final-focused.log` — all FakeIP/guard/Open26/adversarial/
  topology/real-Manager/generation receiver tests PASS, 2.630s, exit 0.
- Focused `-race`: `evidence/r36-final-race.log` — PASS, 7.533s, exit 0.
- Final full `./route`: `evidence/r36-final-route-full.log` — **PASS**,
  `ok github.com/sagernet/sing-box/route 471.394s`, `EXIT=0`.
- Earlier Round35 benchmark remains valid for the unchanged rule-stamp optimization:
  cache-hit steady state ~189–230 ns and 64 B/4 allocs for 100–5000 rules; the
  FakeIP/generation changes do not touch the stamp hot path.
- No pin/push; r25 shared worktree untouched; final worktree clean after commit.

### Withdrawn earlier boundary

The previous Round35 report said FakeIP reply-NAT for pinned concrete addresses was
covered only by one session-level observer. Round36 replaces that mechanism entirely;
session origin is no longer the attribution key and the IP-only `directDestinations`
map is gone.
