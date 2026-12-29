package option_test

import (
	"context"
	"testing"

	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json"

	"github.com/stretchr/testify/require"
)

func TestResolveActionRouteOnlyDecodesAndRoundtrips(t *testing.T) {
	t.Parallel()

	var decoded option.RuleAction
	require.NoError(t, json.UnmarshalContext(context.Background(),
		[]byte(`{"action":"resolve","route_only":true,"server":"dns-remote","match_only":false}`), &decoded))
	require.True(t, decoded.ResolveOptions.RouteOnly)
	require.False(t, decoded.ResolveOptions.MatchOnly)

	encoded, err := json.Marshal(decoded)
	require.NoError(t, err)
	require.Contains(t, string(encoded), `"route_only":true`)

	var redecoded option.RuleAction
	require.NoError(t, json.Unmarshal(encoded, &redecoded))
	require.True(t, redecoded.ResolveOptions.RouteOnly)
	require.Equal(t, "dns-remote", redecoded.ResolveOptions.Server)

	// Both switches are independent on the wire; the matching-only semantics are tested in route.
	var both option.RuleAction
	require.NoError(t, json.UnmarshalContext(context.Background(),
		[]byte(`{"action":"resolve","route_only":true,"match_only":true}`), &both))
	require.True(t, both.ResolveOptions.RouteOnly)
	require.True(t, both.ResolveOptions.MatchOnly)
}

func TestResolveActionRouteOnlyIsOmittedWhenFalseAndRejectsWrongType(t *testing.T) {
	t.Parallel()

	var omitted option.RuleAction
	require.NoError(t, json.UnmarshalContext(context.Background(),
		[]byte(`{"action":"resolve"}`), &omitted))
	require.False(t, omitted.ResolveOptions.RouteOnly)
	encoded, err := json.Marshal(omitted)
	require.NoError(t, err)
	require.NotContains(t, string(encoded), "route_only")

	var wrongType option.RuleAction
	err = json.UnmarshalContext(context.Background(),
		[]byte(`{"action":"resolve","route_only":"true"}`), &wrongType)
	require.Error(t, err)
}
