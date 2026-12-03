//go:build windows

package tls

// Routing evidence for the Windows engine: the outbound TLS option
// `engine: windows` is a switch in NewClientWithOptions, and the only handshake
// implementation behind that case is windowsClientConfig (Schannel). The
// behaviour of that handshake is covered by windows_client_test.go and by the
// box-level test in windows_box_outbound_test.go; this test closes the gap
// between them by asserting which implementation the configuration selected.
//
// It exists because a box-level "the dial succeeded" assertion cannot, on its
// own, distinguish Schannel from the Go engine: both can carry the same HTTP
// exchange. The rejection tests fail the start with a message that names the
// Windows engine, and this test pins the concrete type that produced it.

import (
	"context"
	"testing"

	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/logger"
)

func TestNewClientWithOptionsRoutesWindowsEngineToSchannel(t *testing.T) {
	newConfig := func(engine string) Config {
		t.Helper()
		config, err := NewClientWithOptions(ClientOptions{
			Context:       context.Background(),
			Logger:        logger.NOP(),
			ServerAddress: "127.0.0.1",
			Options: option.OutboundTLSOptions{
				Enabled:    true,
				Engine:     engine,
				ServerName: "localhost",
			},
		})
		if err != nil {
			t.Fatalf("construct %q engine: %v", engine, err)
		}
		return config
	}

	windowsConfig := newConfig("windows")
	if _, isWindowsConfig := windowsConfig.(*windowsClientConfig); !isWindowsConfig {
		t.Fatalf("engine windows produced %T, want *windowsClientConfig", windowsConfig)
	}

	goConfig := newConfig("go")
	if _, isWindowsConfig := goConfig.(*windowsClientConfig); isWindowsConfig {
		t.Fatal("engine go produced a Windows TLS config")
	}
}
