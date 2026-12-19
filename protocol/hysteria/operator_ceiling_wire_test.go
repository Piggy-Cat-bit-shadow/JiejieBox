package hysteria

import (
	"context"
	"crypto/tls"
	"net"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/option"
	qtls "github.com/sagernet/sing-quic"
	sqhysteria "github.com/sagernet/sing-quic/hysteria"

	"github.com/stretchr/testify/require"
)

type hysteriaRecordingPacketConn struct {
	conn net.PacketConn

	mu    sync.Mutex
	sizes []int

	first chan struct{}
	once  sync.Once
}

func newHysteriaRecordingPacketConn(conn net.PacketConn) *hysteriaRecordingPacketConn {
	return &hysteriaRecordingPacketConn{conn: conn, first: make(chan struct{})}
}

func (c *hysteriaRecordingPacketConn) WriteTo(p []byte, addr net.Addr) (int, error) {
	c.mu.Lock()
	c.sizes = append(c.sizes, len(p))
	c.mu.Unlock()
	c.once.Do(func() { close(c.first) })
	return c.conn.WriteTo(p, addr)
}

func (c *hysteriaRecordingPacketConn) ReadFrom(p []byte) (int, net.Addr, error) {
	return c.conn.ReadFrom(p)
}
func (c *hysteriaRecordingPacketConn) Close() error                  { return c.conn.Close() }
func (c *hysteriaRecordingPacketConn) LocalAddr() net.Addr           { return c.conn.LocalAddr() }
func (c *hysteriaRecordingPacketConn) SetDeadline(t time.Time) error { return c.conn.SetDeadline(t) }
func (c *hysteriaRecordingPacketConn) SetReadDeadline(t time.Time) error {
	return c.conn.SetReadDeadline(t)
}
func (c *hysteriaRecordingPacketConn) SetWriteDeadline(t time.Time) error {
	return c.conn.SetWriteDeadline(t)
}
func (c *hysteriaRecordingPacketConn) snapshot() []int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]int(nil), c.sizes...)
}

// hysteriaTestClientConfig mirrors sing-quic/hysteria/client.go's base config
// and applies the real QUICOptions through qtls.ApplyQUICOptions.
func hysteriaTestClientConfig(t *testing.T, quicOptions qtls.QUICOptions) *quic.Config {
	t.Helper()
	config := &quic.Config{
		DisablePathMTUDiscovery:        !(runtime.GOOS == "windows" || runtime.GOOS == "linux" || runtime.GOOS == "android" || runtime.GOOS == "darwin"),
		EnableDatagrams:                true,
		InitialStreamReceiveWindow:     sqhysteria.DefaultStreamReceiveWindow,
		MaxStreamReceiveWindow:         sqhysteria.DefaultStreamReceiveWindow,
		InitialConnectionReceiveWindow: sqhysteria.DefaultConnReceiveWindow,
		MaxConnectionReceiveWindow:     sqhysteria.DefaultConnReceiveWindow,
		MaxIdleTimeout:                 sqhysteria.DefaultMaxIdleTimeout,
		KeepAlivePeriod:                sqhysteria.DefaultKeepAlivePeriod,
	}
	qtls.ApplyQUICOptions(config, quicOptions)
	require.False(t, config.ChromeParrot, "hysteria v1 never sets ChromeParrot")
	return config
}

func measureHysteriaFirstDatagram(t *testing.T, quicConfig *quic.Config) int {
	t.Helper()
	udpConn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	require.NoError(t, err)
	defer udpConn.Close()

	recording := newHysteriaRecordingPacketConn(udpConn)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	dialDone := make(chan error, 1)
	go func() {
		conn, dialErr := quic.DialEarly(ctx, recording, &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 9},
			&tls.Config{InsecureSkipVerify: true, NextProtos: []string{"hysteria"}}, quicConfig)
		if conn != nil {
			_ = conn.CloseWithError(0, "")
		}
		dialDone <- dialErr
	}()
	select {
	case <-recording.first:
	case <-time.After(10 * time.Second):
		t.Fatalf("no datagram reached Write within 10s (initial_packet_size=%d)", quicConfig.InitialPacketSize)
	}
	cancel()
	select {
	case <-dialDone:
	case <-time.After(10 * time.Second):
		t.Fatalf("dial goroutine did not exit (initial_packet_size=%d)", quicConfig.InitialPacketSize)
	}
	sizes := recording.snapshot()
	require.NotEmpty(t, sizes)
	t.Logf("measurement: initial_packet_size=%d ceiling=%d -> first datagram = %d bytes; all %v",
		quicConfig.InitialPacketSize, quicConfig.InitialPacketSizeCeiling, sizes[0], sizes)
	return sizes[0]
}

// Hysteria v1 shares common/dialer.ResolveQUICPacketSizing with hysteria2 and
// TUIC. Before this change its direct path forwarded the operator ceiling but
// did not clamp the preference to it; the wire rows pin the shared result from
// the production builder through ApplyQUICOptions to the first datagram.
func TestHysteriaOperatorCeilingReachesTheWire(t *testing.T) {
	endpoints := map[string]adapter.Endpoint{
		"masque-us":   &fixedMTUEndpoint{mtu: 1280},
		"masque-1500": &fixedMTUEndpoint{mtu: 1500},
	}
	cases := []struct {
		name        string
		options     option.HysteriaOutboundOptions
		wantInitial int
		wantCeiling int
		wantSize    int
	}{
		{name: "direct default uses library default", wantSize: 1280},
		{name: "direct initial only", options: option.HysteriaOutboundOptions{QUICOptions: option.QUICOptions{InitialPacketSize: 1232}}, wantInitial: 1232, wantSize: 1232},
		{name: "direct operator ceiling supplies preference", options: option.HysteriaOutboundOptions{QUICOptions: option.QUICOptions{InitialPacketSizeCeiling: 1232}}, wantInitial: 1232, wantCeiling: 1232, wantSize: 1232},
		{name: "direct operator ceiling keeps lower preference", options: option.HysteriaOutboundOptions{QUICOptions: option.QUICOptions{InitialPacketSize: 1200, InitialPacketSizeCeiling: 1232}}, wantInitial: 1200, wantCeiling: 1232, wantSize: 1200},
		{name: "direct operator ceiling clamps higher preference", options: option.HysteriaOutboundOptions{QUICOptions: option.QUICOptions{InitialPacketSize: 1400, InitialPacketSizeCeiling: 1232}}, wantInitial: 1232, wantCeiling: 1232, wantSize: 1232},
		{name: "direct operator ceiling keeps higher explicit ceiling", options: option.HysteriaOutboundOptions{QUICOptions: option.QUICOptions{InitialPacketSize: 1232, InitialPacketSizeCeiling: 1300}}, wantInitial: 1232, wantCeiling: 1300, wantSize: 1232},
		{name: "detour ceiling reaches the wire", options: option.HysteriaOutboundOptions{DialerOptions: option.DialerOptions{Detour: "masque-us"}}, wantInitial: 1232, wantCeiling: 1232, wantSize: 1232},
		{name: "detour 1500 plus stricter operator ceiling 1232", options: option.HysteriaOutboundOptions{DialerOptions: option.DialerOptions{Detour: "masque-1500"}, QUICOptions: option.QUICOptions{InitialPacketSize: 1400, InitialPacketSizeCeiling: 1232}}, wantInitial: 1232, wantCeiling: 1232, wantSize: 1232},
		{name: "detour 1280 plus higher operator ceiling 1300 keeps detour", options: option.HysteriaOutboundOptions{DialerOptions: option.DialerOptions{Detour: "masque-us"}, QUICOptions: option.QUICOptions{InitialPacketSize: 1400, InitialPacketSizeCeiling: 1300}}, wantInitial: 1232, wantCeiling: 1232, wantSize: 1232},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			quicOptions, err := buildOutboundQUICOptions(detourContext(endpoints), nil, testCase.options)
			require.NoError(t, err)
			require.Equal(t, testCase.wantInitial, quicOptions.InitialPacketSize)
			require.Equal(t, testCase.wantCeiling, quicOptions.InitialPacketSizeCeiling)

			config := hysteriaTestClientConfig(t, quicOptions)
			require.EqualValues(t, testCase.wantInitial, config.InitialPacketSize)
			require.EqualValues(t, testCase.wantCeiling, config.InitialPacketSizeCeiling)

			require.Equal(t, testCase.wantSize, measureHysteriaFirstDatagram(t, config))
		})
	}
}
