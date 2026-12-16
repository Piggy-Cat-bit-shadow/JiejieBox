package daemon

import (
	"net/netip"
	"testing"

	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json/badoption"
)

// The loopback merge is the only new behaviour these overrides add, and it is the one that must
// be provably inert when the platform does not ask for it. Each case below is a failure mode
// that would otherwise be found on a device: an address injected while the switch is off, the
// user's own entry dropped, a duplicate host route installed, or the wrong TUN edited.

func tunInbound(addresses ...string) option.Inbound {
	options := &option.TunInboundOptions{AutoRoute: true}
	for _, address := range addresses {
		options.LoopbackAddress = append(options.LoopbackAddress, netip.MustParseAddr(address))
	}
	return option.Inbound{Type: "tun", Options: options}
}

func loopbackOf(t *testing.T, inbound option.Inbound) []netip.Addr {
	t.Helper()
	tunOptions, isTUN := inbound.Options.(*option.TunInboundOptions)
	if !isTUN {
		t.Fatalf("not a TUN inbound: %T", inbound.Options)
	}
	return tunOptions.LoopbackAddress
}

func TestLoopbackOverrideIsInertWhenThePlatformAsksForNothing(t *testing.T) {
	t.Parallel()
	inbound := tunInbound("10.7.0.9")
	options := option.Options{Inbounds: []option.Inbound{inbound}}
	applyTUNOverrides(&options, &OverrideOptions{})
	addresses := loopbackOf(t, options.Inbounds[0])
	if len(addresses) != 1 || addresses[0] != netip.MustParseAddr("10.7.0.9") {
		t.Fatalf("the configuration's own loopback addresses changed: %v", addresses)
	}
}

func TestLoopbackOverrideOffLeavesTheConfigSpellingForTheTunBoundary(t *testing.T) {
	t.Parallel()
	// The switch being off must not edit the profile, including a mapped spelling. Normalising it
	// here would be invisible in the config but would change the early-return contract; the TUN
	// boundary canonicalises for the stack's matcher, which is where the family is decided.
	options := option.Options{Inbounds: []option.Inbound{tunInbound("::ffff:10.7.0.1")}}
	applyTUNOverrides(&options, &OverrideOptions{})
	addresses := loopbackOf(t, options.Inbounds[0])
	if len(addresses) != 1 || addresses[0] != netip.MustParseAddr("::ffff:10.7.0.1") {
		t.Fatalf("the config spelling changed while the switch was off: %v", addresses)
	}
}

func TestLoopbackOverrideAppendsThePlatformAddress(t *testing.T) {
	t.Parallel()
	options := option.Options{Inbounds: []option.Inbound{tunInbound()}}
	applyTUNOverrides(&options, &OverrideOptions{LoopbackAddress: []netip.Addr{netip.MustParseAddr("10.7.0.1")}})
	addresses := loopbackOf(t, options.Inbounds[0])
	if len(addresses) != 1 || addresses[0] != netip.MustParseAddr("10.7.0.1") {
		t.Fatalf("the platform address was not injected: %v", addresses)
	}
}

func TestLoopbackOverridePreservesTheUsersOwnEntries(t *testing.T) {
	t.Parallel()
	options := option.Options{Inbounds: []option.Inbound{tunInbound("10.9.0.1", "fd00::9")}}
	applyTUNOverrides(&options, &OverrideOptions{LoopbackAddress: []netip.Addr{netip.MustParseAddr("10.7.0.1")}})
	addresses := loopbackOf(t, options.Inbounds[0])
	want := []netip.Addr{
		netip.MustParseAddr("10.9.0.1"),
		netip.MustParseAddr("fd00::9"),
		netip.MustParseAddr("10.7.0.1"),
	}
	if len(addresses) != len(want) {
		t.Fatalf("got %v, want %v", addresses, want)
	}
	for index, address := range want {
		if addresses[index] != address {
			t.Fatalf("got %v, want %v", addresses, want)
		}
	}
}

func TestLoopbackOverrideDoesNotDuplicateAnAddressTheUserAlreadyHas(t *testing.T) {
	t.Parallel()
	// The IPv4-mapped spelling is the same address to the core's matcher, so adding it must not
	// produce a second host route for it.
	options := option.Options{Inbounds: []option.Inbound{tunInbound("10.7.0.1")}}
	applyTUNOverrides(&options, &OverrideOptions{LoopbackAddress: []netip.Addr{
		netip.MustParseAddr("::ffff:10.7.0.1"),
		netip.MustParseAddr("10.7.0.1"),
	}})
	addresses := loopbackOf(t, options.Inbounds[0])
	if len(addresses) != 1 {
		t.Fatalf("a duplicate loopback address survived: %v", addresses)
	}
	if addresses[0] != netip.MustParseAddr("10.7.0.1") {
		t.Fatalf("unexpected normalisation: %v", addresses)
	}
}

func TestLoopbackOverrideNormalisesAZonedIPv6Address(t *testing.T) {
	t.Parallel()
	options := option.Options{Inbounds: []option.Inbound{tunInbound()}}
	applyTUNOverrides(&options, &OverrideOptions{LoopbackAddress: []netip.Addr{
		netip.MustParseAddr("fe80::1%en0"),
	}})
	addresses := loopbackOf(t, options.Inbounds[0])
	if len(addresses) != 1 || addresses[0].Zone() != "" {
		t.Fatalf("a zoned address reached the configuration: %v", addresses)
	}
}

func TestLoopbackOverrideWithNoTUNIsANoOp(t *testing.T) {
	t.Parallel()
	direct := option.Inbound{Type: "direct", Options: &option.DirectInboundOptions{}}
	options := option.Options{Inbounds: []option.Inbound{direct}}
	applyTUNOverrides(&options, &OverrideOptions{LoopbackAddress: []netip.Addr{netip.MustParseAddr("10.7.0.1")}})
	if _, isTUN := options.Inbounds[0].Options.(*option.DirectInboundOptions); !isTUN {
		t.Fatalf("the override changed an inbound it does not own: %T", options.Inbounds[0].Options)
	}
}

func TestLoopbackOverrideEditsOnlyTheFirstTUN(t *testing.T) {
	t.Parallel()
	// A second TUN is not a shape the Apple client produces, and silently editing it would change
	// an inbound the platform never asked about. The established behaviour of every override in
	// this function is "the first TUN", and this pins that it did not become "all of them".
	options := option.Options{Inbounds: []option.Inbound{
		tunInbound(),
		tunInbound("10.8.0.1"),
	}}
	applyTUNOverrides(&options, &OverrideOptions{LoopbackAddress: []netip.Addr{netip.MustParseAddr("10.7.0.1")}})
	if addresses := loopbackOf(t, options.Inbounds[0]); len(addresses) != 1 || addresses[0] != netip.MustParseAddr("10.7.0.1") {
		t.Fatalf("first TUN not patched as expected: %v", addresses)
	}
	if addresses := loopbackOf(t, options.Inbounds[1]); len(addresses) != 1 || addresses[0] != netip.MustParseAddr("10.8.0.1") {
		t.Fatalf("second TUN was modified: %v", addresses)
	}
}

func TestOtherOverridesKeepTheirExistingBehaviour(t *testing.T) {
	t.Parallel()
	// Regression guard: the loopback addition must not have changed what auto_redirect and the
	// package lists do, including auto_redirect's dependence on auto_route.
	options := option.Options{Inbounds: []option.Inbound{tunInbound()}}
	applyTUNOverrides(&options, &OverrideOptions{
		AutoRedirect:   true,
		IncludePackage: []string{"com.example.app"},
		ExcludePackage: []string{"com.example.other"},
	})
	tunOptions := options.Inbounds[0].Options.(*option.TunInboundOptions)
	if !tunOptions.AutoRedirect {
		t.Fatal("auto_redirect was not applied to an auto_route TUN")
	}
	if len(tunOptions.IncludePackage) != 1 || tunOptions.IncludePackage[0] != "com.example.app" {
		t.Fatalf("include package list changed: %v", tunOptions.IncludePackage)
	}
	if len(tunOptions.ExcludePackage) != 1 || tunOptions.ExcludePackage[0] != "com.example.other" {
		t.Fatalf("exclude package list changed: %v", tunOptions.ExcludePackage)
	}
	if len(tunOptions.LoopbackAddress) != 0 {
		t.Fatalf("loopback addresses were injected without a request: %v", badoption.Listable[netip.Addr](tunOptions.LoopbackAddress))
	}
}

// The Android client's auto_redirect switch is an override, and the profile may carry its own
// auto_redirect field as well. When the two disagree the old code silently made the option false,
// leaving only "tun" and "mixed" connection logs and no way to tell that auto_redirect had been
// discarded. The decision carries both inputs so the apply path can write one diagnostic line;
// these cases pin both the effective option and the wording that exposes the reason.
func TestAutoRedirectDecisionReportsWhyTheModeIsOff(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name            string
		profileRedirect bool
		autoRoute       bool
		override        bool
		wantEffective   bool
		wantMessage     string
	}{
		{
			name:            "profile requests it but the platform override is off",
			profileRedirect: true,
			autoRoute:       true,
			override:        false,
			wantEffective:   false,
			wantMessage:     "auto_redirect decision: effective=false (profile auto_redirect=true, auto_route=true, platform override auto_redirect=false)",
		},
		{
			name:            "both request it",
			profileRedirect: true,
			autoRoute:       true,
			override:        true,
			wantEffective:   true,
			wantMessage:     "auto_redirect decision: effective=true (profile auto_redirect=true, auto_route=true, platform override auto_redirect=true)",
		},
		{
			name:            "platform override enables it without the profile field",
			profileRedirect: false,
			autoRoute:       true,
			override:        true,
			wantEffective:   true,
			wantMessage:     "auto_redirect decision: effective=true (profile auto_redirect=false, auto_route=true, platform override auto_redirect=true)",
		},
		{
			name:            "override requests it but auto_route is false",
			profileRedirect: true,
			autoRoute:       false,
			override:        true,
			wantEffective:   false,
			wantMessage:     "auto_redirect decision: effective=false (profile auto_redirect=true, auto_route=false, platform override auto_redirect=true)",
		},
		{
			name:            "neither asks for it",
			profileRedirect: false,
			autoRoute:       true,
			override:        false,
			wantEffective:   false,
			wantMessage:     "",
		},
	}
	for _, testCase := range tests {
		testCase := testCase
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			options := option.Options{Inbounds: []option.Inbound{{
				Type: "tun",
				Options: &option.TunInboundOptions{
					AutoRoute:    testCase.autoRoute,
					AutoRedirect: testCase.profileRedirect,
				},
			}}}
			decision := applyTUNOverrides(&options, &OverrideOptions{AutoRedirect: testCase.override})
			if decision.ProfileAutoRedirect != testCase.profileRedirect ||
				decision.AutoRoute != testCase.autoRoute ||
				decision.OverrideAutoRedirect != testCase.override {
				t.Fatalf("decision did not preserve its inputs: %+v", decision)
			}
			tunOptions := options.Inbounds[0].Options.(*option.TunInboundOptions)
			if tunOptions.AutoRedirect != testCase.wantEffective || decision.EffectiveAutoRedirect != testCase.wantEffective {
				t.Fatalf("effective auto_redirect=%v (decision %v), want %v",
					tunOptions.AutoRedirect, decision.EffectiveAutoRedirect, testCase.wantEffective)
			}
			if message := decision.message(); message != testCase.wantMessage {
				t.Fatalf("message=%q, want %q", message, testCase.wantMessage)
			}
		})
	}
}

func TestAutoRedirectDecisionWithoutOverridesReportsProfileState(t *testing.T) {
	t.Parallel()
	// No override set: the profile's own field is the effective answer. This is the shape an
	// embedder that does not drive the Android switch (or a preview) sees. Auto_route is part of
	// the answer: with auto_route=false the TUN constructor rejects auto_redirect, and the message
	// must not claim the opposite.
	for _, testCase := range []struct {
		name        string
		autoRoute   bool
		wantMessage string
	}{
		{
			name:        "auto_route true",
			autoRoute:   true,
			wantMessage: "auto_redirect decision: effective=true (profile auto_redirect=true, auto_route=true, no platform override)",
		},
		{
			name:        "auto_route false",
			autoRoute:   false,
			wantMessage: "auto_redirect decision: invalid (profile auto_redirect=true, auto_route=false, no platform override; TUN construction rejects auto_redirect without auto_route)",
		},
	} {
		testCase := testCase
		t.Run(testCase.name, func(t *testing.T) {
			decision := tunAutoRedirectDecision{
				TUNFound:              true,
				ProfileAutoRedirect:   true,
				AutoRoute:             testCase.autoRoute,
				EffectiveAutoRedirect: true,
			}
			if message := decision.message(); message != testCase.wantMessage {
				t.Fatalf("unexpected message: %q", message)
			}
		})
	}
}

func TestAutoRedirectDecisionReportsAnOverrideWithoutATUN(t *testing.T) {
	t.Parallel()
	options := option.Options{}
	decision := applyTUNOverrides(&options, &OverrideOptions{AutoRedirect: true})
	if decision.TUNFound {
		t.Fatal("an override without a TUN must not claim to have patched one")
	}
	if message := decision.message(); message != "auto_redirect decision: ignored (platform override auto_redirect=true, but the profile has no TUN inbound)" {
		t.Fatalf("unexpected message: %q", message)
	}
}

func TestEffectiveOptionsReportTheProfileAndOverrideDecision(t *testing.T) {
	ctx := crossSystemContext(t, t.TempDir(), nil)
	started := &StartedService{ctx: ctx}
	profile := `{
	  "inbounds": [{
	    "type": "tun",
	    "tag": "tun",
	    "auto_route": true,
	    "auto_redirect": true,
	    "address": ["172.19.0.1/30"]
	  }],
	  "outbounds": [{"type": "direct", "tag": "direct"}]
	}`

	options, decision, err := started.parseEffectiveOptionsWithAutoRedirect(ctx, profile, &OverrideOptions{AutoRedirect: true})
	if err != nil {
		t.Fatalf("parse effective options: %v", err)
	}
	tunOptions, isTUN := options.Inbounds[0].Options.(*option.TunInboundOptions)
	if !isTUN {
		t.Fatalf("first inbound is not TUN: %T", options.Inbounds[0].Options)
	}
	if !tunOptions.AutoRedirect || !decision.ProfileAutoRedirect || !decision.AutoRoute ||
		!decision.OverrideAutoRedirect || !decision.EffectiveAutoRedirect {
		t.Fatalf("effective auto_redirect decision did not preserve both inputs: %+v", decision)
	}
	if message := decision.message(); message != "auto_redirect decision: effective=true (profile auto_redirect=true, auto_route=true, platform override auto_redirect=true)" {
		t.Fatalf("unexpected message: %q", message)
	}
}

func TestEffectiveOptionsWithoutOverrideDoNotClaimAutoRoute(t *testing.T) {
	ctx := crossSystemContext(t, t.TempDir(), nil)
	started := &StartedService{ctx: ctx}
	profile := `{
	  "inbounds": [{
	    "type": "tun",
	    "tag": "tun",
	    "auto_route": false,
	    "auto_redirect": true,
	    "address": ["172.19.0.1/30"]
	  }],
	  "outbounds": [{"type": "direct", "tag": "direct"}]
	}`

	_, decision, err := started.parseEffectiveOptionsWithAutoRedirect(ctx, profile, nil)
	if err != nil {
		t.Fatalf("parse effective options: %v", err)
	}
	if decision.AutoRoute || !decision.ProfileAutoRedirect {
		t.Fatalf("decision did not preserve profile fields: %+v", decision)
	}
	if message := decision.message(); message != "auto_redirect decision: invalid (profile auto_redirect=true, auto_route=false, no platform override; TUN construction rejects auto_redirect without auto_route)" {
		t.Fatalf("unexpected message: %q", message)
	}
}
