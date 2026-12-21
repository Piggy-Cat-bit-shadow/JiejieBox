package daemon

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"strconv"
	"testing"
	"time"

	box "github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/adapter/certificate"
	"github.com/sagernet/sing-box/adapter/endpoint"
	"github.com/sagernet/sing-box/adapter/inbound"
	"github.com/sagernet/sing-box/adapter/outbound"
	boxprovider "github.com/sagernet/sing-box/adapter/provider"
	boxservice "github.com/sagernet/sing-box/adapter/service"
	"github.com/sagernet/sing-box/dns"
	"github.com/sagernet/sing-box/dns/transport/local"
	protocoldirect "github.com/sagernet/sing-box/protocol/direct"
	protocolhttp "github.com/sagernet/sing-box/protocol/http"
	protocolmixed "github.com/sagernet/sing-box/protocol/mixed"
	protocolsocks "github.com/sagernet/sing-box/protocol/socks"
	"github.com/sagernet/sing/service/filemanager"

	"github.com/stretchr/testify/require"
)

// JJB-POST066-20261221 S-02: the runtime snapshot must describe what the started
// Box is ACTUALLY listening on (dynamic port included), with its users, and must
// exclude inbounds that are not HTTP/Mixed.
const post066RuntimeInboundsConfig = `{
  "log": {"level": "error"},
  "inbounds": [
    {"type": "mixed", "tag": "post066-mixed", "listen": "127.0.0.1", "listen_port": 0,
     "users": [{"username": "alice", "password": "secret"}]},
    {"type": "http", "tag": "post066-http", "listen": "127.0.0.1", "listen_port": 0},
    {"type": "http", "tag": "post066-http-h2", "listen": "127.0.0.1", "listen_port": 0, "version": [2]},
    {"type": "socks", "tag": "post066-socks", "listen": "127.0.0.1", "listen_port": 0}
  ]
}`

func post066InboundsContext(t *testing.T) context.Context {
	t.Helper()
	workingPath, err := os.MkdirTemp("", "sing-box-post066-inbounds-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(workingPath) })
	inboundRegistry := inbound.NewRegistry()
	protocolhttp.RegisterInbound(inboundRegistry)
	protocolmixed.RegisterInbound(inboundRegistry)
	protocolsocks.RegisterInbound(inboundRegistry)
	outboundRegistry := outbound.NewRegistry()
	protocoldirect.RegisterOutbound(outboundRegistry)
	dnsRegistry := dns.NewTransportRegistry()
	local.RegisterTransport(dnsRegistry)
	ctx := box.Context(context.Background(),
		inboundRegistry,
		outboundRegistry,
		boxprovider.NewRegistry(),
		endpoint.NewRegistry(),
		dnsRegistry,
		boxservice.NewRegistry(),
		certificate.NewRegistry(),
	)
	return filemanager.WithDefault(ctx, workingPath, workingPath, -1, -1)
}

func TestPost066RunningInboundsStateReportsStartedHTTPAndMixed(t *testing.T) {
	service := NewStartedService(ServiceOptions{Context: post066InboundsContext(t)})
	t.Cleanup(service.Close)

	before := service.RunningInboundsState()
	require.True(t, before.Supported)
	require.Equal(t, RunningInboundsAPIVersion, before.APIVersion)
	require.Empty(t, before.InstanceID)
	require.Empty(t, before.ActiveRevision)
	require.NotNil(t, before.Inbounds)
	require.Empty(t, before.Inbounds, "a service with no started instance has no inbounds")

	require.NoError(t, service.StartOrReloadService(context.Background(), post066RuntimeInboundsConfig, nil))
	state := service.RunningInboundsState()
	identity := service.ServiceIdentity()
	require.Equal(t, identity.InstanceID, state.InstanceID)
	require.Equal(t, identity.ActiveRevision, state.ActiveRevision)
	require.NotEmpty(t, state.InstanceID)
	require.Len(t, state.Inbounds, 3, "only HTTP and Mixed inbounds are exposed, not the socks inbound")

	byTag := make(map[string]RunningInbound, len(state.Inbounds))
	for _, inbound := range state.Inbounds {
		byTag[inbound.Tag] = inbound
	}
	_, hasSocks := byTag["post066-socks"]
	require.False(t, hasSocks)
	mixed, ok := byTag["post066-mixed"]
	require.True(t, ok)
	httpInbound, ok := byTag["post066-http"]
	require.True(t, ok)
	httpH2Only, ok := byTag["post066-http-h2"]
	require.True(t, ok)

	require.Equal(t, "mixed", mixed.Type)
	require.Equal(t, "http", httpInbound.Type)
	require.Equal(t, []int{1, 2}, mixed.HTTPVersions)
	require.Equal(t, []int{1, 2}, httpInbound.HTTPVersions)
	require.Equal(t, []int{2}, httpH2Only.HTTPVersions,
		"an HTTP/2-only inbound must be reported as such so the client can skip it")
	require.Equal(t,
		[]string{"post066-mixed", "post066-http", "post066-http-h2"},
		[]string{state.Inbounds[0].Tag, state.Inbounds[1].Tag, state.Inbounds[2].Tag},
		"the snapshot keeps configuration order so runtime and receipt selection agree")
	for _, inbound := range []RunningInbound{mixed, httpInbound, httpH2Only} {
		require.Equal(t, "127.0.0.1", inbound.Listen)
		require.Equal(t, []string{"127.0.0.1"}, inbound.Addresses)
		require.Greater(t, inbound.Port, uint16(0), "listen_port 0 must report the actually bound port")
		require.Equal(t, []string{"tcp"}, inbound.Network)
		require.False(t, inbound.TLS)
		require.NotNil(t, inbound.Users)

		conn, err := net.DialTimeout("tcp", net.JoinHostPort(inbound.Addresses[0], strconv.Itoa(int(inbound.Port))), 2*time.Second)
		require.NoError(t, err, "the reported endpoint must actually accept a TCP connection")
		_ = conn.Close()
	}
	require.Equal(t, []RunningInboundUser{{Username: "alice", Password: "secret"}}, mixed.Users)
	require.Len(t, httpInbound.Users, 0)

	// The JSON that the gomobile-facing method returns uses the agreed field names.
	raw, err := json.Marshal(state)
	require.NoError(t, err)
	var decoded struct {
		Supported      bool   `json:"supported"`
		APIVersion     int    `json:"apiVersion"`
		InstanceID     string `json:"instanceId"`
		ActiveRevision string `json:"activeRevision"`
		Inbounds       []struct {
			Tag          string               `json:"tag"`
			Type         string               `json:"type"`
			Listen       string               `json:"listen"`
			Addresses    []string             `json:"addresses"`
			Port         uint16               `json:"port"`
			Network      []string             `json:"network"`
			TLS          bool                 `json:"tls"`
			HTTPVersions []int                `json:"httpVersions"`
			Users        []RunningInboundUser `json:"users"`
		} `json:"inbounds"`
	}
	require.NoError(t, json.Unmarshal(raw, &decoded))
	require.True(t, decoded.Supported)
	require.Equal(t, 1, decoded.APIVersion)
	require.Equal(t, identity.InstanceID, decoded.InstanceID)
	require.Equal(t, identity.ActiveRevision, decoded.ActiveRevision)
	require.Len(t, decoded.Inbounds, 3)
	require.Equal(t, []int{1, 2}, decoded.Inbounds[0].HTTPVersions)

	// Stopping the service clears the snapshot (identity and inbounds) rather than
	// leaving a stale endpoint for a client to dial during a reload/stop.
	require.NoError(t, service.CloseService())
	after := service.RunningInboundsState()
	require.True(t, after.Supported)
	require.Empty(t, after.InstanceID)
	require.Empty(t, after.ActiveRevision)
	require.NotNil(t, after.Inbounds)
	require.Empty(t, after.Inbounds)
}

func TestPost066RunningInboundsStateNilServiceIsSupportedEmpty(t *testing.T) {
	var service *StartedService
	state := service.RunningInboundsState()
	require.True(t, state.Supported)
	require.Equal(t, RunningInboundsAPIVersion, state.APIVersion)
	require.NotNil(t, state.Inbounds)
	require.Empty(t, state.Inbounds)
}
