package provider_test

import (
	"context"
	"errors"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/endpoint"
	"github.com/sagernet/sing-box/adapter/outbound"
	"github.com/sagernet/sing-box/adapter/provider"
	D "github.com/sagernet/sing-box/common/dialer"
	"github.com/sagernet/sing-box/common/urltest"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/service"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestChainAuditDependentRetry(t *testing.T) {
	ctx := service.ContextWithPtr(context.Background(), urltest.NewHistoryStorage())
	factory := log.NewNOPFactory()
	registry := outbound.NewRegistry()
	failFront := false
	frontBuilds := 0
	var manager *outbound.Manager
	var frontCache *D.DetourDialer
	outbound.Register[nodeOptions](registry, "test", func(_ context.Context, _ adapter.Router, _ log.ContextLogger, tag string, opts nodeOptions) (adapter.Outbound, error) {
		if tag == "p/front" {
			frontBuilds++
			if failFront {
				return nil, errors.New("transient front rebuild failure")
			}
			frontCache = D.NewDetour(manager, "p/entry", true).(*D.DetourDialer)
			t.Cleanup(frontCache.Release)
		}
		return &testNode{Adapter: outbound.NewAdapterWithDialerOptions("test", tag, []string{"tcp"}, opts.DialerOptions), options: opts}, nil
	})
	ep := endpoint.NewManager(endpoint.NewRegistry())
	manager = outbound.NewManager(registry, ep, "")
	manager.Initialize(func() (adapter.Outbound, error) {
		return &testNode{Adapter: outbound.NewAdapter("test", "default", []string{"tcp"}, nil)}, nil
	})
	scope := adapter.NewScope(ctx, factory.Logger())
	t.Cleanup(func() { _ = scope.Close() })
	for _, stage := range adapter.ListStartStages {
		require.NoError(t, scope.Start("endpoint", ep, stage))
		require.NoError(t, scope.Start("outbound", manager, stage))
	}
	p := provider.NewAdapter(ctx, nil, manager, factory, factory.Logger(), "p", "inline", option.ProviderHealthCheckOptions{})
	require.NoError(t, p.Start())
	t.Cleanup(func() { _ = p.Close() })
	doc := func(rev int) []option.Outbound {
		return []option.Outbound{
			{Type: "test", Tag: "entry", Options: &nodeOptions{Revision: rev}},
			{Type: "test", Tag: "front", Options: &nodeOptions{DialerOptions: option.DialerOptions{Detour: "p/entry"}}},
		}
	}
	require.NoError(t, p.UpdateNodes(doc(1)))
	oldFront, _ := p.Outbound("p/front")
	oldEntry, _ := p.Outbound("p/entry")
	cacheBefore := frontCache
	resolved, err := cacheBefore.Dialer()
	require.NoError(t, err)
	require.Same(t, oldEntry, resolved)
	failFront = true
	require.ErrorContains(t, p.UpdateNodes(doc(2)), "transient front rebuild failure")
	currentEntry, _ := p.Outbound("p/entry")
	require.NotSame(t, oldEntry, currentEntry)
	currentFront, _ := p.Outbound("p/front")
	require.Same(t, oldFront, currentFront)
	require.Equal(t, 2, frontBuilds)
	failFront = false
	require.NoError(t, p.UpdateNodes(doc(2)))
	recovered, _ := p.Outbound("p/front")
	resolved, err = cacheBefore.Dialer()
	require.NoError(t, err)
	t.Logf("cached entry remains old generation: %v, current entry is different: %v", resolved == oldEntry, resolved != currentEntry)
	require.Equal(t, 3, frontBuilds, "the failed dependent must retry when the same document is applied")
	require.NotSame(t, oldFront, recovered)
}
