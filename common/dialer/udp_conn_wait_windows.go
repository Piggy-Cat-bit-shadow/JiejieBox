//go:build windows

package dialer

import (
	"io"
	"os"
	"syscall"

	"github.com/sagernet/sing/common/buf"
	E "github.com/sagernet/sing/common/exceptions"
	N "github.com/sagernet/sing/common/network"

	"golang.org/x/sys/windows"
)

var (
	_ N.ReadWaitCreator           = (*udpConn)(nil)
	_ N.VectorisedReadWaitCreator = (*udpConn)(nil)
	_ N.ReadWaiter                = (*udpConnReadWaiter)(nil)
)

// udpConnReadWaiter is the Windows connected-UDP waiter used by CopyPacket.
//
// sing's generic Windows syscall read waiter treats a successful recv returning
// zero bytes as io.EOF. On a UDP socket that result is a LEGAL zero-length
// datagram; only an actual socket error is EOF/closed. The generic POSIX waiter
// already distinguishes this case, and udpConn.Read (the non-waiter path) already
// preserves it. Keep the same raw-read fast path here without the incorrect
// zero-byte EOF classification.
type udpConnReadWaiter struct {
	rawConn  syscall.RawConn
	options  N.ReadWaitOptions
	readErr  error
	readFunc func(fd uintptr) bool
	hasData  bool
	buffer   *buf.Buffer
}

func (c *udpConn) CreateReadWaiter() (N.ReadWaiter, bool) {
	return &udpConnReadWaiter{rawConn: c.rawConn}, true
}

// Refuse the vectorised raw waiter as well: it has the same zero-byte EOF
// classification and would bypass CreateReadWaiter's corrected path. Returning
// false makes callers fall back to the normal single-buffer copy path.
func (c *udpConn) CreateVectorisedReadWaiter() (N.VectorisedReadWaiter, bool) {
	return nil, false
}

func (w *udpConnReadWaiter) InitializeReadWaiter(options N.ReadWaitOptions) (needCopy bool) {
	w.options = options
	w.readFunc = func(fd uintptr) (done bool) {
		if !w.hasData {
			w.hasData = true
			// As in sing's waiter, returning false once asks the runtime poller to
			// wait for readiness without a blocking system-thread recv.
			return false
		}
		w.hasData = false
		w.readErr = nil
		buffer := w.options.NewBuffer()
		readN, _, readErr := windows.Recvfrom(windows.Handle(fd), buffer.FreeBytes(), 0)
		w.readErr = readErr
		if readErr != nil {
			buffer.Release()
			if readErr == windows.WSAEWOULDBLOCK {
				return false
			}
			return true
		}
		if readN > 0 {
			buffer.Truncate(readN)
		}
		// readN == 0 is a delivered empty datagram. Keep the buffer and return it
		// to the caller; do not convert it into io.EOF.
		w.options.PostReturn(buffer)
		w.buffer = buffer
		return true
	}
	return false
}

func (w *udpConnReadWaiter) WaitReadBuffer() (buffer *buf.Buffer, err error) {
	if w.readFunc == nil {
		return nil, os.ErrInvalid
	}
	w.buffer = nil
	err = w.rawConn.Read(w.readFunc)
	if err != nil {
		return nil, err
	}
	if w.readErr != nil {
		return nil, E.Cause(w.readErr, "raw read")
	}
	buffer = w.buffer
	w.buffer = nil
	if buffer == nil {
		return nil, io.EOF
	}
	return buffer, nil
}
