package masque

// The assigned-plain-DNS flow must be released after the query that dialled it.
//
// # Why this is its own test
//
// exchangePlain builds one native DNS transport per attempt. That transport is never started, so
// no scope ever owns it, and the only owner of the tunnel flow it dialled is exchangePlain itself.
// Before this test existed nobody closed it: every query left one UDP flow inside the MASQUE
// device, retained by the serial keep-alive pool that the dropped transport made unreachable.
//
// The counting dialer below is the direct question: after N queries, were N tunnel connections
// opened AND N closed? A leak shows up as opened > closed and cannot be hidden behind GC, because
// the flow is reachable from the transport's pool until that transport is closed.

import (
	"context"
	"net"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"

	"github.com/stretchr/testify/require"
)

// countingCloseConn records how many times the flow was closed.
type countingCloseConn struct {
	net.Conn
	closes atomic.Int32
}

func (c *countingCloseConn) Close() error {
	c.closes.Add(1)
	return c.Conn.Close()
}

// closeCountingDialer opens a real loopback UDP flow per dial and counts both ends.
type closeCountingDialer struct {
	access sync.Mutex
	answer []byte
	conns  []*countingCloseConn
}

func (d *closeCountingDialer) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	conn, err := dialTestUDPEcho(d.answer, network)
	if err != nil {
		return nil, err
	}
	counted := &countingCloseConn{Conn: conn}
	d.access.Lock()
	d.conns = append(d.conns, counted)
	d.access.Unlock()
	return counted, nil
}

func (d *closeCountingDialer) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	return nil, net.ErrClosed
}

// counts returns how many flows were opened and how many were closed.
func (d *closeCountingDialer) counts() (opened int, closed int) {
	d.access.Lock()
	defer d.access.Unlock()
	for _, conn := range d.conns {
		opened++
		closed += int(conn.closes.Load())
	}
	return
}

// TestAssignedPlainDNSQueryReleasesItsTunnelFlow proves that each assigned plain DNS query closes
// the tunnel flow it opened: the flow count before and after the queries is the same.
func TestAssignedPlainDNSQueryReleasesItsTunnelFlow(t *testing.T) {
	t.Parallel()

	query, _ := testQuery(t, "lifecycle.example.test.")
	dialer := &closeCountingDialer{answer: testAnswer(t, query, "192.0.2.10")}
	snapshot := compile(t, plainCapability(), []string{""}, plainResolver(1, "10.0.0.53"))
	transport := newConfigurationDNSTransport(logger.NOP(), dialer, "test",
		snapshot.decide("lifecycle.example.test.").configuration, nil)

	const queries = 2
	for range queries {
		response, err := transport.Exchange(testContext(t), query)
		require.NoError(t, err)
		require.NotNil(t, response)
	}

	opened, closed := dialer.counts()
	require.Equal(t, queries, opened, "each query dials its own tunnel flow")
	require.Equal(t, opened, closed,
		"the flow count after the queries must equal the flow count before them: "+
			"a transport that is dropped without Close() keeps its serial-pool socket alive")
}
