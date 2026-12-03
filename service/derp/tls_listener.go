//go:build with_tailscale

package derp

import (
	"net"

	aTLS "github.com/sagernet/sing/common/tls"
)

// newOwnedTLSListener wraps listener in the lazy TLS accept the pinned sing wrapper provides,
// and takes ownership of the accepted transport.
//
// # Why this wrapper exists
//
// The pinned sing lazy conn (common/tls/listener.go) performs the TLS handshake on the first
// Read and then REPLACES its embedded net.Conn with the TLS conn. The replacement happens
// under the conn's mutex, but Close is not defined on the wrapper at all: it is promoted from
// the embedded net.Conn and reads that field WITHOUT the mutex. net/http calls Close from
// Server.Close on another goroutine, so closing the service while a handshake is finishing is
// a data race inside the dependency - the pin cannot move from here.
//
// The service therefore owns the connection it accepted: the conn handed to net/http closes
// THAT transport and never reads the swap-prone embedded field. Closing a net.Conn is safe
// concurrently with reads, writes and handshakes, and it is what releases a handshake that is
// waiting for the peer - ServerHandshake returns an error, the per-connection goroutine exits,
// and Close does not wait for the peer either. Established sessions lose their transport the
// same way http.Server.Close would close them.
//
// Everything else is the dependency's own behaviour unchanged: Read, Write, the deadlines, the
// local and remote addresses, and the handshake itself are forwarded to its lazy conn, so only
// the closing side differs.
type ownedTLSListener struct {
	net.Listener
	config aTLS.ServerConfig
}

func newOwnedTLSListener(listener net.Listener, config aTLS.ServerConfig) net.Listener {
	return &ownedTLSListener{Listener: listener, config: config}
}

func (l *ownedTLSListener) Accept() (net.Conn, error) {
	transport, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	return &ownedTLSConn{
		LazyConn:  aTLS.NewLazyConn(transport, l.config),
		transport: transport,
	}, nil
}

// ownedTLSConn is the accepted connection as net/http sees it. Close is deliberately the only
// method this type defines: it must not go through the dependency's promoted Close, which is
// the unlocked read of the field HandshakeContext replaces. See ownedTLSListener.
type ownedTLSConn struct {
	*aTLS.LazyConn
	transport net.Conn
}

func (c *ownedTLSConn) Close() error {
	return c.transport.Close()
}
