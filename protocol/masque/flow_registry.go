package masque

// flowRegistry owns the inner connections this endpoint handed to the router.
//
// # Why the endpoint has to own them
//
// A CONNECT-IP session's inner flows are created by the userspace stack and handed to the router
// through NewConnectionEx. The stack keys them by 4-tuple and has no idea which session carried
// them, so when a session retires nothing closes them: the old flow keeps its socket and its stack
// resources past the session that it belonged to. The address a flow's source shows IS the session's
// identity - the server assigned it from that session's pool - so the endpoint is the only layer
// that can say "these flows belong to the generation that just left".

import (
	"net"
	"net/netip"
	"sync"

	"github.com/sagernet/sing-box/transport/masque"
	N "github.com/sagernet/sing/common/network"
)

// flowEntry records which session owns a flow as well as the inner source address it arrived
// from. The address alone is not a complete identity: a client may send from an address inside a
// route it advertised (site-to-network routing or a static local address), which is not one of
// the addresses the server assigned to it. The session token is captured when the flow is created.
type flowEntry struct {
	source netip.Addr
	owner  *masque.SessionOwner
}

type flowRegistry struct {
	access sync.Mutex
	// closed is set by closeAll. A flow that arrives after the endpoint began teardown must not be
	// registered: no later closeAll will run, so it would keep its socket past the endpoint.
	closed bool
	// flows maps each live inner connection to the inner source address it arrived from and the
	// session that owned that source when the flow was created.
	flows map[net.Conn]flowEntry
	// packets is the datagram half, kept separately because the two connection types do not share a
	// concrete type beyond net.Conn.
	packets map[N.PacketConn]flowEntry
}

func (r *flowRegistry) add(conn net.Conn, source netip.Addr) bool {
	return r.addOwned(conn, source, nil)
}

func (r *flowRegistry) addOwned(conn net.Conn, source netip.Addr, owner *masque.SessionOwner) bool {
	r.access.Lock()
	if r.closed {
		r.access.Unlock()
		_ = conn.Close()
		return false
	}
	if owner.Retired() {
		// The owner lookup and this registration take separate locks. If the session retired in
		// between, closeOwner has already scanned (or is about to scan) the registry under this
		// same lock; registering now would leave a flow that no future release would close.
		r.access.Unlock()
		_ = conn.Close()
		return false
	}
	if r.flows == nil {
		r.flows = make(map[net.Conn]flowEntry)
	}
	r.flows[conn] = flowEntry{source: source, owner: owner}
	r.access.Unlock()
	return true
}

func (r *flowRegistry) remove(conn net.Conn) {
	r.access.Lock()
	delete(r.flows, conn)
	r.access.Unlock()
}

func (r *flowRegistry) addPacket(conn N.PacketConn, source netip.Addr) bool {
	return r.addPacketOwned(conn, source, nil)
}

func (r *flowRegistry) addPacketOwned(conn N.PacketConn, source netip.Addr, owner *masque.SessionOwner) bool {
	r.access.Lock()
	if r.closed {
		r.access.Unlock()
		_ = conn.Close()
		return false
	}
	if owner.Retired() {
		r.access.Unlock()
		_ = conn.Close()
		return false
	}
	if r.packets == nil {
		r.packets = make(map[N.PacketConn]flowEntry)
	}
	r.packets[conn] = flowEntry{source: source, owner: owner}
	r.access.Unlock()
	return true
}

func (r *flowRegistry) removePacket(conn N.PacketConn) {
	r.access.Lock()
	delete(r.packets, conn)
	r.access.Unlock()
}

// closeFor closes every flow whose inner source lies in addresses and removes it from the registry.
// It returns how many it closed, which is what the release test asserts on.
func (r *flowRegistry) closeFor(addresses []netip.Addr) int {
	if len(addresses) == 0 {
		return 0
	}
	owned := make(map[netip.Addr]struct{}, len(addresses))
	for _, address := range addresses {
		owned[address] = struct{}{}
	}
	return r.closeMatching(func(entry flowEntry) bool {
		_, isOwned := owned[entry.source]
		return isOwned
	})
}

// closeOwner closes every flow tagged with this exact session and removes it from the registry.
//
// This is the half that reaches flows whose source address is not in the session's ADDRESS_ASSIGN
// list: a client-originated flow from a client-advertised route address carries the session token
// captured by addOwned/addPacketOwned when it was created.
func (r *flowRegistry) closeOwner(owner *masque.SessionOwner) int {
	if owner == nil {
		return 0
	}
	return r.closeMatching(func(entry flowEntry) bool {
		return entry.owner == owner
	})
}

func (r *flowRegistry) closeMatching(matches func(flowEntry) bool) int {
	r.access.Lock()
	var connections []net.Conn
	for conn, entry := range r.flows {
		if matches(entry) {
			connections = append(connections, conn)
			delete(r.flows, conn)
		}
	}
	var packetConnections []N.PacketConn
	for conn, entry := range r.packets {
		if matches(entry) {
			packetConnections = append(packetConnections, conn)
			delete(r.packets, conn)
		}
	}
	r.access.Unlock()
	// Close outside the lock: a Close can block on the peer's socket, and the registry must not hold
	// the endpoint's other flows behind it.
	for _, conn := range connections {
		_ = conn.Close()
	}
	for _, conn := range packetConnections {
		_ = conn.Close()
	}
	return len(connections) + len(packetConnections)
}

// closeAll closes every recorded flow. Endpoint teardown uses it so a Close does not leave inner
// sockets behind the stack it is about to release.
func (r *flowRegistry) closeAll() int {
	r.access.Lock()
	r.closed = true
	var connections []net.Conn
	for conn := range r.flows {
		connections = append(connections, conn)
	}
	r.flows = nil
	var packetConnections []N.PacketConn
	for conn := range r.packets {
		packetConnections = append(packetConnections, conn)
	}
	r.packets = nil
	r.access.Unlock()
	for _, conn := range connections {
		_ = conn.Close()
	}
	for _, conn := range packetConnections {
		_ = conn.Close()
	}
	return len(connections) + len(packetConnections)
}
