package tun

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

// appStorePlatformStub answers only the three questions a TUN construction asks the platform
// about the BUILD it is running inside.
//
// The embedded nil interface is deliberate, exactly as in platformProbeFake: a constructor that
// starts asking this stub for anything else panics here rather than silently reading a zero
// value and passing a test it did not exercise.
type appStorePlatformStub struct {
	adapter.PlatformInterface

	underAppStore         bool
	underNetworkExtension bool
}

func (s *appStorePlatformStub) UnderAppStore() bool { return s.underAppStore }

func (s *appStorePlatformStub) UnderNetworkExtension() bool { return s.underNetworkExtension }

func (s *appStorePlatformStub) UsePlatformInterface() bool { return false }

// appStoreTestContext is the construction context the real box.New would hand NewInbound, with
// the platform interface present. `nil` is modelled by calling newStackTestContext instead, which
// registers no platform interface at all - passing an untyped nil through
// service.ContextWith[adapter.PlatformInterface] would store a non-nil interface holding a nil
// pointer and the nil branch would never be exercised.
func appStoreTestContext(t *testing.T, platformInterface adapter.PlatformInterface) context.Context {
	t.Helper()
	ctx := newStackTestContext(t)
	return service.ContextWith[adapter.PlatformInterface](ctx, platformInterface)
}

// tunOptionsWithLoopback decodes the options through the same parser a configuration file uses, so
// the test proves the CONFIGURATION spelling reaches the constructor rather than a hand-built
// option value that no parser would ever produce.
func tunOptionsWithLoopback(t *testing.T, loopback []string) option.TunInboundOptions {
	t.Helper()
	encoded, err := json.Marshal(map[string]any{"loopback_address": loopback})
	require.NoError(t, err)
	var options option.TunInboundOptions
	require.NoError(t, json.Unmarshal(encoded, &options))
	return options
}

// TestAppStoreBuildRefusesAConfiguredLoopbackAddress is the constructor half of the Apple A+ fix.
//
// App Review rejects a TUN build whose declared routes include a loopback address, so the App
// Store build must refuse to construct such a tunnel at all. The refusal belongs in NewInbound -
// the startup path box.New walks - and not in Inbound.Start, because by the time the stack opens
// the tunnel the platform has already been asked for routes.
//
// The four rows are one contract: the ban is a property of the BUILD, not of the option. An
// App Store build refuses; every other build - TestFlight, macOS, DEBUG, JAILBREAK, the
// self-sign Release, and an embedder that registered no platform interface - keeps the
// historical behaviour.
func TestAppStoreBuildRefusesAConfiguredLoopbackAddress(t *testing.T) {
	logger := log.NewNOPFactory().Logger()

	for _, testCase := range []struct {
		name     string
		ctx      func(t *testing.T) context.Context
		loopback []string
		wantErr  string
	}{
		{
			name: "App Store build with a loopback address is refused",
			ctx: func(t *testing.T) context.Context {
				t.Helper()
				return appStoreTestContext(t, &appStorePlatformStub{underAppStore: true})
			},
			loopback: []string{"10.7.0.1"},
			wantErr:  "`loopback_address` is not available in App Store builds",
		},
		{
			name: "App Store build with several loopback addresses is refused",
			ctx: func(t *testing.T) context.Context {
				t.Helper()
				return appStoreTestContext(t, &appStorePlatformStub{underAppStore: true})
			},
			loopback: []string{"10.7.0.1", "::ffff:10.7.0.2", "fdfe:7::1"},
			wantErr:  "`loopback_address` is not available in App Store builds",
		},
		{
			name: "App Store build without a loopback address still constructs",
			ctx: func(t *testing.T) context.Context {
				t.Helper()
				return appStoreTestContext(t, &appStorePlatformStub{underAppStore: true})
			},
			loopback: nil,
		},
		{
			name: "an explicit empty loopback list is not a configured address",
			ctx: func(t *testing.T) context.Context {
				t.Helper()
				return appStoreTestContext(t, &appStorePlatformStub{underAppStore: true})
			},
			loopback: []string{},
		},
		{
			name: "a non-App-Store build keeps its loopback address",
			ctx: func(t *testing.T) context.Context {
				t.Helper()
				return appStoreTestContext(t, &appStorePlatformStub{underAppStore: false})
			},
			loopback: []string{"10.7.0.1"},
		},
		{
			name:     "an embedder with no platform interface keeps its loopback address",
			ctx:      newStackTestContext,
			loopback: []string{"10.7.0.1"},
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			inbound, err := NewInbound(testCase.ctx(t), nil, logger, "tun-in", tunOptionsWithLoopback(t, testCase.loopback))
			if testCase.wantErr != "" {
				require.Error(t, err)
				require.Contains(t, err.Error(), testCase.wantErr)
				require.Nil(t, inbound, "a refused construction must not return a half-built inbound")
				return
			}
			require.NoError(t, err)
			require.NotNil(t, inbound)
			// The kept cases must keep the ADDRESS too, not merely avoid the error: a fix that
			// dropped the loopback list on the way through would pass an error-only assertion.
			effective, isTun := inbound.(*Inbound)
			require.True(t, isTun)
			if len(testCase.loopback) > 0 {
				require.NotEmpty(t, effective.tunOptions.Inet4LoopbackAddress,
					"the configured loopback address must survive an allowed construction")
			}
		})
	}
}
