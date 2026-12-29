package http

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/httpclient"
	"github.com/sagernet/sing-box/option"
	M "github.com/sagernet/sing/common/metadata"

	"github.com/stretchr/testify/require"
	"golang.org/x/net/http2"
)

// # Unread-body Close is bounded
//
// A peer that stops reading can park the HTTP/2 request-body writer while it holds cc.wmu. Older
// x/net/http2 response-body Close also returned buffered connection-level flow-control credit
// synchronously under cc.wmu, so Close itself could wait indefinitely behind that writer. The
// consumed M15 owner fork of real v0.63.0 queues unread credit to one ClientConn worker outside
// Close. This test establishes unread payload plus a blocked writer, requires stream Close to
// return promptly without closing the shared socket, then releases the peer and verifies the
// blocked writer is released. Fatal worker errors remain the upstream ClientConn's responsibility.

// unreadH2Conn is the server half of an HTTP/2 connection that answers one CONNECT, delivers one
// DATA frame's worth of tunnel payload, proves the client buffered it, and then stops reading.
//
// The proof is a PING: the client's read loop processes frames in order, so the PING ACK can only
// be written after the DATA frame ahead of it is already in the response body's pipe. Waiting for
// that ACK is what makes "there is unread body here" deterministic rather than a sleep.
type unreadH2Conn struct {
	readCh  chan []byte
	readBuf bytes.Buffer

	writeCh      chan []byte
	drainStopped chan struct{}
	blockedWrite chan struct{}
	blockOnce    sync.Once

	dataDelivered chan struct{}
	deliveredOnce sync.Once

	closed    chan struct{}
	closeOnce sync.Once

	framesRead  atomic.Int64
	typeAccess  sync.Mutex
	types       []string
	countErrors []string
}

func (c *unreadH2Conn) recordType(name string) {
	c.typeAccess.Lock()
	c.types = append(c.types, name)
	c.typeAccess.Unlock()
}

func (c *unreadH2Conn) frameTypes() []string {
	c.typeAccess.Lock()
	defer c.typeAccess.Unlock()
	return append([]string(nil), c.types...)
}

func frameIsAck(frame http2.Frame) bool {
	switch typed := frame.(type) {
	case *http2.PingFrame:
		return typed.IsAck()
	case *http2.SettingsFrame:
		return typed.IsAck()
	default:
		return false
	}
}

func newUnreadH2Conn() *unreadH2Conn {
	conn := &unreadH2Conn{
		readCh:        make(chan []byte, 8),
		writeCh:       make(chan []byte),
		drainStopped:  make(chan struct{}),
		blockedWrite:  make(chan struct{}),
		dataDelivered: make(chan struct{}),
		closed:        make(chan struct{}),
	}
	conn.readCh <- serverSettingsFrame()
	return conn
}

func (c *unreadH2Conn) serve() {
	reader := &h2ChanReader{source: c.writeCh}
	preface := make([]byte, len(http2.ClientPreface))
	if _, err := io.ReadFull(reader, preface); err != nil {
		return
	}
	framer := http2.NewFramer(io.Discard, reader)
	for {
		frame, err := framer.ReadFrame()
		if err != nil {
			return
		}
		c.framesRead.Add(1)
		c.recordType(fmt.Sprintf("%T ack=%v", frame, frameIsAck(frame)))
		switch typed := frame.(type) {
		case *http2.HeadersFrame:
			// The CONNECT. Answer it, then push tunnel payload the client will never read, then
			// ask for an ACK so the test can be sure the payload is buffered.
			c.readCh <- statusOKHeadersFrame()
			c.readCh <- unreadDataFrame()
			c.readCh <- pingFrame()
		case *http2.PingFrame:
			if typed.IsAck() {
				c.deliveredOnce.Do(func() { close(c.dataDelivered) })
			}
		case *http2.DataFrame:
			// The client started writing tunnel payload. Stop draining, which is the TCP-level
			// picture of a peer whose receive window has closed.
			close(c.drainStopped)
			return
		}
	}
}

func (c *unreadH2Conn) Read(p []byte) (int, error) {
	if c.readBuf.Len() > 0 {
		return c.readBuf.Read(p)
	}
	select {
	case data := <-c.readCh:
		c.readBuf.Write(data)
		return c.readBuf.Read(p)
	case <-c.closed:
		return 0, io.EOF
	}
}

func (c *unreadH2Conn) Write(p []byte) (int, error) {
	data := append([]byte(nil), p...)
	select {
	case c.writeCh <- data:
		return len(p), nil
	case <-c.drainStopped:
		c.blockOnce.Do(func() { close(c.blockedWrite) })
	case <-c.closed:
		return 0, net.ErrClosed
	}
	<-c.closed
	return 0, net.ErrClosed
}

func (c *unreadH2Conn) Close() error {
	c.closeOnce.Do(func() { close(c.closed) })
	return nil
}

func (c *unreadH2Conn) LocalAddr() net.Addr                { return h2TestAddr{} }
func (c *unreadH2Conn) RemoteAddr() net.Addr               { return h2TestAddr{} }
func (c *unreadH2Conn) SetDeadline(t time.Time) error      { return nil }
func (c *unreadH2Conn) SetReadDeadline(t time.Time) error  { return nil }
func (c *unreadH2Conn) SetWriteDeadline(t time.Time) error { return nil }

func unreadDataFrame() []byte {
	// The payload must fit one frame: the client advertises MaxReadFrameSize (16 KiB default) and
	// closes the connection with read_frame_too_large for anything larger. The size only has to be
	// non-zero for the body to have unread bytes; 8 KiB stays inside both the frame size and the
	// initial stream window.
	var frame bytes.Buffer
	err := http2.NewFramer(&frame, nil).WriteData(1, false, make([]byte, 8<<10))
	if err != nil {
		panic(err)
	}
	return frame.Bytes()
}

func pingFrame() []byte {
	var frame bytes.Buffer
	err := http2.NewFramer(&frame, nil).WritePing(false, [8]byte{1, 2, 3, 4, 5, 6, 7, 8})
	if err != nil {
		panic(err)
	}
	return frame.Bytes()
}

// TestH2TunnelCloseWithUnreadBodyIsBoundedBehindABlockedWriter verifies profile-dependent behavior.
//
// The peer sends unread DATA and stops reading while an upload occupies the HTTP/2 writer.
// On pre-1.27 Go or when the shipped profiles request http2legacy, the reviewed x/net fork
// returns response-body Close within one second without closing the shared ClientConn; once the
// peer resumes, the blocked write can finish. Go 1.27 without http2legacy selects the unpatched
// stdlib wrapper, so that profile retains the old characterization that Close stays blocked until
// the peer resumes. Both profiles still require the shared socket to remain open during the stall.
func TestH2TunnelCloseWithUnreadBodyIsBoundedBehindABlockedWriter(t *testing.T) {
	t.Parallel()

	fakeConn := newUnreadH2Conn()
	serveDone := make(chan struct{})
	go func() {
		defer close(serveDone)
		fakeConn.serve()
	}()
	t.Cleanup(func() {
		_ = fakeConn.Close()
		<-serveDone
	})

	h2Transport, err := httpclient.ConfigureHTTP2Transport(option.HTTP2Options{})
	require.NoError(t, err)
	h2Transport.CountError = func(errType string) {
		fakeConn.typeAccess.Lock()
		fakeConn.countErrors = append(fakeConn.countErrors, errType)
		fakeConn.typeAccess.Unlock()
	}
	clientConn, err := newHTTP2ClientConn(h2Transport, fakeConn)
	require.NoError(t, err)

	client := &Client{}
	destination := M.ParseSocksaddr("target.example:443")
	request := &http.Request{
		Method: http.MethodConnect,
		URL:    &url.URL{Host: destination.String()},
		Host:   destination.String(),
		Header: make(http.Header),
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	streamConn, err := client.roundTripHTTP2(ctx, clientConn, request, destination)
	require.NoError(t, err, "the CONNECT must be answered before the writer can stall")

	// The PING ACK proves the read loop already consumed the DATA frame ahead of it, so the
	// response body now holds unread bytes - the precondition for the blocking close path.
	select {
	case <-fakeConn.dataDelivered:
	case <-time.After(5 * time.Second):
		connClosed := false
		select {
		case <-fakeConn.closed:
			connClosed = true
		default:
		}
		fakeConn.typeAccess.Lock()
		countErrors := append([]string(nil), fakeConn.countErrors...)
		fakeConn.typeAccess.Unlock()
		t.Fatalf("the client never acknowledged the server PING (frames=%d connClosed=%v frames=%v countErrors=%v), so the unread-body "+
			"precondition was not established", fakeConn.framesRead.Load(), connClosed, fakeConn.frameTypes(), countErrors)
	}

	// Block a writer so it holds cc.wmu: one large write the stalled peer cannot drain.
	writeDone := make(chan error, 1)
	go func() {
		_, writeErr := streamConn.Write(make([]byte, 256<<10))
		writeDone <- writeErr
	}()
	select {
	case <-fakeConn.blockedWrite:
	case <-time.After(5 * time.Second):
		t.Fatal("the HTTP/2 writer never became blocked, so cc.wmu is not held and the reproducer " +
			"cannot demonstrate the residual")
	}

	closeDone := make(chan error, 1)
	go func() { closeDone <- streamConn.Close() }()

	if m15UnreadCloseBounded {
		select {
		case closeErr := <-closeDone:
			require.NoError(t, closeErr)
		case <-time.After(time.Second):
			t.Fatal("Close did not return promptly with unread payload and a write-blocked peer; the unread-credit path is still waiting on cc.wmu")
		}
	} else {
		select {
		case closeErr := <-closeDone:
			require.NoError(t, closeErr)
			t.Fatal("Close returned under go1.27 without http2legacy while the peer was stalled with unread bytes; the default profile is expected to use the unpatched stdlib wrapper")
		case <-time.After(time.Second):
			// Expected for the unpatched default profile: Close waits on cc.wmu until the peer resumes.
		}
	}

	// Bounded Close must not have been bought by closing the shared ClientConn/socket underneath
	// the still-running writer. The owned worker returns credit later or observes the fatal error.
	select {
	case <-fakeConn.closed:
		t.Fatal("Close closed the shared socket to unblock the response-body close")
	default:
	}

	// Release the peer: the parked request write returns an error, and the consumed x/net worker
	// can perform its normal fatal cleanup. The tunnel wrapper reports this as net.ErrClosed.
	_ = fakeConn.Close()
	if !m15UnreadCloseBounded {
		select {
		case closeErr := <-closeDone:
			require.NoError(t, closeErr)
		case <-time.After(5 * time.Second):
			t.Fatal("Close did not return after the peer released cc.wmu under the unpatched default profile")
		}
	}
	select {
	case writeErr := <-writeDone:
		require.Error(t, writeErr)
		require.True(t, errors.Is(writeErr, net.ErrClosed), "got %v", writeErr)
	case <-time.After(5 * time.Second):
		t.Fatal("the blocked writer did not observe the released peer")
	}
}
