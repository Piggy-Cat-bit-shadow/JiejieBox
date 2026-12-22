package dialer

import (
	"context"
	"net"
	"os"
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
	initAccess              sync.Mutex
	initialized             bool
	access                  sync.RWMutex
	closed                  bool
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

// BeginAssociation creates the scope shared by the TCP control connection and
// the UDP relay connection of one SOCKS5 UDP association. The detour cache
// still pins the top-level outbound object; the scope pins the choices made
// inside any groups below it for the same two-dial hand-off.
func (d *DetourDialer) BeginAssociation(ctx context.Context) (context.Context, func(), error) {
	return WithAssociation(ctx, d.outboundManager)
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
	d.access.RLock()
	if d.closed {
		d.access.RUnlock()
		return nil, os.ErrClosed
	}
	initialized := d.initialized
	d.access.RUnlock()
	if !initialized {
		d.initAccess.Lock()
		d.access.RLock()
		if d.closed {
			d.access.RUnlock()
			d.initAccess.Unlock()
			return nil, os.ErrClosed
		}
		initialized = d.initialized
		d.access.RUnlock()
		if !initialized {
			dialer, err, release := d.resolve()
			d.access.Lock()
			if d.closed {
				d.access.Unlock()
				d.initAccess.Unlock()
				if release != nil {
					release()
				}
				return nil, os.ErrClosed
			}
			d.dialer = dialer
			d.initErr = err
			d.releaseReference = release
			d.initialized = true
			d.access.Unlock()
			if release != nil {
				runtime.SetFinalizer(d, func(d *DetourDialer) { d.Release() })
			}
		}
		d.initAccess.Unlock()
	}
	d.access.RLock()
	defer d.access.RUnlock()
	if d.closed {
		return nil, os.ErrClosed
	}
	return d.dialer, d.initErr
}

func (d *DetourDialer) resolve() (N.Dialer, error, func()) {
	for attempt := 0; attempt < 16; attempt++ {
		var dialer adapter.Outbound
		if d.detour != "" {
			var loaded bool
			dialer, loaded = d.outboundManager.Outbound(d.detour)
			if !loaded {
				return nil, E.New("outbound detour not found: ", d.detour, adapter.ProviderNodeReferenceHint(d.detour)), nil
			}
		} else {
			dialer = d.outboundManager.Default()
			if dialer == nil {
				return nil, E.New("default outbound is not available"), nil
			}
		}
		if !d.defaultOutbound && !d.disableEmptyDirectCheck {
			if directDialer, isDirect := dialer.(DirectDialer); isDirect {
				if directDialer.IsEmpty() {
					return nil, E.New("detour to an empty direct outbound makes no sense", adapter.ProviderNodeEmptyDirectHint(d.detour)), nil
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
		if referenceManager, isReferenceManager := d.outboundManager.(adapter.OutboundReferenceLeaseManager); isReferenceManager {
			release, ok := referenceManager.AcquireOutboundReference(dialer)
			if !ok {
				continue
			}
			return dialer, nil, release
		}
		if leaseManager, isLeaseManager := d.outboundManager.(adapter.OutboundLeaseManager); isLeaseManager {
			release, ok := leaseManager.AcquireOutbound(dialer)
			if !ok {
				continue
			}
			return dialer, nil, release
		}
		return dialer, nil, nil
	}
	return nil, E.New("outbound detour changed while acquiring a reference: ", d.detour), nil
}

// Release closes this detour to new use, drops the long-lived lease this DetourDialer took when it
// resolved an outbound object, and clears its cached pointer. Every entry point returns os.ErrClosed
// afterwards. Dial calls already in flight hold their own hand-off lease, so the cached object stays
// usable for those calls until they return; Release itself never waits for network I/O.
func (d *DetourDialer) Release() {
	// Never resolve an unused detour here: an endpoint duplicate loser may be cleaned up while the
	// endpoint manager lock is held, and resolving through Get would re-enter that same lock.
	d.initAccess.Lock()
	d.access.Lock()
	if d.closed {
		d.access.Unlock()
		d.initAccess.Unlock()
		return
	}
	d.closed = true
	release := d.releaseReference
	d.releaseReference = nil
	d.dialer = nil
	d.access.Unlock()
	d.initAccess.Unlock()
	runtime.SetFinalizer(d, nil)
	d.releaseOnce.Do(func() {
		if release != nil {
			release()
		}
	})
}

// dialerForCall takes a short hand-off lease on the cached object before a dial enters it. Release
// may retire the cache concurrently; the hand-off keeps this already-started call safe until it
// returns, while every call that observes the closed fence fails with os.ErrClosed.
func (d *DetourDialer) dialerForCall() (N.Dialer, func(), error) {
	dialer, err := d.Dialer()
	if err != nil {
		return nil, nil, err
	}
	release := func() {}
	if object, isObject := dialer.(adapter.Outbound); isObject {
		if leaseManager, isLeaseManager := d.outboundManager.(adapter.OutboundLeaseManager); isLeaseManager {
			var ok bool
			release, ok = leaseManager.AcquireOutbound(object)
			if !ok {
				return nil, nil, os.ErrClosed
			}
		}
	}
	return dialer, release, nil
}

func (d *DetourDialer) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	dialer, release, err := d.dialerForCall()
	if err != nil {
		return nil, err
	}
	defer release()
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
	dialer, release, err := d.dialerForCall()
	if err != nil {
		return nil, err
	}
	defer release()
	recordDetourHop(ctx, dialer)
	return dialer.ListenPacket(ctx, destination)
}

func (d *DetourDialer) Upstream() any {
	detour, err := d.Dialer()
	if err != nil {
		return nil
	}
	return detour
}

// ReleaseDetour finds the DetourDialer in a possibly wrapped dialer chain and releases its cached
// object reference. It is idempotent and safe on wrappers that contain no detour.
func ReleaseDetour(wrapped N.Dialer) error {
	for current := wrapped; current != nil; {
		detourDialer, isDetour := current.(*DetourDialer)
		if isDetour {
			detourDialer.Release()
			return nil
		}
		upstream, isUpstream := current.(interface{ Upstream() any })
		if !isUpstream {
			return nil
		}
		next, isDialer := upstream.Upstream().(N.Dialer)
		if !isDialer {
			return nil
		}
		current = next
	}
	return nil
}
