package dialer

import (
	"context"
	"errors"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing/common/network"
	"github.com/stretchr/testify/require"
)

type associationScopeMember struct {
	adapter.Outbound
	tag      string
	networks []string
}

func (m *associationScopeMember) Tag() string       { return m.tag }
func (m *associationScopeMember) Type() string      { return "association-scope-test" }
func (m *associationScopeMember) Network() []string { return m.networks }

type associationScopeLeaseManager struct {
	adapter.OutboundManager
	access   sync.Mutex
	acquires map[adapter.Outbound]int
	released map[adapter.Outbound]int
	users    map[adapter.Outbound]int
	reject   map[adapter.Outbound]bool
}

func newAssociationScopeLeaseManager() *associationScopeLeaseManager {
	return &associationScopeLeaseManager{
		acquires: make(map[adapter.Outbound]int),
		released: make(map[adapter.Outbound]int),
		users:    make(map[adapter.Outbound]int),
		reject:   make(map[adapter.Outbound]bool),
	}
}

func (m *associationScopeLeaseManager) AcquireOutbound(outbound adapter.Outbound) (func(), bool) {
	m.access.Lock()
	defer m.access.Unlock()
	if m.reject[outbound] {
		return func() {}, false
	}
	m.acquires[outbound]++
	m.users[outbound]++
	var once sync.Once
	return func() {
		once.Do(func() {
			m.access.Lock()
			m.released[outbound]++
			m.users[outbound]--
			m.access.Unlock()
		})
	}, true
}

func (m *associationScopeLeaseManager) counts(outbound adapter.Outbound) (acquires, releases, users int) {
	m.access.Lock()
	defer m.access.Unlock()
	return m.acquires[outbound], m.released[outbound], m.users[outbound]
}

var bothAssociationNetworks = []string{network.NetworkTCP, network.NetworkUDP}

func associationScopeChoose(member adapter.Outbound) func() (adapter.Outbound, error) {
	return func() (adapter.Outbound, error) { return member, nil }
}

func TestAssociationScopeIsNestedIdempotentAndReleasesEveryLease(t *testing.T) {
	manager := newAssociationScopeLeaseManager()
	group := &associationScopeMember{tag: "group", networks: bothAssociationNetworks}
	first := &associationScopeMember{tag: "first", networks: bothAssociationNetworks}

	ctx, release, err := WithAssociation(context.Background(), manager)
	require.NoError(t, err)
	require.NotNil(t, ctx)
	scope := AssociationFromContext(ctx)
	require.NotNil(t, scope)
	require.Nil(t, AssociationFromContext(context.Background()))

	nestedCtx, nestedRelease, err := WithAssociation(ctx, manager)
	require.NoError(t, err)
	require.Equal(t, ctx, nestedCtx, "a nested association must reuse the parent's context")
	require.Same(t, scope, AssociationFromContext(nestedCtx))

	pinned, err := scope.Resolve(ctx, group, associationScopeChoose(first))
	require.NoError(t, err)
	require.Same(t, first, pinned)
	acquires, releases, users := manager.counts(first)
	require.Equal(t, 1, acquires)
	require.Zero(t, releases)
	require.Equal(t, 1, users)

	nestedRelease()
	pinned, err = scope.Resolve(nestedCtx, group, func() (adapter.Outbound, error) {
		t.Fatal("a pinned group must not be selected again")
		return nil, nil
	})
	require.NoError(t, err)
	require.Same(t, first, pinned, "nested release must not end the outer scope")
	_, releases, _ = manager.counts(first)
	require.Zero(t, releases)

	_, otherRelease, err := WithAssociation(context.Background(), manager)
	require.NoError(t, err)
	otherRelease()
	_, releases, _ = manager.counts(first)
	require.Zero(t, releases, "another association's release must not affect this scope")

	release()
	acquires, releases, users = manager.counts(first)
	require.Equal(t, 1, acquires)
	require.Equal(t, 1, releases)
	require.Zero(t, users)
	release()
	require.Equal(t, 1, releases, "releasing the scope again must not release a lease twice")
	_, err = scope.Resolve(ctx, group, func() (adapter.Outbound, error) {
		t.Fatal("a closed scope must not select again")
		return nil, nil
	})
	require.ErrorIs(t, err, os.ErrClosed)
}

func TestAssociationScopeResolveCoordinatesConcurrentCallersAndRunsCallbacksUnlocked(t *testing.T) {
	manager := newAssociationScopeLeaseManager()
	outerGroup := &associationScopeMember{tag: "outer", networks: bothAssociationNetworks}
	innerGroup := &associationScopeMember{tag: "inner", networks: bothAssociationNetworks}
	outerMember := &associationScopeMember{tag: "outer-member", networks: bothAssociationNetworks}
	innerMember := &associationScopeMember{tag: "inner-member", networks: bothAssociationNetworks}
	ctx, release, err := WithAssociation(context.Background(), manager)
	require.NoError(t, err)
	defer release()
	scope := AssociationFromContext(ctx)

	entered := make(chan struct{})
	unlockLeader := make(chan struct{})
	var chooseCalls atomic.Int32
	var nestedResolved atomic.Bool
	chooseOuter := func() (adapter.Outbound, error) {
		if chooseCalls.Add(1) == 1 {
			close(entered)
			<-unlockLeader
		}
		// Re-enter the scope for a different group while the leader is still
		// choosing. This deadlocks if the scope lock surrounds choose.
		nested, nestedErr := scope.Resolve(ctx, innerGroup, associationScopeChoose(innerMember))
		nestedResolved.Store(nestedErr == nil && nested == innerMember)
		return outerMember, nil
	}

	type result struct {
		member adapter.Outbound
		err    error
	}
	leader := make(chan result, 1)
	go func() {
		member, resolveErr := scope.Resolve(ctx, outerGroup, chooseOuter)
		leader <- result{member: member, err: resolveErr}
	}()
	<-entered
	followerReady := make(chan struct{})
	follower := make(chan result, 1)
	go func() {
		close(followerReady)
		member, resolveErr := scope.Resolve(ctx, outerGroup, chooseOuter)
		follower <- result{member: member, err: resolveErr}
	}()
	<-followerReady
	time.Sleep(20 * time.Millisecond)
	require.Equal(t, int32(1), chooseCalls.Load(), "a follower must wait for the in-flight choice, not choose again")
	close(unlockLeader)

	leaderResult := <-leader
	followerResult := <-follower
	require.NoError(t, leaderResult.err)
	require.NoError(t, followerResult.err)
	require.Same(t, outerMember, leaderResult.member)
	require.Same(t, outerMember, followerResult.member)
	require.Equal(t, int32(1), chooseCalls.Load())
	require.True(t, nestedResolved.Load(), "scope callbacks must run outside the scope lock")

	for _, member := range []adapter.Outbound{outerMember, innerMember} {
		acquires, _, users := manager.counts(member)
		require.Equal(t, 1, acquires)
		require.Equal(t, 1, users, "one shared association lease per pinned group/member")
	}
}

func TestAssociationScopeWaiterCancellationAndScopeReleaseWhileLeaderChooses(t *testing.T) {
	manager := newAssociationScopeLeaseManager()
	group := &associationScopeMember{tag: "group", networks: bothAssociationNetworks}
	member := &associationScopeMember{tag: "member", networks: bothAssociationNetworks}
	ctx, release, err := WithAssociation(context.Background(), manager)
	require.NoError(t, err)
	scope := AssociationFromContext(ctx)

	entered := make(chan struct{})
	unlockLeader := make(chan struct{})
	leader := make(chan error, 1)
	go func() {
		_, resolveErr := scope.Resolve(ctx, group, func() (adapter.Outbound, error) {
			close(entered)
			<-unlockLeader
			return member, nil
		})
		leader <- resolveErr
	}()
	<-entered

	waiterCtx, cancelWaiter := context.WithCancel(context.Background())
	waiter := make(chan error, 1)
	go func() {
		_, resolveErr := scope.Resolve(waiterCtx, group, associationScopeChoose(member))
		waiter <- resolveErr
	}()
	cancelWaiter()
	select {
	case waiterErr := <-waiter:
		require.ErrorIs(t, waiterErr, context.Canceled)
	case <-time.After(5 * time.Second):
		t.Fatal("a cancelled waiter did not return")
	}

	waiter2 := make(chan error, 1)
	go func() {
		_, resolveErr := scope.Resolve(context.Background(), group, associationScopeChoose(member))
		waiter2 <- resolveErr
	}()
	release()
	select {
	case waiterErr := <-waiter2:
		require.ErrorIs(t, waiterErr, os.ErrClosed)
	case <-time.After(5 * time.Second):
		t.Fatal("a waiter did not wake when its scope was released")
	}
	close(unlockLeader)
	select {
	case leaderErr := <-leader:
		require.ErrorIs(t, leaderErr, os.ErrClosed)
	case <-time.After(5 * time.Second):
		t.Fatal("a release racing the leader's choice did not finish the leader")
	}
	acquires, releases, users := manager.counts(member)
	require.Equal(t, 1, acquires, "the leader acquired the lease before noticing closure")
	require.Equal(t, 1, releases, "the lease acquired for a closed scope must be released once")
	require.Zero(t, users)
}

func TestAssociationScopeRefusesBadChoicesAndLeaseRejection(t *testing.T) {
	manager := newAssociationScopeLeaseManager()
	group := &associationScopeMember{tag: "group", networks: bothAssociationNetworks}
	rejected := &associationScopeMember{tag: "rejected", networks: bothAssociationNetworks}
	manager.reject[rejected] = true
	ctx, release, err := WithAssociation(context.Background(), manager)
	require.NoError(t, err)
	defer release()
	scope := AssociationFromContext(ctx)

	chooseErr := errors.New("no member")
	calls := 0
	_, err = scope.Resolve(ctx, group, func() (adapter.Outbound, error) {
		calls++
		return nil, chooseErr
	})
	require.ErrorIs(t, err, chooseErr)
	_, err = scope.Resolve(ctx, group, func() (adapter.Outbound, error) {
		calls++
		return rejected, nil
	})
	require.ErrorIs(t, err, chooseErr)
	require.Equal(t, 1, calls, "an error is remembered for this group within the scope")

	var nilErr error
	_, nilErr = scope.Resolve(ctx, &associationScopeMember{tag: "nil-group", networks: bothAssociationNetworks}, func() (adapter.Outbound, error) {
		return nil, nil
	})
	require.ErrorContains(t, nilErr, "nil member")

	_, rejectionErr := scope.Resolve(ctx, &associationScopeMember{tag: "rejected-group", networks: bothAssociationNetworks}, associationScopeChoose(rejected))
	require.ErrorContains(t, rejectionErr, "replaced during connection setup")
	acquires, _, users := manager.counts(rejected)
	require.Zero(t, acquires)
	require.Zero(t, users)

	capabilityFree := &associationScopeMember{tag: "tcp-only-but-reachable", networks: []string{network.NetworkTCP}}
	got, err := scope.Resolve(ctx, &associationScopeMember{tag: "tcp-only-group", networks: bothAssociationNetworks}, associationScopeChoose(capabilityFree))
	require.NoError(t, err, "capability is decided by the actual dial, not by a blanket Network() precheck")
	require.Same(t, capabilityFree, got)
}

func TestWithAssociationRejectsNilContext(t *testing.T) {
	ctx, release, err := WithAssociation(nil, newAssociationScopeLeaseManager())
	require.Nil(t, ctx)
	require.Nil(t, release)
	require.Error(t, err)
}

func TestAssociationScopeInvalidationCancelsContextAndRejectsContinuation(t *testing.T) {
	manager := newAssociationScopeLeaseManager()
	group := &associationScopeMember{tag: "group", networks: bothAssociationNetworks}
	member := &associationScopeMember{tag: "member", networks: bothAssociationNetworks}
	ctx, release, err := WithAssociation(context.Background(), manager)
	require.NoError(t, err)
	scope := AssociationFromContext(ctx)
	_, err = scope.Resolve(ctx, group, associationScopeChoose(member))
	require.NoError(t, err)

	require.NoError(t, scope.Check())
	scope.Invalidate()
	require.ErrorIs(t, scope.Check(), ErrAssociationInterrupted)
	require.ErrorIs(t, ctx.Err(), context.Canceled)
	require.ErrorIs(t, context.Cause(ctx), ErrAssociationInterrupted)

	chosen := false
	_, err = scope.Resolve(ctx, &associationScopeMember{tag: "second-group", networks: bothAssociationNetworks}, func() (adapter.Outbound, error) {
		chosen = true
		return member, nil
	})
	require.ErrorIs(t, err, ErrAssociationInterrupted)
	require.False(t, chosen, "an interrupted association must not choose a replacement path")

	scope.Invalidate()
	require.ErrorIs(t, context.Cause(ctx), ErrAssociationInterrupted)
	release()
	require.ErrorIs(t, scope.Check(), os.ErrClosed)
	acquires, releases, users := manager.counts(member)
	require.Equal(t, 1, acquires)
	require.Equal(t, 1, releases)
	require.Zero(t, users)
}
