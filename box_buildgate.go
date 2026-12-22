package box

// F03 — the box's build reservation, wired into the one place every provider sees.
//
// common/buildgate owns the reservation; this file owns the box-level decision: ONE gate per
// box, created before any provider is constructed, so every refresh in the box shares its
// slots and no provider can hold more than its share of build memory.
//
// An embedder that already installed a gate keeps it: the box is a consumer of the policy, not
// the owner of it, and overwriting a caller's reservation would silently raise its bound.

import (
	"context"
	"time"

	"github.com/sagernet/sing-box/common/buildgate"
	"github.com/sagernet/sing-box/common/resourceguard"
)

var (
	// buildGateLimit is how many builds may run at once inside one box AT LEVEL NORMAL.
	//
	// It is the base of a derivation, not a constant the reservation always admits: the shape at
	// Armed and Critical is resourceguard's own (see common/buildgate), so pressure tightens the
	// reservation instead of being handled by a second policy. LevelCritical collapses it to one
	// build, which is the strongest bound of overlapping old/new document pairs this box can prove.
	buildGateLimit = 2
	// buildGateQueue is how many callers may wait for a slot at LevelNormal. Beyond it a build is
	// deferred - retryable - rather than queued without bound.
	buildGateQueue = 8
	// buildGateWait is how long one waiter may wait at LevelNormal before it is deferred.
	buildGateWait = 30 * time.Second
)

// withBuildGate installs the box's gate unless the context already carries one.
//
// The gate is created with the process's pressure source attached, not with a snapshot of it: the
// source is looked up from THIS context at every acquisition, so a guard that the oomkiller
// registers while the box starts (after this call) is still seen, and a build that runs after a
// pressure transition is admitted under the new level. A build with no guard registered - every
// platform except an iOS Network Extension - reads LevelNormal and keeps the flat reservation.
func withBuildGate(ctx context.Context) context.Context {
	if buildgate.FromContext(ctx) != nil {
		return ctx
	}
	config := resourceguard.Config{
		Limit: buildGateLimit,
		Queue: buildGateQueue,
		Wait:  buildGateWait,
	}
	return buildgate.ContextWithGate(ctx, buildgate.NewWithAuthoritySource(config, buildAuthority(ctx), buildPressure(ctx)))
}

// buildAuthority is the dynamic bridge to the live process Guard's BudgetAuthority. The gate is
// created before the oomkiller Service (and therefore its Guard/Authority) is registered on the
// shared registry; this function is asked again at the first build admission and returns nil
// until that registration exists, falling back to the legacy pressure closure above.
func buildAuthority(ctx context.Context) func() *resourceguard.BudgetAuthority {
	return func() *resourceguard.BudgetAuthority {
		guard := resourceguard.FromContext(ctx)
		if guard == nil {
			return nil
		}
		return guard.BudgetAuthority()
	}
}

// buildPressure is the bridge from the process's ONE pressure fact to the build reservation.
//
// It reads the guard the pressure policy owner registered (service/oomkiller on a Network
// Extension) rather than sampling anything itself: a second measurement here would be the drift
// this tree has paid for before. A nil guard means no pressure policy, which is LevelNormal.
//
// The read is the READ-ONLY Level: a build admission asks the policy owner what it decided. It does
// not advance the guard's state machine and it cannot run a shed hook - before this was split, a
// build admission that read the level could complete a transition and call CloseIdle/CloseAll on
// outbound pools (g3-dm/M09). Advancing is the admission path's and the owner's job.
func buildPressure(ctx context.Context) func() resourceguard.Level {
	return func() resourceguard.Level {
		guard := resourceguard.FromContext(ctx)
		if guard == nil {
			return resourceguard.LevelNormal
		}
		return guard.Level()
	}
}
