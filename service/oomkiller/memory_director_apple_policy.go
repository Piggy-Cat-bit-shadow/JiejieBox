package oomkiller

import (
	"sync/atomic"

	"github.com/sagernet/sing-box/adapter"
)

// Apple fallback policy projection (M15/M09 S5).
//
// The Swift pendingToCore queue is not reachable through the Go sing-tun TUNMemoryControl: it has
// its own optional receiver attached through CommandServer. The scheduler therefore projects its
// existing pressure band onto that holder without adding a new MemoryDirector candidate or
// pretending a successful release:
//
//   - Triggered (Critical): freeze new Swift reads and clamp admission to the Apple contract's
//     T07 reference budget (1,024 packets / 4 MiB). The receiver may only tighten its configured
//     budget, so a smaller configured value stays smaller.
//   - Armed (Warning): no freeze, same reference bound (growth gate only).
//   - Normal: release freeze/caps via a newer version (both cap sentinels 0 => Swift optional nil).
//
// A recovery is an Apply of a newer version, not a new generation. Retiring the timer's generation
// is reserved for instance stop; the Swift provider keeps its own retired-generation floor.
const (
	memoryDirectorApplePendingPackets = 1024
	memoryDirectorApplePendingBytes   = 4 << 20
)

var memoryDirectorApplePolicyGenerationSequence atomic.Uint64

type memoryDirectorApplePolicyDesired struct {
	FreezeReads       bool
	MaxPendingPackets int
	MaxPendingBytes   int
}

type memoryDirectorApplePolicyDispatch struct {
	Link    adapter.PacketFlowMemoryControl
	Request adapter.PacketFlowMemoryPolicyRequest
}

type memoryDirectorApplePolicyOutcomeReport struct {
	Accepted                bool   `json:"accepted"`
	Applied                 bool   `json:"applied"`
	Reason                  string `json:"reason,omitempty"`
	PolicyGeneration        uint64 `json:"policyGeneration,omitempty"`
	PolicyVersion           uint64 `json:"policyVersion,omitempty"`
	BridgeGeneration        uint64 `json:"bridgeGeneration,omitempty"`
	AppliedPolicyGeneration uint64 `json:"appliedPolicyGeneration,omitempty"`
	AppliedPolicyVersion    uint64 `json:"appliedPolicyVersion,omitempty"`
}

type memoryDirectorApplePolicyReport struct {
	Enabled           bool                                    `json:"enabled"`
	Generation        uint64                                  `json:"generation,omitempty"`
	Version           uint64                                  `json:"version,omitempty"`
	DeliveredVersion  uint64                                  `json:"deliveredVersion,omitempty"`
	FreezeReads       bool                                    `json:"freezeReads"`
	MaxPendingPackets int                                     `json:"maxPendingPackets,omitempty"`
	MaxPendingBytes   int                                     `json:"maxPendingBytes,omitempty"`
	Retired           bool                                    `json:"retired,omitempty"`
	LastOperation     string                                  `json:"lastOperation,omitempty"`
	LastOutcome       *memoryDirectorApplePolicyOutcomeReport `json:"lastOutcome,omitempty"`
}

func memoryDirectorApplePolicyForState(state pressureState) memoryDirectorApplePolicyDesired {
	switch state {
	case pressureStateTriggered:
		return memoryDirectorApplePolicyDesired{
			FreezeReads:       true,
			MaxPendingPackets: memoryDirectorApplePendingPackets,
			MaxPendingBytes:   memoryDirectorApplePendingBytes,
		}
	case pressureStateArmed:
		return memoryDirectorApplePolicyDesired{
			MaxPendingPackets: memoryDirectorApplePendingPackets,
			MaxPendingBytes:   memoryDirectorApplePendingBytes,
		}
	default:
		return memoryDirectorApplePolicyDesired{}
	}
}

// configureMemoryDirectorApplePolicy installs the optional platform capability discovered by
// Service.startTimer. This is a timer-instance generation, not the TUN owner generation: the
// Swift receiver is a separate holder and must not alias an earlier service's policy.
func (t *adaptiveTimer) configureMemoryDirectorApplePolicy(link adapter.PacketFlowMemoryControl) {
	if link == nil {
		return
	}
	t.access.Lock()
	defer t.access.Unlock()
	if t.memoryDirectorApplePolicyGeneration != 0 {
		return
	}
	t.memoryDirectorApplePolicyLink = link
	t.memoryDirectorApplePolicyGeneration = memoryDirectorApplePolicyGenerationSequence.Add(1)
}

// memoryDirectorApplePolicyPrepareLocked decides whether this poll needs an owner call. It is
// called under t.access before unlock, allocates a strictly increasing version for every attempt
// (including retries after receiverUnavailable), and never calls the host. A previously accepted
// receipt (accepted=true, including storedForNextBridge) covers the current desired policy until
// state changes; an accepted=false receipt leaves deliveredVersion behind and is retried on the
// next poll with a new version.
func (t *adaptiveTimer) memoryDirectorApplePolicyPrepareLocked(state pressureState) *memoryDirectorApplePolicyDispatch {
	if t.memoryDirectorApplePolicyGeneration == 0 || t.memoryDirectorApplePolicyLink == nil || t.memoryDirectorApplePolicyRetired {
		return nil
	}
	desired := memoryDirectorApplePolicyForState(state)
	if !t.memoryDirectorApplePolicyHaveDesired {
		t.memoryDirectorApplePolicyHaveDesired = true
		t.memoryDirectorApplePolicyDesired = desired
		if desired == (memoryDirectorApplePolicyDesired{}) {
			// Normal before any pressure: nothing to freeze or tighten. Keep the generation
			// unused until an actual state change; stop then has no policy to retire.
			return nil
		}
	} else if desired != t.memoryDirectorApplePolicyDesired {
		t.memoryDirectorApplePolicyDesired = desired
	} else if t.memoryDirectorApplePolicyDeliveredVersion == t.memoryDirectorApplePolicyVersion {
		return nil
	}
	t.memoryDirectorApplePolicyVersion++
	request := adapter.PacketFlowMemoryPolicyRequest{
		Generation:        t.memoryDirectorApplePolicyGeneration,
		Version:           t.memoryDirectorApplePolicyVersion,
		FreezeReads:       desired.FreezeReads,
		MaxPendingPackets: desired.MaxPendingPackets,
		MaxPendingBytes:   desired.MaxPendingBytes,
	}
	return &memoryDirectorApplePolicyDispatch{Link: t.memoryDirectorApplePolicyLink, Request: request}
}

// deliverMemoryDirectorApplePolicy is called after t.access is released and before the accepted
// poll's pressure-callback barrier is done. The host callback may block or fail; it never holds
// the timer lock. The receipt is recorded only if it names the exact request we sent.
func (t *adaptiveTimer) deliverMemoryDirectorApplePolicy(dispatch *memoryDirectorApplePolicyDispatch) {
	if dispatch == nil || dispatch.Link == nil {
		return
	}
	outcome := dispatch.Link.ApplyPacketFlowMemoryPolicy(dispatch.Request)
	t.access.Lock()
	t.memoryDirectorApplePolicyLastOperation = "apply"
	t.memoryDirectorApplePolicyLastOutcome = outcome
	t.memoryDirectorApplePolicyHasOutcome = true
	if outcome.Accepted &&
		outcome.PolicyGeneration == dispatch.Request.Generation &&
		outcome.PolicyVersion == dispatch.Request.Version {
		t.memoryDirectorApplePolicyDeliveredVersion = dispatch.Request.Version
	}
	t.access.Unlock()
}

// retireMemoryDirectorApplePolicy is called by Service.stopTimer after timer.stop's barrier.
// No poll or executor can still dispatch this generation at that point. The one-shot retire is
// sent even when the last apply was unavailable: the result is recorded as-is and never retried.
func (t *adaptiveTimer) retireMemoryDirectorApplePolicy() {
	t.access.Lock()
	if t.memoryDirectorApplePolicyRetired || t.memoryDirectorApplePolicyGeneration == 0 ||
		t.memoryDirectorApplePolicyVersion == 0 || t.memoryDirectorApplePolicyLink == nil {
		t.access.Unlock()
		return
	}
	link := t.memoryDirectorApplePolicyLink
	generation := t.memoryDirectorApplePolicyGeneration
	t.memoryDirectorApplePolicyRetired = true
	t.access.Unlock()
	outcome := link.RetirePacketFlowMemoryGeneration(generation)
	t.access.Lock()
	t.memoryDirectorApplePolicyLastOperation = "retire"
	t.memoryDirectorApplePolicyLastOutcome = outcome
	t.memoryDirectorApplePolicyHasOutcome = true
	t.access.Unlock()
}

func (t *adaptiveTimer) memoryDirectorApplePolicyReportLocked() *memoryDirectorApplePolicyReport {
	if t.memoryDirectorApplePolicyGeneration == 0 {
		return nil
	}
	report := &memoryDirectorApplePolicyReport{
		Enabled:           t.memoryDirectorApplePolicyLink != nil,
		Generation:        t.memoryDirectorApplePolicyGeneration,
		Version:           t.memoryDirectorApplePolicyVersion,
		DeliveredVersion:  t.memoryDirectorApplePolicyDeliveredVersion,
		FreezeReads:       t.memoryDirectorApplePolicyDesired.FreezeReads,
		MaxPendingPackets: t.memoryDirectorApplePolicyDesired.MaxPendingPackets,
		MaxPendingBytes:   t.memoryDirectorApplePolicyDesired.MaxPendingBytes,
		Retired:           t.memoryDirectorApplePolicyRetired,
		LastOperation:     t.memoryDirectorApplePolicyLastOperation,
	}
	if t.memoryDirectorApplePolicyHasOutcome {
		outcome := t.memoryDirectorApplePolicyLastOutcome
		report.LastOutcome = &memoryDirectorApplePolicyOutcomeReport{
			Accepted:                outcome.Accepted,
			Applied:                 outcome.Applied,
			Reason:                  outcome.Reason,
			PolicyGeneration:        outcome.PolicyGeneration,
			PolicyVersion:           outcome.PolicyVersion,
			BridgeGeneration:        outcome.BridgeGeneration,
			AppliedPolicyGeneration: outcome.AppliedPolicyGeneration,
			AppliedPolicyVersion:    outcome.AppliedPolicyVersion,
		}
	}
	return report
}
