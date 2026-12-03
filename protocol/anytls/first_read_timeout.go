package anytls

import (
	"net"
	"sync"
	"time"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing/common/tls"
)

// firstReadTimeoutConn bounds the unauthenticated prologue read after the TLS
// handshake, then gets out of the way completely.
//
// Why this exists: sing-anytls reads the AnyTLS prologue with a single
// ReadOnceFrom (see Service.handleConnection in sing-anytls). That read carries
// no deadline of its own. An attacker can therefore complete the TLS handshake
// and then send nothing at all -- neither an AnyTLS password nor an HTTP
// fallback payload -- and hold the file descriptor, the goroutine, the completed
// TLS state and the connection buffers open indefinitely. Repeated cheaply, that
// exhausts a 1 GiB host.
//
// The timeout reuses the existing pre-authentication budget C.TCPTimeout (15s)
// rather than adding another configuration knob: "how long may an
// unauthenticated peer stay silent" is exactly the question that constant
// already answers elsewhere in this codebase.
//
// The deadline bounds the whole pending-decision state, not the first delivery:
//
//   - A Read that returns fewer than the 32-byte AnyTLS password is a delivery
//     boundary, not protocol identity. The wrapper keeps reading under the ONE
//     fixed deadline installed at creation and returns as soon as 32 bytes are
//     in hand, at which point sing-anytls decides between the AnyTLS session and
//     the fallback path. The deadline is never renewed per fragment, so the wait
//     is bounded no matter how the peer chops the prologue.
//   - A complete prologue that does not match the password falls back
//     immediately, as before: the wrapper has nothing left to decide.
//   - If the deadline expires with a partial prologue, the bytes read so far are
//     returned as a successful read (so sing-anytls hands them to the fallback)
//     and the probe deadline is cleared first, so the fallback's own reads are
//     not governed by the expired pre-authentication budget. A zero-byte
//     timeout still surfaces as an error and closes the connection.
//   - After the decision the deadline is cleared and every later Read is a plain
//     pass-through, so a legitimate AnyTLS session -- and a legitimate slow
//     fallback backend -- is unaffected.
//
// The wrapper deliberately PRESERVES the tls.Conn interface. protocol/anytls's
// fallbackConnection reads ConnectionState().NegotiatedProtocol off the
// connection to route fallback_for_alpn; hiding the tls.Conn behind a bare
// net.Conn silently broke that routing and sent every client to the default
// backend. Embedding the original connection interface keeps the type
// assertion working, and common.Cast[tls.Conn] additionally unwraps through
// NetConn().
// firstReadTimeoutConn is the TLS-preserving flavour. It embeds tls.Conn so the
// fallback path's type assertion keeps working.
type firstReadTimeoutConn struct {
	tls.Conn

	// accessed guards the one-shot state. Read and the clear path can be called
	// from different goroutines (the handler goroutine and onClose), so the
	// state is synchronized rather than assumed single-threaded.
	accessed sync.Mutex
	// pending is true while the pending-decision state (and its fixed deadline)
	// is still armed.
	pending bool
}

// anytlsPrologueLen is the number of bytes sing-anytls consumes before it can
// decide between an AnyTLS session and a fallback client: the SHA-256 password
// it reads with buffer.ReadBytes(passwordLen). The wrapper has to collect this
// many bytes because a single Read's length does not decide protocol identity.
const anytlsPrologueLen = 32

// newFirstReadTimeoutConn arms a one-shot read deadline on conn. The deadline is
// installed immediately, because the first Read may happen before the caller has
// a chance to do anything else. A non-positive timeout returns conn untouched.
func newFirstReadTimeoutConn(conn net.Conn, timeout time.Duration) net.Conn {
	if timeout <= 0 {
		return conn
	}
	// Only a connection that actually went through sing-box's TLS layer is
	// wrapped: that is the one sing-anytls reads the unauthenticated prologue
	// from, and it is the one whose TLS interface must survive wrapping.
	if tlsConn, isTLS := conn.(tls.Conn); isTLS {
		return newFirstReadTimeoutTLSConn(tlsConn, timeout)
	}
	return conn
}

// Read collects the prologue while the pending-decision state is armed, then
// passes through to the wrapped connection.
//
// A read buffer smaller than the prologue cannot hold the decision, so it keeps
// the historical single-read behaviour; sing-anytls always supplies a packet
// buffer far larger than 32 bytes.
func (c *firstReadTimeoutConn) Read(p []byte) (int, error) {
	if !c.probeArmed() || len(p) < anytlsPrologueLen {
		n, err := c.Conn.Read(p)
		if n > 0 {
			c.clearDeadlineOnce()
		}
		return n, err
	}
	return c.readPrologue(p)
}

// readPrologue accumulates at least anytlsPrologueLen bytes under the fixed
// deadline installed at creation. It returns the bytes and clears the deadline
// as soon as the prologue is complete, or hands a partial prologue over to the
// caller (which routes it to fallback) when the deadline fires: the handoff
// returns a nil error so sing-anytls's ReadOnceFrom treats it as a successful
// read rather than closing the connection.
func (c *firstReadTimeoutConn) readPrologue(p []byte) (int, error) {
	total := 0
	for total < anytlsPrologueLen {
		n, err := c.Conn.Read(p[total:])
		total += n
		if err != nil {
			// The deadline is fixed and not renewed per fragment. Whatever
			// arrived before it fired is still a valid prologue prefix and the
			// connection is still handoverable, so clear the probe deadline and
			// let sing-anytls hand the bytes to fallback. With zero bytes this
			// stays an error (and the connection is closed), as before.
			c.clearDeadlineOnce()
			if total > 0 {
				return total, nil
			}
			return 0, err
		}
		if total >= anytlsPrologueLen {
			// Collected: decide now. The deadline must not linger into the
			// authenticated session or the fallback backend.
			c.clearDeadlineOnce()
			return total, nil
		}
	}
	c.clearDeadlineOnce()
	return total, nil
}

// probeArmed reports whether the pending-decision state is still active.
func (c *firstReadTimeoutConn) probeArmed() bool {
	c.accessed.Lock()
	defer c.accessed.Unlock()
	return c.pending
}

// clearDeadlineOnce removes the read deadline at most once. A failure to clear
// it is not fatal (the peer already sent data), so the error is ignored.
func (c *firstReadTimeoutConn) clearDeadlineOnce() {
	c.accessed.Lock()
	defer c.accessed.Unlock()
	if !c.pending {
		return
	}
	c.pending = false
	_ = c.Conn.SetReadDeadline(time.Time{})
}

// firstReadDeadlineArmed reports whether the one-shot deadline is still pending.
// It exists for tests.
func (c *firstReadTimeoutConn) firstReadDeadlineArmed() bool {
	c.accessed.Lock()
	defer c.accessed.Unlock()
	return c.pending
}

// defaultPreAuthTimeout is the pre-authentication budget used by the inbound. It
// is C.TCPTimeout so this fix introduces no new tunable.
func defaultPreAuthTimeout() time.Duration {
	return C.TCPTimeout
}

// newFirstReadTimeoutTLSConn is the tls.Conn flavour, used for the connection a
// TLS handshake produced. Keeping the TLS interface is required: fallback_for_alpn
// routing type-asserts the connection to tls.Conn.
func newFirstReadTimeoutTLSConn(conn tls.Conn, timeout time.Duration) tls.Conn {
	if timeout <= 0 {
		return conn
	}
	if err := conn.SetReadDeadline(time.Now().Add(timeout)); err != nil {
		return conn
	}
	return &firstReadTimeoutConn{
		Conn:    conn,
		pending: true,
	}
}

// compile-time proof that each wrapper still satisfies the interfaces the
// fallback path relies on.
var (
	_ net.Conn = (*firstReadTimeoutConn)(nil)
	// The TLS interface must survive wrapping, because fallback_for_alpn routing
	// type-asserts the connection to tls.Conn.
	_ tls.Conn = (*firstReadTimeoutConn)(nil)
)
