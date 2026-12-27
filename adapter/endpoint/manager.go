package endpoint

import (
	"context"
	"sync"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing/common"
	E "github.com/sagernet/sing/common/exceptions"
)

var _ adapter.EndpointManager = (*Manager)(nil)

type Manager struct {
	registry         adapter.EndpointRegistry
	access           sync.Mutex
	scope            *adapter.Scope
	endpoints        []adapter.Endpoint
	endpointByTag    map[string]adapter.Endpoint
	dialerReferences map[adapter.Endpoint]*adapter.DialerReferenceCollector
}

func NewManager(registry adapter.EndpointRegistry) *Manager {
	return &Manager{
		registry:         registry,
		endpointByTag:    make(map[string]adapter.Endpoint),
		dialerReferences: make(map[adapter.Endpoint]*adapter.DialerReferenceCollector),
	}
}

func (m *Manager) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	m.access.Lock()
	defer m.access.Unlock()
	if stage == adapter.StartStateInitialize {
		m.scope = scope
		for _, endpoint := range m.endpoints {
			if references := m.dialerReferences[endpoint]; references != nil {
				scope.Add(func() error {
					references.Release()
					return nil
				})
			}
		}
	}
	if stage == adapter.StartStateStart {
		return nil
	}
	for _, endpoint := range m.endpoints {
		name := "endpoint/" + endpoint.Type() + "[" + endpoint.Tag() + "]"
		err := scope.Start(name, endpoint, stage)
		if err != nil {
			return err
		}
	}
	return nil
}

func (m *Manager) StartEndpoint(endpoint adapter.Endpoint) error {
	return m.StartEndpointStage(endpoint, adapter.StartStateStart)
}

// StartEndpointStage runs one lifecycle stage of one endpoint in the endpoint manager's own
// per-endpoint Scope - the Scope Initialize and StartEndpoint gave that endpoint. This is the
// only safe way to run a late stage (the `tools` commands' post-start/finish-start) for a single
// endpoint: the Box root Scope keys children by component too, but at a different parent, so
// s.scope.Start(endpoint) would create a SECOND Scope for the endpoint and split its cleanups,
// cancellation and owner boundary across two parents instead of extending the one it already has.
func (m *Manager) StartEndpointStage(endpoint adapter.Endpoint, stage adapter.StartStage) error {
	m.access.Lock()
	scope := m.scope
	m.access.Unlock()
	if scope == nil {
		return E.New("endpoint manager is not initialized")
	}
	return scope.Start("endpoint/"+endpoint.Type()+"["+endpoint.Tag()+"]", endpoint, stage)
}

func (m *Manager) Endpoints() []adapter.Endpoint {
	m.access.Lock()
	defer m.access.Unlock()
	return m.endpoints
}

func (m *Manager) Get(tag string) (adapter.Endpoint, bool) {
	m.access.Lock()
	defer m.access.Unlock()
	endpoint, found := m.endpointByTag[tag]
	return endpoint, found
}

func (m *Manager) Create(ctx context.Context, router adapter.Router, logger log.ContextLogger, tag string, outboundType string, options any) error {
	// Reject a duplicate BEFORE constructing anything.
	//
	// Constructing first and replacing afterwards discards an object whose constructor side effects
	// cannot be undone - a bridge outbound claims a process-global slot at construction, for example
	// - and it silently runs a configuration the user did not write.
	m.access.Lock()
	if _, loaded := m.endpointByTag[tag]; loaded {
		m.access.Unlock()
		return E.New("endpoint ", tag, " already exists")
	}
	m.access.Unlock()

	ctx, dialerReferences := adapter.WithDialerReferenceCollector(ctx)
	endpoint, err := m.registry.Create(ctx, router, logger, tag, outboundType, options)
	if err != nil {
		dialerReferences.Release()
		return err
	}
	m.access.Lock()
	// Re-check under the lock: the constructor runs outside it, so another goroutine may have
	// installed this tag meanwhile. The loser releases what it built rather than leaking it.
	if _, loaded := m.endpointByTag[tag]; loaded {
		m.access.Unlock()
		// Cleanup can call back into the detour/endpoint graph; it must run outside the namespace
		// lock or a losing constructor that resolved an endpoint detour would deadlock on Get().
		dialerReferences.Release()
		_ = common.Close(endpoint)
		return E.New("endpoint ", tag, " already exists")
	}
	m.endpoints = append(m.endpoints, endpoint)
	m.endpointByTag[tag] = endpoint
	if dialerReferences.HasReferences() {
		m.dialerReferences[endpoint] = dialerReferences
	}
	m.access.Unlock()
	return nil
}
