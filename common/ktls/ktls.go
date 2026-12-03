//go:build linux && go1.25 && badlinkname

package ktls

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"os"
	"syscall"

	"github.com/sagernet/sing-box/common/badtls"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"
	N "github.com/sagernet/sing/common/network"
	aTLS "github.com/sagernet/sing/common/tls"

	"golang.org/x/sys/unix"
)

type Conn struct {
	aTLS.Conn
	ctx             context.Context
	logger          logger.ContextLogger
	conn            net.Conn
	rawConn         *badtls.RawConn
	syscallConn     syscall.Conn
	rawSyscallConn  syscall.RawConn
	readWaitOptions N.ReadWaitOptions
	kernelTx        bool
	kernelRx        bool
	pendingRxSplice bool
	// pendingReadErr defers the error that follows already-read application data by one
	// WaitReadBuffer call. The data has already been read into the caller's buffer; returning
	// (nil, err) there would drop it. Read (the slow path) returns (n, err) for any record-read
	// error after data - close-notify EOF and non-EOF alerts/decrypt failures alike - so the
	// waiter returns the data now and the same error on the next call.
	pendingReadErr error
	// drainingBufferedInput is set only while NewConn consumes the records crypto/tls already
	// read into rawInput. In that phase readFromUntil must not read ahead: see NewConn.
	drainingBufferedInput bool
}

func NewConn(ctx context.Context, logger logger.ContextLogger, conn aTLS.Conn, txOffload, rxOffload bool) (aTLS.Conn, error) {
	err := Load()
	if err != nil {
		return nil, err
	}
	syscallConn, isSyscallConn := N.CastReader[interface {
		io.Reader
		syscall.Conn
	}](conn.NetConn())
	if !isSyscallConn {
		return nil, os.ErrInvalid
	}
	rawSyscallConn, err := syscallConn.SyscallConn()
	if err != nil {
		return nil, err
	}
	rawConn, err := badtls.NewRawConn(conn)
	if err != nil {
		return nil, err
	}
	if *rawConn.Vers != tls.VersionTLS13 {
		return nil, os.ErrInvalid
	}
	kConn := &Conn{
		Conn:           conn,
		ctx:            ctx,
		logger:         logger,
		conn:           conn.NetConn(),
		rawConn:        rawConn,
		syscallConn:    syscallConn,
		rawSyscallConn: rawSyscallConn,
	}
	// The handshake can read ahead past the record that completed it. Whatever is in rawInput
	// belongs to this connection but is no longer in the kernel socket, so it must be consumed
	// here before TCP_ULP/TLS_RX are installed: once the kernel owns record framing it starts at
	// the socket position, and any record left in this userspace buffer would be lost (and would
	// also desynchronise the kernel's record sequence number). Records are consumed through this
	// connection's own record layer with readFromUntil in exact mode, which leaves rawInput at a
	// record boundary instead of pulling the peer's later stream into setup.
	kConn.drainingBufferedInput = true
	var earlyInput bytes.Buffer
	for rawConn.RawInput.Len() > 0 {
		err = kConn.readRecord()
		if err != nil {
			return nil, err
		}
		for rawConn.Hand.Len() > 0 {
			err = rawConn.HandlePostHandshakeMessage()
			if err != nil {
				return nil, E.Cause(err, "handle post-handshake messages")
			}
		}
		if rawConn.Input.Len() > 0 {
			// readRecord points input at rawInput's backing array. Copy now: the next record read
			// reuses that buffer. The plaintext is put back after the drain so the normal read
			// paths deliver it ahead of anything the kernel decrypts, whether or not RX is offloaded.
			_, err = rawConn.Input.WriteTo(&earlyInput)
			if err != nil {
				return nil, err
			}
		}
	}
	kConn.drainingBufferedInput = false
	if earlyInput.Len() > 0 {
		rawConn.Input.Reset(earlyInput.Bytes())
	}
	err = kConn.setupKernel(txOffload, rxOffload)
	if err != nil {
		return nil, err
	}
	return kConn, nil
}

func (c *Conn) Upstream() any {
	return c.Conn
}

func (c *Conn) SyscallConnForRead() syscall.RawConn {
	if !c.kernelRx {
		return nil
	}
	if !*c.rawConn.IsClient {
		// Warn, not Debug, and the REASON is part of the message.
		//
		// kTLS RX splice is client-only. On a server this returns nil, the copy engine falls back to
		// the userspace path, and the kernel_rx the operator paid for does nothing - but the only
		// thing they were told is the generic "enabling kTLS RX will definitely reduce performance"
		// warning, which describes the option as merely slow rather than INERT here. An engineer
		// profiling a server would go looking for the wrong problem.
		//
		// The same message used to be logged at Debug, which is off in production, so the actual
		// reason was invisible precisely when it mattered.
		c.logger.WarnContext(c.ctx, "ktls: RX splice was requested but is unavailable on the server "+
			"side, since it causes an unknown failure; falling back to userspace copy. The RX SPLICE is "+
			"client-only, so this server connection will not read through splice")
		return nil
	}
	if c.rawConn.Input.Len() > 0 {
		// Records the handshake read ahead are already decrypted into this userspace buffer (see
		// NewConn). Handing the socket fd to the splice engine now would let it deliver later
		// kernel-decrypted records before those bytes, so it must take the userspace path until the
		// buffer is drained. This is a performance fallback on a connection that already carries
		// pre-setup application data, not a kernel-offload refusal.
		c.logger.DebugContext(c.ctx, "ktls: RX splice deferred while pre-setup application data is buffered")
		return nil
	}
	c.logger.DebugContext(c.ctx, "ktls: RX splice requested")
	return c.rawSyscallConn
}

func (c *Conn) HandleSyscallReadError(inputErr error) ([]byte, error) {
	if errors.Is(inputErr, unix.EINVAL) {
		c.pendingRxSplice = true
		err := c.readRecord()
		if err != nil {
			return nil, E.Cause(err, "ktls: handle non-application-data record")
		}
		// readRecord parses a handshake record and appends it to Hand rather than consuming it.
		// This is the splice path's only opportunity to apply a TLS 1.3 KeyUpdate (resetupRX); the
		// other three record-read sites already drain Hand, and skipping it here leaves the kernel
		// on the old RX key, so the next application record fails with EBADMSG.
		for c.rawConn.Hand.Len() > 0 {
			err = c.rawConn.HandlePostHandshakeMessage()
			if err != nil {
				return nil, E.Cause(err, "ktls: handle post-handshake messages")
			}
		}
		var input bytes.Buffer
		if c.rawConn.Input.Len() > 0 {
			_, err = c.rawConn.Input.WriteTo(&input)
			if err != nil {
				return nil, err
			}
		}
		return input.Bytes(), nil
	} else if errors.Is(inputErr, unix.EBADMSG) {
		return nil, c.rawConn.In.SetErrorLocked(c.sendAlert(alertBadRecordMAC))
	} else {
		return nil, E.Cause(inputErr, "ktls: unexpected errno")
	}
}

func (c *Conn) SyscallConnForWrite() syscall.RawConn {
	if !c.kernelTx {
		return nil
	}
	c.logger.DebugContext(c.ctx, "ktls: TX splice requested")
	return c.rawSyscallConn
}
