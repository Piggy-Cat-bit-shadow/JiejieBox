package resourceguard

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func deferredRetryRawDelay(updateInterval time.Duration, attempt int) time.Duration {
	base := deferredRetryBase
	maxDelay := deferredRetryMax
	if updateInterval > 0 {
		base = min(base, updateInterval/4)
		maxDelay = min(maxDelay, updateInterval/2)
	}
	base = max(base, time.Nanosecond)
	maxDelay = max(maxDelay, base)
	delay := base
	for step := 1; step < attempt && delay < maxDelay; step++ {
		if delay > maxDelay/2 {
			delay = maxDelay
			break
		}
		delay *= 2
	}
	return min(delay, maxDelay)
}

func TestDeferredRetryDelayGrowsToItsCapAndIsJitteredDownward(t *testing.T) {
	const hour = time.Hour
	for attempt := 1; attempt <= 10; attempt++ {
		raw := deferredRetryRawDelay(hour, attempt)
		if attempt == 1 {
			require.Equal(t, time.Second, raw)
		}
		if attempt >= 6 {
			require.Equal(t, deferredRetryMax, raw, "attempt %d must have reached the cap", attempt)
		}
		for sample := 0; sample < 32; sample++ {
			delay := DeferredRetryDelay(hour, attempt)
			require.Greater(t, delay, time.Duration(0))
			require.LessOrEqual(t, delay, raw, "the jitter is downward only, so raw is the hard cap")
			require.GreaterOrEqual(t, delay, raw*3/4, "jitter must stay within a bounded band")
			require.LessOrEqual(t, delay, deferredRetryMax)
		}
	}

	seen := make(map[time.Duration]bool)
	for sample := 0; sample < 32; sample++ {
		seen[DeferredRetryDelay(hour, 10)] = true
	}
	require.Greater(t, len(seen), 1, "retries from different owners must be scattered")
}

func TestDeferredRetryDelayStaysBelowShortUpdateIntervals(t *testing.T) {
	for _, interval := range []time.Duration{time.Millisecond, 200 * time.Millisecond, 2 * time.Second} {
		for attempt := 1; attempt <= 10; attempt++ {
			delay := DeferredRetryDelay(interval, attempt)
			require.Greater(t, delay, time.Duration(0))
			require.LessOrEqual(t, delay, interval/2,
				"retry delay must be clamped to a fraction of the normal update interval")
		}
		require.LessOrEqual(t, DeferredRetryDelay(interval, 1), interval/4)
	}
}

func TestDeferredRetryDelayWithoutUpdateIntervalIsStillBounded(t *testing.T) {
	require.GreaterOrEqual(t, DeferredRetryDelay(0, 1), deferredRetryBase/4*3)
	require.LessOrEqual(t, DeferredRetryDelay(0, 1), deferredRetryBase)
	require.LessOrEqual(t, DeferredRetryDelay(0, 100), deferredRetryMax)
	require.LessOrEqual(t, DeferredRetryDelay(0, -1), deferredRetryBase)
}
