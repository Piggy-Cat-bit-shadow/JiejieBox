package powerreport

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// TestReclaimEventOptionalIdentityPreservesLegacyShape pins both halves of the additive powerreport
// event contract: the old RecordReclaim path keeps the exact old shape (no actionId/source keys),
// while the identity form records the shared ActionID and source next to the same old fields.
func TestReclaimEventOptionalIdentityPreservesLegacyShape(t *testing.T) {
	recorder := NewRecorder(Options{})
	recorder.started = true
	at := time.Unix(1800300000, 0).UTC()
	recorder.RecordReclaim("crisis", "cache+gc", at, 2048, 1024, 1024, false, time.Time{}, "op-old")
	recorder.RecordReclaimWithIdentity("director", "flow-retire", at, 4096, 3072, 1024, false, time.Time{}, "", "memory-director-i000007-000001", "memory-director")

	events := eventsOfType(recorder, eventTypeReclaim)
	require.Len(t, events, 2)
	old := events[0]
	require.Empty(t, old.ActionID)
	require.Empty(t, old.Source)
	oldJSON, err := json.Marshal(old)
	require.NoError(t, err)
	require.False(t, strings.Contains(string(oldJSON), `"actionId"`), "old record shape must not grow an actionId key")
	require.False(t, strings.Contains(string(oldJSON), `"source"`), "old record shape must not grow a source key")
	require.Equal(t, "op-old", old.OperationID)
	require.EqualValues(t, 2048, old.BeforeBytes)
	require.EqualValues(t, 1024, old.AfterBytes)

	identified := events[1]
	require.Equal(t, "memory-director-i000007-000001", identified.ActionID)
	require.Equal(t, "memory-director", identified.Source)
	require.Equal(t, "director", identified.Kind)
	require.Equal(t, "flow-retire", identified.Stage)
	require.EqualValues(t, 4096, identified.BeforeBytes)
	require.EqualValues(t, 3072, identified.AfterBytes)
	require.EqualValues(t, 1024, identified.GainBytes)
}
