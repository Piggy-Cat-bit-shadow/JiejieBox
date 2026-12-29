package route

import (
	"context"
	"net"
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	boxdialer "github.com/sagernet/sing-box/common/dialer"
	"github.com/sagernet/sing-box/common/urltest"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/protocol/group"
	R "github.com/sagernet/sing-box/route/rule"
	"github.com/sagernet/sing/common/json/badoption"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

// routeOnlyLeaseOutbound is a connection-handler member whose IP capability can differ from its
// same-tag replacement. The embedded f2Outbound records the metadata it actually receives.
type routeOnlyLeaseOutbound struct {
	*f2Outbound
	ipOnly bool
}

func (o *routeOnlyLeaseOutbound) IPOnly(*adapter.InboundContext) bool { return o.ipOnly }

// routeOnlyReplacementLeaseManager deterministically refuses the original object once, publishes
// its same-tag replacement, and accepts the replacement. This is the handoff race the production
// retry already supports.
type routeOnlyReplacementLeaseManager struct {
	*stubOutboundManager
	old         adapter.Outbound
	replacement adapter.Outbound
	mu          sync.Mutex
	refused     bool
}

func (m *routeOnlyReplacementLeaseManager) AcquireOutbound(object adapter.Outbound) (func(), bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if object == m.old && !m.refused {
		m.refused = true
		m.byTag["proxy"] = m.replacement
		return nil, false
	}
	if object == m.old {
		return nil, false
	}
	return func() {}, true
}

func f2RouteOnlyResolveRule(t *testing.T) adapter.Rule {
	t.Helper()
	rule, err := R.NewDefaultRule(context.Background(), log.NewNOPFactory().Logger(), option.DefaultRule{
		RawDefaultRule: option.RawDefaultRule{
			Domain: badoption.Listable[string]{f2TargetName},
		},
		RuleAction: option.RuleAction{
			Action:         "resolve",
			ResolveOptions: option.RouteActionResolve{RouteOnly: true},
		},
	})
	require.NoError(t, err)
	return rule
}

type routeOnlyReplacementCase struct {
	name           string
	oldIPOnly      bool
	newIPOnly      bool
	wantCandidates bool
}

var routeOnlyReplacementCases = []routeOnlyReplacementCase{
	{name: "domain to IP-only", oldIPOnly: false, newIPOnly: true, wantCandidates: true},
	{name: "IP-only to domain", oldIPOnly: true, newIPOnly: false, wantCandidates: false},
	{name: "domain to domain control", oldIPOnly: false, newIPOnly: false, wantCandidates: false},
	{name: "IP-only to IP-only control", oldIPOnly: true, newIPOnly: true, wantCandidates: true},
}

func TestRouteOnlySameTagReplacementUsesLeasedCapabilityTCPAndUDP(t *testing.T) {
	candidate := netip.MustParseAddr("203.0.113.90")
	for _, testCase := range routeOnlyReplacementCases {
		for _, network := range []string{N.NetworkTCP, N.NetworkUDP} {
			t.Run(testCase.name+"/"+network, func(t *testing.T) {
				oldF2 := &f2Outbound{tag: "proxy"}
				replacementF2 := &f2Outbound{tag: "proxy"}
				oldOutbound := &routeOnlyLeaseOutbound{f2Outbound: oldF2, ipOnly: testCase.oldIPOnly}
				replacement := &routeOnlyLeaseOutbound{f2Outbound: replacementF2, ipOnly: testCase.newIPOnly}
				manager := &routeOnlyReplacementLeaseManager{
					stubOutboundManager: &stubOutboundManager{
						byTag: map[string]adapter.Outbound{"proxy": oldOutbound},
						def:   oldOutbound,
					},
					old:         oldOutbound,
					replacement: replacement,
				}
				resolver := &f2Resolver{addresses: []netip.Addr{candidate}}
				router := f2Router(t, resolver, oldF2, f2RouteOnlyResolveRule(t), f2RouteRule(t, "proxy"))
				router.outbound = manager

				var err error
				if network == N.NetworkTCP {
					err = f2RouteConnection(router, &f2CountingConn{}, f2Metadata(network))
				} else {
					err = f2RoutePacketConnection(router, &plainPacketConn{}, f2Metadata(network))
				}
				require.NoError(t, err)
				require.True(t, manager.refused, "the original object was refused at handoff and replaced under the same tag")
				require.Zero(t, oldF2.receivedCount(), "the retired object must never receive the flow")
				got := replacementF2.only(t)
				require.Equal(t, f2TargetName, got.Destination.Fqdn)
				require.True(t, got.DestinationAddressesRouteOnly)
				if testCase.wantCandidates {
					require.Equal(t, []netip.Addr{candidate}, got.DestinationAddresses,
						"the actual leased IP-only replacement needs the route-only candidates")
				} else {
					require.Empty(t, got.DestinationAddresses,
						"the actual leased domain-capable replacement must receive the original FQDN only")
				}
			})
		}
	}
}

// routeOnlyDiagnosticOutbound records the destination each diagnostic dial attempt receives.
type routeOnlyDiagnosticOutbound struct {
	adapter.Outbound
	tag    string
	ipOnly bool
	mu     sync.Mutex
	dials  []M.Socksaddr
}

func (o *routeOnlyDiagnosticOutbound) Type() string                        { return "route-only-diagnostic" }
func (o *routeOnlyDiagnosticOutbound) Tag() string                         { return o.tag }
func (o *routeOnlyDiagnosticOutbound) Network() []string                   { return []string{N.NetworkTCP, N.NetworkUDP} }
func (o *routeOnlyDiagnosticOutbound) Dependencies() []string              { return nil }
func (o *routeOnlyDiagnosticOutbound) IPOnly(*adapter.InboundContext) bool { return o.ipOnly }

func (o *routeOnlyDiagnosticOutbound) DialContext(_ context.Context, _ string, destination M.Socksaddr) (net.Conn, error) {
	o.mu.Lock()
	o.dials = append(o.dials, destination)
	o.mu.Unlock()
	return &routeStubConn{}, nil
}

func TestRouteOnlySameTagReplacementUsesLeasedCapabilityDiagnostic(t *testing.T) {
	candidate := netip.MustParseAddr("203.0.113.90")
	originalDestination := M.ParseSocksaddr(f2TargetName + ":443")
	for _, testCase := range routeOnlyReplacementCases {
		t.Run(testCase.name, func(t *testing.T) {
			oldOutbound := &routeOnlyDiagnosticOutbound{tag: "proxy", ipOnly: testCase.oldIPOnly}
			replacement := &routeOnlyDiagnosticOutbound{tag: "proxy", ipOnly: testCase.newIPOnly}
			manager := &routeOnlyReplacementLeaseManager{
				stubOutboundManager: &stubOutboundManager{
					byTag: map[string]adapter.Outbound{"proxy": oldOutbound},
					def:   oldOutbound,
				},
				old:         oldOutbound,
				replacement: replacement,
			}
			resolver := &f2Resolver{addresses: []netip.Addr{candidate}}
			router := f2Router(t, resolver, &f2Outbound{tag: "proxy"}, f2RouteOnlyResolveRule(t), f2RouteRule(t, "proxy"))
			router.outbound = manager

			result, err := router.DiagnoseRoute(context.Background(), RouteDiagnoseRequest{
				Network:     N.NetworkTCP,
				Destination: originalDestination,
				UserId:      -1,
			})
			require.NoError(t, err)
			require.True(t, manager.refused)
			require.Equal(t, "proxy", result.DialedOutbound)
			require.Nil(t, result.DialError)
			require.True(t, result.Dialed)
			require.Empty(t, oldOutbound.dials, "diagnostic dial must use the replacement, never the retired object")
			require.Len(t, replacement.dials, 1)
			require.Equal(t, originalDestination.Port, replacement.dials[0].Port)
			if testCase.wantCandidates {
				require.Equal(t, []M.Socksaddr{M.SocksaddrFrom(candidate, originalDestination.Port)}, replacement.dials,
					"diagnostic dial of an actual IP-only replacement uses the route-only candidate")
				require.Equal(t, []netip.Addr{candidate}, result.DestinationAddresses)
			} else {
				require.Equal(t, []M.Socksaddr{originalDestination}, replacement.dials,
					"diagnostic dial of an actual domain-capable replacement uses the original FQDN")
				require.Empty(t, result.DestinationAddresses)
			}
		})
	}
}

type routeOnlyGuardReplacementOutbound struct {
	*guardGenerationOutbound
	ipOnly bool
	mu     sync.Mutex
	got    []adapter.InboundContext
}

func (o *routeOnlyGuardReplacementOutbound) IPOnly(*adapter.InboundContext) bool { return o.ipOnly }

func (o *routeOnlyGuardReplacementOutbound) NewPacketConnection(ctx context.Context, conn N.PacketConn, metadata adapter.InboundContext, onClose N.CloseHandlerFunc) {
	o.mu.Lock()
	o.got = append(o.got, metadata)
	o.mu.Unlock()
	o.guardGenerationOutbound.NewPacketConnection(ctx, conn, metadata, onClose)
}

func (o *routeOnlyGuardReplacementOutbound) recordedOnly(t *testing.T) adapter.InboundContext {
	t.Helper()
	o.mu.Lock()
	defer o.mu.Unlock()
	require.Len(t, o.got, 1, "the leased replacement must own exactly one packet session")
	return o.got[0]
}

// TestRouteOnlyUoTDatagramGuardUsesLeasedReplacement pins B2. A route-only
// replace-between-lease initial binding must not pin the per-datagram UoT guard to the retired
// generation. The real packet entry is handed a UoT per-datagram client; actual datagrams must
// pass the guard, reach the leased replacement's real UDP receiver, and observe metadata finalized
// for the replacement's capability.
func TestRouteOnlyUoTDatagramGuardUsesLeasedReplacement(t *testing.T) {
	candidate := netip.MustParseAddr("203.0.113.90")
	for _, testCase := range routeOnlyReplacementCases[:2] {
		t.Run(testCase.name, func(t *testing.T) {
			oldReceiver, oldCount := guardStartUDPReceiver(t)
			newReceiver, newCount := guardStartUDPReceiver(t)
			oldOutbound := &routeOnlyGuardReplacementOutbound{
				guardGenerationOutbound: &guardGenerationOutbound{tag: "proxy", target: oldReceiver.LocalAddr().(*net.UDPAddr)},
				ipOnly:                  testCase.oldIPOnly,
			}
			replacement := &routeOnlyGuardReplacementOutbound{
				guardGenerationOutbound: &guardGenerationOutbound{tag: "proxy", target: newReceiver.LocalAddr().(*net.UDPAddr)},
				ipOnly:                  testCase.newIPOnly,
			}
			manager := &routeOnlyReplacementLeaseManager{
				stubOutboundManager: &stubOutboundManager{
					byTag: map[string]adapter.Outbound{"proxy": oldOutbound},
					def:   oldOutbound,
				},
				old:         oldOutbound,
				replacement: replacement,
			}
			resolver := &f2Resolver{addresses: []netip.Addr{candidate}}
			router := f2Router(t, resolver, &f2Outbound{tag: "proxy"}, f2RouteOnlyResolveRule(t), f2RouteRule(t, "proxy"))
			router.outbound = manager

			metadata := f2Metadata(N.NetworkUDP)
			metadata.UoTDatagramDestinations = true
			client := newGuardFakeIPClientConn()
			routeDone := make(chan error, 1)
			go func() {
				routeDone <- f2RoutePacketConnection(router, client, metadata)
			}()
			t.Cleanup(func() { _ = client.Close() })

			// The initial packet session is established after the lease replacement. Its
			// per-datagram destination goes through the real UoT guard and then the leased receiver.
			client.uploads <- M.ParseSocksaddr(f2TargetName + ":53")
			client.payloads <- []byte("route-only-uot-after-lease-replacement")
			guardWaitReceiverCount(t, newCount, 1)
			require.Zero(t, oldCount.Load(), "the retired generation must not receive the UoT datagram")
			got := replacement.recordedOnly(t)
			require.True(t, got.UoTDatagramDestinations)
			require.Equal(t, f2TargetName, got.Destination.Fqdn)
			require.True(t, got.DestinationAddressesRouteOnly)
			if testCase.wantCandidates {
				require.Equal(t, []netip.Addr{candidate}, got.DestinationAddresses,
					"an IP-only leased replacement's guard/session metadata needs the route-only IP")
			} else {
				require.Empty(t, got.DestinationAddresses,
					"a domain-capable leased replacement's guard/session metadata keeps the original FQDN only")
			}
			_ = client.Close()
			select {
			case err := <-routeDone:
				require.NoError(t, err)
			case <-time.After(5 * time.Second):
				t.Fatal("packet route did not stop after the client closed")
			}
		})
	}
}

func TestRouteOnlyHandoffAdmissionFollowsLeasedLeafCapability(t *testing.T) {
	rejected := netip.MustParseAddr("10.9.8.7")
	permitted := netip.MustParseAddr("203.0.113.9")
	for _, testCase := range []struct {
		name           string
		ipOnly         bool
		routeOnly      bool
		resolved       []netip.Addr
		wantErr        bool
		wantCandidates []netip.Addr
	}{
		{name: "route-only domain leaf ignores refused candidates it will not dial", ipOnly: false, routeOnly: true, resolved: []netip.Addr{rejected}, wantErr: false},
		{name: "route-only IP-only leaf fails closed on refused candidates", ipOnly: true, routeOnly: true, resolved: []netip.Addr{rejected}, wantErr: true},
		{name: "route-only IP-only leaf dials only admitted candidate", ipOnly: true, routeOnly: true, resolved: []netip.Addr{rejected, permitted}, wantErr: false, wantCandidates: []netip.Addr{permitted}},
		{name: "route-only IP-only leaf keeps all admitted candidates", ipOnly: true, routeOnly: true, resolved: []netip.Addr{permitted}, wantErr: false, wantCandidates: []netip.Addr{permitted}},
		{name: "ordinary resolution domain leaf still mandates candidate admission", ipOnly: false, routeOnly: false, resolved: []netip.Addr{rejected}, wantErr: true},
	} {
		for _, network := range []string{N.NetworkTCP, N.NetworkUDP} {
			t.Run(testCase.name+"/"+network, func(t *testing.T) {
				leaf := &routeOnlyLeaseOutbound{f2Outbound: &f2Outbound{tag: "proxy"}, ipOnly: testCase.ipOnly}
				resolver := &f2Resolver{addresses: testCase.resolved}
				resolveRule := f2RouteOnlyResolveRule(t)
				if !testCase.routeOnly {
					resolveRule = f2ResolveRule(t, false)
				}
				// The rejecting rule runs BEFORE resolve, exactly as in the existing F2 admission
				// tests: it cannot decide the domain flow, only a candidate offered for dialing.
				router := f2Router(t, resolver, leaf.f2Outbound, f2RejectAddresses(t), resolveRule, f2RouteRule(t, "proxy"))
				router.outbound = &stubOutboundManager{
					byTag: map[string]adapter.Outbound{"proxy": leaf},
					def:   leaf,
				}

				var err error
				if network == N.NetworkTCP {
					err = f2RouteConnection(router, &f2CountingConn{}, f2Metadata(network))
				} else {
					err = f2RoutePacketConnection(router, &plainPacketConn{}, f2Metadata(network))
				}
				if testCase.wantErr {
					require.Error(t, err)
					require.Zero(t, leaf.f2Outbound.receivedCount(), "a refused dial candidate list must fail closed")
					return
				}
				require.NoError(t, err)
				got := leaf.f2Outbound.only(t)
				require.Equal(t, f2TargetName, got.Destination.Fqdn)
				require.Equal(t, testCase.wantCandidates, got.DestinationAddresses)
				require.Equal(t, testCase.routeOnly, got.DestinationAddressesRouteOnly)
			})
		}
	}
}

func newRouteOnlyAdmissionLoadBalance(t *testing.T, router adapter.Router, options option.LoadBalanceOutboundOptions, members ...adapter.Outbound) adapter.Outbound {
	t.Helper()
	ctx := service.ContextWithPtr(context.Background(), urltest.NewHistoryStorage())
	manager := &routeGroupManager{members: make(map[string]adapter.Outbound, len(members))}
	tags := make([]string, 0, len(members))
	for _, member := range members {
		manager.members[member.Tag()] = member
		tags = append(tags, member.Tag())
	}
	if len(options.Outbounds) == 0 {
		options.Outbounds = tags
	}
	ctx = service.ContextWith[adapter.OutboundManager](ctx, manager)
	created, err := group.NewLoadBalance(ctx, router, log.NewNOPFactory().NewLogger("loadbalance"), "lb", options)
	require.NoError(t, err)
	loadBalance, ok := created.(*group.LoadBalance)
	require.True(t, ok)
	require.NoError(t, loadBalance.Start(adapter.StartStateStart, &adapter.Scope{}))
	t.Cleanup(func() { require.NoError(t, loadBalance.Close()) })
	return created
}

// TestRouteOnlyFailoverAdmissionFollowsActualLeafCapability pins the B141 follow-up for
// failover-owned flows. The group holds a real router implementing DialCandidateAdmitter.
// Route-only candidates are admitted per actual attempt: a domain-capable primary whose
// candidates are refused still hands off the FQDN; an IP-only primary fails closed when its
// dial-eligible candidates are refused and receives only permitted candidates when mixed.
func TestRouteOnlyFailoverAdmissionFollowsActualLeafCapability(t *testing.T) {
	rejected := netip.MustParseAddr("10.9.8.7")
	permitted := netip.MustParseAddr("203.0.113.9")
	for _, testCase := range []struct {
		name           string
		ipOnly         bool
		candidates     []netip.Addr
		wantErr        bool
		wantCandidates []netip.Addr
	}{
		{name: "domain-capable primary ignores refused candidates", ipOnly: false, candidates: []netip.Addr{rejected}},
		{name: "IP-only primary fails closed on refused candidates", ipOnly: true, candidates: []netip.Addr{rejected}, wantErr: true},
		{name: "IP-only primary receives only admitted candidate", ipOnly: true, candidates: []netip.Addr{rejected, permitted}, wantCandidates: []netip.Addr{permitted}},
		{name: "IP-only primary receives admitted candidates", ipOnly: true, candidates: []netip.Addr{permitted}, wantCandidates: []netip.Addr{permitted}},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			primary := &routeOnlyCapableMember{
				routeRecordingOutbound: newRouteRecordingOutbound("primary"),
				ipOnly:                 testCase.ipOnly,
			}
			alternate := &routeOnlyCapableMember{
				routeRecordingOutbound: newRouteRecordingOutbound("alternate"),
				ipOnly:                 testCase.ipOnly,
			}
			router := f2Router(t, &f2Resolver{}, &f2Outbound{tag: "lb"},
				f2RejectAddresses(t),
				f2RouteRule(t, "lb"),
			)
			groupOutbound := newRouteOnlyAdmissionLoadBalance(t, router, option.LoadBalanceOutboundOptions{
				Strategy: "round_robin",
				Failover: true,
			}, primary, alternate)
			metadata := f2Metadata(N.NetworkTCP)
			metadata.DestinationAddresses = append([]netip.Addr(nil), testCase.candidates...)
			metadata.DestinationAddressesRouteOnly = true
			metadata.RouteOutbound = "lb"

			chain, owner, err := routeDialDecision(groupOutbound, &metadata, N.NetworkTCP)
			require.NoError(t, err)
			require.NotNil(t, owner)
			require.Equal(t, "primary", chain[len(chain)-1].Tag())
			finalizeRouteOnlyHandoff(owner, chain[len(chain)-1], &metadata)
			require.Equal(t, testCase.candidates, metadata.DestinationAddresses,
				"shared failover pool is not mutated by admission or preview")

			parallel, ok := routeDialer(chain[len(chain)-1], owner, &metadata).(boxdialer.ParallelNetworkDialer)
			require.True(t, ok)
			conn, err := parallel.DialParallelNetwork(context.Background(), N.NetworkTCP, metadata.Destination,
				metadata.DestinationAddresses, nil, nil, nil, 0)
			if testCase.wantErr {
				require.Error(t, err)
				require.Zero(t, primary.dialCount(), "mandatory admission refusal fails closed with no dial")
				require.Zero(t, alternate.dialCount())
			} else {
				require.NoError(t, err)
				require.NotNil(t, conn)
				require.NoError(t, conn.Close())
				require.Len(t, primary.attempts, 1)
				if testCase.ipOnly {
					require.Equal(t, "parallel", primary.attempts[0].method)
					require.Equal(t, testCase.wantCandidates, primary.attempts[0].destinationAddresses,
						"only candidates admitted for this actual attempt reach its dialer")
				} else {
					require.Equal(t, "context", primary.attempts[0].method)
					require.Equal(t, metadata.Destination, primary.attempts[0].destination)
					require.Empty(t, primary.attempts[0].destinationAddresses)
				}
			}
			require.Equal(t, testCase.candidates, metadata.DestinationAddresses,
				"shared pool remains unchanged after per-attempt admission")
			require.True(t, metadata.DestinationAddressesRouteOnly)
		})
	}
}

func newRouteOnlyDiagnosticLoadBalance(t *testing.T, router adapter.Router, tag string, options option.LoadBalanceOutboundOptions, members ...adapter.Outbound) adapter.Outbound {
	t.Helper()
	ctx := service.ContextWithPtr(context.Background(), urltest.NewHistoryStorage())
	manager := &routeGroupManager{members: make(map[string]adapter.Outbound, len(members))}
	tags := make([]string, 0, len(members))
	for _, member := range members {
		manager.members[member.Tag()] = member
		tags = append(tags, member.Tag())
	}
	if len(options.Outbounds) == 0 {
		options.Outbounds = tags
	}
	ctx = service.ContextWith[adapter.OutboundManager](ctx, manager)
	created, err := group.NewLoadBalance(ctx, router, log.NewNOPFactory().NewLogger("loadbalance"), tag, options)
	require.NoError(t, err)
	loadBalance, ok := created.(*group.LoadBalance)
	require.True(t, ok)
	require.NoError(t, loadBalance.Start(adapter.StartStateStart, &adapter.Scope{}))
	t.Cleanup(func() { require.NoError(t, loadBalance.Close()) })
	return created
}

// TestDiagnoseRouteNestedFailoverAdmissionUsesSelectedOutboundTag pins batch144. DiagnoseRoute
// must publish the originally selected OUTER outbound tag before dialling an outer->inner failover
// group. Without it, inner dialMember falls back to its own tag for candidate admission and rejects
// a candidate that the real route decision sends to the outer selection.
func TestDiagnoseRouteNestedFailoverAdmissionUsesSelectedOutboundTag(t *testing.T) {
	permitted := netip.MustParseAddr("203.0.113.9")
	rejected := netip.MustParseAddr("10.9.8.7")
	for _, testCase := range []struct {
		name               string
		firstIPOnly        bool
		firstFails         bool
		candidates         []netip.Addr
		wantRejected       bool
		wantInnerAlternate bool
	}{
		{name: "permitted candidate reaches nested IP-only leaf", firstIPOnly: true, candidates: []netip.Addr{permitted}},
		{name: "refused candidate remains rejected", firstIPOnly: true, candidates: []netip.Addr{rejected}, wantRejected: true},
		{name: "nested fallback IP-only alternate receives permitted candidate", firstIPOnly: false, firstFails: true, candidates: []netip.Addr{permitted}, wantInnerAlternate: true},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			resolver := &f2Resolver{addresses: testCase.candidates}
			router := f2Router(t, resolver, &f2Outbound{tag: "outer-lb"},
				f2RejectAddresses(t),
				f2RouteOnlyResolveRule(t),
				f2RouteRule(t, "outer-lb"),
			)
			primaryTag := "inner-ip"
			if testCase.firstFails {
				primaryTag = "inner-domain"
			}
			innerPrimary := &routeOnlyCapableMember{
				routeRecordingOutbound: newRouteRecordingOutbound(primaryTag),
				ipOnly:                 testCase.firstIPOnly,
			}
			if testCase.firstFails {
				innerPrimary.setDialError(context.DeadlineExceeded)
			}
			innerAlternate := &routeOnlyCapableMember{
				routeRecordingOutbound: newRouteRecordingOutbound("inner-alt-ip"),
				ipOnly:                 true,
			}
			inner := newRouteOnlyDiagnosticLoadBalance(t, router, "inner-lb", option.LoadBalanceOutboundOptions{
				Strategy: "round_robin",
				Failover: true,
			}, innerPrimary, innerAlternate)
			outerAlternate := &routeOnlyCapableMember{
				routeRecordingOutbound: newRouteRecordingOutbound("outer-alt"),
				ipOnly:                 true,
			}
			outer := newRouteOnlyDiagnosticLoadBalance(t, router, "outer-lb", option.LoadBalanceOutboundOptions{
				Strategy: "round_robin",
				Failover: true,
			}, inner, outerAlternate)
			router.outbound = &stubOutboundManager{
				byTag: map[string]adapter.Outbound{"outer-lb": outer},
				def:   outer,
			}

			result, err := router.DiagnoseRoute(context.Background(), RouteDiagnoseRequest{
				Network:     N.NetworkTCP,
				Destination: M.ParseSocksaddr(f2TargetName + ":443"),
				Domain:      f2TargetName,
				UserId:      -1,
			})
			require.NoError(t, err)
			require.Equal(t, "outer-lb", result.Outbound)
			if testCase.wantRejected {
				require.Error(t, result.DialError)
				require.Zero(t, innerPrimary.dialCount(), "refused candidate must fail closed before the leaf dial")
				require.Zero(t, innerAlternate.dialCount())
				require.Zero(t, outerAlternate.dialCount())
				return
			}
			require.NoError(t, result.DialError)
			require.Equal(t, testCase.candidates, result.DestinationAddresses)
			if testCase.wantInnerAlternate {
				require.Len(t, innerPrimary.attempts, 1)
				require.Equal(t, "context", innerPrimary.attempts[0].method)
				require.Len(t, innerAlternate.attempts, 1)
				attempt := innerAlternate.attempts[0]
				require.Equal(t, "parallel", attempt.method)
				require.Equal(t, testCase.candidates, attempt.destinationAddresses,
					"nested fallback IP-only leaf must receive the permitted candidate")
			} else {
				require.Len(t, innerPrimary.attempts, 1)
				attempt := innerPrimary.attempts[0]
				require.Equal(t, "parallel", attempt.method)
				require.Equal(t, testCase.candidates, attempt.destinationAddresses,
					"nested IP-only leaf must receive the permitted candidate admitted against the outer selected tag")
				require.Zero(t, innerAlternate.dialCount())
			}
			require.Zero(t, outerAlternate.dialCount(), "outer fallback is not needed")
		})
	}
}
