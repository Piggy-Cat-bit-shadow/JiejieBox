package http

// A refused request must say why, and the refactor that made it possible must not lose anything.
//
// # The defect
//
// The HTTP-version rejection in `ServeConnection` wrote a hardcoded string with `Content-Length: 0`.
// Every other rejection path went through `writeReject`, which sent a status and no body at all. A
// client, a browser or an operator reading a capture therefore saw a bare 4xx/5xx, which is
// indistinguishable from a broken proxy.
//
// Making `writeReject` a free function let the version rejection use it too - there is no `serverConn`
// yet at that point, because the request was never parsed far enough to build one.

import (
	"bytes"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// captureConn records what is written to it; writeReject only writes.
type captureConn struct {
	bytes.Buffer
}

func (c *captureConn) Read([]byte) (int, error)         { return 0, io.EOF }
func (c *captureConn) Close() error                     { return nil }
func (c *captureConn) LocalAddr() net.Addr              { return &net.TCPAddr{} }
func (c *captureConn) RemoteAddr() net.Addr             { return &net.TCPAddr{} }
func (c *captureConn) SetDeadline(time.Time) error      { return nil }
func (c *captureConn) SetReadDeadline(time.Time) error  { return nil }
func (c *captureConn) SetWriteDeadline(time.Time) error { return nil }

func TestARejectionCarriesItsReason(t *testing.T) {
	conn := &captureConn{}
	require.NoError(t, writeReject(conn, nil, http.StatusHTTPVersionNotSupported, nil, false))

	raw := conn.String()
	head, body, found := strings.Cut(raw, "\r\n\r\n")
	require.True(t, found, "the response must have a header terminator")

	require.True(t, strings.HasPrefix(head, "HTTP/1.1 505"), "status line: %q", head)
	require.Contains(t, strings.ToLower(head), "content-type: text/plain; charset=utf-8",
		"the body is text, and saying so is what lets a client show it")
	require.Equal(t, http.StatusText(http.StatusHTTPVersionNotSupported)+"\n", body,
		"the body is the status text, so a capture explains itself")

	// A body with the wrong length truncates or hangs the client, so the two must agree.
	require.Contains(t, strings.ToLower(head), "content-length: "+strconv.Itoa(len(body)))
}

func TestTheRefactorKeptTheAuthenticationHeaders(t *testing.T) {
	// 407 and 401 are the two rejections that carry challenge headers. Converting the method to a
	// function moved the call sites; this pins that the headers still reach the wire.
	request, requestErr := http.NewRequest("GET", "http://example.com/", nil)
	require.NoError(t, requestErr)

	conn := &captureConn{}
	require.NoError(t, writeReject(conn, request, http.StatusProxyAuthRequired, nil, false))
	head, _, _ := strings.Cut(conn.String(), "\r\n\r\n")
	require.Contains(t, strings.ToLower(head), "proxy-authenticate: basic realm=")

	conn.Reset()
	require.NoError(t, writeReject(conn, request, http.StatusUnauthorized, nil, false))
	head, _, _ = strings.Cut(conn.String(), "\r\n\r\n")
	require.Contains(t, strings.ToLower(head), "www-authenticate: basic realm=")
}
