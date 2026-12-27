package dns

import (
	"net"
	"sync"
)

// serialWriteConn serializes the Writes of one stream DNS connection.
//
// HandleStreamDNSRequest answers every query on its own goroutine
// (writeStreamResponse). That is safe on a plain TCP socket, where each Write
// is one complete frame, but not on a proxy stream whose first Write also
// emits a protocol header (sing-mux and sing-vmess keep that flag as a plain
// bool). Two concurrent first Writes then prepend the header twice and the
// peer reads the extra byte as a length prefix.
//
// The wrapper is installed once per accepted connection, around the whole
// query loop, so every response written on that connection shares the same
// mutex. Reads, deadlines, Close and the underlying connection's extended
// interfaces stay untouched through embedding.
type serialWriteConn struct {
	net.Conn
	writeAccess sync.Mutex
}

func NewSerialWriteConn(conn net.Conn) net.Conn {
	return &serialWriteConn{Conn: conn}
}

func (c *serialWriteConn) Write(b []byte) (int, error) {
	c.writeAccess.Lock()
	defer c.writeAccess.Unlock()
	return c.Conn.Write(b)
}

func (c *serialWriteConn) Upstream() any {
	return c.Conn
}
