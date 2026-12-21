package listener

import (
	"net"
	"net/netip"
)

// RunningTCPEndpoint reports the TCP endpoint a started Listener is actually bound to.
//
// It is the runtime-side truth for a dynamic port (listen_port 0) and for wildcard
// listeners: the configured document only carries the requested port and address.
// The returned addresses are the loopback addresses a local client can dial for
// this listener; listen is the real bound address ("0.0.0.0" / "::" stay visible
// so callers can tell a wildcard listener from a loopback-only one).
//
// It returns ok=false when the TCP listener has not been started (or has been
// closed and cleared), so callers never report an endpoint that cannot accept
// connections.
func (l *Listener) RunningTCPEndpoint() (listen string, addresses []string, port uint16, ok bool) {
	if l == nil || l.tcpListener == nil || l.shutdown.Load() || l.tcpAcceptDone.Load() {
		return "", nil, 0, false
	}
	return tcpEndpointOf(l.tcpListener.Addr())
}

func tcpEndpointOf(address net.Addr) (listen string, addresses []string, port uint16, ok bool) {
	if address == nil {
		return "", nil, 0, false
	}
	tcpAddress, isTCP := address.(*net.TCPAddr)
	if !isTCP || tcpAddress.Port <= 0 || tcpAddress.Port > 65535 {
		return "", nil, 0, false
	}
	addr, parsed := netip.AddrFromSlice(tcpAddress.IP)
	if !parsed {
		return "", nil, 0, false
	}
	addr = addr.Unmap()
	listen = addr.String()
	switch {
	case addr.IsUnspecified() && addr.Is4():
		// The actual bind is 0.0.0.0: a local client has to dial a loopback address.
		listen = "0.0.0.0"
		addresses = []string{"127.0.0.1"}
	case addr.IsUnspecified():
		// The actual bind is [::]. NetworkWithAddressFamily() binds an
		// unspecified IPv6 address as tcp6 (IPv6-only), so 127.0.0.1 is NOT a
		// valid dial target for this listener.
		listen = "::"
		addresses = []string{"::1"}
	default:
		addresses = []string{addr.String()}
	}
	return listen, addresses, uint16(tcpAddress.Port), true
}
