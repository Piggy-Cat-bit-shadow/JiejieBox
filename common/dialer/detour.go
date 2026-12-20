package dialer

import (
	"context"
	"net"
	"runtime"
	"sync"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing/common"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

type DirectDialer interface {
	IsEmpty() bool
}

type DetourDialer struct {
	outboundManager         adapter.OutboundManager
	detour                  string
	defaultOutbound         bool
	disableEmptyDirectCheck bool
	dialer                  N.Dialer
	initOnce                sync.Once
	initErr                 error
	releaseOnce             sync.Once
	releaseReference        func()
}

func NewDetour(outboundManager adapter.OutboundManager, detour string, disableEmptyDirectCheck bool) N.Dialer {
	return &DetourDialer{
		outboundManager:         outboundManager,
		detour:                  detour,
		disableEmptyDirectCheck: disableEmptyDirectCheck,
	}
}

func NewDefaultOutboundDetour(outboundManager adapter.OutboundManager) N.Dialer {
	return &DetourDialer{
		outboundManager: outboundManager,
		defaultOutbound: true,
	}
}

func InitializeDetour(dialer N.Dialer) error {
	detourDialer, isDetour := common.Cast[*DetourDialer](dialer)
	if !isDetour {
		return nil
	}
	return common.Error(detourDialer.Dialer())
}

// DetourName reports the detour tag this dialer was built with, or "" when it dials the default
// outbound.
//
// It is read-only and resolves nothing, so a caller can tell "a declared object was named" from "the
// default path was taken" WITHOUT triggering the resolution - which matters for a preflight that
// must judge only a declared object and must not force a lookup as a side effect of asking.
func (d *DetourDialer) DetourName() string {
	return d.detour
}

func (d *DetourDialer) Dialer() (N.Dialer, error) {
	d.initOnce.Do(d.init)
	return d.dialer, d.initErr
}

func (d *DetourDialer) init() {
	for attempt := 0; attempt < 16; attempt++ {
		var dialer adapter.Outbound
		if d.detour != "" {
			var loaded bool
			dialer, loaded = d.outboundManager.Outbound(d.detour)
			if !loaded {
				d.initErr = E.New("outbound detour not found: ", d.detour, adapter.ProviderNodeReferenceHint(d.detour))
				return
			}
		} else {
			dialer = d.outboundManager.Default()
			if dialer == nil {
				d.initErr = E.New("default outbound is not available")
				return
			}
		}
		if !d.defaultOutbound && !d.disableEmptyDirectCheck {
			if directDialer, isDirect := dialer.(DirectDialer); isDirect {
				if directDialer.IsEmpty() {
					d.initErr = E.New("detour to an empty direct outbound makes no sense", adapter.ProviderNodeEmptyDirectHint(d.detour))
					return
				}
			}
		}
		// The cache below is a long-lived reference to this exact object, not
		// merely to its tag. Pin that identity through the manager's lease so a
		// provider replacement cannot retire and close the object while this
		// one-shot DetourDialer may still hand it to a dial. A tag-only
		// dependency that never resolved a provider object acquires no lease
		// and therefore does not retain unrelated retired generations.
		//
		// A real manager may observe a provider publication between the lookup
		// above and AcquireOutbound; a refusal means that generation is already
		// retired, so look the tag up again for its current object.
		if leaseManager, isLeaseManager := d.outboundManager.(adapter.OutboundLeaseManager); isLeaseManager {
			release, ok := leaseManager.AcquireOutbound(dialer)
			if !ok {
				continue
			}
			d.dialer = dialer
			d.releaseReference = release
			if release != nil {
				runtime.SetFinalizer(d, func(d *DetourDialer) { d.releaseResolved() })
			}
			return
		}
		d.dialer = dialer
		return
	}
	d.initErr = E.New("outbound detour changed while acquiring a reference: ", d.detour)
}

// Release drops the long-lived reference this DetourDialer took when it
// resolved an outbound object. The owner calls it when the dialer itself is
// being discarded; the dialer must not be used after Release. A finalizer also
// releases an otherwise unreachable dialer, so a removed owner does not keep a
// retired provider generation alive forever.
func (d *DetourDialer) Release() {
	d.initOnce.Do(d.init)
	d.releaseResolved()
	runtime.SetFinalizer(d, nil)
}

func (d *DetourDialer) releaseResolved() {
	d.releaseOnce.Do(func() {
		if d.releaseReference != nil {
			d.releaseReference()
		}
	})
}

func (d *DetourDialer) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	dialer, err := d.Dialer()
	if err != nil {
		return nil, err
	}
	// This hop is the object the outbound's own dialer goes through, and it happens INSIDE the
	// outbound's dial - beyond the boundary the DNS transport records. Without this the projection
	// stopped at the outbound and never named the object that actually carried the connection.
	recordDetourHop(ctx, dialer)
	return dialer.DialContext(ctx, network, destination)
}

// recordDetourHop names the object this dialer hands the dial to, when a recorder is installed.
func recordDetourHop(ctx context.Context, dialer N.Dialer) {
	if detoured, isOutbound := dialer.(adapter.Outbound); isOutbound {
		adapter.RecordDialPathStep(ctx, detoured)
	}
}

func (d *DetourDialer) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	dialer, err := d.Dialer()
	if err != nil {
		return nil, err
	}
	recordDetourHop(ctx, dialer)
	return dialer.ListenPacket(ctx, destination)
}

func (d *DetourDialer) Upstream() any {
	detour, _ := d.Dialer()
	return detour
}
