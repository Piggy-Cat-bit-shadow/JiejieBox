package tf

import (
	"bytes"
	"context"
	"encoding/binary"
	"math/rand"
	"net"
	"strings"
	"time"

	C "github.com/sagernet/sing-box/constant"
	N "github.com/sagernet/sing/common/network"

	"golang.org/x/net/publicsuffix"
)

type Conn struct {
	net.Conn
	tcpConn                 *net.TCPConn
	ctx                     context.Context
	firstClientHelloWritten bool
	dummyCCSWritten         bool
	handshakeFinished       bool
	splitPacket             bool
	splitRecord             bool
	fallbackDelay           time.Duration
	lx                      ackWaitLx // lx: SPEC 163: the wait ends on Close and within a budget
}

func NewConn(conn net.Conn, ctx context.Context, splitPacket bool, splitRecord bool, fallbackDelay time.Duration) *Conn {
	if fallbackDelay == 0 {
		fallbackDelay = C.TLSFragmentFallbackDelay
	}
	tcpConn, _ := N.UnwrapReader(conn).(*net.TCPConn)
	return &Conn{
		Conn:          conn,
		tcpConn:       tcpConn,
		ctx:           ctx,
		splitPacket:   splitPacket,
		splitRecord:   splitRecord,
		fallbackDelay: fallbackDelay,
	}
}

// Write fragments the ClientHello, and the second ClientHello a HelloRetryRequest
// provokes.
//
// # Why the first flight is not the whole story
//
// Upstream older than b954b3563 fragmented exactly one packet: the first write that
// carried an SNI. A TLS 1.3 server that answers the first ClientHello with a
// HelloRetryRequest makes the client send a second ClientHello, and that one went
// out whole - the SNI the fragmentation exists to hide was back in a single packet
// (and the dummy ChangeCipherSpec crypto/tls writes first would have hidden it from
// the indexer anyway). This implementation keeps the state that distinguishes the
// two flights, so both are fragmented:
//
//   - firstClientHelloWritten is set once a write carrying an SNI ClientHello has
//     been rewritten. A first write without one ends the handshake handling: this
//     wrapper is only installed around TLS clients, so anything else is a caller
//     that does not need it.
//   - a dummy ChangeCipherSpec in front of the second ClientHello is recognised and
//     re-emitted verbatim; the split indexes then address the ClientHello, not the
//     dummy record.
//   - handshakeFinished is set when a ClientHello has been handled and something
//     that is not a ClientHello follows, or when the second ClientHello is handled.
//     From then on Write is a pass-through and WriterReplaceable reports true.
func (c *Conn) Write(b []byte) (n int, err error) {
	if c.handshakeFinished || len(b) == 0 {
		return c.Conn.Write(b)
	}
	if !c.splitPacket && !c.splitRecord {
		// The identity configuration. Every call site in the tree already refuses to construct
		// the wrapper without at least one switch, so this is not a live path - but the honest
		// behaviour has to be a pass-through rather than a silent drop: without it the function
		// would fall through both write branches of writeClientHello and return len(b) for a
		// first flight that never left the process.
		c.handshakeFinished = true
		return c.Conn.Write(b)
	}
	var prefixLen int
	if !c.firstClientHelloWritten {
		serverName := IndexTLSServerName(b)
		if serverName == nil {
			c.handshakeFinished = true
			return c.Conn.Write(b)
		}
		c.firstClientHelloWritten = true
		err = c.writeClientHello(b, 0, serverName)
		if err != nil {
			return 0, err
		}
		return len(b), nil
	}
	if !c.dummyCCSWritten && isDummyChangeCipherSpec(b) {
		c.dummyCCSWritten = true
		if len(b) == dummyCCSRecordLen {
			return c.Conn.Write(b)
		}
		prefixLen = dummyCCSRecordLen
	}
	c.handshakeFinished = true
	serverName := IndexTLSServerName(b[prefixLen:])
	if serverName == nil {
		return c.Conn.Write(b)
	}
	err = c.writeClientHello(b, prefixLen, serverName)
	if err != nil {
		return 0, err
	}
	return len(b), nil
}

// writeClientHello writes the records of one ClientHello write split at
// serverName.Index. prefixLen bytes in front of the ClientHello (the dummy
// ChangeCipherSpec) and anything after its first record are carried through
// unchanged; the handshake body between them is what gets cut.
func (c *Conn) writeClientHello(b []byte, prefixLen int, serverName *MyServerName) error {
	if c.splitPacket && c.tcpConn != nil {
		err := c.tcpConn.SetNoDelay(true)
		if err != nil {
			return err
		}
	}
	hello := b[prefixLen:]
	recordLen := recordLayerHeaderLen + int(binary.BigEndian.Uint16(hello[3:5]))
	record := hello[:recordLen]
	trailing := hello[recordLen:]
	splits := strings.Split(serverName.ServerName, ".")
	currentIndex := serverName.Index
	if publicSuffix := publicsuffix.List.PublicSuffix(serverName.ServerName); publicSuffix != "" {
		splits = splits[:len(splits)-strings.Count(serverName.ServerName, ".")]
	}
	if len(splits) > 1 && splits[0] == "..." {
		currentIndex += len(splits[0]) + 1
		splits = splits[1:]
	}
	var splitIndexes []int
	for i, split := range splits {
		splitAt := rand.Intn(len(split))
		splitIndexes = append(splitIndexes, currentIndex+splitAt)
		currentIndex += len(split)
		if i != len(splits)-1 {
			currentIndex++
		}
	}
	var buffer bytes.Buffer
	if c.splitRecord && !c.splitPacket && prefixLen > 0 {
		buffer.Write(b[:prefixLen])
	}
	for i := 0; i <= len(splitIndexes); i++ {
		var payload []byte
		if c.splitRecord {
			if c.splitPacket {
				buffer.Reset()
				if i == 0 && prefixLen > 0 {
					buffer.Write(b[:prefixLen])
				}
			}
			var fragment []byte
			if i == 0 {
				fragment = record[recordLayerHeaderLen:splitIndexes[i]]
			} else if i == len(splitIndexes) {
				fragment = record[splitIndexes[i-1]:]
			} else {
				fragment = record[splitIndexes[i-1]:splitIndexes[i]]
			}
			buffer.Write(record[:3])
			binary.Write(&buffer, binary.BigEndian, uint16(len(fragment)))
			buffer.Write(fragment)
			if i == len(splitIndexes) && len(trailing) > 0 {
				buffer.Write(trailing)
			}
			if c.splitPacket {
				payload = buffer.Bytes()
			}
		} else {
			if i == 0 {
				payload = b[:prefixLen+splitIndexes[i]]
			} else if i == len(splitIndexes) {
				payload = b[prefixLen+splitIndexes[i-1]:]
			} else {
				payload = record[splitIndexes[i-1]:splitIndexes[i]]
			}
		}
		if c.splitPacket {
			if c.tcpConn != nil && i != len(splitIndexes) {
				err := c.writeAndWaitAckLx(payload) // lx: SPEC 163: the wait ends on Close and within a budget
				if err != nil {
					return err
				}
			} else {
				_, err := c.Conn.Write(payload)
				if err != nil {
					return err
				}
				if i != len(splitIndexes) {
					// lx: SPEC 163: the pacing delay is a wait too, and Close ends it.
					err = c.sleepFragmentDelayLx()
					if err != nil {
						return err
					}
				}
			}
		}
	}
	if c.splitRecord && !c.splitPacket {
		_, err := c.Conn.Write(buffer.Bytes())
		if err != nil {
			return err
		}
	}
	if c.tcpConn != nil {
		err := c.tcpConn.SetNoDelay(false)
		if err != nil {
			return err
		}
	}
	return nil
}

func (c *Conn) ReaderReplaceable() bool {
	return true
}

// WriterReplaceable reports whether the caller may drop this writer. It stays
// false until the handshake can no longer produce another ClientHello: a
// HelloRetryRequest means the first flight is not the last, and unwrapping here
// would send the second one unfragmented (upstream b954b3563).
func (c *Conn) WriterReplaceable() bool {
	return c.handshakeFinished
}

func (c *Conn) Upstream() any {
	return c.Conn
}
