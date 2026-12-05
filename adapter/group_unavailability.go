package adapter

import "time"

// GroupUnavailability is the structured, decidable fact a group publishes while it has NO member it
// would currently prefer to dial.
//
// # Why a parent group needs this fact at all
//
// The live-dial ledger belongs to the group that dialled. A nested capability group is a SINGLE
// member of its parent, and it owns its own retry and its own per-attempt verdicts, so the parent
// is told only that the attempt failed - never that every one of the nested group's own members is
// currently in its failure window. Without that fact the parent's selection has no node-side
// evidence against the nested member at all, and it keeps choosing it as its PRIMARY on every new
// flow: each flow pays the nested group's full internal retry before the parent is allowed to fall
// back. The failure is not a bad member, it is a member whose whole list is exhausted, and the
// question "is that group worth choosing first?" cannot be answered from the parent's own ledger.
//
// # Why it is not a penalty on the wrapper
//
// A penalty is a fact about a dial site: `PenalizeMemberGlobally` is asked about the outbound whose
// own DialContext failed, and a nested capability group returns no dial site because its members
// dialled, not it. Recording the nested result as the wrapper's penalty would be attributing the
// inner members' failures to an object that never touched the socket - and it would double-count
// every failure the inner ledger already holds, which is exactly the shape the earlier fixes
// removed. The fact is therefore derived, read-only, from the ledger the inner group ALREADY keeps
// for its own selection: no second counter, no second window, no second state machine.
//
// # It is a preference, never an exclusion
//
// The fact is recomputed on every read and it is not stored anywhere by the consumer. A group that
// publishes it remains fully dialable - a parent with no other candidate MUST still choose it, and
// the group itself still dials its own members (its selection fail-opens when every member is
// demoted). Recovery is the ledger's own recovery, unchanged:
//
//   - one successful dial clears that member's record, and the fact stops holding as soon as ONE
//     member is back outside the window;
//   - every record expires after the existing penalty TTL, and `Until` names the earliest such
//     instant, so a group that is never chosen again re-enters the rotation by itself;
//   - a network-generation change drops the whole table, and with it the fact;
//   - a group that did not opt into failover keeps no ledger and therefore publishes no fact.
//
// # Why these fields
//
// Members is how many members can carry the queried network; every one of them is in the failure
// window. Failures is the SMALLEST live failure count among them - the weakest evidence in the set,
// so a consumer never reads a stronger number than the group can defend. Until is the earliest
// instant at which one of the records behind the fact expires, i.e. the moment the claim may lapse
// without any further traffic. None of the three is used to decide the selection: the decision is
// the boolean, and the fields exist so the fact is inspectable in a test or a diagnostic instead of
// being an opaque "not now".
type GroupUnavailability struct {
	Members  int
	Failures int
	Until    time.Time
}

// GroupUnavailableReporter is implemented by an outbound group that can publish GroupUnavailability.
//
// # Why the interface is separate from FailoverOutboundGroup
//
// The capability interface answers "can this group own a dial?". This one answers "does this group
// currently have anything it would prefer to dial?", which a parent needs BEFORE any dial happens
// and which is meaningful for an outbound that does not implement the retry at all. Folding the
// method into FailoverOutboundGroup would make every future implementer of the retry also
// responsible for a fact it may not keep; keeping it separate lets a group opt in to publishing
// evidence without promising to retry.
//
// # Contract
//
// The method reports ok=false when the fact does not hold: the group has an empty list, a member
// outside the failure window, another network generation, or no ledger because the retry is not
// configured. It must be safe to call on the selection path of a parent group - it is read once per
// candidate per selection - so an implementation must derive the answer from state that already
// exists rather than walking a dial or acquiring anything that a dial could block on.
//
// A parent that consumes the fact MUST treat ok=true as a PREFERENCE, not as an exclusion: when the
// preferred filtering would leave the parent with no candidate at all, the fact is ignored and the
// group is still dialled. A group that is never dialled can never produce the success that clears
// its ledger; the TTL is the backstop, not the primary recovery path.
type GroupUnavailableReporter interface {
	OutboundGroup

	// GroupUnavailable reports the current unavailability fact for one network.
	GroupUnavailable(network string) (GroupUnavailability, bool)
}
