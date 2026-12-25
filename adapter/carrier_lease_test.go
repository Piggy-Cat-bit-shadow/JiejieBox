package adapter

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type carrierLeaseTestOutbound struct {
	Outbound
	observations []CarrierLeaseObservation
}

func (o *carrierLeaseTestOutbound) CarrierLeaseObservations() []CarrierLeaseObservation {
	return o.observations
}

type carrierLeaseTestUnsupported struct {
	Outbound
}

func TestCollectCarrierLeaseDiagnosticsCoversEveryOwnerOnce(t *testing.T) {
	leased := CarrierLeaseObservation{
		Reference: CarrierReference{Kind: "lazy-outbound", OwnerTag: "z-leased", OwnerID: 1, Generation: 2},
		State:     "ready", Expanded: true, Leased: 1, IdleFor: time.Second,
	}
	retiring := CarrierLeaseObservation{
		Reference: CarrierReference{Kind: "lazy-outbound", OwnerTag: "a-retiring", OwnerID: 2, Generation: 3},
		State:     "retiring", Dialing: 0, Leased: 2, OpenConns: 1,
	}
	dialing := CarrierLeaseObservation{
		Reference: CarrierReference{Kind: "lazy-outbound", OwnerTag: "d-dialing", OwnerID: 3},
		State:     "ready", Expanded: true, Dialing: 1,
	}
	open := CarrierLeaseObservation{
		Reference: CarrierReference{Kind: "lazy-outbound", OwnerTag: "o-open", OwnerID: 4},
		State:     "ready", Expanded: true, OpenConns: 2,
	}
	idle := CarrierLeaseObservation{
		Reference: CarrierReference{Kind: "lazy-outbound", OwnerTag: "i-idle", OwnerID: 5},
		State:     "ready", Expanded: true, Idle: true,
	}
	quiet := make([]CarrierLeaseObservation, 0, 40)
	for index := range 40 {
		quiet = append(quiet, CarrierLeaseObservation{
			Reference: CarrierReference{Kind: "lazy-outbound", OwnerTag: fmt.Sprintf("quiet-%02d", index)},
			State:     "never-built",
		})
	}
	owners := []Outbound{
		&carrierLeaseTestOutbound{observations: []CarrierLeaseObservation{leased, retiring, dialing, open, idle}},
		&carrierLeaseTestUnsupported{},
		&carrierLeaseTestOutbound{observations: quiet},
	}
	input := []CarrierLeaseObservation{leased, retiring, dialing, open, idle}

	diagnostics := CollectCarrierLeaseDiagnostics(owners)
	require.True(t, diagnostics.Available)
	require.Equal(t, 3, diagnostics.Owners)
	require.Equal(t, 2, diagnostics.Reporting)
	require.Equal(t, 1, diagnostics.Unsupported, "an owner without the capability is unknown, not zero")
	require.Equal(t, 3, diagnostics.Leased, "all reporting owners are summed once")
	require.Equal(t, 1, diagnostics.Dialing)
	require.Equal(t, 3, diagnostics.OpenConns)
	require.Equal(t, 32, CarrierLeaseRecordLimit)
	require.Len(t, diagnostics.Records, CarrierLeaseRecordLimit)
	require.Equal(t, 45-CarrierLeaseRecordLimit, diagnostics.Omitted)
	require.Equal(t, []string{"a-retiring", "z-leased", "d-dialing", "o-open", "i-idle"}, []string{
		diagnostics.Records[0].Reference.OwnerTag,
		diagnostics.Records[1].Reference.OwnerTag,
		diagnostics.Records[2].Reference.OwnerTag,
		diagnostics.Records[3].Reference.OwnerTag,
		diagnostics.Records[4].Reference.OwnerTag,
	}, "a live holder must be kept before a never-built owner")
	require.Equal(t, "never-built", diagnostics.Records[5].State)

	// The snapshot copies values: mutating the owner's slice after the read must not rewrite it.
	input[0].Leased = 99
	require.Equal(t, 1, diagnostics.Records[1].Leased)
	require.Equal(t, 3, diagnostics.Leased)
}

func TestCollectCarrierLeaseDiagnosticsEmptyWalkIsAvailableZero(t *testing.T) {
	diagnostics := CollectCarrierLeaseDiagnostics(nil)
	require.True(t, diagnostics.Available, "the caller only invokes this with an existing outbound manager")
	require.Zero(t, diagnostics.Owners)
	require.Zero(t, diagnostics.Reporting)
	require.Zero(t, diagnostics.Unsupported)
	require.Empty(t, diagnostics.Records)
	require.Zero(t, diagnostics.Leased)
}
