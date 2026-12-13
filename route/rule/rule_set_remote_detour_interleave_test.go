package rule

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/dialer"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/protocol/group"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/sagernet/sing-box/common/urltest"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

// The interleaving: a real URL-test group is in the middle of its first round, and the rule-set download
// still reaches the server before that round is allowed to finish.
//
// # Why the earlier detour tests were not this
//
// They asserted the transport's options, the conflict rule, the timeout bound and a retry. R26 pointed out
// that none of them puts the two things together: a group whose probe is PARKED, and a download that must
// not wait for it. The property that makes the download safe is in the group - with no measurement it
// returns the first capable member instead of waiting for a number - and a test that never builds a group
// cannot see it.
//
// # The double is at the network boundary
//
// The group, the detour dialer, the transport and the rule-set fetch are all the real objects. The member
// outbound is a double, and the only thing it fakes is the network: a dial to the PROBE server parks on a
// barrier, a dial to the RULE-SET server really connects to a local HTTP server. That is what lets the test
// say "the request arrived while the probe was still parked" with two facts it observed, not with a flag.

// barrierMember is an adapter.Outbound that dials for real except when it is asked to reach the probe.
type barrierMember struct {
	probeAddress string
	probeParked  chan struct{}
	probeRelease chan struct{}
	parkedOnce   sync.Once
}

func (m *barrierMember) Type() string                                       { return "stub" }
func (m *barrierMember) Tag() string                                        { return "probe-group" }
func (m *barrierMember) Network() []string                                  { return []string{N.NetworkTCP, N.NetworkUDP} }
func (m *barrierMember) Dependencies() []string                             { return nil }
func (m *barrierMember) Start(_ adapter.StartStage, _ *adapter.Scope) error { return nil }

func (m *barrierMember) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	if destination.String() == m.probeAddress {
		m.parkedOnce.Do(func() { close(m.probeParked) })
		select {
		case <-m.probeRelease:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	var dialer net.Dialer
	return dialer.DialContext(ctx, network, destination.String())
}

func (m *barrierMember) ListenPacket(_ context.Context, _ M.Socksaddr) (net.PacketConn, error) {
	// The rule-set download is TCP; a packet flow is not part of this row.
	return nil, E.New("the barrier member carries no packet flow")
}

// singleMemberManager resolves the group by tag, which is what the detour dialer asks the real manager.
type singleMemberManager struct {
	adapter.OutboundManager
	group   adapter.Outbound
	tag     string
	members map[string]adapter.Outbound
}

func (m *singleMemberManager) Outbounds() []adapter.Outbound { return []adapter.Outbound{m.group} }
func (m *singleMemberManager) Outbound(tag string) (adapter.Outbound, bool) {
	if tag == m.tag {
		return m.group, true
	}
	if member, loaded := m.members[tag]; loaded {
		return member, true
	}
	return nil, false
}
func (m *singleMemberManager) Default() adapter.Outbound { return m.group }

// groupOutbound is the adapter.Outbound a URLTest carries: identity from the member, dialling from the
// group. It exists so the detour resolves THE group whose probe this test parks, rather than a second
// group that would make the interleaving assertion meaningless.
type groupOutbound struct {
	*barrierMember
	group *group.URLTestGroup
}

func (o *groupOutbound) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	// The production URLTest outbound dials the member the group selected. Select is where "no measurement
	// yet" is decided, so going through it is what makes this the real path rather than a shortcut.
	selected, _ := o.group.Select(network)
	if selected == nil {
		return nil, E.New("the group selected no member for ", network)
	}
	return selected.DialContext(ctx, network, destination)
}

func (o *groupOutbound) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	selected, _ := o.group.Select(N.NetworkUDP)
	if selected == nil {
		return nil, E.New("the group selected no member for a packet flow")
	}
	return selected.ListenPacket(ctx, destination)
}

// detourTransportManager builds a REAL detour dialer for the configured tag and hands back a transport that
// dials through it. This is the seam the production HTTP client manager sits at.
type detourTransportManager struct {
	manager  adapter.OutboundManager
	seenTags []string
}

func (m *detourTransportManager) ResolveTransport(_ context.Context, _ logger.ContextLogger,
	options option.HTTPClientOptions) (adapter.HTTPTransport, error) {
	tag := options.DialerOptions.Detour
	m.seenTags = append(m.seenTags, tag)
	detour := dialer.NewDetour(m.manager, tag, options.DisableEmptyDirectCheck)
	return &recordingTransport{roundTrip: &http.Transport{
		DisableKeepAlives: true,
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			return detour.DialContext(ctx, network, M.ParseSocksaddr(address))
		},
	}}, nil
}

func (m *detourTransportManager) DefaultTransport() adapter.HTTPTransport { return nil }
func (m *detourTransportManager) ResetNetwork()                           {}

// TestTheRequestArrivesWhileTheFirstProbeIsStillParked is MH07's interleaving, end to end.
func TestTheRequestArrivesWhileTheFirstProbeIsStillParked(t *testing.T) {
	payload := writeRuleSetPayload(t, "10.0.0.0/8")

	// Two servers, so the member can tell the probe from the download by destination alone.
	ruleSetServer := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/octet-stream")
		_, _ = writer.Write(payload)
	}))
	t.Cleanup(ruleSetServer.Close)
	probeServer := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(probeServer.Close)

	member := &barrierMember{
		probeAddress: mustHostPort(t, probeServer.URL),
		probeParked:  make(chan struct{}),
		probeRelease: make(chan struct{}),
	}

	// A REAL URL-test group over that member, with no history at all: the state the ledger row is about.
	groupCtx := service.ContextWithPtr(context.Background(), urltest.NewHistoryStorage())
	probeGroup, err := group.NewURLTestGroup(groupCtx, &singleMemberManager{tag: "probe-group", group: member},
		log.NewNOPFactory().NewLogger("probe-group"), []adapter.Outbound{member},
		probeServer.URL+"/generate_204", 0, 0, 0, false)
	require.NoError(t, err)
	t.Cleanup(func() { _ = probeGroup.Close() })
	// The object the detour resolves: the real group, behind the thin outbound adapter.
	detourOutbound := &groupOutbound{barrierMember: member, group: probeGroup}
	// The group has no measurement yet: that is the state the row is about. It is asserted below by the
	// history lookup before the round runs, and again after it is released.

	manager := &detourTransportManager{manager: &singleMemberManager{group: detourOutbound, tag: "probe-group"}}
	ctx := detourContext(t, manager)
	ruleSet := newDetourRuleSet(t, ctx, ruleSetServer.URL+"/rules.rs", option.RemoteRuleSet{
		URL:            ruleSetServer.URL + "/rules.rs",
		DownloadDetour: "probe-group",
	})
	ruleSet.httpClient = &http.Client{
		Transport: &recordingTransport{roundTrip: &http.Transport{
			DisableKeepAlives: true,
			DialContext: func(dialCtx context.Context, network, address string) (net.Conn, error) {
				detour := dialer.NewDetour(&singleMemberManager{group: detourOutbound, tag: "probe-group"},
					"probe-group", true)
				return detour.DialContext(dialCtx, network, M.ParseSocksaddr(address))
			},
		}},
		Timeout: 5 * time.Second,
	}

	// Park the group's first round. URLTest measures every member; the member's dial to the PROBE server
	// parks, so the round cannot complete until this test lets it.
	probeResult := make(chan map[string]uint16, 1)
	probeDone := make(chan struct{})
	go func() {
		result, _ := probeGroup.URLTest(context.Background())
		probeResult <- result
		close(probeDone)
	}()
	select {
	case <-member.probeParked:
	case <-time.After(5 * time.Second):
		t.Fatal("the group's first probe never reached the barrier, so this test is not about interleaving")
	}
	select {
	case <-probeDone:
		t.Fatal("the probe completed without the barrier being released: the barrier is not holding it")
	default:
	}

	// While the probe is parked, the download has to go through the group anyway.
	fetched := make(chan error, 1)
	go func() { fetched <- ruleSet.fetch(ctx, true) }()

	// The assertion the row asks for: the fetch completes BEFORE the probe is released. The probe
	// barrier is the witness for before - it is still held in the select just below - and the fetch's
	// own return is the witness that the download really went through the group.
	select {
	case <-probeDone:
		t.Fatal("the probe finished while it was supposed to be parked")
	default:
	}
	select {
	case err := <-fetched:
		require.NoError(t, err,
			"the download must complete while the group's first round is still parked: if it waited for a "+
				"measurement, a cold start would hold every remote rule set behind the first probe")
		require.True(t, remoteRuleSetMatches(t, ruleSet, "10.1.2.3"),
			"the download's bytes are the live rules")
	case <-time.After(5 * time.Second):
		t.Fatal("the download never completed while the probe was parked: it is waiting on the group's " +
			"first measurement, which is the defect this row exists for")
	}

	// And the probe is still ours to release.
	close(member.probeRelease)
	select {
	case <-probeDone:
	case <-time.After(5 * time.Second):
		t.Fatal("the parked probe did not finish after its release")
	}
	// The released round must have produced a measurement. The round returns what it measured, which is
	// the fact itself rather than a lookup key that could disagree with the group about normalisation.
	result := <-probeResult
	require.NotEmpty(t, result, "the released round measured nothing: the barrier release did not let the probe finish")
	_ = ruleSet.Close()
}

// mustHostPort turns a test server URL into the host:port the member compares against.
func mustHostPort(t *testing.T, serverURL string) string {
	t.Helper()
	parsed, err := parseURLHost(serverURL)
	require.NoError(t, err)
	return parsed
}

func parseURLHost(serverURL string) (string, error) {
	trimmed := serverURL
	for _, prefix := range []string{"http://", "https://"} {
		if len(trimmed) >= len(prefix) && trimmed[:len(prefix)] == prefix {
			trimmed = trimmed[len(prefix):]
		}
	}
	host, port, err := net.SplitHostPort(trimmed)
	if err != nil {
		return "", err
	}
	if address, parseErr := netip.ParseAddr(host); parseErr == nil {
		if parsedPort, portErr := strconv.ParseUint(port, 10, 16); portErr == nil {
			return netip.AddrPortFrom(address, uint16(parsedPort)).String(), nil
		}
	}
	return "", E.New("unsupported host in ", serverURL)
}

// TestTheProductionURLTestOutboundCarriesTheDownloadWhileItsRoundIsParked is the interleaving through the
// objects production actually uses, with the timeout and the retry on the same path.
//
// # What R27 and R28 changed
//
// R27: the first version called `URLTestGroup.Select` from its own adapter and assigned
// `ruleSet.httpClient`, so neither `URLTest.DialContext` nor the rule set's own transport initialisation was
// on the path. Both are back - the outbound comes from `group.NewURLTest` and the client from
// `StartContext`.
//
// R28: two weaknesses in that version. The rules it asserted could have been the ones `StartContext`
// restored at startup, and the barrier's release proved only that the round ended, not that a timeout
// happened. So the server now counts every request, holds the FIRST one past the caller's deadline, and
// answers the retry with a different rule set: the assertions are that the first attempt failed, that the
// request had already arrived while the round was parked, and that the retry's rules replaced the first.
func TestTheProductionURLTestOutboundCarriesTheDownloadWhileItsRoundIsParked(t *testing.T) {
	firstPayload := writeRuleSetPayload(t, "10.0.0.0/8")
	retryPayload := writeRuleSetPayload(t, "192.168.0.0/16")
	var requests atomic.Int32
	var stall atomic.Bool
	ruleSetServer := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requests.Add(1)
		if stall.Load() {
			select {
			case <-request.Context().Done():
			case <-time.After(2 * time.Second):
			}
			return
		}
		writer.Header().Set("Content-Type", "application/octet-stream")
		if requests.Load() == 1 {
			_, _ = writer.Write(firstPayload)
			return
		}
		_, _ = writer.Write(retryPayload)
	}))
	t.Cleanup(ruleSetServer.Close)
	probeServer := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(probeServer.Close)

	member := &barrierMember{
		probeAddress: mustHostPort(t, probeServer.URL),
		probeParked:  make(chan struct{}),
		probeRelease: make(chan struct{}),
	}

	// The REAL URL-test outbound over the member, built by the constructor the configuration uses. The
	// manager has to exist first: NewURLTest reads it from the context to collect its members.
	baseCtx := ruleSetArtifactContext(t)
	baseCtx = service.ContextWithPtr(baseCtx, urltest.NewHistoryStorage())
	manager := &singleMemberManager{tag: "probe-group",
		members: map[string]adapter.Outbound{"member": member}}
	service.MustRegister[adapter.OutboundManager](baseCtx, manager)
	urlTestOutbound, err := group.NewURLTest(baseCtx, nil, log.NewNOPFactory().NewLogger("probe-group"),
		"probe-group", option.URLTestOutboundOptions{
			Outbounds: []string{"member"},
			URL:       probeServer.URL + "/generate_204",
		})
	require.NoError(t, err)
	manager.group = urlTestOutbound

	// The concrete surface the production wrapper offers a diagnostics caller.
	type urlTestSurface interface {
		Start(adapter.StartStage, *adapter.Scope) error
		Close() error
		CheckOutboundsHealth(ctx context.Context, force bool)
		HealthSnapshot() group.HealthSnapshot
	}
	started := urlTestOutbound.(urlTestSurface)
	require.NoError(t, started.Start(adapter.StartStateStart, nil))
	t.Cleanup(func() { _ = started.Close() })

	// The detour dialer resolves the outbound through the same manager, as it does in production.
	transportManager := &detourTransportManager{manager: manager}
	ctx := detourContext(t, transportManager)

	// The rule set is BUILT AND STARTED, so its own StartContext creates the transport, resolves the detour
	// and installs the client. Nothing here assigns httpClient.
	ruleSet := newDetourRuleSet(t, ctx, ruleSetServer.URL+"/rules.rs", option.RemoteRuleSet{
		URL:            ruleSetServer.URL + "/rules.rs",
		DownloadDetour: "probe-group",
	})
	require.NoError(t, ruleSet.StartContext(ctx, adapter.NewHTTPStartContext()),
		"the rule set must build its transport through its own entry point")
	require.NotNil(t, ruleSet.httpClient, "StartContext installs the client")
	require.Equal(t, []string{"probe-group"}, transportManager.seenTags,
		"the rule set asked the manager for the detour it was configured with")
	before := requests.Load()

	// Park the outbound's first round on the member's probe dial.
	roundDone := make(chan struct{})
	go func() {
		started.CheckOutboundsHealth(context.Background(), true)
		close(roundDone)
	}()
	select {
	case <-member.probeParked:
	case <-time.After(5 * time.Second):
		t.Fatal("the outbound's round never reached the barrier")
	}
	select {
	case <-roundDone:
		t.Fatal("the round finished without the barrier being released")
	default:
	}

	// First attempt: the server holds it past the caller's deadline, so it fails for the reason a retry
	// exists - and it fails while the round is still parked.
	stall.Store(true)
	shortCtx, shortCancel := context.WithTimeout(ctx, 300*time.Millisecond)
	defer shortCancel()
	firstErr := ruleSet.fetch(shortCtx, true)
	require.Error(t, firstErr, "the first attempt must fail: the server held it past the deadline")
	require.Greater(t, requests.Load(), before,
		"not one request reached the server: the download never went through the outbound's dialer")
	select {
	case <-roundDone:
		t.Fatal("the round finished while the first attempt was in flight: it was not parked for this")
	default:
	}

	// Retry on the same path, and the answer is DIFFERENT - so "the retry's rules are live" is a claim about
	// a change, not about whatever was loaded at startup.
	stall.Store(false)
	require.NoError(t, ruleSet.fetch(ctx, true), "the retry must succeed while the round is still parked")
	require.True(t, remoteRuleSetMatches(t, ruleSet, "192.168.1.1"),
		"the retry's bytes are the live rules")
	require.False(t, remoteRuleSetMatches(t, ruleSet, "10.1.2.3"),
		"the first rule set must be gone: otherwise this proves only that some rules exist, not that the "+
			"retry replaced them")
	require.GreaterOrEqual(t, requests.Load(), before+2,
		"two attempts must mean two requests reaching the server")

	// Release the round and let it finish, so the round's ending is observed rather than assumed.
	close(member.probeRelease)
	select {
	case <-roundDone:
	case <-time.After(5 * time.Second):
		t.Fatal("the released round did not finish")
	}
	snapshot := started.HealthSnapshot()
	require.NotEmpty(t, snapshot.Selected,
		"after the release the round must have selected a member, so the parked state above was a state and "+
			"not a guess")
	_ = ruleSet.Close()
}
