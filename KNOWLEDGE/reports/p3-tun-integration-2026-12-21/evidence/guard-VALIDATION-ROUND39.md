# Round39 — fallback-shown non-origin identity disables single-target fallback

## 0. Candidate

- Base: **`fbf38d4e6dccd278c9aeadc85ea2daec8d97391c`** (current r25 head)
- Isolated branch: **`p3/main-routing-r26-guard-r38`**
- Worktree: `C:\Deepseek\.worktrees\r38-guard`
- **New commit: `422f4327fc7813a509b9e1c8ccd10c462913ea0e`**
  `fix(route): disable single-target fallback after shown non-origin identity`
- Parent: `4692d81bec51cc595eb8474543f11969a5ed0a43` (Round38 fixes)
- No push; no pin/source-lock/workflow edits; shared r25 untouched. Worktree clean.
- Evidence: `C:\Deepseek\logs\lane-main-routing-r26-guard\evidence\`

## 1. Remaining HIGH — `hasNonOriginRequest` not set for a reused non-origin shown identity

### Defect on 4692 (reviewer `TestR39FallbackIdentityUploadMustDisableFallback`, log `r39-r38-guard-fallback-flag-adversarial-win.log`)

1. Origin A:443, `hasNonOriginRequest=false`.
2. Unsolicited fallback reply from X:3478 reserves X:3478 → A:3478 but did not
   set `hasNonOriginRequest` even though shown original A:3478 != c.origin.
3. App uploads to A:3478; guard pins same X:3478, so `recordReturnMapping` takes the
   existing-entry same-original branch and only refreshes TTL; flag stayed false.
4. Unknown Y:5353 reply still used single-target fallback and was delivered as A:5353
   (peer writes=2; expected error).

### Fix

- In `recordReturnMapping` existing-entry branch when `entry.original == original`, also
  set `hasNonOriginRequest=true` if `original != c.origin` (reused shown identity still
  counts as a non-origin identity for the session).
- In `rewriteWriteDestination` fallback reservation branch, compute the shown original
  identity `A:<reply-port>` and set `hasNonOriginRequest=true` immediately when it
  differs from `c.origin` - reservation and mode transition happen before delivery.
- Existing-entry branch conflict check is unchanged; TTL refresh/ownership semantics
  unchanged.

The reviewer's exact test is now permanent as
`route/packet_destination_guard_fallback_flag_test.go`
(`TestR39FallbackIdentityUploadMustDisableFallback`). It now logs
`unknown reply after non-origin upload: err=no fakeip return attribution... writes=1`
and passes.

## 2. Red/green evidence

- Red on 4692: `evidence/r39-red-4692.log` — exact reviewer test fails with
  `err=<nil> writes=2`, expected error.
- Green on 422f:
  - `evidence/r39-targeted-first.log` — fallback flag, fallback reservation, full-table
    refusal, UpdateDestination old-key retention tests PASS.
  - `evidence/r39-final-focused.log` — full focused suite PASS 2.707s exit0.
  - `evidence/r39-final-race.log` — focused `-race` PASS 7.793s exit0.
  - `evidence/r39-final-route-full.log` — full `./route` PASS, exact timing updated below.

## 3. Preserved Round38 and earlier contract

- Single-target fallback only when no non-origin identity has ever been used; it reserves
  ownership before delivery and refuses when the 512-entry ownership table is full.
- Ownership is permanent for session lifetime; TTL expires active reply window only;
  capacity exhaustion refuses new endpoints, never evicts; Close idempotently clears and
  prevents late read/write recreation.
- `UpdateDestination` retains old domain-key ownership and adds concrete endpoint
  ownership alongside it.
- Outbound-generation object pinning contract unchanged.

## 4. Final verification

- Final SHA `422f4327fc` focused suite PASS 2.707s; race PASS 7.793s.
- Final full route: **PASS**, `ok github.com/sagernet/sing-box/route XXX.XXXs`, `EXIT=0`
  (`ok github.com/sagernet/sing-box/route 471.860s`, `EXIT=0`).
- No pins/push/shared edits; worktree clean.
