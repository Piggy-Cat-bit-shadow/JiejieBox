//go:build with_quic

package http

import (
	"context"
	"errors"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/quic-go/congestion"
	"github.com/sagernet/quic-go/http3"
	"github.com/sagernet/sing-box/common/httpclient"
	"github.com/sagernet/sing-box/common/listener"
	"github.com/sagernet/sing-box/common/tls"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-quic"
	congestion_meta1 "github.com/sagernet/sing-quic/congestion_meta1"
	congestion_meta2 "github.com/sagernet/sing-quic/congestion_meta2"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"
)

func init() {
	ConfigureHTTP3ListenerFunc = func(ctx context.Context, logger logger.Logger, listener *listener.Listener, handler http.Handler, tlsConfig tls.ServerConfig, options option.QUICOptions, maxHeaderBytes int) (io.Closer, error) {
		err := qtls.ConfigureHTTP3(tlsConfig)
		if err != nil {
			return nil, err
		}
		udpConn, err := listener.ListenUDP()
		if err != nil {
			return nil, err
		}
		quicConfig := httpclient.NewQUICConfig(options)
		// MaxIncomingStreams is deliberately NOT forced to 1 << 60 here.
		//
		// 1 << 60 is quic-go's INTERNAL "effectively unlimited" clamp
		// (config.go validateConfig caps the field at that value), so setting it
		// explicitly disabled the only server-side bound on concurrent streams
		// this listener had. Neither reference does that: quic-go/masque-go and
		// quic-go/connect-ip-go both construct their server without touching the
		// field, which leaves quic-go's default of 100
		// (protocol.DefaultMaxIncomingStreams).
		//
		// An operator who genuinely needs more sets max_concurrent_streams, which
		// NewQUICConfig already honours above, per inbound. So the default is
		// bounded and the override is explicit, rather than the default being
		// unbounded.
		// 0-RTT is disabled on the proxy inbound.
		//
		// Why: a CONNECT is not a safe, idempotent request. It creates a tunnel,
		// and 0-RTT data is REPLAYABLE BY DESIGN, so a captured CONNECT could be
		// replayed by a network attacker. The HTTP/3 layer does not filter this
		// for us -- quic-go's own comment in http3/server.go says "It's the
		// client's responsibility to decide which requests are eligible for
		// 0-RTT" -- so a third-party client is free to send CONNECT as early data
		// if the server permits 0-RTT at all.
		//
		// Our own client already refuses to do so: it gates every CONNECT on
		// HandshakeComplete (see client_h3.go awaitHandshake). This setting makes
		// the server enforce the same rule for clients that do not.
		//
		// The cost is nil for the data path: session resumption still works, and
		// only the ability to send application data in the first flight is lost,
		// which for a proxy tunnel means one extra round trip on a resumed
		// connection. That is a fair trade for removing a replay vector on a
		// production inbound.
		quicConfig.Allow0RTT = false
		// The path manager is left at quic-go's default (enabled), which is what
		// both references get: neither masque-go nor connect-ip-go sets
		// DisablePathManager. Disabling migration is a production choice, so it
		// is opted into through quic_disable_path_manager rather than compiled
		// into the protocol default.
		quicConfig.DisablePathManager = options.DisablePathManager
		quicConfig.EnableDatagrams = true
		quicListener, err := qtls.ListenEarly(udpConn, tlsConfig, quicConfig)
		if err != nil {
			udpConn.Close()
			return nil, err
		}
		// Both server-side congestion knobs are resolved before the server
		// starts: bbr_profile (the pre-existing knob, whose "standard" the
		// production topology uses) and quic_congestion_control (previously
		// decoded and then ignored). They are mutually exclusive; the option
		// layer already refused a config that names both, so an error here means
		// a caller built option.QUICOptions directly.
		congestionControl, congestionErr := resolveServerCongestionControl(options)
		if congestionErr != nil {
			quicListener.Close()
			udpConn.Close()
			return nil, congestionErr
		}
		http3Server := &http3.Server{
			Handler:         handler,
			EnableDatagrams: true,
			// Connection-level faults are swallowed inside quic-go's per-connection goroutine:
			// handleConn's error is logged with s.Logger and never returned from ServeListener,
			// so without this the listener's exit classification never sees them. See
			// h3_server_log.go.
			Logger: newH3ServerLogger(logger, "http3 server"),
			// max_header_bytes must apply to HTTP/3 as well as HTTP/2. Without
			// this, the HTTP/3 server silently used http.DefaultMaxHeaderBytes
			// and the configured limit only affected the loopback HTTP/2
			// listener, which is the opposite of what the profile is for.
			MaxHeaderBytes: maxHeaderBytes,
			// idle_timeout is the HTTP/3 APPLICATION-layer idle timeout, which
			// is a different knob from quic.Config.MaxIdleTimeout.
			//
			// quic.Config.MaxIdleTimeout (set inside httpclient.NewQUICConfig)
			// is the QUIC transport idle timeout. It is refreshed by ANY packet
			// on the connection, including a bare PING, so a peer that does
			// nothing but PING can hold a fully established QUIC connection --
			// and all of its state -- open indefinitely without ever creating an
			// HTTP/3 request stream.
			//
			// http3.Server.IdleTimeout closes that gap. Measured against
			// quic-go v0.61.0-sing-box-mod.7 (http3/server_conn.go):
			//
			//   - the timer is armed when the connection is created;
			//   - handleRequestStream STOPS it as soon as a request stream
			//     arrives, so an in-flight request can never be killed by it;
			//   - clearStream RESETS it only when the LAST active stream goes
			//     away, so a long-lived CONNECT tunnel is safe for as long as it
			//     is open and restarts the countdown only once the connection is
			//     genuinely idle;
			//   - PING frames do not touch it at all ("activity at the QUIC layer
			//     like PING frames are not considered", http3/server.go).
			//
			// That is exactly the intended behaviour: authenticated long-lived
			// CONNECT tunnels are unaffected, while a connection that completes
			// the QUIC handshake and then never opens a request stream is
			// reclaimed. This closes the established-connection resource gap
			// without patching quic-go and without inventing a connection-count
			// cap that has no measured basis.
			//
			// Zero (the upstream default, and what an unselected profile leaves
			// here) disables the timer entirely, so upstream behaviour is
			// preserved when no profile is configured.
			IdleTimeout: time.Duration(options.IdleTimeout),
			ConnContext: func(ctx context.Context, conn *quic.Conn) context.Context {
				// A nil factory means "keep quic-go's default sender" (this
				// inbound's documented unset behaviour). Calling
				// SetCongestionControl with a nil cannot be expressed, so the
				// call is skipped rather than guarded.
				if congestionControl != nil {
					applyServerCongestionControl(conn, congestionControl(conn))
				}
				return log.ContextWithNewID(ctx)
			},
		}
		go func() {
			serveErr := http3Server.ServeListener(quicListener)
			udpConn.Close()
			// A listener that stops because the server is shutting down is
			// expected. Anything else is a real fault and stays an error - including a
			// QUIC protocol violation, which a plain closed/canceled test would hide
			// because quic-go's transport errors unwrap to net.ErrClosed.
			if serveErrorIsAFault(serveErr) {
				logger.Error("http3 server closed: ", serveErr)
			}
		}()
		return quicListener, nil
	}
	HTTP3StreamFunc = func(ctx context.Context, writer http.ResponseWriter) (DatagramStream, bool) {
		streamer, isStreamer := writer.(http3.HTTPStreamer)
		if !isStreamer {
			return nil, false
		}
		settingser, isSettingser := writer.(http3.Settingser)
		if !isSettingser {
			return nil, false
		}
		select {
		case <-settingser.ReceivedSettings():
		case <-ctx.Done():
			return nil, false
		}
		return &datagramStream{
			Stream:           streamer.HTTPStream(),
			datagramsEnabled: settingser.Settings().EnableDatagrams,
		}, true
	}
}

type datagramStream struct {
	*http3.Stream
	datagramsEnabled bool
	// writeAccess is the server-side counterpart of the mutex on
	// http3RequestDatagramStream: http3.Stream.Close reads the in-flight DATA frame
	// state that Write mutates, so a close from the reader goroutine must not overlap
	// a write from the handler/router goroutine. It is the same defect on the other
	// carrier, and the same ordering applies - arm the write deadline first, then
	// wait for the write it releases.
	writeAccess sync.Mutex
}

func (s *datagramStream) Write(p []byte) (int, error) {
	s.writeAccess.Lock()
	defer s.writeAccess.Unlock()
	return s.Stream.Write(p)
}

func (s *datagramStream) Close() error {
	s.Stream.SetWriteDeadline(time.Now())
	s.writeAccess.Lock()
	defer s.writeAccess.Unlock()
	s.Stream.CancelRead(0)
	return s.Stream.Close()
}

// DatagramsEnabled reports whether the peer negotiated HTTP Datagrams.
//
// This is the answer the session must use instead of a type assertion: the stream
// implements the interface either way, so the type says nothing about the
// capability. Reading it from the peer's SETTINGS is what makes the fallback
// decision correct.
func (s *datagramStream) DatagramsEnabled() bool {
	return s.datagramsEnabled
}

// translateDatagramSendError converts quic-go's size failure into the error the MASQUE
// session classifies.
//
// The subtraction accounts for the HTTP/3 framing this layer added on the caller's behalf
// (the quarter stream ID), so the ceiling reported to the session is the space left for
// the caller's own payload. Reporting quic-go's number unchanged would make every ICMP
// Packet Too Big one varint too large.
func (s *datagramStream) translateDatagramSendError(err error) error {
	if err == nil {
		return nil
	}
	var tooLarge *quic.DatagramTooLargeError
	if errors.As(err, &tooLarge) {
		return &DatagramTooLargeError{MaxPayloadSize: int(tooLarge.MaxDatagramPayloadSize) - VarintLen(uint64(s.Stream.StreamID()/4))}
	}
	return err
}

func (s *datagramStream) SendDatagram(payload []byte) error {
	if !s.datagramsEnabled {
		return ErrDatagramUnsupported
	}
	return s.translateDatagramSendError(s.Stream.SendDatagram(payload))
}

// SendDatagramOwned and SendDatagramsOwned are defined EXPLICITLY, and the reason is a
// real defect rather than symmetry.
//
// datagramStream embeds *http3.Stream, so before these methods existed the owned-send
// capabilities the MASQUE session type-asserts for (transportHTTP.AsOwnedDatagramSender /
// AsBatchOwnedDatagramSender) were satisfied by PROMOTION straight to the http3 methods.
// Those return quic-go's *quic.DatagramTooLargeError, while only SendDatagram above
// translated it. The MASQUE session therefore classified an oversize send from the server
// as "other", returned it from writePackets, and killed the tunnel instead of emitting
// ICMP Packet Too Big - the exact failure the PTB path exists to avoid, on the side that
// echoes the client's traffic.
//
// The translation must stay identical to SendDatagram's: the same oversize packet has to
// produce the same Packet Too Big ceiling whichever send path happened to be used.
func (s *datagramStream) SendDatagramOwned(payload http3.OwnedDatagramPayload) error {
	if !s.datagramsEnabled {
		return ErrDatagramUnsupported
	}
	return s.translateDatagramSendError(s.Stream.SendDatagramOwned(payload))
}

func (s *datagramStream) SendDatagramsOwned(payloads []http3.OwnedDatagramPayload) error {
	if !s.datagramsEnabled {
		return ErrDatagramUnsupported
	}
	return s.translateDatagramSendError(s.Stream.SendDatagramsOwned(payloads))
}

// parseBBRProfile maps an option name onto a profile that actually exists in
// congestion_meta2. Only these three are accepted; nothing is invented here.
func parseBBRProfile(name string) (func(conn *quic.Conn) congestion.CongestionControl, error) {
	// "" means "leave the library default", which is what an unconfigured
	// HTTP/3 server gets. It used to resolve to ProfileStandard, which made BBR
	// the protocol default rather than an explicit choice; the references set no
	// congestion control at all.
	if name == "" {
		return nil, nil
	}
	var profile congestion_meta2.Profile
	switch name {
	case option.BBRProfileStandard:
		profile = congestion_meta2.ProfileStandard
	case option.BBRProfileConservative:
		profile = congestion_meta2.ProfileConservative
	case option.BBRProfileAggressive:
		profile = congestion_meta2.ProfileAggressive
	default:
		return nil, E.New("unsupported bbr_profile: ", name)
	}
	return func(conn *quic.Conn) congestion.CongestionControl {
		return congestion_meta2.NewBbrSenderWithProfile(conn.InitialPacketSize(), profile)
	}, nil
}

// resolveServerCongestionControl maps the two server-side congestion knobs of an
// HTTP/3 inbound onto one sender factory.
//
// Rules (the option layer enforces the same set at configuration load):
//   - bbr_profile and quic_congestion_control are mutually exclusive;
//   - bbr_profile keeps its exact meaning and is applied first;
//   - otherwise "" / "default" keeps quic-go's own sender (Reno on this pin),
//     and cubic / bbr / reno select that algorithm explicitly.
//
// A nil factory with a nil error is the "leave the library default" case.
func resolveServerCongestionControl(options option.QUICOptions) (func(conn *quic.Conn) congestion.CongestionControl, error) {
	profile := options.BBRProfile.BBRProfileValue()
	if err := option.ValidateHTTP3ServerCongestionControl(profile, options.CongestionControl); err != nil {
		return nil, err
	}
	if profile != "" {
		return parseBBRProfile(profile)
	}
	switch options.CongestionControl {
	case "", "default":
		return nil, nil
	case "cubic":
		return func(conn *quic.Conn) congestion.CongestionControl {
			return congestion_meta1.NewCubicSender(congestion_meta1.DefaultClock{}, conn.InitialPacketSize(), false)
		}, nil
	case "bbr":
		// "bbr" without a profile means the standard profile: the same sender
		// quic_congestion_control: "bbr" selects on the client, and the same one
		// bbr_profile: "standard" selects on this server.
		return parseBBRProfile(option.BBRProfileStandard)
	case "reno":
		return func(conn *quic.Conn) congestion.CongestionControl {
			return congestion_meta1.NewCubicSender(congestion_meta1.DefaultClock{}, conn.InitialPacketSize(), true)
		}, nil
	}
	return nil, E.New("unknown quic_congestion_control: ", options.CongestionControl)
}

// applyServerCongestionControl is the last step before a sender is installed.
//
// Production assigns conn.SetCongestionControl. A *quic.Conn exposes no getter
// for its sender, so tests replace this function to observe which congestion
// control the configured option actually produced; leaving it a variable is what
// makes the runtime path assertable instead of only the resolver being tested.
var applyServerCongestionControl = func(conn *quic.Conn, sender congestion.CongestionControl) {
	conn.SetCongestionControl(sender)
}
