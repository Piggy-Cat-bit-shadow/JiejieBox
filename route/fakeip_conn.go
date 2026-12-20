package route

import (
	"container/list"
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
	// An idle attribution expires well after a normal request/reply exchange
	// but short enough that long-lived UDP sessions do not retain every peer
	// they ever touched. Expired entries are never guessed: the reply is
	// refused unless the safe single-target fallback applies.
	fakeIPNATReturnMappingTTL = 2 * time.Minute
)

// fakeIPNATReturnMapping is the inverse NAT entry for one ACTUAL remote
// endpoint. original is the destination the application actually addressed:
// its FakeIP placeholder, or the direct IP endpoint it chose itself.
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

	// returnAccess guards only the bounded return-attribution table. Read and
	// write data paths call the inner packet conn outside this lock.
	returnAccess            sync.Mutex
	returnMappings          map[string]*list.Element
	returnOrder             list.List
	returnCapacity          int
	returnTTL               time.Duration
	now                     func() time.Time
	hasNonOriginRequest     bool
	readOriginalDestination func() (M.Socksaddr, bool)
}

func newFakeIPNATPacketConn(conn N.NetPacketConn, origin M.Socksaddr, destination M.Socksaddr) *fakeIPNATPacketConn {
	return &fakeIPNATPacketConn{
		NetPacketConn:  conn,
		origin:         origin,
		destination:    destination,
		returnMappings: make(map[string]*list.Element),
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
		c.returnMappings = make(map[string]*list.Element)
	}
	if c.returnCapacity <= 0 {
		c.returnCapacity = fakeIPNATReturnMappingCapacity
	}
	if c.returnTTL <= 0 {
		c.returnTTL = fakeIPNATReturnMappingTTL
	}
}

func (c *fakeIPNATPacketConn) pruneReturnMappingsLocked(now time.Time) {
	for element := c.returnOrder.Back(); element != nil; {
		previous := element.Prev()
		entry := element.Value.(*fakeIPNATReturnMapping)
		if now.Before(entry.expiresAt) {
			break
		}
		c.returnOrder.Remove(element)
		delete(c.returnMappings, entry.key)
		element = previous
	}
}

func (c *fakeIPNATPacketConn) removeReturnElementLocked(element *list.Element) {
	entry := element.Value.(*fakeIPNATReturnMapping)
	if c.returnMappings[entry.key] == element {
		delete(c.returnMappings, entry.key)
	}
	c.returnOrder.Remove(element)
}

// returnMappingCount is a test/telemetry seam: the number of retained return
// attributions is always <= returnCapacity and drops to zero on Close.
func (c *fakeIPNATPacketConn) returnMappingCount() int {
	c.returnAccess.Lock()
	defer c.returnAccess.Unlock()
	return len(c.returnMappings)
}

// recordReturnMapping records how a reply from remote must be presented to the
// application. An exact endpoint may have only one original request identity:
// reusing it for another app destination would make the reply ambiguous, so
// the conflicting upload is refused instead of overwriting the first entry.
func (c *fakeIPNATPacketConn) recordReturnMapping(remote M.Socksaddr, original M.Socksaddr) error {
	if !remote.IsValid() || !original.IsValid() {
		return E.New("fakeip return attribution requires a valid remote endpoint and original destination")
	}
	now := c.timeNow()
	key := cacheKey(remote)
	c.returnAccess.Lock()
	defer c.returnAccess.Unlock()
	c.ensureReturnMapLocked()
	c.pruneReturnMappingsLocked(now)
	if existing, loaded := c.returnMappings[key]; loaded {
		entry := existing.Value.(*fakeIPNATReturnMapping)
		if entry.conflicted || entry.original != original {
			return E.New("fakeip return attribution conflict for remote endpoint ", remote,
				": already belongs to ", entry.original, ", refusing ", original)
		}
		entry.expiresAt = now.Add(c.returnTTL)
		c.returnOrder.MoveToFront(existing)
		return nil
	}
	if original != c.origin {
		c.hasNonOriginRequest = true
	}
	for len(c.returnMappings) >= c.returnCapacity {
		oldest := c.returnOrder.Back()
		if oldest == nil {
			break
		}
		c.removeReturnElementLocked(oldest)
	}
	entry := &fakeIPNATReturnMapping{
		key:       key,
		remote:    remote,
		original:  original,
		expiresAt: now.Add(c.returnTTL),
	}
	c.returnMappings[key] = c.returnOrder.PushFront(entry)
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
// conflict. The only legacy fallback is for a session with no non-origin
// request: an unsolicited reply (for example a STUN alternate source) still
// appears from the single FakeIP origin, as the pre-existing wrapper contract
// requires. Once the app has used a second identity, an unknown endpoint is
// refused rather than attributed to the wrong source.
func (c *fakeIPNATPacketConn) rewriteWriteDestination(destination M.Socksaddr) (M.Socksaddr, error) {
	now := c.timeNow()
	key := cacheKey(destination)
	c.returnAccess.Lock()
	defer c.returnAccess.Unlock()
	c.ensureReturnMapLocked()
	c.pruneReturnMappingsLocked(now)
	if element, loaded := c.returnMappings[key]; loaded {
		entry := element.Value.(*fakeIPNATReturnMapping)
		if entry.conflicted {
			return M.Socksaddr{}, E.New("fakeip return attribution is ambiguous for remote endpoint ", destination)
		}
		entry.expiresAt = now.Add(c.returnTTL)
		c.returnOrder.MoveToFront(element)
		return entry.original, nil
	}
	fallback := c.origin.Addr.IsValid() && (!c.hasNonOriginRequest ||
		(c.destination.Addr.IsValid() && destination.Addr == c.destination.Addr &&
			destination.Port == c.destination.Port))
	if fallback {
		return M.Socksaddr{Addr: c.origin.Addr, Port: destination.Port}, nil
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
	c.returnMappings = make(map[string]*list.Element)
	c.returnOrder.Init()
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
	oldDestination := c.destination
	c.destination = M.SocksaddrFrom(destinationAddress, c.destination.Port)
	if !oldDestination.IsDomain() {
		return
	}
	c.ensureReturnMapLocked()
	c.pruneReturnMappingsLocked(now)
	var elements []*list.Element
	for element := c.returnOrder.Front(); element != nil; element = element.Next() {
		elements = append(elements, element)
	}
	for _, element := range elements {
		entry := element.Value.(*fakeIPNATReturnMapping)
		if c.returnMappings[entry.key] != element {
			// An earlier re-key in this same pass removed/merged this entry.
			continue
		}
		if entry.conflicted || entry.original != c.origin || !entry.remote.IsDomain() ||
			entry.remote.Fqdn != oldDestination.Fqdn {
			continue
		}
		newRemote := M.SocksaddrFrom(destinationAddress, entry.remote.Port)
		newKey := cacheKey(newRemote)
		oldKey := entry.key
		if newKey == oldKey {
			entry.remote = newRemote
			continue
		}
		delete(c.returnMappings, oldKey)
		if existing, loaded := c.returnMappings[newKey]; loaded && existing != element {
			existingEntry := existing.Value.(*fakeIPNATReturnMapping)
			if existingEntry.original == entry.original && !existingEntry.conflicted {
				// The same identity was already recorded for the concrete
				// endpoint; merge the lifetimes and keep one entry.
				if existingEntry.expiresAt.Before(entry.expiresAt) {
					existingEntry.expiresAt = entry.expiresAt
				}
				c.returnOrder.Remove(element)
				continue
			}
			// The resolved endpoint already belongs to another identity. Keep
			// an explicit conflicted tombstone instead of guessing on replies.
			c.returnOrder.Remove(existing)
			delete(c.returnMappings, newKey)
			entry.conflicted = true
			entry.original = M.Socksaddr{}
		}
		entry.remote = newRemote
		entry.key = newKey
		c.returnMappings[newKey] = element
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
