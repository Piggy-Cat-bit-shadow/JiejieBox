package transport

import (
	"context"
	"fmt"
	"net"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/dialer"
	C "github.com/sagernet/sing-box/constant"
	boxDNS "github.com/sagernet/sing-box/dns"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	M "github.com/sagernet/sing/common/metadata"

	mDNS "github.com/miekg/dns"
	"github.com/stretchr/testify/require"
)

func r23AnswerResponse(request *mDNS.Msg, address string) *mDNS.Msg {
	response := new(mDNS.Msg)
	response.SetReply(request)
	response.Answer = []mDNS.RR{&mDNS.A{
		Hdr: mDNS.RR_Header{Name: request.Question[0].Name, Rrtype: mDNS.TypeA, Class: mDNS.ClassINET, Ttl: 60},
		A:   net.ParseIP(address).To4(),
	}}
	return response
}

// Round 23 P0: a UDP answer with TC set makes UDPTransport exchange over a fresh TCP connection.
// exchangeTCP used to return the first ReadMessage without checking its transaction id or
// question, so a wrong/replayed/spoofed TCP response was accepted as the final answer. The server
// below is deterministic: UDP returns TC, then TCP sends one mismatched response followed by the
// correct one on the same connection. The mismatched response must be skipped and the correct
// fallback answer returned.
func TestR23UDPTruncationTCPFallbackValidatesResponse(t *testing.T) {
	for _, wrongKind := range []string{"id", "question"} {
		t.Run(wrongKind, func(t *testing.T) {
			// The UDP and TCP face of this fixture must share one numeric loopback port. The
			// former bind-then-close probe can lose that port to another parallel package or
			// to the kernel's ephemeral allocator before the second bind. Retry the pair on a
			// fresh ephemeral UDP port; once both binds succeed they stay open for the test.
			var udpConn net.PacketConn
			var tcpListener net.Listener
			for attempt := 0; ; attempt++ {
				var err error
				udpConn, err = net.ListenPacket("udp4", "127.0.0.1:0")
				require.NoError(t, err)
				tcpListener, err = net.Listen("tcp4", udpConn.LocalAddr().String())
				if err == nil {
					break
				}
				require.NoError(t, udpConn.Close())
				if attempt == 19 {
					t.Fatalf("could not bind matching loopback UDP/TCP port after 20 attempts: %v", err)
				}
			}
			t.Cleanup(func() { _ = udpConn.Close() })
			t.Cleanup(func() { _ = tcpListener.Close() })

			udpQuery := make(chan *mDNS.Msg, 1)
			go func() {
				buffer := make([]byte, 4096)
				n, remote, readErr := udpConn.ReadFrom(buffer)
				if readErr != nil {
					return
				}
				request := new(mDNS.Msg)
				if request.Unpack(buffer[:n]) != nil {
					return
				}
				response := new(mDNS.Msg)
				response.SetReply(request)
				response.Truncated = true
				raw, packErr := response.Pack()
				if packErr != nil {
					return
				}
				_, _ = udpConn.WriteTo(raw, remote)
				udpQuery <- request
			}()
			tcpDone := make(chan error, 1)
			go func() {
				conn, acceptErr := tcpListener.Accept()
				if acceptErr != nil {
					tcpDone <- acceptErr
					return
				}
				defer conn.Close()
				request, readErr := ReadMessage(conn)
				if readErr != nil {
					tcpDone <- readErr
					return
				}
				wrong := r23AnswerResponse(request, "192.0.2.99")
				if wrongKind == "id" {
					wrong.Id = request.Id + 0x1234
				} else {
					wrong.Question[0].Name = "wrong.example."
					wrong.Answer[0].Header().Name = "wrong.example."
				}
				if writeErr := WriteMessage(conn, wrong.Id, wrong); writeErr != nil {
					tcpDone <- writeErr
					return
				}
				correct := r23AnswerResponse(request, "192.0.2.2")
				tcpDone <- WriteMessage(conn, request.Id, correct)
			}()

			transportDialer, err := dialer.NewDefault(context.Background(), option.DialerOptions{})
			require.NoError(t, err)
			transport := NewUDPRaw(
				log.NewNOPFactory().Logger(),
				boxDNS.NewTransportAdapter(C.DNSTypeUDP, "r23-udp-trunc-fallback", nil),
				transportDialer,
				M.SocksaddrFromNet(udpConn.LocalAddr()),
			)
			t.Cleanup(func() { _ = transport.Close() })

			message := new(mDNS.Msg)
			message.SetQuestion("fallback.example.", mDNS.TypeA)
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			response, err := transport.Exchange(ctx, message)
			require.NoError(t, err, "the correct fallback response must still be accepted")
			require.NotNil(t, response)
			require.EqualValues(t, message.Id, response.Id)
			require.Equal(t, "fallback.example.", response.Question[0].Name)
			require.Equal(t, "192.0.2.2", response.Answer[0].(*mDNS.A).A.String())

			request := <-udpQuery
			require.Equal(t, "fallback.example.", request.Question[0].Name)
			select {
			case err := <-tcpDone:
				require.NoError(t, err)
			case <-time.After(5 * time.Second):
				t.Fatal(fmt.Sprintf("TCP fallback server did not finish (%s)", wrongKind))
			}
		})
	}
}
