# C01 R12: half-closing flows DO traverse the candidate APK's tunnel; the shutdown summary is not emitted

Measured 2026-12-13 00:39-00:40 on the Android 16 emulator (x86_64), same locked-AAR debug APK.

## The flow, on one line each, through the tunnel
device:  echo -n R12-FLOW-N | nc -q 3 10.0.2.2 18081   ->  SAW-FIN   (three times)
core:    INFO inbound/tun[tun-in]: inbound connection to 10.0.2.2:18081
core:    INFO outbound/direct[direct]: outbound connection to 10.0.2.2:18081
peer:    saw FIN after N bytes / replied after FIN
So the client half-closed, the core carried the flow through the TUN to the peer, and the peer's answer written
AFTER the FIN reached the device. That is the whole device-level half-close path working through the tunnel.

## What did NOT happen
Stopping the tunnel produced the graceful close line and nothing else:
  DEBUG close: status-view 9ms, pause-callback 0s, power-governor 0s, scope 68ms (total 78ms)
No "half-closed flows:" line. route/conn.go:357 emits it only when Observed > 0, so the flows above were never
taken under observation - the probe did not arm for them.

## The reporting gap this exposes
The summary requires Observed > 0. A run where every flow was unarmable (Skipped > 0, Observed == 0) therefore
prints NOTHING, which is indistinguishable from a tunnel that saw no traffic at all. The counters exist for that
case (SkippedUnarmable / SkippedUnobservable); only the print condition hides them.

## Where R12 stands
- proven on device: the tunnel carries half-closing flows end to end (TUN inbound, peer FIN, reply after FIN);
- not proven: that the half-close OBSERVATION arms on this path, and hence the shutdown line;
- the criterion "observed > 0, pending 0, observed == released + stopped" is therefore NOT met - and the reason is
  visible in the code (print condition) rather than guessed.
