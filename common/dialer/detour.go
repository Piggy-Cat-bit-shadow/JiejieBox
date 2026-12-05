package dialer

import (
	"context"
	"net"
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
	}
	if !d.defaultOutbound && !d.disableEmptyDirectCheck {
		if directDialer, isDirect := dialer.(DirectDialer); isDirect {
			if directDialer.IsEmpty() {
				d.initErr = E.New("detour to an empty direct outbound makes no sense", adapter.ProviderNodeEmptyDirectHint(d.detour))
				return
			}
		}
	}
	d.dialer = dialer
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
