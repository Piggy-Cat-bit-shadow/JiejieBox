package trojan

// Round22 audit: the Trojan outbound had TLS-disabled construction tests, the lazy prototype
// suite and the generation-gate test, but nothing exercised an error after its carrier was
// dialled. DialContext switches on the requested network only after dialling; the default branch
// returns ErrUnknownNetwork with the live conn unowned. This loopback listener observes EOF only
// when the production path closes it.

import (
	"context"
	"io"
	"net"
	"testing"
	"time"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/transport/trojan"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

func TestRound22TrojanUnsupportedNetworkClosesTheDialledCarrier(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	accepted := make(chan net.Conn, 1)
	go func() {
		conn, acceptErr := listener.Accept()
		if acceptErr == nil {
			accepted <- conn
		}
	}()
	port := uint16(listener.Addr().(*net.TCPAddr).Port)
	outbound := &Outbound{
		logger:     log.NewNOPFactory().NewLogger("trojan-round22"),
		dialer:     N.SystemDialer,
		serverAddr: M.ParseSocksaddrHostPort("127.0.0.1", port),
		key:        trojan.Key("round22-password"),
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	conn, err := outbound.DialContext(ctx, "unix", M.ParseSocksaddrHostPort("127.0.0.1", port))
	require.Error(t, err)
	require.Nil(t, conn)

	var serverConn net.Conn
	select {
	case serverConn = <-accepted:
	case <-time.After(2 * time.Second):
		t.Fatal("the outbound never dialled the loopback carrier")
	}
	defer serverConn.Close()
	require.NoError(t, serverConn.SetReadDeadline(time.Now().Add(1*time.Second)))
	buffer := make([]byte, 1)
	_, readErr := serverConn.Read(buffer)
	require.ErrorIs(t, readErr, io.EOF,
		"the dialled carrier connection was not closed after the outbound returned its error: read ended with %v", readErr)
}
