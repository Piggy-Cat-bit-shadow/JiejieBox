package tuic

import (
	"context"
	"fmt"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	sbTLS "github.com/sagernet/sing-box/common/tls"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-quic/tuic"
	"github.com/sagernet/sing/common/json/badoption"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/gofrs/uuid/v5"
	"github.com/stretchr/testify/require"
)

// credentialReloadTestALPN is a test-only protocol so a stray QUIC listener cannot answer.
const credentialReloadTestALPN = "b3-2-tuic-credential-reload-test"

// credentialReloadEchoHandler completes a TUIC CONNECT stream by echoing it. The echo
// is what makes a rejected authentication observable on the client: the server closes
// the QUIC connection, so the read that should return the echo fails instead.
type credentialReloadEchoHandler struct{}

func (credentialReloadEchoHandler) NewConnectionEx(ctx context.Context, conn net.Conn, source M.Socksaddr, destination M.Socksaddr, onClose N.CloseHandlerFunc) {
	go func() {
		if onClose != nil {
			defer onClose(nil)
		}
		defer conn.Close()
		_, _ = io.Copy(conn, conn)
	}()
}

func (credentialReloadEchoHandler) NewPacketConnectionEx(ctx context.Context, conn N.PacketConn, source M.Socksaddr, destination M.Socksaddr, onClose N.CloseHandlerFunc) {
	_ = conn.Close()
	if onClose != nil {
		onClose(nil)
	}
}

// TestConcurrentCredentialReloadKeepsEveryAuthenticationValid pins the consumer half of
// sing-quic's user-table contract (the table became one atomic.Pointer[userTable] in
// 072b3a8abeab). The server is a real tuic.Service over a real loopback QUIC connection,
// and every attempt authenticates a real TLS connection: UpdateUsers is hammered between
// two tables that both bind userA/passwordA but to DIFFERENT user ids.
//
// That permutation is the point. A table is only consistent when userMap and passwordMap
// come from the same update: table A maps userA to id 0 carrying passwordA in slot 0,
// table B maps userA to id 1 carrying passwordA in slot 1. Either whole table
// authenticates correctly. The pre-atomic implementation replaced the two maps one after
// the other, so an authentication that read userMap from one update and passwordMap from
// the other got user id 0 with table B's slot-0 password (or id 1 with the empty slot 1):
// the exported keying material then differed from the client's token and the server
// rejected a credential that was never actually changed.
func TestConcurrentCredentialReloadKeepsEveryAuthenticationValid(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	logger := log.NewNOPFactory().NewLogger("tuic-credential-reload")

	privateKeyPEM, certificatePEM, err := sbTLS.GenerateCertificate(nil, nil, time.Now, "tuic.b3-2.test", time.Now().Add(time.Hour))
	require.NoError(t, err, "generate the server certificate")
	serverConfig, err := sbTLS.NewServer(ctx, logger, option.InboundTLSOptions{
		Enabled:     true,
		ServerName:  "tuic.b3-2.test",
		ALPN:        badoption.Listable[string]{credentialReloadTestALPN},
		Certificate: badoption.Listable[string]{string(certificatePEM)},
		Key:         badoption.Listable[string]{string(privateKeyPEM)},
	})
	require.NoError(t, err, "build the server TLS config")
	require.NotNil(t, serverConfig)
	require.NoError(t, serverConfig.Start(), "start the server TLS config")
	t.Cleanup(func() { _ = serverConfig.Close() })

	service, err := tuic.NewService[int](tuic.ServiceOptions{
		Context:           ctx,
		Logger:            logger,
		TLSConfig:         serverConfig,
		CongestionControl: "cubic",
		AuthTimeout:       3 * time.Second,
		Heartbeat:         10 * time.Second,
		UDPTimeout:        10 * time.Second,
		Handler:           credentialReloadEchoHandler{},
	})
	require.NoError(t, err, "build the TUIC service")
	packetConn, err := net.ListenPacket("udp", "127.0.0.1:0")
	require.NoError(t, err, "listen on loopback")
	require.NoError(t, service.Start(packetConn), "start the TUIC service")
	t.Cleanup(func() {
		_ = service.Close()
		_ = packetConn.Close()
	})

	userA := uuid.Must(uuid.FromString("00000000-0000-0000-0000-00000000a0a0"))
	userB := uuid.Must(uuid.FromString("00000000-0000-0000-0000-00000000b0b0"))
	const (
		passwordA = "password-a"
		passwordB = "password-b"
	)
	// Both tables give userA passwordA, but at different user ids: a mixed snapshot
	// therefore authenticates with the wrong password, not with a missing user.
	tableA := func() {
		service.UpdateUsers([]int{0, 1}, [][16]byte{userA, userB}, []string{passwordA, passwordB})
	}
	tableB := func() {
		service.UpdateUsers([]int{0, 1}, [][16]byte{userB, userA}, []string{passwordB, passwordA})
	}

	serverAddress := M.ParseSocksaddr(packetConn.LocalAddr().String())
	clientConfig, err := sbTLS.NewClient(ctx, logger, serverAddress.String(), option.OutboundTLSOptions{
		Enabled:    true,
		ServerName: "tuic.b3-2.test",
		Insecure:   true,
		ALPN:       badoption.Listable[string]{credentialReloadTestALPN},
	})
	require.NoError(t, err, "build the client TLS config")
	client, err := tuic.NewClient(tuic.ClientOptions{
		Context:           ctx,
		Dialer:            &N.DefaultDialer{},
		ServerAddress:     serverAddress,
		TLSConfig:         clientConfig,
		UUID:              userA,
		Password:          passwordA,
		CongestionControl: "cubic",
	})
	require.NoError(t, err, "build the TUIC client")
	// One QUIC connection per attempt: the authentication uni-stream is sent once per
	// connection, so this is what makes the reload window observable per attempt.
	client.SetKeepIdleConnections(false)
	t.Cleanup(func() { _ = client.CloseWithError(nil) })

	var stop atomic.Bool
	var hammer sync.WaitGroup
	hammer.Add(1)
	go func() {
		defer hammer.Done()
		for !stop.Load() {
			tableA()
			tableB()
		}
	}()
	tableA()

	destination := M.ParseSocksaddr("echo.b3-2.test:443")
	const attempts = 80
	var failures []error
	for attempt := 0; attempt < attempts; attempt++ {
		dialCtx, dialCancel := context.WithTimeout(ctx, 10*time.Second)
		conn, dialErr := client.DialConn(dialCtx, destination)
		if dialErr != nil {
			failures = append(failures, fmt.Errorf("attempt %d: dial: %w", attempt, dialErr))
			dialCancel()
			continue
		}
		_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
		_, writeErr := conn.Write([]byte("ping"))
		if writeErr == nil {
			var reply [4]byte
			if _, readErr := io.ReadFull(conn, reply[:]); readErr != nil {
				writeErr = fmt.Errorf("read echo: %w", readErr)
			} else if string(reply[:]) != "ping" {
				writeErr = fmt.Errorf("echo = %q, want %q", reply[:], "ping")
			}
		}
		_ = conn.Close()
		dialCancel()
		if writeErr != nil {
			failures = append(failures, fmt.Errorf("attempt %d: %w", attempt, writeErr))
		}
	}
	stop.Store(true)
	hammer.Wait()

	require.Empty(t, failures, "a credential reload rejected an authentication that never changed (%d/%d attempts failed)",
		len(failures), attempts)
}
