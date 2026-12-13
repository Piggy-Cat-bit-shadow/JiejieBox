//go:build go1.27 && !http2legacy && badlinkname && tfogo_checklinkname0 && http2stdlibwrap

// This file is the opt-in Go 1.27 stdlib HTTP/2 wrap. It is NOT in the shipped
// profile's compile set: every release tag file pins http2legacy, and this file
// additionally requires tfogo_checklinkname0 and http2stdlibwrap (see the build
// constraint above this comment). client_h2_legacy.go is what the product builds.
//
// Upstream 34d3ba888 fixed two traps in its own stdlib-wrap revision:
//
//  1. It called net/http.(*Transport).http2NewClientConn on an h1 transport that
//     had never run onceSetNextProtoDefaults, so the call failed with "does not
//     support HTTP/2". Upstream now calls net/http/internal/http2_test's
//     transportFromH1Transport first. The code below does not open-code that
//     path: it uses the public x/net Transport.NewClientConn, and that call
//     (transport_wrap.go newUserClientConn -> http.Transport.NewClientConn)
//     runs the initialization itself. Nothing to port.
//  2. Its roundTrip manually released the reservation when the peer lacked
//     extended CONNECT. That manual release is gone upstream because
//     net/http/internal/http2 clientStream.cleanupWriteRequest releases the
//     reservation when the stream was never created (cs.ID == 0) - which is
//     exactly the extended-CONNECT-not-supported path. The roundTrip below has
//     no manual release for the same reason: the transport owns it, and a second
//     Release would be a no-op at best.
//
// Keep that shape when this path is selected: re-adding either workaround is a
// regression, not a port.

package http

import (
	"net"
	"net/http"
	"unsafe"

	"golang.org/x/net/http2"
)

type http2ClientConn struct {
	*http.ClientConn
}

func newHTTP2ClientConn(transport *http2.Transport, conn net.Conn) (*http2ClientConn, error) {
	clientConn, err := transport.NewClientConn(conn)
	if err != nil {
		return nil, err
	}
	return &http2ClientConn{ClientConn: *(**http.ClientConn)(unsafe.Pointer(clientConn))}, nil
}

func (c *http2ClientConn) isClosed() bool {
	return c.Err() != nil
}

// draining reports that the peer retired this connection. The stdlib-wrap profile exposes no
// GOAWAY state through http.ClientConn, so it cannot answer; the product's retry-once path is what
// keeps a dispatch on a just-retired connection from failing there, and this profile is not in any
// shipped tag set (client_h2_legacy.go is what the product builds).
func (c *http2ClientConn) draining() bool {
	return false
}

// idle reports that the connection carries no stream. It is the only safe condition for the
// ordinary HTTP/2 pool trim: this pool has no session provenance, so active work must never be
// disturbed.
func (c *http2ClientConn) idle() bool {
	return c.InFlight() == 0
}

func (c *http2ClientConn) reserveNewRequest() bool {
	return c.Reserve() == nil
}

func (c *http2ClientConn) roundTrip(request *http.Request) (*http.Response, error) {
	if request.Header.Get(":protocol") == "" {
		return c.ClientConn.RoundTrip(request)
	}
	internalClientConn := (*[2]unsafe.Pointer)(unsafe.Pointer(c.ClientConn))[1]
	return http2RoundTrip(request, func(clientRequest unsafe.Pointer) (unsafe.Pointer, error) {
		return netHTTPClientConnRoundTrip(internalClientConn, clientRequest)
	})
}

//go:linkname http2RoundTrip net/http.http2RoundTrip
func http2RoundTrip(request *http.Request, roundTrip func(clientRequest unsafe.Pointer) (unsafe.Pointer, error)) (*http.Response, error)

//go:linkname netHTTPClientConnRoundTrip net/http/internal/http2.NetHTTPClientConn.RoundTrip
func netHTTPClientConnRoundTrip(clientConn unsafe.Pointer, clientRequest unsafe.Pointer) (unsafe.Pointer, error)
