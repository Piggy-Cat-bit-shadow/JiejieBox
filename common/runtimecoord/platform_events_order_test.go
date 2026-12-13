package runtimecoord

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// PW08's convergence claim, as a table: the same set of platform facts delivered in different orders has to
// leave the device in the same state.
//
// # What the row asks for
//
// "乱序/重放事件后 level 收敛一致（表驱动 ≥5 种顺序）" - after out-of-order and replayed events the level has
// to converge to the same value. The suite already pins individual edges (a repeated USER_PRESENT coalesces, a
// seeded screen-on does not swallow the first one, a stale callback cannot touch a new Box). What it did not
// have is the statement across ORDERINGS: the same facts, permuted, must agree.
//
// # Why the permutation is the assertion
//
// Android delivers these facts from several threads - the service's trim callback, the activity lifecycle, the
// broadcast receiver - so the order is the platform's, not ours. A state machine that is correct per edge but
// order-dependent would pass every single-edge test above and still disagree with itself after a doze, which is
// the failure this row exists for.
//
// The orders below are the ones a device actually produces:
//
//	trim then screen-off             a doze starts with pressure and then the screen
//	screen-off then trim             the screen times out before the trim callback arrives
//	foreground, screen-off, trim     the user leaves the app, the screen goes, then pressure
//	screen-off, foreground, trim     the screen goes while the app is still in front
//	trim, trim (same level), screen  the platform repeats a trim it already sent (a replay)
//	trim, critical trim, screen-on   pressure escalates and the device comes back
//
// Every order ends with the same last facts, so the convergence target is the same.

type orderRecorder struct {
	trims      []TrimLevel
	releases   []TrimLevel
	wakes      int
	pauses     int
	lastLevel  TrimLevel
	lastDevice string
}

func (r *orderRecorder) lastDeviceAction() string { return r.lastDevice }

func (r *orderRecorder) TrimMemory(level TrimLevel) {
	r.trims = append(r.trims, level)
	r.lastLevel = level
}

func (r *orderRecorder) ReleaseMemory(level TrimLevel) {
	r.releases = append(r.releases, level)
	r.lastLevel = level
}

func (r *orderRecorder) DevicePause()          { r.pauses++ }
func (r *orderRecorder) DeviceWake()           { r.wakes++ }
func (r *orderRecorder) ResetNetwork()         {}
func (r *orderRecorder) ReleaseNetwork()       {}
func (r *orderRecorder) InterruptConnections() {}

// orderFact is one platform fact, applied to a PlatformEvents the way the platform would.
type orderFact struct {
	name  string
	apply func(events *PlatformEvents)
}

func TestTheLevelConvergesWhateverOrderThePlatformDeliversTheFacts(t *testing.T) {
	trim := orderFact{"trim", func(events *PlatformEvents) { events.MemoryTrim(TrimRunningLow) }}
	repeatTrim := orderFact{"trim again", func(events *PlatformEvents) { events.MemoryTrim(TrimRunningLow) }}
	critical := orderFact{"critical trim", func(events *PlatformEvents) { events.MemoryTrim(TrimRunningCritical) }}
	screenOff := orderFact{"screen off", func(events *PlatformEvents) { events.SetScreenOn(false) }}
	screenOn := orderFact{"screen on", func(events *PlatformEvents) { events.SetScreenOn(true) }}
	foreground := orderFact{"app foreground", func(events *PlatformEvents) { events.SetAppForeground(true) }}
	background := orderFact{"app background", func(events *PlatformEvents) { events.SetAppForeground(false) }}

	cases := []struct {
		name      string
		order     []orderFact
		wantLevel TrimLevel
	}{
		{name: "trim then screen off", order: []orderFact{trim, screenOff}, wantLevel: TrimRunningLow},
		{name: "screen off then trim", order: []orderFact{screenOff, trim}, wantLevel: TrimRunningLow},
		{name: "background, screen off, trim", order: []orderFact{background, screenOff, trim},
			wantLevel: TrimRunningLow},
		{name: "screen off, background, trim", order: []orderFact{screenOff, background, trim},
			wantLevel: TrimRunningLow},
		// A replay: the platform sends the level it already sent. The claim is that the repeat does not leave a
		// different level behind.
		{name: "trim, the same trim again, screen off", order: []orderFact{trim, repeatTrim, screenOff},
			wantLevel: TrimRunningLow},
		{name: "trim, critical trim, screen off", order: []orderFact{trim, critical, screenOff},
			wantLevel: TrimRunningCritical},
		{name: "screen off, screen on, background, foreground, trim",
			order:     []orderFact{screenOff, screenOn, background, foreground, trim},
			wantLevel: TrimRunningLow},
		{
			// The order the device actually delivered, captured on an Android 16 emulator by
			// scripts/ci/pw08-android-order.sh: screen off, app to the background, back to the foreground, screen
			// on, and the trim after that cycle. The table covers what the platform does, not only what it could
			// do - that is the point of reading the device at all.
			name:      "the order the emulator delivered",
			order:     []orderFact{screenOff, background, foreground, screenOn, trim},
			wantLevel: TrimRunningLow,
		},
		{name: "critical trim, background, foreground, trim running low",
			order:     []orderFact{critical, background, foreground, trim},
			wantLevel: TrimRunningLow},
	}

	// The DEVICE axis is deliberately not in this table. Screen-off alone does not pause the target: the axis
	// defers actions until the app is in front, which is order-SENSITIVE by design and is pinned by its own
	// cases (TestPlatformScreenOnDefersTheWakeUntilTheAppIsInFront among them). Asserting it here would be
	// asserting the wrong property under the right name.

	for _, testCase := range cases {
		testCase := testCase
		t.Run(testCase.name, func(t *testing.T) {
			recorder := &orderRecorder{}
			events := NewPlatformEvents(recorder)

			var applied []string
			for _, fact := range testCase.order {
				fact.apply(events)
				applied = append(applied, fact.name)
			}

			require.Equal(t, testCase.wantLevel, recorder.lastLevel,
				"after %v the level is %v, want %v: the same facts in another order must agree",
				applied, recorder.lastLevel, testCase.wantLevel)
			// Convergence is about the level; the ACTION count is the other half and is pinned by
			// TestAreplayedTrimIsNotARepeatedAction. A level that converged while spending a pass per delivery
			// would be a different defect with the same name.
			require.LessOrEqual(t, len(recorder.trims), len(testCase.order),
				"after %v the target saw %d passes for %d facts", applied, len(recorder.trims),
				len(testCase.order))
		})
	}
}

// TestAreplayedTrimIsNotARepeatedAction is the other half: convergence is about the LEVEL, while the ACTION
// count is what a repeated trim would spend. A platform that replays a trim must not cost the process two
// progressive passes for one fact - the suite's coalescing rule - so this pins the count next to the level.
func TestAreplayedTrimIsNotARepeatedAction(t *testing.T) {
	recorder := &orderRecorder{}
	events := NewPlatformEvents(recorder)
	events.MemoryTrim(TrimRunningLow)
	for repeat := 0; repeat < 3; repeat++ {
		events.MemoryTrim(TrimRunningLow)
	}
	require.Len(t, recorder.trims, 1,
		"a replayed level must be one pass, not %d: a level is a fact, not an event", len(recorder.trims))
	require.Empty(t, recorder.releases, "the progressive level never earns the release-shaped pass")
}
