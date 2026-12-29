package group

import (
	"context"
	"errors"
	"io"
	"math"
	"net"
	"os"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/dialer"
	"github.com/sagernet/sing-box/common/interrupt"
	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/sagernet/sing/common"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
)

// Live dial failure feedback and the bounded failover retry.
//
// # The gap this closes
//
// A balancing group chooses a member and hands the flow to that member's own data plane,
// and the route path dials the chosen leaf itself - so the group never learns whether the
// choice worked. A member a probe marked healthy that then times out on live traffic is
// reported to the caller and forgotten, on every flow, for as long as the outage lasts.
//
// # Why the feedback is a penalty and not a health verdict
//
// A real connection failing is not a measurement of the node. The destination can refuse,
// the remote can reset, the caller can give up - a node that carried the connection
// perfectly produces all of those. Only a failure that says something about the PATH
// between this process and the member earns a penalty, and the penalty only DEMOTES; it
// never deletes health evidence, because deleting a correct measurement because a website
// was down is how a group moves to a worse node.
//
// # What is deliberately stronger than the reference
//
// The reference implementation classifies unreachable-host and network-unreachable errors
// as path-dead and keeps the resulting penalty for ever. On a Wi-Fi-to-cellular handover
// every member dialled during the transition earns one of those errors, and because only a
// successful dial clears a penalty, the whole group stays demoted afterwards. Two
// mechanisms below answer that: the ledger is scoped to the network GENERATION the
// coordinator publishes, and a record expires on its own. Both are described where they are
// implemented.
//
// # Opt-in, because behaviour is part of the configuration
//
// The feature predates its option and used to be always on, which silently rewrote
// "a timeout reports an error" into "a timeout dials another member" for every existing
// config. It is now gated on `"failover": true`: an unopted group does not even advertise
// the capability, so the route path resolves and dials it through the code that existed
// before this file. See the option's own comment for the full reasoning.
//
// # Two questions, never one errno
//
// A single classifier used to decide both whether to retry and whether to blame the member.
// Those are different questions with different right answers: RetryThisFlow is permissive and
// about the flow, PenalizeMemberGlobally is conservative and about the member's own first
// hop. They are separate functions here, and each carries the set it accepts and why.
//
// Both questions are asked about the outbound that actually dialled: dialMember resolves a group
// member to its leaf first, and only that leaf can say whether the connect target was the
// destination (adapter.DialsDestination). Asking the selected wrapper is what made a nested
// direct leaf's target-side refusal look like the member's own endpoint failing.
//
// # One budget for the whole flow
//
// The retry is bounded per FLOW, not per group, through failoverAttemptState in the context:
// a nested chain spends one alternate in total, so depth cannot multiply the cost of an
// outage. The budget owns no lock, no goroutine and no timer.
//
// # The one exception, and why it is not a second budget
//
// A nested capability group spends that alternate itself, and the outer group then learns only
// that the attempt failed. When the nested group spent it on a member of its own list and still
// failed, the outer group's members have not been tried at all, and returning the failure would
// refuse a flow while a healthy member sat idle. The nested group therefore reports that fact in
// its error (failoverExhaustedError), and the group above RECLAIMS the alternate it spent - once
// per flow, recorded on the same attempt state, with the replacement chain itself carrying a spent
// budget so it cannot retry. The flow still owns one alternate; a reclaim moves it up one level
// rather than granting a second one, and the unit tests pin the resulting three-attempt ceiling.

// loadBalancePenaltyThreshold is the failure count at which a member is demoted.
//
// Three, because one first-hop failure is not evidence: a single refusal or lost route is as
// likely to be a transient on a working path as a dead one, and the retry already replaces the
// flow. Three failures with no success in between is a member whose own endpoint is not
// carrying traffic, and the cost of being wrong is bounded - a demoted member is still an
// ALTERNATE, so it keeps earning proof of life rather than being locked out.
//
// The threshold is only ever reached by the conservative classifier in this file: a timeout is
// never counted at all, so three is three refusals, not three website outages.
const loadBalancePenaltyThreshold = 3

// loadBalancePenaltyTTL is how long a failure record may keep demoting its member.
//
// The reference has no such bound, and that is a defect: a penalty is only ever cleared by a
// successful dial, so a transient that no probe ever revisits - a member that is simply never
// chosen again, or a group whose URL is unreachable so nothing re-measures - demotes for the
// life of the process. A TTL is safe precisely because demotion is not exclusion: the member
// remains dialable as an alternate, which is the only way it can clear the record in the
// reference, and expiry only restores it to the primary rotation it would have had.
//
// Two minutes is short on purpose. It is the same window as the forced-retest throttle, so an
// expired record has had at least one chance to be contradicted by a measurement before it
// stops applying.
const loadBalancePenaltyTTL = 2 * time.Minute

// loadBalanceForcedRetestInterval throttles the forced health round a demotion asks for.
//
// It is measured from the END of the previous forced round, not its start: a round that took
// a minute to time out every member would otherwise leave a window already half consumed and
// let the next burst start another immediately. A burst of failures within one window is one
// round.
const loadBalanceForcedRetestInterval = 2 * time.Minute

// RetryThisFlow reports whether another member could still carry this flow.
//
// It answers the FLOW question - "would this attempt have a chance elsewhere?" - and it is
// deliberately the more permissive of the two classifiers, because the two costs are not
// symmetric. A wrong yes costs one extra dial, bounded by the flow's own budget; a wrong no
// fails a flow while a working member sits idle. Nothing classified here has been handed to a
// caller yet, so no application byte has been delivered and a second attempt cannot replay a
// request the destination already saw.
//
// RETRY - the attempt produced no answer, or a listener refused:
//
//	context.DeadlineExceeded, os.ErrDeadlineExceeded   the attempt timed out
//	any net.Error whose Timeout() reports true         the dialer's own timeout
//	EHOSTUNREACH, ENETUNREACH, EADDRNOTAVAIL, ENETDOWN the path is gone at the kernel
//	ETIMEDOUT                                          the connect timed out in the kernel
//	ECONNREFUSED                                       a listener refused; another member's
//	                                                   listener may be up
//
// NEUTRAL - a second member cannot help, or the failure is not understood:
//
//	nil                  no failure at all
//	context.Canceled     the caller gave up; nobody is waiting for a second attempt
//	net.ErrClosed        this process tore the dial down (a group close, a network switch)
//	ECONNRESET, io.EOF   something on the path answered and then closed - which is also how a
//	                     proxy protocol reports a destination-side failure in band
//	anything unclassified
//
// When the protocol attaches adapter.FailureFacts, those facts take precedence: a Target, Caller
// or Local origin is NEUTRAL; a Path or Proxy origin at the dial/handshake stage is RETRY. Unknown
// or Data-stage facts fall through to the errno rules above, so an unproven stage is never guessed.
//
// The last line is the conservative default: an error this code has never heard of is not
// evidence that another member would behave differently, and retrying it would spend the
// flow's only alternate on a guess.
//
// The list is consulted with errors.Is/errors.As, so a wrapped error is classified by its
// cause rather than by the message some layer above it added.
func RetryThisFlow(err error) bool {
	if err == nil {
		return false
	}
	if adapter.IsCallerCancellation(err) || adapter.IsOwnTeardown(err) {
		// The caller withdrew, or this process did. A second member cannot fix either, and
		// retrying on a cancelled context would turn one cancelled flow into two attempts on
		// a context that is already done.
		//
		// The two facts come from adapter rather than from two inline errors.Is tests so that
		// "who ended this operation" has one answer in the tree. The policy below is unchanged and
		// deliberately treats them the same today; they are separate facts so that they CAN be
		// told apart - see adapter.IsCallerCancellation for why that matters to a network
		// transition.
		return false
	}
	if facts, hasFacts := adapter.FailureFactsOf(err); hasFacts {
		switch facts.Origin {
		case adapter.FailureOriginCaller, adapter.FailureOriginLocal, adapter.FailureOriginTarget:
			// A caller cancellation, a local policy/configuration failure or a
			// destination that answered cannot be cured by another member.
			return false
		case adapter.FailureOriginPath, adapter.FailureOriginProxy:
			// A first-hop dial/handshake failure is exactly what another
			// member may survive. A data-stage failure is not a new dial.
			if facts.Stage == adapter.FailureStageDial || facts.Stage == adapter.FailureStageHandshake {
				return true
			}
		}
	}
	if dialer.ErroredWith(err, dialer.ResetErrnos...) || errors.Is(err, io.EOF) { // Something answered and then closed. That is the shape of a destination-side
		// failure reported in band by a proxy protocol, so it is explicitly NOT retried: an
		// alternate member would very likely reproduce it, and the flow's one alternate is
		// worth more than a second look at a target that already spoke.
		//
		// Matched through dialer.ResetErrnos rather than against syscall.ECONNRESET, because on
		// Windows a real reset arrives as Winsock 10054 (0x20000017 is syscall.ECONNRESET) and the
		// raw comparison never fires. This branch is stated as an explicit test rather than left to
		// the conservative default at the bottom of this function: the default answers the same way
		// TODAY, so the change is behaviour-preserving, but it is only correct by coincidence until
		// it is written down - and the moment another branch grows a broader fallback, an
		// unclassified reset would be retried, which is precisely what this branch forbids.
		return false
	}
	if errors.Is(err, resourceguard.ErrWaitTimeout) {
		// The attempt never left this process: an admission gate made it wait and the wait
		// expired. Another member cannot cure a budget shared by the whole process, and the
		// flow has one alternate - spending it on a second attempt that would queue behind
		// the same gate is worse than reporting the local rejection. This test sits before
		// the deadline branch below because the same error also carries the context's
		// DeadlineExceeded, and that value alone would classify it as a path failure.
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, os.ErrDeadlineExceeded) {
		return true
	}
	// Matched through dialer.ErroredWith and its exported errno sets, NOT against the syscall
	// constants directly.
	//
	// On Windows those constants never equal what actually arrives. Go's syscall package defines
	// ENETUNREACH as 0x20000043 - 67 with the application-defined bit set - while the Winsock error for
	// the same condition is 10051, and net/fd_windows.go wraps the raw ConnectEx errno with no
	// translation. Every `errors.Is(err, syscall.E*UNREACH)` here was therefore dead on Windows, which
	// is the platform this fork's own reports come from: a kernel-unreachable path did not retry the
	// flow on another member, and a refusal did not demote a dead member at all.
	//
	// The sets are exported from common/dialer rather than copied, so the POSIX and Winsock spellings
	// cannot drift between the two packages - the same reason that file writes its WSA values out
	// numerically instead of taking them from a build-tagged source.
	//
	// ETIMEDOUT is matched through TimeoutErrnos rather than PathFailureErrnos, and the split is
	// deliberate: that set is the FAMILY-HEALTH classifier's ("the kernel told us this family cannot
	// carry the packet"), where a bare timeout is explicitly not a path failure because only the
	// scheduler knows whether a stall was the network's fault. This function asks a different question
	// - "would another member help?" - and the doc comment above already lists the kernel connect
	// timeout as retryable. Both spellings, because a real Windows timeout is Winsock 10060.
	if dialer.ErroredWith(err, dialer.TimeoutErrnos...) {
		return true
	}
	if dialer.ErroredWith(err, dialer.PathFailureErrnos...) {
		return true
	}
	if dialer.ErroredWith(err, dialer.PeerAnsweredErrnos...) {
		// A refusal is the one answer that is worth a second member. On a proxying member the
		// refusal came from the member's own endpoint, and a different member's endpoint is
		// very likely listening; on a direct member it came from the destination, where the
		// extra dial costs one attempt out of a budget of two and proves the target is
		// closed. The two are indistinguishable here, and the cheap, safe reading is to try.
		return true
	}
	var netError net.Error
	if errors.As(err, &netError) && netError.Timeout() {
		return true
	}
	return false
}

// PenalizeMemberGlobally reports whether a dial failure is evidence that the outbound THAT
// PERFORMED THE DIAL has a broken first hop.
//
// dialler must be the outbound whose own DialContext produced err - the resolved leaf - not the
// group member this group selected. dialMember resolves a group member down to its leaf before
// dialling, and that leaf is the only object that can say whether the connect target was the
// destination or an endpoint of its own. Passing the wrapper made a nested direct leaf's
// target-side refusal look like a member endpoint failure and demoted the whole group for every
// destination after three flows.
//
// It answers a different question from RetryThisFlow - "is the member's path establishment
// broken?" - and it is deliberately far narrower, because the two situations it must separate
// can produce an identical final error:
//
//	client -> member endpoint       OK
//	member -> blocked destination   timeout
//
// The DialContext error is a timeout in both cases. Reading it as "the member is dead" means a
// blocked or down destination costs a healthy member a penalty on every flow, and a client
// that retries a few times demotes that member for every destination - exactly the penalty the
// ledger then applies to a node that is carrying traffic perfectly.
//
// # What the stack does and does not tell this function
//
// The errno alone cannot separate the two rows above. The dial site's own kind is structural and
// is checked first: an outbound that dials the DESTINATION (direct, block - see
// adapter.DialsDestination) never gets a global verdict, because it has no endpoint of its own for
// the error to describe. For every other dial site, a proxy that can prove the stage may attach
// adapter.FailureFacts to its error; when present, a Target fact forbids the penalty and a Path
// fact at dial/handshake permits it. When absent, this function refuses to guess from the errno and
// keeps only the conservative errno table at the bottom.
//
// # One errno, two questions
//
// The same ECONNREFUSED is read differently here and in common/dialer's family classifier, and the
// difference is the SUBJECT, not the number. That classifier asks "can this address family carry a
// packet?"; a refusal proves packets arrived, so it is not a family failure. This function asks
// "is the member's own endpoint usable?"; now that the dial site is known to be the member's own
// endpoint (the destination case was filtered by adapter.DialsDestination above), a refusal proves
// the listener there is gone. The two questions share the errno sets and must not be collapsed:
// it is the dial site, decided once, that says which listener the kernel was talking to.
//
// GLOBAL PENALTY - kernel evidence that a first hop failed before any answer:
//
//	ECONNREFUSED    a listener on the member's endpoint refused
//	EHOSTUNREACH    no route to the member's endpoint
//	ENETUNREACH     the network carrying the member's endpoint is gone
//	Path fact at dial/handshake (when a protocol attaches it)
//
// NO GLOBAL PENALTY - and this is the point of the split:
//
//	a destination dial        adapter.DialsDestination(dialler): a structural veto checked
//	                          before any fact, because this outbound has no member endpoint
//	a timeout, at any layer   a first-hop timeout and a destination-side timeout are
//	                          indistinguishable in the final error, so the member keeps its
//	                          retries and only a health probe may retire it
//	EADDRNOTAVAIL, ENETDOWN   the local interface, which every member shares
//	ECONNRESET, io.EOF        something answered and closed; possibly the remote destination
//	context.Canceled          the caller withdrew
//	Target/Proxy/Caller/Local fact (when a protocol attaches it)
//	anything unclassified
//
// The result is a ledger that fires rarely but is almost always right: a member is demoted
// only when a listener refused it or its network is gone, never because a website was down.
func PenalizeMemberGlobally(dialler adapter.Outbound, err error) bool {
	if err == nil || dialler == nil {
		return false
	}
	if adapter.IsCallerCancellation(err) || adapter.IsOwnTeardown(err) {
		// A protocol may attach a stage fact to an error that this process or
		// the caller caused. Neither is evidence against the member; keep the
		// existing cancellation/teardown invariant ahead of the fact policy.
		return false
	}
	if adapter.DialsDestination(dialler) {
		// The dial site IS the destination dial, so there is no member endpoint for any fact to
		// describe: a refusal or an unreachable here describes the destination, and demoting the
		// member for a target that happened to be closed would take a working outbound out of the
		// rotation for every future flow. This structural answer therefore precedes the fact
		// policy; it is the one thing a producer cannot know better than the dial site's kind.
		return false
	}
	if facts, hasFacts := adapter.FailureFactsOf(err); hasFacts {
		switch facts.Origin {
		case adapter.FailureOriginTarget, adapter.FailureOriginCaller,
			adapter.FailureOriginLocal, adapter.FailureOriginProxy:
			// Target, caller, local policy and proxy authentication/configuration
			// are not evidence that this member's first-hop PATH is broken.
			return false
		case adapter.FailureOriginPath:
			if facts.Stage != adapter.FailureStageDial && facts.Stage != adapter.FailureStageHandshake {
				return false
			}
			// A timeout is still not proof that this member's path is dead,
			// even when the protocol proved the failure happened before a
			// target answer. This is the same conservatism as the errno table:
			// a wrong-credential or blackholed handshake must not demote a
			// member that a health probe may find healthy on the next pass.
			if isTimeoutFailure(err) {
				return false
			}
			return true
		}
	}
	// Both facts are matched in both spellings, for the reason given at the RetryThisFlow call site:
	// on Windows the raw Winsock errno arrives (10061, 10065, 10051) and none of the syscall
	// constants ever matches it. This is the half that had the worse consequence - a member whose
	// network is genuinely gone was never demoted, so it stayed in the rotation.
	//
	// UnreachableErrnos rather than PathFailureErrnos, because a connect that TIMED OUT is not
	// evidence that this member's network is gone, and demoting on it would take a working outbound
	// out of the rotation for a slow destination. The two sets differ by exactly that member, which
	// is why they are separate.
	return dialer.ErroredWith(err, dialer.PeerAnsweredErrnos...) ||
		dialer.ErroredWith(err, dialer.UnreachableErrnos...)
}

// isTimeoutFailure is the narrow timeout fact used by the penalty path. It
// deliberately checks both the net.Error shape and the kernel errno spellings:
// a fact may prove a first-hop handshake failed, but it cannot prove the path
// is permanently gone rather than slow (or a credential/blackhole timeout).
func isTimeoutFailure(err error) bool {
	if errors.Is(err, resourceguard.ErrWaitTimeout) {
		// A local admission wait says nothing about the member - it was never contacted - so it
		// must not become penalty evidence either.
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, os.ErrDeadlineExceeded) {
		return true
	}
	if dialer.ErroredWith(err, dialer.TimeoutErrnos...) {
		return true
	}
	var netError net.Error
	return errors.As(err, &netError) && netError.Timeout()
}

// loadBalancePenalty is one member's failure record.
type loadBalancePenalty struct {
	count      int
	recordedAt time.Time
	expiresAt  time.Time
}

// loadBalancePenaltyTable is an immutable snapshot of the failure ledger.
//
// # Why the generation lives on the table and not in each record
//
// Every write rebuilds the whole table, so a table can only ever contain records made in one
// generation: a write against a table from an older generation starts a new one instead of
// extending it. That makes the generation a property of the snapshot, and makes the read a
// single comparison rather than a comparison per member.
type loadBalancePenaltyTable struct {
	generation uint64
	entries    map[string]loadBalancePenalty
}

// loadBalancePenalties is this selection's frozen view of the ledger.
//
// now is captured once, so every member of one selection is judged against the same instant;
// re-reading the clock per member would let a member expire halfway through a walk and change
// the candidate count underneath it.
type loadBalancePenalties struct {
	table  *loadBalancePenaltyTable
	now    time.Time
	ignore bool
}

// loadBalanceAttempt is everything the strategies and the retry must agree on for one
// selection: which member a retry may not choose again, whether health filtering is
// suspended, whether the nested-unavailability filter is suspended, and the failure ledger's view.
type loadBalanceAttempt struct {
	ignoreHealth bool
	// ignoreUnavailable suspends the nested-group unavailability filter for this selection.
	//
	// The filter is a PREFERENCE about which member to try first, and it is the only one of the
	// three that reads evidence held by another group. It is suspended for the same reason health
	// filtering is: a group must dial somebody, so a fact that would leave the selection with
	// nobody to dial is ignored rather than turned into a refusal. It is also suspended when the
	// other two filters have jointly removed every alternative - a state neither of them can see
	// on its own; see attempt.
	ignoreUnavailable bool
	penalties         loadBalancePenalties
	exclude           adapter.Outbound
}

// countOf reports the member's live penalty count, or zero when it has none, its record
// belongs to another generation, or its record has expired.
func (p loadBalancePenalties) countOf(member adapter.Outbound) int {
	if p.table == nil {
		return 0
	}
	entry, loaded := p.table.entries[member.Tag()]
	if !loaded {
		return 0
	}
	if !p.now.Before(entry.expiresAt) {
		// Expiry is evaluated here, lazily, at the moment the count would be used. There is
		// no sweeper and no timer: a group that never selects again has nothing to expire,
		// and nothing outlives the group to be cleaned up.
		return 0
	}
	return entry.count
}

// demotes reports whether the count is high enough to take the member out of candidacy.
func (p loadBalancePenalties) demotes(member adapter.Outbound) bool {
	if p.ignore {
		return false
	}
	return p.countOf(member) >= loadBalancePenaltyThreshold
}

// epoch reports the current network generation, or zero when no coordinator is installed.
//
// Zero is a real generation: a core that has never reset its network is generation zero, and
// a penalty recorded there is current. A build without a coordinator therefore keeps the
// reference behaviour - the ledger simply never crosses a generation boundary, because there
// is none.
func (g *LoadBalance) epoch() uint64 {
	if g.runtime == nil {
		return 0
	}
	return g.runtime.Epoch()
}

// penaltySelection freezes the ledger for one selection.
//
// It returns the zero value - which demotes nobody - unless a member is actually at or above
// the threshold in THIS generation. The threshold is tested from the raw records BEFORE the
// coordinator is consulted, because a demotion that does not exist is not made real by the
// generation it would have belonged to: a group whose worst member has failed once or twice
// pays one clock read, no coordinator lock and no member walk, and a group that has never
// failed a dial pays not even that.
func (g *LoadBalance) penaltySelection(members []adapter.Outbound, network string, ignoreHealth bool, exclude adapter.Outbound) loadBalancePenalties {
	table := g.penalties.Load()
	if table == nil {
		return loadBalancePenalties{}
	}
	now := g.now()
	atThreshold := false
	for _, entry := range table.entries {
		if now.Before(entry.expiresAt) && entry.count >= loadBalancePenaltyThreshold {
			atThreshold = true
			break
		}
	}
	if !atThreshold {
		return loadBalancePenalties{}
	}
	if table.generation != g.epoch() {
		// A record from generation N says nothing about generation N+1. On a handover every
		// member dialled during the transition can fail with an unreachable error, and the
		// reference keeps those penalties for ever; ignoring the whole table is what stops
		// the old network's outage from demoting the new one.
		return loadBalancePenalties{}
	}
	view := loadBalancePenalties{table: table, now: now}
	// A demotion may only take a member out while another one can take its place. This is
	// the same fail-open rule health filtering follows: a group whose every member has been
	// penalised has nothing to go on, and must dial one of them rather than refuse the flow.
	hasAlternative := false
	for _, member := range members {
		if member == exclude {
			continue
		}
		if !common.Contains(member.Network(), network) {
			continue
		}
		if g.url != "" && !ignoreHealth && !g.healthy(member, network) {
			continue
		}
		if view.countOf(member) < loadBalancePenaltyThreshold {
			hasAlternative = true
			break
		}
	}
	if !hasAlternative {
		view.ignore = true
	}
	return view
}

// emergencyOrder returns the candidate members ranked by penalty count and then by measured
// latency, or nil when the failure filter does not apply to this selection.
//
// # Why this cannot disturb the normal case
//
// It returns nil unless a member is at or above the demotion threshold and some other member
// can replace it. Below the threshold the member list is returned unwalked, so round-robin
// rotates in configuration order and the latency of a member is never consulted - a group
// that has not failed a dial cannot have its distribution changed by this feature.
//
// # Why penalised members are still in the list
//
// They are ranked last rather than dropped, because they remain dialable as alternates and
// the walk's own candidate test is what skips them. Keeping one list means the rank order and
// the candidacy decision cannot disagree.
func (g *LoadBalance) emergencyOrder(members []adapter.Outbound, network string, attempt loadBalanceAttempt) []adapter.Outbound {
	if attempt.penalties.table == nil || attempt.penalties.ignore {
		return nil
	}
	order := make([]adapter.Outbound, 0, len(members))
	for _, member := range members {
		if member == attempt.exclude {
			continue
		}
		if !common.Contains(member.Network(), network) {
			continue
		}
		if !attempt.ignoreUnavailable && unavailableMember(member, network) {
			// The same candidate test the walk applies, so the rank list cannot name a member
			// the walk would then skip: a nested group whose whole list is exhausted is ranked
			// out only while this selection has somewhere else to go.
			continue
		}
		if g.url != "" && !attempt.ignoreHealth && !g.healthy(member, network) {
			continue
		}
		order = append(order, member)
	}
	if len(order) < 2 {
		return nil
	}
	sort.SliceStable(order, func(i, j int) bool {
		left, right := attempt.penalties.countOf(order[i]), attempt.penalties.countOf(order[j])
		if left != right {
			return left < right
		}
		return g.measurementDelay(order[i], network) < g.measurementDelay(order[j], network)
	})
	return order
}

// measurementDelay reports the member's last measured delay, or no-evidence.
//
// An unmeasured member ranks last among equals rather than first: latency is only a
// tie-breaker between members the ledger considers equally reliable, and preferring the one
// nothing is known about would make the filter choose on the absence of evidence.
func (g *LoadBalance) measurementDelay(member adapter.Outbound, network string) uint16 {
	if g.history == nil || g.healthScope.IsZero() {
		return math.MaxUint16
	}
	history := g.history.LoadURLTestHistoryFor(RealTag(member, network), g.healthScope)
	if history == nil {
		return math.MaxUint16
	}
	return history.Delay
}

// recordPenalty adds one failure to the member's record and reports the new count.
//
// # Why the table is rebuilt rather than mutated
//
// The selection path reads the ledger without a lock, so a writer cannot be mutating the map
// it reads. A new immutable table published with one atomic store gives readers a consistent
// snapshot for the cost of a pointer load, and keeps the write - which only happens on a
// failed dial - behind a mutex where a read-modify-write is safe.
//
// The write is where the generation is enforced as well as observed: extending a table from
// another generation would carry the old network's failures into the new one, so an
// out-of-generation table is replaced instead of updated.
func (g *LoadBalance) recordPenalty(member adapter.Outbound) int {
	generation := g.epoch()
	now := g.now()
	tag := member.Tag()
	g.penaltyWrite.Lock()
	defer g.penaltyWrite.Unlock()
	current := g.penalties.Load()
	var entries map[string]loadBalancePenalty
	if current != nil && current.generation == generation {
		entries = make(map[string]loadBalancePenalty, len(current.entries)+1)
		for existingTag, entry := range current.entries {
			entries[existingTag] = entry
		}
	} else {
		entries = make(map[string]loadBalancePenalty, 1)
	}
	entry := entries[tag]
	if !now.Before(entry.expiresAt) {
		// An expired record is forgotten, not extended. Continuing its count would let a
		// single fresh failure re-arm a demotion that the TTL had already answered.
		entry = loadBalancePenalty{}
	}
	entry.count++
	entry.recordedAt = now
	entry.expiresAt = now.Add(loadBalancePenaltyTTL)
	entries[tag] = entry
	g.penalties.Store(&loadBalancePenaltyTable{generation: generation, entries: entries})
	return entry.count
}

// recordProofOfLife clears the member's record after a successful dial.
//
// This is the ONLY thing a successful dial is allowed to conclude: that this member's path
// works right now. It does not touch health evidence, and it does not touch another member's
// record.
func (g *LoadBalance) recordProofOfLife(member adapter.Outbound) {
	current := g.penalties.Load()
	if current == nil || current.generation != g.epoch() {
		return
	}
	tag := member.Tag()
	if _, loaded := current.entries[tag]; !loaded {
		// The common case: a successful dial by a member that has never failed. Nothing to
		// clear, so nothing is locked and nothing is allocated.
		return
	}
	g.penaltyWrite.Lock()
	defer g.penaltyWrite.Unlock()
	current = g.penalties.Load()
	if current == nil || current.generation != g.epoch() {
		return
	}
	if _, loaded := current.entries[tag]; !loaded {
		return
	}
	entries := make(map[string]loadBalancePenalty, len(current.entries))
	for existingTag, entry := range current.entries {
		if existingTag == tag {
			continue
		}
		entries[existingTag] = entry
	}
	g.penalties.Store(&loadBalancePenaltyTable{generation: current.generation, entries: entries})
}

// GroupUnavailable implements adapter.GroupUnavailableReporter.
//
// It answers one question for a PARENT group: does this group currently have any member its own
// filter would prefer to dial? The answer is derived from the live-dial ledger this group already
// keeps for its own selection - no new counter, no new window and no new state machine - and it is
// true exactly while EVERY member that can carry the network has a live record at or above the
// demotion threshold, in the current network generation.
//
// # Why the threshold, and not "has ever failed"
//
// The per-member threshold is the tree's existing, deliberately conservative answer to "is this
// member still worth choosing first?", and a group-level claim must not be built from weaker
// evidence than the member-level one: one refusal is as likely to be a transient on a working path
// as a dead endpoint, which is why `loadBalancePenaltyThreshold` is three and why a timeout never
// counts at all. "Every member is at or above the threshold" is therefore the first moment the
// group's own selection has NO preferred member left - it fail-opens and dials a demoted member,
// because a group must carry the flow rather than refuse it - and that is precisely the moment a
// parent can start by choosing someone else.
//
// # Why this is not the penalty the outer group must not record
//
// The inner ledger already owns every verdict about the member that dialled; this function only
// REPORTS the state of that ledger. No count moves, no record is written, and the outer group's
// ledger stays empty for the nested member. That distinction is what keeps a failure from being
// counted twice while still letting the outer group learn something true about the nested one.
//
// # Recovery
//
// The fact stops holding when ONE member leaves its window, which happens on the ledger's own
// recovery: a successful dial clears that member's record (recordProofOfLife), a record expires
// after `loadBalancePenaltyTTL`, or a network-generation change drops the whole table. `Until`
// names the earliest expiry, so a group that is never chosen again returns to the rotation without
// any sweeper, timer or callback. The group is never locked out: a parent with no other candidate
// still dials it, which is also how a success can clear the record instead of waiting for the TTL.
func (g *LoadBalance) GroupUnavailable(network string) (adapter.GroupUnavailability, bool) {
	if !g.failover {
		// An unopted group keeps no ledger, so it has no evidence to publish. This is also what
		// preserves the compatibility guarantee: an existing configuration's group can never be
		// skipped by a fact it did not opt into producing.
		return adapter.GroupUnavailability{}, false
	}
	members := g.snapshot()
	if len(members) == 0 {
		return adapter.GroupUnavailability{}, false
	}
	table := g.penalties.Load()
	if table == nil || table.generation != g.epoch() {
		// No failure has ever been recorded, or the records belong to a network generation that no
		// longer exists. Both mean "nothing current to report", exactly as penaltySelection reads
		// them.
		return adapter.GroupUnavailability{}, false
	}
	now := g.now()
	var fact adapter.GroupUnavailability
	capable := 0
	for _, member := range members {
		if !common.Contains(member.Network(), network) {
			continue
		}
		capable++
		entry, loaded := table.entries[member.Tag()]
		if !loaded || !now.Before(entry.expiresAt) {
			// One member is outside its failure window, so this group still has something its own
			// selection would prefer. A group-level fact made from the OTHER members would claim
			// more than the evidence supports.
			return adapter.GroupUnavailability{}, false
		}
		if entry.count < loadBalancePenaltyThreshold {
			return adapter.GroupUnavailability{}, false
		}
		if capable == 1 || entry.count < fact.Failures {
			fact.Failures = entry.count
		}
		if capable == 1 || entry.expiresAt.Before(fact.Until) {
			fact.Until = entry.expiresAt
		}
	}
	if capable == 0 {
		return adapter.GroupUnavailability{}, false
	}
	fact.Members = capable
	return fact, true
}

// loadBalanceRetestValve throttles the forced health round a demotion asks for.
//
// It is an atomic state machine and not a timer or a goroutine: a timer per penalty is a
// resource that has to be cancelled on close and can outlive the group, and the whole point
// of evaluating expiry lazily is that this feature owns no background work of its own.
type loadBalanceRetestValve struct {
	running atomic.Bool
	lastEnd atomic.Int64
}

// begin claims the valve for one forced round, reporting whether the caller owns it.
//
// The CAS collapses a burst: the first failure that reaches the threshold starts a round and
// every other failure in the window leaves it alone. The window is then measured from the END
// of the previous round, so a slow round cannot be immediately followed by another.
func (v *loadBalanceRetestValve) begin(now time.Time, interval time.Duration) bool {
	if !v.running.CompareAndSwap(false, true) {
		return false
	}
	if last := v.lastEnd.Load(); last != 0 && now.Sub(time.Unix(0, last)) < interval {
		v.running.Store(false)
		return false
	}
	return true
}

// end releases the valve and stamps the window from this moment.
func (v *loadBalanceRetestValve) end(now time.Time) {
	v.lastEnd.Store(now.UnixNano())
	v.running.Store(false)
}

// requestForcedRetest asks the group's own health checker for one forced round.
//
// The round runs on the group's context, so Close cancels it, and the valve means at most one
// round is in flight per window no matter how many members are failing.
func (g *LoadBalance) requestForcedRetest() {
	health := g.health.Load()
	if health == nil {
		// Nothing measures the members, so there is no round to force. The penalty still
		// demotes, and a successful dial still clears it.
		return
	}
	if !g.retest.begin(g.now(), loadBalanceForcedRetestInterval) {
		return
	}
	go func() {
		defer g.retest.end(g.now())
		health.CheckOutbounds(g.ctx, true)
	}()
}

// failoverAttemptState is one FLOW's retry budget, carried in the context.
//
// # Why the budget is per-flow context state
//
// The retry belongs to a user flow, not to a group call. A per-group bound multiplies with
// nesting - outer attempt #1 -> inner #1, inner #2; outer alternate -> inner #3, inner #4 - so
// the flow carries one budget instead. A package-level counter would be shared by unrelated
// flows; a parameter would have to be threaded through every caller, including the route path,
// which has no retry of its own to name; and a mutex would be needed for either. The context is
// the one channel every attempt already shares, and deriving it inside the outermost capability
// dial makes it per-flow by construction.
//
// The budget is one alternate, plus one reclaim when a nested group reports that it spent that
// alternate and failed (see failoverExhaustedError): at most three attempts for the flow, never
// one per level.
//
// The state is touched only on the flow's own sequential path - a dial returns before its
// retry begins - so it owns no lock, no atomic, no goroutine and no timer. The zero value is
// not a usable budget: one is created with exactly one alternate for the whole flow.
type failoverAttemptState struct {
	remainingAlternates int
	// reclaimed records that this flow already gave the alternate back to a parent after a
	// nested group spent it and failed.
	//
	// It is a field on the SAME budget rather than a second counter: the alternate is moved,
	// not duplicated, so the flow can spend it again but cannot accumulate alternates. Without
	// the flag every ancestor above an exhausted group could reclaim in turn and the flow would
	// walk member lists on an outage - the exact multiplication the shared budget exists to
	// prevent.
	reclaimed bool
}

// failoverExhaustedError marks the failure of a capability dial that spent the flow's last
// alternate and did not produce a connection.
//
// # Why the fact has to travel in the error
//
// dialMember returns a nil dialler for a nested capability group, because that group owns its own
// retry and its own per-attempt ledger; the outer group therefore cannot attribute the failure to
// a leaf, and must not penalise the wrapper for it. That leaves the outer group one question it
// can still answer - does it have an alternate of its own? - and one it could not answer at all:
// whether the nested result means "the flow has no attempt left because the nested list spent it"
// or "the nested list had no attempt to spend". The error is the channel that already carries the
// attempt's result back through dialMember, so the fact rides there.
//
// It is transparent to every other reader: Unwrap returns the original cause, so RetryThisFlow,
// adapter.IsCallerCancellation, the failure facts and the caller's own errors.Is all keep reading
// exactly the error they read before. Only failoverExhausted looks for the marker.
//
// # Which attempt the marker carries
//
// The DECISIVE one, because the ancestor reads it to answer "is a reclaim worth spending?".
// The ordinary shape is two retryable first-hop failures: the marker carries the first member's
// error, exactly as a failed retry reports it, and the ancestor may replace the exhausted chain.
// When the alternate's failure ends the flow - a target-side result, a caller cancellation, a
// connection that answered and closed: anything RetryThisFlow refuses - the marker carries that
// alternate's error instead. Carrying the retryable first-hop error there would let the ancestor
// spend its reclaim after the decisive attempt had already proved another member cannot help.
type failoverExhaustedError struct {
	cause error
}

func (e *failoverExhaustedError) Error() string { return e.cause.Error() }

func (e *failoverExhaustedError) Unwrap() error { return e.cause }

// failoverExhausted reports whether err says a nested capability dial spent the flow's last
// alternate without producing a connection.
func failoverExhausted(err error) bool {
	var exhausted *failoverExhaustedError
	return errors.As(err, &exhausted)
}

// failoverAttemptStateKey is the context key for the budget.
//
// It is an unexported struct type, so no other package can install a budget the group would
// then trust: only the group's own outermost dial can start one, and the group is the only
// code that can widen it.
type failoverAttemptStateKey struct{}

// failoverBudget returns the flow's budget and a context carrying it, creating the budget when
// this call is the outermost capability dial.
//
// "Outermost" is identified by the ABSENCE of a budget, not by a flag: a nested group called
// with the derived context finds the existing one and consumes it, which is exactly what stops
// nesting from multiplying the alternates. Creation installs the budget on a context derived
// for this call only, so two concurrent flows that share a parent context never share a
// budget.
func failoverBudget(ctx context.Context) (context.Context, *failoverAttemptState) {
	budget, loaded := ctx.Value(failoverAttemptStateKey{}).(*failoverAttemptState)
	if loaded && budget != nil {
		return ctx, budget
	}
	budget = &failoverAttemptState{remainingAlternates: 1}
	return context.WithValue(ctx, failoverAttemptStateKey{}, budget), budget
}

// FailoverEnabled implements adapter.FailoverOutboundGroup.
//
// It reports the configuration's choice, read once at construction. The route path and a
// parent group both refuse to use the retry when it is false, so a configuration that predates
// the option keeps the single attempt it had before the capability existed.
func (g *LoadBalance) FailoverEnabled() bool {
	return g.failover
}

// DialWithFailover implements adapter.FailoverOutboundGroup.
//
// One selection, one dial; on a failure that leaves another member worth trying, one more
// selection with the failed member excluded and one more dial. Never a fresh deadline, never an
// interruption of a connection that already exists. The attempt count is bounded by the flow
// budget: the ordinary case is two attempts, and the one exception is a nested capability group
// that spent the alternate and then reported that the attempt failed - the group above reclaims
// that alternate and spends it on a member outside the nested list, which is the third and last
// attempt a flow can make (see failoverExhaustedError).
//
// # Why the two classifiers are separate
//
// The retry decision (RetryThisFlow) is about the flow and may be permissive; the penalty
// decision (PenalizeMemberGlobally) is about the member and must be conservative. They were
// once one errno test, which is how a destination that was merely down could demote a healthy
// member for every flow. See the two functions for the sets and the reasoning.
//
// The penalty decision is asked about the RESOLVED outbound, not the selected member: dialMember
// returns the leaf that actually dialled, and only a leaf can distinguish the destination from an
// endpoint of its own. The counter is still written against the selected member, because that is
// the row this group's selection reads. A nested capability group returns no dialler at all,
// because its own ledger owns the verdicts for the members it dialled.
//
// # When a nested group spends the flow's alternate
//
// A nested capability group can spend the flow's one alternate on its own second member. If that
// attempt fails too, this group's budget is zero, but the nested list is not this group's list:
// the flow has never tried a member of THIS group. The nested group marks the outcome in the
// error (failoverExhaustedError), and the reclaim below moves the alternate back up one level so
// this group can replace the exhausted member. The replacement is a normal re-run of the strategy
// with the nested member excluded, so health, penalties and the per-flow key all still apply.
//
// The reclaim is deliberately not a second alternate: `reclaimed` on the shared state allows one
// per flow, and the replacement chain is dialled with a spent budget so it never retries. That
// keeps the worst case at three attempts - the nested primary, the nested alternate, this group's
// replacement - no matter how deep or how wide the configuration is.
//
// # Why the budget is consumed only after every check
//
// The alternate is the flow's last dial, so it is not spent until a dial is actually about to
// happen: a failure that is not retryable, an exhausted budget, a caller whose deadline is
// already gone, and a selection that can name nobody all return before the counter moves.
// That is what makes "a cancellation does not consume a retry it then does not use" true
// rather than incidental.
//
// # Why the alternate is chosen by re-running the strategy
//
// The retry is a new selection, not an index step. It therefore re-applies the strategy, the
// per-flow key, the health filter and the failure filter, and it can only ever name a member
// of this group's published list - which is what keeps a group structurally unable to fail
// over outside itself: the "AI pool" restriction in this fork is expressed by a route rule
// selecting a different group whose member list IS that pool, so a group that stayed inside
// its own list needs no separate traffic-class filter to stay in its lane.
//
// # Why the original error is what a failed retry returns
//
// Two failed attempts are two facts, and each member is penalised for its own. The error the
// caller sees is the FIRST one, because that is the failure of the member the group chose:
// reporting the alternate's error would describe a member the caller never heard of and hide
// the fact that the preferred choice is the one that failed. The one exception is the nested
// exhaustion marker below: when the alternate is what decided the flow, the marker carries ITS
// error, because the ancestor reads that error to decide whether a reclaim is worth spending.
func (g *LoadBalance) DialWithFailover(ctx context.Context, metadata *adapter.InboundContext, network string, destination M.Socksaddr) (net.Conn, error) {
	if !g.failover {
		// Both call sites refuse to reach here on an unopted group, so this is the honest
		// answer for a direct caller rather than a business path: one committed selection,
		// one dial, and not one touch of the failure ledger, which is the behaviour the group
		// had before the retry existed.
		return g.dialOnce(ctx, metadata, network, destination)
	}
	ctx, budget := failoverBudget(ctx)
	// A DIAGNOSTIC dial runs the same production retry but leaves no health evidence behind.
	//
	// The group's penalty ledger is not a log: it is what the next selection reads, so a probe that
	// records into it decides which member the user's traffic uses next. A probe failing because the
	// user's network is briefly down would then demote the member that carries them, and the
	// diagnostic that was supposed to explain the selection would have moved it. The marking is done
	// by the diagnostic at its dial boundary (adapter.WithDiagnosticDial); an ordinary flow never
	// carries it, so this branch is unreachable for production traffic.
	diagnostic := adapter.IsDiagnosticDial(ctx)
	members := g.snapshot()
	if len(members) == 0 {
		return nil, E.New(strings.ToUpper(network), " is not supported by outbound: ", g.Tag())
	}
	member := g.selectForFlow(members, metadata, network, true, g.attempt(members, network, nil))
	if member == nil {
		return nil, E.New(strings.ToUpper(network), " is not supported by outbound: ", g.Tag())
	}
	g.Touch()
	adapter.RecordDialStep(ctx, g, member)
	conn, dialler, err := g.dialMember(ctx, member, metadata, network, destination)
	if err == nil {
		if !diagnostic {
			g.recordProofOfLife(member)
		}
		return g.interruptGroup.NewConn(conn, interrupt.IsExternalConnectionFromContext(ctx)), nil
	}
	if !RetryThisFlow(err) {
		// The node answered, or the caller withdrew. A second member cannot fix either, and
		// the flow's one alternate is not spent on it.
		return nil, err
	}
	// The verdict is asked about the outbound that actually dialled (dialler), so a nested
	// direct leaf's refusal is read as the destination answering. The COUNTER stays on the
	// selected member: the ledger has one row per member of THIS group, and a row keyed by an
	// inner group's leaf would never be read by the rotation that has to demote. A nil dialler
	// means a nested failover group made the attempt, and it owns both the retry and the
	// per-attempt verdict; attributing its result here would count the same failure twice.
	if !diagnostic && dialler != nil && PenalizeMemberGlobally(dialler, err) {
		if g.recordPenalty(member) >= loadBalancePenaltyThreshold {
			g.requestForcedRetest()
		}
	}
	if budget.remainingAlternates <= 0 && !budget.reclaimed && failoverExhausted(err) {
		// The nested group spent the flow's alternate on a member of ITS list and the attempt
		// failed. This group's list has not been tried, so the alternate comes back here - once
		// per flow, recorded on the same state - and the ordinary selection below replaces the
		// exhausted member.
		budget.reclaimed = true
		budget.remainingAlternates = 1
	}
	if budget.remainingAlternates <= 0 {
		// The budget is what turns "one alternate per group" into "one alternate per flow":
		// without it a nested chain could dial a second chain and a two-level nesting could
		// reach four attempts. Two outcomes are refused here: a nested group that spent the
		// alternate without saying so, and a flow whose one reclaim has already been used.
		// Reporting the original failure is the honest answer to both.
		return nil, err
	}
	if ctx.Err() != nil {
		// The caller's deadline is already gone (or the flow was cancelled) after the first
		// attempt. Starting a second on a context that can no longer complete would spend the
		// alternate to produce nothing, so the budget is left intact.
		return nil, err
	}
	alternate := g.selectForFlow(members, metadata, network, true, g.attempt(members, network, member))
	if alternate == nil || alternate == member {
		// Nothing else to try: a single-member group, or every other member is unusable.
		// Reporting the original failure is the honest answer.
		return nil, err
	}
	budget.remainingAlternates--
	// Recorded before the dial, because "this call spent the flow's last alternate" is what the
	// failure of that dial has to report upward. A group that merely inherited a spent budget
	// says nothing: its ancestor is the one that spent it and already knows.
	spentLastAlternate := budget.remainingAlternates == 0
	if g.logger != nil {
		g.logger.Debug("loadbalance group ", g.Tag(), ": ", member.Tag(), " failed (", err, "), trying ", alternate.Tag())
	}
	adapter.RecordDialStep(ctx, g, alternate)
	alternateConn, alternateDialler, alternateErr := g.dialMember(ctx, alternate, metadata, network, destination)
	if alternateErr != nil {
		if !diagnostic && alternateDialler != nil && PenalizeMemberGlobally(alternateDialler, alternateErr) {
			// Both first hops failed, and both facts are worth keeping: the alternate failed
			// for its own reason, not because the first member did. A diagnostic keeps neither,
			// for the reason stated where the marker is read.
			g.recordPenalty(alternate)
		}
		if spentLastAlternate {
			// The flow's last attempt at this level is gone, so the group that chose this one
			// has to decide whether to reclaim the alternate and replace the whole chain. The
			// marker must carry the failure that DECIDES the flow: the ordinary shape is two
			// retryable first-hop failures, where the first member's error is what the caller
			// sees, but an alternate that ends the flow - a target-side answer, a caller
			// cancellation, anything RetryThisFlow refuses - is the decisive attempt. Keeping
			// the retryable first-hop error in that case would tell the ancestor "another
			// member could help" after the decisive attempt had already proved it cannot, and
			// the ancestor would spend its reclaim on a destination that answered.
			//
			// The rule is asked at THIS level even when the primary error already carries the
			// fact (a nested group deeper in the chain reported its own exhaustion), because
			// THIS level is the one that spent the flow's last alternate: its alternate's
			// result is what decides the flow. A retryable nested marker is still returned as
			// it is - one marker is enough, and stacking a second would only make the chain
			// noisier - but a decisive alternate replaces that marker's cause. Without the
			// replacement the three-level shape would report the innermost retryable first-hop
			// refusal for a flow that ended on a target-side answer one level up.
			if !RetryThisFlow(alternateErr) {
				return nil, &failoverExhaustedError{cause: alternateErr}
			}
			if !failoverExhausted(err) {
				return nil, &failoverExhaustedError{cause: err}
			}
		}
		return nil, err
	}
	if !diagnostic {
		g.recordProofOfLife(alternate)
	}
	if g.logger != nil {
		// The selection move is logged because it is otherwise invisible: the connection
		// works, and only the group knows that a different member carried it. Nothing is
		// interrupted here - a connection already handed to a caller belongs to the member
		// it was given, and this decision is about the attempt that has not produced one.
		g.logger.Info("loadbalance group ", g.Tag(), ": moved a flow from ", member.Tag(), " to ", alternate.Tag(), " after a path failure")
	}
	return g.interruptGroup.NewConn(alternateConn, interrupt.IsExternalConnectionFromContext(ctx)), nil
}

// dialOnce is the pre-failover behaviour: one committed selection, one dial, no ledger and no
// retry.
//
// It exists so the compatibility guarantee has a single implementation to point at. A group
// that did not opt in reaches it through DialWithFailover's guard, and the route path reaches
// the equivalent behaviour by never asking for the capability at all.
func (g *LoadBalance) dialOnce(ctx context.Context, metadata *adapter.InboundContext, network string, destination M.Socksaddr) (net.Conn, error) {
	member := g.SelectForFlow(metadata, network, true)
	if member == nil {
		return nil, E.New(strings.ToUpper(network), " is not supported by outbound: ", g.Tag())
	}
	g.Touch()
	adapter.RecordDialStep(ctx, g, member)
	conn, _, err := g.dialMember(ctx, member, metadata, network, destination)
	if err != nil {
		return nil, err
	}
	return g.interruptGroup.NewConn(conn, interrupt.IsExternalConnectionFromContext(ctx)), nil
}

// dialMember dials one selected member.
//
// A member that is itself an OPTED-IN failover-capable group is asked to dial through its OWN
// policy, so a nested group's replacement stays inside the nested group: the outer group chose
// the nested group, and which member inside it serves the flow is the nested group's decision.
// The nested call receives the same context, so it consumes the flow's shared budget instead of
// starting a second one. That group also owns its per-attempt failure ledger, so the returned
// dialler is nil: the caller must not attribute this attempt to the wrapper it selected.
//
// A group that did NOT opt in - and any leaf - is resolved here, committing the nested choice,
// because the connection this is for is real, and dialled exactly once. The opt-in of a member
// is the member's own decision: an outer group cannot enable a nested group's retry.
//
// The second result is the outbound whose own DialContext produced err - the resolved leaf - and
// it is what the penalty classifier must be asked about. It is nil when no leaf ran the attempt:
// a delegated nested failover group, or a resolution error before any dial. The error itself is
// passed through unchanged; when the delegated group spent the flow's last alternate and failed,
// that fact is carried inside it (failoverExhaustedError) and unwraps to the same cause.
func (g *LoadBalance) dialMember(ctx context.Context, member adapter.Outbound, metadata *adapter.InboundContext, network string, destination M.Socksaddr) (net.Conn, adapter.Outbound, error) {
	if failover, isFailover := member.(adapter.FailoverOutboundGroup); isFailover && failover.FailoverEnabled() {
		conn, err := failover.DialWithFailover(ctx, metadata, network, destination)
		return conn, nil, err
	}

	leaf, err := loadBalanceDialLeaf(member, metadata, network)
	if err != nil {
		return nil, nil, err
	}
	// Route-only candidates are a pool for route matching and for whichever actual member needs an
	// IP. They must not be finalized from the group's previewed primary: a failover alternate can
	// have a different capability. Decide for THIS resolved leaf without mutating the shared
	// metadata/candidate slice used by the primary and its alternate.
	if metadata != nil && metadata.DestinationAddressesRouteOnly && !adapter.OutboundRequiresIP(leaf, metadata) {
		// The candidate list is route-only evidence for this domain-capable leaf. The IP-list
		// dial APIs reject an empty candidate list with a non-IP destination, even when the
		// carried strategy/interface/fallback fields are nonzero. The ordinary non-failover
		// route path also calls DialContext directly after route-only candidates are cleared;
		// those fields only govern IP candidate scheduling, so bypass the carrier for this
		// domain attempt instead of passing an invalid empty list to a parallel/serial API.
		conn, err := leaf.DialContext(ctx, network, destination)
		return conn, leaf, err
	}
	options := adapter.FailoverDialOptionsFromContext(ctx)
	// Admission is per actual attempt, after the leased-leaf capability decision above. A
	// domain-capable leaf whose route-only list was cleared never reaches this block: no address is
	// eligible to dial, so policy must not reject the flow for candidates that leaf will not use.
	// Every candidate this attempt CAN pass to an IP-list dialer is admitted on a per-attempt
	// metadata copy; the shared route-only pool remains untouched for the primary/alternate.
	if len(options.DestinationAddresses) > 0 && metadata != nil {
		if admitter, ok := g.router.(adapter.DialCandidateAdmitter); ok {
			attemptMetadata := *metadata
			attemptMetadata.DestinationAddresses = append(attemptMetadata.DestinationAddresses[:0:0], options.DestinationAddresses...)
			flowOutbound := metadata.RouteOutbound
			if flowOutbound == "" {
				flowOutbound = g.Tag()
			}
			err = admitter.AdmitDialCandidates(ctx, &attemptMetadata, flowOutbound)
			if err != nil {
				return nil, leaf, err
			}
			options.DestinationAddresses = attemptMetadata.DestinationAddresses
		}
	}
	// The per-flow dial configuration from `route_options` travels in the context, because a typed assertion on
	// the failover shim's embedded `adapter.Outbound` hides the parallel surface, and this leaf call used to be
	// where those four options died:
	//
	//	leaf.DialContext(ctx, network, destination)   // no parameter for any of them
	//
	// A leaf without the richer surface still gets exactly that call, which is the behaviour before the carrier
	// existed. A leaf with it now receives the interface strategy, the interface selection and the fallback
	// cadence the rule asked for, so `failover: true` stops being the one outbound shape where per-connection
	// dial options are advisory - the packet path kept them all along, because it passes the leaf rather than
	// the shim.
	if !options.IsZero() {

		if parallel, isParallel := leaf.(dialer.ParallelNetworkDialer); isParallel {
			conn, err := parallel.DialParallelNetwork(ctx, network, destination, options.DestinationAddresses, options.NetworkStrategy, options.NetworkType, options.FallbackNetworkType, options.FallbackDelay)
			return conn, leaf, err
		}
		// A leaf WITHOUT the parallel surface still gets the whole candidate list. Falling through
		// to leaf.DialContext here would dial only `destination` and silently discard every other
		// candidate - exactly the behaviour the connection manager provided for these flows before
		// the group owned their dial, so this is the same call it made (`DialSerialNetwork`), with
		// the same serial order. The route shim reaches this branch for every multi-address flow
		// (route/failover.go), so a proxy member must keep its fallback addresses.
		conn, err := dialer.DialSerialNetwork(ctx, leaf, network, destination, options.DestinationAddresses, options.NetworkStrategy, options.NetworkType, options.FallbackNetworkType, options.FallbackDelay)
		return conn, leaf, err
	}
	conn, err := leaf.DialContext(ctx, network, destination)
	return conn, leaf, err
}

// loadBalanceDialLeaf resolves a selected member down to the outbound that will carry the
// connection, committing a nested group's choice on the way.
//
// It is the dial-side counterpart of ResolveURLTestLeaf: that one previews, because a
// measurement must not move a group, and this one commits, because the connection is what the
// choice is for.
func loadBalanceDialLeaf(member adapter.Outbound, metadata *adapter.InboundContext, network string) (adapter.Outbound, error) {
	visited := make(map[adapter.Outbound]struct{}, 4)
	for {
		group, isGroup := member.(adapter.OutboundGroup)
		if !isGroup {
			return member, nil
		}
		if _, seen := visited[member]; seen {
			return nil, E.New("outbound group cycle detected at ", member.Tag())
		}
		visited[member] = struct{}{}
		var next adapter.Outbound
		if flowAware, isFlowAware := group.(adapter.FlowAwareOutboundGroup); isFlowAware {
			next = flowAware.SelectForFlow(metadata, network, true)
		} else {
			next = group.Selected(network)
		}
		if next == nil {
			return nil, E.New(strings.ToUpper(network), " is not supported by outbound: ", group.Tag())
		}
		member = next
	}
}
