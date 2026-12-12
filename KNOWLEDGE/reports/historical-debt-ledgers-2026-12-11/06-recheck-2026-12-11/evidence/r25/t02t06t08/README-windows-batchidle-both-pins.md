# TestGoKernelPacketBatchIdle on Windows: the same failure at BOTH pins

Same machine, same elevation (UAC), same command shape, two trees:

    旧 pin  C:\Deepseek\.worktrees\sing-tun-oldpin (ba4550bc359f)
      --- FAIL: TestGoKernelPacketBatchIdle (80.24s)   run 1
          idle wait deadline reached: last native I/O 454.1361ms ago, 30 pooled buffers retained
      --- FAIL: TestGoKernelPacketBatchIdle (79.84s)   run 2
    fddf7d9 C:\Deepseek\.worktrees\sing-tun-t06 (fddf7d9)
      --- FAIL 84.43s (full suite) / 77.35s / 76.70s (alone, twice)

Conclusion: the Windows idle-release failure is NOT introduced by the T02/T06/T08 work. It is present at the pin this
release already ships (ba4550bc359f), with the same symptom (native I/O continuing, pooled buffers retained). Moving
the pin therefore does not ADD this defect — but it also does not remove it, which is why the pin move stays blocked
on a fix rather than on the comparison.

Where the investigation stands: eadBuffersHeld is set by 	unReadable || eventCount > 0 (stack_go_engine.go:530),
so on Windows any socket event resets the hold and the idle clock never reaches goReadBufferIdle; the test then
reports continuous native I/O until its 5 s deadline. The fix belongs in that reset rule, not in the test.
