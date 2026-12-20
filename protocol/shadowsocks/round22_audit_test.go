package shadowsocks

// Round22 audit: the Shadowsocks outbound accepted a SIP003 plugin and only ever called
// DialContext on it. The plugin interface did not require a Close and the outbound's Start did
// not hand the plugin to the adapter Scope, so a stateful plugin such as v2ray-plugin in QUIC
// mode (its client owns a QUIC connection, context and goroutines) was never released on box
// close; InterfaceUpdated only reset the multiplex dialer, never a plugin transport that has a
// reset. The fake plugin below records the two lifecycle calls through the optional
// capabilities the real plugin transports already implement.

import (
	"context"
	"errors"
	"net"
	"sync/atomic"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/transport/sip003"

	"github.com/stretchr/testify/require"
)

type round22LifecyclePlugin struct {
	closed atomic.Int32
	reset  atomic.Int32
}

func (p *round22LifecyclePlugin) DialContext(ctx context.Context) (net.Conn, error) {
	return nil, errors.New("round22 fake plugin does not dial")
}
func (p *round22LifecyclePlugin) Close() error {
	p.closed.Add(1)
	return nil
}
func (p *round22LifecyclePlugin) Reset() error {
	p.reset.Add(1)
	return nil
}

func TestRound22ShadowsocksPluginOwnsItsLifecycle(t *testing.T) {
	plugin := &round22LifecyclePlugin{}
	outbound := &Outbound{
		logger: log.NewNOPFactory().NewLogger("shadowsocks-round22"),
		plugin: plugin,
	}
	scope := adapter.NewScope(context.Background(), log.NewNOPFactory().NewLogger("shadowsocks-round22-scope"))
	require.NoError(t, outbound.Start(adapter.StartStateInitialize, scope))

	// A physical network change must reach the owned plugin transport, exactly as it reaches the
	// multiplex dialer, or a stateful plugin stays bound to the previous network.
	outbound.InterfaceUpdated(context.Background())
	require.EqualValues(t, 1, plugin.reset.Load(),
		"InterfaceUpdated did not forward a reset to the plugin transport")

	require.NoError(t, scope.Close())
	require.EqualValues(t, 1, plugin.closed.Load(),
		"the plugin's Close was not registered with the outbound's scope, so its resources outlive the box")
}

var _ sip003.Plugin = (*round22LifecyclePlugin)(nil)
