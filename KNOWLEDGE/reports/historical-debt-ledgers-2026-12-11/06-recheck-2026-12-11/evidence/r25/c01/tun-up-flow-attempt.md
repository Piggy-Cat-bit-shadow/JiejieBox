# C01 R12: the tunnel is up; the flow's last mile is not yet captured

Measured 2026-12-13 00:12-00:15 on the Android 16 emulator (x86_64), same locked-AAR debug APK.

## The stack fix worked
Profile tun inbound with "stack": "go" (R42's ruling) instead of "mixed":
  ip -o link:  21: tun0: <POINTOPOINT,UP,LOWER_UP> mtu 9000 qdisc pfifo_fast state UNKNOWN
  sing-box:    INFO inbound/tun[tun-in]: inbound connection to ...   (flows entering the tunnel)
The previous "mixed" profile failed with: gVisor is not included in this build, rebuild with -tags with_gvisor
(the locked Android AAR carries no gVisor), which is why the core closed right after creating the stack.

## What is still missing
The FIN peer on the host is not reachable from the device WHILE the VPN is up:
  device:  echo -n 'TUN-R12-1' | nc -q 2 10.0.2.2 18081   -> nc: connect: Connection refused
  18080 (the profile server) is refused too, so it is not specific to the FIN peer.
  core log: outbound/direct[direct]: outbound connection to 10.0.2.2:18081 ... (an attempt IS made)
Before the VPN came up, the same command reached the host and the peer answered SAW-FIN.
So the device-to-host-loopback path differs once the tunnel owns the routes; the flow that must carry the FIN
never completes, and with no completed flow there is no entry for the shutdown summary to report.

## Next step (not done here)
Make one half-closing flow traverse the tunnel to an endpoint that is reachable with the VPN up (a host address
on the emulator's NAT that the app does not exclude, or a public endpoint that echoes after FIN), then stop the
tunnel and read "half-closed flows:" with observed > 0, pending 0, observed == released + stopped.
