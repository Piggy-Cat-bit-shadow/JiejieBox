package tls

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"os"
	"strings"
	"time"

	"github.com/sagernet/sing-box/common/badtls"
	"github.com/sagernet/sing-box/common/resourceguard"
	tf "github.com/sagernet/sing-box/common/tlsfragment"
	"github.com/sagernet/sing-box/common/tlsspoof"
	"github.com/sagernet/sing-box/common/trafficclass"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	aTLS "github.com/sagernet/sing/common/tls"
)

var errMissingServerName = E.New("missing server_name or insecure=true")

func resolveServerName(serverAddress string, options option.OutboundTLSOptions, allowEmptyServerName bool) (string, error) {
	var serverName string
	if options.ServerName != "" {
		serverName = options.ServerName
	} else if serverAddress != "" {
		serverName = serverAddress
	}
	if serverName == "" && !options.Insecure && !allowEmptyServerName {
		return "", errMissingServerName
	}
	return serverName, nil
}

type clientHelloOptions struct {
	fragment              option.TLSFragment
	fragmentFallbackDelay time.Duration
	spoof                 string
	spoofMethod           tlsspoof.Method
}

func parseClientHelloOptions(serverName string, options option.OutboundTLSOptions) (clientHelloOptions, error) {
	spoof, method, err := tlsspoof.ParseOptions(options.Spoof, options.SpoofMethod)
	if err != nil {
		return clientHelloOptions{}, err
	}
	if spoof != "" {
		if options.DisableSNI || serverName == "" || M.ParseAddr(serverName).IsValid() {
			return clientHelloOptions{}, E.New("`spoof` requires TLS ClientHello with SNI")
		}
		if strings.EqualFold(spoof, serverName) {
			return clientHelloOptions{}, E.New("`spoof` must differ from `server_name`")
		}
	}
	return clientHelloOptions{
		fragment:              options.Fragment,
		fragmentFallbackDelay: time.Duration(options.FragmentFallbackDelay),
		spoof:                 spoof,
		spoofMethod:           method,
	}, nil
}

func (o clientHelloOptions) wrapConn(ctx context.Context, conn net.Conn) (net.Conn, error) {
	if o.fragment != "" {
		fragmentConn, err := tf.NewConn(conn, ctx, o.fragment, o.fragmentFallbackDelay)
		if err != nil {
			return nil, err
		}
		conn = fragmentConn
	}
	if o.spoof != "" {
		return tlsspoof.NewConn(conn, o.spoofMethod, o.spoof)
	}
	return conn, nil
}

func NewDialerFromOptions(ctx context.Context, logger logger.ContextLogger, dialer N.Dialer, serverAddress string, options option.OutboundTLSOptions) (N.Dialer, error) {
	if !options.Enabled {
		return dialer, nil
	}
	config, err := NewClientWithOptions(ClientOptions{
		Context:       ctx,
		Logger:        logger,
		ServerAddress: serverAddress,
		Options:       options,
	})
	if err != nil {
		return nil, err
	}
	return NewDialer(dialer, config), nil
}

func NewClient(ctx context.Context, logger logger.ContextLogger, serverAddress string, options option.OutboundTLSOptions) (Config, error) {
	return NewClientWithOptions(ClientOptions{
		Context:       ctx,
		Logger:        logger,
		ServerAddress: serverAddress,
		Options:       options,
	})
}

type ClientOptions struct {
	Context              context.Context
	Logger               logger.ContextLogger
	ServerAddress        string
	Options              option.OutboundTLSOptions
	AllowEmptyServerName bool
	KTLSCompatible       bool
}

func NewClientWithOptions(options ClientOptions) (Config, error) {
	if !options.Options.Enabled {
		return nil, nil
	}
	if !options.KTLSCompatible {
		if options.Options.KernelTx {
			options.Logger.Warn("enabling kTLS TX in current scenarios will definitely reduce performance, please checkout https://sing-box.sagernet.org/en/docs/configuration/shared/tls/#kernel_tx")
		}
	}
	if options.Options.KernelRx {
		options.Logger.Warn("enabling kTLS RX will definitely reduce performance, please checkout https://sing-box.sagernet.org/en/docs/configuration/shared/tls/#kernel_rx")
	}
	switch options.Options.Engine {
	case "", C.TLSEngineGo:
	case C.TLSEngineApple:
		return newAppleClient(options.Context, options.Logger, options.ServerAddress, options.Options, options.AllowEmptyServerName)
	case C.TLSEngineWindows:
		return newWindowsClient(options.Context, options.Logger, options.ServerAddress, options.Options, options.AllowEmptyServerName)
	default:
		return nil, E.New("unknown tls engine: ", options.Options.Engine)
	}
	if options.Options.Reality != nil && options.Options.Reality.Enabled {
		return newRealityClient(options.Context, options.Logger, options.ServerAddress, options.Options, options.AllowEmptyServerName)
	} else if options.Options.UTLS != nil && options.Options.UTLS.Enabled {
		return newUTLSClient(options.Context, options.Logger, options.ServerAddress, options.Options, options.AllowEmptyServerName)
	}
	return newSTDClient(options.Context, options.Logger, options.ServerAddress, options.Options, options.AllowEmptyServerName)
}

func ClientHandshake(ctx context.Context, conn net.Conn, config Config) (Conn, error) {
	// This is also the handshake seam for protocols that already dialed their own
	// connection (ShadowTLS, the gRPC credential fallback, TrustTunnel's HTTP/2 leg).
	// Those callers never go through defaultDialer.DialTLSContext, where the shared
	// admission gate lived, so a direct call could create a TLS connection while the
	// process budget was saturated. Admit here as well; a nested seam sees the
	// HeldPermit marker and reuses its caller's one permit instead of charging twice.
	return handshakeWithAdmissionFor(ctx, "", func(adoptedCtx context.Context) (Conn, error) {
		tlsConn, err := clientHandshakeWithDiagnostic(adoptedCtx, conn, config)
		if err != nil {
			return nil, err
		}
		readWaitConn, err := badtls.NewReadWaitConn(tlsConn)
		if err == nil {
			return readWaitConn, nil
		} else if err != os.ErrInvalid {
			return nil, err
		}
		return tlsConn, nil
	})
}

type Dialer interface {
	N.Dialer
	DialTLSContext(ctx context.Context, destination M.Socksaddr) (Conn, error)
}

type defaultDialer struct {
	dialer N.Dialer
	config Config
}

func NewDialer(dialer N.Dialer, config Config) Dialer {
	return &defaultDialer{dialer, config}
}

func (d *defaultDialer) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	if N.NetworkName(network) != N.NetworkTCP {
		return nil, os.ErrInvalid
	}
	return d.DialTLSContext(ctx, destination)
}

func (d *defaultDialer) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	return nil, os.ErrInvalid
}

func (d *defaultDialer) DialTLSContext(ctx context.Context, destination M.Socksaddr) (Conn, error) {
	return handshakeWithAdmissionFor(ctx, destination.String(), func(dialCtx context.Context) (Conn, error) {
		return d.dialContext(dialCtx, destination)
	})
}

// handshakeWithAdmission runs one TLS dial under the process admission policy.
//
// # Why the shared TLS dialer, and not each outbound
//
// Every TLS-based outbound - Trojan, VLESS, VMess, the HTTP transports, DoT/DoH - builds this
// dialer, and each logical stream they open is a TCP connect plus a full TLS handshake. Before
// this, only AnyTLS was admitted, so a memory storm driven by any of the others was unbounded
// even though the cost per stream is the same. One seam here covers all of them instead of
// copying an admission call into a dozen outbounds, and it sits before the handshake - the point
// where the buffers, the key exchange and the per-connection goroutines begin.
//
// # Why it can be skipped
//
// An outbound that already admits at its own seam (AnyTLS) marks the context, and this function
// then runs the dial without taking a second permit: one handshake, one slot. Without that, the
// two gates would halve the effective limit and queue the same dial twice.
//
// On a process with no budget the guard is nil and Acquire returns (nil, nil): one nil check and
// the old behaviour.
func handshakeWithAdmission(ctx context.Context, dial func(ctx context.Context) (Conn, error)) (Conn, error) {
	return handshakeWithAdmissionFor(ctx, "", dial)
}

// handshakeWithAdmissionFor is handshakeWithAdmission with the destination the handshake is aimed
// at. The key scopes the fast-fail rate window: a storm against one outbound server must not delay
// the first handshake of another. The empty key keeps the original process-global behaviour for
// callers that do not name a destination.
func handshakeWithAdmissionFor(ctx context.Context, key string, dial func(ctx context.Context) (Conn, error)) (Conn, error) {
	if leaseCtx, release, retained := resourceguard.RetainPermitLease(ctx); retained {
		defer release()
		return dial(leaseCtx)
	}
	// The class travels in the context (route/conn.go attaches it at the dial site). A flow a person
	// is waiting on may use the interactive reserve, exactly as the AnyTLS seam allows; without this
	// mapping every TLS outbound would ignore the reserve and the priority would exist on one
	// protocol only.
	class := resourceguard.ClassNormal
	if flowClass, loaded := trafficclass.ClassFromContext(ctx); loaded && flowClass.IsHighPriority() {
		class = resourceguard.ClassInteractive
	}
	permit, err := resourceguard.FromContext(ctx).AcquireFor(ctx, class, key)
	if err != nil {
		return nil, err
	}
	leaseCtx, releaseLease := resourceguard.WithPermitLease(ctx, permit)
	defer releaseLease()
	// The clock starts after the permit, not before it: queueing at the gate is this process's own
	// backpressure, and counting it as creation time would hide a genuinely fast failure behind a
	// wait the far side never caused. With the clock outside, a queued refusal looked slower than
	// the fast-fail window and never armed the rate limit.
	started := time.Now()
	// The marker goes into the context the dial runs with, not just the one this function
	// returns. A detour, chain or fallback makes one logical dial re-enter this seam: the outer
	// outbound's handshake dials through another outbound, which performs its own handshake.
	// Without the marker the outer would hold the only slot while waiting for the inner, and the
	// inner would wait for the outer to finish - a stall that ends in a queue timeout with
	// nothing wrong on the network. One logical dial may hold at most one handshake permit.
	conn, dialErr := dial(leaseCtx)
	resourceguard.FromContext(ctx).ObserveOutcomeFor(key, started, dialErr)
	return conn, dialErr
}

// connectionHandoff is implemented by a handshake error whose connection is still
// owned by the handshake implementation and must not be closed by the caller.
//
// REALITY needs it: when verification fails it answers like the camouflage site and
// performs that exchange on the same socket after the failure is reported, so the
// caller closing the socket would abort the very exchange that makes the failure look
// like an ordinary TLS client. The handshake implementation closes the socket when
// its fallback ends.
type connectionHandoff interface {
	ConnectionHandedOff() bool
}

func isHandedOff(err error) bool {
	var handoff connectionHandoff
	return errors.As(err, &handoff) && handoff.ConnectionHandedOff()
}

func (d *defaultDialer) dialContext(ctx context.Context, destination M.Socksaddr) (Conn, error) {
	return handshakeWithECHRetry(ctx, d.config, func(ctx context.Context) (net.Conn, error) {
		return d.dialer.DialContext(ctx, N.NetworkTCP, destination)
	}, clientHandshakeWithDiagnostic)
}

// handshakeWithECHRetry dials a connection and performs the client handshake on it,
// retrying once when the peer rejects the ECH config list in use.
//
// # Why the retry is bound to the dial
//
// crypto/tls reports the rejection as ECHRejectionError, carrying the config list
// the peer currently accepts, but the connection that carried it is already past
// its ClientHello: the retry needs a NEW connection. This function therefore takes
// the dial, and the two seams that own one share it - defaultDialer (every outbound
// built on tls.NewDialer) and common/httpclient's dialTLS (the HTTP transports and
// the H3 fallback).
//
// The seams that receive an established connection - ClientHandshake itself, the
// gRPC credentials and TrustTunnel's sing aTLS handshake - cannot adopt the list
// here: re-dialling is not theirs to do. They report the rejection, and the list is
// dropped with the connection. That is a real coverage boundary, not a silent one:
// see the retry tests in ech_retry_test.go.
//
// # Why exactly once
//
// The retry list is the peer's current answer. A second rejection means the answer
// and the peer disagree again, and looping would turn a configuration error into a
// dial storm.
func handshakeWithECHRetry(ctx context.Context, config Config, dial func(ctx context.Context) (net.Conn, error), handshake func(ctx context.Context, conn net.Conn, config Config) (aTLS.Conn, error)) (aTLS.Conn, error) {
	for attempt := 0; ; attempt++ {
		conn, err := dial(ctx)
		if err != nil {
			if conn != nil {
				_ = conn.Close()
			}
			return nil, err
		}
		tlsConn, handshakeErr := handshake(ctx, conn, config)
		if handshakeErr == nil {
			return tlsConn, nil
		}
		// A handed-off connection belongs to the fallback that is still using it
		// (REALITY answers like the camouflage site after reporting the failure).
		if !isHandedOff(handshakeErr) {
			conn.Close()
		}
		if attempt > 0 {
			return nil, handshakeErr
		}
		var echErr *tls.ECHRejectionError
		if !errors.As(handshakeErr, &echErr) || len(echErr.RetryConfigList) == 0 {
			return nil, handshakeErr
		}
		if !applyECHRetryConfigList(config, echErr.RetryConfigList) {
			return nil, handshakeErr
		}
		// Bind the peer's list to the redial that follows. It travels in this dial's
		// context, not on the config: the config may be shared by concurrent dials,
		// and the list answers THIS rejection. A TTL=0 DNS answer is never fresh, so
		// without the binding the retry would ask DNS again and could receive the
		// list the peer just rejected (TP-P1-02).
		ctx = context.WithValue(ctx, echRetryConfigListKey{}, append([]byte(nil), echErr.RetryConfigList...))
	}
}

// ClientHandshakeWithRetry dials with dial and performs the standard client
// handshake, retrying once with the config list a peer supplied in an ECH rejection.
// Use it at a seam that owns its dial; a seam that is only handed a connection
// cannot retry and must use ClientHandshake.
func ClientHandshakeWithRetry(ctx context.Context, config Config, dial func(ctx context.Context) (net.Conn, error)) (Conn, error) {
	// common/httpclient's HTTP/1.1 and HTTP/2 transports perform their TLS handshake
	// here (its H3 path has its own admission hook). Without this outer permit the raw
	// dial came before any admission, and the ClientHandshake call below did not hold
	// one either. Admit the whole attempt before the dial: the permit also survives
	// the one ECH re-dial, because handshakeWithECHRetry derives the retry context
	// from the one it is given.
	return handshakeWithAdmissionFor(ctx, "", func(adoptedCtx context.Context) (Conn, error) {
		return handshakeWithECHRetry(adoptedCtx, config, dial, ClientHandshake)
	})
}

func (d *defaultDialer) Upstream() any {
	return d.dialer
}
