# T02/T06/T08 — consumer-side verification of the newer sing-tun, and the Windows defect it found

Measured 2026-12-13 01:48-02:20 (Asia/Shanghai).

## What was verified, and how
The kernel's pin still names sing-tun v0.9.7-0.20261210174032-ba4550bc359f, while the fork's dev is at
ddf7d9 - 14 commits ahead, carrying the T02 (read-retry backoff, Windows device pause), T06 (wait scheduling)
and T08 (aggregation facts) work. Instead of moving the pin, the kernel was built and tested against the newer
revision through an alternate modfile whose replace points at the fork's worktree:

  go build -modfile=alt.mod ./...                                     PASS
  go test  -modfile=alt.mod ./protocol/tun/... ./common/dialer/...    PASS (8.2s, 24.1s)
  (full fork suite in WSL as root)                                    ok github.com/sagernet/sing-tun 475.899s

## What the Windows-native run found
A non-elevated process cannot run the fork's device tests at all ("Access is denied"), so the suite was run
elevated on this machine (the user granted the elevation). With that, the package executed and:

  --- FAIL: TestGoKernelPacketBatchIdle (84.43s)
      idle wait deadline reached: last native I/O 36.1416ms ago, 32 pooled buffers retained
  --- FAIL: TestGoKernelPacketBatchIdle (77.35s)   rerun, alone
  --- FAIL: TestGoKernelPacketBatchIdle (76.70s)   rerun, alone
  --- FAIL: TestGoKernelPacketBatchIdle           third rerun, alone

Three-for-three alone, so it is not pacing: on Windows the packet path keeps producing native I/O and/or keeps
pooled read buffers, so the idle release the test asserts never happens. internal/winipcfg's failures are a
different matter - those tests need a specific interface ("Element not found") and are environment-bound.

## Consequence for T02/T06/T08
The consumer integration is verified on Linux against ddf7d9 and the kernel builds against it, but moving the
pin would ship the Windows behaviour above. The pin therefore stays at a4550bc359f until that is fixed, and
the finding is recorded as its own item rather than folded into the three.

## Reproducing the cross-platform run
.github/workflows/sing-tun-crossverify.yml runs the fork's suite at a named revision on ubuntu/windows/macos
from this repository (the fork's own Actions are disabled). It is the gate that would have caught this before a
pin move.
