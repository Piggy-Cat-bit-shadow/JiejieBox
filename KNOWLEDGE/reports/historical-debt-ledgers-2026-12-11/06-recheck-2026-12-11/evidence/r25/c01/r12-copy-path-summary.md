# C01 R12: the copy path, and the summary's three invariants — MET on the device

Measured 2026-12-13 01:40-01:42 on the Android 16 emulator, with the debug APK built from this branch
(core fdac43697: scope registers ConnectionManager.Close, Close is idempotent, the summary prints when skipped > 0).

## How the copy path was reached (R45's rule)
Profile: the tun inbound with stack go, plus ONE route rule at the front:

  {"inbound":["tun-in"],"network":"tcp","ip_cidr":["10.0.2.2/32"],"port":[18081],
   "action":"route-options","tls_record_fragment":true}

The core logged the rule matching each flow:
  router: match[0] inbound=tun-in network=tcp ip_cidr=10.0.2.2/32 port=18081 => route-options(tls-record-fragment)

The peer was changed to answer AFTER the FIN and then HOLD the connection open for 5 s, so the flow stayed
half-closed in both directions while the observation window was open. Three flows each read SAW-FIN.

## The two lines at tunnel stop
  INFO connection: TCP handover diagnostics: attempts=5 accepted=2 acceptance_ratio=0.400 skipped_for_tls_rewrite=3 liveness_armed=2
  INFO connection: half-closed flows: 3 observed, released 0 (peer reset 0, keepalive timeout 0), stopped 3, pending 0; skipped 0 (no probe capability 0, unobservable read side 0)

## R12's criterion, checked line by line
- observed > 0            -> 3            PASS
- pending == 0            -> 0            PASS
- observed == released + stopped -> 3 == 0 + 3   PASS
- skipped_for_tls_rewrite -> 3, matching the three test flows that took the copy path instead of handover  PASS

Every one of those numbers is a count the core itself wrote at shutdown; nothing here is inferred from the
absence of a line. The device-side half-close path therefore stands: the client half-closed, the core carried the
flow through the TUN, the peer answered after the FIN, and the shutdown summary accounts for all three flows with
no residual pending.
