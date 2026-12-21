# Round37 — FakeIP endpoint ownership lifecycle and multi-target fallback closure

## 0. Candidate

- Base: **`0ae08950830ec0a978758b6b6b98a02ac0cb49eb`** (current r25 head; contains a71ed via `cf167c270b`)
- Isolated branch: **`p3/main-routing-r26-guard-r37`**
- Worktree: `C:\Deepseek\.worktrees\r37-guard`
- **New commit: `2b4ca0a34deb88580363f43cc9c6811c26999810`**
  `fix(route): keep FakeIP endpoint ownership for the session lifetime`
- No push; no pin/source-lock/workflow changes; shared r25 untouched. Worktree clean.
- Evidence: `C:\Deepseek\logs\lane-main-routing-r26-guard\evidence\`

## 1. HIGH `(1)` — TTL/LRU no longer deletes endpoint ownership

### Root lifecycle state

The FakeIP NAT's return attribution was changed from an evictable TTL/LRU cache into a
**session-lifetime ownership table**:

- Map key: **actual remote endpoint** (normalised IPv4/IPv6 address + port via `cacheKey`).
- Value: **original request identity** (full `M.Socksaddr`: FakeIP placeholder endpoint or
  direct IP endpoint) plus an active-reply deadline and a conflict tombstone flag.
- **Ownership is permanent for the packet-session lifetime.** TTL expiry removes neither the
  record nor its original identity; LRU/eviction is gone. A late response from an expired
  endpoint is refused (active window expired) but the endpoint remains owned by its
  original identity. The same original identity may re-open its own active window.
- **Capacity is a hard refusal point, not an eviction trigger.** The table is capped at 512
  distinct remote endpoints per session. Once full, a new endpoint returns an explicit
  error from `recordReturnMapping` (the guarded FakeIP read path fails/closes the session);
  existing owners remain intact. This is the bounded fail-closed alternative to an
  unbounded ownership history or an evictable identity map.
- **No separate history map.** The bounded ownership map itself carries the tombstones for
  expired/conflicted endpoints; `Close` clears it.
- `Close` is idempotent: it sets a `closed` flag and clears the table under
  `returnAccess`, closes the inner conn only once, and late/in-flight reads cannot rebuild
  ownership (`recordReturnMapping` checks `closed` under the same lock); late writes are
  refused before any fallback. `UpdateDestination` also checks `closed` and does not rekey
  after close.

### Red on a71ed (`evidence/r37-red-a71ed.log`)

- Capacity full: a new endpoint was accepted via eviction (test expected refusal; got
  `nil`), and an earlier owner could be re-claimed.
- TTL expiry: ownership count dropped to 0; another identity could claim the endpoint.
- Multi-target fallback: unknown reply from the initial resolved endpoint was mapped back
  to the FakeIP origin (test expected error; got `nil`).
- Close + late in-flight read: read succeeded and rebuilt attribution after `Close`.

### Green tests

`route/fakeip_return_attribution_test.go`:
- `TestFakeIPNATReturnMapBoundedOwnershipTTLAndClose`
  — 512 endpoints accepted, 513th/576th new endpoint refused without eviction; first owner
  still maps; TTL expiry leaves ownership count 1 but expires active reply; original owner
  can refresh, `Close` clears and closes.
- `TestFakeIPNATOwnershipCannotBeReclaimedAfterTTLOrCapacity`
  — capacity-full and TTL-expired endpoint cannot be re-claimed by another FakeIP identity;
  late reply is refused (not rewritten to B); original owner can refresh and still gets
  its own identity.
- Existing positive tests remain green (same-IP/different-port, interleaved FakeIPs,
  alias-conflict rejection, UpdateDestination rekey conflict, waiter/batch paths, R35/R36
  bidirectional FakeIP test, generation receiver test).

## 2. HIGH `(2)` — multi-target unknown/expired endpoint fallback removed

`rewriteWriteDestination` now has only one fallback condition:
`origin valid && !hasNonOriginRequest` — a strictly single-target FakeIP session that has
never used any non-origin identity. The previous extra predicate
`c.destination.Addr.IsValid() && destination.Addr == c.destination.Addr && destination.Port == c.destination.Port`
is deleted entirely. Once any non-origin identity is seen (another FakeIP, direct IP, etc),
unknown, expired, or refused endpoints always return an error; `UpdateDestination` only
updates the single-target origin destination/rekeys origin entries and does not re-enable
fallback.

Test: `TestFakeIPNATMultiTargetNeverFallsBackToOriginForUnknownOrExpiredEndpoint` —
after a direct upload to another endpoint, an unknown reply from the initial resolved
endpoint must error; a direct mapping to that resolved endpoint, once its active window
expires, must also error (not be attributed to the FakeIP origin). Red on a71ed got nil
for the first unknown case.

## 3. Close race/counter

`TestFakeIPNATClosePreventsLateReadFromRebuildingAttribution` uses a blocking real packet
peer: a read is in flight, `Close` runs (owned state cleared), the read later completes
and must be refused; ownership count remains zero; second `Close` is idempotent and does
not call the underlying close twice; late `WritePacket` in closed state returns an error
and does not write to the peer. Red on a71ed: in-flight read succeeded and rebuilt map.

## 4. Verification on final SHA `2b4ca0a34d`

- Focused suite: `evidence/r37-final-focused.log` — all FakeIP/guard/Open26/adversarial/
  topology/real-Manager/generation tests PASS, 2.724s, exit 0.
- Focused `-race`: `evidence/r37-final-race.log` — PASS, 7.837s, exit 0.
- Final full `./route`: `evidence/r37-final-route-full.log` — **PASS**,
  `ok github.com/sagernet/sing-box/route 471.023s`, `EXIT=0`.
- Red a71ed: `evidence/r37-red-a71ed.log` — all new lifecycle/fallback/close scenarios fail.
- Earlier Round35 benchmark remains valid for the unchanged rule-stamp optimization
  (cache-hit steady state ~189–230 ns, 64 B/4 allocs up to 5,000 rules).
- No pin/push; shared r25 untouched; final worktree clean.

## 5. Contract summary added to code

- Packet session remains generation-pinned to the exact outbound chain objects (from R36).
- FakeIP endpoint ownership is bounded (512 endpoints/session) and permanent until session
  Close; TTL only expires the active reply window, never identity ownership.
- Capacity exhaustion refuses new endpoints rather than reclaiming old identity.
- Multi-target mode has no origin fallback for unknown/expired endpoints.
