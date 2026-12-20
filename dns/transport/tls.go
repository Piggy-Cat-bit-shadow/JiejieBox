package transport

import (
	"context"
	"net"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/dialer"
	"github.com/sagernet/sing-box/common/tls"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/dns"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	mDNS "github.com/miekg/dns"
)

var (
	_ adapter.DNSTransport         = (*TLSTransport)(nil)
	_ adapter.IdleConnectionKeeper = (*TLSTransport)(nil)
)

func RegisterTLS(registry *dns.TransportRegistry) {
	dns.RegisterTransport[option.RemoteTLSDNSServerOptions](registry, C.DNSTypeTLS, NewTLS)
}

type TLSTransport struct {
	dns.TransportAdapter
	logger      logger.ContextLogger
	dialer      tls.Dialer
	serverAddr  M.Socksaddr
	multiplexer *queryMultiplexer
}

func NewTLS(ctx context.Context, logger log.ContextLogger, tag string, options option.RemoteTLSDNSServerOptions) (adapter.DNSTransport, error) {
	transportDialer, err := dns.NewRemoteDialer(ctx, options.RemoteDNSServerOptions)
	if err != nil {
		return nil, err
	}
	tlsOptions := common.PtrValueOrDefault(options.TLS)
	tlsOptions.Enabled = true
	tlsConfig, err := tls.NewClient(ctx, logger, options.Server, tlsOptions)
	if err != nil {
		return nil, err
	}
	serverAddr := options.DNSServerAddressOptions.Build()
	if serverAddr.Port == 0 {
		serverAddr.Port = 853
	}
	if !serverAddr.IsValid() {
		return nil, E.New("invalid server address: ", serverAddr)
	}
	return NewTLSRaw(logger, dns.NewTransportAdapterWithRemoteOptions(C.DNSTypeTLS, tag, options.RemoteDNSServerOptions), transportDialer, serverAddr, tlsConfig), nil
}

func NewTLSRaw(logger logger.ContextLogger, adapter dns.TransportAdapter, dialer N.Dialer, serverAddr M.Socksaddr, tlsConfig tls.Config) *TLSTransport {
	t := &TLSTransport{
		TransportAdapter: adapter,
		logger:           logger,
		dialer:           tls.NewDialer(dialer, tlsConfig),
		serverAddr:       serverAddr,
	}
	t.multiplexer = newQueryMultiplexer(queryMultiplexerOptions{
		dial: func(ctx context.Context) (net.Conn, error) {
			conn, err := t.dialer.DialTLSContext(ctx, t.serverAddr)
			if err != nil {
				if conn != nil {
					_ = conn.Close()
				}
				return nil, E.Cause(err, "dial TLS connection")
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

func (t *TLSTransport) Start(stage adapter.StartStage, scope *adapter.Scope) error {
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
		if capabilityErr := CheckDetourCapability("dns/transport/tls["+t.Tag()+"]", detourObject, RequirementFor("tls", nil)); capabilityErr != nil {
			t.logger.Warn(capabilityErr)
		}
	}
	return nil
}

func (t *TLSTransport) Reset() {
	t.multiplexer.Reset()
}

func (t *TLSTransport) SetKeepIdleConnections(keep bool) {
	t.multiplexer.SetKeepIdleConnections(keep)
}

func (t *TLSTransport) CloseIdleConnections() {
	t.multiplexer.CloseIdleConnections()
}

func (t *TLSTransport) Exchange(ctx context.Context, message *mDNS.Msg) (*mDNS.Msg, error) {
	return t.multiplexer.Exchange(ctx, message)
}

func (t *TLSTransport) ExchangeAsync(ctx context.Context, message *mDNS.Msg, callback func(response *mDNS.Msg, err error)) {
	t.multiplexer.ExchangeAsync(ctx, message, callback)
}
