//go:build with_utls

package tls

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/sagernet/sing-box/common/dialer"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/common/ntp"

	utls "github.com/metacubex/utls"
)

var _ ServerConfigCompat = (*RealityServerConfig)(nil)

type RealityServerConfig struct {
	config           *utls.RealityConfig
	handshakeTimeout time.Duration
}

func NewRealityServer(ctx context.Context, logger log.ContextLogger, options option.InboundTLSOptions) (ServerConfig, error) {
	var tlsConfig utls.RealityConfig

	if options.CertificateProvider != nil {
		return nil, E.New("certificate_provider is unavailable in reality")
	}
	//nolint:staticcheck
	if options.ACME != nil && len(options.ACME.Domain) > 0 {
		return nil, E.New("acme is unavailable in reality")
	}
	tlsConfig.Time = ntp.TimeFuncFromContext(ctx)
	if options.ServerName != "" {
		tlsConfig.ServerName = options.ServerName
	}
	if len(options.ALPN) > 0 {
		tlsConfig.NextProtos = append(tlsConfig.NextProtos, options.ALPN...)
	}
	if options.MinVersion != "" {
		minVersion, err := ParseTLSVersion(options.MinVersion)
		if err != nil {
			return nil, E.Cause(err, "parse min_version")
		}
		tlsConfig.MinVersion = minVersion
	}
	if options.MaxVersion != "" {
		maxVersion, err := ParseTLSVersion(options.MaxVersion)
		if err != nil {
			return nil, E.Cause(err, "parse max_version")
		}
		tlsConfig.MaxVersion = maxVersion
	}
	if options.CipherSuites != nil {
	find:
		for _, cipherSuite := range options.CipherSuites {
			for _, tlsCipherSuite := range tls.CipherSuites() {
				if cipherSuite == tlsCipherSuite.Name {
					tlsConfig.CipherSuites = append(tlsConfig.CipherSuites, tlsCipherSuite.ID)
					continue find
				}
			}
			return nil, E.New("unknown cipher_suite: ", cipherSuite)
		}
	}
	if len(options.CurvePreferences) > 0 {
		return nil, E.New("curve preferences is unavailable in reality")
	}
	if len(options.Certificate) > 0 || options.CertificatePath != "" {
		return nil, E.New("certificate is unavailable in reality")
	}
	if tls.ClientAuthType(options.ClientAuthentication) != tls.NoClientCert ||
		len(options.ClientCertificate) > 0 ||
		len(options.ClientCertificatePath) > 0 ||
		len(options.ClientCertificateSHA256) > 0 ||
		len(options.ClientCertificatePublicKeySHA256) > 0 {
		return nil, E.New("client authentication is unavailable in reality")
	}
	if len(options.Key) > 0 || options.KeyPath != "" {
		return nil, E.New("key is unavailable in reality")
	}

	tlsConfig.SessionTicketsDisabled = true
	tlsConfig.Log = func(format string, v ...any) {
		if logger == nil {
			return
		}
		// The pinned uTLS fork formats the derived REALITY auth key's first 16 bytes into one
		// trace line (`hs.c.AuthKey[:16]`). The auth key authenticates every greeting of this
		// node, and a log is readable by anyone who can read the log: key material does not
		// belong in it. The fork's format string is the only place the key can be recognised
		// from here, so the line is dropped rather than re-rendered; everything else the fork
		// logs (SNI, client version, short id, handshake result) still passes through.
		if strings.Contains(format, "AuthKey") {
			logger.Trace("REALITY: auth key material suppressed from the trace log")
			return
		}
		logger.Trace(fmt.Sprintf(format, v...))
	}
	tlsConfig.Type = N.NetworkTCP
	tlsConfig.Dest = options.Reality.Handshake.ServerOptions.Build().String()

	tlsConfig.ServerNames = map[string]bool{options.ServerName: true}
	privateKey, err := base64.RawURLEncoding.DecodeString(options.Reality.PrivateKey)
	if err != nil {
		return nil, E.Cause(err, "decode private key")
	}
	if len(privateKey) != 32 {
		return nil, E.New("invalid private key")
	}
	tlsConfig.PrivateKey = privateKey
	tlsConfig.MaxTimeDiff = time.Duration(options.Reality.MaxTimeDifference)

	tlsConfig.ShortIds = make(map[[8]byte]bool)
	if len(options.Reality.ShortID) == 0 {
		tlsConfig.ShortIds[[8]byte{0}] = true
	} else {
		for i, shortIDString := range options.Reality.ShortID {
			// Checked before the decode for the reason given in the client: hex.Decode does not
			// respect dst's capacity, so an over-long id panics inside the decoder and the
			// post-decode length test is unreachable.
			if len(shortIDString) > 16 {
				return nil, E.New("invalid short_id[", i, "]: ", shortIDString)
			}
			var shortID [8]byte
			decodedLen, err := hex.Decode(shortID[:], []byte(shortIDString))
			if err != nil {
				return nil, E.Cause(err, "decode short_id[", i, "]: ", shortIDString)
			}
			if decodedLen > 8 {
				return nil, E.New("invalid short_id[", i, "]: ", shortIDString)
			}
			tlsConfig.ShortIds[shortID] = true
		}
	}

	handshakeDialer, err := dialer.New(ctx, options.Reality.Handshake.DialerOptions, options.Reality.Handshake.ServerIsDomain())
	if err != nil {
		return nil, err
	}
	tlsConfig.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		return handshakeDialer.DialContext(ctx, network, M.ParseSocksaddr(addr))
	}

	if options.ECH != nil && options.ECH.Enabled {
		return nil, E.New("Reality is conflict with ECH")
	}
	var handshakeTimeout time.Duration
	if options.HandshakeTimeout > 0 {
		handshakeTimeout = options.HandshakeTimeout.Build()
	} else {
		handshakeTimeout = C.TCPTimeout
	}
	var config ServerConfig = &RealityServerConfig{
		config:           &tlsConfig,
		handshakeTimeout: handshakeTimeout,
	}
	if options.KernelTx || options.KernelRx {
		if !C.IsLinux {
			return nil, E.New("kTLS is only supported on Linux")
		}
		config = &KTlSServerConfig{
			ServerConfig: config,
			logger:       logger,
			kernelTx:     options.KernelTx,
			kernelRx:     options.KernelRx,
		}
	}
	return config, nil
}

func (c *RealityServerConfig) ServerName() string {
	return c.config.ServerName
}

func (c *RealityServerConfig) SetServerName(serverName string) {
	c.config.ServerName = serverName
}

func (c *RealityServerConfig) NextProtos() []string {
	return c.config.NextProtos
}

func (c *RealityServerConfig) SetNextProtos(nextProto []string) {
	c.config.NextProtos = nextProto
}

func (c *RealityServerConfig) HandshakeTimeout() time.Duration {
	return c.handshakeTimeout
}

func (c *RealityServerConfig) SetHandshakeTimeout(timeout time.Duration) {
	c.handshakeTimeout = timeout
}

func (c *RealityServerConfig) STDConfig() (*tls.Config, error) {
	return nil, E.New("unsupported usage for reality")
}

func (c *RealityServerConfig) Client(conn net.Conn) (Conn, error) {
	return ClientHandshake(context.Background(), conn, c)
}

func (c *RealityServerConfig) Start() error {
	return nil
}

func (c *RealityServerConfig) Close() error {
	return nil
}

func (c *RealityServerConfig) Server(conn net.Conn) (Conn, error) {
	return ServerHandshake(context.Background(), conn, c)
}

func (c *RealityServerConfig) ServerHandshake(ctx context.Context, conn net.Conn) (Conn, error) {
	// The pinned uTLS REALITY server reads the ClientHello and the camouflage target's flight on
	// `context.Background()`: ServerHandshake's budget never reaches either read. A client that
	// completes the TCP connection and then sends nothing therefore held this call - and one
	// goroutine per socket - forever, and `handshake_timeout` was accepted but ineffective.
	//
	// The budget is enforced on the two sockets those reads block on. Both have to be closed:
	// the greeting is read from `conn`, the target's flight from the dialed camouflage
	// connection, and closing only one leaves the other goroutine (and this call) waiting.
	if c.handshakeTimeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, c.handshakeTimeout)
		defer cancel()
	}
	tlsConfig := c.config
	var (
		targetAccess sync.Mutex
		target       net.Conn
	)
	if dialContext := c.config.DialContext; dialContext != nil {
		perConnectionConfig := c.config.Clone()
		perConnectionConfig.DialContext = func(dialCtx context.Context, network string, address string) (net.Conn, error) {
			dialed, err := dialContext(dialCtx, network, address)
			if err != nil {
				return nil, err
			}
			targetAccess.Lock()
			target = dialed
			aborted := ctx.Err() != nil
			targetAccess.Unlock()
			if aborted {
				// The budget ended while the dial was in flight; the cancellation watcher has
				// already run and would never see this connection.
				_ = dialed.Close()
				return nil, context.Cause(ctx)
			}
			return dialed, nil
		}
		tlsConfig = perConnectionConfig
	}
	stopCloseOnCancel := context.AfterFunc(ctx, func() {
		_ = conn.Close()
		targetAccess.Lock()
		if target != nil {
			_ = target.Close()
		}
		targetAccess.Unlock()
	})
	defer stopCloseOnCancel()

	tlsConn, err := utls.RealityServer(ctx, conn, tlsConfig)
	if !stopCloseOnCancel() && err == nil {
		// The budget expired while the handshake was completing; its sockets were closed under
		// it, so a "successful" connection here would be unusable. Same rule as the standard
		// library's handshake context.
		return nil, context.Cause(ctx)
	}
	if err != nil {
		return nil, err
	}
	return &realityConnWrapper{Conn: tlsConn}, nil
}

func (c *RealityServerConfig) Clone() Config {
	return &RealityServerConfig{
		config:           c.config.Clone(),
		handshakeTimeout: c.handshakeTimeout,
	}
}

var _ Conn = (*realityConnWrapper)(nil)

type realityConnWrapper struct {
	*utls.Conn
}

func (c *realityConnWrapper) ConnectionState() ConnectionState {
	state := c.Conn.ConnectionState()
	//nolint:staticcheck
	return tls.ConnectionState{
		Version:                     state.Version,
		HandshakeComplete:           state.HandshakeComplete,
		DidResume:                   state.DidResume,
		CipherSuite:                 state.CipherSuite,
		NegotiatedProtocol:          state.NegotiatedProtocol,
		NegotiatedProtocolIsMutual:  state.NegotiatedProtocolIsMutual,
		ServerName:                  state.ServerName,
		PeerCertificates:            state.PeerCertificates,
		VerifiedChains:              state.VerifiedChains,
		SignedCertificateTimestamps: state.SignedCertificateTimestamps,
		OCSPResponse:                state.OCSPResponse,
		TLSUnique:                   state.TLSUnique,
	}
}

func (c *realityConnWrapper) Upstream() any {
	return c.Conn
}

// Due to low implementation quality, the reality server intercepted half close and caused memory leaks.
// We fixed it by calling Close() directly.
func (c *realityConnWrapper) CloseWrite() error {
	return c.Close()
}

func (c *realityConnWrapper) ReaderReplaceable() bool {
	return true
}

func (c *realityConnWrapper) WriterReplaceable() bool {
	return false
}
