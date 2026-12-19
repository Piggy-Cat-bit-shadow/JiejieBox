//go:build with_utls

package tls

// uTLS keeps the greeting it sent and the key-share private keys for the life
// of the connection. After a TLS 1.3 handshake nothing in the library reads
// them again: the record keys live on Conn's half connections, KeyUpdate
// derives from those, and NewSessionTicket reads Conn.resumptionSecret.
//
// This file is the client-side half of releasing them:
//
//   - lxUTLSConn replaces the upstream ALPN wrapper, which rebuilt the
//     ClientHello on EVERY HandshakeContext call. After a release that rebuild
//     would come from a nil ClientHello. The ALPN override is needed exactly
//     once - it substitutes the preset's protocol list for the caller's - so it
//     happens in the first HandshakeContext and a later call goes to the UConn
//     fast path (isHandshakeComplete, no rebuild).
//   - releaseHandshakeState is the one call site of the fork's
//     ReleaseHandshakeState. The release itself belongs to the dependency that
//     owns the fields (u_conn_release_lx.go there); the interface check keeps
//     the core compiling and working if the fork is ever replaced by
//     metacubex/utls, at the cost of the ~3 KiB the private holders add.
//
// An implicit handshake from Read/Write also goes through HandshakeContext:
// lxUTLSConn overrides the promoted UConn.Read/Write so a caller that uses the
// CONN returned by Config.Client without calling HandshakeContext first still
// gets the ALPN override and the release. Both in-tree entries into Client -
// aTLS.ClientHandshake and ECHClientConfig - call HandshakeContext directly.
// A completed handshake sets the atomic fast path below: steady-state Read and
// Write then only load one atomic.Bool and delegate to UConn, without taking
// the handshake mutex or re-running the idempotent release. The explicit
// HandshakeContext fast path is limited to TLS 1.3: TLS 1.2 can renegotiate and
// must keep synchronizing on UConn's handshake mutex and returning its cached
// handshake error.

import (
	"context"
	"sync"
	"sync/atomic"

	utls "github.com/metacubex/utls"
)

type lxUTLSConn struct {
	utlsALPNWrapper
	nextProtos         []string
	alpnApplied        bool
	access             sync.Mutex
	handshakeDone      atomic.Bool
	handshakeDoneTLS13 atomic.Bool
}

func newLXUTLSConn(uConn *utls.UConn, nextProtos []string) *lxUTLSConn {
	return &lxUTLSConn{
		utlsALPNWrapper: utlsALPNWrapper{utlsConnWrapper: utlsConnWrapper{uConn}},
		nextProtos:      nextProtos,
	}
}

// HandshakeContext applies the ALPN override once, handshakes, and releases the
// handshake state only after a success.
//
// A failed handshake keeps the state: the cached handshake error is returned to
// a retry, and REALITY's camouflage fallback runs on a connection whose
// handshake succeeded but whose authentication did not - that path is handled in
// reality_client.go, not here.
func (c *lxUTLSConn) HandshakeContext(ctx context.Context) error {
	if c.handshakeDoneTLS13.Load() {
		return nil
	}
	c.access.Lock()
	defer c.access.Unlock()
	if c.handshakeDoneTLS13.Load() {
		return nil
	}
	if !c.alpnApplied && len(c.nextProtos) > 0 {
		// A failed build leaves the flag unset, so a retry rebuilds as upstream.
		err := lxApplyALPN(c.UConn, c.nextProtos)
		if err != nil {
			return err
		}
		c.alpnApplied = true
	}
	err := c.UConn.HandshakeContext(ctx)
	if err != nil {
		return err
	}
	releaseHandshakeState(c.UConn)
	// Publish only after the release completed so a Read/Write that observes
	// true can safely delegate without serializing on the handshake lock.
	tls13 := c.UConn.ConnectionState().Version == utls.VersionTLS13
	c.handshakeDone.Store(true)
	if tls13 {
		c.handshakeDoneTLS13.Store(true)
	}
	return nil
}

// Read and Write preserve UConn's implicit-handshake contract (a non-empty Read
// or Write before HandshakeContext runs the handshake first) while routing it
// through this wrapper's one-shot ALPN override and post-handshake release.
// Without these overrides the promoted UConn methods bypassed both.
func (c *lxUTLSConn) Read(buffer []byte) (int, error) {
	if !c.handshakeDone.Load() {
		if err := c.HandshakeContext(context.Background()); err != nil {
			return 0, err
		}
	}
	return c.UConn.Read(buffer)
}

func (c *lxUTLSConn) Write(buffer []byte) (int, error) {
	if !c.handshakeDone.Load() {
		if err := c.HandshakeContext(context.Background()); err != nil {
			return 0, err
		}
	}
	return c.UConn.Write(buffer)
}

// lxApplyALPN builds the ClientHello and rewrites every extension that names
// the offered protocols: ALPN itself and the ALPS application_settings
// extensions. uTLS ignores Config.NextProtos for presets, and a narrowed ALPN
// list that leaves ALPS naming h2 would give the server two contradictory
// statements in the same ClientHello. This mirrors the upstream
// utlsALPNWrapper path, reachable once before the one-shot state is released.
func lxApplyALPN(uConn *utls.UConn, nextProtos []string) error {
	err := uConn.BuildHandshakeState()
	if err != nil {
		return err
	}
	uConn.Extensions = filterALPSAwareExtensions(uConn.Extensions, nextProtos)
	return uConn.BuildHandshakeState()
}

// releaseHandshakeState drops the state of a completed TLS 1.3 connection.
//
// TLS 1.2 keeps it: uTLS converts a bare renegotiation into a new client
// handshake and rebuilds the hello, and every browser preset enables
// renegotiation through renegotiation_info - so the guard is the negotiated
// version, not Config.Renegotiation. TLS 1.3 has no renegotiation.
//
// Idempotent; no synchronization of its own, because it runs in the goroutine
// that just completed the handshake and the connection has not been handed to
// another owner yet.
func releaseHandshakeState(uConn *utls.UConn) {
	if uConn.ConnectionState().Version != utls.VersionTLS13 {
		return
	}
	if releaser, isReleaser := any(uConn).(interface{ ReleaseHandshakeState() }); isReleaser {
		releaser.ReleaseHandshakeState()
		return
	}
	// Fallback for a build against metacubex/utls without this fork's method:
	// the exported holders those are the bulk of the retention.
	uConn.HandshakeState.Hello = nil
	uConn.HandshakeState.ServerHello = nil
	uConn.HandshakeState.State13 = utls.TLS13OnlyState{}
	uConn.Extensions = nil
}
