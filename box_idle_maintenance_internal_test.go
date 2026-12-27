package box

import (
	"context"
	"runtime"
	"testing"
	"time"
	"weak"

	"github.com/stretchr/testify/require"
)

// The generic trigger's ownership boundary is a pure decision so it can be checked on any build
// host: mobile platforms keep their own automatic memory owners, and a desktop/server Box that
// already has an automatic owner (the oom-killer service installed for a configured memory_limit)
// must not gain a second scheduling flow. Only a plain desktop/server Box installs it.
func TestIdleMaintenanceEligibilityMatrix(t *testing.T) {
	cases := []struct {
		name           string
		isIos          bool
		isAndroid      bool
		hasExistingOwn bool
		want           bool
	}{
		{name: "desktop or server, no existing automatic owner", want: true},
		{name: "iOS keeps its own memory owner", isIos: true, want: false},
		{name: "Android keeps its platform trim and oom-killer owner", isAndroid: true, want: false},
		{name: "desktop with an existing automatic owner", hasExistingOwn: true, want: false},
		{name: "iOS with an existing owner stays off", isIos: true, hasExistingOwn: true, want: false},
		{name: "Android with an existing owner stays off", isAndroid: true, hasExistingOwn: true, want: false},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			require.Equal(t, testCase.want,
				idleMaintenanceEligible(testCase.isIos, testCase.isAndroid, testCase.hasExistingOwn))
		})
	}
}

// The production interval is one minute. The no-yield suppression grows 10x, 20x, 40x and then
// caps at 60x, so a Box whose recent walks released nothing is checked at most once per hour on
// new evidence rather than once per new inbound flow. This is a pure scheduling calculation, not
// a claim about device memory or a measured cost.
func TestIdleMaintenanceLowYieldCooldownSchedule(t *testing.T) {
	maintenance := &idleMaintenance{interval: time.Minute}
	expected := []time.Duration{
		10 * time.Minute,
		20 * time.Minute,
		40 * time.Minute,
		60 * time.Minute,
		60 * time.Minute,
		60 * time.Minute,
	}
	for index, want := range expected {
		require.Equal(t, want, maintenance.lowYieldCooldown(uint64(index+1)),
			"zero-yield attempt %d", index+1)
	}
}

// newStoppedTestIdleMaintenance returns only a weak handle to its Box so the test can tell whether
// stop actually dropped the maintenance's own reference. noinline keeps the temporary Box pointer
// in this frame from looking live to the GC after the function returns.
//
//go:noinline
func newStoppedTestIdleMaintenance() (*idleMaintenance, weak.Pointer[Box]) {
	instance := &Box{}
	return &idleMaintenance{box: instance, ctx: context.Background()}, weak.Make(instance)
}

// stop must not leave the Box graph reachable through idleMaintenance. A stopped timer can remain
// on the runtime timer heap until its original due time, so keeping m.box would keep the whole Box
// alive for that window even though no callback can run again.
func TestIdleMaintenanceStopDropsBoxReferences(t *testing.T) {
	maintenance, weakBox := newStoppedTestIdleMaintenance()
	require.NotNil(t, weakBox.Value())
	maintenance.stop()
	require.Nil(t, maintenance.box)
	require.Nil(t, maintenance.ctx)
	for attempt := 0; attempt < 20 && weakBox.Value() != nil; attempt++ {
		runtime.GC()
		runtime.Gosched()
	}
	require.Nil(t, weakBox.Value(), "a stopped idleMaintenance must not retain its Box")
	maintenance.stop()
	require.Nil(t, maintenance.box)
	require.Nil(t, maintenance.ctx)
}
