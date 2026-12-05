package anytls

// P2-P01 at the consumer boundary: what a non-empty SYNACK rejection does to BOTH stream
// tables, and what a normal half-close does, measured on the real AnyTLS outbound and the
// pinned sing-anytls service (the data plane the product inbound wraps).
//
// The P2 finding was that the rejection path called closeWithError, which writes one FIN.
// Under the negotiated half-close contract (version 3) a FIN only ends the sender's writing
// direction, so a peer that applies the contract to its stream table keeps the rejected
// stream until the notification FIN arrives. This file exercises that peer shape through
// the production code path and counts the frames on the wire:
//
//   - v3 rejection: the client must send two FINs on the stream, the peer must release its
//     stream, and the same session must serve the next stream;
//   - v2 control: a legacy peer releases on the first FIN, so exactly one FIN is allowed;
//   - normal half-close: one FIN each way, both streams released, session reused;
//   - write errors: a write after the carrier connection is gone reaches the caller.
//
// The peer table for the v3 case is observed where it is released: the service hands the
// accepted stream to a handler, and that handler keeps the stream open exactly as a
// half-close-aware peer would. Its post-FIN write only fails once the notification FIN has
// finished the stream. The client-side table is observed through the pool: a stream still
// attached to a session keeps that session out of the idle list, so the next dial would
// create a second carrier connection instead of reusing the first.

import (
	"context"
	"crypto/tls"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	boxTLS "github.com/sagernet/sing-box/common/tls"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

const (
	p01RejectReason  = "target refused by the acceptance peer"
	p01RejectSettle  = 10 * time.Second
	p01ReleaseWait   = 5 * time.Second
	p01RejectPoll    = 5 * time.Millisecond
	p01CommandSYN    = 1
	p01CommandPSH    = 2
	p01CommandFIN    = 3
	p01CommandSYNACK = 7
	// p01CommandServerSettings is the server -> client settings frame.
	p01CommandServerSettings = 10
	// p01HalfCloseVersion is the negotiated version the pinned client advertises.
	p01HalfCloseVersion = 3
	// p01LegacyVersion is below the half-close version: FIN closes the whole stream there.
	p01LegacyVersion = 2
)

// wireStats is the per-connection frame ledger. It is fed by recordingConn below and is
// the only place the test trusts for "how many FINs were actually written".
type wireStats struct {
	access    sync.Mutex
	clientFIN map[uint32]int
	serverFIN map[uint32]int
	clientSYN map[uint32]int
	clientPSH map[uint32]int
	synack    map[uint32]int
	emptyACKs int
}

func newWireStats() *wireStats {
	return &wireStats{
		clientFIN: make(map[uint32]int),
		serverFIN: make(map[uint32]int),
		clientSYN: make(map[uint32]int),
		clientPSH: make(map[uint32]int),
		synack:    make(map[uint32]int),
	}
}

func (s *wireStats) noteClientFrame(command byte, streamID uint32, length int) {
	s.access.Lock()
	defer s.access.Unlock()
	switch command {
	case p01CommandSYN:
		s.clientSYN[streamID]++
	case p01CommandPSH:
		s.clientPSH[streamID]++
	case p01CommandFIN:
		s.clientFIN[streamID]++
	}
}

func (s *wireStats) noteServerFrame(command byte, streamID uint32, length int) {
	s.access.Lock()
	defer s.access.Unlock()
	switch command {
	case p01CommandSYNACK:
		if length > 0 {
			s.synack[streamID]++
		} else {
			s.emptyACKs++
		}
	case p01CommandFIN:
		s.serverFIN[streamID]++
	}
}

func (s *wireStats) clientFINCount(streamID uint32) int {
	s.access.Lock()
	defer s.access.Unlock()
	return s.clientFIN[streamID]
}

func (s *wireStats) serverFINCount(streamID uint32) int {
	s.access.Lock()
	defer s.access.Unlock()
	return s.serverFIN[streamID]
}

func (s *wireStats) clientSYNCount(streamID uint32) int {
	s.access.Lock()
	defer s.access.Unlock()
	return s.clientSYN[streamID]
}

func (s *wireStats) synackCount(streamID uint32) int {
	s.access.Lock()
	defer s.access.Unlock()
	return s.synack[streamID]
}

// frameScanner reassembles AnyTLS frames from a byte stream. It only reports the header
// fields; bodies are skipped, which is enough to count FINs and non-empty SYNACKs.
type frameScanner struct {
	onFrame func(command byte, streamID uint32, length int)

	pending    []byte
	bodyLeft   int
	bodyLength int
	bodyCmd    byte
	bodyID     uint32
}

func (s *frameScanner) feed(data []byte) {
	s.pending = append(s.pending, data...)
	for {
		if s.bodyLeft > 0 {
			take := min(s.bodyLeft, len(s.pending))
			s.pending = s.pending[take:]
			s.bodyLeft -= take
			if s.bodyLeft > 0 {
				return
			}
			s.onFrame(s.bodyCmd, s.bodyID, s.bodyLength)
			continue
		}
		if len(s.pending) < 7 {
			return
		}
		s.bodyCmd = s.pending[0]
		s.bodyID = binary.BigEndian.Uint32(s.pending[1:5])
		s.bodyLength = int(binary.BigEndian.Uint16(s.pending[5:7]))
		s.pending = s.pending[7:]
		if s.bodyLength == 0 {
			s.onFrame(s.bodyCmd, s.bodyID, 0)
			continue
		}
		s.bodyLeft = s.bodyLength
	}
}

// clientWireScanner skips the fixed prologue (32-byte password, 2-byte padding length and
// the padding) before it starts looking for frames.
type clientWireScanner struct {
	preamble    [34]byte
	preambleLen int
	paddingLeft int
	inFrames    bool
	frames      frameScanner
}

func newClientWireScanner(stats *wireStats) *clientWireScanner {
	scanner := &clientWireScanner{}
	scanner.frames.onFrame = stats.noteClientFrame
	return scanner
}

func (s *clientWireScanner) feed(data []byte) {
	if s.inFrames {
		s.frames.feed(data)
		return
	}
	if s.preambleLen < len(s.preamble) {
		copied := copy(s.preamble[s.preambleLen:], data)
		s.preambleLen += copied
		data = data[copied:]
		if s.preambleLen < len(s.preamble) {
			return
		}
		s.paddingLeft = int(binary.BigEndian.Uint16(s.preamble[32:34]))
	}
	if s.paddingLeft > 0 {
		skip := min(s.paddingLeft, len(data))
		s.paddingLeft -= skip
		data = data[skip:]
		if s.paddingLeft > 0 {
			return
		}
	}
	s.inFrames = true
	s.frames.feed(data)
}

// recordingConn observes the decrypted AnyTLS byte stream the service reads and writes.
type recordingConn struct {
	net.Conn
	stats  *wireStats
	client *clientWireScanner
	server *frameScanner
}

func newRecordingConn(conn net.Conn, stats *wireStats) *recordingConn {
	recorded := &recordingConn{
		Conn:   conn,
		stats:  stats,
		client: newClientWireScanner(stats),
		server: &frameScanner{onFrame: stats.noteServerFrame},
	}
	return recorded
}

func (c *recordingConn) Read(p []byte) (int, error) {
	read, err := c.Conn.Read(p)
	if read > 0 {
		c.client.feed(p[:read])
	}
	return read, err
}

func (c *recordingConn) Write(p []byte) (int, error) {
	written, err := c.Conn.Write(p)
	if written > 0 {
		c.server.feed(p[:written])
	}
	return written, err
}

// recordingListener counts carrier connections and keeps the first one so a test can close
// the underlying path deliberately.
type recordingListener struct {
	net.Listener
	stats *wireStats

	access   sync.Mutex
	accepted []net.Conn
}

func (l *recordingListener) Accept() (net.Conn, error) {
	conn, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	recorded := newRecordingConn(conn, l.stats)
	l.access.Lock()
	l.accepted = append(l.accepted, recorded)
	l.access.Unlock()
	return recorded, nil
}

func (l *recordingListener) sessionCount() int {
	l.access.Lock()
	defer l.access.Unlock()
	return len(l.accepted)
}

func (l *recordingListener) firstConn() net.Conn {
	l.access.Lock()
	defer l.access.Unlock()
	if len(l.accepted) == 0 {
		return nil
	}
	return l.accepted[0]
}

// startRecordingCarrierServer is startCarrierServer with a wire ledger and connection
// bookkeeping around the pinned service.
func startRecordingCarrierServer(t *testing.T, handler N.TCPConnectionHandlerEx) (uint16, *wireStats, *recordingListener) {
	t.Helper()
	stats := newWireStats()
	recorder := &recordingListener{stats: stats}
	port := startCarrierServerWith(t, handler, func(listener net.Listener) net.Listener {
		recorder.Listener = listener
		return recorder
	})
	return port, stats, recorder
}

// rejectingPeerHandler is the v3 peer's stream table. The first stream it is handed is
// rejected with a non-empty SYNACK and then kept open, which is what a peer that applies
// the half-close contract to its table does: one FIN from the client ends the client's
// writing direction only, the notification FIN is what finishes the stream. That write is
// the release observation; it can only fail after the stream has been detached.
//
// Every later stream is echoed so the same session can be reused.
type rejectingPeerHandler struct {
	reason string

	streams atomic.Int32
	echos   atomic.Int32

	failureErr atomic.Value
	readEOF    atomic.Bool
	released   atomic.Bool
	releaseErr atomic.Value
}

func (h *rejectingPeerHandler) NewConnectionEx(ctx context.Context, conn net.Conn, source M.Socksaddr, destination M.Socksaddr, onClose N.CloseHandlerFunc) {
	if h.streams.Add(1) == 1 {
		go h.holdRejected(conn)
		return
	}
	go h.echo(conn)
}

func (h *rejectingPeerHandler) holdRejected(conn net.Conn) {
	reporter, isReporter := conn.(N.HandshakeFailure)
	if !isReporter {
		h.failureErr.Store("accepted stream does not implement N.HandshakeFailure")
		return
	}
	if err := reporter.HandshakeFailure(errors.New(h.reason)); err != nil {
		h.failureErr.Store("write SYNACK: " + err.Error())
		return
	}
	_ = conn.SetReadDeadline(time.Now().Add(15 * time.Second))
	buffer := make([]byte, 1024)
	for {
		_, err := conn.Read(buffer)
		if err != nil {
			break
		}
	}
	h.readEOF.Store(true)

	// A half-close-aware peer can still write after the client's first FIN. The stream is
	// only finished once the notification FIN has been applied; from then on done is
	// closed and every write reports net.ErrClosed.
	probeDeadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(probeDeadline) {
		_ = conn.SetWriteDeadline(time.Now().Add(200 * time.Millisecond))
		_, err := conn.Write([]byte("p01-release-probe"))
		if err == nil {
			time.Sleep(10 * time.Millisecond)
			continue
		}
		if errors.Is(err, os.ErrDeadlineExceeded) {
			continue
		}
		h.released.Store(true)
		h.releaseErr.Store(err.Error())
		_ = conn.Close()
		return
	}
	// The stream stayed writable: the peer table still holds it.
	_ = conn.Close()
}

func (h *rejectingPeerHandler) echo(conn net.Conn) {
	h.echos.Add(1)
	defer conn.Close()
	buffer := make([]byte, 4096)
	for {
		read, err := conn.Read(buffer)
		if read > 0 {
			_, _ = conn.Write(buffer[:read])
		}
		if err != nil {
			return
		}
	}
}

func (h *rejectingPeerHandler) failureError() string {
	if value := h.failureErr.Load(); value != nil {
		return value.(string)
	}
	return ""
}

func (h *rejectingPeerHandler) releaseError() string {
	if value := h.releaseErr.Load(); value != nil {
		return value.(string)
	}
	return ""
}

// TestRejectV3ReleasesBothSidesAndReusesSession is the P2-P01 acceptance case. The peer
// answers the stream with a non-empty SYNACK and keeps it, exactly like the v3 peer that
// exposed the leak: one FIN ends only the client's writing direction, so the client must
// follow with the notification FIN before the peer releases the stream. The next stream
// must travel on the SAME carrier connection, which is only possible if the rejected
// stream left the client's own table (a busy session is not listed for reuse).
func TestRejectV3ReleasesBothSidesAndReusesSession(t *testing.T) {
	handler := &rejectingPeerHandler{reason: p01RejectReason}
	port, stats, recorder := startRecordingCarrierServer(t, handler)
	outbound := newCarrierOutbound(t, port)

	ctx, cancel := context.WithTimeout(context.Background(), p01RejectSettle)
	defer cancel()
	rejected, err := outbound.DialContext(ctx, N.NetworkTCP, M.ParseSocksaddr("echo.test:443"))
	require.NoError(t, err)
	require.NoError(t, rejected.SetDeadline(time.Now().Add(p01RejectSettle)))
	defer rejected.Close()

	_, readErr := rejected.Read(make([]byte, 1))
	require.Error(t, readErr, "a non-empty SYNACK must fail the stream")
	require.ErrorContains(t, readErr, p01RejectReason)

	require.Eventually(t, func() bool { return stats.synackCount(1) == 1 }, p01RejectSettle, p01RejectPoll,
		"the peer never sent the non-empty SYNACK")
	require.Eventually(t, func() bool { return recorder.sessionCount() == 1 }, p01RejectSettle, p01RejectPoll)

	// Both FINs: the write shutdown and the notification. Poll without failing so the red
	// control can report exactly how many FINs the old implementation put on the wire and
	// whether the peer still held the stream.
	waitUntil(p01ReleaseWait, p01RejectPoll, func() bool { return stats.clientFINCount(1) >= 2 })
	peerReleased := waitUntil(p01ReleaseWait, p01RejectPoll, handler.released.Load)
	clientFINs := stats.clientFINCount(1)
	t.Logf("MEASURED v3 rejection: client FINs=%d, peer released=%v, peer read EOF=%v, peer release error=%q",
		clientFINs, peerReleased, handler.readEOF.Load(), handler.releaseError())
	require.Equal(t, 2, clientFINs,
		"the v3 rejection put %d FIN(s) on the wire; a half-close-aware peer keeps the stream until the notification FIN",
		clientFINs)
	require.True(t, peerReleased,
		"the peer's stream table still held the rejected stream after %d FIN(s): its write stayed open", clientFINs)
	require.True(t, handler.readEOF.Load(), "the peer never observed the end of its reading direction")
	require.Equal(t, "", handler.failureError())
	require.EqualValues(t, 1, handler.streams.Load())

	// detachStream follows the two FIN writes in the same call; the FINs prove both are
	// already on the wire, and the peer's release proves the stream reached its end.
	time.Sleep(50 * time.Millisecond)

	next := echoOnCarrier(t, outbound, "next-stream-after-rejection")
	require.Equal(t, 1, recorder.sessionCount(),
		"the stream after the rejection opened a second carrier session instead of reusing the first")
	require.Equal(t, 1, stats.clientSYNCount(2))
	require.Eventually(t, func() bool { return handler.echos.Load() == 1 }, p01RejectSettle, p01RejectPoll)
	require.NoError(t, next.Close())
	require.Eventually(t, func() bool { return stats.clientFINCount(2) == 2 }, p01RejectSettle, p01RejectPoll,
		"closing a v3 stream must send the full close on the reused session")

	// The client's table is back to baseline: with both streams finished the session is
	// idle, so the pool can drop it and the next dial builds a fresh carrier connection.
	time.Sleep(50 * time.Millisecond)
	outbound.CloseIdleConnections()
	fresh := echoOnCarrier(t, outbound, "fresh-session-stream")
	require.Equal(t, 2, recorder.sessionCount(),
		"the idle carrier session was not released: a stream still pinned it")
	require.NoError(t, fresh.Close())
	t.Logf("MEASURED v3 rejection: carrier sessions=%d (rejection+next stream=1, after idle close=2)",
		recorder.sessionCount())
}

// waitUntil polls condition for at most timeout without failing the test, so a red
// control can report the observed wire values before the assertion names the defect.
func waitUntil(timeout, interval time.Duration, condition func() bool) bool {
	deadline := time.Now().Add(timeout)
	for {
		if condition() {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(interval)
	}
}

// echoOnCarrier opens one stream through the real outbound and round-trips payload.
func echoOnCarrier(t *testing.T, outbound *Outbound, payload string) net.Conn {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), carrierSettle)
	defer cancel()
	conn, err := outbound.DialContext(ctx, N.NetworkTCP, M.ParseSocksaddr("echo.test:443"))
	require.NoError(t, err)
	require.NotNil(t, conn)
	require.NoError(t, conn.SetDeadline(time.Now().Add(carrierSettle)))
	if payload != "" {
		_, err = conn.Write([]byte(payload))
		require.NoError(t, err)
		echo := make([]byte, len(payload))
		_, err = io.ReadFull(conn, echo)
		require.NoError(t, err)
		require.Equal(t, payload, string(echo))
	}
	return conn
}

// legacyPeer is the v2 control: a minimal AnyTLS peer whose stream table releases a stream
// on the FIRST FIN, because FIN means the whole stream closed below the half-close version.
// It never answers a FIN; a second FIN naming the same stream would be a contract violation.
type legacyPeer struct {
	version int

	access  sync.Mutex
	streams map[uint32]*legacyStream
	fins    map[uint32]int
	conns   map[net.Conn]struct{}

	rejected atomic.Bool
	sessions atomic.Int32
}

type legacyStream struct {
	destinationSeen bool
}

func (p *legacyPeer) opened(streamID uint32) {
	p.access.Lock()
	defer p.access.Unlock()
	p.streams[streamID] = &legacyStream{}
}

// pushed records a PSH and reports whether it carries payload to echo. The first PSH of a
// client stream carries the target address.
func (p *legacyPeer) pushed(streamID uint32, payload []byte) bool {
	p.access.Lock()
	defer p.access.Unlock()
	target := p.streams[streamID]
	if target == nil {
		return false
	}
	if !target.destinationSeen {
		target.destinationSeen = true
		return false
	}
	return len(payload) > 0
}

func (p *legacyPeer) finished(streamID uint32) {
	p.access.Lock()
	defer p.access.Unlock()
	if p.streams[streamID] == nil {
		return
	}
	p.fins[streamID]++
	if p.version < p01HalfCloseVersion || p.fins[streamID] >= 2 {
		delete(p.streams, streamID)
	}
}

func (p *legacyPeer) openStreams() int {
	p.access.Lock()
	defer p.access.Unlock()
	return len(p.streams)
}

func (p *legacyPeer) finCount(streamID uint32) int {
	p.access.Lock()
	defer p.access.Unlock()
	return p.fins[streamID]
}

func (p *legacyPeer) serve(conn net.Conn) {
	defer conn.Close()
	p.access.Lock()
	if p.conns == nil {
		p.conns = make(map[net.Conn]struct{})
	}
	p.conns[conn] = struct{}{}
	p.access.Unlock()
	defer func() {
		p.access.Lock()
		delete(p.conns, conn)
		p.access.Unlock()
	}()

	prologue := make([]byte, 34)
	if _, err := io.ReadFull(conn, prologue); err != nil {
		return
	}
	paddingLen := int(binary.BigEndian.Uint16(prologue[32:34]))
	if paddingLen > 0 {
		if _, err := io.ReadFull(conn, make([]byte, paddingLen)); err != nil {
			return
		}
	}
	// The client has already sent its settings before the first stream, so the peer's
	// version is on the wire before any SYNACK can be read.
	if err := writePeerFrame(conn, p01CommandServerSettings, 0, []byte("v="+strconv.Itoa(p.version))); err != nil {
		return
	}

	header := make([]byte, 7)
	for {
		if _, err := io.ReadFull(conn, header); err != nil {
			return
		}
		command := header[0]
		streamID := binary.BigEndian.Uint32(header[1:5])
		length := int(binary.BigEndian.Uint16(header[5:7]))
		var payload []byte
		if length > 0 {
			payload = make([]byte, length)
			if _, err := io.ReadFull(conn, payload); err != nil {
				return
			}
		}
		switch command {
		case p01CommandSYN:
			p.opened(streamID)
			if p.rejected.CompareAndSwap(false, true) {
				if err := writePeerFrame(conn, p01CommandSYNACK, streamID, []byte(p01RejectReason)); err != nil {
					return
				}
			}
		case p01CommandPSH:
			if p.pushed(streamID, payload) {
				if err := writePeerFrame(conn, p01CommandPSH, streamID, payload); err != nil {
					return
				}
			}
		case p01CommandFIN:
			p.finished(streamID)
		}
	}
}

func writePeerFrame(conn net.Conn, command byte, streamID uint32, payload []byte) error {
	frame := make([]byte, 7+len(payload))
	frame[0] = command
	binary.BigEndian.PutUint32(frame[1:5], streamID)
	binary.BigEndian.PutUint16(frame[5:7], uint16(len(payload)))
	copy(frame[7:], payload)
	_, err := conn.Write(frame)
	return err
}

// startLegacyPeer serves a TLS listener with the v2 control peer.
func startLegacyPeer(t *testing.T, version int) (uint16, *legacyPeer) {
	t.Helper()
	directory := t.TempDir()
	keyPEM, certPEM, err := boxTLS.GenerateCertificate(nil, nil, time.Now, "localhost", time.Now().Add(24*time.Hour))
	require.NoError(t, err)
	certificatePath := directory + string(os.PathSeparator) + "cert.pem"
	keyPath := directory + string(os.PathSeparator) + "key.pem"
	require.NoError(t, os.WriteFile(certificatePath, certPEM, 0o600))
	require.NoError(t, os.WriteFile(keyPath, keyPEM, 0o600))
	certificate, err := tls.LoadX509KeyPair(certificatePath, keyPath)
	require.NoError(t, err)
	listener, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{certificate}})
	require.NoError(t, err)
	peer := &legacyPeer{version: version, streams: make(map[uint32]*legacyStream), fins: make(map[uint32]int)}
	t.Cleanup(func() {
		_ = listener.Close()
		peer.access.Lock()
		for conn := range peer.conns {
			_ = conn.Close()
		}
		peer.access.Unlock()
	})
	go func() {
		for {
			conn, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}
			peer.sessions.Add(1)
			go peer.serve(conn)
		}
	}()
	return uint16(listener.Addr().(*net.TCPAddr).Port), peer
}

// TestRejectV2SendsSingleFINAndReleasesStream is the legacy control. A v2 peer releases the
// stream on the first FIN and never expects the half-close extension, so the rejection
// path must degrade to exactly one FIN.
func TestRejectV2SendsSingleFINAndReleasesStream(t *testing.T) {
	port, peer := startLegacyPeer(t, p01LegacyVersion)
	outbound := newCarrierOutbound(t, port)

	ctx, cancel := context.WithTimeout(context.Background(), p01RejectSettle)
	defer cancel()
	rejected, err := outbound.DialContext(ctx, N.NetworkTCP, M.ParseSocksaddr("echo.test:443"))
	require.NoError(t, err)
	require.NoError(t, rejected.SetDeadline(time.Now().Add(p01RejectSettle)))
	defer rejected.Close()

	_, readErr := rejected.Read(make([]byte, 1))
	require.Error(t, readErr, "a non-empty SYNACK must fail the stream")
	require.ErrorContains(t, readErr, p01RejectReason)

	require.Eventually(t, func() bool { return peer.finCount(1) == 1 }, p01RejectSettle, p01RejectPoll)
	require.Eventually(t, func() bool { return peer.openStreams() == 0 }, p01RejectSettle, p01RejectPoll)
	// A late second FIN would be the half-close extension leaking to a legacy peer.
	time.Sleep(100 * time.Millisecond)
	require.Equal(t, 1, peer.finCount(1), "a second FIN leaked to a v2 peer")
	require.Equal(t, 0, peer.openStreams())

	next := echoOnCarrier(t, outbound, "v2-next-stream")
	require.EqualValues(t, 1, peer.sessions.Load(), "the next stream did not reuse the v2 session")
	require.NoError(t, next.Close())
	require.Eventually(t, func() bool { return peer.finCount(2) == 1 }, p01RejectSettle, p01RejectPoll)
	require.Eventually(t, func() bool { return peer.openStreams() == 0 }, p01RejectSettle, p01RejectPoll)
	require.Equal(t, 1, peer.finCount(2), "closing a v2 stream must send exactly one FIN")
	t.Logf("MEASURED v2 rejection: FINs(stream1)=%d, open streams=%d, carrier sessions=%d",
		peer.finCount(1), peer.openStreams(), peer.sessions.Load())
}

// startRespondAfterEOFThenEcho serves the first TCP connection like startRespondAfterEOF
// (the response waits for the client's FIN, which is the shape the half-close is for) and
// echoes every later connection, so the same handler can carry the stream that follows the
// half-close.
func startRespondAfterEOFThenEcho(t *testing.T, response []byte) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	var served atomic.Int32
	go func() {
		for {
			conn, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}
			go func() {
				defer conn.Close()
				if served.Add(1) == 1 {
					_, _ = io.ReadAll(conn)
					_, _ = conn.Write(response)
					return
				}
				buffer := make([]byte, 4096)
				for {
					read, readErr := conn.Read(buffer)
					if read > 0 {
						_, _ = conn.Write(buffer[:read])
					}
					if readErr != nil {
						return
					}
				}
			}()
		}
	}()
	return listener.Addr().String()
}

// TestHalfCloseReleasesBothSidesAndReusesSession covers the normal half-close against the
// pinned service: the client shuts its writing direction down, the peer answers on the
// read direction that must stay open, and after the response both sides release the stream
// with one FIN each. The session is then reused.
func TestHalfCloseReleasesBothSidesAndReusesSession(t *testing.T) {
	response := []byte("p01-response-after-fin")
	target := startRespondAfterEOFThenEcho(t, response)
	handler := &carrierHandler{target: target}
	port, stats, recorder := startRecordingCarrierServer(t, handler)
	outbound := newCarrierOutbound(t, port)

	ctx, cancel := context.WithTimeout(context.Background(), carrierSettle)
	defer cancel()
	conn, err := outbound.DialContext(ctx, N.NetworkTCP, M.ParseSocksaddr("echo.test:443"))
	require.NoError(t, err)
	require.NoError(t, conn.SetDeadline(time.Now().Add(carrierSettle)))
	_, err = conn.Write([]byte("request"))
	require.NoError(t, err)

	destinationWriter, _ := N.UnwrapCountWriter(conn, nil)
	duplexDestination, isDuplex := N.UnwrapWriter(destinationWriter).(N.WriteCloser)
	require.True(t, isDuplex)
	require.NoError(t, duplexDestination.CloseWrite())

	got := make([]byte, len(response))
	_, err = io.ReadFull(conn, got)
	require.NoError(t, err)
	require.Equal(t, response, got)

	// The peer finished its reply and closed; the read direction must now report EOF.
	_, readErr := conn.Read(make([]byte, 1))
	require.ErrorIs(t, readErr, io.EOF)

	require.Eventually(t, func() bool { return stats.clientFINCount(1) == 1 }, p01RejectSettle, p01RejectPoll,
		"CloseWrite must put exactly one FIN on the wire")
	require.Eventually(t, func() bool { return stats.serverFINCount(1) == 1 }, p01RejectSettle, p01RejectPoll,
		"the peer must close its direction with exactly one FIN once it saw the client's FIN")
	require.Eventually(t, func() bool { return handler.streamEnds.Load() == 1 }, p01RejectSettle, p01RejectPoll)
	require.Equal(t, 1, stats.clientFINCount(1))
	require.Equal(t, 1, stats.serverFINCount(1))
	measuredClientFINs := stats.clientFINCount(1)
	measuredServerFINs := stats.serverFINCount(1)
	require.NoError(t, conn.Close())

	// detachStream follows the FIN processing; the EOF above already proved the stream
	// reached its end, this only lets the read loop publish the release.
	time.Sleep(50 * time.Millisecond)
	next := echoOnCarrier(t, outbound, "after-half-close")
	require.Equal(t, 1, recorder.sessionCount(), "the half-closed stream's session was not reused")
	require.True(t, stats.clientSYNCount(2) >= 1)
	require.NoError(t, next.Close())
	// A full Close of a v3 stream is the write-shutdown FIN plus the notification FIN, and
	// the peer releases on the second one without answering: it already knows both
	// directions are closed.
	require.Eventually(t, func() bool { return stats.clientFINCount(2) == 2 }, p01RejectSettle, p01RejectPoll)
	require.Eventually(t, func() bool { return handler.streamEnds.Load() == 2 }, p01RejectSettle, p01RejectPoll,
		"the peer's handler never observed the full close of the reused stream")
	time.Sleep(50 * time.Millisecond)
	outbound.CloseIdleConnections()
	fresh := echoOnCarrier(t, outbound, "fresh-session-stream")
	require.Equal(t, 2, recorder.sessionCount(),
		"the idle carrier session was not released after the half-close")
	require.NoError(t, fresh.Close())
	t.Logf("MEASURED half-close: client FINs=%d, server FINs=%d, handler stream ends=%d, carrier sessions=%d",
		measuredClientFINs, measuredServerFINs, handler.streamEnds.Load(), recorder.sessionCount())
}

// TestWriteErrorPropagatesAfterCarrierClose closes the carrier TCP/TLS connection under a
// live stream and requires the failure to reach the caller's Write. A write that returns
// nil after the path is gone would let a copy loop report success forever.
func TestWriteErrorPropagatesAfterCarrierClose(t *testing.T) {
	handler := &carrierHandler{target: startCarrierEcho(t)}
	port, _, recorder := startRecordingCarrierServer(t, handler)
	outbound := newCarrierOutbound(t, port)

	conn := roundTrip(t, outbound, "before-the-close")
	require.Eventually(t, func() bool { return recorder.sessionCount() == 1 }, p01RejectSettle, p01RejectPoll)
	carrier := recorder.firstConn()
	require.NotNil(t, carrier)
	require.NoError(t, carrier.Close())

	var writeErr error
	deadline := time.Now().Add(p01RejectSettle)
	for time.Now().Before(deadline) {
		_ = conn.SetWriteDeadline(time.Now().Add(300 * time.Millisecond))
		written, err := conn.Write([]byte("after-the-close"))
		if err == nil {
			require.Equal(t, len("after-the-close"), written)
			time.Sleep(10 * time.Millisecond)
			continue
		}
		if errors.Is(err, os.ErrDeadlineExceeded) {
			continue
		}
		writeErr = err
		break
	}
	require.Error(t, writeErr, "a write after the carrier connection closed returned nil")
	t.Logf("MEASURED write after carrier close: %v", writeErr)

	// Once the path is known dead, every later write must keep failing; a nil here would
	// be the swallowed error the finding is about.
	for index := 0; index < 5; index++ {
		_ = conn.SetWriteDeadline(time.Now().Add(time.Second))
		_, err := conn.Write([]byte("still-dead"))
		require.Error(t, err, "a later write after the carrier closed returned nil")
	}
	_ = conn.Close()
}
