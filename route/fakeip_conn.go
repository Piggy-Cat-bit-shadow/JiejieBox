package route

import (
	"net"
	"net/netip"
	"os"
	"sync"
	"time"

	"github.com/sagernet/sing/common/buf"
	"github.com/sagernet/sing/common/bufio"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

const (
	// fakeIPNATReturnMappingCapacity bounds the number of distinct remote
	// endpoints whose replies can be attributed in one packet session. Both
	// FakeIP-origin and direct-IP requests consume entries; the two share the
	// same bounded LRU.
	fakeIPNATReturnMappingCapacity = 512
	// An idle attribution's ACTIVE reply window expires well after a normal
	// request/reply exchange. Expiry never deletes ownership: the endpoint
	// stays owned by the original identity for the life of the session, so a
	// late reply can be refused but can never be re-attributed to a new owner.
	fakeIPNATReturnMappingTTL = 2 * time.Minute
)

// fakeIPNATReturnMapping is the permanent (session-lifetime) ownership record
// for one ACTUAL remote endpoint. original is the destination the application
// actually addressed: its FakeIP placeholder, or the direct IP endpoint it
// chose itself. expiresAt bounds only the active reply window; the ownership
// entry itself is never removed by time or capacity.
type fakeIPNATReturnMapping struct {
	key        string
	remote     M.Socksaddr
	original   M.Socksaddr
	expiresAt  time.Time
	conflicted bool
}

type fakeIPNATPacketConn struct {
	N.NetPacketConn
	origin      M.Socksaddr
	destination M.Socksaddr

	// returnAccess guards only the bounded return-attribution ownership table.
	// Read and write data paths call the inner packet conn outside this lock.
	returnAccess            sync.Mutex
	returnMappings          map[string]*fakeIPNATReturnMapping
	returnCapacity          int
	returnTTL               time.Duration
	now                     func() time.Time
	hasNonOriginRequest     bool
	closed                  bool
	readOriginalDestination func() (M.Socksaddr, bool)
}

func newFakeIPNATPacketConn(conn N.NetPacketConn, origin M.Socksaddr, destination M.Socksaddr) *fakeIPNATPacketConn {
	return &fakeIPNATPacketConn{
		NetPacketConn:  conn,
		origin:         origin,
		destination:    destination,
		returnMappings: make(map[string]*fakeIPNATReturnMapping),
		returnCapacity: fakeIPNATReturnMappingCapacity,
		returnTTL:      fakeIPNATReturnMappingTTL,
	}
}

// setReadOriginalDestinationObserver is installed only when a packet
// destination guard sits inside this FakeIP NAT. The guard tells us the
// app-facing destination it received before translating it to a concrete
// pinned address. Without a guard the wrapper itself sees that original.
func (c *fakeIPNATPacketConn) setReadOriginalDestinationObserver(observer func() (M.Socksaddr, bool)) {
	c.readOriginalDestination = observer
}

func (c *fakeIPNATPacketConn) timeNow() time.Time {
	if c.now != nil {
		return c.now()
	}
	return time.Now()
}

func (c *fakeIPNATPacketConn) ensureReturnMapLocked() {
	if c.returnMappings == nil {
		c.returnMappings = make(map[string]*fakeIPNATReturnMapping)
	}
	if c.returnCapacity <= 0 {
		c.returnCapacity = fakeIPNATReturnMappingCapacity
	}
	if c.returnTTL <= 0 {
		c.returnTTL = fakeIPNATReturnMappingTTL
	}
}

// returnMappingCount is a test/telemetry seam: the number of retained ownership
// records is always <= returnCapacity and drops to zero only on Close. TTL
// expiry and capacity exhaustion never reduce it.
func (c *fakeIPNATPacketConn) returnMappingCount() int {
	c.returnAccess.Lock()
	defer c.returnAccess.Unlock()
	return len(c.returnMappings)
}

// recordReturnMapping records how a reply from remote must be presented to the
// application. An exact endpoint may have only one original request identity
// for the entire lifetime of this packet session: reusing it for another app
// destination would make a late reply ambiguous, so the conflicting upload is
// refused instead of overwriting the first owner. Entries are never evicted or
// expired into a reusable state. A full table refuses new endpoints (the caller
// fails the upload/session) rather than dropping old ownership.
func (c *fakeIPNATPacketConn) recordReturnMapping(remote M.Socksaddr, original M.Socksaddr) error {
	if !remote.IsValid() || !original.IsValid() {
		return E.New("fakeip return attribution requires a valid remote endpoint and original destination")
	}
	now := c.timeNow()
	key := cacheKey(remote)
	c.returnAccess.Lock()
	defer c.returnAccess.Unlock()
	if c.closed {
		return E.New("fakeip return attribution is closed")
	}
	c.ensureReturnMapLocked()
	if existing, loaded := c.returnMappings[key]; loaded {
		entry := existing
		if entry.conflicted || entry.original != original {
			return E.New("fakeip return attribution conflict for remote endpoint ", remote,
				": already belongs to ", entry.original, ", refusing ", original)
		}
		// A reused non-origin shown identity is still a second identity for
		// this session. In particular a fallback reply may have reserved
		// A:<alternate-port> first and the app then uploads to that exact shown
		// identity: refreshing the existing owner must still disable the
		// strictly-single-target fallback for all future unknown endpoints.
		if original != c.origin {
			c.hasNonOriginRequest = true
		}
		// The same original identity may re-open its active reply window.
		// This never changes ownership and works even after TTL expiry.
		entry.expiresAt = now.Add(c.returnTTL)
		return nil
	}
	if original != c.origin {
		c.hasNonOriginRequest = true
	}
	if len(c.returnMappings) >= c.returnCapacity {
		return E.New("fakeip return attribution table is full for ", remote,
			": refusing a new remote endpoint rather than evicting an existing owner")
	}
	entry := &fakeIPNATReturnMapping{
		key:       key,
		remote:    remote,
		original:  original,
		expiresAt: now.Add(c.returnTTL),
	}
	c.returnMappings[key] = entry
	return nil
}

// rewriteReadDestination is the legacy single-target transform used when there
// is no packet guard inside this wrapper. It maps the session's original
// FakeIP placeholder to the configured/resolved destination. The return
// attribution is recorded separately by processReadDestination.
func (c *fakeIPNATPacketConn) rewriteReadDestination(destination M.Socksaddr) M.Socksaddr {
	if destination.Addr == c.origin.Addr {
		return M.Socksaddr{
			Addr: c.destination.Addr,
			Fqdn: c.destination.Fqdn,
			Port: destination.Port,
		}
	}
	return destination
}

// processReadDestination translates one upload and records its inverse mapping
// keyed by the ACTUAL destination endpoint. With a guard observer the guard's
// destination is already the authorised concrete endpoint, and the observer
// supplies the app-facing original destination; otherwise the wrapper's own
// read destination is both original and (after the legacy FakeIP rewrite)
// remote.
func (c *fakeIPNATPacketConn) processReadDestination(destination M.Socksaddr) (M.Socksaddr, error) {
	if c.readOriginalDestination != nil {
		original, loaded := c.readOriginalDestination()
		if !loaded || !original.IsValid() {
			return M.Socksaddr{}, E.New("fakeip return attribution missing original destination for guarded read")
		}
		if err := c.recordReturnMapping(destination, original); err != nil {
			return M.Socksaddr{}, err
		}
		return destination, nil
	}
	original := destination
	translated := c.rewriteReadDestination(destination)
	if err := c.recordReturnMapping(translated, original); err != nil {
		return M.Socksaddr{}, err
	}
	return translated, nil
}

// rewriteWriteDestination maps a reply from the actual remote endpoint back to
// the exact original request identity. It never guesses around a known
// conflict, an expired active window, or a full/closed table. The only legacy
// fallback is for a strictly single-target session that has never used any
// non-origin identity: an unsolicited reply (for example a STUN alternate
// source) still appears from the single FakeIP origin. Once the app has used a
// second identity (multi-target mode), every unknown/expired/refused endpoint
// is rejected - including the initial resolved endpoint.
func (c *fakeIPNATPacketConn) rewriteWriteDestination(destination M.Socksaddr) (M.Socksaddr, error) {
	now := c.timeNow()
	key := cacheKey(destination)
	c.returnAccess.Lock()
	defer c.returnAccess.Unlock()
	if c.closed {
		return M.Socksaddr{}, E.New("fakeip return attribution is closed")
	}
	c.ensureReturnMapLocked()
	if entry, loaded := c.returnMappings[key]; loaded {
		if entry.conflicted {
			return M.Socksaddr{}, E.New("fakeip return attribution is ambiguous for remote endpoint ", destination)
		}
		if !now.Before(entry.expiresAt) {
			return M.Socksaddr{}, E.New("fakeip return attribution active window expired for remote endpoint ", destination)
		}
		entry.expiresAt = now.Add(c.returnTTL)
		return entry.original, nil
	}
	if c.origin.Addr.IsValid() && !c.hasNonOriginRequest {
		// A legitimate single-target fallback still CREATES ownership before the
		// reply is delivered. Otherwise a later direct upload could claim the
		// same endpoint and change the attribution of a delayed reply from the
		// original FakeIP identity. Reservations obey the same hard cap: when
		// the table is full the fallback reply is refused, never delivered
		// untracked.
		if len(c.returnMappings) >= c.returnCapacity {
			return M.Socksaddr{}, E.New("fakeip return attribution table is full; refusing untracked fallback reply for ", destination)
		}
		original := M.Socksaddr{Addr: c.origin.Addr, Port: destination.Port}
		if original != c.origin {
			c.hasNonOriginRequest = true
		}
		c.returnMappings[key] = &fakeIPNATReturnMapping{
			key:       key,
			remote:    destination,
			original:  original,
			expiresAt: now.Add(c.returnTTL),
		}
		return original, nil
	}
	return M.Socksaddr{}, E.New("no fakeip return attribution for remote endpoint ", destination)
}

func (c *fakeIPNATPacketConn) ReadFrom(p []byte) (n int, addr net.Addr, err error) {
	n, addr, err = c.NetPacketConn.ReadFrom(p)
	if err != nil {
		return
	}
	translated, err := c.processReadDestination(M.SocksaddrFromNet(addr))
	if err != nil {
		return 0, nil, err
	}
	addr = translated.UDPAddr()
	return
}

func (c *fakeIPNATPacketConn) WriteTo(p []byte, addr net.Addr) (n int, err error) {
	translated, err := c.rewriteWriteDestination(M.SocksaddrFromNet(addr))
	if err != nil {
		return 0, err
	}
	return c.NetPacketConn.WriteTo(p, translated.UDPAddr())
}

func (c *fakeIPNATPacketConn) ReadPacket(buffer *buf.Buffer) (destination M.Socksaddr, err error) {
	destination, err = c.NetPacketConn.ReadPacket(buffer)
	if err != nil {
		return
	}
	translated, translateErr := c.processReadDestination(destination)
	if translateErr != nil {
		buffer.Reset()
		return M.Socksaddr{}, translateErr
	}
	return translated, nil
}

func (c *fakeIPNATPacketConn) WritePacket(buffer *buf.Buffer, destination M.Socksaddr) error {
	translated, err := c.rewriteWriteDestination(destination)
	if err != nil {
		buffer.Release()
		return err
	}
	return c.NetPacketConn.WritePacket(buffer, translated)
}

func (c *fakeIPNATPacketConn) Close() error {
	c.returnAccess.Lock()
	if c.closed {
		c.returnAccess.Unlock()
		return nil
	}
	c.closed = true
	c.returnMappings = make(map[string]*fakeIPNATReturnMapping)
	c.returnAccess.Unlock()
	return c.NetPacketConn.Close()
}

func (c *fakeIPNATPacketConn) CreateReadWaiter() (N.PacketReadWaiter, bool) {
	waiter, created := bufio.CreatePacketReadWaiter(c.NetPacketConn)
	if !created {
		return nil, false
	}
	return &waitFakeIPNATPacketConn{c, waiter}, true
}

func (c *fakeIPNATPacketConn) CreatePacketBatchReadWaiter() (N.PacketBatchReadWaiter, bool) {
	waiter, created := bufio.CreatePacketBatchReadWaiter(c.NetPacketConn)
	if !created {
		return nil, false
	}
	return &batchWaitFakeIPNATPacketConn{c, waiter}, true
}

func (c *fakeIPNATPacketConn) CreateConnectedPacketBatchReadWaiter() (N.ConnectedPacketBatchReadWaiter, bool) {
	waiter, created := bufio.CreateConnectedPacketBatchReadWaiter(c.NetPacketConn)
	if !created {
		return nil, false
	}
	return &connectedBatchWaitFakeIPNATPacketConn{c, waiter}, true
}

func (c *fakeIPNATPacketConn) CreatePacketBatchWriter() (N.PacketBatchWriter, bool) {
	writer, created := bufio.CreatePacketBatchWriter(c.NetPacketConn)
	if !created {
		return nil, false
	}
	return &fakeIPNATPacketBatchWriter{c, writer}, true
}

func (c *fakeIPNATPacketConn) CreateConnectedPacketBatchWriter() (N.ConnectedPacketBatchWriter, bool) {
	return bufio.CreateConnectedPacketBatchWriter(c.NetPacketConn)
}

// UpdateDestination is the non-guard path's resolved-address update. Move the
// origin's still-domain inverse entries to the newly resolved endpoint, so a
// later direct request to that exact endpoint is seen as a conflict rather
// than as a separate, non-overlapping key.
func (c *fakeIPNATPacketConn) UpdateDestination(destinationAddress netip.Addr) {
	now := c.timeNow()
	c.returnAccess.Lock()
	defer c.returnAccess.Unlock()
	if c.closed {
		return
	}
	oldDestination := c.destination
	c.destination = M.SocksaddrFrom(destinationAddress, c.destination.Port)
	if !oldDestination.IsDomain() {
		return
	}
	c.ensureReturnMapLocked()
	entries := make([]*fakeIPNATReturnMapping, 0, len(c.returnMappings))
	for _, entry := range c.returnMappings {
		entries = append(entries, entry)
	}
	for _, entry := range entries {
		if entry.conflicted || entry.original != c.origin || !entry.remote.IsDomain() ||
			entry.remote.Fqdn != oldDestination.Fqdn {
			continue
		}
		newRemote := M.SocksaddrFrom(destinationAddress, entry.remote.Port)
		newKey := cacheKey(newRemote)
		if newKey == entry.key {
			entry.remote = newRemote
			continue
		}
		// Keep the old domain-key ownership entry: it may still be the reply
		// source identity and must never become reclaimable by another request.
		// Ownership of the newly resolved concrete endpoint is added alongside
		// it (not moved), bounded by the same 512-entry cap.
		if existing, loaded := c.returnMappings[newKey]; loaded {
			if existing.original == entry.original && !existing.conflicted {
				if existing.expiresAt.Before(entry.expiresAt) {
					existing.expiresAt = entry.expiresAt
				}
			}
			continue
		}
		if len(c.returnMappings) >= c.returnCapacity {
			// No capacity to reserve the new endpoint. The old domain-key
			// ownership stays; new endpoints are refused by record/fallback
			// while the table remains full.
			continue
		}
		expiresAt := entry.expiresAt
		if !now.Before(expiresAt) {
			expiresAt = now.Add(c.returnTTL)
		}
		c.returnMappings[newKey] = &fakeIPNATReturnMapping{
			key:       newKey,
			remote:    newRemote,
			original:  entry.original,
			expiresAt: expiresAt,
		}
	}
}

func (c *fakeIPNATPacketConn) RemoteAddr() net.Addr {
	return c.destination.UDPAddr()
}

func (c *fakeIPNATPacketConn) Upstream() any {
	return c.NetPacketConn
}

type waitFakeIPNATPacketConn struct {
	*fakeIPNATPacketConn
	readWaiter N.PacketReadWaiter
}

func (c *waitFakeIPNATPacketConn) InitializeReadWaiter(options N.ReadWaitOptions) (needCopy bool) {
	return c.readWaiter.InitializeReadWaiter(options)
}

func (c *waitFakeIPNATPacketConn) WaitReadPacket() (buffer *buf.Buffer, destination M.Socksaddr, err error) {
	buffer, destination, err = c.readWaiter.WaitReadPacket()
	if err != nil {
		return
	}
	translated, translateErr := c.processReadDestination(destination)
	if translateErr != nil {
		buffer.Release()
		return nil, M.Socksaddr{}, translateErr
	}
	return buffer, translated, nil
}

type batchWaitFakeIPNATPacketConn struct {
	*fakeIPNATPacketConn
	readWaiter N.PacketBatchReadWaiter
}

func (c *batchWaitFakeIPNATPacketConn) InitializeReadWaiter(options N.ReadWaitOptions) (needCopy bool) {
	return c.readWaiter.InitializeReadWaiter(options)
}

func (c *batchWaitFakeIPNATPacketConn) WaitReadPackets() (buffers []*buf.Buffer, destinations []M.Socksaddr, err error) {
	buffers, destinations, err = c.readWaiter.WaitReadPackets()
	if err != nil {
		return
	}
	for index, destination := range destinations {
		translated, translateErr := c.processReadDestination(destination)
		if translateErr != nil {
			buf.ReleaseMulti(buffers)
			return nil, nil, translateErr
		}
		destinations[index] = translated
	}
	return
}

type connectedBatchWaitFakeIPNATPacketConn struct {
	*fakeIPNATPacketConn
	readWaiter N.ConnectedPacketBatchReadWaiter
}

func (c *connectedBatchWaitFakeIPNATPacketConn) InitializeReadWaiter(options N.ReadWaitOptions) (needCopy bool) {
	return c.readWaiter.InitializeReadWaiter(options)
}

func (c *connectedBatchWaitFakeIPNATPacketConn) WaitReadConnectedPackets() (buffers []*buf.Buffer, destination M.Socksaddr, err error) {
	buffers, destination, err = c.readWaiter.WaitReadConnectedPackets()
	if err != nil {
		return
	}
	translated, translateErr := c.processReadDestination(destination)
	if translateErr != nil {
		buf.ReleaseMulti(buffers)
		return nil, M.Socksaddr{}, translateErr
	}
	return buffers, translated, nil
}

type fakeIPNATPacketBatchWriter struct {
	*fakeIPNATPacketConn
	writer N.PacketBatchWriter
}

func (w *fakeIPNATPacketBatchWriter) WritePacketBatch(buffers []*buf.Buffer, destinations []M.Socksaddr) error {
	if len(buffers) == 0 || len(buffers) != len(destinations) {
		buf.ReleaseMulti(buffers)
		return os.ErrInvalid
	}
	for index, destination := range destinations {
		translated, err := w.rewriteWriteDestination(destination)
		if err != nil {
			buf.ReleaseMulti(buffers)
			return err
		}
		destinations[index] = translated
	}
	return w.writer.WritePacketBatch(buffers, destinations)
}

var (
	_ bufio.NATPacketConn                   = (*fakeIPNATPacketConn)(nil)
	_ N.PacketReadWaitCreator               = (*fakeIPNATPacketConn)(nil)
	_ N.PacketBatchReadWaitCreator          = (*fakeIPNATPacketConn)(nil)
	_ N.ConnectedPacketBatchReadWaitCreator = (*fakeIPNATPacketConn)(nil)
	_ N.PacketBatchWriteCreator             = (*fakeIPNATPacketConn)(nil)
	_ N.ConnectedPacketBatchWriteCreator    = (*fakeIPNATPacketConn)(nil)
)
