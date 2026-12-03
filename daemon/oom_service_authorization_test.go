package daemon

// The oom-killer service has THREE ways to reach the destructive network reset:
//
//  1. the timer the platform injects from its own settings;
//  2. the platform trim callback (common/runtimecoord);
//  3. an oom-killer service the PROFILE itself declares.
//
// (1) derives report-only from the platform setting already. (2) asks the service's
// DestructiveReleaseAuthorized before it resets (see runtimecoord). (3) was the remaining bypass:
// `KillerDisabled` is `json:"-"` in the option struct, so a profile's service could never even ask
// for report-only, and it ran with the destructive half enabled while the platform's "Kill
// Connections" switch said no. These tests pin the clamp: when the platform runs the memory policy,
// the profile's service obeys the platform's authorization. When the platform policy is off there is
// no switch to obey, so the profile's own service is left as the profile configured it.

import (
	"context"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	boxservice "github.com/sagernet/sing-box/adapter/service"
	"github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/service/oomkiller"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

// profileWithOOMService is a document that declares its own oom-killer service.
const profileWithOOMService = `{
  "log": {"level": "error"},
  "services": [
    {"type": "oom-killer", "memory_limit": "100m"}
  ]
}`

// oomServiceOf returns the single oom-killer service in the effective document.
func oomServiceOf(t *testing.T, options option.Options) *option.OOMKillerServiceOptions {
	t.Helper()
	var found *option.OOMKillerServiceOptions
	for _, service := range options.Services {
		if service.Type != constant.TypeOOMKiller {
			continue
		}
		oomOptions, isOOMOptions := service.Options.(*option.OOMKillerServiceOptions)
		require.True(t, isOOMOptions, "the oom-killer service must decode to its own option type")
		require.Nil(t, found, "the clamp must not duplicate the profile's service")
		found = oomOptions
	}
	require.NotNil(t, found, "the profile's oom-killer service disappeared from the effective document")
	return found
}

// effectiveOOMService parses the profile with the given platform settings and returns the service.
func effectiveOOMService(t *testing.T, enabled bool, killerDisabled bool) *option.OOMKillerServiceOptions {
	t.Helper()
	ctx := libboxContext(t)
	// The decoder validates the service type against the registry, exactly as a shipped build does.
	serviceRegistry, isConcrete := service.FromContext[adapter.ServiceRegistry](ctx).(*boxservice.Registry)
	require.True(t, isConcrete, "the test context must carry the concrete service registry")
	oomkiller.RegisterService(serviceRegistry)
	started := NewStartedService(ServiceOptions{
		Context:           ctx,
		OOMKillerEnabled:  enabled,
		OOMKillerDisabled: killerDisabled,
	})
	t.Cleanup(started.Close)
	document, err := started.parseEffectiveOptions(context.Background(), profileWithOOMService, nil)
	require.NoError(t, err)
	return oomServiceOf(t, document)
}

// injectedOOMService parses a profile WITHOUT its own service and returns the injected one.
func injectedOOMService(t *testing.T, enabled bool, killerDisabled bool, memoryLimit uint64) *option.OOMKillerServiceOptions {
	t.Helper()
	ctx := libboxContext(t)
	serviceRegistry, isConcrete := service.FromContext[adapter.ServiceRegistry](ctx).(*boxservice.Registry)
	require.True(t, isConcrete, "the test context must carry the concrete service registry")
	oomkiller.RegisterService(serviceRegistry)
	started := NewStartedService(ServiceOptions{
		Context:           ctx,
		OOMKillerEnabled:  enabled,
		OOMKillerDisabled: killerDisabled,
		OOMMemoryLimit:    memoryLimit,
	})
	t.Cleanup(started.Close)
	document, err := started.parseEffectiveOptions(context.Background(), `{"log":{"level":"error"}}`, nil)
	require.NoError(t, err)
	return oomServiceOf(t, document)
}

// A profile that declares its own oom-killer service must still obey the platform's report-only
// decision: the switch is the only authorization the user gave.
func TestAProfileOOMServiceObeysThePlatformReportOnlySetting(t *testing.T) {
	oomOptions := effectiveOOMService(t, true, true)

	require.True(t, oomOptions.KillerDisabled,
		"the platform has Kill Connections off; a profile-provided service may not reset the network")
	require.EqualValues(t, 100*1024*1024, oomOptions.MemoryLimit.Value(),
		"only the destructive authorization is clamped; the profile's own budget is left alone")
}

// And the other direction: with Kill Connections on the platform authorizes the reset, so a
// profile-provided service keeps the destructive half it was built with.
func TestAProfileOOMServiceKeepsItsDestructiveHalfWhenAuthorized(t *testing.T) {
	oomOptions := effectiveOOMService(t, true, false)

	require.False(t, oomOptions.KillerDisabled,
		"the user turned Kill Connections on, so the profile's service may use the destructive pass")
}

// When the platform's memory policy is off there is no Kill Connections switch on screen, and the
// profile's own service is the author's explicit configuration. It is left alone rather than being
// silently clamped by a setting the user cannot see.
func TestAProfileOOMServiceIsLeftAloneWhenThePlatformPolicyIsOff(t *testing.T) {
	oomOptions := effectiveOOMService(t, false, true)

	require.False(t, oomOptions.KillerDisabled,
		"a policy the platform never enabled does not govern the profile's own service")
}

// The injected service (the platform's own) still carries the platform setting, which is the path
// that was already correct. Pinned here so the three entry points are answered in one file.
func TestTheInjectedOOMServiceCarriesThePlatformSetting(t *testing.T) {
	oomOptions := injectedOOMService(t, true, true, 64*1024*1024)
	require.True(t, oomOptions.KillerDisabled)
	require.EqualValues(t, 64*1024*1024, oomOptions.MemoryLimitOverride)
}
