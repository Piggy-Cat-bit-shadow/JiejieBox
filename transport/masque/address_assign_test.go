package masque

import (
	"context"
	"net/netip"
	"testing"

	"github.com/sagernet/sing/common/logger"

	"github.com/stretchr/testify/require"
)

func newQ04AssignClientSession(t *testing.T) (*clientSession, *omitTestConfigurationHandler) {
	t.Helper()
	handler := &omitTestConfigurationHandler{}
	client := &Client{
		ctx:          context.Background(),
		logger:       logger.NOP(),
		handler:      handler,
		stateUpdated: make(chan struct{}),
	}
	current := &clientSession{client: client}
	current.publishStateLocked()
	return current, handler
}

// TestAssignedAddressRejectionSentinelsIgnoreRequestID covers the RFC 9484 §4.7.2 "no address
// was assigned" reply: 0.0.0.0/32 or ::/128. It is a refusal regardless of the Request ID it
// carries. Request ID 0 is only the unsolicited-assignment marker (§4.7.1); treating a zero
// Request ID as making the sentinel a real assigned address is exactly the defect this pins.
func TestAssignedAddressRejectionSentinelsIgnoreRequestID(t *testing.T) {
	for _, testCase := range []struct {
		name    string
		address AssignedAddress
	}{
		{name: "ipv4 sentinel with request id zero", address: AssignedAddress{RequestID: 0, Prefix: netip.MustParsePrefix("0.0.0.0/32")}},
		{name: "ipv6 sentinel with request id zero", address: AssignedAddress{RequestID: 0, Prefix: netip.MustParsePrefix("::/128")}},
		{name: "ipv4 sentinel with request id", address: AssignedAddress{RequestID: 7, Prefix: netip.MustParsePrefix("0.0.0.0/32")}},
		{name: "ipv6 sentinel with request id", address: AssignedAddress{RequestID: 7, Prefix: netip.MustParsePrefix("::/128")}},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			current, handler := newQ04AssignClientSession(t)
			require.NoError(t, current.handleAddressAssign([]AssignedAddress{testCase.address}))
			state := current.loadState()
			require.False(t, state.ready, "a no-address sentinel must not make the session ready")
			require.Empty(t, state.configuration.Address)
			require.Empty(t, handler.received(), "a no-address sentinel must not reach the handler")
		})
	}
}

// TestAssignedAddressAcceptsRFCValidPrefixes is the over-rejection control. Only the protocol's
// no-address sentinel is refused; private, documentation, single and non-single prefixes are all
// valid assignments per RFC 9484 §4.7.1 and keep their existing transformation (the first usable
// host address with the assigned prefix length).
func TestAssignedAddressAcceptsRFCValidPrefixes(t *testing.T) {
	current, handler := newQ04AssignClientSession(t)
	require.NoError(t, current.handleAddressAssign([]AssignedAddress{
		{RequestID: 1, Prefix: netip.MustParsePrefix("10.8.0.3/32")},
		{RequestID: 2, Prefix: netip.MustParsePrefix("2001:db8::7/128")},
		{RequestID: 3, Prefix: netip.MustParsePrefix("10.9.0.0/24")},
		{RequestID: 4, Prefix: netip.MustParsePrefix("2001:db8:1::/64")},
		{RequestID: 5, Prefix: netip.MustParsePrefix("192.0.2.0/24")},
		{RequestID: 6, Prefix: netip.MustParsePrefix("2001:db8:2::/64")},
	}))
	state := current.loadState()
	require.True(t, state.ready)
	require.Equal(t, []netip.Prefix{
		netip.MustParsePrefix("10.8.0.3/32"),
		netip.MustParsePrefix("2001:db8::7/128"),
		netip.MustParsePrefix("10.9.0.1/24"),
		netip.MustParsePrefix("2001:db8:1::1/64"),
		netip.MustParsePrefix("192.0.2.1/24"),
		netip.MustParsePrefix("2001:db8:2::1/64"),
	}, state.configuration.Address)
	received := handler.received()
	require.Len(t, received, 1)
	require.Equal(t, state.configuration.Address, received[0].Address)
}

// TestServerAssignedAddressesEchoRequestIDs pins the Request ID correlation half separately from
// rejection filtering: a response to an ADDRESS_REQUEST carries the request's ID when an address
// was assigned and an all-zero/max-length rejection with the same ID when it was not. Entries
// not corresponding to any request carry Request ID 0.
func TestServerAssignedAddressesEchoRequestIDs(t *testing.T) {
	server := newTestServer(t, ServerOptions{
		Address: []netip.Prefix{netip.MustParsePrefix("198.18.0.1/24")},
	})
	current := tunnelSession(t, server, []netip.Addr{netip.MustParseAddr("198.18.0.2")}, nil)
	assigned := current.assignedAddresses([]AssignedAddress{
		{RequestID: 11, Prefix: netip.MustParsePrefix("0.0.0.0/32")},
		{RequestID: 12, Prefix: netip.MustParsePrefix("::/128")},
		{RequestID: 13, Prefix: netip.MustParsePrefix("0.0.0.0/32")},
	})
	require.Equal(t, []AssignedAddress{
		{RequestID: 11, Prefix: netip.MustParsePrefix("198.18.0.2/32")},
		{RequestID: 12, Prefix: netip.MustParsePrefix("::/128")},
		{RequestID: 13, Prefix: netip.MustParsePrefix("0.0.0.0/32")},
	}, assigned)
}
