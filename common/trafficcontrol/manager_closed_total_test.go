package trafficcontrol

import (
	"sync/atomic"
	"testing"

	"github.com/gofrs/uuid/v5"
	"github.com/stretchr/testify/require"
)

func closedTotalTestMetadata() *TrackerMetadata {
	return &TrackerMetadata{
		ID:       uuid.Must(uuid.NewV4()),
		Upload:   new(atomic.Int64),
		Download: new(atomic.Int64),
	}
}

// The closed total is the power report's window arithmetic source, so it must count each closure
// once and must not be bounded by the retained window.
func TestClosedConnectionsTotalCountsEachCloseOnce(t *testing.T) {
	manager := NewManager()
	tracker := &sequenceTestTracker{metadata: closedTotalTestMetadata()}

	manager.join(tracker)
	require.Equal(t, 1, manager.ConnectionsLen())
	require.EqualValues(t, 0, manager.ClosedConnectionsTotal())

	manager.leave(tracker)
	require.Equal(t, 0, manager.ConnectionsLen())
	require.EqualValues(t, 1, manager.ClosedConnectionsTotal())

	// A duplicate close must not move the total: the map delete already failed.
	manager.leave(tracker)
	require.EqualValues(t, 1, manager.ClosedConnectionsTotal())
}

// The total keeps counting after the retained window saturates, which is exactly the case the
// window length cannot express.
func TestClosedConnectionsTotalExceedsTheRetainedWindow(t *testing.T) {
	manager := NewManager()
	for range closedConnectionsLimit + 50 {
		tracker := &sequenceTestTracker{metadata: closedTotalTestMetadata()}
		manager.join(tracker)
		manager.leave(tracker)
	}
	require.Len(t, manager.ClosedConnections(), closedConnectionsLimit)
	require.EqualValues(t, closedConnectionsLimit+50, manager.ClosedConnectionsTotal())
}
