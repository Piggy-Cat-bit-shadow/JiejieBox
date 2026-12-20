package transport

import (
	"context"
	"errors"
	"net"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"

	mDNS "github.com/miekg/dns"
	"github.com/stretchr/testify/require"
)

// Round 22 audit: a dial that was in flight when the network reset replaced the pool state can
// still return a connection (a dialer may complete in the cancellation window or ignore its
// context). The pool rejects and closes it, but the dial-path attribution was recorded by
// trackingDial before that decision and was never removed. The rejected connection then stayed as
// a key in the NEW state's dialPaths map, retaining the socket and its step slice until the next
// reset or close.
func TestR22ResetDuringDialForgetsTheRejectedDialPath(t *testing.T) {
	var closed atomic.Int32
	pool := NewConnPool(ConnPoolOptions[*pooledTestConn]{
		Mode:    ConnPoolOrdered,
		IsAlive: func(conn *pooledTestConn) bool { return conn != nil },
		Close: func(conn *pooledTestConn, _ error) {
			if conn != nil {
				closed.Add(1)
			}
		},
	})
	t.Cleanup(func() { _ = pool.Close() })

	entered := make(chan struct{})
	release := make(chan struct{})
	dial := func(ctx context.Context) (*pooledTestConn, error) {
		adapter.DialPathFromContext(ctx).RecordStep("", "node-old", 1, true)
		close(entered)
		<-release
		return &pooledTestConn{identifier: 1}, nil
	}

	path := adapter.NewDialPath()
	path.BeginDial()
	ctx := adapter.WithDialPath(context.Background(), path)
	acquireDone := make(chan error, 1)
	go func() {
		_, _, err := pool.Acquire(ctx, dial)
		acquireDone <- err
	}()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("dial never started")
	}

	pool.Reset()
	close(release)
	select {
	case err := <-acquireDone:
		require.Error(t, err, "a connection dialled against the replaced state must be rejected")
	case <-time.After(5 * time.Second):
		t.Fatal("Acquire did not return after the dial was released")
	}
	require.GreaterOrEqual(t, closed.Load(), int32(1), "the rejected connection must be closed")

	pool.access.Lock()
	retained := len(pool.dialPaths)
	pool.access.Unlock()
	require.Zero(t, retained, "the rejected connection's dial path must not survive in the new state")

	// Positive control: a connection the pool actually accepts still gets its attribution.
	dialAccepted := func(ctx context.Context) (*pooledTestConn, error) {
		adapter.DialPathFromContext(ctx).RecordStep("", "node-new", 1, true)
		return &pooledTestConn{identifier: 2}, nil
	}
	acceptedPath := adapter.NewDialPath()
	acceptedPath.BeginDial()
	acceptedCtx := adapter.WithDialPath(context.Background(), acceptedPath)
	accepted, created, err := pool.Acquire(acceptedCtx, dialAccepted)
	require.NoError(t, err)
	require.True(t, created)
	pool.access.Lock()
	retained = len(pool.dialPaths)
	pool.access.Unlock()
	require.Equal(t, 1, retained)
	pool.Release(accepted, true)
}

type r22OwnedConn struct {
	closed atomic.Int32
}

func (c *r22OwnedConn) Close() error {
	c.closed.Add(1)
	return nil
}

// Round 22 audit: a dial function that returns a non-nil connection together with an error still
// hands pool ownership a live socket. Acquire/Ordered, AcquireShared and AcquireFresh all used to
// drop that connection without closing it. The pool never tracked it (trackingDial records only
// successful dials), so no later eviction/Reset/Close could ever release it.
func TestR22PoolClosesAConnectionReturnedAlongsideADialError(t *testing.T) {
	partialDial := func() (*r22OwnedConn, error) {
		return &r22OwnedConn{}, errors.New("dial failed after opening the socket")
	}
	newPool := func(t *testing.T) (*ConnPool[*r22OwnedConn], *atomic.Int32) {
		t.Helper()
		var closes atomic.Int32
		pool := NewConnPool(ConnPoolOptions[*r22OwnedConn]{
			Mode:    ConnPoolOrdered,
			IsAlive: func(conn *r22OwnedConn) bool { return conn != nil },
			Close: func(conn *r22OwnedConn, _ error) {
				if conn != nil {
					closes.Add(1)
				}
			},
		})
		t.Cleanup(func() { _ = pool.Close() })
		return pool, &closes
	}

	t.Run("ordered", func(t *testing.T) {
		pool, closes := newPool(t)
		conn, created, err := pool.Acquire(context.Background(), func(context.Context) (*r22OwnedConn, error) {
			return partialDial()
		})
		require.Error(t, err)
		require.Nil(t, conn)
		require.False(t, created)
		require.EqualValues(t, 1, closes.Load(), "the partial connection must be closed exactly once")
	})

	t.Run("shared", func(t *testing.T) {
		var closes atomic.Int32
		pool := NewConnPool(ConnPoolOptions[*r22OwnedConn]{
			Mode:    ConnPoolSingle,
			IsAlive: func(conn *r22OwnedConn) bool { return conn != nil },
			Close: func(conn *r22OwnedConn, _ error) {
				if conn != nil {
					closes.Add(1)
				}
			},
		})
		t.Cleanup(func() { _ = pool.Close() })
		conn, _, _, err := pool.AcquireShared(context.Background(), func(context.Context) (*r22OwnedConn, error) {
			return partialDial()
		})
		require.Error(t, err)
		require.Nil(t, conn)
		require.EqualValues(t, 1, closes.Load(), "the shared dial's partial connection must be closed exactly once")
	})

	t.Run("fresh", func(t *testing.T) {
		pool, closes := newPool(t)
		conn, err := pool.AcquireFresh(context.Background(), func(context.Context) (*r22OwnedConn, error) {
			return partialDial()
		})
		require.Error(t, err)
		require.Nil(t, conn)
		require.EqualValues(t, 1, closes.Load(), "AcquireFresh must close the partial connection it cannot return")
	})
}

type r22ScriptedConn struct{}

func (c *r22ScriptedConn) Read([]byte) (int, error)         { return 0, net.ErrClosed }
func (c *r22ScriptedConn) Write(p []byte) (int, error)      { return len(p), nil }
func (c *r22ScriptedConn) Close() error                     { return nil }
func (c *r22ScriptedConn) LocalAddr() net.Addr              { return nil }
func (c *r22ScriptedConn) RemoteAddr() net.Addr             { return nil }
func (c *r22ScriptedConn) SetDeadline(time.Time) error      { return nil }
func (c *r22ScriptedConn) SetReadDeadline(time.Time) error  { return nil }
func (c *r22ScriptedConn) SetWriteDeadline(time.Time) error { return nil }

// Round 22 audit: the serial UDP/TCP multiplexer sends each query with message.Id and accepts the
// next DNS message read from the socket without comparing its transaction id or question. Lookup
// constructs messages with Id == 0, and the serial pool deliberately keeps one socket for reuse.
// A duplicated or late response for the previous question is therefore accepted as the answer to
// the next question (and sets response.Id = message.Id), poisoning the result for a different
// QNAME. A spoofed packet from the connected resolver tuple has the same problem for every UDP
// exchange. This scripted transport is the production serial multiplexer, with a real socket
// replaced by a channel of DNS messages.
func TestR22SerialDNSDoesNotAcceptAStaleResponseForTheNextQuery(t *testing.T) {
	responses := make(chan *mDNS.Msg, 8)
	reply := func(message *mDNS.Msg, address string) *mDNS.Msg {
		response := new(mDNS.Msg)
		response.SetReply(message)
		response.Answer = []mDNS.RR{&mDNS.A{
			Hdr: mDNS.RR_Header{
				Name:   message.Question[0].Name,
				Rrtype: mDNS.TypeA,
				Class:  mDNS.ClassINET,
				Ttl:    60,
			},
			A: net.ParseIP(address).To4(),
		}}
		return response
	}
	multiplexer := newQueryMultiplexer(queryMultiplexerOptions{
		dial: func(context.Context) (net.Conn, error) { return &r22ScriptedConn{}, nil },
		write: func(_ net.Conn, message *mDNS.Msg, queryId uint16) error {
			response := reply(message, "192.0.2.1")
			if strings.HasPrefix(message.Question[0].Name, "second.") {
				response.Answer[0].(*mDNS.A).A = net.ParseIP("192.0.2.2").To4()
			}
			response.Id = queryId
			responses <- response
			return nil
		},
		readNext: func(net.Conn) (*mDNS.Msg, error) { return <-responses, nil },
	})
	t.Cleanup(func() { _ = multiplexer.Close() })

	first := &mDNS.Msg{
		MsgHdr:   mDNS.MsgHdr{Id: 0x1111, RecursionDesired: true},
		Question: []mDNS.Question{{Name: "first.example.", Qtype: mDNS.TypeA, Qclass: mDNS.ClassINET}},
	}
	firstResponse, err := multiplexer.Exchange(context.Background(), first)
	require.NoError(t, err)
	require.Equal(t, "first.example.", firstResponse.Question[0].Name)
	require.Equal(t, 0x1111, int(firstResponse.Id))

	// A duplicate/late datagram from the first exchange is still queued on the reused socket.
	responses <- firstResponse.Copy()

	second := &mDNS.Msg{
		MsgHdr:   mDNS.MsgHdr{Id: 0x2222, RecursionDesired: true},
		Question: []mDNS.Question{{Name: "second.example.", Qtype: mDNS.TypeA, Qclass: mDNS.ClassINET}},
	}
	secondResponse, err := multiplexer.Exchange(context.Background(), second)
	require.NoError(t, err)
	require.Equal(t, 0x2222, int(secondResponse.Id))
	require.Equal(t, "second.example.", secondResponse.Question[0].Name,
		"the next query must not accept the previous query's late DNS response")
	require.Equal(t, "192.0.2.2", secondResponse.Answer[0].(*mDNS.A).A.String())
}

// Round 22 audit: the stale-connection retry uses AcquireFresh. It checked p.closed after dial but
// not whether Reset replaced the pool state while the dial was in flight. A dial that completes
// after Reset is then returned to exchangeOnFreshConn and carries the retry over the old network's
// socket, bypassing the state fence that Acquire/dialAndInstall enforces for normal reuse. The dial
// here ignores cancellation (like a dial that completed in the reset window) so the post-dial
// state check is the only guard.
func TestR22AcquireFreshDoesNotReturnAConnectionDialledAcrossReset(t *testing.T) {
	var closes atomic.Int32
	pool := NewConnPool(ConnPoolOptions[*r22OwnedConn]{
		Mode:    ConnPoolOrdered,
		IsAlive: func(conn *r22OwnedConn) bool { return conn != nil },
		Close: func(conn *r22OwnedConn, _ error) {
			if conn != nil {
				closes.Add(1)
			}
		},
	})
	t.Cleanup(func() { _ = pool.Close() })

	entered := make(chan struct{})
	release := make(chan struct{})
	type result struct {
		conn *r22OwnedConn
		err  error
	}
	acquired := make(chan result, 1)
	go func() {
		conn, err := pool.AcquireFresh(context.Background(), func(context.Context) (*r22OwnedConn, error) {
			close(entered)
			<-release
			return &r22OwnedConn{}, nil
		})
		acquired <- result{conn, err}
	}()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("dial never started")
	}
	pool.Reset()
	close(release)
	select {
	case got := <-acquired:
		require.Error(t, got.err, "a fresh retry dialled across Reset must be rejected")
		require.Nil(t, got.conn)
	case <-time.After(5 * time.Second):
		t.Fatal("AcquireFresh did not return")
	}
	require.EqualValues(t, 1, closes.Load(), "the rejected fresh connection must be closed")
}
