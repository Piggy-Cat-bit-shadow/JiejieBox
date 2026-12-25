package resourceguard

import (
	"math/rand"
	"time"
)

// Deferred retry policy for work a pressure gate refused. This is a delay calculation, not
// another pressure source: callers still run their normal admission decision when the timer fires.
//
// The first wait is short enough that an ended Critical episode recovers promptly, doubling on
// each consecutive refusal to a hard ceiling so a long episode does not become a polling storm.
// updateInterval is the owner's normal update cadence. Both bounds are clamped to fractions of it
// so a short configured cadence is never made less frequent by this retry path; ordinary
// successful scheduling does not use this helper at all.
const (
	deferredRetryBase   = time.Second
	deferredRetryMax    = 30 * time.Second
	deferredRetryJitter = 4 // subtract up to 1/4 of the delay: a hard cap is never exceeded
)

// DeferredRetryDelay returns the wait before retrying an attempt that was deferred by pressure.
//
// attempt is the number of CONSECUTIVE refusals, starting at 1. Callers reset it after an attempt
// the gate admitted (whatever that attempt's own outcome was), so ordinary failures return to the
// normal cadence instead of inheriting a pressure retry. The delay is jittered DOWNWARD so retries
// from many owners do not synchronise while the returned value still has a hard upper bound.
func DeferredRetryDelay(updateInterval time.Duration, attempt int) time.Duration {
	base := deferredRetryBase
	maxDelay := deferredRetryMax
	if updateInterval > 0 {
		if quarter := updateInterval / 4; quarter < base {
			base = quarter
		}
		if half := updateInterval / 2; half < maxDelay {
			maxDelay = half
		}
	}
	if base < time.Nanosecond {
		base = time.Nanosecond
	}
	if maxDelay < base {
		maxDelay = base
	}
	if attempt < 1 {
		attempt = 1
	}
	delay := base
	for step := 1; step < attempt && delay < maxDelay; step++ {
		if delay > maxDelay/2 {
			delay = maxDelay
			break
		}
		delay *= 2
	}
	if delay > maxDelay {
		delay = maxDelay
	}
	if span := delay / deferredRetryJitter; span > 0 {
		// Intentionally not crypto/rand: this scatters retry timers, it does not protect a secret.
		delay -= time.Duration(rand.Int63n(int64(span) + 1))
	}
	if delay < time.Nanosecond {
		delay = time.Nanosecond
	}
	return delay
}
