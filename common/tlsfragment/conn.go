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
	"github.com/sagernet/sing-box/option"
	E "github.com/sagernet/sing/common/exceptions"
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
	method                  option.TLSFragment
	fallbackDelay           time.Duration
	lx                      ackWaitLx // lx: SPEC 163: the wait ends on Close and within a budget
}

// legacyCombinedFragmentMethod is the pre-enum spelling that split both TCP segments and TLS
// records. The configured API uses the three upstream methods; keeping the combined behaviour
// reachable under an internal name preserves the existing fork tests of the record+segment path.
const legacyCombinedFragmentMethod option.TLSFragment = "segment+record"

func NewConn(conn net.Conn, ctx context.Context, method option.TLSFragment, fallbackDelay time.Duration) (*Conn, error) {
	c := &Conn{Conn: conn, ctx: ctx, method: method}
	switch method {
	case C.TLSFragmentSegment, legacyCombinedFragmentMethod:
		c.tcpConn, _ = N.CastWriter[*net.TCPConn](conn)
		if fallbackDelay == 0 {
			fallbackDelay = C.TLSFragmentFallbackDelay
		}
		c.fallbackDelay = fallbackDelay
	case C.TLSFragmentDisorder:
		writer, _ := N.UnwrapCountWriter(conn, nil)
		c.tcpConn, _ = N.CastWriter[*net.TCPConn](writer)
		if c.tcpConn == nil {
			return nil, E.New("TLS disorder requires a direct TCP connection")
		}
	}
	return c, nil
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
	if c.method == "" {
		c.handshakeFinished = true
		return c.Conn.Write(b)
	}
	var prefixLen int
	if !c.firstClientHelloWritten {
		if c.method == C.TLSFragmentDisorder {
			if len(b) <= recordLayerHeaderLen || b[0] != contentType || b[1] != 3 || b[recordLayerHeaderLen] != handshakeType {
				c.handshakeFinished = true
				return c.Conn.Write(b)
			}
			c.firstClientHelloWritten = true
			return c.writeDisorder(b, 0)
		}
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
	if c.method == C.TLSFragmentDisorder {
		c.handshakeFinished = true
		hello := b[prefixLen:]
		if len(hello) <= recordLayerHeaderLen || hello[0] != contentType || hello[1] != 3 || hello[recordLayerHeaderLen] != handshakeType {
			return c.Conn.Write(b)
		}
		return c.writeDisorder(b, prefixLen)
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
	splitPacket := c.method == C.TLSFragmentSegment || c.method == legacyCombinedFragmentMethod
	splitRecord := c.method == C.TLSFragmentRecord || c.method == legacyCombinedFragmentMethod
	if splitPacket && c.tcpConn != nil {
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
	if splitRecord && !splitPacket && prefixLen > 0 {
		buffer.Write(b[:prefixLen])
	}
	for i := 0; i <= len(splitIndexes); i++ {
		var payload []byte
		if splitRecord {
			if splitPacket {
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
			if splitPacket {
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
		if splitPacket {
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
	if splitRecord && !splitPacket {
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
