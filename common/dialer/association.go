package dialer

import (
	"context"
	"errors"
	"os"
	"sync"

	"github.com/sagernet/sing-box/adapter"
	E "github.com/sagernet/sing/common/exceptions"
)

// ErrAssociationInterrupted means one of the association's pinned
// connections was closed while its remaining setup was still in flight. The
// association must fail as a whole; the already-open sockets are closed and
// the setup scope is released by its owner.
var ErrAssociationInterrupted = errors.New("outbound association: setup interrupted after a pinned connection was closed")

// AssociationScope pins the upstream choices made while one logical dial
// association is being established and remains owned by the returned
// association until its close. A SOCKS5 UDP ASSOCIATE consists of a TCP
// control connection and a UDP relay connection; both must leave through the
// same member at every group level. The scope stores complete outbound objects,
// not tags, and holds an explicit manager lease for each selected object.
type AssociationScope struct {
	access      sync.Mutex
	manager     adapter.OutboundManager
	pins        map[adapter.Outbound]*associationPin
	leases      []func()
	closed      bool
	done        chan struct{}
	cancel      context.CancelCauseFunc
	interrupted bool
}

type associationPin struct {
	ready  chan struct{}
	member adapter.Outbound
	err    error
}

type associationContextKey struct{}

// WithAssociation returns a context carrying a new association scope. If ctx
// already belongs to an association, the existing scope is reused: a nested
// protocol association is part of the same upstream session and must not reset
// choices already pinned by its parent. The release is idempotent and is called
// when the outermost association is closed.
func WithAssociation(ctx context.Context, manager adapter.OutboundManager) (context.Context, func(), error) {
	if ctx == nil {
		return nil, nil, E.New("outbound association: nil context")
	}
	if existing := AssociationFromContext(ctx); existing != nil {
		return ctx, func() {}, nil
	}
	scope := &AssociationScope{
		manager: manager,
		pins:    make(map[adapter.Outbound]*associationPin),
		done:    make(chan struct{}),
	}
	scopeCtx, cancel := context.WithCancelCause(ctx)
	scope.cancel = cancel
	return context.WithValue(scopeCtx, associationContextKey{}, scope), scope.release, nil
}

// AssociationFromContext returns the association scope carried by ctx, or nil
// for an ordinary dial. A nil scope means every group keeps its original,
// independently committing selection path.
func AssociationFromContext(ctx context.Context) *AssociationScope {
	if ctx == nil {
		return nil
	}
	scope, _ := ctx.Value(associationContextKey{}).(*AssociationScope)
	return scope
}

// Resolve runs choose at most once for group within this association and
// returns its pinned member to every caller. The first caller owns the choice;
// parallel callers in the same scope wait for it instead of committing a
// second selection. choose and the manager's lease acquisition/release are
// deliberately invoked outside the scope lock, which protects only local
// bookkeeping. Cancelling a waiter's context cancels that wait, not the shared
// association choice.
func (s *AssociationScope) Resolve(ctx context.Context, group adapter.Outbound, choose func() (adapter.Outbound, error)) (adapter.Outbound, error) {
	if s == nil {
		return choose()
	}
	if group == nil || choose == nil {
		return nil, E.New("outbound association: group and chooser must be non-nil")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	s.access.Lock()
	if s.closed {
		s.access.Unlock()
		return nil, os.ErrClosed
	}
	if s.interrupted {
		s.access.Unlock()
		return nil, ErrAssociationInterrupted
	}
	if entry, loaded := s.pins[group]; loaded {
		s.access.Unlock()
		select {
		case <-entry.ready:
			s.access.Lock()
			closed := s.closed
			interrupted := s.interrupted
			s.access.Unlock()
			if closed {
				return nil, os.ErrClosed
			}
			if interrupted {
				return nil, ErrAssociationInterrupted
			}
			return entry.member, entry.err
		case <-s.done:
			return nil, os.ErrClosed
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	entry := &associationPin{ready: make(chan struct{})}
	s.pins[group] = entry
	manager := s.manager
	s.access.Unlock()

	member, err := choose()
	var lease func()
	if err == nil && member == nil {
		err = E.New("outbound association: group ", group.Tag(), " returned a nil member")
	}
	if err == nil {
		lease, err = acquireAssociationLease(manager, group, member)
	}

	s.access.Lock()
	if err == nil && s.closed {
		err = os.ErrClosed
	}
	if err == nil && s.interrupted {
		err = ErrAssociationInterrupted
	}
	if err != nil {
		member = nil
	}
	entry.member = member
	entry.err = err
	if err == nil {
		s.leases = append(s.leases, lease)
		lease = nil
	}
	close(entry.ready)
	s.access.Unlock()
	if lease != nil {
		lease()
	}
	return member, err
}

// Check reports whether the association may still continue setting up. A
// selection change that actually closed one of its pinned connections wins
// over the group's new revision: a later group lookup must not pin or dial the
// replacement to repair only the remaining leg. Conversely, a selection change
// that left every established connection open (interrupt_exist_connections is
// false for an external flow) leaves this check clean, so the original pinned
// path may finish both legs.
func (s *AssociationScope) Check() error {
	if s == nil {
		return nil
	}
	s.access.Lock()
	defer s.access.Unlock()
	if s.closed {
		return os.ErrClosed
	}
	if s.interrupted {
		return ErrAssociationInterrupted
	}
	return nil
}

// Invalidate marks the association as interrupted and cancels its derived
// context. Only local state is changed under the lock; the cancellation
// callback runs outside it. Repeated calls are harmless.
func (s *AssociationScope) Invalidate() {
	if s == nil {
		return
	}
	s.access.Lock()
	if s.closed || s.interrupted {
		s.access.Unlock()
		return
	}
	s.interrupted = true
	cancel := s.cancel
	s.access.Unlock()
	if cancel != nil {
		cancel(ErrAssociationInterrupted)
	}
}

// CheckAssociation reports whether the scoped association, if any, is still
// allowed to continue after a hand-off completed.
func CheckAssociation(ctx context.Context) error {
	if scope := AssociationFromContext(ctx); scope != nil {
		return scope.Check()
	}
	return nil
}

func acquireAssociationLease(manager adapter.OutboundManager, group adapter.Outbound, member adapter.Outbound) (func(), error) {
	leaseManager, isLeaseManager := manager.(adapter.OutboundLeaseManager)
	if !isLeaseManager {
		return func() {}, nil
	}
	release, ok := leaseManager.AcquireOutbound(member)
	if !ok {
		return nil, E.New("outbound association: member ", member.Tag(), " of group ", group.Tag(), " was replaced during connection setup")
	}
	if release == nil {
		release = func() {}
	}
	return release, nil
}

func (s *AssociationScope) release() {
	if s == nil {
		return
	}
	s.access.Lock()
	if s.closed {
		s.access.Unlock()
		return
	}
	s.closed = true
	cancel := s.cancel
	s.cancel = nil
	close(s.done)
	leases := s.leases
	s.leases = nil
	s.pins = nil
	s.access.Unlock()
	if cancel != nil {
		cancel(nil)
	}
	for index := len(leases) - 1; index >= 0; index-- {
		leases[index]()
	}
}
