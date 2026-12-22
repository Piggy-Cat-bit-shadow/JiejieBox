package provider_test

import (
	"context"
	"errors"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/endpoint"
	"github.com/sagernet/sing-box/adapter/outbound"
	"github.com/sagernet/sing-box/adapter/provider"
	D "github.com/sagernet/sing-box/common/dialer"
	"github.com/sagernet/sing-box/common/urltest"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/sagernet/sing/service"
	"github.com/stretchr/testify/require"
)

// generationNodeOptions is a node whose only graph edge is its detour, and whose detour is resolved
// through the same *dialer.DetourDialer the real protocols use. The manager's dialer-reference
// collector owns the cache's lease, so closing the object really releases the reference - a test
// cleanup does not stand in for object lifetime.
type generationNodeOptions struct {
	option.DialerOptions
	Revision int
}

type generationNode struct {
	outbound.Adapter
	options generationNodeOptions
	detour  *D.DetourDialer
	dials   atomic.Int32
	closes  atomic.Int32
}

func (n *generationNode) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	if stage == adapter.StartStateInitialize {
		scope.Add(func() error {
			n.closes.Add(1)
			return nil
		})
	}
	return nil
}

func (n *generationNode) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	n.dials.Add(1)
	if n.detour != nil {
		return n.detour.DialContext(ctx, network, destination)
	}
	if n.closes.Load() != 0 {
		return nil, net.ErrClosed
	}
	client, server := net.Pipe()
	go func() {
		defer server.Close()
		_, _ = io.Copy(server, server)
	}()
	return client, nil
}

func (*generationNode) ListenPacket(context.Context, M.Socksaddr) (net.PacketConn, error) {
	return nil, errors.New("unsupported")
}

type generationFixture struct {
	provider *provider.Adapter
	manager  *outbound.Manager
	ctx      context.Context
	scope    *adapter.Scope

	access   sync.Mutex
	fails    map[string]bool
	attempts map[string]int
	nodes    map[string][]*generationNode
}

func newGenerationFixture(t *testing.T) *generationFixture {
	t.Helper()
	fixture := &generationFixture{
		fails:    make(map[string]bool),
		attempts: make(map[string]int),
		nodes:    make(map[string][]*generationNode),
	}
	ctx := service.ContextWithPtr(context.Background(), urltest.NewHistoryStorage())
	fixture.ctx = ctx
	factory := log.NewNOPFactory()
	logger := factory.Logger()
	registry := outbound.NewRegistry()
	var manager *outbound.Manager
	outbound.Register[generationNodeOptions](registry, "gen", func(constructContext context.Context, _ adapter.Router, _ log.ContextLogger, tag string, options generationNodeOptions) (adapter.Outbound, error) {
		fixture.access.Lock()
		fixture.attempts[tag]++
		fail := fixture.fails[tag]
		fixture.access.Unlock()
		if fail {
			return nil, errors.New("transient generation build failure")
		}
		node := &generationNode{
			Adapter: outbound.NewAdapter("gen", tag, []string{"tcp"}, nil),
			options: options,
		}
		if options.Detour != "" {
			node.detour = D.NewDetour(manager, options.Detour, true).(*D.DetourDialer)
			adapter.TrackDialerReference(constructContext, node.detour.Release)
		}
		fixture.access.Lock()
		fixture.nodes[tag] = append(fixture.nodes[tag], node)
		fixture.access.Unlock()
		return node, nil
	})
	endpointManager := endpoint.NewManager(endpoint.NewRegistry())
	manager = outbound.NewManager(registry, endpointManager, "")
	manager.Initialize(func() (adapter.Outbound, error) {
		return &generationNode{Adapter: outbound.NewAdapter("gen", "direct", []string{"tcp"}, nil)}, nil
	})
	fixture.manager = manager
	scope := adapter.NewScope(ctx, logger)
	fixture.scope = scope
	t.Cleanup(func() { _ = scope.Close() })
	for _, stage := range adapter.ListStartStages {
		require.NoError(t, scope.Start("endpoint", endpointManager, stage))
		require.NoError(t, scope.Start("outbound", manager, stage))
	}
	inline := provider.NewAdapter(ctx, nil, manager, factory, logger, "p", "inline", option.ProviderHealthCheckOptions{})
	fixture.provider = &inline
	require.NoError(t, inline.Start())
	t.Cleanup(func() { _ = inline.Close() })
	return fixture
}

func (f *generationFixture) setFail(rawTag string, fail bool) {
	f.access.Lock()
	f.fails["p/"+rawTag] = fail
	f.access.Unlock()
}

func (f *generationFixture) attemptsFor(rawTag string) int {
	f.access.Lock()
	defer f.access.Unlock()
	return f.attempts["p/"+rawTag]
}

func (f *generationFixture) objects(rawTag string) []*generationNode {
	f.access.Lock()
	defer f.access.Unlock()
	return append([]*generationNode(nil), f.nodes["p/"+rawTag]...)
}

func (f *generationFixture) published(t *testing.T, rawTag string) *generationNode {
	t.Helper()
	object, found := f.provider.Outbound("p/" + rawTag)
	require.True(t, found, "p/%s must be published", rawTag)
	node, isNode := object.(*generationNode)
	require.True(t, isNode)
	return node
}

// resolved returns the exact upstream object this node's detour cache resolves. Calling it also
// takes the long-lived reference the real cache holds from the first resolution until Close.
func (f *generationFixture) resolved(t *testing.T, node *generationNode) adapter.Outbound {
	t.Helper()
	require.NotNil(t, node.detour, "node %s has no detour", node.Tag())
	upstream, err := node.detour.Dialer()
	require.NoError(t, err)
	object, isObject := upstream.(adapter.Outbound)
	require.True(t, isObject)
	return object
}

// dial runs one real dial through the node's detour cache to the leaf test node.
func (f *generationFixture) dial(t *testing.T, node *generationNode) {
	t.Helper()
	conn, err := node.DialContext(f.ctx, "tcp", M.ParseSocksaddr("127.0.0.1:1"))
	require.NoError(t, err)
	require.NoError(t, conn.Close())
}

func requireNodeCloses(t *testing.T, node *generationNode, want int32) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for node.closes.Load() != want && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	require.Equal(t, want, node.closes.Load(), "close count for %s", node.Tag())
}

func generationDocument(revisions map[string]int, detours map[string]string) []option.Outbound {
	document := make([]option.Outbound, 0, len(revisions))
	for _, tag := range []string{"entry", "middle", "front"} {
		revision, present := revisions[tag]
		if !present {
			continue
		}
		document = append(document, option.Outbound{
			Type: "gen",
			Tag:  tag,
			Options: &generationNodeOptions{
				DialerOptions: option.DialerOptions{Detour: detours[tag]},
				Revision:      revision,
			},
		})
	}
	return document
}

// TestProviderDependentRecoveryAcrossRepeatedFailures is the formal extension of the red
// TestChainAuditDependentRetry: the dependency moved in an earlier apply, the dependent failed to
// rebuild, and the SAME document is applied again. The unchanged configuration must be rebuilt
// because the dependency generation it recorded is no longer the published one.
//
// It also pins what happens in between: the failed dependent keeps its old object AND the old
// dependency stays open through the detour cache's reference, so the previous chain still dials;
// a second failure retries the dependent again without rebuilding the already-updated entry; and
// once the rebuild succeeds the retired objects close exactly once, in reference order.
func TestProviderDependentRecoveryAcrossRepeatedFailures(t *testing.T) {
	fixture := newGenerationFixture(t)
	detours := map[string]string{"front": "p/entry"}
	require.NoError(t, fixture.provider.UpdateNodes(generationDocument(map[string]int{"entry": 1, "front": 1}, detours)))
	entry1 := fixture.published(t, "entry")
	front1 := fixture.published(t, "front")
	require.Equal(t, 1, fixture.attemptsFor("entry"))
	require.Equal(t, 1, fixture.attemptsFor("front"))
	require.Same(t, entry1, fixture.resolved(t, front1), "the initial cache resolves the initial entry")
	fixture.dial(t, front1)
	require.EqualValues(t, 1, entry1.dials.Load())

	fixture.setFail("front", true)
	require.ErrorContains(t,
		fixture.provider.UpdateNodes(generationDocument(map[string]int{"entry": 2, "front": 1}, detours)),
		"transient generation build failure")
	entry2 := fixture.published(t, "entry")
	require.NotSame(t, entry1, entry2, "the entry itself was replaced")
	require.Same(t, front1, fixture.published(t, "front"), "the failed dependent keeps its old object")
	require.Equal(t, 2, fixture.attemptsFor("entry"))
	require.Equal(t, 2, fixture.attemptsFor("front"))
	require.Zero(t, entry1.closes.Load(), "the retained dependent's detour cache still owns the old entry")
	require.Zero(t, front1.closes.Load())
	fixture.dial(t, front1)
	require.EqualValues(t, 2, entry1.dials.Load(), "the old chain still dials while the dependent is retained")
	require.Zero(t, entry2.dials.Load())

	// The SAME document (and the SAME unchanged dependent configuration) applied again: the entry
	// is unchanged and must NOT be rebuilt again, while the dependent IS retried and fails again.
	require.ErrorContains(t,
		fixture.provider.UpdateNodes(generationDocument(map[string]int{"entry": 2, "front": 1}, detours)),
		"transient generation build failure")
	require.Equal(t, 2, fixture.attemptsFor("entry"), "an already-updated entry is not rebuilt again")
	require.Equal(t, 3, fixture.attemptsFor("front"), "the failed dependent is retried on the same document")
	require.Same(t, entry2, fixture.published(t, "entry"))
	require.Same(t, front1, fixture.published(t, "front"))
	fixture.dial(t, front1)
	require.EqualValues(t, 3, entry1.dials.Load())
	require.Zero(t, entry1.closes.Load())

	fixture.setFail("front", false)
	require.NoError(t, fixture.provider.UpdateNodes(generationDocument(map[string]int{"entry": 2, "front": 1}, detours)))
	require.Equal(t, 2, fixture.attemptsFor("entry"))
	require.Equal(t, 4, fixture.attemptsFor("front"))
	front3 := fixture.published(t, "front")
	require.NotSame(t, front1, front3)
	require.Same(t, entry2, fixture.resolved(t, front3), "the rebuilt dependent resolves the new entry generation")
	fixture.dial(t, front3)
	require.EqualValues(t, 1, entry2.dials.Load(), "the new dial goes through the new entry")
	requireNodeCloses(t, front1, 1)
	requireNodeCloses(t, entry1, 1)

	// An unchanged document whose dependency is already current rebuilds nothing.
	require.NoError(t, fixture.provider.UpdateNodes(generationDocument(map[string]int{"entry": 2, "front": 1}, detours)))
	require.Equal(t, 2, fixture.attemptsFor("entry"))
	require.Equal(t, 4, fixture.attemptsFor("front"))
	require.Same(t, entry2, fixture.published(t, "entry"))
	require.Same(t, front3, fixture.published(t, "front"))

	require.NoError(t, fixture.provider.Close())
	requireNodeCloses(t, front3, 1)
	requireNodeCloses(t, entry2, 1)
}

// TestProviderThreeHopMiddleFailureRetriesAndPropagates is the three-node chain
// entry -> middle -> front where the MIDDLE node is the one that fails to rebuild after entry
// changed. The downstream node must not be churned by the failed round (its object is still built
// on the middle object, which did not change), the old chain must keep dialling, and the first
// successful middle rebuild must propagate to the downstream in the same apply.
func TestProviderThreeHopMiddleFailureRetriesAndPropagates(t *testing.T) {
	fixture := newGenerationFixture(t)
	detours := map[string]string{"middle": "p/entry", "front": "p/middle"}
	require.NoError(t, fixture.provider.UpdateNodes(generationDocument(map[string]int{"entry": 1, "middle": 1, "front": 1}, detours)))
	entry1 := fixture.published(t, "entry")
	middle1 := fixture.published(t, "middle")
	front1 := fixture.published(t, "front")
	require.Same(t, middle1, fixture.resolved(t, front1))
	require.Same(t, entry1, fixture.resolved(t, middle1))
	fixture.dial(t, front1)
	require.EqualValues(t, 1, entry1.dials.Load())

	fixture.setFail("middle", true)
	require.ErrorContains(t,
		fixture.provider.UpdateNodes(generationDocument(map[string]int{"entry": 2, "middle": 1, "front": 1}, detours)),
		"transient generation build failure")
	entry2 := fixture.published(t, "entry")
	require.NotSame(t, entry1, entry2, "the entry changed successfully")
	require.Same(t, middle1, fixture.published(t, "middle"), "the failed middle keeps its old object")
	require.Same(t, front1, fixture.published(t, "front"), "the downstream is still built on the unchanged middle object")
	require.Equal(t, 2, fixture.attemptsFor("entry"))
	require.Equal(t, 2, fixture.attemptsFor("middle"))
	require.Equal(t, 1, fixture.attemptsFor("front"), "a failed middle must not churn the downstream")
	require.Zero(t, entry1.closes.Load(), "the middle's resolved detour cache keeps the old entry alive")
	require.Zero(t, middle1.closes.Load())
	require.Zero(t, front1.closes.Load())
	fixture.dial(t, front1)
	require.EqualValues(t, 2, entry1.dials.Load(), "the old three-node chain still dials")

	// A second failing apply retries the middle, but does not touch entry or the downstream.
	require.ErrorContains(t,
		fixture.provider.UpdateNodes(generationDocument(map[string]int{"entry": 2, "middle": 1, "front": 1}, detours)),
		"transient generation build failure")
	require.Equal(t, 2, fixture.attemptsFor("entry"))
	require.Equal(t, 3, fixture.attemptsFor("middle"))
	require.Equal(t, 1, fixture.attemptsFor("front"))
	require.Same(t, middle1, fixture.published(t, "middle"))
	require.Same(t, front1, fixture.published(t, "front"))
	fixture.dial(t, front1)
	require.EqualValues(t, 3, entry1.dials.Load())
	require.Zero(t, entry1.closes.Load())

	fixture.setFail("middle", false)
	require.NoError(t, fixture.provider.UpdateNodes(generationDocument(map[string]int{"entry": 2, "middle": 1, "front": 1}, detours)))
	require.Equal(t, 2, fixture.attemptsFor("entry"), "the already-current entry is reused")
	require.Equal(t, 4, fixture.attemptsFor("middle"))
	require.Equal(t, 2, fixture.attemptsFor("front"), "the rebuilt middle propagates to the downstream in the same apply")
	middle3 := fixture.published(t, "middle")
	front3 := fixture.published(t, "front")
	require.NotSame(t, middle1, middle3)
	require.NotSame(t, front1, front3)
	require.Same(t, entry2, fixture.resolved(t, middle3))
	require.Same(t, middle3, fixture.resolved(t, front3))
	fixture.dial(t, front3)
	require.EqualValues(t, 1, entry2.dials.Load(), "the new dial traverses the new three-node chain")
	requireNodeCloses(t, front1, 1)
	requireNodeCloses(t, middle1, 1)
	requireNodeCloses(t, entry1, 1)

	require.NoError(t, fixture.provider.UpdateNodes(generationDocument(map[string]int{"entry": 2, "middle": 1, "front": 1}, detours)))
	require.Equal(t, 2, fixture.attemptsFor("entry"))
	require.Equal(t, 4, fixture.attemptsFor("middle"))
	require.Equal(t, 2, fixture.attemptsFor("front"))
	require.Same(t, middle3, fixture.published(t, "middle"))
	require.Same(t, front3, fixture.published(t, "front"))

	require.NoError(t, fixture.provider.Close())
	requireNodeCloses(t, front3, 1)
	requireNodeCloses(t, middle3, 1)
	requireNodeCloses(t, entry2, 1)
}

// TestProviderDependentRecoveryClosesRetiredObjectsAfterTheGroupRound adds the publication-barrier
// half: with a subscribed group, UpdateNodes alone does not end the retirement wait. The retired
// dependent and the old dependency it kept alive stay open - and the old chain stays dialable -
// until a group round succeeds. A refused group round does not close them; the next successful
// round closes the retired dependent first, which releases its cached detour reference and only
// then lets the retired dependency close.
func TestProviderDependentRecoveryClosesRetiredObjectsAfterTheGroupRound(t *testing.T) {
	fixture := newGenerationFixture(t)
	detours := map[string]string{"front": "p/entry"}
	require.NoError(t, fixture.provider.UpdateNodes(generationDocument(map[string]int{"entry": 1, "front": 1}, detours)))
	entry1 := fixture.published(t, "entry")
	front1 := fixture.published(t, "front")
	require.Same(t, entry1, fixture.resolved(t, front1))
	fixture.dial(t, front1)

	var reject atomic.Bool
	var calls atomic.Int32
	element := fixture.provider.RegisterCallback(func(string) error {
		calls.Add(1)
		if reject.Load() {
			return errors.New("group round refused")
		}
		return nil
	})
	t.Cleanup(func() { fixture.provider.UnregisterCallback(element) })
	require.NoError(t, fixture.provider.UpdateGroups())

	fixture.setFail("front", true)
	require.ErrorContains(t,
		fixture.provider.UpdateNodes(generationDocument(map[string]int{"entry": 2, "front": 1}, detours)),
		"transient generation build failure")
	require.NoError(t, fixture.provider.UpdateGroups())
	entry2 := fixture.published(t, "entry")
	require.Same(t, front1, fixture.published(t, "front"))
	require.Zero(t, entry1.closes.Load(), "the old entry is alive: the retained front's cached detour still owns it")
	fixture.dial(t, front1)

	fixture.setFail("front", false)
	require.NoError(t, fixture.provider.UpdateNodes(generationDocument(map[string]int{"entry": 2, "front": 1}, detours)))
	front2 := fixture.published(t, "front")
	require.NotSame(t, front1, front2)
	require.Same(t, entry2, fixture.resolved(t, front2))
	require.Zero(t, front1.closes.Load(), "UpdateNodes alone must not close the retired dependent before the group round")
	require.Zero(t, entry1.closes.Load(), "the retired dependency waits for the retired dependent's reference")
	fixture.dial(t, front1)
	fixture.dial(t, front2)
	require.Greater(t, calls.Load(), int32(0))

	reject.Store(true)
	require.ErrorContains(t, fixture.provider.UpdateGroups(), "group round refused")
	require.Zero(t, front1.closes.Load(), "a refused group round must not close the previous generation")
	require.Zero(t, entry1.closes.Load())

	reject.Store(false)
	require.NoError(t, fixture.provider.UpdateGroups())
	requireNodeCloses(t, front1, 1)
	requireNodeCloses(t, entry1, 1)
	require.Same(t, front2, fixture.published(t, "front"))
	require.Same(t, entry2, fixture.published(t, "entry"))
}
