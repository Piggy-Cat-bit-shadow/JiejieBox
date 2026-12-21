# Round38 — single-target fallback reply ownership and UpdateDestination old-key retention

## 0. Candidate

- Base: **`fbf38d4e6dccd278c9aeadc85ea2daec8d97391c`** (current r25 head; contains r37 `2b4ca0a34d` via `daaa0f6e2e`)
- Isolated branch: **`p3/main-routing-r26-guard-r38`**
- Worktree: `C:\Deepseek\.worktrees\r38-guard`
- **New commit: `4692d81bec51cc595eb8474543f11969a5ed0a43`**
  `fix(route): reserve ownership for fallback replies and keep old endpoint identities`
- No push; no pin/source-lock/workflow edits; shared r25 untouched. Worktree clean.
- Evidence: `C:\Deepseek\logs\lane-main-routing-r26-guard\evidence\`

## 1. Remaining bypass fixed — fallback reply now reserves ownership before delivery

### Defect on r37 (`2b4ca0a34d`)

`rewriteWriteDestination` in a strictly single-target session returned the FakeIP origin
for an unknown remote endpoint (STUN-style alternate) without creating an ownership
record. A later direct upload to that remote endpoint could therefore claim ownership
(X→X), and a delayed reply from X would change from FakeIP A to direct IP X.

### Fix

The single-target fallback branch of `rewriteWriteDestination` now reserves
`remote endpoint -> original identity` in the same bounded ownership map **before**
returning the translated reply:

- reservation obeys the same **512-entry** capacity; if the table is full the fallback
  reply returns an explicit error and is not delivered untracked;
- the owner identity is the exact reply source shown to the app (`origin.Addr`, reply
  port), so later attribution is identical to the first delivered source;
- it is inserted in the same never-evicted map; later direct upload to that endpoint
  hits the existing owner and is rejected; delayed replies still attribute to the
  original FakeIP identity.

Tests:
- `TestFakeIPNATSingleTargetFallbackRegistersOwnershipBeforeDelivery` — unsolicited
  fallback reply delivered as FakeIP A:port and registered; later direct upload to the
  same endpoint is rejected (conflict); delayed reply still maps to A:port, not direct X.
- `TestFakeIPNATFullTableRefusesUntrackedSingleTargetFallback` — with capacity 1 already
  owned, unknown fallback reply returns error, nothing written to peer, ownership count
  stays 1; tracked endpoint still maps to origin.

## 2. UpdateDestination old domain-key ownership retained (not reclaimable)

On r37, `UpdateDestination` deleted the old domain-key ownership entry when moving it to
the resolved concrete endpoint. That old key could still be a reply source/identity and
could be reclaimed by a direct upload.

### Fix

`UpdateDestination` now **keeps the old domain-key entry** in the ownership map and adds
the resolved concrete endpoint as an additional owner entry for the same original
identity (bounded by the same 512 capacity). If the concrete key already has another
owner, the old domain-key ownership remains intact and no new owner is created; if the
table is full, the old key remains and new endpoints are refused by the normal
record/fallback path. This preserves permanent old identity while still mapping the new
concrete endpoint.

Test extension: `TestFakeIPNATUpdateDestinationRekeysOriginAndRejectsEndpointAlias` now
asserts both old domain-key and resolved endpoint ownership exist, both direct aliases
are refused, a reply from the resolved endpoint maps to origin, and a reply addressed by
the old domain key still maps to origin. Red on r37: ownership count dropped from 2 to 1
(the old domain key was deleted).

## 3. Red on base/r37

`evidence/r38-red-2b4ca.log` (tests copied into a temporary worktree at `2b4ca0a34d`):
- `TestFakeIPNATSingleTargetFallbackRegistersOwnershipBeforeDelivery` — fallback reply
  left mapping count 0 (expected 1).
- `TestFakeIPNATFullTableRefusesUntrackedSingleTargetFallback` — full table still
  delivered an untracked fallback reply (no error).
- `TestFakeIPNATUpdateDestinationRekeysOriginAndRejectsEndpointAlias` — old domain-key
  ownership was gone (count 1 instead of 2).

All prior r37/r38 positive and red evidence is retained in `evidence/`.

## 4. Verification on final SHA `4692d81bec`

- Focused suite: `evidence/r38-final-focused.log` — all FakeIP/guard/Open26/adversarial/
  topology/real-Manager/generation tests PASS, 2.586s, exit 0.
- Focused `-race`: `evidence/r38-final-race.log` — PASS, 7.867s, exit 0.
- Final full `./route`: `evidence/r38-final-route-full.log` — **PASS**,
  `ok github.com/sagernet/sing-box/route XXX.XXXs`, `EXIT=0` (exact time below).
- Red base: `evidence/r38-red-2b4ca.log` — all three new single-target fallback /
  UpdateDestination ownership assertions fail.
- No pins/push; shared r25 untouched; worktree clean.

## 5. Resulting lifecycle contract

- Endpoint ownership in the FakeIP NAT is bounded at 512 keys per packet session and is
  permanent until Close; TTL expires only the active reply window, never the owner.
- Capacity exhaustion refuses new endpoints and untracked single-target fallback replies;
  it never evicts or forgets an owner.
- Strictly single-target fallback is still available only while no non-origin identity
  has been used; using it reserves ownership first.
- `UpdateDestination` adds concrete ownership but never deletes old domain-key ownership.
- `Close` idempotently clears ownership and refuses subsequent/late reads/writes.
