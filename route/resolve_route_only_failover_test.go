package route

import (
	"context"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	boxdialer "github.com/sagernet/sing-box/common/dialer"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

type routeOnlyFailoverAttempt struct {
	method                string
	destination           M.Socksaddr
	destinationAddresses  []netip.Addr
	networkStrategy       *C.NetworkStrategy
	interfaceType         []C.InterfaceType
	fallbackInterfaceType []C.InterfaceType
	fallbackDelay         time.Duration
}

// routeOnlyCapableMember is a real dial target for a failover-enabled group implementing the full
// ParallelNetworkDialer surface. For a domain-capable leaf the route-only branch must reach
// DialContext with the original FQDN; for an IP-only leaf the group must reach DialParallelNetwork
// with the candidate list and the carried route options. The empty-address/FQDN check mirrors the
// panic guard in common/dialer so the old invalid call cannot pass this test.
type routeOnlyCapableMember struct {
	*routeRecordingOutbound
	ipOnly   bool
	attempts []routeOnlyFailoverAttempt
}

func (o *routeOnlyCapableMember) IPOnly(*adapter.InboundContext) bool { return o.ipOnly }

func (o *routeOnlyCapableMember) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	o.attempts = append(o.attempts, routeOnlyFailoverAttempt{method: "context", destination: destination})
	return o.routeRecordingOutbound.DialContext(ctx, network, destination)
}

func (o *routeOnlyCapableMember) DialParallelNetwork(ctx context.Context, network string, destination M.Socksaddr, destinationAddresses []netip.Addr, strategy *C.NetworkStrategy, interfaceType []C.InterfaceType, fallbackInterfaceType []C.InterfaceType, fallbackDelay time.Duration) (net.Conn, error) {
	if len(destinationAddresses) == 0 && !destination.IsIP() {
		panic("invalid usage: domain destination requires candidate addresses")
	}
	o.attempts = append(o.attempts, routeOnlyFailoverAttempt{
		method:                "parallel",
		destination:           destination,
		destinationAddresses:  append([]netip.Addr(nil), destinationAddresses...),
		networkStrategy:       strategy,
		interfaceType:         append([]C.InterfaceType(nil), interfaceType...),
		fallbackInterfaceType: append([]C.InterfaceType(nil), fallbackInterfaceType...),
		fallbackDelay:         fallbackDelay,
	})
	return o.routeRecordingOutbound.DialContext(ctx, network, destination)
}

func (o *routeOnlyCapableMember) ListenSerialNetworkPacket(context.Context, M.Socksaddr, []netip.Addr, *C.NetworkStrategy, []C.InterfaceType, []C.InterfaceType, time.Duration) (net.PacketConn, netip.Addr, error) {
	return nil, netip.Addr{}, net.ErrClosed
}

// TestRouteOnlyFailoverUsesActualLeafCapability pins blocker B1 and B1R: the previewed primary
// must not finalize the shared candidate pool for a failover-owned dial, and clearing candidates
// for a domain-capable actual leaf must bypass the IP-list surface even when other route options
// (network strategy, interface selection, fallback cadence) are carried. Both member orders,
// zero/nonzero options, and production/diagnostic group dials are exercised.
func TestRouteOnlyFailoverUsesActualLeafCapability(t *testing.T) {
	for _, testCase := range []struct {
		name            string
		primaryIPOnly   bool
		alternateIPOnly bool
	}{
		{name: "domain primary then IP-only alternate", primaryIPOnly: false, alternateIPOnly: true},
		{name: "IP-only primary then domain alternate", primaryIPOnly: true, alternateIPOnly: false},
	} {
		for _, withOptions := range []bool{false, true} {
			for _, diagnostic := range []bool{false, true} {
				caseName := testCase.name
				if withOptions {
					caseName += " with route options"
				}
				if diagnostic {
					caseName += " diagnostic"
				}
				t.Run(caseName, func(t *testing.T) {
					primary := &routeOnlyCapableMember{
						routeRecordingOutbound: newRouteRecordingOutbound("primary"),
						ipOnly:                 testCase.primaryIPOnly,
					}
					alternate := &routeOnlyCapableMember{
						routeRecordingOutbound: newRouteRecordingOutbound("alternate"),
						ipOnly:                 testCase.alternateIPOnly,
					}
					primary.setDialError(context.DeadlineExceeded)

					outbound, _ := newLoadBalanceRouteFixtureMembers(t, option.LoadBalanceOutboundOptions{
						Strategy: "round_robin",
						Failover: true,
					}, primary, alternate)
					originalCandidates := []netip.Addr{
						netip.MustParseAddr("198.51.100.10"),
						netip.MustParseAddr("2001:db8::10"),
					}
					metadata := &adapter.InboundContext{
						Network:                       N.NetworkTCP,
						Destination:                   M.ParseSocksaddr("route-only.example:443"),
						DestinationAddresses:          append([]netip.Addr(nil), originalCandidates...),
						DestinationAddressesRouteOnly: true,
					}

					var (
						strategy            *C.NetworkStrategy
						networkType         []C.InterfaceType
						fallbackNetworkType []C.InterfaceType
						fallbackDelay       time.Duration
					)
					if withOptions {
						value := C.NetworkStrategyDefault
						strategy = &value
						networkType = []C.InterfaceType{C.InterfaceTypeWIFI}
						fallbackNetworkType = []C.InterfaceType{C.InterfaceTypeCellular}
						fallbackDelay = 250 * time.Millisecond
					}

					chain, owner, err := routeDialDecision(outbound, metadata, N.NetworkTCP)
					require.NoError(t, err)
					require.NotNil(t, owner)
					require.Equal(t, "primary", chain[len(chain)-1].Tag())

					// The route path must leave the pool for the failover owner to decide per actual leaf.
					finalizeRouteOnlyHandoff(owner, chain[len(chain)-1], metadata)
					require.Equal(t, originalCandidates, metadata.DestinationAddresses,
						"preview finalization must not consume the route-only pool")
					require.True(t, metadata.DestinationAddressesRouteOnly)

					parallel, ok := routeDialer(chain[len(chain)-1], owner, metadata).(boxdialer.ParallelNetworkDialer)
					require.True(t, ok)
					ctx := context.Background()
					if diagnostic {
						ctx = adapter.WithDiagnosticDial(ctx)
					}
					conn, err := parallel.DialParallelNetwork(ctx, N.NetworkTCP, metadata.Destination,
						metadata.DestinationAddresses, strategy, networkType, fallbackNetworkType, fallbackDelay)
					require.NoError(t, err, "primary fails retryably and the opposite-capability alternate succeeds")
					require.NotNil(t, conn)
					require.NoError(t, conn.Close())

					require.NotEmpty(t, primary.attempts, "the primary attempt actually ran and failed")
					require.NotEmpty(t, alternate.attempts, "the alternate attempt actually ran and succeeded")
					for _, attemptCase := range []struct {
						label  string
						member *routeOnlyCapableMember
						ipOnly bool
					}{
						{label: "primary", member: primary, ipOnly: testCase.primaryIPOnly},
						{label: "alternate", member: alternate, ipOnly: testCase.alternateIPOnly},
					} {
						require.Len(t, attemptCase.member.attempts, 1)
						attempt := attemptCase.member.attempts[0]
						require.Equal(t, metadata.Destination, attempt.destination,
							"%s: the attempt keeps the original domain destination", attemptCase.label)
						if attemptCase.ipOnly {
							require.Equal(t, "parallel", attempt.method,
								"%s: IP-only actual leaf uses the candidate-list surface", attemptCase.label)
							require.Equal(t, originalCandidates, attempt.destinationAddresses,
								"%s: an IP-only actual leaf receives the route-only candidate pool", attemptCase.label)
							require.Equal(t, strategy, attempt.networkStrategy,
								"%s: IP-only leaf keeps the carried network strategy", attemptCase.label)
							require.Equal(t, networkType, attempt.interfaceType,
								"%s: IP-only leaf keeps the carried interface selection", attemptCase.label)
							require.Equal(t, fallbackNetworkType, attempt.fallbackInterfaceType,
								"%s: IP-only leaf keeps the carried fallback selection", attemptCase.label)
							require.Equal(t, fallbackDelay, attempt.fallbackDelay,
								"%s: IP-only leaf keeps the carried fallback delay", attemptCase.label)
						} else {
							require.Equal(t, "context", attempt.method,
								"%s: a cleared domain leaf must bypass the IP-list API", attemptCase.label)
							require.Empty(t, attempt.destinationAddresses)
							require.Nil(t, attempt.networkStrategy)
							require.Empty(t, attempt.interfaceType)
							require.Empty(t, attempt.fallbackInterfaceType)
							require.Zero(t, attempt.fallbackDelay)
						}
					}
					require.Equal(t, primary.dialCount(), len(primary.attempts))
					require.Equal(t, alternate.dialCount(), len(alternate.attempts))

					require.Equal(t, originalCandidates, metadata.DestinationAddresses,
						"the shared pool remains immutable after both attempts; decisions were per-attempt")
					require.True(t, metadata.DestinationAddressesRouteOnly)
				})
			}
		}
	}
}

func TestRouteOnlyNestedFailoverUsesActualLeafCapability(t *testing.T) {
	for _, testCase := range []struct {
		name            string
		primaryIPOnly   bool
		alternateIPOnly bool
	}{
		{name: "inner domain primary then IP-only alternate", primaryIPOnly: false, alternateIPOnly: true},
		{name: "inner IP-only primary then domain alternate", primaryIPOnly: true, alternateIPOnly: false},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			innerPrimary := &routeOnlyCapableMember{
				routeRecordingOutbound: newRouteRecordingOutbound("inner-primary"),
				ipOnly:                 testCase.primaryIPOnly,
			}
			innerAlternate := &routeOnlyCapableMember{
				routeRecordingOutbound: newRouteRecordingOutbound("inner-alternate"),
				ipOnly:                 testCase.alternateIPOnly,
			}
			innerPrimary.setDialError(context.DeadlineExceeded)
			inner, _ := newLoadBalanceRouteFixtureMembers(t, option.LoadBalanceOutboundOptions{
				Strategy: "round_robin",
				Failover: true,
			}, innerPrimary, innerAlternate)

			outerAlternate := &routeOnlyCapableMember{
				routeRecordingOutbound: newRouteRecordingOutbound("outer-alternate"),
				ipOnly:                 true,
			}
			outer, _ := newLoadBalanceRouteFixtureMembers(t, option.LoadBalanceOutboundOptions{
				Strategy: "round_robin",
				Failover: true,
			}, inner, outerAlternate)

			originalCandidates := []netip.Addr{
				netip.MustParseAddr("198.51.100.10"),
				netip.MustParseAddr("2001:db8::10"),
			}
			metadata := &adapter.InboundContext{
				Network:                       N.NetworkTCP,
				Destination:                   M.ParseSocksaddr("route-only.example:443"),
				DestinationAddresses:          append([]netip.Addr(nil), originalCandidates...),
				DestinationAddressesRouteOnly: true,
			}
			strategyValue := C.NetworkStrategyDefault
			strategy := &strategyValue
			networkType := []C.InterfaceType{C.InterfaceTypeWIFI}
			fallbackNetworkType := []C.InterfaceType{C.InterfaceTypeCellular}
			fallbackDelay := 250 * time.Millisecond

			chain, owner, err := routeDialDecision(outer, metadata, N.NetworkTCP)
			require.NoError(t, err)
			require.NotNil(t, owner)
			finalizeRouteOnlyHandoff(owner, chain[len(chain)-1], metadata)
			require.Equal(t, originalCandidates, metadata.DestinationAddresses)

			parallel, ok := routeDialer(chain[len(chain)-1], owner, metadata).(boxdialer.ParallelNetworkDialer)
			require.True(t, ok)
			conn, err := parallel.DialParallelNetwork(context.Background(), N.NetworkTCP, metadata.Destination,
				metadata.DestinationAddresses, strategy, networkType, fallbackNetworkType, fallbackDelay)
			require.NoError(t, err)
			require.NotNil(t, conn)
			require.NoError(t, conn.Close())

			require.NotEmpty(t, innerPrimary.attempts)
			require.NotEmpty(t, innerAlternate.attempts)
			require.Empty(t, outerAlternate.attempts, "the nested group's alternate succeeds; the outer alternate is not needed")
			for _, attemptCase := range []struct {
				label  string
				member *routeOnlyCapableMember
				ipOnly bool
			}{
				{label: "inner primary", member: innerPrimary, ipOnly: testCase.primaryIPOnly},
				{label: "inner alternate", member: innerAlternate, ipOnly: testCase.alternateIPOnly},
			} {
				require.Len(t, attemptCase.member.attempts, 1)
				attempt := attemptCase.member.attempts[0]
				require.Equal(t, metadata.Destination, attempt.destination)
				if attemptCase.ipOnly {
					require.Equal(t, "parallel", attempt.method)
					require.Equal(t, originalCandidates, attempt.destinationAddresses)
					require.Equal(t, strategy, attempt.networkStrategy)
					require.Equal(t, networkType, attempt.interfaceType)
					require.Equal(t, fallbackNetworkType, attempt.fallbackInterfaceType)
					require.Equal(t, fallbackDelay, attempt.fallbackDelay)
				} else {
					require.Equal(t, "context", attempt.method,
						"nested cleared domain leaf must bypass an empty-address IP-list call")
					require.Empty(t, attempt.destinationAddresses)
					require.Nil(t, attempt.networkStrategy)
				}
			}
			require.Equal(t, originalCandidates, metadata.DestinationAddresses)
			require.True(t, metadata.DestinationAddressesRouteOnly)
		})
	}
}
