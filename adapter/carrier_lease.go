package adapter

import (
	"time"
)

// CarrierLeaseObservation is one shared carrier owner's lease ledger in EVERY lifecycle state.
//
// CarrierObservation (connection_candidates.go) is the scheduler-facing view of a published
// expansion: it is absent while the owner is building or retiring. That absence is not proof that
// no lease or connection is held. This record is emitted by the same owner for every state, so
// "building", "retiring" and the terminal state stay visible and a zero is only read where the
// owner really counted zero.
//
// Leased, Dialing and OpenConns are the owner's own counters and are separate resources. A carrier
// with OpenConns=0 and Leased=1 is still held; it must not be called idle. OpenConns counts the
// connections produced by this one expansion: two flows sharing it are ONE record with a count of
// two, never two records.
//
// EstimatedBytes is the owner's estimate for one expansion; zero means the owner supplied no
// estimate, not a measured zero. Unit names what that estimate counts. Idle is true only for a
// published expansion with no dial, lease or open connection.
type CarrierLeaseObservation struct {
	Reference      CarrierReference
	State          string
	Expanded       bool
	Dialing        int
	Leased         int
	OpenConns      int
	Idle           bool
	IdleFor        time.Duration
	EstimatedBytes int64
	Unit           string
}

// CarrierLeaseObserver is the optional all-state lease capability of a shared carrier owner.
// Reading it must be non-blocking and must not build, dial, evict or retain the owner: the report
// calls it only from its existing auxiliary sampler, never from a packet path. It is separate from
// CarrierObserver because that interface's published-expansion contract is part of the scheduler
// API; existing implementations do not have to change.
type CarrierLeaseObserver interface {
	CarrierLeaseObservations() []CarrierLeaseObservation
}

// CarrierLeaseRecordLimit bounds the per-owner records copied into a report snapshot. The totals
// below always cover every reporting owner; only the record list is capped, and Omitted says how
// many records did not fit. Records with a live holder are kept before quiet never-built owners.
const CarrierLeaseRecordLimit = 32

// CarrierLeaseDiagnostics is the immutable report block for shared carrier hand-off leases. It is
// deliberately separate from ConnectionDisposalStats (which measures connection-close ownership)
// and from ResidencyObjects (which counts objects the owner reports, not hand-off leases).
//
// Available reports that an outbound owner set was walked. Owners counts every walked outbound.
// Reporting and Unsupported split them into owners exposing CarrierLeaseObserver and owners that
// cannot answer: a nonzero Unsupported is an unknown population, so the totals cover only the
// Reporting owners and are not an inventory of every outbound. Dialing/Leased/OpenConns are sums
// of the reporting owners' own counters; they are counts of different resources and must not be
// added into bytes. Records is capped at CarrierLeaseRecordLimit and sorted so a nonzero lease,
// dial or connection is kept before an idle/never-built owner; Omitted is the number dropped.
type CarrierLeaseDiagnostics struct {
	CapturedAt  time.Time
	Available   bool
	Owners      int
	Reporting   int
	Unsupported int
	Dialing     int
	Leased      int
	OpenConns   int
	Records     []CarrierLeaseObservation
	Omitted     int
}

// CollectCarrierLeaseDiagnostics walks the supplied outbound owner set once and copies only the
// scalar records the owners return. Its records buffer is bounded to CarrierLeaseRecordLimit and
// sorted by insertion, so a large reporting corpus never grows or sorts an unbounded candidate
// slice. The caller invokes this only from a report snapshot with an existing outbound manager; it
// creates no node, dial, timer or goroutine and keeps no owner pointer after returning. The walk is
// O(outbounds), the same order as the two existing residency snapshots for a report sample.
func CollectCarrierLeaseDiagnostics(owners []Outbound) CarrierLeaseDiagnostics {
	result := CarrierLeaseDiagnostics{CapturedAt: time.Now(), Available: true}
	records := make([]CarrierLeaseObservation, 0, CarrierLeaseRecordLimit)
	totalRecords := 0
	for _, owner := range owners {
		if owner == nil {
			continue
		}
		result.Owners++
		observer, isObserver := owner.(CarrierLeaseObserver)
		if !isObserver {
			result.Unsupported++
			continue
		}
		result.Reporting++
		for _, observation := range observer.CarrierLeaseObservations() {
			result.Dialing += observation.Dialing
			result.Leased += observation.Leased
			result.OpenConns += observation.OpenConns
			totalRecords++
			// Insert into the bounded sorted result instead of collecting and sorting every record
			// first. Equal keys keep their encounter order (the previous stable sort), so the top
			// records and the active-first ordering are unchanged.
			index := len(records)
			for i := range records {
				if carrierLeaseBefore(observation, records[i]) {
					index = i
					break
				}
			}
			if index < CarrierLeaseRecordLimit {
				if len(records) < CarrierLeaseRecordLimit {
					records = append(records, CarrierLeaseObservation{})
				}
				copy(records[index+1:], records[index:])
				records[index] = observation
			}
		}
	}
	if totalRecords > len(records) {
		result.Omitted = totalRecords - len(records)
	}
	result.Records = records
	return result
}

func carrierLeaseBefore(left, right CarrierLeaseObservation) bool {
	leftPriority := carrierLeasePriority(left)
	rightPriority := carrierLeasePriority(right)
	if leftPriority != rightPriority {
		return leftPriority > rightPriority
	}
	if left.Reference.OwnerTag != right.Reference.OwnerTag {
		return left.Reference.OwnerTag < right.Reference.OwnerTag
	}
	if left.Reference.OwnerID != right.Reference.OwnerID {
		return left.Reference.OwnerID < right.Reference.OwnerID
	}
	return left.State < right.State
}

func carrierLeasePriority(observation CarrierLeaseObservation) int {
	switch {
	case observation.Leased > 0:
		return 4
	case observation.Dialing > 0:
		return 3
	case observation.OpenConns > 0:
		return 2
	case observation.State != "never-built" && observation.State != "closed":
		return 1
	default:
		return 0
	}
}
