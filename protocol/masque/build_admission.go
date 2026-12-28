package masque

import (
	"context"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/transport/device"
	"github.com/sagernet/sing/service"
)

// installMasqueBuildAdmission wires the userspace deferred stack's on-demand build to the
// outbound manager's existing heavy-expansion admission. The manager stays the single owner of
// the C-06 inventory and policy; this only supplies the context-aware acquire for the build.
// A manager without the optional capability, or a facade without the hook (system device), is
// left exactly as before.
func installMasqueBuildAdmission(ctx context.Context, tunnelDevice device.Device) {
	admission, ok := service.FromContext[adapter.OutboundManager](ctx).(adapter.HeavyExpansionBuildAdmission)
	if !ok {
		return
	}
	setter, ok := tunnelDevice.(interface {
		SetBuildAdmission(func(context.Context) (func(), error))
	})
	if !ok {
		return
	}
	endpointCtx := ctx
	setter.SetBuildAdmission(func(callCtx context.Context) (func(), error) {
		// The dial context carries cancellation; the endpoint's construction context carries
		// the one resourceguard / endpoint namespace the owner's sweep reads. Merge only the
		// values, keeping the caller's Done/deadline (same shape as protocol/wireguard).
		return admission.AcquireHeavyExpansionBuild(deferredBuildContext{Context: callCtx, values: endpointCtx})
	})
}

// deferredBuildContext lets a heavy build's admission see the endpoint's construction-time
// services (the Box resourceguard and endpoint namespace) while retaining the build caller's
// cancellation and deadline.
type deferredBuildContext struct {
	context.Context
	values context.Context
}

func (c deferredBuildContext) Value(key any) any {
	return c.values.Value(key)
}
