package transport

import (
	"context"
	"encoding/binary"
	"io"
	"net"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/dialer"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/dns"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/buf"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	mDNS "github.com/miekg/dns"
)

var (
	_ adapter.DNSTransport         = (*TCPTransport)(nil)
	_ adapter.IdleConnectionKeeper = (*TCPTransport)(nil)
)

func RegisterTCP(registry *dns.TransportRegistry) {
	dns.RegisterTransport[option.RemoteDNSServerOptions](registry, C.DNSTypeTCP, NewTCP)
}

type TCPTransport struct {
	dns.TransportAdapter
	dialer      N.Dialer
	serverAddr  M.Socksaddr
	multiplexer *queryMultiplexer
	// logger reports the non-fatal detour capability finding. The production constructor sets it;
	// NewTCPRaw leaves it nil, and a nil logger means the finding is not reported rather than an
	// error - the same rule the outbound manager follows.
	logger log.ContextLogger
}

func NewTCP(ctx context.Context, logger log.ContextLogger, tag string, options option.RemoteDNSServerOptions) (adapter.DNSTransport, error) {
	transportDialer, err := dns.NewRemoteDialer(ctx, options)
	if err != nil {
		return nil, err
	}
	serverAddr := options.DNSServerAddressOptions.Build()
	if serverAddr.Port == 0 {
		serverAddr.Port = 53
	}
	if !serverAddr.IsValid() {
		return nil, E.New("invalid server address: ", serverAddr)
	}
	transport := NewTCPRaw(dns.NewTransportAdapterWithRemoteOptions(C.DNSTypeTCP, tag, options), transportDialer, serverAddr)
	transport.logger = logger
	return transport, nil
}

func NewTCPRaw(adapter dns.TransportAdapter, dialer N.Dialer, serverAddr M.Socksaddr) *TCPTransport {
	t := &TCPTransport{
		TransportAdapter: adapter,
		dialer:           dialer,
		serverAddr:       serverAddr,
	}
	t.multiplexer = newQueryMultiplexer(queryMultiplexerOptions{
		dial: func(ctx context.Context) (net.Conn, error) {
			conn, err := t.dialer.DialContext(ctx, N.NetworkTCP, t.serverAddr)
			if err != nil {
				if conn != nil {
					_ = conn.Close()
				}
				return nil, E.Cause(err, "dial TCP connection")
			}
			return conn, nil
		},
		write: func(conn net.Conn, message *mDNS.Msg, queryId uint16) error {
			return WriteMessage(conn, queryId, message)
		},
		readNext: func(conn net.Conn) (*mDNS.Msg, error) {
			return ReadMessage(conn)
		},
		retryReadError: true,
	})
	return t
}

func (t *TCPTransport) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	if stage != adapter.StartStateStart {
		return nil
	}
	scope.Add(t.multiplexer.Close)
	if initErr := dialer.InitializeDetour(t.dialer); initErr != nil {
		return initErr
	}
	scope.Add(func() error { return dialer.ReleaseDetour(t.dialer) })
	// The reference EXISTS; now ask whether it can carry this transport's queries. See
	// dialer.CheckDetourCapability for why the demand is read from the type's implementation rather
	// than from its name - udp needs TCP as well, because a truncated response is retried.
	detourObject, hasDetour := dialer.DetourOf(t.dialer)
	if hasDetour {
		// A detour that exists but cannot carry this transport's queries is a capability finding:
		// the queries it would carry fail at run time, and refusing the whole start here would also
		// refuse every other lookup the configuration can serve. Reported once, at warn level.
		if capabilityErr := CheckDetourCapability("dns/transport/tcp["+t.Tag()+"]", detourObject, RequirementFor("tcp", nil)); capabilityErr != nil {
			t.logger.Warn(capabilityErr)
		}
	}
	return nil
}

func (t *TCPTransport) Reset() {
	t.multiplexer.Reset()
}

func (t *TCPTransport) SetKeepIdleConnections(keep bool) {
	t.multiplexer.SetKeepIdleConnections(keep)
}

func (t *TCPTransport) CloseIdleConnections() {
	t.multiplexer.CloseIdleConnections()
}

func (t *TCPTransport) Exchange(ctx context.Context, message *mDNS.Msg) (*mDNS.Msg, error) {
	return t.multiplexer.Exchange(ctx, message)
}

func (t *TCPTransport) ExchangeAsync(ctx context.Context, message *mDNS.Msg, callback func(response *mDNS.Msg, err error)) {
	t.multiplexer.ExchangeAsync(ctx, message, callback)
}

func setConnDeadline(ctx context.Context, conn net.Conn, needClose bool) func() {
	if needClose {
		stop := context.AfterFunc(ctx, func() {
			conn.Close()
		})
		return func() { stop() }
	}
	if d, ok := ctx.Deadline(); ok {
		conn.SetDeadline(d)
		return func() { conn.SetDeadline(time.Time{}) }
	}
	return func() {}
}

func ReadMessage(reader io.Reader) (*mDNS.Msg, error) {
	var responseLen uint16
	err := binary.Read(reader, binary.BigEndian, &responseLen)
	if err != nil {
		return nil, err
	}
	if responseLen < 10 {
		return nil, mDNS.ErrShortRead
	}
	buffer := buf.NewSize(int(responseLen))
	defer buffer.Release()
	_, err = buffer.ReadFullFrom(reader, int(responseLen))
	if err != nil {
		return nil, err
	}
	var message mDNS.Msg
	err = message.Unpack(buffer.Bytes())
	return &message, err
}

func WriteMessage(writer io.Writer, messageId uint16, message *mDNS.Msg) error {
	exMessage := message.Copy()
	exMessage.Id = messageId
	exMessage.Compress = true
	// PackBuffer needs room for the UNCOMPRESSED form plus one byte even when compression makes
	// the result shorter; it allocates a different slice if that room is missing, which would
	// leave this buffer zeroed. Reserve for the uncompressed length, pack, then write the ACTUAL
	// compressed length into the prefix. Using the uncompressed length as the prefix made the
	// receiver wait for bytes a compressed response never writes.
	// Msg.Len() returns the COMPRESSED length when Compress is true, but PackBuffer sizes its
	// first pass from the UNCOMPRESSED form plus one. Size from a non-compress copy so a caller
	// whose source message already has Compress=true cannot make PackBuffer allocate elsewhere and
	// leave this buffer's body zeroed.
	sizeMessage := message.Copy()
	sizeMessage.Compress = false
	buffer := buf.NewSize(3 + sizeMessage.Len())
	defer buffer.Release()
	common.Must(binary.Write(buffer, binary.BigEndian, uint16(0)))
	rawMessage, err := exMessage.PackBuffer(buffer.FreeBytes())
	if err != nil {
		return err
	}
	binary.BigEndian.PutUint16(buffer.Bytes()[:2], uint16(len(rawMessage)))
	buffer.Truncate(2 + len(rawMessage))
	return common.Error(writer.Write(buffer.Bytes()))
}
