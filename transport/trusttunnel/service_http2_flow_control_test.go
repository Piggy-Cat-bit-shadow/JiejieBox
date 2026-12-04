package trusttunnel

// H2 DATA frame flow control: the ledger must count the whole frame payload.
//
// RFC 9113 §6.1 defines a DATA frame's payload as Pad Length + Data + Padding, and §6.9.1 puts
// "the entire DATA frame payload ... including the Pad Length and Padding fields" under flow
// control. The H2 server used to charge len(frame.Data()), which silently under-counts every
// padded frame: the peer's window shrinks by the padding while the server's ledger does not, so a
// compliant peer eventually runs out of send credit and stalls. Two discard paths had the opposite
// defect and returned connection credit without having charged it, and the stream-window-overrun
// path returned it twice.
//
// These tests drive h2ServerConn.handleData directly with frames encoded by the real Framer, so the
// Header().Length the assertion reads is exactly what the read loop would see for a padded frame.
// The server's outgoing frames are decoded from the same connection, so every WINDOW_UPDATE the
// peer would receive is accounted for exactly once.

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"sync"
	"testing"
	"time"

	"golang.org/x/net/http2"

	"github.com/stretchr/testify/require"
)

// h2Ledger is one H2 server connection whose frame output is captured instead of written to a wire.
type h2Ledger struct {
	conn *h2ServerConn
	wire bytes.Buffer
}

func newH2Ledger(t *testing.T) *h2Ledger {
	t.Helper()
	ledger := &h2Ledger{}
	ledger.conn = &h2ServerConn{
		conn:    &h2LedgerNetConn{},
		streams: make(map[uint32]*h2ServerStream),
	}
	ledger.conn.connWindow.Store(serverConnectionReceiveWindow)
	ledger.conn.writeCond = sync.NewCond(&ledger.conn.writeMu)
	ledger.conn.writer = bufio.NewWriterSize(&ledger.wire, 4096)
	ledger.conn.framer = http2.NewFramer(ledger.conn.writer, nil)
	return ledger
}

// addStream installs a live request stream at the server's advertised window.
func (l *h2Ledger) addStream(t *testing.T, streamID uint32) *h2ServerStream {
	t.Helper()
	stream := &h2ServerStream{conn: l.conn, id: streamID}
	stream.ctx, stream.cancel = context.WithCancel(context.Background())
	stream.recvWindow.Store(serverStreamReceiveWindow)
	stream.body = newH2RequestBody(stream)
	l.conn.stateMu.Lock()
	l.conn.streams[streamID] = stream
	l.conn.stateMu.Unlock()
	l.conn.active.Add(1)
	t.Cleanup(stream.cancel)
	return stream
}

// drain decodes the frames the server wrote since the previous drain.
func (l *h2Ledger) drain(t *testing.T) []http2.Frame {
	t.Helper()
	reader := http2.NewFramer(io.Discard, bytes.NewReader(l.wire.Bytes()))
	var frames []http2.Frame
	for {
		frame, err := reader.ReadFrame()
		if errors.Is(err, io.EOF) {
			break
		}
		require.NoError(t, err)
		frames = append(frames, frame)
	}
	l.wire.Reset()
	return frames
}

// paddedDataFrame encodes one DATA frame and reads it back through a Framer, exactly as the
// server's read loop would receive it. A nil padding slice sends an unpadded frame.
func paddedDataFrame(t *testing.T, streamID uint32, data, padding []byte, endStream bool) *http2.DataFrame {
	t.Helper()
	var wire bytes.Buffer
	writer := http2.NewFramer(&wire, nil)
	require.NoError(t, writer.WriteDataPadded(streamID, endStream, data, padding))
	reader := http2.NewFramer(io.Discard, bytes.NewReader(wire.Bytes()))
	frame, err := reader.ReadFrame()
	require.NoError(t, err)
	dataFrame, ok := frame.(*http2.DataFrame)
	require.True(t, ok, "encoded frame is not a DATA frame")
	return dataFrame
}

// windowUpdates groups the increments of every WINDOW_UPDATE frame by the stream they target;
// stream 0 is the connection-level window.
func windowUpdates(frames []http2.Frame) map[uint32][]uint32 {
	updates := make(map[uint32][]uint32)
	for _, frame := range frames {
		if update, ok := frame.(*http2.WindowUpdateFrame); ok {
			updates[update.StreamID] = append(updates[update.StreamID], update.Increment)
		}
	}
	return updates
}

// resetCodes lists the RST_STREAM codes in the drained frames, in wire order.
func resetCodes(frames []http2.Frame) []http2.ErrCode {
	var codes []http2.ErrCode
	for _, frame := range frames {
		if reset, ok := frame.(*http2.RSTStreamFrame); ok {
			codes = append(codes, reset.ErrCode)
		}
	}
	return codes
}

// TestH2ServerDataFlowControlChargesWholeFrame pins the debit side: a padded frame whose
// application data would fit the remaining connection window but whose full payload does not must
// be refused with a connection-level FLOW_CONTROL_ERROR. Charging len(frame.Data()) accepts it,
// which is the under-count RFC 9113 §6.9.1 forbids.
func TestH2ServerDataFlowControlChargesWholeFrame(t *testing.T) {
	const streamID = 1
	data := []byte("data")
	padding := make([]byte, 7)
	frame := paddedDataFrame(t, streamID, data, padding, false)
	require.EqualValues(t, 1+len(data)+len(padding), frame.Header().Length,
		"the Framer's frame header must expose Pad Length + Data + Padding")

	ledger := newH2Ledger(t)
	ledger.addStream(t, streamID)
	// Room for the application data, not for the Pad Length field and the padding.
	ledger.conn.connWindow.Store(int64(len(data)) + 1)

	err := ledger.conn.handleData(frame)
	require.Error(t, err, "a padded DATA frame whose full payload exceeds the connection window was accepted")
	var connectionError http2.ConnectionError
	require.ErrorAs(t, err, &connectionError)
	require.Equal(t, http2.ErrCodeFlowControl, http2.ErrCode(connectionError))
}

// TestH2ServerDataFlowControlChargesWholeFrameOnStreamWindow is the stream-level counterpart: a
// padded frame that fits the stream window as application data but not as a whole payload must be
// refused with a stream-level FLOW_CONTROL_ERROR.
func TestH2ServerDataFlowControlChargesWholeFrameOnStreamWindow(t *testing.T) {
	const streamID = 1
	data := []byte("data")
	padding := make([]byte, 7)
	frame := paddedDataFrame(t, streamID, data, padding, false)

	ledger := newH2Ledger(t)
	stream := ledger.addStream(t, streamID)
	// Room for the application data, not for the Pad Length field and the padding.
	stream.recvWindow.Store(int64(len(data)) + 1)

	require.NoError(t, ledger.conn.handleData(frame))
	frames := ledger.drain(t)
	require.Equal(t, []http2.ErrCode{http2.ErrCodeFlowControl}, resetCodes(frames),
		"the padded frame was accepted because only its application data was charged to the stream window")
	require.EqualValues(t, serverConnectionReceiveWindow, ledger.conn.connWindow.Load(),
		"the refused frame's connection credit must be returned exactly once")
	updates := windowUpdates(frames)
	require.Equal(t, []uint32{frame.Header().Length}, updates[0])
	require.Empty(t, updates[streamID])
}

// TestH2ServerDataFlowControlReturnsPaddingCredit pins the credit side for an accepted padded frame:
// the padding is consumed as the frame is parsed, so its share of both windows returns immediately
// and the application data stays charged until the handler's body releases it. The sum of the
// connection-level WINDOW_UPDATEs is the whole frame payload, returned exactly once.
func TestH2ServerDataFlowControlReturnsPaddingCredit(t *testing.T) {
	const streamID = 1
	data := []byte("data")
	padding := make([]byte, 7)
	frame := paddedDataFrame(t, streamID, data, padding, false)
	nonData := uint32(frame.Header().Length) - uint32(len(frame.Data()))
	require.EqualValues(t, 1+len(padding), nonData)

	ledger := newH2Ledger(t)
	stream := ledger.addStream(t, streamID)
	require.NoError(t, ledger.conn.handleData(frame))

	require.EqualValues(t, serverConnectionReceiveWindow-int64(len(data)), ledger.conn.connWindow.Load(),
		"the padding's connection credit must be returned; only the application data stays charged")
	require.EqualValues(t, serverStreamReceiveWindow-int64(len(data)), stream.recvWindow.Load(),
		"the padding's stream credit must be returned as well")

	updates := windowUpdates(ledger.drain(t))
	require.Equal(t, []uint32{nonData}, updates[0],
		"the peer was not told the padding's connection credit is available again")
	require.Equal(t, []uint32{nonData}, updates[streamID],
		"the peer was not told the padding's stream credit is available again")

	// Releasing the body without consuming the data returns the remaining credit, so the padded
	// frame's whole payload has been granted back exactly once.
	require.NoError(t, stream.body.Close())
	updates = windowUpdates(ledger.drain(t))
	require.Equal(t, []uint32{uint32(len(data))}, updates[0])
	require.Empty(t, updates[streamID], "a released stream needs no stream-level WINDOW_UPDATE")
	require.EqualValues(t, serverConnectionReceiveWindow, ledger.conn.connWindow.Load())
}

// TestH2ServerDataFlowControlDiscardPathsReturnOnlyChargedCredit pins the three early discard paths:
// DATA for a stream the server no longer maps, for a reset stream, and for a stream whose handler
// already returned. Each one must charge the connection window first and then return the whole
// frame's credit - exactly once - so the ledger is unchanged and the peer is not blocked.
func TestH2ServerDataFlowControlDiscardPathsReturnOnlyChargedCredit(t *testing.T) {
	const streamID = 1
	data := []byte("data")
	padding := make([]byte, 7)

	testCases := []struct {
		name string
		// prepare installs whatever state the path needs and returns the frame to deliver.
		prepare func(t *testing.T, ledger *h2Ledger) *http2.DataFrame
		// resetCode is the RST_STREAM the path must send, if any.
		resetCode *http2.ErrCode
	}{
		{
			name: "unknown stream",
			prepare: func(t *testing.T, ledger *h2Ledger) *http2.DataFrame {
				return paddedDataFrame(t, streamID, data, padding, false)
			},
			resetCode: ptrTo(http2.ErrCodeStreamClosed),
		},
		{
			name: "reset stream",
			prepare: func(t *testing.T, ledger *h2Ledger) *http2.DataFrame {
				stream := ledger.addStream(t, streamID)
				stream.reset.Store(true)
				return paddedDataFrame(t, streamID, data, padding, false)
			},
		},
		{
			name: "handler already returned",
			prepare: func(t *testing.T, ledger *h2Ledger) *http2.DataFrame {
				stream := ledger.addStream(t, streamID)
				stream.handlerDone.Store(true)
				return paddedDataFrame(t, streamID, data, padding, false)
			},
			resetCode: ptrTo(http2.ErrCodeStreamClosed),
		},
	}
	for _, testCase := range testCases {
		testCase := testCase
		t.Run(testCase.name, func(t *testing.T) {
			ledger := newH2Ledger(t)
			frame := testCase.prepare(t, ledger)
			initial := ledger.conn.connWindow.Load()

			require.NoError(t, ledger.conn.handleData(frame))
			require.EqualValues(t, initial, ledger.conn.connWindow.Load(),
				"the discard path returned credit before charging the connection window, inflating it")

			frames := ledger.drain(t)
			updates := windowUpdates(frames)
			require.Equal(t, []uint32{frame.Header().Length}, updates[0],
				"the discarded frame's whole payload must be granted back exactly once")
			require.Empty(t, updates[streamID])
			if testCase.resetCode != nil {
				require.Equal(t, []http2.ErrCode{*testCase.resetCode}, resetCodes(frames))
			}
		})
	}
}

// TestH2ServerDataFlowControlStreamOverrunReturnsConnectionCreditOnce pins the stream-window
// overrun path: the frame is refused on the stream, but its connection-level credit was charged
// and must be returned once - the old code added it back a second time.
func TestH2ServerDataFlowControlStreamOverrunReturnsConnectionCreditOnce(t *testing.T) {
	const streamID = 1
	data := []byte("data")
	padding := make([]byte, 7)
	frame := paddedDataFrame(t, streamID, data, padding, false)

	ledger := newH2Ledger(t)
	stream := ledger.addStream(t, streamID)
	// Too small for the padded frame: the overrun is detected on the whole payload.
	stream.recvWindow.Store(2)

	require.NoError(t, ledger.conn.handleData(frame))
	require.EqualValues(t, serverConnectionReceiveWindow, ledger.conn.connWindow.Load(),
		"the rejected frame left extra connection credit behind (it was returned twice)")

	frames := ledger.drain(t)
	updates := windowUpdates(frames)
	require.Equal(t, []uint32{frame.Header().Length}, updates[0],
		"the rejected frame's whole payload must be granted back exactly once")
	require.Empty(t, updates[streamID], "a stream being reset needs no stream-level WINDOW_UPDATE")
	require.Equal(t, []http2.ErrCode{http2.ErrCodeFlowControl}, resetCodes(frames))
}

func ptrTo[T any](value T) *T {
	return &value
}

// h2LedgerNetConn is the net.Conn the harness needs: the server only closes and re-deadlines it.
type h2LedgerNetConn struct{}

func (c *h2LedgerNetConn) Read([]byte) (int, error)         { return 0, io.EOF }
func (c *h2LedgerNetConn) Write(p []byte) (int, error)      { return len(p), nil }
func (c *h2LedgerNetConn) Close() error                     { return nil }
func (c *h2LedgerNetConn) LocalAddr() net.Addr              { return &net.TCPAddr{} }
func (c *h2LedgerNetConn) RemoteAddr() net.Addr             { return &net.TCPAddr{} }
func (c *h2LedgerNetConn) SetDeadline(time.Time) error      { return nil }
func (c *h2LedgerNetConn) SetReadDeadline(time.Time) error  { return nil }
func (c *h2LedgerNetConn) SetWriteDeadline(time.Time) error { return nil }
