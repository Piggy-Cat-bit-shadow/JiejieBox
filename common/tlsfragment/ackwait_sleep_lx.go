package tf

// The fallback delay is part of the wait, so it has to obey the same cancellation.
//
// Two sleeps exist on these paths: the fallback delay taken when the kernel reports everything
// acknowledged almost immediately (the transparent-proxy case), and the 10 ms poll between
// SO_NWRITE / TCP_INFO reads. Both used time.Sleep, which ignores Close and the budget - the round-08
// review measured that a Close during either one still waited for it. They now return as soon as the
// context ends.

import (
	"context"
	"time"
)

// sleepAckFallback waits for the fallback delay or until the context ends, and reports whether the delay
// actually elapsed. A cancelled sleep is NOT the same as a completed one: the caller must be able to tell,
// or a cancelled wait looks like a successful one.
func sleepAckFallback(ctx context.Context, delay time.Duration) bool {
	if delay <= 0 {
		return true
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-timer.C:
		return true
	case <-ctx.Done():
		return false
	}
}

// sleepAckPoll waits one poll interval, or until the context ends.
func sleepAckPoll(ctx context.Context) bool {
	return sleepAckFallback(ctx, 10*time.Millisecond)
}
