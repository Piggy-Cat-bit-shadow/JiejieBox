package sniff

import (
	"context"
	"errors"
	"io"
	"net"
	"time"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing/common/buf"
	E "github.com/sagernet/sing/common/exceptions"
)

type (
	StreamSniffer = func(ctx context.Context, metadata *adapter.InboundContext, reader io.Reader) error
	PacketSniffer = func(ctx context.Context, metadata *adapter.InboundContext, packet []byte) error
)

var ErrNeedMoreData = E.New("need more data")

func Skip(metadata *adapter.InboundContext) bool {
	// skip server first protocols
	switch metadata.Destination.Port {
	case 25, 465, 587:
		// SMTP
		return true
	case 143, 993:
		// IMAP
		return true
	case 110, 995:
		// POP3
		return true
	}
	return false
}

// publishSniffedDomain writes a name a sniffer parsed into the domain plane, and leaves the plane
// untouched when the parse produced no name.
//
// # Why an empty parse must not be written
//
// metadata.Domain can already hold the name the flow is for: the inbound knows its destination when
// it is a domain, and that value is identity. A sniffer that could not extract a name has learned
// nothing about it, so writing the empty string is not publishing a fact - it is erasing one. The
// inputs where that happens are ordinary, not exotic: HTTP/1.0 carries no Host header, a ClientHello
// may omit SNI (ECH, an address-literal target, a peer that simply does not send it), and an
// address-literal Host/SNI parses to an empty Fqdn by design (LX 19f57607).
//
// # What is still written
//
// A non-empty Fqdn replaces the caller's value, exactly as before, when the caller's value is not
// already the answer to a different question: the normalization contract of http.go, tls.go and
// quic.go is unchanged, and so is the rejection of IP literals as domains.
//
// # The one exception: a Fake-IP destination already knows its name
//
// For a connection to a Fake-IP placeholder, the router has restored the real domain from the mapping
// before any rule action runs (route/route.go) - into `Destination.Fqdn`, not into `Domain`. That name
// is what the client asked for; the sniffer sees only what the peer put on the wire. With ECH the two
// differ by construction: the outer ClientHello carries the PUBLIC name, while the mapping holds the
// real one. Overwriting there routes the flow by the public name - a different host - and reports it in
// the connections API and the logs, which is the upstream defect `Fix sniffed ECH public name
// overriding DNS mapped domain` (f2816c258) addresses.
//
// The guard keys on the RECOVERY, not on an already-present `Domain`. `FakeIP` is set exactly when the
// destination came from the mapping, and the mapped name lives in `Destination.Fqdn`; `Domain` is
// deliberately empty on that path (see route/candidate_admission.go, and the domain rule's fallback to
// the destination). A guard that required `Domain != ""` would therefore never fire - an earlier
// attempt did exactly that, and a review proved it with a production-shaped case.
//
// This is WIDER than upstream on purpose. Upstream remembers domain -> ECH public name and ignores the
// sniffed name only when it equals that public name, which preserves a non-ECH SNI override (domain
// fronting). This fork does not carry the ECH public name at all, so it drops the wire name for every
// Fake-IP flow and keeps the mapped one: the routing identity is what the client resolved, and a flow
// whose destination came from our own mapping has no business being re-classified by its peer. If the
// connections API ever needs to show the public name, that needs a field of its own - not this write.
func publishSniffedDomain(metadata *adapter.InboundContext, domain string) {
	if domain == "" {
		return
	}
	if metadata.FakeIP {
		return
	}
	metadata.Domain = domain
}

// DefaultStreamSniffers is the plan a sniff action runs when it names no stream sniffer.
//
// The order is the order the parsers are tried in, and it is kept here rather than at the call
// site so that the stream benchmarks and the router cannot drift apart. It is not a priority list:
// a parser that claims a payload ends the attempt, so moving a weak parser in front of a stronger
// one changes what gets reported.
var DefaultStreamSniffers = []StreamSniffer{
	TLSClientHello,
	HTTPHost,
	StreamDomainNameQuery,
	BitTorrent,
	SSH,
	RDP,
}

// DefaultPacketSniffers is the order in which datagram payloads are attributed to a protocol.
//
// Order is load-bearing, not cosmetic: PeekPacket returns on the first sniffer that claims the
// packet, so a weak sniffer placed early steals traffic from a stronger one placed later.
//
// WireGuard sits immediately before TailscaleDisco and UTP because UTP is the weakest check in
// this list - it reads two nibbles out of the first byte and an extension chain that is usually
// empty. UTP now also rejects canonical WireGuard handshake initiation shapes (01 00 00 00,
// 148 bytes or the 1348-byte hybrid/retry shape), and WireGuard remains before it as defense in
// depth and to name the protocol. TailscaleDisco uses the distinct magic prefix "TS💬" and also
// accepts the Tailscale peer-relay GENEVE wrapper; it follows WireGuard (the relay protocol
// identifiers are distinct) and precedes UTP so its longer structured prefix is not claimed by
// the weak two-nibble heuristic.
// WireGuard is not promoted above QUIC or STUN: those match fixed multi-byte constants (QUIC's
// version and connection-id layout, STUN's 0x2112A442 magic cookie) and cannot match a WireGuard
// header, so moving WireGuard past them would only add ways for the two to fight. Everything after
// UTP is untouched, and the first bytes the later sniffers require (0x00 for the UDP tracker,
// 0x14-0x19 for DTLS, and an NTP version field WireGuard's low type byte cannot produce) are
// disjoint from WireGuard's type values, so the insertion changes nothing for them.
var DefaultPacketSniffers = []PacketSniffer{
	DomainNameQuery,
	QUICClientHello,
	STUNMessage,
	WireGuard,
	TailscaleDisco,
	UTP,
	UDPTracker,
	DTLSRecord,
	NTP,
}

// payloadReader is the logical payload PeekStream sniffs: the buffers cached from earlier rounds
// followed by the bytes read so far, presented as one io.Reader.
//
// It is a rewindable cursor rather than a fresh io.MultiReader per sniffer because of how the
// retry loop is shaped. Every round of reads re-runs the whole sniffer list over the whole cached
// payload, so a fragmented ClientHello that takes eight reads runs six sniffers eight times, and
// building a reader graph inside that inner loop costs two allocations for every one of those
// forty-eight attempts while presenting the same bytes each time.
//
// The segments are borrowed, never copied. A cursor therefore must not outlive the PeekStream
// call that created it: the sniffers below are synchronous and drop the reader when they return,
// and the single cursor is rewound between sniffers so that no sniffer ever observes where the
// previous one stopped.
type payloadReader struct {
	segments [][]byte
	segment  int
	offset   int
}

func (r *payloadReader) Reset(segments [][]byte) {
	r.segments = segments
	r.segment = 0
	r.offset = 0
}

func (r *payloadReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	// One segment per call, matching what io.MultiReader over bytes.Reader produced before: a
	// short read at a segment boundary is not just allowed, it is the established behaviour every
	// parser here already tolerates through io.ReadFull and bufio.
	for r.segment < len(r.segments) {
		segment := r.segments[r.segment]
		if r.offset == len(segment) {
			r.segment++
			r.offset = 0
			continue
		}
		n := copy(p, segment[r.offset:])
		r.offset += n
		return n, nil
	}
	return 0, io.EOF
}

// PeekStream sniffs the newest bytes of a stream into buffer and returns the sniffers' verdict.
//
// It is the fixed-ceiling form: the capacity of buffer is the sniff's byte ceiling, exactly as it
// has always been, and a payload that fills it ends the peek. Use PeekStreamGrow when the buffer
// starts smaller than the ceiling and may grow on demand.
func PeekStream(ctx context.Context, metadata *adapter.InboundContext, conn net.Conn, buffers []*buf.Buffer, buffer *buf.Buffer, timeout time.Duration, sniffers ...StreamSniffer) error {
	_, err := peekStream(ctx, metadata, conn, buffers, buffer, 0, timeout, sniffers...)
	return err
}

// PeekStreamGrow is PeekStream with an on-demand-growing buffer, and it returns the OWNER.
//
// buffer is the initial (small) buffer. growLimit is the ceiling: growth stops there, and a payload
// that fills the ceiling ends the peek exactly as the fixed form always did (io.ErrShortBuffer from
// the next read, the last round's aggregate returned, the bytes already read handed over). A
// growLimit that is not above buffer's capacity disables growth and makes this identical to
// PeekStream.
//
// The returned *buf.Buffer may be a DIFFERENT object from the one passed in, because sing's Buffer
// is fixed-capacity and a growth replaces it (see stream_buffer.go). The caller therefore owns what
// this returns, not what it passed: route/route.go hands the returned buffer to the connection, and
// using the argument instead would drop every byte read after a growth. The returned buffer is never
// nil when buffer is not nil, and it always holds the complete, in-order payload that was read -
// whether the sniff succeeded, found nothing, ran out of data or the read failed.
func PeekStreamGrow(ctx context.Context, metadata *adapter.InboundContext, conn net.Conn, buffers []*buf.Buffer, buffer *buf.Buffer, growLimit int, timeout time.Duration, sniffers ...StreamSniffer) (*buf.Buffer, error) {
	return peekStream(ctx, metadata, conn, buffers, buffer, growLimit, timeout, sniffers...)
}

func peekStream(ctx context.Context, metadata *adapter.InboundContext, conn net.Conn, buffers []*buf.Buffer, buffer *buf.Buffer, growLimit int, timeout time.Duration, sniffers ...StreamSniffer) (*buf.Buffer, error) {
	if timeout == 0 {
		timeout = C.ReadPayloadTimeout
	}
	deadline := time.Now().Add(timeout)
	// The cached buffers cannot change during this call, so their payload is captured once. The
	// newest buffer is re-read after every ReadOnceFrom because reading is what fills it - and,
	// when it grows, because a growth moves the payload to a different array.
	segments := make([][]byte, 0, len(buffers)+1)
	for _, cachedBuffer := range buffers {
		segments = append(segments, cachedBuffer.Bytes())
	}
	newestSegment := len(segments)
	segments = append(segments, nil)
	var payload payloadReader
	// Held across rounds and resliced, so the failures of the round that ends the sniff cost one
	// allocation per call instead of one slice per failure per round. E.Errors may keep a
	// reference to the slice it is handed, which is why the slice is private to this call and is
	// not read again once returned.
	roundErrors := make([]error, 0, len(sniffers))
	var sniffError error
	// readFailure records a first-round read error that did not end the call, because the
	// payload an EARLIER sniff rule already read is still here to be sniffed. See the block
	// comment where it is set.
	var readFailure error
	for i := 0; ; i++ {
		// Grow BEFORE the read, never by truncating to make room.
		//
		// Reaching the top of this loop means the previous round ended with at least one sniffer
		// asking for more bytes - that is the loop's only "continue" condition - so a full buffer
		// here is a flow whose sniff is still undecided and needs more room. The old code ended the
		// sniff in exactly this state (the next ReadOnceFrom reports io.ErrShortBuffer); growing
		// first is what turns the INITIAL size into a hint instead of a ceiling. At growLimit the
		// condition is false and that old ending happens unchanged.
		if growLimit > buffer.Cap() && buffer.IsFull() {
			buffer = growStreamBuffer(buffer, growLimit)
		}
		err := conn.SetReadDeadline(deadline)
		if err != nil {
			return buffer, E.Cause(err, "set read deadline")
		}
		_, err = buffer.ReadOnceFrom(conn)
		_ = conn.SetReadDeadline(time.Time{})
		if err != nil {
			if i > 0 {
				// roundErrors still holds the last completed round's failures - this iteration
				// has not reset it - so the aggregate the loop used to keep in sniffError is
				// rebuilt here, once, instead of on every round.
				sniffError = E.Errors(roundErrors...)
				break
			}
			if len(segments) == 1 {
				// Nothing was read by an earlier rule either, so there is no payload to sniff and
				// the read error is the whole answer.
				return buffer, E.Cause(err, "read payload")
			}
			// A previous sniff rule already read a prefix (the caller passes it as `buffers`), and
			// the connection has nothing more for us right now - the client finished its request
			// and is waiting for the response, or the stream is half-closed. Returning here left
			// that prefix NEVER sniffed, so a second rule with a different sniffer set could only
			// work if the peer happened to send more bytes. The payload is already in hand, so the
			// sniffers run over it once before the read failure is reported.
			readFailure = E.Cause(err, "read payload")
		} else {
			segments[newestSegment] = buffer.Bytes()
		}
		roundErrors = roundErrors[:0]
		// The retry decision is read off the round's failures directly, and E.Errors is called
		// only on the round that ends the sniff. Intermediate rounds used to build an aggregate
		// they immediately threw away; a fragmented ClientHello that takes eight reads paid for
		// seven of them.
		//
		// The substitution is sound in the direction that matters. E.Errors drops nil arguments,
		// flattens anything with an Unwrap() []error, de-duplicates by message and wraps what is
		// left in a multiError, so every element it keeps is either one of these errors or a
		// child of one: an aggregate that matches ErrNeedMoreData always has a constituent that
		// matches too, and answering "need more data" therefore never outlives the round that
		// produced it. The converse - a constituent that matches means the aggregate would have
		// - holds for every error these sniffers can return, because "need more data" is a
		// message only ErrNeedMoreData itself writes, and it is checked exhaustively in
		// TestErrorsNeedMoreDataAgreesWithTheOrOfItsConstituents. The single shape that
		// disagrees is an error that mimics the sentinel's message without wrapping the
		// sentinel, which de-duplication can prefer over the real one; that case is pinned by
		// TestPeekStreamNeedMoreDataImpostorReadsMoreRatherThanStopping, and it diverges by
		// reading again rather than by stopping early.
		needMore := false
		for _, sniffer := range sniffers {
			// Rewind rather than rebuild: every sniffer starts at offset zero of the same
			// payload, and a sniffer that fails leaves the next one a clean cursor.
			payload.Reset(segments)
			err = sniffer(ctx, metadata, &payload)
			if err == nil {
				return buffer, nil
			}
			roundErrors = append(roundErrors, err)
			if errors.Is(err, ErrNeedMoreData) {
				needMore = true
			}
		}
		if !needMore {
			sniffError = E.Errors(roundErrors...)
			break
		}
		if readFailure != nil {
			// The sniffers want more bytes that this call cannot obtain: the first read already
			// failed. Reporting "need more data" would be a promise it cannot keep, so the read
			// failure travels with the round's verdicts.
			sniffError = E.Errors(append(roundErrors, readFailure)...)
			break
		}
	}
	return buffer, sniffError
}

func PeekPacket(ctx context.Context, metadata *adapter.InboundContext, packet []byte, sniffers ...PacketSniffer) error {
	// A packet is claimed by the first sniffer that recognises it, and every sniffer that ran
	// before that one failed. Those earlier failures are diagnostics - they end up in
	// metadata.SniffError for logging and nothing routes on them - so the common path is not
	// allowed to allocate an aggregate it is about to discard.
	//
	// The first two failures live in locals, which covers the sniffers that actually claim most
	// datagrams (DNS, QUIC, STUN and WireGuard sit in the first four slots of the default plan),
	// and the slice appears only when a third failure proves a real aggregate is required. Using
	// a stack array instead would be simpler but costs more: passing a slice of it to E.Errors
	// makes the whole array escape, which is a heap allocation on every call including the ones
	// that succeed on the first try.
	var (
		firstError  error
		secondError error
		sniffErrors []error
	)
	for _, sniffer := range sniffers {
		err := sniffer(ctx, metadata, packet)
		if err == nil {
			return nil
		}
		switch {
		case firstError == nil:
			firstError = err
		case secondError == nil:
			secondError = err
		case sniffErrors == nil:
			sniffErrors = make([]error, 0, len(sniffers))
			sniffErrors = append(sniffErrors, firstError, secondError, err)
		default:
			sniffErrors = append(sniffErrors, err)
		}
	}
	switch {
	case firstError == nil:
		return E.Errors()
	case secondError == nil:
		// E.Errors returns a single argument unchanged, so this is E.Errors(firstError).
		return firstError
	case sniffErrors == nil:
		return E.Errors(firstError, secondError)
	default:
		return E.Errors(sniffErrors...)
	}
}
