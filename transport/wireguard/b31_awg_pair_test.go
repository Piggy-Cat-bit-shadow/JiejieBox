package wireguard

// B3-01 (2/3): the AWG (AmneziaWG) handshake-parameter and protected-header path.
//
// The AmneziaWG profile obfuscates more than the handshake payload: the
// S1-S4 paddings shift the handshake/transport magic headers, and with a
// padding of 0 the h1-h4 magic value occupies bytes 0..3 of the datagram - the
// same three bytes a WARP-style peer reserves for its own rewrite. The module's
// ClientBind zeroes bytes 1..3 on receive (and writes the reserved value on
// send) for plain WireGuard, and must NOT do so for an AWG endpoint, which is
// what SetAWGTransparent tells it.
//
// The bug this test is built to catch is invisible to a config-rendering test:
// awgIpcLines can be perfect and the handshake still never completes because
// the bind rewrote the magic header. The magic ranges are therefore chosen
// above 0x10000000, so zeroing bytes 1..3 always collapses the value below every
// range start (the same construction the pinned wireguard-go uses for its own
// reserved-vs-magic regression). Both ends are real devices over a real
// loopback UDP socket; only the tun is fake.
//
// It also pins that the parameters are actually in force: a pair whose h1-h4
// ranges differ must not complete a handshake, so an implementation that
// silently dropped the obfuscation lines cannot pass the "transparent" case for
// the wrong reason.

import (
	"context"
	"crypto/ecdh"
	"encoding/hex"
	"net/netip"
	"strconv"
	"testing"
	"time"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/wireguard-go/conn"
	wgDevice "github.com/sagernet/wireguard-go/device"

	"github.com/stretchr/testify/require"
)

// b31AWGMagic keeps every magic range above 0x10000000: after bytes 1..3 are
// zeroed the value is <= 0xFF and can never land back inside a range, so a
// reserved-byte rewrite is guaranteed to be fatal rather than intermittent.
func b31AWGLines(h1, h2, h3, h4 string) string {
	return "jc=3\njmin=8\njmax=16\n" +
		"h1=" + h1 + "\nh2=" + h2 + "\nh3=" + h3 + "\nh4=" + h4
}

func b31MagicHeaders() string {
	return b31AWGLines(
		"268500000-268600000",
		"300000000-300100000",
		"400000000-400100000",
		"500000000-500100000",
	)
}

func b31OtherMagicHeaders() string {
	return b31AWGLines(
		"600500000-600600000",
		"700000000-700100000",
		"800000000-800100000",
		"900000000-900100000",
	)
}

// b31DeviceConfig renders a one-peer UAPI configuration, with the AmneziaWG
// device-global lines between the device keys and the peer section (the order
// the pinned device expects) when they are given.
func b31DeviceConfig(privateKey *ecdh.PrivateKey, peerPublicKey *ecdh.PublicKey, allowedIP string, endpoint string, obfuscation string) string {
	config := "private_key=" + hex.EncodeToString(privateKey.Bytes())
	if obfuscation != "" {
		config += "\n" + obfuscation
	}
	config += "\nreplace_peers=true"
	config += "\npublic_key=" + hex.EncodeToString(peerPublicKey.Bytes())
	if endpoint != "" {
		config += "\nendpoint=" + endpoint
	}
	config += "\nallowed_ip=" + allowedIP + "\n"
	return config
}

// b31Pair is one client device whose bind is the module's ClientBind and one
// server device on the module's standard bind, talking over a real loopback
// UDP socket. Both tuns are in-memory, so no privilege and no real interface is
// involved.
type b31Pair struct {
	clientTun  *framingTun
	serverTun  *framingTun
	client     *wgDevice.Device
	server     *wgDevice.Device
	bind       *ClientBind
	serverPort uint16
	clientKey  *ecdh.PrivateKey
	serverKey  *ecdh.PrivateKey
}

func b31NewPair(t *testing.T, serverObfuscation string, clientObfuscation string, awgTransparent bool) *b31Pair {
	t.Helper()
	ctx := context.Background()
	logger := &wgDevice.Logger{
		Verbosef: func(format string, args ...any) {},
		Errorf:   func(format string, args ...any) { t.Logf("wireguard-go: "+format, args...) },
	}
	pair := &b31Pair{
		clientTun: newFramingTun(1400),
		serverTun: newFramingTun(1400),
		clientKey: mustGenerateKey(t),
		serverKey: mustGenerateKey(t),
	}

	// The server uses the module's own standard bind, so the datagrams really
	// traverse a UDP socket and are really decrypted by a second device.
	pair.server = wgDevice.NewDevice(ctx, pair.serverTun, conn.NewStdNetBind(nil), logger, 2)
	t.Cleanup(pair.server.Close)
	require.NoError(t, pair.server.IpcSet(b31DeviceConfig(pair.serverKey, pair.clientKey.PublicKey(),
		"10.0.0.2/32", "", serverObfuscation)))
	require.NoError(t, pair.server.Up())
	pair.serverPort = requireServerPort(t, pair.server)

	// The client uses the module's own bind in listen mode, which is the shape
	// that carries the Reserved-byte rewrite under test.
	pair.bind = NewClientBind(ctx, log.NewNOPFactory().Logger(), lazyDialer(t), false, netip.AddrPort{}, [3]uint8{})
	t.Cleanup(func() { _ = pair.bind.Close() })
	pair.bind.SetAWGTransparent(awgTransparent)
	pair.client = wgDevice.NewDevice(ctx, pair.clientTun, pair.bind, logger, 2)
	t.Cleanup(pair.client.Close)
	require.NoError(t, pair.client.IpcSet(b31DeviceConfig(pair.clientKey, pair.serverKey.PublicKey(),
		"10.0.0.1/32", "127.0.0.1:"+strconv.Itoa(int(pair.serverPort)), clientObfuscation)))
	require.NoError(t, pair.client.Up())
	return pair
}

// deliver injects one inner packet on the client side and waits up to timeout
// for the server tun to receive the decrypted copy. It returns nil on timeout:
// "no delivery" is an assertion in its own right here, so a hard failure would
// make the negative case untestable.
func (p *b31Pair) deliver(t *testing.T, timeout time.Duration) []byte {
	t.Helper()
	packet := innerIPv4Packet(200)
	p.clientTun.inject(t, packet)
	select {
	case received := <-p.serverTun.received:
		return received
	case <-time.After(timeout):
		return nil
	}
}

// TestAnAWGHandshakeNeedsABindThatKeepsTheProtectedHeader is the reserved-byte
// half of the AWG path, with the obfuscation parameters applied on both ends.
func TestAnAWGHandshakeNeedsABindThatKeepsTheProtectedHeader(t *testing.T) {
	magic := b31MagicHeaders()
	expected := innerIPv4Packet(200)

	t.Run("awg transparent bind completes the handshake", func(t *testing.T) {
		pair := b31NewPair(t, magic, magic, true)
		received := pair.deliver(t, 10*time.Second)
		require.NotNil(t, received,
			"an AWG pair with h1-h4 above 0x10000000 and padding 0 must complete a handshake; "+
				"the bind is transparent, so the magic header survives")
		require.Equal(t, expected, received, "the decrypted packet must be byte-exact")
	})

	t.Run("reserved byte rewrite loses the magic header", func(t *testing.T) {
		pair := b31NewPair(t, magic, magic, false)
		// The control runs first: the same fixture carries a packet when the
		// only difference is the bind's reserved-byte mode, so a failure below
		// cannot come from a broken fixture.
		require.Nil(t, pair.deliver(t, 4*time.Second),
			"a bind that rewrites the Reserved bytes must destroy bytes 1..3 of the h1 magic "+
				"(padding is 0, so the magic starts at byte 0) and the handshake must not complete; "+
				"delivery here means the AWG profile is silently unprotected")
	})
}

// TestAWGHandshakeParametersAreActuallyInForce proves the rendered parameters
// reach the device: two ends whose h1-h4 ranges differ never complete a
// handshake, so the "transparent" case above cannot pass with obfuscation
// silently dropped.
func TestAWGHandshakeParametersAreActuallyInForce(t *testing.T) {
	pair := b31NewPair(t, b31MagicHeaders(), b31OtherMagicHeaders(), true)
	require.Nil(t, pair.deliver(t, 4*time.Second),
		"both ends have different h1-h4 ranges, so the initiation magic cannot classify: "+
			"delivery means the parameters were not applied to the device")
}
