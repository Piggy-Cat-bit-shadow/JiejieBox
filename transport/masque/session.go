package masque

import (
	std_bufio "bufio"
	"context"
	"errors"
	"io"
	"net/netip"
	"sync"
	"time"

	"github.com/sagernet/sing-box/common/uploadbudget"
	transportHTTP "github.com/sagernet/sing-box/transport/http"
	"github.com/sagernet/sing/common/buf"
	E "github.com/sagernet/sing/common/exceptions"
)

const (
	upgradeToken       = "connect-ip"
	DefaultMTU         = 1280
	QUICPacketOverhead = 51
	minimumLinkMTU     = 1280
	// maxAddressRequestIDs bounds the RFC 9484 section 4.7.2 no-reuse set a
	// single session retains. IDs are unique for the lifetime of the request
	// stream; the bound turns an otherwise unbounded authenticated-peer map into
	// a deliberate local protocol limit.
	maxAddressRequestIDs = 1 << 16

	// masqueContextIDMaxLength is the largest MASQUE Context ID this client can frame.
	//
	// The client uses Context ID 0, which is a 1-byte varint. The constant is stated separately
	// from the value in use so the headroom budget below reads as a protocol sum rather than as an
	// assumption, and so a future second context ID has an obvious place to be accounted for.
	masqueContextIDMaxLength = 1
	// http3QuarterStreamIDMaxLength is the largest HTTP/3 quarter stream ID varint.
	//
	// RFC 9000 varints reach 8 bytes, and HTTP/3 divides the stream ID by four, so a long-lived
	// connection WILL eventually use a multi-byte value. Sizing the headroom for the common case
	// would make the zero-copy path silently stop working -- falling back to a full copy per
	// packet -- once a connection had served enough requests, which is the worst kind of
	// regression: invisible, and only on long-lived connections.
	http3QuarterStreamIDMaxLength = 8

	// ownedDatagramHeadroom is what the zero-copy HTTP/3 DATAGRAM path must be able to prepend
	// without reallocating: the MASQUE Context ID, then the HTTP/3 quarter stream ID.
	//
	// It is the requirement the pooled buffers must satisfy for the fast path to be taken. A buffer
	// with less headroom is not an error -- the HTTP/3 layer falls back to copying -- but it costs
	// a packet-sized allocation and copy, so it is a performance cliff rather than a failure.
	ownedDatagramHeadroom = masqueContextIDMaxLength + http3QuarterStreamIDMaxLength

	// capsuleHeadroom is what the CAPSULE fallback must be able to prepend: the capsule type, the
	// payload-length varint, and the MASQUE Context ID.
	capsuleHeadroom = transportHTTP.CapsuleHeadroom

	// PacketHeadroom is the front headroom the tunnel requires of every packet buffer.
	//
	// It is the MAXIMUM of the paths a packet can take, so that a buffer satisfying it never
	// reallocates on either. The two paths are not alternatives chosen per packet -- a session can
	// fall back from datagrams to capsules at any time -- so both requirements have to hold
	// simultaneously.
	PacketHeadroom = max(capsuleHeadroom, ownedDatagramHeadroom)
	// maxPacketSize bounds one MASQUE inner IP packet.
	//
	// IPv4 Total Length counts the whole packet, so the largest ordinary IPv4 packet is
	// 65535. IPv6 Payload Length excludes the 40-byte base header (RFC 8200 section 3),
	// so the largest ordinary IPv6 packet is 40 + 65535. Jumbograms are not supported.
	maxPacketSize = 40 + 65535
)

type sessionHandler interface {
	handleAddressAssign(addresses []AssignedAddress) error
	handleAddressRequest(addresses []AssignedAddress) error
	handleRouteAdvertisement(routes []AddressRange) error
	// handleDNSAssign receives a validated DNS configuration. Each capsule SUPERSEDES
	// the previous one rather than appending, per draft-ietf-masque-connect-ip-dns-06
	// §3.4; the handler is responsible for replacing its state accordingly.
	handleDNSAssign(configurations []DNSConfiguration) error
	// handlePREF64 receives NAT64 prefixes, or none when the capsule is empty. An
	// empty capsule INVALIDATES previously received prefixes (§4.2), so an empty slice
	// is a meaningful instruction and not a no-op.
	handlePREF64(prefixes []netip.Prefix) error
	handlePacket(buffer *buf.Buffer)
	handlePacketTooBig(buffer *buf.Buffer, mtu int)
}

type session struct {
	ctx       context.Context
	cancel    context.CancelCauseFunc
	stream    io.ReadWriteCloser
	datagrams transportHTTP.DatagramStream
	// ownedDatagrams is the ownership-transferring send capability, or nil when this stream cannot
	// take ownership. Decided ONCE here rather than per packet: a stream's capability cannot change
	// while the connection lives, and the packet path may not pay for a type assertion.
	ownedDatagrams transportHTTP.OwnedDatagramSender
	// batchOwnedDatagrams is the BATCHED ownership-transferring send capability, or nil when this
	// stream cannot take ownership in batches. Also resolved once, for the same reason.
	//
	// It is kept alongside ownedDatagrams rather than replacing it: batch is an additional
	// capability, and a stream may well offer one without the other. When only batch is available
	// the single-packet path keeps using ownedDatagrams, and when only ownedDatagrams is available
	// the loop below is exactly what it was before batching existed.
	batchOwnedDatagrams transportHTTP.BatchOwnedDatagramSender
	// omitCapsuleContextID makes this session omit the MASQUE Context ID 0 before the IP packet
	// in DATAGRAM capsules, for peers that frame raw IP packets there. Native HTTP/3 datagrams
	// still carry the Context ID, because the HTTP Datagram layer requires it.
	omitCapsuleContextID bool
	reader               *std_bufio.Reader
	handler              sessionHandler
	packetHeadroom       func() int
	// datagramInnerCeiling is the largest inner IP packet this session's native HTTP/3
	// DATAGRAM path may carry, accounted from the ACTUAL starting outer QUIC packet size
	// (short header, worst-case connection ID, packet number, AEAD tag, DATAGRAM frame
	// type, longest quarter-stream-ID and the MASQUE Context ID). Zero means the stream
	// made no statement and the previous quic-go-error-only path is kept.
	datagramInnerCeiling int
	writeAccess          sync.Mutex
	cancelCloseOnce      sync.Once
	cancelCloseStop      func() bool
	// uploadBudget is the Box-scoped DATAGRAM upload budget, resolved from the construction
	// context ONCE per session (nil when the Box has none). It bounds the aggregate payload this
	// session's send path is holding while it waits behind the QUIC DATAGRAM queue; see
	// common/uploadbudget and writePackets.
	uploadBudget *uploadbudget.Budget
	// addressRequestIDs records every ADDRESS_REQUEST identifier received from
	// this peer. RFC 9484 section 4.7.2 says each request carries a different
	// identifier and IDs MUST NOT be reused; a duplicate is malformed control
	// input, not an idempotent retry. Only loopCapsule touches this map.
	addressRequestIDs map[uint64]struct{}
}

func newSession(ctx context.Context, stream io.ReadWriteCloser, handler sessionHandler, packetHeadroom func() int) *session {
	sessionCtx, cancel := context.WithCancelCause(ctx)
	// The datagram view is taken only when the peer actually negotiated HTTP Datagrams,
	// so the session records the capability instead of re-deriving it from a type
	// assertion that cannot express it. A stream that does not report it is treated as
	// incapable, which is the safe default: the capsule path always works.
	var datagrams transportHTTP.DatagramStream
	var ownedDatagrams transportHTTP.OwnedDatagramSender
	var batchOwnedDatagrams transportHTTP.BatchOwnedDatagramSender
	datagramInnerCeiling := 0
	if capable, isDatagramStream := stream.(transportHTTP.DatagramStream); isDatagramStream && capable.DatagramsEnabled() {
		datagrams = capable
		// Resolved once, alongside the capability that makes it meaningful. A stream that cannot
		// take ownership simply leaves this nil and the copying path is used unchanged.
		ownedDatagrams = transportHTTP.AsOwnedDatagramSender(capable)
		batchOwnedDatagrams = transportHTTP.AsBatchOwnedDatagramSender(capable)
		// The HTTP/3 stream can state the payload budget it accounted for the ACTIVE outer
		// packet size. It is in DatagramTooLargeError.MaxPayloadSize units (Context ID +
		// inner packet); this session owns the 1-byte Context ID, so subtract it once.
		if reporter, isReporter := stream.(interface{ DatagramMaxPayloadSize() int }); isReporter {
			if budget := reporter.DatagramMaxPayloadSize(); budget > masqueContextIDMaxLength {
				datagramInnerCeiling = budget - masqueContextIDMaxLength
			}
		}
	}
	current := &session{
		ctx:                  sessionCtx,
		cancel:               cancel,
		stream:               stream,
		datagrams:            datagrams,
		ownedDatagrams:       ownedDatagrams,
		batchOwnedDatagrams:  batchOwnedDatagrams,
		reader:               std_bufio.NewReader(stream),
		handler:              handler,
		packetHeadroom:       packetHeadroom,
		datagramInnerCeiling: datagramInnerCeiling,
		uploadBudget:         uploadbudget.FromContext(ctx),
	}
	return current
}

func (s *session) run() error {
	s.armCancelClose()
	defer s.stopCancelClose()
	var loops sync.WaitGroup
	if s.datagrams != nil {
		loops.Go(s.loopDatagram)
	}
	err := s.loopCapsule()
	s.cancel(err)
	// Serialized for the same reason as the cancellation close path. loopCapsule has returned,
	// so this close cannot wait behind a write that the capsule loop itself would have to finish.
	s.writeAccess.Lock()
	_ = s.stream.Close()
	s.writeAccess.Unlock()
	loops.Wait()
	return context.Cause(s.ctx)
}

// armCancelClose installs the one cancellation-driven stream close. connect calls it before the
// initial ADDRESS_REQUEST/route writes, and run calls it again as an idempotent fallback for
// sessions constructed directly by tests; changing the stream under a blocked initial write is
// therefore already possible when the setup deadline cancels the session.
func (s *session) armCancelClose() {
	s.cancelCloseOnce.Do(func() {
		s.cancelCloseStop = context.AfterFunc(s.ctx, func() {
			// The context can be cancelled from any goroutine - a datagram error, the server closing -
			// while the capsule loop is inside a capsule write. The HTTP/3 stream keeps its partial
			// DATA-frame state unguarded, so Close must not run concurrently with Write: abort the
			// in-flight write first (its deadline makes it return), then take the same lock the write
			// paths use and close.
			//
			// Measured by verify.yml's masque race leg: Close reading bytesUnwrittenInFrame while a
			// capsule Write was updating it in continueDataFrame.
			s.abortStreamWrite()
			s.writeAccess.Lock()
			defer s.writeAccess.Unlock()
			_ = s.stream.Close()
		})
	})
}

func (s *session) stopCancelClose() {
	if s.cancelCloseStop != nil {
		s.cancelCloseStop()
	}
}

// abortStreamWrite makes an in-flight stream write return instead of waiting for the peer.
//
// The close path must not run concurrently with a write (see run), but it also must not wait behind
// one that cannot finish: a peer that stops reading would otherwise keep the write - and the close
// queued behind it - alive until the connection dies. Setting the write deadline to now makes the
// write return with an error, so the lock is released and the close can proceed.
func (s *session) abortStreamWrite() {
	deadlineSetter, isSetter := s.stream.(interface {
		SetWriteDeadline(time.Time) error
	})
	if isSetter {
		_ = deadlineSetter.SetWriteDeadline(time.Now())
	}
}

// loopDatagram delivers received HTTP Datagrams to the handler.
//
// # It does not run alone
//
// run() starts this loop in its own goroutine and then occupies the calling goroutine with
// loopCapsule, so a peer sending datagrams AND capsule-carried packets drives handlePacket from two
// goroutines at once.
//
// That is worth stating because it forbids an optimisation that otherwise looks free: reusing one
// []*buf.Buffer per session for the ClientHandler hand-off would save an allocation per received
// packet, and this loop taken alone is single-goroutine and would tolerate it. The capsule loop is
// the second caller, so a shared slice would be a data race. (A race of that shape is caught by
// `go test -race`, so the guard is the existing CI rather than a bespoke test.)
func (s *session) loopDatagram() {
	for {
		datagram, err := s.datagrams.ReceiveDatagram(s.ctx)
		if err != nil {
			s.cancel(err)
			return
		}
		contextID, contextLength, valid := transportHTTP.DecodeVarint(datagram)
		if !valid || contextID != 0 || len(datagram) == contextLength {
			continue
		}
		s.handleIngressDatagram(datagram[contextLength:])
	}
}

// handleIngressDatagram delivers one received HTTP/3 datagram payload to the
// handler.
//
// # Ownership, stated explicitly
//
// The buffer WRAPS the slice quic-go returned; it does not copy it. That is only
// valid because of a property of the pinned quic-go (v0.61.0-sing-box-mod.7) that
// was verified in the source rather than assumed:
//
//	datagram_queue.go HandleDatagramFrame:
//	    data := make([]byte, len(f.Data))
//	    copy(data, f.Data)
//	    h.rcvQueue = append(h.rcvQueue, data)
//	datagram_queue.go Receive:
//	    data := h.rcvQueue[0]
//	    h.rcvQueue = h.rcvQueue[1:]
//	    return data
//
// So the returned slice is an INDEPENDENT per-datagram allocation, the receive
// queue drops its own reference before handing it back, and the backing array is
// never reused by the transport. Nothing else holds a reference to it once
// ReceiveDatagram returns.
//
// # Who owns what
//
//	creator    quic-go allocates the slice (make+copy in HandleDatagramFrame)
//	holder     this session, from the return of ReceiveDatagram onward
//	released   whoever consumes the buffer calls Release()
//	invalid    never by quic-go; the array is not recycled while it is alive
//	async use  permitted, because the allocation outlives the transport's
//	           reference to it - which is exactly what the TUN hand-off does
//
// # Why buf.As and not buf.NewSize
//
// buf.As is UNMANAGED: Release() does not return the slice to sing's pool. The
// backing array belongs to quic-go and is reclaimed by the GC. Wrapping it in a
// MANAGED buffer would hand quic-go's memory to the pool, where a later buf.Get
// in an unrelated code path could hand the same bytes out again - a
// memory-corruption class of bug.
//
// The cost is that this packet does not enter the pooled-buffer fast path, so a
// managed buffer still has to be acquired on the TUN side when the packet is
// written out. That is the deliberate trade: one pooled acquisition there
// instead of a pooled acquisition PLUS a full-packet memcpy here.
//
// # What this replaced, and why
//
//	buffer := buf.NewSize(headroom + len(datagram) - contextLength)
//	buffer.Resize(headroom, 0)
//	common.Must1(buffer.Write(datagram[contextLength:]))
//
// which acquired a pooled buffer and memcpy'd the entire packet into it, on top
// of the copy quic-go had already performed. The headroom the pooled path
// reserved is not needed here: this buffer carries only the payload, and the
// consumer that prepends a header (the packet writer) is the one that needs
// headroom, which it obtains on its own path.
//
// # Empty payloads
//
// A zero-length payload is preserved rather than skipped. An empty datagram and
// no datagram are different outcomes, and buf.As of an empty slice is a legal
// zero-length buffer. The length check in loopDatagram already rejects the case
// where the varint consumed the whole datagram, which is a malformed frame
// rather than an empty packet.
func (s *session) handleIngressDatagram(payload []byte) {
	s.handler.handlePacket(buf.As(payload))
}

func (s *session) loopCapsule() error {
	for {
		if cause := context.Cause(s.ctx); cause != nil {
			return cause
		}
		capsuleType, _, err := transportHTTP.ReadVarint(s.reader)
		if err != nil {
			return err
		}
		length, _, err := transportHTTP.ReadVarint(s.reader)
		if err != nil {
			return err
		}
		if length > transportHTTP.MaxCapsuleLength {
			return E.New("capsule too large: ", length)
		}
		switch capsuleType {
		case transportHTTP.CapsuleTypeDatagram:
			err = s.readDatagramCapsule(int(length))
		case capsuleTypeAddressAssign, capsuleTypeAddressRequest, capsuleTypeRouteAdvertisement,
			capsuleTypeDNSAssign, capsuleTypePREF64:
			err = s.readControlCapsule(capsuleType, int(length))
		default:
			// Unknown capsules are ignored, as RFC 9297 requires, so a peer
			// implementing a later extension cannot break this session. The two new
			// types are matched explicitly above precisely so that recognising them is
			// a deliberate act rather than a side effect.
			_, err = s.reader.Discard(int(length))
		}
		if err != nil {
			return err
		}
	}
}

func (s *session) readDatagramCapsule(length int) error {
	if !s.omitCapsuleContextID {
		contextID, contextLength, err := transportHTTP.ReadVarint(s.reader)
		if err != nil {
			return err
		}
		if contextLength > length {
			return E.New("malformed datagram capsule")
		}
		length -= contextLength
		if contextID != 0 {
			_, err = s.reader.Discard(length)
			return err
		}
	}
	if length == 0 || length > maxPacketSize {
		_, err := s.reader.Discard(length)
		return err
	}
	headroom := s.packetHeadroom()
	buffer := buf.NewSize(headroom + length)
	buffer.Resize(headroom, 0)
	_, err := buffer.ReadFullFrom(s.reader, length)
	if err != nil {
		buffer.Release()
		return err
	}
	s.handler.handlePacket(buffer)
	return nil
}

func (s *session) readControlCapsule(capsuleType uint64, length int) error {
	payload := make([]byte, length)
	_, err := io.ReadFull(s.reader, payload)
	if err != nil {
		return err
	}
	switch capsuleType {
	case capsuleTypeAddressAssign:
		addresses, parseErr := parseAddresses(payload)
		if parseErr != nil {
			return E.Cause(parseErr, "parse ADDRESS_ASSIGN capsule")
		}
		return s.handler.handleAddressAssign(addresses)
	case capsuleTypeDNSAssign:
		configurations, parseErr := parseDNSAssign(payload)
		if parseErr != nil {
			return E.Cause(parseErr, "parse DNS_ASSIGN capsule")
		}
		return s.handler.handleDNSAssign(configurations)
	case capsuleTypePREF64:
		prefixes, parseErr := parsePREF64(payload)
		if parseErr != nil {
			return E.Cause(parseErr, "parse PREF64 capsule")
		}
		return s.handler.handlePREF64(prefixes)
	case capsuleTypeAddressRequest:
		addresses, parseErr := parseAddresses(payload)
		if parseErr != nil {
			return E.Cause(parseErr, "parse ADDRESS_REQUEST capsule")
		}
		if len(addresses) == 0 {
			return E.New("empty ADDRESS_REQUEST capsule")
		}
		pending := make(map[uint64]struct{}, len(addresses))
		for _, address := range addresses {
			if address.RequestID == 0 {
				return E.New("ADDRESS_REQUEST capsule with zero request ID")
			}
			if _, seen := s.addressRequestIDs[address.RequestID]; seen {
				return E.New("ADDRESS_REQUEST capsule reused request ID ", address.RequestID)
			}
			if _, duplicate := pending[address.RequestID]; duplicate {
				return E.New("ADDRESS_REQUEST capsule reused request ID ", address.RequestID)
			}
			pending[address.RequestID] = struct{}{}
		}
		if len(s.addressRequestIDs)+len(pending) > maxAddressRequestIDs {
			return E.New("too many distinct ADDRESS_REQUEST IDs in one session (maximum ",
				maxAddressRequestIDs, ")")
		}
		if s.addressRequestIDs == nil {
			s.addressRequestIDs = make(map[uint64]struct{}, len(pending))
		}
		for requestID := range pending {
			s.addressRequestIDs[requestID] = struct{}{}
		}
		return s.handler.handleAddressRequest(addresses)
	default:
		routes, parseErr := parseRoutes(payload)
		if parseErr != nil {
			return E.Cause(parseErr, "parse ROUTE_ADVERTISEMENT capsule")
		}
		return s.handler.handleRouteAdvertisement(routes)
	}
}

func (s *session) writeCapsule(capsule *buf.Buffer) error {
	defer capsule.Release()
	s.writeAccess.Lock()
	defer s.writeAccess.Unlock()
	_, err := s.stream.Write(capsule.Bytes())
	return err
}

// datagram error classification, and why it is not a switch over errors.As.
//
// A packet path may not allocate per packet. The obvious classifier --
//
//	var tooLarge *transportHTTP.DatagramTooLargeError
//	switch {
//	case err == nil:
//	case errors.As(err, &tooLarge):
//	case errors.Is(err, transportHTTP.ErrDatagramUnsupported):
//	}
//
// breaks that rule in a way that is invisible in review: errors.As takes the ADDRESS of its target,
// so the compiler must assume the pointer outlives the call and moves `tooLarge` to the heap on
// every iteration -- including the iterations where err is nil and the call never runs. Escape
// analysis confirms it ("moved to heap: tooLarge"), and a memory profile of the packet path showed
// it as the single remaining per-packet allocation.
//
// The classification below keeps errors.As, but only reached AFTER a nil check and a direct type
// assertion have both failed. Those two answer the cases that actually occur, and neither takes an
// address, so the success path allocates nothing. errors.As stays in the chain for the case the
// direct assertion cannot see -- a WRAPPED *DatagramTooLargeError -- so a future wrapper cannot
// silently change how an error is handled.
type datagramErrorKind uint8

const (
	datagramErrorOther datagramErrorKind = iota
	datagramErrorTooLarge
	datagramErrorUnsupported
)

// classifyDatagramError reports how a failed SendDatagram should be handled, and the transport's
// maximum payload size when the failure was a size failure.
//
// The returned kind is only meaningful for a non-nil error; callers check err == nil first, which
// is what keeps this off the success path entirely.
//
// # Why the nil check delegates instead of falling through
//
// The direct assertion and the errors.As fallback are deliberately NOT in this function's body.
// Go hoists the heap allocation for an errors.As target to FUNCTION ENTRY, so a function that
// merely CONTAINS an errors.As allocates once per call even when the call is never reached. The
// nil return therefore has to leave this function entirely, which is why the two remaining cases
// live in classifyWrappedDatagramError.
func classifyDatagramError(err error) (datagramErrorKind, int) {
	if err == nil {
		return datagramErrorOther, 0
	}
	if tooLarge, isTooLarge := err.(*transportHTTP.DatagramTooLargeError); isTooLarge {
		return datagramErrorTooLarge, tooLarge.MaxPayloadSize
	}
	// Reached only for an error that is not directly a *DatagramTooLargeError, i.e. never on the
	// success path this classifier exists to keep clean.
	return classifyWrappedDatagramError(err)
}

// classifyWrappedDatagramError handles the errors that need unwrapping.
//
// It is a separate function so that the allocation its errors.As forces is paid only by callers
// that actually have an error to classify.
func classifyWrappedDatagramError(err error) (datagramErrorKind, int) {
	var tooLarge *transportHTTP.DatagramTooLargeError
	if errors.As(err, &tooLarge) {
		return datagramErrorTooLarge, tooLarge.MaxPayloadSize
	}
	if errors.Is(err, transportHTTP.ErrDatagramUnsupported) {
		return datagramErrorUnsupported, 0
	}
	return datagramErrorOther, 0
}

// datagramMTUFailure records a DATAGRAM ceiling that cannot carry the minimum CONNECT-IP link
// MTU. It is a typed condition, not a formatted string, so the carrier owner can tell a data-plane
// geometry failure apart from an ordinary session error and stop selecting the same
// geometry-incapable HTTP/3 path on every reconnect.
type datagramMTUFailure struct {
	// maxPayloadSize is the transport's HTTP datagram payload budget, including the Context ID
	// and any transport framing the HTTP layer subtracted before reporting it.
	maxPayloadSize int
	// maxInnerMTU is the largest inner IP packet the connection can currently carry after the
	// 1-byte MASQUE Context ID. It is below minimumLinkMTU when this error is returned.
	maxInnerMTU int
}

func (e *datagramMTUFailure) Error() string {
	return E.New("QUIC connection is unable to carry ", minimumLinkMTU, " bytes packets").Error()
}

// writePackets sends a batch of inner IP packets over the established session.
//
// # Two send paths, one ownership rule
//
// When the datagram stream can take ownership of a buffer, packets are handed over WITHOUT the two
// payload copies quic-go's copying API performs. When it cannot, the copying path is used and this
// side releases the buffer itself.
//
// The rule that keeps both correct is that a buffer is released EXACTLY ONCE, by whoever owns it:
//
//	owned, nil error       -> the transport owns it. This function must NOT release it.
//	owned, non-nil error   -> still ours. The HTTP/3 layer rolled back its prefix, so the buffer
//	                          reads as ContextID + packet again and can be retried or turned into
//	                          a PTB.
//	not owned, nil error   -> we still own it (the copy was sent), so release it here.
//	not owned, non-nil err -> we own it, and it was never sent.
//
// Getting the first case wrong would be a double release of a pooled buffer, which corrupts
// unrelated traffic later rather than failing here.
//
// # The batch fast path
//
// A CONNECT-IP sender does not produce packets one at a time. sing-tun's dispatch stage collects a
// whole read burst and hands it over in a single call, so this function routinely receives several
// buffers at once -- measured at a mean of ~4 and reaching the tens on a loaded link.
//
// Sending those individually repeats, once per packet, the transport's send-queue lock and its send
// scheduling signal. One signal already makes the connection drain the whole queue, so the
// repetitions bought nothing. The batch path below charges both once for the group.
//
// # Why the batch is attempted FIRST and falls back to the loop
//
// The batch is all-or-nothing PER CHUNK, so any refusal -- an oversized packet, a peer that does
// not accept datagrams, a stream that has failed -- rejects the whole chunk and leaves every
// buffer of that chunk with this function, exactly as if the chunk had never been attempted. That
// makes the fallback safe by construction: the loop below runs on the refused remainder and
// performs the same per-packet classification it always did, so the too-large and unsupported
// handling is not duplicated or re-derived here.
//
// A burst can be larger than the transport's queue (a TUN read burst is up to 64 packets, and the
// owned DATAGRAM queue accepts 32 per call), so the batch is submitted in chunks. Without that,
// every burst above 32 fell back to the per-packet loop as a whole, which is the exact fixed cost
// the batch path exists to remove.
//
// A batch of one is NOT sent through this path: the transport charges the same fixed cost for a
// single-element batch as for a plain send, and the measurement showed a small regression at
// batch=1. Single packets therefore take the original loop, unchanged.
func (s *session) writePackets(buffers []*buf.Buffer) error {
	// The Box's DATAGRAM upload budget, when one is installed.
	//
	// # What this charge covers, and what it does not
	//
	// It covers the payload this call is holding BETWEEN the TUN device and acceptance by the QUIC
	// DATAGRAM queue. That is the part with no aggregate bound: the per-device TUN queue bounds the
	// bytes before the stack dequeues them, and quic-go's own queue bounds what it has accepted,
	// but a slow path leaves one goroutine per stream in the gap with a whole read burst. Charging
	// here makes the SUM across every stream and endpoint bounded; it is not a claim about bytes
	// inside quic-go, which this layer cannot observe.
	//
	// The charge is taken before any buffer is prepended or handed over, so the error path can
	// release the whole slice: no ownership has moved yet.
	if s.uploadBudget != nil {
		charge := 0
		for _, buffer := range buffers {
			charge += buffer.Len()
		}
		if charge > 0 {
			// The lease records what was actually charged, so the deferred release returns exactly
			// that even when the request was clamped to the budget's capacity.
			lease, err := s.uploadBudget.Acquire(s.ctx, charge)
			if err != nil {
				buf.ReleaseMulti(buffers)
				return err
			}
			defer lease.Release()
		}
	}
	// Native HTTP/3 datagrams have a hard outer packet budget that quic-go's own size check
	// overestimates: it omits the packet number and the DATAGRAM frame type, so a payload it
	// accepts can still fail to fit and be dropped silently (seen with a 20-byte server
	// connection ID at both the default 1331-byte and the 1452-byte outer packet). Refuse such
	// a packet against the session's accounted ceiling before any send path can swallow it.
	if s.datagramInnerCeiling > 0 {
		if s.datagramInnerCeiling < minimumLinkMTU {
			// The same typed condition the quic-go error path returns below the minimum link
			// MTU: the carrier owner can stop selecting this geometry-incapable HTTP/3 path.
			for _, buffer := range buffers {
				if buffer.Len() > s.datagramInnerCeiling {
					buf.ReleaseMulti(buffers)
					return &datagramMTUFailure{maxPayloadSize: s.datagramInnerCeiling + 1, maxInnerMTU: s.datagramInnerCeiling}
				}
			}
		} else {
			kept := buffers[:0]
			for _, buffer := range buffers {
				if buffer.Len() > s.datagramInnerCeiling {
					s.handler.handlePacketTooBig(buffer, s.datagramInnerCeiling)
					continue
				}
				kept = append(kept, buffer)
			}
			buffers = kept
		}
	}
	// len>1 only: see the batch=1 note above.
	if s.batchOwnedDatagrams != nil && len(buffers) > 1 {
		consumed := s.writeBatchOwned(buffers)
		if consumed == len(buffers) {
			return nil
		}
		if consumed > 0 {
			// The prefix is owned by the transport now. Only the remainder may reach the
			// per-packet loop: replaying the whole slice would send the accepted packets twice
			// and release buffers the transport already owns.
			buffers = buffers[consumed:]
		}
		// The refused chunk is still ours and unmodified. Fall through to the per-packet loop,
		// which is what classifies the failure.
	}
	capsules := buffers[:0]
	for i, buffer := range buffers {
		var datagram *buf.Buffer
		if s.datagrams == nil && s.omitCapsuleContextID {
			datagram = buffer
		} else {
			datagram = transportHTTP.PrependContextID(buffer)
		}
		if s.datagrams != nil {
			var err error
			if s.ownedDatagrams != nil {
				// Ownership transfers on success, so the release below is skipped entirely.
				err = s.ownedDatagrams.SendDatagramOwned(datagram)
				if err == nil {
					continue
				}
			} else {
				err = s.datagrams.SendDatagram(datagram.Bytes())
				if err == nil {
					// The overwhelmingly common case, and it is kept first and free of any
					// error-classification machinery.
					datagram.Release()
					continue
				}
			}
			// Only now, on the failure path, is the error classified. This ordering is not
			// stylistic: passing the address of a typed pointer to errors.As makes that variable
			// escape to the heap UNCONDITIONALLY, whether or not the call matches, so classifying
			// first cost one heap allocation per successfully sent packet. See
			// classifyDatagramError.
			kind, maxPayloadSize := classifyDatagramError(err)
			switch kind {
			case datagramErrorTooLarge:
				mtu := maxPayloadSize - 1
				if s.datagramInnerCeiling > 0 && mtu > s.datagramInnerCeiling {
					mtu = s.datagramInnerCeiling
				}
				if mtu >= minimumLinkMTU {
					datagram.Advance(1)
					s.handler.handlePacketTooBig(datagram, mtu)
					continue
				}
				err = &datagramMTUFailure{maxPayloadSize: maxPayloadSize, maxInnerMTU: mtu}
			case datagramErrorUnsupported:
				if s.omitCapsuleContextID {
					datagram.Advance(1)
				}
				capsules = append(capsules, datagram)
				continue
			}
			datagram.Release()
			buf.ReleaseMulti(capsules)
			buf.ReleaseMulti(buffers[i+1:])
			return err
		}
		capsules = append(capsules, datagram)
	}
	if len(capsules) == 0 {
		return nil
	}
	s.writeAccess.Lock()
	defer s.writeAccess.Unlock()
	return transportHTTP.WriteDatagramCapsules(s.stream, capsules)
}

// maxOwnedDatagramBatch is the largest owned DATAGRAM group the transport accepts in one call.
//
// quic-go's send queue holds 32 frames and AddBatch rejects a larger group outright, because a
// group that cannot fit would wait for room that can never appear. A TUN read burst is up to 64
// packets, so a single batch call above 32 is refused deterministically; chunking keeps the batch
// path for the part that fits instead of losing it for the whole burst. A transport with a smaller
// limit still answers with an error, which sends that chunk down the per-packet path.
const maxOwnedDatagramBatch = 32

// writeBatchOwned sends buffers through the owned batch path in chunks the transport can accept,
// and reports how many leading buffers were transferred.
//
// A return of len(buffers) means every buffer is now owned by the transport and must not be
// touched again. A smaller return means the first `n` buffers were transferred and the rest are
// still owned by the caller, byte-identical to what was passed in. The caller must continue at
// buffers[n:]; replaying the prefix would send it twice.
//
// # The context ID must be undone here, and this was a real bug
//
// The transport's rollback only removes the quarter stream ID that HTTP/3 added. It knows nothing
// about the 1-byte context ID this function prepends, so a refused chunk comes back with the
// context ID still attached. The fallback loop then prepends a SECOND one, shifting the inner IP
// header by a byte -- and packetAddresses reads the version nibble from the wrong offset, rejects
// the packet as invalid, and the packet is dropped with no error.
//
// That is exactly what happened before this was fixed: a refused batch of two packets produced no
// PTB, no capsule fallback and no error. Every packet was silently discarded. The Advance below is
// what restores the caller's view.
//
// # PrependContextID can CONSUME a buffer, which is why substitution refuses the chunk
//
// When a buffer has no headroom for the context-ID byte, PrependContextID allocates a replacement
// and RELEASES the original. If the chunk were then refused, the caller's slice would hold
// released -- possibly recycled -- buffers, and the fallback loop would double-release them: silent
// heap corruption rather than a failure at the call site.
//
// So a substitution is detected and the chunk is refused BEFORE it is attempted, and the caller's
// slice is updated to the replacement at the index where it happened.
//
// # Why substitution is not on the hot path
//
// The device feeding this path reserves PacketHeadroom (>= 9) bytes precisely so the single-byte
// context ID fits, so substitution does not happen in production. It is a correctness guard for a
// caller with a differently-shaped pool.
func (s *session) writeBatchOwned(buffers []*buf.Buffer) int {
	consumed := 0
	for consumed < len(buffers) {
		end := min(consumed+maxOwnedDatagramBatch, len(buffers))
		if !s.writeOwnedBatchChunk(buffers[consumed:end]) {
			return consumed
		}
		consumed = end
	}
	return consumed
}

// writeOwnedBatchChunk is one all-or-nothing chunk of writeBatchOwned. A false return leaves every
// buffer of the chunk owned by the caller and byte-identical to the input.
func (s *session) writeOwnedBatchChunk(buffers []*buf.Buffer) bool {
	prepared := make([]*buf.Buffer, len(buffers))
	for i, buffer := range buffers {
		prepared[i] = transportHTTP.PrependContextID(buffer)
		if prepared[i] != buffer {
			// A replacement was allocated and the original released. Any prefix already applied to
			// the earlier buffers must be undone before returning, and the caller's slice takes the
			// replacement at this index so it does not keep a pointer to freed memory.
			for j := range i {
				buffers[j].Advance(1)
			}
			buffers[i] = prepared[i]
			buffers[i].Advance(1)
			return false
		}
	}
	if s.batchOwnedDatagrams.SendDatagramsOwned(prepared) == nil {
		return true
	}
	// The chunk was refused. Ownership of every buffer is still ours, but each still carries the
	// context ID, so remove it to restore exactly what the caller passed in.
	//
	// This is also what makes the fallback correct: without it the loop would prepend a second
	// context ID and every packet in the chunk would be silently dropped.
	for _, buffer := range buffers {
		buffer.Advance(1)
	}
	return false
}
