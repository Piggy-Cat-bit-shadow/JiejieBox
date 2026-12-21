package resourceguard

import (
	"context"
	"sync"
	"sync/atomic"
)

// A held-permit marker must be a LEASE on the real Permit, not a boolean.
//
// Admission has to sit at the most expensive point, and one logical dial can cross several
// seams: an outer outbound creation, the TLS handshake, a detour, or a QUIC client's shared
// offer. Those nested seams must not queue behind the permit their own outer seam holds, or
// one dial would hold one slot while waiting for another slot it cannot obtain.
//
// A bool cannot express ownership. The snapshot of a shared offer copies context VALUES into
// a client-lifetime background goroutine. If those values contained "already admitted", the
// outer caller could return or cancel, its Permit.Release() would return the slot, and the
// background creation would still skip admission and run unbudgeted.
//
// A lease is reference-counted:
//   - the outer admission acquires a Permit and creates a lease with one reference;
//   - a nested admission/seam atomically retains the lease (increments the reference) for
//     the duration of its own creation/dial;
//   - releasing decrements; only the release that reaches zero releases the Permit.
//
// Retain fails once the reference count is zero. A stale lease copied into a background
// goroutine therefore cannot revive the released permit: the nested seam must acquire a
// fresh permit (using its own traffic class). release closures are once-guarded.
type permitLeaseKey struct{}

type permitLease struct {
	permit *Permit
	refs   atomic.Int64
}

func newPermitLease(permit *Permit) *permitLease {
	if permit == nil {
		return nil
	}
	lease := &permitLease{permit: permit}
	lease.refs.Store(1)
	return lease
}

// tryRetain atomically takes one reference only while the lease is active. The returned
// release function is idempotent and removes exactly this reference.
func (l *permitLease) tryRetain() (func(), bool) {
	for {
		refs := l.refs.Load()
		if refs <= 0 {
			return nil, false
		}
		if l.refs.CompareAndSwap(refs, refs+1) {
			var once sync.Once
			return func() {
				once.Do(l.releaseRef)
			}, true
		}
	}
}

func (l *permitLease) releaseRef() {
	refs := l.refs.Add(-1)
	if refs < 0 {
		// tryRetain never increments zero; release closures are once-guarded. A negative
		// count is an internal accounting bug, not a reason to touch the permit twice.
		panic("resourceguard: permit lease released more often than retained")
	}
	if refs == 0 {
		l.permit.Release()
	}
}

func permitLeaseFromContext(ctx context.Context) *permitLease {
	if ctx == nil {
		return nil
	}
	lease, _ := ctx.Value(permitLeaseKey{}).(*permitLease)
	return lease
}

// WithPermitLease returns a context carrying a lease for permit with one reference and
// its release function. The caller owns that reference; nested seams that receive the
// context must retain it through RetainPermitLease. Call release unconditionally (once;
// the returned closure is once-guarded).
func WithPermitLease(ctx context.Context, permit *Permit) (context.Context, func()) {
	lease := newPermitLease(permit)
	if lease == nil {
		return ctx, func() {}
	}
	var once sync.Once
	return context.WithValue(ctx, permitLeaseKey{}, lease), func() {
		once.Do(lease.releaseRef)
	}
}

// RetainPermitLease atomically retains the live lease carried by ctx for one nested seam.
// It returns ok=false when there is no lease or the outer owner already released it; the
// caller must then acquire a fresh permit. On ok=true the caller must call release when
// its own creation/dial ends. The returned context is ctx (it still carries the lease).
func RetainPermitLease(ctx context.Context) (context.Context, func(), bool) {
	lease := permitLeaseFromContext(ctx)
	if lease == nil {
		return ctx, nil, false
	}
	release, retained := lease.tryRetain()
	if !retained {
		return ctx, nil, false
	}
	return ctx, release, true
}

// HasHeldPermit reports whether ctx currently carries a live permit lease. It is a
// diagnostic/test helper only: a true value can become false immediately afterwards, so
// admission code must use RetainPermitLease (or AcquireFor when it fails), never branch
// on this check to skip admission.
func HasHeldPermit(ctx context.Context) bool {
	lease := permitLeaseFromContext(ctx)
	return lease != nil && lease.refs.Load() > 0
}
