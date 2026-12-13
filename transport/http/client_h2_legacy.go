//go:build !go1.27 || http2legacy || !badlinkname || !tfogo_checklinkname0 || !http2stdlibwrap

package http

import (
	"net"
	"net/http"

	"golang.org/x/net/http2"
)

type http2ClientConn struct {
	*http2.ClientConn
}

func newHTTP2ClientConn(transport *http2.Transport, conn net.Conn) (*http2ClientConn, error) {
	clientConn, err := transport.NewClientConn(conn)
	if err != nil {
		return nil, err
	}
	return &http2ClientConn{ClientConn: clientConn}, nil
}

func (c *http2ClientConn) isClosed() bool {
	return c.State().Closed
}

// draining reports that the peer retired this connection. New streams on it are refused, so the
// pool must not hand it out again; the streams it already carries keep running until they finish.
func (c *http2ClientConn) draining() bool {
	return c.State().Closing
}

func (c *http2ClientConn) idle() bool {
	state := c.State()
	return state.StreamsActive == 0 && state.StreamsReserved == 0 && state.StreamsPending == 0
}

func (c *http2ClientConn) reserveNewRequest() bool {
	return c.ReserveNewRequest()
}

func (c *http2ClientConn) roundTrip(request *http.Request) (*http.Response, error) {
	return c.RoundTrip(request)
}
