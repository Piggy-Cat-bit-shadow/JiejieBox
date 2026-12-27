//go:build with_wireguard

package box_test

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"strings"
	"testing"
	"time"

	box "github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/include"
	"github.com/sagernet/sing-box/option"
	singjson "github.com/sagernet/sing/common/json"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/stretchr/testify/require"
)

func r3b45KeyPair(t *testing.T) (string, string) {
	t.Helper()
	clientKey, err := ecdh.X25519().GenerateKey(rand.Reader)
	require.NoError(t, err)
	serverKey, err := ecdh.X25519().GenerateKey(rand.Reader)
	require.NoError(t, err)
	return base64.StdEncoding.EncodeToString(clientKey.Bytes()),
		base64.StdEncoding.EncodeToString(serverKey.PublicKey().Bytes())
}

func r3b45WireGuardEndpoint(t *testing.T, tag, address string) string {
	t.Helper()
	clientPrivate, serverPublic := r3b45KeyPair(t)
	return fmt.Sprintf(`{
    "type": "wireguard",
    "tag": %q,
    "address": [%q],
    "private_key": %q,
    "peers": [{
      "address": "127.0.0.1",
      "port": 51820,
      "public_key": %q,
      "allowed_ips": ["0.0.0.0/0"]
    }]
  }`, tag, address, clientPrivate, serverPublic)
}

func r3b45DialErr(instance *box.Box, tag string) error {
	endpoint, found := instance.Endpoint().Get(tag)
	if !found {
		return fmt.Errorf("endpoint %s not published", tag)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	conn, err := endpoint.DialContext(ctx, "tcp", M.ParseSocksaddr("10.0.0.9:80"))
	if conn != nil {
		_ = conn.Close()
	}
	return err
}

// R3-B45 / R2-33: after PreStart a tool tag is a no-op unless it reaches an endpoint. An outbound
// whose detour leads to an endpoint brings THAT endpoint up; an endpoint not in the chain stays
// untouched (and still refuses as not ready yet); a direct endpoint tag works too.
func TestR3B45ToolsEndpointChainStartsOnlyTheSelectedChain(t *testing.T) {
	config := fmt.Sprintf(`{
  "log": {"disabled": true},
  "outbounds": [
    {"type": "direct", "tag": "direct"},
    {"type": "socks", "tag": "via", "server": "127.0.0.1", "server_port": 1080, "version": "5", "detour": "wg-used"}
  ],
  "endpoints": [%s, %s],
  "route": {"final": "direct"}
}`, r3b45WireGuardEndpoint(t, "wg-used", "172.19.7.2/32"),
		r3b45WireGuardEndpoint(t, "wg-unused", "172.19.7.3/32"))
	ctx := include.Context(context.Background())
	options, err := singjson.UnmarshalExtendedContext[option.Options](ctx, []byte(config))
	require.NoError(t, err)
	instance, err := box.New(box.Options{Context: ctx, Options: options})
	require.NoError(t, err)
	t.Cleanup(func() { _ = instance.Close() })
	require.NoError(t, instance.PreStart())

	err = r3b45DialErr(instance, "wg-used")
	require.Error(t, err)
	require.True(t, strings.Contains(err.Error(), "not ready yet"), "before the tools step: %v", err)
	unusedErr := r3b45DialErr(instance, "wg-unused")
	require.Error(t, unusedErr)
	require.Contains(t, unusedErr.Error(), "not ready yet")

	// Empty tag and a tag with no endpoint behind it are no-ops.
	require.NoError(t, instance.StartToolsEndpoint(""))
	require.NoError(t, instance.StartToolsEndpoint("direct"))
	err = r3b45DialErr(instance, "wg-used")
	require.Error(t, err)
	require.Contains(t, err.Error(), "not ready yet")

	// The outbound tag is followed through detour to wg-used only.
	require.NoError(t, instance.StartToolsEndpoint("via"))
	err = r3b45DialErr(instance, "wg-used")
	require.Error(t, err)
	require.NotContains(t, err.Error(), "not ready yet", "the selected endpoint must be started: %v", err)
	unusedErr = r3b45DialErr(instance, "wg-unused")
	require.Error(t, unusedErr)
	require.Contains(t, unusedErr.Error(), "not ready yet", "an endpoint outside the chain must not be started")

	// A direct endpoint tag works too.
	require.NoError(t, instance.StartToolsEndpoint("wg-unused"))
	unusedErr = r3b45DialErr(instance, "wg-unused")
	require.Error(t, unusedErr)
	require.NotContains(t, unusedErr.Error(), "not ready yet")
	require.NoError(t, instance.Close())
}
