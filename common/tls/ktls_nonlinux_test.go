//go:build !linux

package tls

// The platform gate for kTLS on every non-Linux target.
//
// The options exist in the shared schema - `kernel_tx`/`kernel_rx` are ordinary fields, so a
// configuration that carries them still parses on Windows, macOS and Android. That is deliberate:
// the same configuration file is expected to round-trip across platforms. What must not happen is
// the platform silently accepting the request and staying in userspace. Both the outbound and the
// inbound constructors refuse with the platform named, before any connection is dialled.

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json/badoption"
	"github.com/sagernet/sing/common/logger"

	"github.com/stretchr/testify/require"
)

const ktlsPlatformRefusal = "kTLS is only supported on Linux"

func TestKTLSIsRejectedOffLinux(t *testing.T) {
	privateKeyPEM, certificatePEM, certificateErr := GenerateCertificate(nil, nil, time.Now, "example.org", time.Now().Add(time.Hour))
	require.NoError(t, certificateErr)
	tests := []struct {
		name     string
		kernelTx bool
		kernelRx bool
	}{
		{name: "tx_only", kernelTx: true},
		{name: "rx_only", kernelRx: true},
		{name: "tx_and_rx", kernelTx: true, kernelRx: true},
	}
	for _, testCase := range tests {
		t.Run("outbound/"+testCase.name, func(t *testing.T) {
			// Parse through the real JSON surface instead of building the struct directly: this is
			// the path a user's configuration takes, and it proves the key is not dropped first.
			var options option.OutboundTLSOptions
			require.NoError(t, json.Unmarshal([]byte(`{
				"enabled": true,
				"server_name": "example.org",
				"kernel_tx": `+boolJSON(testCase.kernelTx)+`,
				"kernel_rx": `+boolJSON(testCase.kernelRx)+`
			}`), &options))
			require.Equal(t, testCase.kernelTx, options.KernelTx, "kernel_tx must survive parsing")
			require.Equal(t, testCase.kernelRx, options.KernelRx, "kernel_rx must survive parsing")

			config, err := NewClientWithOptions(ClientOptions{
				Context:        context.Background(),
				Logger:         logger.NOP(),
				Options:        options,
				KTLSCompatible: true,
			})
			require.Error(t, err)
			require.Nil(t, config)
			require.ErrorContains(t, err, ktlsPlatformRefusal)
		})
		t.Run("inbound/"+testCase.name, func(t *testing.T) {
			var options option.InboundTLSOptions
			require.NoError(t, json.Unmarshal([]byte(`{
				"enabled": true,
				"server_name": "example.org",
				"kernel_tx": `+boolJSON(testCase.kernelTx)+`,
				"kernel_rx": `+boolJSON(testCase.kernelRx)+`
			}`), &options))
			require.Equal(t, testCase.kernelTx, options.KernelTx)
			require.Equal(t, testCase.kernelRx, options.KernelRx)
			options.Certificate = badoption.Listable[string]{string(certificatePEM)}
			options.Key = badoption.Listable[string]{string(privateKeyPEM)}

			config, err := NewServerWithOptions(ServerOptions{
				Context:        context.Background(),
				Logger:         log.NewNOPFactory().Logger(),
				Options:        options,
				KTLSCompatible: true,
			})
			require.Error(t, err)
			require.Nil(t, config)
			require.ErrorContains(t, err, ktlsPlatformRefusal)
		})
	}
}

// TestKTLSWithBothFlagsOffOffLinuxIsNotAnError is the control: the refusal is attached to the
// flags, not to the platform. A configuration that never asked for kTLS must keep working.
func TestKTLSWithBothFlagsOffOffLinuxIsNotAnError(t *testing.T) {
	config, err := NewClientWithOptions(ClientOptions{
		Context: context.Background(),
		Logger:  logger.NOP(),
		Options: option.OutboundTLSOptions{
			Enabled:    true,
			ServerName: "example.org",
			Insecure:   true,
		},
		KTLSCompatible: true,
	})
	require.NoError(t, err)
	require.NotNil(t, config)
	_, isKTLS := config.(*KTLSClientConfig)
	require.False(t, isKTLS)
}

func boolJSON(value bool) string {
	if value {
		return "true"
	}
	return "false"
}
