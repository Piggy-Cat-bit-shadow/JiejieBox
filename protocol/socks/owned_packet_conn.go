package socks

import (
	"context"
	"net"
	"net/netip"
	"strings"
	"sync"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing/common/buf"
	"github.com/sagernet/sing/common/bufio"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

// ownedDestinationPacketConn is the per-datagram half of destination DNS ownership.
//
// # Why the dial-time resolution is not enough
//
// An unconnected SOCKS5 UDP association (or a UoT session in its non-connect form) carries the
// destination in EVERY datagram, not in the session handshake. Resolving only the session's first
// destination therefore changes the request header and leaves every datagram behind it naming the
// user's domain again. The peer would resolve the name after all, which is the exact outcome
// destination_dns_ownership exists to prevent.
//
// This wrapper sits on the packet connection the outbound returns. It rewrites domain destinations
// through the outbound's existing target DNS policy on every write path (`WriteTo`, `WritePacket`,
// the packet batch writer and the packet offload encoder), keeps the chosen address of the session's
// initial destination, refuses a datagram whose name cannot be resolved, and maps the replies back
// to the original domain so a caller still sees the destination it named.
//
// It deliberately does NOT implement ReaderWithUpstream/WriterWithUpstream: those would make the
// connection replaceable and let the copy engine's capability walks reach the unwrapped SOCKS
// connection, skipping this translation. Upstream() is exposed for explicit inspection only (and
// for the buffer-headroom walks, which look for it independently of replaceability).
type ownedDestinationPacketConn struct {
	N.NetPacketConn

	outbound *Outbound
	ctx      context.Context
	cancel   context.CancelFunc

	// initialDomain/initialAddress are the name the session was opened with and the address the
	// local policy chose for it. A later datagram naming the same host reuses that choice: the
	// address actually put on the wire at session setup is the one the server may have seen.
	initialDomain  string
	initialAddress netip.Addr

	access         sync.Mutex
	returnMappings map[netip.AddrPort]ownedDestinationReturn
	returnOrder    []netip.AddrPort
	closed         bool
}

// ownedDestinationReturnCapacity bounds the reply-attribution table. A packet session may name an
// arbitrary number of destinations over its lifetime; the table must not grow without bound. The
// oldest entry is forgotten first, which only loses a name mapping (the address is still returned),
// never the packet itself.
const ownedDestinationReturnCapacity = 512

type ownedDestinationReturn struct {
	original   M.Socksaddr
	conflicted bool
}

func newOwnedDestinationPacketConn(ctx context.Context, packetConn net.PacketConn, outbound *Outbound, initialDestination M.Socksaddr, initialAddress netip.Addr) *ownedDestinationPacketConn {
	netPacketConn, isNetPacketConn := packetConn.(N.NetPacketConn)
	if !isNetPacketConn {
		netPacketConn = bufio.NewPacketConn(packetConn)
	}
	// The context handed to ListenPacket is a setup context: the route layer cancels it as soon
	// as the session is established. Per-datagram resolution happens later, so keep the values
	// (logging/route context) but detach the cancellation; Close() cancels the derived context.
	resolveCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	conn := &ownedDestinationPacketConn{
		NetPacketConn:  netPacketConn,
		outbound:       outbound,
		ctx:            resolveCtx,
		cancel:         cancel,
		returnMappings: make(map[netip.AddrPort]ownedDestinationReturn),
	}
	if initialDestination.IsDomain() && initialAddress.IsValid() {
		conn.initialDomain = initialDestination.Fqdn
		conn.initialAddress = initialAddress
		conn.recordReturn(M.SocksaddrFrom(initialAddress, initialDestination.Port), initialDestination)
	}
	return conn
}

// mapDestination turns a domain destination into the locally chosen address. An IP destination is
// returned untouched: pure-IP traffic never needs a lookup, and a literal destination is already
// an address the peer may receive. Every destination that will actually be written claims its
// endpoint for reply attribution - a literal address is an owner too, not only a resolved name.
func (c *ownedDestinationPacketConn) mapDestination(destination M.Socksaddr) (M.Socksaddr, error) {
	if !destination.IsDomain() {
		// A literal destination is an endpoint the caller actually chose. Record it just as a
		// resolved name records the address it claimed: a name and a literal that share one
		// endpoint must conflict (see recordReturn), whichever of them was written first.
		c.recordReturn(destination, destination)
		return destination, nil
	}
	if c.initialDomain != "" && strings.EqualFold(destination.Fqdn, c.initialDomain) {
		mapped := M.SocksaddrFrom(c.initialAddress, destination.Port)
		c.recordReturn(mapped, destination)
		return mapped, nil
	}
	addresses, owned, err := c.outbound.resolveDestinationForDownstream(c.ctx, destination)
	if err != nil {
		return M.Socksaddr{}, err
	}
	if !owned {
		return destination, nil
	}
	var chosen netip.Addr
	for _, address := range addresses {
		if address.IsValid() {
			chosen = address
			break
		}
	}
	if !chosen.IsValid() {
		return M.Socksaddr{}, E.New("socks: no usable address for destination ", destination.Fqdn,
			"; destination_dns_ownership forbids forwarding the unresolved name to the proxy")
	}
	mapped := M.SocksaddrFrom(chosen, destination.Port)
	c.recordReturn(mapped, destination)
	return mapped, nil
}

// recordReturn remembers that replies from this endpoint belong to the original destination. The
// original is what actually went on the wire for this endpoint: a resolved name (the caller saw the
// domain) OR a literal address (the caller saw that address). The endpoint is the full address AND
// port after unmapping: one session (and usually one numeric address) can carry several
// destinations on different ports. The attribution is only ever used for presentation to the
// caller; a name and a literal sharing one endpoint conflict, and the endpoint is then left as the
// numeric address instead of being aliased to either one.
func (c *ownedDestinationPacketConn) recordReturn(mapped M.Socksaddr, original M.Socksaddr) {
	if !mapped.IsIP() || !original.IsValid() {
		return
	}
	if original.IsIP() {
		// A v4 literal and its v4-mapped v6 spelling are the same numeric owner.
		original = M.SocksaddrFrom(original.Addr.Unmap(), original.Port)
	}
	key := netip.AddrPortFrom(mapped.Addr.Unmap(), mapped.Port)
	c.access.Lock()
	defer c.access.Unlock()
	if c.closed {
		return
	}
	if entry, loaded := c.returnMappings[key]; loaded {
		if !entry.conflicted && !sameReturnOriginal(entry.original, original) {
			c.returnMappings[key] = ownedDestinationReturn{conflicted: true}
		}
		return
	}
	if len(c.returnMappings) >= ownedDestinationReturnCapacity && len(c.returnOrder) > 0 {
		delete(c.returnMappings, c.returnOrder[0])
		c.returnOrder = c.returnOrder[1:]
	}
	c.returnMappings[key] = ownedDestinationReturn{original: original}
	c.returnOrder = append(c.returnOrder, key)
}

// sameReturnOriginal reports whether two originals name the same destination for attribution.
// Numeric spellings are compared after unmapping; domains are DNS names, so case is not an owner
// distinction. The stored original itself is kept as first recorded (its spelling is what a caller
// that resolved a name expects to see again).
func sameReturnOriginal(a M.Socksaddr, b M.Socksaddr) bool {
	if a == b {
		return true
	}
	if a.IsDomain() || b.IsDomain() {
		return a.IsDomain() && b.IsDomain() && a.Port == b.Port && strings.EqualFold(a.Fqdn, b.Fqdn)
	}
	return a.Port == b.Port && a.Addr.Unmap() == b.Addr.Unmap()
}

func (c *ownedDestinationPacketConn) mapReturnDestination(destination M.Socksaddr) M.Socksaddr {
	if !destination.IsIP() {
		return destination
	}
	key := netip.AddrPortFrom(destination.Addr.Unmap(), destination.Port)
	c.access.Lock()
	entry, loaded := c.returnMappings[key]
	c.access.Unlock()
	if !loaded || entry.conflicted || !entry.original.IsDomain() {
		return destination
	}
	return entry.original
}

func (c *ownedDestinationPacketConn) mapReturnAddress(addr net.Addr) net.Addr {
	source := M.SocksaddrFromNet(addr)
	mapped := c.mapReturnDestination(source)
	if mapped == source {
		return addr
	}
	return mapped.NetAddr()
}

func (c *ownedDestinationPacketConn) ReadFrom(p []byte) (n int, addr net.Addr, err error) {
	n, addr, err = c.NetPacketConn.ReadFrom(p)
	if err != nil {
		return n, addr, err
	}
	return n, c.mapReturnAddress(addr), nil
}

func (c *ownedDestinationPacketConn) ReadPacket(buffer *buf.Buffer) (M.Socksaddr, error) {
	destination, err := c.NetPacketConn.ReadPacket(buffer)
	if err != nil {
		return destination, err
	}
	return c.mapReturnDestination(destination), nil
}

func (c *ownedDestinationPacketConn) WriteTo(p []byte, addr net.Addr) (n int, err error) {
	destination := M.SocksaddrFromNet(addr)
	mapped, err := c.mapDestination(destination)
	if err != nil {
		return 0, err
	}
	return c.NetPacketConn.WriteTo(p, mapped.NetAddr())
}

func (c *ownedDestinationPacketConn) WritePacket(buffer *buf.Buffer, destination M.Socksaddr) error {
	mapped, err := c.mapDestination(destination)
	if err != nil {
		// WritePacket owns the buffer from the moment it is called: the copy loop hands the
		// pooled buffer over and does not release it when the write fails. Nothing was handed to
		// the wrapped writer on this path, so return the buffer to the pool here (and only here;
		// after delegation the wrapped writer owns it).
		buffer.Release()
		return err
	}
	return c.NetPacketConn.WritePacket(buffer, mapped)
}

// WritePacketWithOriginal is the provenance-aware WritePacket form used by the route layer's
// per-datagram packet guard. The guard has already authorised `destination` (the wire address,
// which must not be resolved again) and remembers `original`, the destination the application
// actually named. Record reply attribution for original; the literal the guard produced is not a
// literal the client sent, so it must not conflict with the name it came from.
func (c *ownedDestinationPacketConn) WritePacketWithOriginal(buffer *buf.Buffer, destination M.Socksaddr, original M.Socksaddr) error {
	if !destination.IsIP() || !original.IsValid() {
		// No usable provenance: fall back to the ordinary write semantics (this also covers a
		// destination that still needs the ownership mapping).
		return c.WritePacket(buffer, destination)
	}
	c.recordReturn(destination, original)
	return c.NetPacketConn.WritePacket(buffer, destination)
}

// ownedDestinationPacketBatchWriter preserves the optional batch fast path. Every destination in a
// batch is transformed before the batch is handed on. A destination that cannot be resolved keeps
// the same per-datagram failure contract as the single-packet path: the packets before it are sent
// singly, the failing packet is refused, and the queue behind it is released unsent.
type ownedDestinationPacketBatchWriter struct {
	conn   *ownedDestinationPacketConn
	writer N.PacketBatchWriter
}

func (w *ownedDestinationPacketBatchWriter) WritePacketBatch(buffers []*buf.Buffer, destinations []M.Socksaddr) error {
	if len(buffers) != len(destinations) {
		buf.ReleaseMulti(buffers)
		return E.New("socks: packet batch has ", len(buffers), " buffers and ", len(destinations), " destinations")
	}
	mapped := make([]M.Socksaddr, len(destinations))
	for index, destination := range destinations {
		resolved, err := w.conn.mapDestination(destination)
		if err != nil {
			// Hand the prefix that did resolve to the single-packet writer in order. This is
			// exactly what the non-batch path would have sent before the failing datagram.
			for prefix := 0; prefix < index; prefix++ {
				if writeErr := w.conn.NetPacketConn.WritePacket(buffers[prefix], mapped[prefix]); writeErr != nil {
					buf.ReleaseMulti(buffers[prefix:])
					return writeErr
				}
			}
			buf.ReleaseMulti(buffers[index:])
			return err
		}
		mapped[index] = resolved
	}
	return w.writer.WritePacketBatch(buffers, mapped)
}

func (c *ownedDestinationPacketConn) CreatePacketBatchWriter() (N.PacketBatchWriter, bool) {
	writer, created := bufio.CreatePacketBatchWriter(c.NetPacketConn)
	if !created {
		return nil, false
	}
	return &ownedDestinationPacketBatchWriter{conn: c, writer: writer}, true
}

func (c *ownedDestinationPacketConn) WritePacketBatch(buffers []*buf.Buffer, destinations []M.Socksaddr) error {
	writer, created := c.CreatePacketBatchWriter()
	if created {
		return writer.WritePacketBatch(buffers, destinations)
	}
	// No batch capability underneath: keep the same per-datagram contract as the single-packet
	// path, including the prefix that succeeds before the first failing destination.
	if len(buffers) != len(destinations) {
		buf.ReleaseMulti(buffers)
		return E.New("socks: packet batch has ", len(buffers), " buffers and ", len(destinations), " destinations")
	}
	for index, destination := range destinations {
		mapped, err := c.mapDestination(destination)
		if err != nil {
			buf.ReleaseMulti(buffers[index:])
			return err
		}
		if err = c.NetPacketConn.WritePacket(buffers[index], mapped); err != nil {
			buf.ReleaseMulti(buffers[index:])
			return err
		}
	}
	return nil
}

// ---- packet read waiters ---------------------------------------------------------------------

type ownedDestinationPacketReadWaiter struct {
	conn   *ownedDestinationPacketConn
	waiter N.PacketReadWaiter
}

func (w *ownedDestinationPacketReadWaiter) InitializeReadWaiter(options N.ReadWaitOptions) bool {
	return w.waiter.InitializeReadWaiter(options)
}

func (w *ownedDestinationPacketReadWaiter) WaitReadPacket() (*buf.Buffer, M.Socksaddr, error) {
	buffer, destination, err := w.waiter.WaitReadPacket()
	if err != nil {
		return buffer, destination, err
	}
	return buffer, w.conn.mapReturnDestination(destination), nil
}

func (c *ownedDestinationPacketConn) CreateReadWaiter() (N.PacketReadWaiter, bool) {
	if waiter, isWaiter := c.NetPacketConn.(N.PacketReadWaiter); isWaiter {
		return &ownedDestinationPacketReadWaiter{conn: c, waiter: waiter}, true
	}
	if creator, isCreator := c.NetPacketConn.(N.PacketReadWaitCreator); isCreator {
		waiter, created := creator.CreateReadWaiter()
		if created && waiter != nil {
			return &ownedDestinationPacketReadWaiter{conn: c, waiter: waiter}, true
		}
	}
	return nil, false
}

type ownedDestinationPacketBatchReadWaiter struct {
	conn   *ownedDestinationPacketConn
	waiter N.PacketBatchReadWaiter
}

func (w *ownedDestinationPacketBatchReadWaiter) InitializeReadWaiter(options N.ReadWaitOptions) bool {
	return w.waiter.InitializeReadWaiter(options)
}

func (w *ownedDestinationPacketBatchReadWaiter) WaitReadPackets() ([]*buf.Buffer, []M.Socksaddr, error) {
	buffers, destinations, err := w.waiter.WaitReadPackets()
	if err != nil {
		return buffers, destinations, err
	}
	for index := range destinations {
		destinations[index] = w.conn.mapReturnDestination(destinations[index])
	}
	return buffers, destinations, nil
}

func (c *ownedDestinationPacketConn) CreatePacketBatchReadWaiter() (N.PacketBatchReadWaiter, bool) {
	if waiter, isWaiter := c.NetPacketConn.(N.PacketBatchReadWaiter); isWaiter {
		return &ownedDestinationPacketBatchReadWaiter{conn: c, waiter: waiter}, true
	}
	if creator, isCreator := c.NetPacketConn.(N.PacketBatchReadWaitCreator); isCreator {
		waiter, created := creator.CreatePacketBatchReadWaiter()
		if created && waiter != nil {
			return &ownedDestinationPacketBatchReadWaiter{conn: c, waiter: waiter}, true
		}
	}
	return nil, false
}

type ownedDestinationConnectedBatchReadWaiter struct {
	conn   *ownedDestinationPacketConn
	waiter N.ConnectedPacketBatchReadWaiter
}

func (w *ownedDestinationConnectedBatchReadWaiter) InitializeReadWaiter(options N.ReadWaitOptions) bool {
	return w.waiter.InitializeReadWaiter(options)
}

func (w *ownedDestinationConnectedBatchReadWaiter) WaitReadConnectedPackets() ([]*buf.Buffer, M.Socksaddr, error) {
	buffers, destination, err := w.waiter.WaitReadConnectedPackets()
	if err != nil {
		return buffers, destination, err
	}
	return buffers, w.conn.mapReturnDestination(destination), nil
}

func (c *ownedDestinationPacketConn) CreateConnectedPacketBatchReadWaiter() (N.ConnectedPacketBatchReadWaiter, bool) {
	if waiter, isWaiter := c.NetPacketConn.(N.ConnectedPacketBatchReadWaiter); isWaiter {
		return &ownedDestinationConnectedBatchReadWaiter{conn: c, waiter: waiter}, true
	}
	if creator, isCreator := c.NetPacketConn.(N.ConnectedPacketBatchReadWaitCreator); isCreator {
		waiter, created := creator.CreateConnectedPacketBatchReadWaiter()
		if created && waiter != nil {
			return &ownedDestinationConnectedBatchReadWaiter{conn: c, waiter: waiter}, true
		}
	}
	return nil, false
}

// ---- packet offload --------------------------------------------------------------------------

type ownedDestinationPacketOffload struct {
	conn    *ownedDestinationPacketConn
	offload N.PacketOffload
}

func (o *ownedDestinationPacketOffload) EncodePacket(buffer *buf.Buffer, destination M.Socksaddr) error {
	mapped, err := o.conn.mapDestination(destination)
	if err != nil {
		// Unlike WritePacket, PacketOffload.EncodePacket is a mutation only: the splice caller
		// releases the packet after the call on both success and error. Do not consume the
		// buffer here; the wrapped encoder leaves it to the caller on error as well.
		return err
	}
	return o.offload.EncodePacket(buffer, mapped)
}

func (o *ownedDestinationPacketOffload) DecodePacket(buffer *buf.Buffer) (M.Socksaddr, error) {
	destination, err := o.offload.DecodePacket(buffer)
	if err != nil {
		return destination, err
	}
	return o.conn.mapReturnDestination(destination), nil
}

func (c *ownedDestinationPacketConn) CreatePacketOffload() (N.PacketOffload, bool) {
	creator, isCreator := c.NetPacketConn.(N.PacketOffloadCreator)
	if !isCreator {
		return nil, false
	}
	offload, created := creator.CreatePacketOffload()
	if !created || offload == nil {
		return nil, false
	}
	return &ownedDestinationPacketOffload{conn: c, offload: offload}, true
}

// Upstream exposes the wrapped packet connection for explicit inspection. It is not a replaceable
// reader/writer pair: see the type comment for why the copy engine must stop here.
func (c *ownedDestinationPacketConn) Upstream() any {
	return c.NetPacketConn
}

func (c *ownedDestinationPacketConn) Close() error {
	c.access.Lock()
	c.closed = true
	c.returnMappings = nil
	c.returnOrder = nil
	c.access.Unlock()
	c.cancel()
	return c.NetPacketConn.Close()
}

var (
	_ net.PacketConn                          = (*ownedDestinationPacketConn)(nil)
	_ N.NetPacketConn                         = (*ownedDestinationPacketConn)(nil)
	_ N.PacketBatchWriter                     = (*ownedDestinationPacketConn)(nil)
	_ N.PacketBatchWriteCreator               = (*ownedDestinationPacketConn)(nil)
	_ N.PacketReadWaitCreator                 = (*ownedDestinationPacketConn)(nil)
	_ N.PacketBatchReadWaitCreator            = (*ownedDestinationPacketConn)(nil)
	_ N.ConnectedPacketBatchReadWaitCreator   = (*ownedDestinationPacketConn)(nil)
	_ N.PacketOffloadCreator                  = (*ownedDestinationPacketConn)(nil)
	_ adapter.PacketOriginalDestinationWriter = (*ownedDestinationPacketConn)(nil)
)
