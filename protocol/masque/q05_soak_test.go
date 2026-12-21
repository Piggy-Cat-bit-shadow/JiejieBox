//go:build with_quic

package masque

// Q05 minimal repeatable experiment: different carriers, sustained/short/UDP/DNS traffic, repeated
// generation switches and the shared server consumer.
//
// For BOTH real transports (HTTP/3 and the HTTP/2 fallback of a version-3 client against an
// H2-only server), one production client endpoint ("switcher") is restarted repeatedly while a
// second production client endpoint ("steady") keeps ONE long-lived TCP flow open through the
// SAME production server endpoint/device/router. In every generation the switcher carries a
// long-lived TCP flow (several exchanges, then used again after short/UDP/DNS traffic), three
// short TCP flows, UDP echo datagrams and a real DNS query answered by a loopback UDP DNS server
// routed through the tunnel. The test records, for each round: the actual TunnelTransport,
// Deferred Builds/Releases/Generation, session ledger Released/Skipped, router flow counts and
// steady-sibling ping progress. It then retires everything and proves the resources return and
// that a next connection after retirement builds exactly the next generation.
//
// No production code change is required for this file; it is the missing Q05 empirical row.

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	transportHTTP "github.com/sagernet/sing-box/transport/http"
	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/buf"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	mDNS "github.com/miekg/dns"
	"github.com/stretchr/testify/require"
)

// q05MixRouter is the server-side consumer for both inner carriers: TCP flows are dialed to the
// rewritten loopback echo server (as carrierRouter does); UDP flows echo, except destination port
// 53 which is forwarded to a real loopback UDP DNS server.
type q05MixRouter struct {
	adapter.Router
	flows      atomic.Int32
	closed     atomic.Int32
	udpFlows   atomic.Int32
	udpClosed  atomic.Int32
	udpEchoed  atomic.Int32
	dnsQueries atomic.Int32
	dnsAddr    *net.UDPAddr
}

func (r *q05MixRouter) RouteConnectionEx(ctx context.Context, conn net.Conn, metadata adapter.InboundContext, onClose N.CloseHandlerFunc) {
	r.flows.Add(1)
	go func() {
		defer conn.Close()
		defer r.closed.Add(1)
		if onClose != nil {
			defer onClose(nil)
		}
		peer, err := net.Dial("tcp", metadata.Destination.String())
		if err != nil {
			return
		}
		defer peer.Close()
		uploaded := make(chan struct{})
		go func() {
			_, _ = io.Copy(peer, conn)
			if tcpPeer, isTCP := peer.(*net.TCPConn); isTCP {
				_ = tcpPeer.CloseWrite()
			}
			close(uploaded)
		}()
		_, _ = io.Copy(conn, peer)
		<-uploaded
	}()
}

func (r *q05MixRouter) RoutePacketConnectionEx(ctx context.Context, conn N.PacketConn, metadata adapter.InboundContext, onClose N.CloseHandlerFunc) {
	r.udpFlows.Add(1)
	go func() {
		defer conn.Close()
		defer r.udpClosed.Add(1)
		if onClose != nil {
			defer onClose(nil)
		}
		packet := buf.NewPacket()
		defer packet.Release()
		headroom := N.CalculateFrontHeadroom(conn)
		if metadata.Destination.Port == 53 && r.dnsAddr != nil {
			upstream, err := net.DialUDP("udp", nil, r.dnsAddr)
			if err != nil {
				return
			}
			defer upstream.Close()
			for {
				packet.Reset()
				destination, readErr := conn.ReadPacket(packet)
				if readErr != nil {
					return
				}
				r.dnsQueries.Add(1)
				if _, writeErr := upstream.Write(packet.Bytes()); writeErr != nil {
					return
				}
				_ = upstream.SetReadDeadline(time.Now().Add(5 * time.Second))
				replyBytes := make([]byte, 65535)
				n, readErr := upstream.Read(replyBytes)
				if readErr != nil {
					return
				}
				reply := buf.NewSize(headroom + n)
				reply.Resize(headroom, 0)
				common.Must1(reply.Write(replyBytes[:n]))
				if writeErr := conn.WritePacket(reply, destination); writeErr != nil {
					return
				}
			}
		}
		for {
			packet.Reset()
			destination, readErr := conn.ReadPacket(packet)
			if readErr != nil {
				return
			}
			r.udpEchoed.Add(1)
			reply := buf.NewSize(headroom + packet.Len())
			reply.Resize(headroom, 0)
			common.Must1(reply.Write(packet.Bytes()))
			if writeErr := conn.WritePacket(reply, destination); writeErr != nil {
				return
			}
		}
	}()
}

func (r *q05MixRouter) RouteConnection(context.Context, net.Conn, adapter.InboundContext) error {
	return nil
}

func (r *q05MixRouter) RoutePacketConnection(context.Context, N.PacketConn, adapter.InboundContext) error {
	return nil
}

func startQ05DNSServer(t *testing.T) *net.UDPAddr {
	t.Helper()
	packetConn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	require.NoError(t, err)
	server := &mDNS.Server{
		PacketConn: packetConn,
		Handler: mDNS.HandlerFunc(func(writer mDNS.ResponseWriter, request *mDNS.Msg) {
			response := new(mDNS.Msg)
			response.SetReply(request)
			response.Answer = append(response.Answer, &mDNS.A{
				Hdr: mDNS.RR_Header{Name: request.Question[0].Name, Rrtype: mDNS.TypeA, Class: mDNS.ClassINET, Ttl: 60},
				A:   net.IPv4(192, 0, 2, 44),
			})
			_ = writer.WriteMsg(response)
		}),
	}
	go func() { _ = server.ActivateAndServe() }()
	t.Cleanup(func() { _ = server.Shutdown() })
	return packetConn.LocalAddr().(*net.UDPAddr)
}

func q05PingConn(t *testing.T, conn net.Conn, payload []byte) {
	t.Helper()
	require.NoError(t, conn.SetDeadline(time.Now().Add(15*time.Second)))
	_, err := conn.Write(payload)
	require.NoError(t, err)
	echo := make([]byte, len(payload))
	_, err = io.ReadFull(conn, echo)
	require.NoError(t, err)
	require.Equal(t, payload, echo)
}

func q05Payload(seq uint64) []byte {
	payload := make([]byte, 16)
	copy(payload[:8], []byte("Q05PING!"))
	binary.BigEndian.PutUint64(payload[8:], seq)
	return payload
}

func q05UDPEcho(t *testing.T, endpoint *ClientEndpoint, destination netip.AddrPort, payload []byte) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	packetConn, err := endpoint.ListenPacket(ctx, M.SocksaddrFrom(destination.Addr(), destination.Port()))
	require.NoError(t, err)
	defer packetConn.Close()
	require.NoError(t, packetConn.SetDeadline(time.Now().Add(15*time.Second)))
	_, err = packetConn.WriteTo(payload, net.UDPAddrFromAddrPort(destination))
	require.NoError(t, err)
	reply := make([]byte, 4096)
	n, _, err := packetConn.ReadFrom(reply)
	require.NoError(t, err)
	require.Equal(t, payload, reply[:n])
}

func q05DNSUDP(t *testing.T, endpoint *ClientEndpoint, destination netip.AddrPort) {
	t.Helper()
	query := new(mDNS.Msg)
	query.SetQuestion("q05.tunnel.test.", mDNS.TypeA)
	query.Id = 0x5155
	wire, err := query.Pack()
	require.NoError(t, err)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	packetConn, err := endpoint.ListenPacket(ctx, M.SocksaddrFrom(destination.Addr(), destination.Port()))
	require.NoError(t, err)
	defer packetConn.Close()
	require.NoError(t, packetConn.SetDeadline(time.Now().Add(15*time.Second)))
	_, err = packetConn.WriteTo(wire, net.UDPAddrFromAddrPort(destination))
	require.NoError(t, err)
	reply := make([]byte, 4096)
	n, _, err := packetConn.ReadFrom(reply)
	require.NoError(t, err)
	var response mDNS.Msg
	require.NoError(t, response.Unpack(reply[:n]))
	require.Equal(t, uint16(0x5155), response.Id)
	require.Len(t, response.Answer, 1)
	answer, isA := response.Answer[0].(*mDNS.A)
	require.True(t, isA)
	require.Equal(t, "192.0.2.44", answer.A.String())
}

func q05TransportName(value uint32) string {
	switch transportHTTP.TunnelTransport(value) {
	case transportHTTP.TunnelTransportHTTP3:
		return "h3"
	case transportHTTP.TunnelTransportHTTP2:
		return "h2"
	default:
		return fmt.Sprintf("unknown(%d)", value)
	}
}

func TestQ05CarriersGenerationsLongShortUDPDNSAndNextConnection(t *testing.T) {
	for _, transportCase := range []struct {
		name       string
		version    int
		wantLoad   uint32
		wantString string
	}{
		{name: "http3", version: 3, wantLoad: uint32(transportHTTP.TunnelTransportHTTP3), wantString: "h3"},
		{name: "http2", version: 2, wantLoad: uint32(transportHTTP.TunnelTransportHTTP2), wantString: "h2"},
	} {
		t.Run(transportCase.name, func(t *testing.T) {
			requireHTTP3Client(t)
			echoPort := startCarrierEcho(t)
			dnsAddr := startQ05DNSServer(t)
			router := &q05MixRouter{dnsAddr: dnsAddr}
			_, port := startConnectIPServerWithVersion(t, netip.MustParsePrefix(connectIPPrefix), router, transportCase.version)

			switcher := startConnectIPClient(t, port)
			steady := startConnectIPClient(t, port)
			waitForSessionReady(t, switcher, 30*time.Second)
			waitForSessionReady(t, steady, 30*time.Second)
			require.Eventually(t, func() bool {
				return switcher.sessionTransport.Load() == transportCase.wantLoad
			}, 10*time.Second, 5*time.Millisecond, "switcher actual carrier")
			require.Eventually(t, func() bool {
				return steady.sessionTransport.Load() == transportCase.wantLoad
			}, 10*time.Second, 5*time.Millisecond, "steady actual carrier")

			switcherFacade := deferredOf(t, switcher)
			steadyFacade := deferredOf(t, steady)
			require.False(t, switcherFacade.Built())
			require.False(t, steadyFacade.Built())

			destination := M.SocksaddrFrom(netip.MustParseAddr("10.42.0.0"), echoPort)
			udpDestination := netip.AddrPortFrom(netip.MustParseAddr("10.42.0.0"), 5353)
			dnsDestination := netip.AddrPortFrom(netip.MustParseAddr("10.42.0.0"), 53)

			// One sustained flow on the steady sibling stays open through every switcher
			// restart. It shares the same server endpoint/device/router consumer.
			steadyConn := carrierRoundTrip(t, steady, destination, "steady-start")
			stopSteady := make(chan struct{})
			var steadyWG sync.WaitGroup
			steadyErrors := make(chan error, 1)
			var steadyPings atomic.Int64
			steadyWG.Add(1)
			go func() {
				defer steadyWG.Done()
				var sequence uint64
				for {
					select {
					case <-stopSteady:
						return
					default:
					}
					payload := q05Payload(sequence)
					_ = steadyConn.SetDeadline(time.Now().Add(10 * time.Second))
					if _, err := steadyConn.Write(payload); err != nil {
						select {
						case <-stopSteady:
							return
						default:
						}
						select {
						case steadyErrors <- err:
						default:
						}
						return
					}
					echo := make([]byte, len(payload))
					if _, err := io.ReadFull(steadyConn, echo); err != nil {
						select {
						case <-stopSteady:
							return
						default:
						}
						select {
						case steadyErrors <- err:
						default:
						}
						return
					}
					if !bytes.Equal(echo, payload) {
						select {
						case steadyErrors <- fmt.Errorf("steady flow echo mismatch at %d", sequence):
						default:
						}
						return
					}
					sequence++
					steadyPings.Add(1)
					time.Sleep(10 * time.Millisecond)
				}
			}()

			const rounds = 4
			var previousSteadyPings int64
			for round := 0; round < rounds; round++ {
				require.Equal(t, transportCase.wantLoad, switcher.sessionTransport.Load(),
					"generation %d did not use the expected carrier", round+1)
				require.Equal(t, transportCase.wantString, q05TransportName(switcher.sessionTransport.Load()))

				// Long-lived flow of THIS generation: used at both ends of the round.
				longConn := carrierRoundTrip(t, switcher, destination, fmt.Sprintf("long-%d-start", round))
				for index := 0; index < 3; index++ {
					q05PingConn(t, longConn, []byte(fmt.Sprintf("long-%d-%d", round, index)))
				}

				// Short flows on the same generation.
				for index := 0; index < 3; index++ {
					shortConn := carrierRoundTrip(t, switcher, destination, fmt.Sprintf("short-%d-%d", round, index))
					_ = shortConn.Close()
				}

				// UDP datagrams + a real DNS query through the same tunnel/consumer.
				q05UDPEcho(t, switcher, udpDestination, []byte(fmt.Sprintf("udp-round-%d", round)))
				q05DNSUDP(t, switcher, dnsDestination)

				// The long flow is still usable after all the other traffic.
				q05PingConn(t, longConn, []byte(fmt.Sprintf("long-%d-end", round)))

				// The sibling echoes continuously on its own goroutine, but the
				// loopback round trip can finish before its next 10ms cadence
				// tick (especially on a loaded macOS runner). Await a bounded
				// new progress sample instead of sampling once at an arbitrary
				// instant. A broken sibling reports through steadyErrors and
				// fails immediately; a stalled one still fails this bounded
				// wait, and the postcondition below still requires a strictly
				// newer completed echo for every round.
				var steadyErr error
				require.Eventually(t, func() bool {
					select {
					case steadyErr = <-steadyErrors:
						return true
					default:
					}
					return steadyPings.Load() > previousSteadyPings
				}, 20*time.Second, 10*time.Millisecond,
					"the healthy sibling flow made no progress during round %d", round+1)
				if steadyErr != nil {
					t.Fatalf("healthy sibling flow broke during carrier %s round %d: %v", transportCase.name, round+1, steadyErr)
				}
				nowSteadyPings := steadyPings.Load()
				require.Greater(t, nowSteadyPings, previousSteadyPings,
					"the healthy sibling flow made no progress during round %d", round+1)
				previousSteadyPings = nowSteadyPings

				diagnostics := switcherFacade.Diagnostics()
				ledger := switcher.sessionReleases()
				t.Logf("[Q05] carrier=%s round=%d transport=%d actual=%s generation=%d builds=%d releases=%d ledgerReleased=%d ledgerSkipped=%d routerFlows=%d routerClosed=%d udpFlows=%d udpClosed=%d udpEchoed=%d dnsQueries=%d steadyPings=%d",
					transportCase.wantString, round+1, switcher.sessionTransport.Load(), q05TransportName(switcher.sessionTransport.Load()),
					diagnostics.Generation, diagnostics.Builds, diagnostics.Releases, ledger.Released, ledger.Skipped,
					router.flows.Load(), router.closed.Load(), router.udpFlows.Load(), router.udpClosed.Load(),
					router.udpEchoed.Load(), router.dnsQueries.Load(), nowSteadyPings)
				require.Equal(t, round+1, diagnostics.Builds, "every generation's first demand must build exactly one stack")
				require.Equal(t, round, diagnostics.Releases, "each previous generation must be released exactly once")
				require.Equal(t, uint64(round+1), diagnostics.Generation)
				require.Equal(t, uint64(round), ledger.Released)
				require.Zero(t, ledger.Skipped, "a deferred release was refused: %v", ledger.LastError)
				require.True(t, switcherFacade.Built())

				_ = longConn.Close()

				if round+1 < rounds {
					// Real product network-change path for the switcher only. The steady sibling is
					// not touched and keeps echoing on its own long flow.
					switcher.InterfaceUpdated(context.Background())
					require.Eventually(t, func() bool {
						return switcherFacade.Diagnostics().Releases == round+1
					}, 20*time.Second, 5*time.Millisecond, "the old generation was not released after switch %d", round+1)
					require.Eventually(t, func() bool {
						return switcher.sessionReleases().Released == uint64(round+1)
					}, 20*time.Second, 5*time.Millisecond)
					require.False(t, switcherFacade.Built(), "the old generation's stack is still built after release")
					waitForSessionReady(t, switcher, 30*time.Second)
					require.Eventually(t, func() bool {
						return switcher.sessionTransport.Load() == transportCase.wantLoad
					}, 10*time.Second, 5*time.Millisecond, "the replacement generation did not use the expected carrier")
				}
			}

			// Retire the last round's generation and assert the resource ledger is exact.
			switcher.SetKeepIdleConnections(false)
			require.Eventually(t, func() bool {
				return switcherFacade.Diagnostics().Releases == rounds
			}, 20*time.Second, 5*time.Millisecond)
			require.Eventually(t, func() bool {
				return switcher.sessionReleases().Released == rounds && switcher.sessionReleases().Skipped == 0
			}, 20*time.Second, 5*time.Millisecond)
			require.False(t, switcherFacade.Built())
			require.Equal(t, uint64(rounds), switcherFacade.Generation())
			require.Equal(t, rounds, switcherFacade.Diagnostics().Builds)

			// "Next connection": resume -> exactly one more generation builds on demand and carries
			// a fresh flow; then retire it again so the final resource counts close exactly.
			switcher.SetKeepIdleConnections(true)
			waitForSessionReady(t, switcher, 30*time.Second)
			require.Eventually(t, func() bool {
				return switcher.sessionTransport.Load() == transportCase.wantLoad
			}, 10*time.Second, 5*time.Millisecond)
			nextConn := carrierRoundTrip(t, switcher, destination, "next-connection")
			q05PingConn(t, nextConn, []byte("next-connection-second-ping"))
			nextDiagnostics := switcherFacade.Diagnostics()
			t.Logf("[Q05] carrier=%s next-connection generation=%d builds=%d releases=%d ledgerReleased=%d",
				transportCase.wantString, nextDiagnostics.Generation, nextDiagnostics.Builds, nextDiagnostics.Releases,
				switcher.sessionReleases().Released)
			require.Equal(t, uint64(rounds+1), nextDiagnostics.Generation)
			require.Equal(t, rounds+1, nextDiagnostics.Builds)
			require.Equal(t, rounds, nextDiagnostics.Releases)
			_ = nextConn.Close()
			switcher.SetKeepIdleConnections(false)
			require.Eventually(t, func() bool {
				return switcherFacade.Diagnostics().Releases == rounds+1 && !switcherFacade.Built()
			}, 20*time.Second, 5*time.Millisecond)
			require.Eventually(t, func() bool {
				ledger := switcher.sessionReleases()
				return ledger.Released == rounds+1 && ledger.Skipped == 0
			}, 20*time.Second, 5*time.Millisecond)
			require.Equal(t, rounds+1, switcherFacade.Diagnostics().Builds)

			// Stop the healthy sibling only after every switcher round completed, then verify its
			// own single long flow built once and is released once.
			close(stopSteady)
			_ = steadyConn.Close()
			steadyWG.Wait()
			select {
			case steadyErr := <-steadyErrors:
				t.Fatalf("healthy sibling flow failed after all rounds: %v", steadyErr)
			default:
			}
			steady.SetKeepIdleConnections(false)
			require.Eventually(t, func() bool {
				return steadyFacade.Diagnostics().Releases >= 1 && !steadyFacade.Built()
			}, 20*time.Second, 5*time.Millisecond, "the healthy sibling stack was not released")
			require.Equal(t, 1, steadyFacade.Diagnostics().Builds)
			require.Equal(t, 1, steadyFacade.Diagnostics().Releases)
			require.Equal(t, uint64(1), steadyFacade.Generation())
			require.EqualValues(t, 1, steady.sessionReleases().Released)
			require.Zero(t, steady.sessionReleases().Skipped)

			// All server-side inner flows (TCP + UDP/DNS) are returned after every session ends.
			require.Eventually(t, func() bool {
				return router.flows.Load() == router.closed.Load() &&
					router.udpFlows.Load() == router.udpClosed.Load() &&
					router.udpFlows.Load() > 0 && router.flows.Load() > 0
			}, 20*time.Second, 10*time.Millisecond,
				"server flows not closed: tcp flows=%d closed=%d udp flows=%d closed=%d",
				router.flows.Load(), router.closed.Load(), router.udpFlows.Load(), router.udpClosed.Load())
			require.GreaterOrEqual(t, router.dnsQueries.Load(), int32(rounds))
			require.GreaterOrEqual(t, router.udpEchoed.Load(), int32(rounds))
			t.Logf("[Q05] carrier=%s final: steadyPings=%d routerFlows=%d routerClosed=%d udpFlows=%d udpClosed=%d dnsQueries=%d",
				transportCase.wantString, steadyPings.Load(), router.flows.Load(), router.closed.Load(),
				router.udpFlows.Load(), router.udpClosed.Load(), router.dnsQueries.Load())
		})
	}
}
