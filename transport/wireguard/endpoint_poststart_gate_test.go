package wireguard

import (
	"context"
	"net/netip"
	"testing"

	"github.com/sagernet/sing-box/log"
	M "github.com/sagernet/sing/common/metadata"

	"github.com/stretchr/testify/require"
)

// The postStart gate must let every non-system endpoint through at post-start even when its
// peer is a literal address, while System endpoints keep the historical literal-IP early
// build and domain peers still wait for post-start. A nil Dialer lets us observe whether the
// gate opened without constructing any device: the only way to get this error is to pass it.
func TestEndpointPostStartGateMatrix(t *testing.T) {
	const missingDialer = "missing dialer for wireguard endpoint"
	cases := []struct {
		name      string
		system    bool
		domain    bool
		postStart bool
		wantEnter bool
	}{
		{"non-system literal peer post-start", false, false, true, true},
		{"non-system literal peer pre-start", false, false, false, false},
		{"non-system domain peer post-start", false, true, true, true},
		{"non-system domain peer pre-start", false, true, false, false},
		{"system literal peer pre-start", true, false, false, true},
		{"system literal peer post-start", true, false, true, false},
		{"system domain peer post-start", true, true, true, true},
		{"system domain peer pre-start", true, true, false, false},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			endpoint := newGateProbeEndpoint(t, testCase.system, testCase.domain)
			err := endpoint.Start(testCase.postStart)
			if testCase.wantEnter {
				require.ErrorContains(t, err, missingDialer,
					"the gate closed this endpoint although its System/peer shape requires this stage to build")
			} else {
				require.NoError(t, err,
					"the gate opened this endpoint at the wrong stage; the error below proves it entered the build path")
			}
		})
	}
}

func newGateProbeEndpoint(t *testing.T, system bool, domain bool) *Endpoint {
	t.Helper()
	privateKey, _ := lazyKeyPair(t)
	_, peerPublicKey := lazyKeyPair(t)
	host := "192.0.2.1"
	if domain {
		host = "example.com"
	}
	endpoint, err := NewEndpoint(EndpointOptions{
		Context:    context.Background(),
		Logger:     log.NewNOPFactory().Logger(),
		Tag:        "poststart-gate-probe",
		PrivateKey: privateKey,
		MTU:        1408,
		System:     system,
		Address:    []netip.Prefix{netip.MustParsePrefix("10.0.0.1/24")},
		Peers: []PeerOptions{{
			Endpoint:   M.ParseSocksaddrHostPort(host, 51820),
			PublicKey:  peerPublicKey,
			AllowedIPs: []netip.Prefix{netip.MustParsePrefix("0.0.0.0/0")},
		}},
	})
	require.NoError(t, err)
	return endpoint
}

// A non-system literal-IP endpoint must not build at the pre-start pass. A second passive peer
// keeps this shape out of the lazyEligible branch, so the device is expected to be built by
// the post-start pass itself.
func TestNonSystemLiteralPeerBuildsOnlyAtPostStart(t *testing.T) {
	privateKey, _ := lazyKeyPair(t)
	_, peerPublicKey := lazyKeyPair(t)
	_, passivePublicKey := lazyKeyPair(t)
	endpoint, err := NewEndpoint(EndpointOptions{
		Context:    context.Background(),
		Logger:     log.NewNOPFactory().Logger(),
		Dialer:     lazyDialer(t),
		Tag:        "poststart-literal-build",
		PrivateKey: privateKey,
		MTU:        1408,
		Address:    []netip.Prefix{netip.MustParsePrefix("10.0.0.1/24")},
		Peers: []PeerOptions{
			{
				Endpoint:   M.ParseSocksaddrHostPort("192.0.2.1", 51820),
				PublicKey:  peerPublicKey,
				AllowedIPs: []netip.Prefix{netip.MustParsePrefix("0.0.0.0/0")},
			},
			{
				PublicKey:  passivePublicKey,
				AllowedIPs: []netip.Prefix{netip.MustParsePrefix("0.0.0.0/0")},
			},
		},
	})
	require.NoError(t, err)
	require.False(t, endpoint.lazyEligible, "precondition: this fixture must exercise the eager build branch")
	require.NoError(t, endpoint.Initialize(nil))
	t.Cleanup(func() { _ = endpoint.Close() })

	require.NoError(t, endpoint.Start(false), "the pre-start pass must be a no-op, not an error")
	require.Nil(t, endpoint.device.Load(),
		"a non-system literal-IP endpoint built its WireGuard device before post-start")
	require.Nil(t, endpoint.pauseCallback, "no pause callback may be published before post-start")

	require.NoError(t, endpoint.Start(true), "the post-start pass must build the device")
	require.NotNil(t, endpoint.device.Load(),
		"a non-system literal-IP endpoint did not build its WireGuard device at post-start")
}
