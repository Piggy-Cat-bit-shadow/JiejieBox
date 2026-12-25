package adapter

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
)

// The report keeps at most CarrierLeaseRecordLimit records, so collecting it must not first grow and
// stable-sort a slice for every reporting owner. A large outbound corpus still yields the same
// top-32 (active first, then the existing key order) while allocating only the returned bound.
func TestCollectCarrierLeaseDiagnosticsKeepsTheSameBoundedTopRecordsWithOneAllocation(t *testing.T) {
	const owners = 16
	const recordsPerOwner = 128
	fixtures := make([]*carrierLeaseTestOutbound, owners)
	quiet := make([][]CarrierLeaseObservation, owners)
	for ownerIndex := range owners {
		quiet[ownerIndex] = make([]CarrierLeaseObservation, 0, recordsPerOwner)
		for recordIndex := range recordsPerOwner {
			quiet[ownerIndex] = append(quiet[ownerIndex], CarrierLeaseObservation{
				Reference: CarrierReference{
					Kind: "lazy-outbound", OwnerTag: fmt.Sprintf("quiet-%02d", ownerIndex), OwnerID: uint64(recordIndex),
				},
				State: "never-built",
			})
		}
		fixtures[ownerIndex] = &carrierLeaseTestOutbound{observations: quiet[ownerIndex]}
	}
	// A live lease found after thousands of quiet records must still enter the bounded snapshot.
	live := &carrierLeaseTestOutbound{observations: []CarrierLeaseObservation{
		{Reference: CarrierReference{Kind: "lazy-outbound", OwnerTag: "z-live", OwnerID: 1}, State: "ready", Leased: 1},
	}}
	allOwners := make([]Outbound, 0, owners+1)
	for _, fixture := range fixtures {
		allOwners = append(allOwners, fixture)
	}
	allOwners = append(allOwners, live)

	diagnostics := CollectCarrierLeaseDiagnostics(allOwners)
	require.True(t, diagnostics.Available)
	require.Equal(t, owners+1, diagnostics.Owners)
	require.Equal(t, owners+1, diagnostics.Reporting)
	require.Zero(t, diagnostics.Unsupported)
	require.Len(t, diagnostics.Records, CarrierLeaseRecordLimit)
	require.Equal(t, owners*recordsPerOwner+1-CarrierLeaseRecordLimit, diagnostics.Omitted)
	require.Equal(t, "z-live", diagnostics.Records[0].Reference.OwnerTag)
	require.Equal(t, 1, diagnostics.Records[0].Leased)
	require.Equal(t, "quiet-00", diagnostics.Records[1].Reference.OwnerTag)
	require.Equal(t, uint64(0), diagnostics.Records[1].Reference.OwnerID)
	require.Equal(t, "quiet-00", diagnostics.Records[31].Reference.OwnerTag)
	require.Equal(t, uint64(30), diagnostics.Records[31].Reference.OwnerID)

	var result CarrierLeaseDiagnostics
	allocs := testing.AllocsPerRun(100, func() {
		result = CollectCarrierLeaseDiagnostics(allOwners)
	})
	t.Logf("collect allocations for %d owners/%d records = %v", owners+1, owners*recordsPerOwner+1, allocs)
	require.Len(t, result.Records, CarrierLeaseRecordLimit)
	require.LessOrEqual(t, allocs, 2.0,
		"collecting a diagnostic snapshot over %d owners/%d records allocated %v objects per call; "+
			"it must not grow a full candidate slice before truncating", owners+1, owners*recordsPerOwner+1, allocs)
}
