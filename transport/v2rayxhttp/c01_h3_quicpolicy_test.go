//go:build with_xhttp && with_quic

package v2rayxhttp

// lx: P3 C01③ — the HTTP/3 construction point converts the shared QUIC policy.
//
// Two shared facts have to reach the hand-built quic.Config on http3.go:
//
//  1. the Box's QUIC receive-window policy (common/quicpolicy), which every
//     other QUIC outbound converts at construction. The transport builds its own
//     quic.Config, so without this it keeps the library's 8 MiB / 20 MiB windows
//     while the rest of an iOS Network Extension is bounded by the platform
//     policy;
//  2. the proven QUIC-payload ceiling of a fixed-MTU lower tunnel (detour). A
//     packet larger than that path carries is dropped or fragmented, and the
//     handshake then fails with nothing naming the cause.
//
// The two are applied the way hysteria2 applies them
// (protocol/hysteria2/outbound.go:239-263 + applyReceiveWindowPolicy): the
// ceilings always, the advertised grants only when this connection's handshake
// parameters are its own. XHTTP pins the Chrome QUIC profile (ChromeParrot) by
// default, and quic-go replaces both advertised windows with the prototype's
// after every other setting — writing a grant there would look applied and not
// be. The ceiling is different: quic-go applies InitialPacketSizeCeiling AFTER
// the fingerprint override, so it holds even with ChromeParrot on.

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/dialer"
	"github.com/sagernet/sing-box/common/quicpolicy"
	boxTLS "github.com/sagernet/sing-box/common/tls"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

// h3TestTLS builds an HTTP/3-capable TLS config. disableSNI turns the Chrome QUIC
// profile off (quic-go refuses VerifyConnection with ChromeParrot), which is the
// one configuration whose handshake parameters belong to this transport.
func h3TestTLS(t *testing.T, disableSNI bool) boxTLS.Config {
	t.Helper()
	options := option.OutboundTLSOptions{
		Enabled:    true,
		ServerName: "localhost",
		ALPN:       []string{"h3"},
		Insecure:   true,
	}
	if disableSNI {
		options.Insecure = false
		options.DisableSNI = true
		options.CertificatePublicKeySHA256 = nil
	}
	config, err := boxTLS.NewClient(context.Background(), log.NewNOPFactory().Logger(), "localhost", options)
	if err != nil {
		t.Fatalf("TLS config: %v", err)
	}
	return config
}

// h3TransportQUICConfig builds one pooled H3 connection and returns the QUIC
// config the transport will hand to quic-go.
func h3TransportQUICConfig(t *testing.T, ctx context.Context, config boxTLS.Config, d N.Dialer) (*http3XmuxConn, error) {
	t.Helper()
	newConn, err := newHTTP3Transport(ctx, d, M.ParseSocksaddr("127.0.0.1:443"), config, 0, func(string) {}, nil)
	if err != nil {
		return nil, err
	}
	conn := newConn().(*http3XmuxConn)
	t.Cleanup(conn.Close)
	return conn, nil
}

// TestHTTP3AppliesQUICReceiveWindowCeilings pins the half that is safe with any
// handshake: the local auto-tuning maxima are never advertised, so the Chrome
// fingerprint cannot replace them.
func TestHTTP3AppliesQUICReceiveWindowCeilings(t *testing.T) {
	windows := quicpolicy.DefaultNetworkExtensionReceiveWindows()
	ctx := quicpolicy.NewContext(context.Background(), windows)
	conn, err := h3TransportQUICConfig(t, ctx, h3TestTLS(t, false), N.SystemDialer)
	if err != nil {
		t.Fatalf("newHTTP3Transport: %v", err)
	}
	quicConfig := conn.transport.QUICConfig
	if quicConfig.MaxStreamReceiveWindow != windows.MaxStream ||
		quicConfig.MaxConnectionReceiveWindow != windows.MaxConnection {
		t.Fatalf("maxima = %d/%d, want %d/%d from the policy",
			quicConfig.MaxStreamReceiveWindow, quicConfig.MaxConnectionReceiveWindow,
			windows.MaxStream, windows.MaxConnection)
	}
	// ChromeParrot owns the advertised windows: the policy's grants must NOT be
	// written, because quic-go would silently replace them.
	if quicConfig.InitialStreamReceiveWindow != 0 || quicConfig.InitialConnectionReceiveWindow != 0 {
		t.Fatalf("initial windows = %d/%d, want them left to the Chrome profile",
			quicConfig.InitialStreamReceiveWindow, quicConfig.InitialConnectionReceiveWindow)
	}
}

// TestHTTP3AppliesQUICReceiveWindowGrantsWhenTheHandshakeIsOurs pins the other
// half: with the Chrome profile off, both advertised windows are the policy's.
func TestHTTP3AppliesQUICReceiveWindowGrantsWhenTheHandshakeIsOurs(t *testing.T) {
	windows := quicpolicy.DefaultNetworkExtensionReceiveWindows()
	ctx := quicpolicy.NewContext(context.Background(), windows)
	conn, err := h3TransportQUICConfig(t, ctx, h3TestTLS(t, true), N.SystemDialer)
	if err != nil {
		t.Fatalf("newHTTP3Transport: %v", err)
	}
	quicConfig := conn.transport.QUICConfig
	if quicConfig.ChromeParrot {
		t.Fatal("ChromeParrot left on for a config with VerifyConnection")
	}
	if quicConfig.InitialStreamReceiveWindow != windows.InitialStream ||
		quicConfig.InitialConnectionReceiveWindow != windows.InitialConnection {
		t.Fatalf("initial windows = %d/%d, want %d/%d from the policy",
			quicConfig.InitialStreamReceiveWindow, quicConfig.InitialConnectionReceiveWindow,
			windows.InitialStream, windows.InitialConnection)
	}
	if quicConfig.MaxStreamReceiveWindow != windows.MaxStream ||
		quicConfig.MaxConnectionReceiveWindow != windows.MaxConnection {
		t.Fatalf("maxima = %d/%d, want %d/%d from the policy",
			quicConfig.MaxStreamReceiveWindow, quicConfig.MaxConnectionReceiveWindow,
			windows.MaxStream, windows.MaxConnection)
	}
}

// TestHTTP3WithoutAQUICPolicyKeepsTheLibraryDefaults pins the fallback: a Box
// that installs no policy gets exactly the previous configuration.
func TestHTTP3WithoutAQUICPolicyKeepsTheLibraryDefaults(t *testing.T) {
	conn, err := h3TransportQUICConfig(t, context.Background(), h3TestTLS(t, false), N.SystemDialer)
	if err != nil {
		t.Fatalf("newHTTP3Transport: %v", err)
	}
	quicConfig := conn.transport.QUICConfig
	if quicConfig.InitialStreamReceiveWindow != 0 || quicConfig.InitialConnectionReceiveWindow != 0 ||
		quicConfig.MaxStreamReceiveWindow != 0 || quicConfig.MaxConnectionReceiveWindow != 0 {
		t.Fatalf("windows = %d/%d/%d/%d, want every window untouched without a policy",
			quicConfig.InitialStreamReceiveWindow, quicConfig.InitialConnectionReceiveWindow,
			quicConfig.MaxStreamReceiveWindow, quicConfig.MaxConnectionReceiveWindow)
	}
	if quicConfig.InitialPacketSizeCeiling != 0 {
		t.Fatalf("InitialPacketSizeCeiling = %d, want 0 for a direct dial", quicConfig.InitialPacketSizeCeiling)
	}
}

// namedDialer is a dialer chain of one link that names a detour, which is the
// shape the XHTTP transport receives for a VLESS outbound with `detour` set.
type namedDialer struct {
	N.Dialer
	name string
}

func (d namedDialer) DetourName() string { return d.name }

// TestHTTP3AppliesTheDetourQUICPayloadCeiling pins the InitialPacketSizeCeiling
// conversion. 1420-byte inner MTU over IPv4 leaves 1420-20-8 = 1392 bytes of QUIC
// payload, the same arithmetic hysteria2 and MASQUE use.
func TestHTTP3AppliesTheDetourQUICPayloadCeiling(t *testing.T) {
	original := detourPathCapacity
	detourPathCapacity = func(_ context.Context, tag string) dialer.PathCapacity {
		if tag != "wg-out" {
			return dialer.PathCapacity{}
		}
		return dialer.PathCapacity{InnerMTU: 1420, Family: dialer.IPFamilyIPv4, Known: true}
	}
	t.Cleanup(func() { detourPathCapacity = original })

	conn, err := h3TransportQUICConfig(t, context.Background(), h3TestTLS(t, false), namedDialer{Dialer: N.SystemDialer, name: "wg-out"})
	if err != nil {
		t.Fatalf("newHTTP3Transport: %v", err)
	}
	if got := conn.transport.QUICConfig.InitialPacketSizeCeiling; got != 1392 {
		t.Fatalf("InitialPacketSizeCeiling = %d, want 1392 (1420 inner MTU minus IPv4+UDP headers)", got)
	}
}

// TestHTTP3WithoutADetourHasNoCeiling pins the preserve-existing-behaviour rule:
// a dialer chain that names no fixed-capacity tunnel must not gain a cap.
func TestHTTP3WithoutADetourHasNoCeiling(t *testing.T) {
	original := detourPathCapacity
	detourPathCapacity = func(context.Context, string) dialer.PathCapacity {
		t.Fatal("DetourPathCapacity called for a chain that names no detour")
		return dialer.PathCapacity{}
	}
	t.Cleanup(func() { detourPathCapacity = original })

	conn, err := h3TransportQUICConfig(t, context.Background(), h3TestTLS(t, false), N.SystemDialer)
	if err != nil {
		t.Fatalf("newHTTP3Transport: %v", err)
	}
	if got := conn.transport.QUICConfig.InitialPacketSizeCeiling; got != 0 {
		t.Fatalf("InitialPacketSizeCeiling = %d, want 0", got)
	}
}

// TestHTTP3RefusesAPathTooSmallForAQUICInitial pins the configuration-level
// impossibility: a proven payload budget below the RFC 9000 minimum cannot carry
// a conforming handshake, and clamping would produce one no peer accepts.
func TestHTTP3RefusesAPathTooSmallForAQUICInitial(t *testing.T) {
	original := detourPathCapacity
	detourPathCapacity = func(context.Context, string) dialer.PathCapacity {
		return dialer.PathCapacity{InnerMTU: 1200, Family: dialer.IPFamilyIPv4, Known: true}
	}
	t.Cleanup(func() { detourPathCapacity = original })

	_, err := newHTTP3Transport(context.Background(), namedDialer{Dialer: N.SystemDialer, name: "wg-out"},
		M.ParseSocksaddr("127.0.0.1:443"), h3TestTLS(t, false), 0, func(string) {}, nil)
	if err == nil {
		t.Fatal("newHTTP3Transport accepted a path that cannot carry a QUIC Initial packet")
	}
	if !strings.Contains(err.Error(), "cannot carry a QUIC Initial packet") {
		t.Fatalf("error = %v, want it to name the path's impossibility", err)
	}
}

// TestHTTP3CeilingClampsToTheRepresentableRange pins the uint16 conversion: a
// proven ceiling above what quic.Config can express must clamp, not wrap to zero
// (which would REMOVE the cap).
func TestHTTP3CeilingClampsToTheRepresentableRange(t *testing.T) {
	original := detourPathCapacity
	detourPathCapacity = func(context.Context, string) dialer.PathCapacity {
		return dialer.PathCapacity{InnerMTU: 70000, Family: dialer.IPFamilyIPv4, Known: true}
	}
	t.Cleanup(func() { detourPathCapacity = original })

	conn, err := h3TransportQUICConfig(t, context.Background(), h3TestTLS(t, false), namedDialer{Dialer: N.SystemDialer, name: "wg-out"})
	if err != nil {
		t.Fatalf("newHTTP3Transport: %v", err)
	}
	if got := conn.transport.QUICConfig.InitialPacketSizeCeiling; got != 65535 {
		t.Fatalf("InitialPacketSizeCeiling = %d, want the uint16 maximum", got)
	}
}

// TestHTTP3KeepAlivePeriodIsIndependentOfThePolicy keeps the existing h3 keepalive
// contract in the same file as the new policy wiring: the policy must not have
// replaced the per-connection values.
func TestHTTP3KeepAlivePeriodIsIndependentOfThePolicy(t *testing.T) {
	windows := quicpolicy.DefaultNetworkExtensionReceiveWindows()
	ctx := quicpolicy.NewContext(context.Background(), windows)
	newConn, err := newHTTP3Transport(ctx, N.SystemDialer, M.ParseSocksaddr("127.0.0.1:443"), h3TestTLS(t, false), 25*time.Second, func(string) {}, nil)
	if err != nil {
		t.Fatalf("newHTTP3Transport: %v", err)
	}
	conn := newConn().(*http3XmuxConn)
	defer conn.Close()
	if got := conn.transport.QUICConfig.KeepAlivePeriod; got != 25*time.Second {
		t.Fatalf("KeepAlivePeriod = %v, want 25s", got)
	}
}
