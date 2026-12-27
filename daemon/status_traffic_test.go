package daemon

import (
	"math"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestStatusTrafficBaselineCounterResetAndOverflow drives the production baseline through an
// instance replacement, a stop, restarts, a counter reset and the int64 overflow boundary. A
// real trafficcontrol.Manager only counts upwards, so these boundary readings are supplied
// directly to the same observe/statusTrafficDelta code SubscribeStatus uses.
func TestStatusTrafficBaselineCounterResetAndOverflow(t *testing.T) {
	var baseline statusTrafficBaseline
	baseline.seed("instance-a", 100, 200)

	steps := []struct {
		name          string
		instanceID    string
		uplinkTotal   int64
		downlinkTotal int64
		wantUplink    int64
		wantDownlink  int64
	}{
		{"same instance grows", "instance-a", 140, 260, 40, 60},
		{"same instance with no new traffic", "instance-a", 140, 260, 0, 0},
		{"new instance below the old total counts from zero", "instance-b", 3, 4, 3, 4},
		{"same new instance grows", "instance-b", 9, 4, 6, 0},
		{"new instance already above the old total counts from zero", "instance-c", 950, 50, 950, 50},
		{"a stop has no traffic to report", "", 0, 0, 0, 0},
		{"another stop frame stays silent", "", 0, 0, 0, 0},
		{"restart counts the new instance's own totals", "instance-d", 7, 8, 7, 8},
		{"counter reset to zero inside one instance", "instance-d", 0, 0, 0, 0},
		{"growth after the reset", "instance-d", 5, 6, 5, 6},
		{"smaller non-zero counter after a reset counts from zero", "instance-d", 2, 1, 2, 1},
		{"counter reaching MaxInt64", "instance-d", math.MaxInt64, math.MaxInt64, math.MaxInt64 - 2, math.MaxInt64 - 1},
		{"wrap through MaxInt64 keeps the forward distance", "instance-d", math.MinInt64 + 4, math.MinInt64 + 6, 5, 7},
		{"growth continues after the wrap", "instance-d", math.MinInt64 + 9, math.MinInt64 + 7, 5, 1},
		{"walking across the wrap to zero stays positive", "instance-d", 0, 0, math.MaxInt64 - 8, math.MaxInt64 - 6},
		{"a forward distance of exactly 2^63 saturates", "instance-d", math.MinInt64, 0, math.MaxInt64, 0},
		{"growth continues after saturation", "instance-d", math.MinInt64 + 5, 3, 5, 3},
	}
	for _, step := range steps {
		t.Run(step.name, func(t *testing.T) {
			uplink, downlink := baseline.observe(step.instanceID, step.uplinkTotal, step.downlinkTotal)
			require.Equal(t, step.wantUplink, uplink)
			require.Equal(t, step.wantDownlink, downlink)
			require.GreaterOrEqual(t, uplink, int64(0), "a status frame must never report negative upload traffic")
			require.GreaterOrEqual(t, downlink, int64(0), "a status frame must never report negative download traffic")
		})
	}
}

func TestStatusTrafficBaselineFirstObservationCountsFromZero(t *testing.T) {
	var fresh statusTrafficBaseline
	uplink, downlink := fresh.observe("instance-fresh", 12, 34)
	require.EqualValues(t, 12, uplink)
	require.EqualValues(t, 34, downlink)
	uplink, downlink = fresh.observe("instance-fresh", 15, 40)
	require.EqualValues(t, 3, uplink)
	require.EqualValues(t, 6, downlink)
}
