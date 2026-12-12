# The native-Windows idle cell: no idle window can be obtained on this host (R50's own fallback)

R50 chose A2 - give the real-Wintun fixture a measurable idle window by using an independent temporary adapter and
isolating background protocols on it - and named the fallback: "如果宿主仍持续注入流量，就将原生用例记为'未取得空闲窗口'".

The three-phase attribution already answers the precondition: with NO test session at all, a freshly created
temporary Wintun interface receives 96 frames in five seconds - IPv6 MLD reports to ff02::16, IGMPv3 reports to
224.0.0.22, and NetBIOS name service between the host's own addresses (198.18.0.9:137 -> 198.18.0.15:137). Closing
the test's session leaves the same 102 frames per five seconds.

Isolating those protocols on the adapter means per-adapter IPv6 and NetBIOS configuration - a privileged,
machine-shaped operation the test cannot perform portably, and one whose result would differ on every host. So the
fallback applies, and it is recorded as a measurement rather than as a skipped test:

  * native Windows idle release: NOT OBTAINED - the host injects background traffic into any fresh adapter, so the
    engine never sees an idle window; the pooled buffers it keeps are its response to those frames, not a leak;
  * the engine's reclaim and wake paths remain covered by the memory fixture, on Windows (the park/timer tests that
    the elevated run executes), on Linux (WSL root, full suite 475.9 s) and on Darwin (run 49014699611, 5/5).

This is the residual difference for the Android/core pin: moving it does not change this behaviour - the same probe
fails at the old pin ba4550bc359f (2/2) and at fddf7d9 (3/3 alone).
