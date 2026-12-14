package certificate

// The manager's ownership rules, pinned where a config decode cannot see them.
//
// # Why these cases exist
//
// A certificate provider is the thing a TLS inbound's `certificate_provider` reference resolves to,
// and the provider constructors are not free: ACME opens an account and a solver, the Tailscale and
// Origin CA providers hold credentials and an HTTP client. `Manager.Create` therefore has one rule
// that is not visible in its signature: a DUPLICATE TAG MUST BE REJECTED BEFORE ANYTHING IS BUILT.
//
// The rule is written in the source as a pre-check plus a re-check under the lock, and the failure
// mode it prevents is quiet rather than loud: constructing first and replacing afterwards discards
// an object whose side effects cannot be undone, and it silently runs a configuration the user did
// not write. A serial config decode never reaches the race, so the only way to keep the pre-check
// from being "simplified" away is to assert the constructor CALL COUNT - the value a reader cannot
// verify by looking at the returned error.

import (
	"context"
	"crypto/tls"
	"errors"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"

	"github.com/stretchr/testify/require"
)

type fakeProvider struct {
	providerType string
	providerTag  string
	startStages  []adapter.StartStage
	startErr     error
	closed       bool
}

func (p *fakeProvider) Type() string { return p.providerType }
func (p *fakeProvider) Tag() string  { return p.providerTag }

func (p *fakeProvider) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	p.startStages = append(p.startStages, stage)
	if scope != nil {
		scope.Add(func() error {
			p.closed = true
			return nil
		})
	}
	return p.startErr
}

func (p *fakeProvider) Close() error {
	p.closed = true
	return nil
}

func (p *fakeProvider) GetCertificate(*tls.ClientHelloInfo) (*tls.Certificate, error) {
	return nil, errors.New("fake provider has no certificate")
}

// fakeRegistry counts constructors, which is the observable the duplicate rule is about.
type fakeRegistry struct {
	createCalls int
	failWith    error
	built       []*fakeProvider
}

func (r *fakeRegistry) OptionTypes() []string { return []string{"fake"} }

func (r *fakeRegistry) CreateOptions(string) (any, bool) { return nil, true }

func (r *fakeRegistry) Create(_ context.Context, _ log.ContextLogger, tag string, providerType string, _ any) (adapter.CertificateProviderService, error) {
	r.createCalls++
	if r.failWith != nil {
		return nil, r.failWith
	}
	provider := &fakeProvider{providerType: providerType, providerTag: tag}
	r.built = append(r.built, provider)
	return provider, nil
}

func testLogger() log.ContextLogger {
	return log.NewNOPFactory().Logger()
}

// TestCreateRejectsADuplicateTagBeforeConstructingIt is the ownership rule: the second Create must
// fail without running a second constructor, and the first provider must stay installed.
func TestCreateRejectsADuplicateTagBeforeConstructingIt(t *testing.T) {
	registry := &fakeRegistry{}
	manager := NewManager(registry)

	require.NoError(t, manager.Create(context.Background(), testLogger(), "edge", "fake", nil))
	require.Equal(t, 1, registry.createCalls)

	err := manager.Create(context.Background(), testLogger(), "edge", "fake", nil)
	require.Error(t, err)
	require.Contains(t, err.Error(), "already exists")
	require.Equal(t, 1, registry.createCalls,
		"a duplicate tag must be rejected before its constructor runs: the constructor's side effects cannot be undone")
	require.Len(t, manager.CertificateProviders(), 1)
	provider, found := manager.Get("edge")
	require.True(t, found)
	require.Equal(t, "edge", provider.Tag())
}

// TestAFailedConstructLeavesNoEntry pins the other half: a constructor error must not leave a
// placeholder that would make the tag look taken to the next Create.
func TestAFailedConstructLeavesNoEntry(t *testing.T) {
	registry := &fakeRegistry{failWith: errors.New("acme account unavailable")}
	manager := NewManager(registry)

	err := manager.Create(context.Background(), testLogger(), "edge", "fake", nil)
	require.Error(t, err)
	require.Contains(t, err.Error(), "acme account unavailable")
	_, found := manager.Get("edge")
	require.False(t, found)
	require.Empty(t, manager.CertificateProviders())
}

// TestStartRunsEveryProviderAtTheGivenStage pins that the manager is a real lifecycle owner: every
// created provider participates in the Box scope at the stage the manager was started with, not
// lazily on first certificate request.
func TestStartRunsEveryProviderAtTheGivenStage(t *testing.T) {
	registry := &fakeRegistry{}
	manager := NewManager(registry)
	for _, tag := range []string{"one", "two"} {
		require.NoError(t, manager.Create(context.Background(), testLogger(), tag, "fake", nil))
	}

	scope := adapter.NewScope(context.Background(), testLogger())
	require.NoError(t, manager.Start(adapter.StartStateInitialize, scope))
	for _, provider := range registry.built {
		require.Equal(t, []adapter.StartStage{adapter.StartStateInitialize}, provider.startStages,
			"provider %q was not started by the manager", provider.Tag())
	}
	require.NoError(t, scope.Close())
}

// TestAProviderStartFailureStopsTheManager pins the error contract: the failing provider is named
// with its type and tag, and the failure reaches the caller instead of being logged and swallowed.
func TestAProviderStartFailureStopsTheManager(t *testing.T) {
	registry := &fakeRegistry{}
	manager := NewManager(registry)
	require.NoError(t, manager.Create(context.Background(), testLogger(), "broken", "fake", nil))
	registry.built[0].startErr = errors.New("solver unavailable")

	scope := adapter.NewScope(context.Background(), testLogger())
	err := manager.Start(adapter.StartStateInitialize, scope)
	require.Error(t, err)
	require.Contains(t, err.Error(), "certificate-provider/fake[broken]")
	require.Contains(t, err.Error(), "solver unavailable")
	_ = scope.Close()
}

// TestResolveReturnsTheRegisteredSharedProvider pins that a shared reference resolves by tag and
// does not construct a second provider.
func TestResolveReturnsTheRegisteredSharedProvider(t *testing.T) {
	registry := &fakeRegistry{}
	manager := NewManager(registry)
	require.NoError(t, manager.Create(context.Background(), testLogger(), "edge", "fake", nil))

	resolved, err := manager.Resolve(context.Background(), testLogger(), &option.CertificateProviderOptions{Tag: "edge"})
	require.NoError(t, err)
	require.Same(t, registry.built[0], resolved)
	require.Equal(t, 1, registry.createCalls, "a shared reference must not run a constructor")
}

// TestResolveMissingSharedProviderFails pins the shared-reference error instead of a nil provider.
func TestResolveMissingSharedProviderFails(t *testing.T) {
	registry := &fakeRegistry{}
	manager := NewManager(registry)

	resolved, err := manager.Resolve(context.Background(), testLogger(), &option.CertificateProviderOptions{Tag: "missing"})
	require.Nil(t, resolved)
	require.ErrorContains(t, err, "certificate provider not found: missing")
	require.Equal(t, 0, registry.createCalls)
	require.Empty(t, manager.CertificateProviders())
}

// TestResolveInlineCreatesAndManagerOwnsItsLifecycle pins the unified ownership: an inline provider
// is created with an empty tag, registered with the manager, started by every manager stage, and
// released when the scope the manager started it in is closed.
func TestResolveInlineCreatesAndManagerOwnsItsLifecycle(t *testing.T) {
	registry := &fakeRegistry{}
	manager := NewManager(registry)

	resolved, err := manager.Resolve(context.Background(), testLogger(), &option.CertificateProviderOptions{
		Type:    "fake",
		Options: nil,
	})
	require.NoError(t, err)
	require.Equal(t, 1, registry.createCalls)
	require.Equal(t, "", resolved.Tag(), "an inline provider is not addressable by a shared tag")
	require.Equal(t, []adapter.CertificateProviderService{resolved}, manager.CertificateProviders())
	_, found := manager.Get("")
	require.False(t, found, "an inline provider must not enter the shared tag index")

	scope := adapter.NewScope(context.Background(), testLogger())
	for _, stage := range adapter.ListStartStages {
		require.NoError(t, manager.Start(stage, scope))
	}
	require.Equal(t, adapter.ListStartStages, registry.built[0].startStages)
	require.False(t, registry.built[0].closed)
	require.NoError(t, scope.Close())
	require.True(t, registry.built[0].closed, "the manager scope must release inline provider cleanups")
}

// TestResolveInlineFailureLeavesNoProvider pins the failure half: a constructor error is wrapped
// and leaves neither a registered provider nor a tag entry.
func TestResolveInlineFailureLeavesNoProvider(t *testing.T) {
	registry := &fakeRegistry{failWith: errors.New("acme account unavailable")}
	manager := NewManager(registry)

	resolved, err := manager.Resolve(context.Background(), testLogger(), &option.CertificateProviderOptions{Type: "fake"})
	require.Nil(t, resolved)
	require.ErrorContains(t, err, "create inline certificate provider")
	require.ErrorContains(t, err, "acme account unavailable")
	require.Empty(t, manager.CertificateProviders())
}

// TestInlineProviderFailureNameOmitsEmptyTag pins the diagnostic name for the tagless inline shape.
func TestInlineProviderFailureNameOmitsEmptyTag(t *testing.T) {
	registry := &fakeRegistry{}
	manager := NewManager(registry)
	_, err := manager.Resolve(context.Background(), testLogger(), &option.CertificateProviderOptions{Type: "fake"})
	require.NoError(t, err)
	registry.built[0].startErr = errors.New("solver unavailable")

	scope := adapter.NewScope(context.Background(), testLogger())
	err = manager.Start(adapter.StartStateInitialize, scope)
	require.ErrorContains(t, err, "certificate-provider/fake")
	require.NotContains(t, err.Error(), "certificate-provider/fake[]")
	_ = scope.Close()
}
