//go:build with_wireguard

package main

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	M "github.com/sagernet/sing/common/metadata"
)

// R3-B45 / R2-33: the tools command path stops after PreStart. A tunnel endpoint is
// started at post-start, so `tools ... -o <wireguard endpoint>` must not fail with
// "WireGuard is not ready yet" after the tool has done what a real tools command
// does: createPreStartedClient() then createDialer(instance, tag) then dial.
func TestR3B45ToolsDialWireGuardEndpointAfterPreStart(t *testing.T) {
	clientKey, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	serverKey, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	clientPrivate := base64.StdEncoding.EncodeToString(clientKey.Bytes())
	serverPublic := base64.StdEncoding.EncodeToString(serverKey.PublicKey().Bytes())
	config := fmt.Sprintf(`{
  "log": {"disabled": true},
  "outbounds": [{"type":"direct","tag":"direct"}],
  "endpoints": [{
    "type": "wireguard",
    "tag": "wg-tools",
    "address": ["172.19.7.2/32"],
    "private_key": %q,
    "peers": [{
      "address": "127.0.0.1",
      "port": 51820,
      "public_key": %q,
      "allowed_ips": ["0.0.0.0/0"]
    }]
  }],
  "route": {"final":"direct"}
}`, clientPrivate, serverPublic)
	configPath := filepath.Join(t.TempDir(), "config.json")
	if err = os.WriteFile(configPath, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	// Drive the same CLI globals a `sing-box tools connect -o wg-tools` invocation sets.
	configPaths = []string{configPath}
	configDirectories = nil
	workingDir = ""
	disableColor = true
	commandToolsFlagOutbound = "wg-tools"
	preRun(mainCommand, nil)

	instance, err := createPreStartedClient()
	if err != nil {
		t.Fatalf("createPreStartedClient: %v", err)
	}
	defer instance.Close()
	dialer, err := createDialer(instance, "wg-tools")
	if err != nil {
		t.Fatalf("createDialer: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	conn, err := dialer.DialContext(ctx, "tcp", M.ParseSocksaddr("10.0.0.9:80"))
	if conn != nil {
		_ = conn.Close()
	}
	if err == nil {
		t.Fatal("expected a dial to the dead peer to fail rather than connect")
	}
	if strings.Contains(err.Error(), "not ready yet") {
		t.Fatalf("tools path refused the endpoint before any readiness wait: %v", err)
	}
	// Whether the bounded dial times out or the transport refuses, it must no longer be the
	// un-started-endpoint refusal.
	t.Logf("dial after tools pre-start: %v", err)
}
