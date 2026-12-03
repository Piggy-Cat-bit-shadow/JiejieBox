//go:build !windows

package tls

// The non-Windows half of the Windows-engine contract. There is no build tag to
// disable: the platform file gate (windows_client_stub.go) compiles here, so a
// configuration that names the Windows engine must be REJECTED with an explicit
// error and must never be served by the Go engine as a quiet fallback.
//
// This test is untagged-test-run only on non-Windows hosts; the Windows host runs
// it in WSL (see the A3-2 handoff). It is deliberately in the internal package so
// it can call the same newWindowsClient the outbound constructor reaches.

import (
	"context"
	"strings"
	"testing"

	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/logger"
)

func TestWindowsEngineRejectedOnNonWindows(t *testing.T) {
	options := option.OutboundTLSOptions{
		Enabled:    true,
		Engine:     "windows",
		ServerName: "localhost",
	}

	_, err := newWindowsClient(context.Background(), logger.NOP(), "127.0.0.1", options, false)
	if err == nil {
		t.Fatal("newWindowsClient succeeded on a non-Windows platform")
	}
	if !strings.Contains(err.Error(), "not available on non-Windows platforms") {
		t.Fatalf("refusal does not identify the platform limit: %v", err)
	}

	// The production entry point must surface the same refusal instead of
	// continuing with a nil config or another engine.
	_, err = NewClientWithOptions(ClientOptions{
		Context:       context.Background(),
		Logger:        logger.NOP(),
		ServerAddress: "127.0.0.1",
		Options:       options,
	})
	if err == nil {
		t.Fatal("NewClientWithOptions accepted the Windows engine on a non-Windows platform")
	}
	if !strings.Contains(err.Error(), "not available on non-Windows platforms") {
		t.Fatalf("production entry point does not surface the platform refusal: %v", err)
	}
}
