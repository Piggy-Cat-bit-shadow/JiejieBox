package box_test

import (
	"context"
	"testing"

	box "github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/include"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

// appStoreBoxStub is the platform interface a bound Apple client hands the core, reduced to the
// answers box.New's construction path asks for.
//
// The embedded nil interface is deliberate, and is the convention this repository's other
// platform probes already follow: every method below is one a construction really reaches, and
// anything else panics here rather than silently reading a zero value. A production change that
// starts asking the platform a new question during box.New therefore fails loudly in this suite
// instead of quietly succeeding against a stub that guessed.
type appStoreBoxStub struct {
	adapter.PlatformInterface
	underAppStore bool
}

func (s *appStoreBoxStub) UnderAppStore() bool { return s.underAppStore }

// The interface-monitor selection the network manager resolves before any inbound exists. All
// false keeps the box on its own monitor, which is what an embedder with no platform integration
// gets.
func (s *appStoreBoxStub) UnderNetworkExtension() bool { return false }

func (s *appStoreBoxStub) UsePlatformDefaultInterfaceMonitor() bool { return false }

func (s *appStoreBoxStub) UsePlatformNetworkInterfaces() bool { return false }

func (s *appStoreBoxStub) UsePlatformWIFIMonitor() bool { return false }

func (s *appStoreBoxStub) UsePlatformAutoDetectInterfaceControl() bool { return false }

func (s *appStoreBoxStub) UsePlatformInterface() bool { return false }

// Initialize is the box's one handover to a platform that owns the network stack. Returning nil
// without storing the manager is correct for a stub: nothing below reads it back.
func (s *appStoreBoxStub) Initialize(networkManager adapter.NetworkManager) error { return nil }

// TestBoxNewRefusesALoopbackTunInAnAppStoreBuild proves the ban where a user meets it.
//
// The constructor test in protocol/tun proves NewInbound refuses. That is not the same claim as
// "starting the product refuses": box.New is the real entry point - it is what libbox, the
// daemon and `sing-box run` all call - and it is the path a refused configuration has to fail on.
// A test that only called NewInbound would keep passing if box.New ever caught, wrapped away, or
// ignored that error.
//
// The nil-platform row is the control: the same configuration, with no platform interface
// registered at all, must still construct. Without it, a fix that simply refused every loopback
// address would pass the first row and silently break every non-Apple embedder.
func TestBoxNewRefusesALoopbackTunInAnAppStoreBuild(t *testing.T) {
	const config = `{
		"log": {"disabled": true},
		"inbounds": [
			{
				"type": "tun",
				"tag": "tun-in",
				"loopback_address": ["10.7.0.1"]
			}
		]
	}`

	newBox := func(t *testing.T, platformInterface adapter.PlatformInterface) error {
		t.Helper()
		ctx := include.Context(context.Background())
		if platformInterface != nil {
			ctx = service.ContextWith[adapter.PlatformInterface](ctx, platformInterface)
		}
		options, err := json.UnmarshalExtendedContext[option.Options](ctx, []byte(config))
		require.NoError(t, err, "the configuration must decode; a parse failure would make the construction assertion meaningless")
		instance, err := box.New(box.Options{Context: ctx, Options: options})
		if err == nil {
			t.Cleanup(func() { _ = instance.Close() })
		}
		return err
	}

	t.Run("App Store build", func(t *testing.T) {
		err := newBox(t, &appStoreBoxStub{underAppStore: true})
		require.Error(t, err, "an App Store build must refuse a configuration carrying a loopback address")
		require.Contains(t, err.Error(), "`loopback_address` is not available in App Store builds")
		// box.New wraps constructor failures with the inbound it was building. Asserting the
		// wrapper is what makes this a startup-path test rather than a string match: it shows the
		// error came out of inbound construction and was propagated, not synthesised elsewhere.
		require.Contains(t, err.Error(), "initialize inbound")
	})

	t.Run("no platform interface", func(t *testing.T) {
		require.NoError(t, newBox(t, nil),
			"an embedder that registered no platform interface is not an App Store build")
	})

	t.Run("a non-App-Store build", func(t *testing.T) {
		require.NoError(t, newBox(t, &appStoreBoxStub{underAppStore: false}),
			"TestFlight, macOS, DEBUG and self-sign builds keep the historical loopback behaviour")
	})
}
