# The Windows idle failure attributed: the platform wait never stops reporting readiness

Instrumented run (test-side counters only, reverted afterwards) at fddf7d9, elevated Windows:

    --- FAIL: TestGoKernelPacketBatchIdle (78.58s)
        idle wait deadline reached: last native I/O 33.0307ms ago, 30 pooled buffers retained
            (readable returns 107, event returns 0)
        idle wait deadline reached: last native I/O 395.8287ms ago, 25 pooled buffers retained
            (readable returns 359, event returns 200)

So the cause is not the allocator and not the test: the platform wait keeps returning BOTH tun-readable and socket
events for the whole window, which bumps the test's activity clock and re-sets eadBuffersHeld
(stack_go_engine.go:530), so the idle release never triggers and the 5 s deadline is what fails.

The fix therefore lives in the Windows read/wait loop - an idle TUN must not keep reporting readable - and not in the
test. Recorded here with the numbers so the fix can be judged against them; the earlier comparison shows the same
symptom at ba4550bc359f, i.e. it is pre-existing and not introduced by T02/T06/T08.
