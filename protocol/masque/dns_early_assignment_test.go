package masque

// An early DNS_ASSIGN must fail closed, and recover when the routes arrive.
//
// draft-ietf-masque-connect-ip-dns-06 §5 requires DNS_ASSIGN not to precede
// ROUTE_ADVERTISEMENT. This client does not reject the capsule order; it compiles the assignment
// against the routes it has, which initially are none. That is safe rather than merely lenient:
// reachableForProtocol leaves every resolver address unusable, so the claimed names are refused
// instead of falling back to a public resolver, and the recompile triggered by the route
// advertisement restores them.
//
// This pins the behaviour the server-side ordering comment now relies on (M2-11). The comment
// used to cite a client helper that does not exist, which made the fail-closed path look like an
// explicit rejection.

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestEarlyDNSAssignmentFailsClosedUntilRoutesArrive(t *testing.T) {
	t.Parallel()

	// DNS_ASSIGN first: no ROUTE_ADVERTISEMENT has been seen, so the capability has no routes.
	early := compile(t, resolverCapability{}, []string{""}, plainResolver(1, "10.0.0.53"))
	decision := early.decide("early.example.test.")
	require.True(t, decision.claimed,
		"ownership is decided without reference to usability: the server still claimed the name")
	require.False(t, decision.usable,
		"with no advertised route the assigned resolver is unreachable, so the lookup must fail closed")

	// ROUTE_ADVERTISEMENT arrives: the same assignment is recompiled against the routes.
	routed := compile(t, plainCapability(), []string{""}, plainResolver(1, "10.0.0.53"))
	decision = routed.decide("early.example.test.")
	require.True(t, decision.claimed)
	require.True(t, decision.usable,
		"once the routes are advertised the assigned resolver is reachable again")
}
