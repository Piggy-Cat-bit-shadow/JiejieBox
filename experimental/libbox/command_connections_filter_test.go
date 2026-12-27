package libbox

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestInboundTypeFilterMatchesCaseInsensitiveSubstring(t *testing.T) {
	connection := &Connection{ID: "connection", InboundType: "WireGuard"}
	for _, testCase := range []struct {
		term    string
		matches bool
	}{
		{term: "inbound.type:wire", matches: true},
		{term: "inbound.type:guard", matches: true},
		{term: "inbound.type:wireguard", matches: true},
		{term: "inbound.type:tcp", matches: false},
		{term: "inbound.type:wg", matches: false},
	} {
		require.Equal(t, testCase.matches, connection.matchesTerm(testCase.term), testCase.term)
	}
}

func TestInboundTypeFilterQueryMatchesSubstringCaseInsensitively(t *testing.T) {
	connections := NewConnections()
	connections.ApplyEvents(snapshotEvents("instance-1", 1, 0, &ConnectionEvent{
		Type:       ConnectionEventNew,
		ID:         "connection",
		Connection: &Connection{ID: "connection", InboundType: "WireGuard"},
	}))

	page := connections.Query(ConnectionStateAll, ConnectionSortByDate, "INBOUND.TYPE:WIRE", 0)
	require.Len(t, page.Items, 1)
	require.Equal(t, "connection", page.Items[0].ID)

	page = connections.Query(ConnectionStateAll, ConnectionSortByDate, "inbound.type:tcp", 0)
	require.Empty(t, page.Items)
}
