package vless

// The server half of the Vision carrier rule.
//
// A VLESS inbound whose user runs `flow: xtls-rprx-vision` must receive the raw TLS connection at
// the service: sing-vmess's Vision type-asserts its carrier. A transport terminates TLS above the
// service and hands it the payload stream, and a missing/disabled TLS block hands it plain TCP, so
// in both cases every Vision connection would fail after the handshake. That must be a
// configuration error, not the first user's connection error (M2-10).

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"testing"
	"time"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-vmess/vless"

	"github.com/stretchr/testify/require"
)

func visionInboundOptions() option.VLESSInboundOptions {
	return option.VLESSInboundOptions{
		ListenOptions: option.ListenOptions{ListenPort: 0},
		Users: []option.VLESSUser{{
			Name: "vision",
			UUID: "a3482e88-686a-4a58-9376-8adb0e7f38a9",
			Flow: vless.FlowVision,
		}},
	}
}

// visionInboundTLS produces the material an enabled inbound TLS block needs at construction, so
// the positive control exercises the real TLS builder rather than a flag.
func visionInboundTLS(t *testing.T) *option.InboundTLSOptions {
	t.Helper()
	privateKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	template := x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "vision.test"},
		DNSNames:              []string{"vision.test"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, &template, &template, &privateKey.PublicKey, privateKey)
	require.NoError(t, err)
	privateKeyDER, err := x509.MarshalPKCS8PrivateKey(privateKey)
	require.NoError(t, err)
	return &option.InboundTLSOptions{
		Enabled:     true,
		Certificate: []string{string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))},
		Key:         []string{string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privateKeyDER}))},
	}
}

func TestVisionInboundWithoutTLSIsRefusedAtConstruction(t *testing.T) {
	t.Parallel()

	_, err := NewInbound(context.Background(), nil, log.NewNOPFactory().NewLogger("vless"),
		"vision-in", visionInboundOptions())
	require.Error(t, err, "an inbound with a Vision user and no TLS cannot serve it")
	require.Contains(t, err.Error(), "`users[0].flow`",
		"the error must name the user field; got: "+err.Error())
	require.Contains(t, err.Error(), "requires `tls`")
}

func TestVisionInboundOverATransportIsRefusedAtConstruction(t *testing.T) {
	t.Parallel()

	options := visionInboundOptions()
	options.TLS = visionInboundTLS(t)
	options.Transport = &option.V2RayTransportOptions{Type: "ws"}
	_, err := NewInbound(context.Background(), nil, log.NewNOPFactory().NewLogger("vless"),
		"vision-in-ws", options)
	require.Error(t, err, "a transport stream is not the TLS connection Vision needs")
	require.Contains(t, err.Error(), "`users[0].flow`")
	require.Contains(t, err.Error(), "transport.type")
}

func TestVisionInboundWithTLSAndNoTransportConstructs(t *testing.T) {
	t.Parallel()

	options := visionInboundOptions()
	options.TLS = visionInboundTLS(t)
	_, err := NewInbound(context.Background(), nil, log.NewNOPFactory().NewLogger("vless"),
		"vision-in-tls", options)
	require.NoError(t, err, "Vision over TLS without a transport is the supported carrier")
}
