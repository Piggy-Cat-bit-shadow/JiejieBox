package v2raywebsocket

import (
	"encoding/binary"
	"io"
	"math/rand"
	"net"
	"sync"
	"sync/atomic"

	"github.com/sagernet/sing/common/buf"
	"github.com/sagernet/sing/common/bufio"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/ws"
	"github.com/sagernet/ws/wsutil"
)

type Writer struct {
	writer      N.ExtendedWriter
	isServer    bool
	writeAccess sync.Mutex
	closed      atomic.Bool
	// abortClose records that an outgoing frame did not complete (or its
	// control reply failed). Appending a WebSocket Close frame after a partial
	// frame would be parsed by the peer as payload of that broken frame, so
	// Close must abort the raw transport instead when this is set.
	abortClose      atomic.Bool
	closeSent       atomic.Bool
	allowCloseReply atomic.Bool
}

func NewWriter(writer io.Writer, state ws.State) *Writer {
	return &Writer{
		writer:   bufio.NewExtendedWriter(writer),
		isServer: state == ws.StateServerSide,
	}
}

func (w *Writer) state() ws.State {
	if w.isServer {
		return ws.StateServerSide
	}
	return ws.StateClientSide
}

// WriteMessage writes one complete masked (client) or unmasked (server) binary
// frame. WebSocket control responses, data frames and the close frame all share
// writeAccess, so a frame written as a header Write followed by a payload Write
// cannot be interleaved by another writer.
func (w *Writer) WriteMessage(p []byte) (int, error) {
	w.writeAccess.Lock()
	defer w.writeAccess.Unlock()
	if w.closed.Load() {
		return 0, net.ErrClosed
	}
	if err := wrapWsError(wsutil.WriteMessage(w.writer, w.state(), ws.OpBinary, p)); err != nil {
		w.abortClose.Store(true)
		return 0, err
	}
	return len(p), nil
}

// WriteRaw writes pre-encoded WebSocket frame bytes (used by wsutil's control
// frame handler for pong and close responses) under the same serialization as
// ordinary data writes.
func (w *Writer) WriteRaw(p []byte) (int, error) {
	w.writeAccess.Lock()
	defer w.writeAccess.Unlock()
	if w.closed.Load() {
		// aborted output has an unknown frame boundary: a late control reply
		// must not be appended as payload of that broken frame.
		if w.abortClose.Load() || !w.allowCloseReply.CompareAndSwap(true, false) {
			return 0, net.ErrClosed
		}
	}
	n, err := w.writer.Write(p)
	if err != nil {
		w.abortClose.Store(true)
	}
	return n, err
}

type rawFrameWriter struct {
	writer *Writer
}

func (w rawFrameWriter) Write(p []byte) (int, error) {
	return w.writer.WriteRaw(p)
}

func (w *Writer) WriteBuffer(buffer *buf.Buffer) error {
	w.writeAccess.Lock()
	defer w.writeAccess.Unlock()
	if w.closed.Load() {
		buffer.Release()
		return net.ErrClosed
	}
	var payloadBitLength int
	dataLen := buffer.Len()
	data := buffer.Bytes()
	if dataLen < 126 {
		payloadBitLength = 1
	} else if dataLen < 65536 {
		payloadBitLength = 3
	} else {
		payloadBitLength = 9
	}

	var headerLen int
	headerLen += 1 // FIN / RSV / OPCODE
	headerLen += payloadBitLength
	if !w.isServer {
		headerLen += 4 // MASK KEY
	}

	header := buffer.ExtendHeader(headerLen)
	header[0] = byte(ws.OpBinary) | 0x80
	if w.isServer {
		header[1] = 0
	} else {
		header[1] = 1 << 7
	}

	if dataLen < 126 {
		header[1] |= byte(dataLen)
	} else if dataLen < 65536 {
		header[1] |= 126
		binary.BigEndian.PutUint16(header[2:], uint16(dataLen))
	} else {
		header[1] |= 127
		binary.BigEndian.PutUint64(header[2:], uint64(dataLen))
	}

	if !w.isServer {
		maskKey := rand.Uint32()
		binary.BigEndian.PutUint32(header[1+payloadBitLength:], maskKey)
		ws.Cipher(data, [4]byte(header[1+payloadBitLength:]), 0)
	}

	err := wrapWsError(w.writer.WriteBuffer(buffer))
	if err != nil {
		w.abortClose.Store(true)
	}
	return err
}

func (w *Writer) FrontHeadroom() int {
	return 14
}
