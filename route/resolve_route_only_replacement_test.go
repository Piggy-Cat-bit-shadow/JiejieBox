package route

import (
	"context"
	"net"
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	R "github.com/sagernet/sing-box/route/rule"
	"github.com/sagernet/sing/common/json/badoption"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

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
