package route

import (
	"context"
	"net"
	"net/netip"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	boxdialer "github.com/sagernet/sing-box/common/dialer"
	"github.com/sagernet/sing-box/option"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

type routeOnlyFailoverAttempt struct {
	destination M.Socksaddr
}

// routeOnlyCapableMember is a real dial target for a failover-enabled group. It records the
// destinations that reached its DialContext surface. With candidates, the serial dialer tries the
// candidate IPs; with no route-only candidates (domain-capable member), it dials the original FQDN.
type routeOnlyCapableMember struct {
	*routeRecordingOutbound
	ipOnly   bool
	attempts []routeOnlyFailoverAttempt
}

func (o *routeOnlyCapableMember) IPOnly(*adapter.InboundContext) bool { return o.ipOnly }

func (o *routeOnlyCapableMember) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	o.attempts = append(o.attempts, routeOnlyFailoverAttempt{destination: destination})
	return o.routeRecordingOutbound.DialContext(ctx, network, destination)
}

// TestRouteOnlyFailoverUsesActualLeafCapability pins blocker B1: the previewed primary must not
// finalize the shared candidate pool for a failover-owned dial. Each actual member receives the
// original domain destination, and only its own capability decides whether the pool is dialed.
// Both member orders and both production and diagnostic group dials are exercised.
func TestRouteOnlyFailoverUsesActualLeafCapability(t *testing.T) {
	for _, testCase := range []struct {
		name            string
		primaryIPOnly   bool
		alternateIPOnly bool
	}{
		{name: "domain primary then IP-only alternate", primaryIPOnly: false, alternateIPOnly: true},
		{name: "IP-only primary then domain alternate", primaryIPOnly: true, alternateIPOnly: false},
	} {
		for _, diagnostic := range []bool{false, true} {
			caseName := testCase.name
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

				chain, owner, err := routeDialDecision(outbound, metadata, N.NetworkTCP)
				require.NoError(t, err)
				require.NotNil(t, owner)
				require.Equal(t, "primary", chain[len(chain)-1].Tag())

				// The route path must leave the pool for the failover owner to decide per actual leaf.
				finalizeRouteOnlyRouteDecision(chain, owner, metadata)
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
					metadata.DestinationAddresses, nil, nil, nil, 0)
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
					if attemptCase.ipOnly {
						require.NotEmpty(t, attemptCase.member.attempts)
						gotCandidates := make([]netip.Addr, 0, len(attemptCase.member.attempts))
						for _, attempt := range attemptCase.member.attempts {
							require.Empty(t, attempt.destination.Fqdn,
								"%s: the IP candidate, not the domain, is this attempt's destination", attemptCase.label)
							gotCandidates = append(gotCandidates, attempt.destination.Addr)
						}
						require.Equal(t, originalCandidates[:len(gotCandidates)], gotCandidates,
							"%s: an IP-only actual leaf dials the route-only candidate pool in order", attemptCase.label)
					} else {
						require.Len(t, attemptCase.member.attempts, 1)
						require.Equal(t, metadata.Destination, attemptCase.member.attempts[0].destination,
							"%s: a domain-capable actual leaf dials the original domain destination", attemptCase.label)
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
			chain, owner, err := routeDialDecision(outer, metadata, N.NetworkTCP)
			require.NoError(t, err)
			require.NotNil(t, owner)
			finalizeRouteOnlyRouteDecision(chain, owner, metadata)
			require.Equal(t, originalCandidates, metadata.DestinationAddresses)

			parallel, ok := routeDialer(chain[len(chain)-1], owner, metadata).(boxdialer.ParallelNetworkDialer)
			require.True(t, ok)
			conn, err := parallel.DialParallelNetwork(context.Background(), N.NetworkTCP, metadata.Destination,
				metadata.DestinationAddresses, nil, nil, nil, 0)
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
				if attemptCase.ipOnly {
					for _, attempt := range attemptCase.member.attempts {
						require.Contains(t, originalCandidates, attempt.destination.Addr)
						require.Empty(t, attempt.destination.Fqdn)
					}
				} else {
					require.Len(t, attemptCase.member.attempts, 1)
					require.Equal(t, metadata.Destination, attemptCase.member.attempts[0].destination)
				}
			}
			require.Equal(t, originalCandidates, metadata.DestinationAddresses)
			require.True(t, metadata.DestinationAddressesRouteOnly)
		})
	}
}
