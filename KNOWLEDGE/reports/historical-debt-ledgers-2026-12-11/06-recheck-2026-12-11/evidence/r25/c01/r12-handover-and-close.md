# C01 R12: with the shutdown fixed, the flows are revealed to take the HANDOVER path

Measured 2026-12-13 01:28-01:31 on the Android 16 emulator, with a DEBUG APK built from this branch
(core fdac43697: scope registers ConnectionManager.Close, and the summary prints when skipped > 0 too).

## The change under test
route/conn.go: the scope cleanup called CloseAll, which closes flows but never settles the half-close
observations nor writes the summaries - so a real tunnel stop could not report anything. The scope now registers
Close, Close is idempotent, and the half-close summary prints when Observed > 0 OR either skip counter > 0.
Three new tests pin the scope path, the skipped-only path and the idempotence.

## What the device says now
Three half-closing flows through the tunnel, each answered after its FIN:
  device: SAW-FIN (x3)   core: inbound/tun[tun-in]: inbound connection to 10.0.2.2:18081 (x3)
Stopping the tunnel writes the graceful close line, and for the first time the mechanism is visible:
  INFO connection: TCP handover diagnostics: attempts=4 accepted=4 acceptance_ratio=1.000 liveness_armed=4
No "half-closed flows:" line, and with the new print condition that means Observed == 0 AND skipped == 0: these
flows never entered the half-close observation path at all, because they took the HANDOVER path instead.

## Where that leaves R12
- proven: the tunnel carries half-closing flows end to end;
- proven: those flows take handover, and the liveness mechanism armed for every one of them (4/4);
- not proven: a flow on the COPY path, which is what "half-closed flows:" reports. The criterion
  (observed > 0, pending 0, observed == released + stopped) therefore remains unmet, but the reason is now a
  named routing decision rather than a missing line.
