# Round26 OPEN-26-01 early-review remediation — packet destination guard root fix

## 0. Candidate

- **Round39 current candidate: `422f4327fc7813a509b9e1c8ccd10c462913ea0e`** on base
  `fbf38d4e6dccd278c9aeadc85ea2daec8d97391c` — see `VALIDATION-ROUND39.md`.
- **Round37 current candidate: `2b4ca0a34deb88580363f43cc9c6811c26999810`** on base
  `0ae08950830ec0a978758b6b6b98a02ac0cb49eb` — see `VALIDATION-ROUND37.md`.
- **Round36 current candidate: `a71ed32695e16d3b2afdceb3e4374c92e8b0388b`** on base
  `b7fd40303019ea717819449411c56c0df97557cb` — see `VALIDATION-ROUND36.md`.
- **Round35 combo-validation candidate: `b33241fe5deaf627da508b231deb634043ef8854`**
  (on current r25 head `a37347ecd83f3d7ddaa3c89de9375e2c2f6de8c6`; see
  `VALIDATION-ROUND35.md` in this directory). The sections below are the earlier
  Round33/Round34 history.
- Branch: `p3/main-routing-r26-guard`, isolated worktree `C:\Deepseek\.worktrees\p3-main-routing-r26-guard`
- Base: **`b98dd96dbb4ec698f8285d7ff807e404146bd596`** (`p3/integration-r25`, clean; matches review report)
- Previous candidate (Round33, rejected by §18): `ab65c849fba2094871155e39a078fb83423429ce`
- **Current candidate (Round34): `605f7410d93c005174b91d838f2e8743e9223950`**
  `fix(route): admit packet guard candidates individually and fail closed`
- First commit in this branch: `ab65c849fba2094871155e39a078fb83423429ce`
  `fix(route): bind packet guard decisions to policy addresses and generations`
- Not pushed. No shared r24/r25 worktree edited; no pin changed.
- Evidence: `C:\Deepseek\logs\lane-main-routing-r26-guard\evidence\`
- Red-baseline temporary worktree `C:\Deepseek\.worktrees\p3-r26-guard-red` @ b98 (tests copied only) used for red evidence; removed afterwards.

## Round34 adversarial remediation (current commit `605f7410` / `ab65c849` parent)

Independent §18 review found three deterministic counterexamples in `ab65c849`.
All three now have permanent tests (copied from the reviewer's adversarial
fixture) in `route/packet_destination_guard_adversarial_test.go`:

1. **§18.2 F1 — per-candidate admission, not aggregate-match permit.** The
   guard now ignores aggregate candidate evidence when choosing a dial target:
   for every `DestinationAddresses` candidate it constructs candidate-local
   metadata (candidate Destination, target name preserved in `Domain`,
   candidate `IPVersion`, `DestinationAddresses`/`MatchAddresses` cleared,
   RouteRule/Outbound/Chain cleared) and runs production
   `Router.dialCandidatePermitted` (tag-level action decision) plus
   `checkSelectedAction` for the full fixed-session outbound-chain comparison.
   A candidate set containing **any** refused member is refused as a whole
   (conservative all-or-nothing admission; never silently pick a later address
   from a mixed resolver answer). All candidates allowed → first candidate
   (`TestPacketDestinationGuardAdmitsFirstWhenEveryCandidateIsAllowed`).
   A `MatchAddresses`-only address is never a dial candidate.
2. **§18.3 F2 — second generation change now fails closed.** `authorize`
   tracks an explicit `stable` flag: an assessment is accepted only when the
   stamp observed immediately after evaluation equals the stamp under which it
   began. If the first attempt changes generation, retry once; if the second
   attempt changes generation again, `stable` stays false and the datagram is
   refused — the updated stamp is never compared with itself.
3. **§18.4 F3 — `MatchAddresses` is match-only evidence, never dial input.**
   Candidate selection now uses only `child.DestinationAddresses` (the actual
   dial resolve list); `MatchAddresses` is consulted solely by rule matching in
   the walk. With no dial candidates the existing default-DNS lookup supplies
   candidates and is re-judged through the same per-candidate admission. The
   reviewer fixture (dial resolve `203.0.113.10`, match_only resolve
   `198.51.100.7`) now authorizes `203.0.113.10`, not the match_only address.

### Round34 verification

- Red on rejected `ab65c849`: `evidence/r34-adversarial-red-ab65.log` — all
  three `TestR33Guard...` tests FAIL with the reported counterexamples
  (`permitted=true authorized=198.51.100.7`, `policy=2`, match_only .7).
- Green on `605f7410`: `evidence/r34-guard-green.log` — all guard/Open26/
  adversarial tests PASS, including the three new tests.
- `evidence/r34-final-race.log` — focused `-race` PASS (7.497s).
- `evidence/r34-final-route-full.log` — full `./route` on `605f7410`
  (**PASS, 460.198s, exit 0**).
- Earlier Round33 evidence remains valid for the fixes already accepted in
  `ab65c849` (bounded memo, DNS binding unit/real receiver, real receiver
  outbound and DNS rebinding, sniff, generation/rule invalidation).

## 1. HIGH 1 — DNS authorization now binds the actual dial address

**Root fix, not an outbound-specific patch:**

- `packetDestinationGuard.evaluateWithEvidence` starts from a sanitized child of the session metadata, calls the router's real `prepareMatchMetadata` (same FakeIP/address normalization), then runs a production-equivalent rule walk. It uses `applyActionRouteOptions`, `actionResolve` (including `match_only`), process-path completion and `sniff.PeekPacket` on the current datagram.
- When the decision leaves a domain destination with no explicit address evidence, the guard resolves it through the router DNS, then makes a **second decision with that address evidence** so IP rules are evaluated against the exact address candidates. If a rule rewrite still leaves an unresolvable domain, the datagram is refused (fail closed).
- `ReadPacket` returns the concrete chosen address (`M.SocksaddrFrom(candidate.Unmap(), port)`) to the outbound — never a re-resolvable name. Thus an outbound that re-resolves names itself (SOCKS/HTTP/proxy style) receives a pinned IP and cannot later choose a forbidden address. A locally-resolving outbound also receives the same IP.
- Default DNS failures return a refusal for that datagram but remain uncached.
- **Support boundary for remote-resolving outbounds:** the guard resolves the name locally and gives the outbound the concrete IP, deliberately taking DNS re-resolution out of the remote outbound's hands. This changes remote-DNS behavior for guarded per-datagram sessions but makes authorised address == sent address. Outbounds must honour the destination returned by `ReadPacket` (normal `N.PacketConn` contract).

Evidence:
- `TestPacketDestinationGuardBindsDomainDecisionToConcreteAddress` — first decision returns `203.0.113.10` IP (not `rebind.example`), cached result keeps the pinned IP after the fake DNS changes, a DNS policy generation bump re-evaluates and rejects the now-private answer.
- `TestPacketDestinationGuardDNSRebindingWithRealReceiver` — real SOCKS5 UDP ASSOCIATE ingress through production inbound + real UDP receivers: allowed name reaches the real receiver when it resolves public; after the resolver changes to `127.0.0.2` (reject CIDR rule) on the same association, the forbidden real receiver count remains **0**. Baseline b98 reaches it (red count 1).

## 2. HIGH 2 — bounded memo, generation invalidation, transient resolver recovery

Rewritten `packetDestinationGuard` memo:

- **Capacity:** one bounded LRU (map + `container/list`), `packetDestinationGuardCacheCapacity = 512` entries per guard. Allowed and rejected share the same bound. Eviction is O(1); no per-peek map growth.
- **TTL:** `packetDestinationGuardCacheTTL = time.Second`.
- **Rule generation:** `Router.packetGuardEpoch` (atomic) advances on rule-set publication callback (`updateRuleSetFindProcessLevel`) and `ResetNetwork`. The cache stamp also fingerprints the route rule slice (length, rule/action pointers, action type+String) so direct test/config rule-slice replacement is detected without a callback.
- **DNS generations:** cache stamp includes `adapter.DNSGenerationReporter.DNSGeneration()` and the new `adapter.DNSPolicyGenerationReporter.DNSPolicyGeneration()` implemented by `dns.Router` (reads `policyGeneration`, advanced by every `ClearCache`/mode switch). If a DNS router exposes fewer than both reporters, domain decisions are **not cached** at all (no weaker TTL-only contract for names).
- **Concurrency:** if a generation moves while a decision is being formed, that answer is discarded and re-evaluated once; if it still moves, the datagram is refused rather than authorized under an old policy.
- **Transient resolver errors:** resolver errors (rule `resolve` action or default binding lookup) are returned as refusals but never inserted into the memo (and sniff-needs-more-data decisions are never cached). A later datagram retries and succeeds.
- A cache hit for a domain returns the previously pinned concrete address; a changed DNS answer cannot redirect actual traffic to a new forbidden address.

Evidence:
- `TestPacketDestinationGuardMemoIsBounded` — feeds one guard 4096 distinct destinations. b98 red retains **4096** map entries; fixed code <= **512** (reflective sum of guard map populations; repeated destinations do not grow beyond bound).
- `TestPacketDestinationGuardRuleChangeConverges` — allowed decision is invalidated when `router.rules` is replaced with a rejecting rule, then converges back after rule removal.
- `TestPacketDestinationGuardTransientResolverErrorRecovers` — first lookup error is not cached (`retained == 0`), second lookup succeeds after the resolver heals.
- `TestPacketDestinationGuardBindsDomainDecisionToConcreteAddress` — policy generation bump invalidates a cached domain decision.

## 3. HIGH 3 — rule/outbound decision contract closed around a fixed session

The guard no longer hand-rolls a permit/reject subset that ignores where the rule would send traffic.

- Runs the real action ordering/helpers: route options (`override_address/port`, network options), sniff, resolve, reject, bypass (empty-outbound bypass continues like `matchRule`), hijack-DNS, final default outbound.
- Resolves the candidate destination's selected outbound from the rule decision and compares it with the session's actual choice:
  - selected outbound tag must equal the session's selected outbound tag;
  - resolved outbound chain tags (flow-aware group leaf included; `resolveOutbound(..., commit=false)` preview) must equal the session chain tags.
  - if different, the datagram is **refused**, never sent through the old direct path.
- **Defined support boundary: fixed outbound session.** A per-datagram target is allowed only when its full route decision selects the same outbound chain as the session; the guard does not rewire a live packet session to a different outbound. This is explicit in code and report.
- `RuleActionHijackDNS` is refused for a later datagram (cannot retroactively hijack the session) rather than treated as permission.
- Sniff action is evaluated on the current datagram payload (`sniff.PeekPacket` with the action's packet sniffers/default packet sniffers); a sniff needing more datagrams is refused rather than consuming future traffic out of band. Sniff-derived metadata is not inherited from the previous target.
- `resolve` action (dial and `match_only`) is run on the child metadata through `r.actionResolve`; evidence is invalidated on destination rewrite by the production helper.
- FakeIP literals are normalized to their domain by the same `prepareMatchMetadata` path; missing/retired mappings fail in the production way. (`prepareMatchMetadata` gained nil-safe `dnsTransport`/`dns` guards for minimal test routers; production behavior unchanged.)
- Read waiter/batch-copy surfaces: the guard still embeds only the narrow `N.PacketConn` and exposes no reader/replaceable/waiter marker (existing `TestPacketDestinationGuardExposesNoBypassReadPath` passes). Route wrappers still see the guarded conn; no wider read path added.
- `checkPacketDestination` is retained as a policy-only compatibility wrapper for tests; it now calls the same rule walk and resolves domain evidence for its yes/no result. The actual guard uses `walkPacketDestinationRules` + `checkSelectedOutbound`.

Evidence:
- `TestPacketDestinationGuardRejectsDifferentOutboundWithRealReceiver` — real SOCKS5 ingress + real UDP receivers: allowed port uses default direct; a second destination whose rule selects `restricted` is blocked; the real forbidden receiver count is **0** on fixed code and **1** on b98 (red).
- `TestPacketDestinationGuardSniffsCurrentDatagramInsteadOfSkippingSniffRule` — sniff rule + dynamic domain rule; guard must sniff this datagram and reject; fixed PASS, b98 red.
- Existing `TestPacketDestinationGuardDoesNotInheritMatchOnlyEvidence` remains green; `TestPacketDestinationGuardOutboundSelectionPrecondition` remains green on production topology.

## 4. Red → green logs

- Red (b98, copied tests only):
  - `evidence/review-red-final-b98.log` — all seven reviewer tests fail:
    - `MemoIsBounded`: retained 4096 > 512
    - `RejectsDifferentOutboundWithRealReceiver`: forbidden receiver was 1
    - `DNSRebindingWithRealReceiver`: forbidden receiver was 1
    - `SniffsCurrentDatagram...`: guard returned nil error instead of rejecting
    - `BindsDomainDecisionToConcreteAddress`: outbound got re-resolvable name
    - `TransientResolverErrorRecovers`: error was memoized (retained 1)
    - `RuleChangeConverges`: cached allow survived rule change
  - `evidence/review-red-b98.log` (earlier run, same failures without later sniff/DNS-receiver additions).
- Green (commit `ab65c849`):
  - `evidence/review-green-final.log` — all guard + Open26 tests PASS (exit 0).
  - `evidence/review-race-final.log` — same set under `-race`, PASS exit 0 (7.294s).
  - `evidence/route-flaky-test-rerun.log` — `TestConfiguredRatePacesTheUserspaceTCPCopyLoop` PASS (prior full run had a 501.159ms vs 500ms timing flake).
  - `evidence/final-route-full.log` — final full `./route` on committed code: **PASS**, `ok github.com/sagernet/sing-box/route 460.278s`, exit 0.
  - `evidence/review-green-all-guard*.log`, `evidence/early-*` are intermediate evidence.

## 5. Verification summary

- Focused guard/Open26 suite: PASS (`review-green-final.log`)
- Focused race: PASS (`review-race-final.log`)
- Compile checkpoints: route/adapter/dns PASS.
- Full route run on pre-final guard build: one unrelated timing-sensitive test failed at 501.159ms vs 500ms; rerun of that test PASS at 177ms; no guard/route behavioral failure was reported. **Final full route on commit `ab65c849`: PASS (`evidence/final-route-full.log`, 460.278s, exit 0).**
- Earlier full route b98 baseline suite and all prior protocol package regressions are unchanged by this commit (only `route`, `dns` helper and guard tests changed).

## 6. Residual / honest boundaries

- **Fixed-outbound boundary** as above: destinations whose rule selects a different outbound are refused, not routed per-destination. This is the declared contract; it prevents the reviewer's direct-vs-restricted bypass by refusal.
- **Remote-resolving outbounds** receive locally pinned IPs for guarded domain datagrams; remote DNS semantics change by design to bind authorization to the sent address.
- **FakeIP:** policy normalization goes through `prepareMatchMetadata` and a FakeIP-mapped datagram is bound to a concrete address and re-checked. No new end-to-end FakeIP reply-NAT receiver test was added; outer `fakeIPNATPacketConn` reply mapping behavior for a pinned concrete address was not independently exercised here.
- **Read waiter/batch copy:** theoretical/interface surface verified by existing `TestPacketDestinationGuardExposesNoBypassReadPath`; no real waiter/batch bypass test was added.
- Rule changes through dynamic rule-set publications and direct rule slice replacement are stamped; arbitrary in-place mutation of a rule object's conditions with no callback is bounded by the 1s TTL (action String is included; rule object conditions are not re-fingerprinted).
