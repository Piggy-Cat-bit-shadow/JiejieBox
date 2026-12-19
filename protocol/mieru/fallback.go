package mieru

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/dialer"
	"github.com/sagernet/sing-box/common/receivebudget"
	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/sagernet/sing-box/option"
	E "github.com/sagernet/sing/common/exceptions"
	N "github.com/sagernet/sing/common/network"

	mieruclient "github.com/enfein/mieru/v3/apis/client"
	mierumodel "github.com/enfein/mieru/v3/apis/model"
	"github.com/enfein/mieru/v3/pkg/stderror"
)

// fallbackCooldown is the first window in which a failed primary transport is
// kept out of the preferred path. A failed recovery probe doubles the window
// up to fallbackCooldownMax, so a persistently dead endpoint is not probed at
// a fixed high rate. This is not a background probe interval: the first
// business dial after the window is the only thing that may test the primary.
const (
	fallbackCooldown    = 30 * time.Second
	fallbackCooldownMax = 5 * time.Minute

	// fallbackAttemptTimeout is the budget of ONE transport attempt inside a
	// fallback dial. It is what leaves the backup a real chance: without it the
	// primary's SDK handshake (10 s) consumes the caller's whole deadline and
	// the secondary is never tried.
	//
	// Why 5 s is the default:
	//   - it is the value this tree already uses for one network establishment
	//     step (constant.TCPConnectTimeout) and for draining a dial at teardown
	//     (dialDrainTimeout), so it adds no new number to the contract;
	//   - it is half of the SDK's own 10 s handshake contract, so a caller with
	//     a 10 s budget still has a usable second attempt;
	//   - the worst case of a fallback dial stays 2 x 5 s = 10 s, which is the
	//     single-attempt bound the tree had before fallback existed;
	//   - a healthy but slow handshake (measured at 2 s in the tests) is still
	//     inside one attempt, so the budget does not turn "slow" into "failed".
	//
	// 2-3 s is deliberately NOT the default: it is used as an experimental
	// condition in tests, where the shorter wall clock makes the mechanism
	// visible, not as a production bound that would fail slow-but-working
	// handshakes.
	fallbackAttemptTimeout = 5 * time.Second
)

type dialFailureClass uint8

const (
	dialSuccess dialFailureClass = iota
	// dialTransportFailure is evidence that the proxy transport/session could
	// not carry the request. It is the only class that may change the primary
	// preference and make this dial try the secondary.
	dialTransportFailure
	// dialTargetFailure means the Mieru server answered with a SOCKS reply
	// (for example connection refused). The proxy path and authentication are
	// working; the destination failed. It must not trip the transport health.
	dialTargetFailure
	// dialCallerCancel is the REQUESTER withdrawing: context.Canceled.
	// Retrying the other transport would duplicate work nobody is waiting for.
	dialCallerCancel
	// dialCallerDeadline is the REQUESTER's deadline expiring. It is kept apart
	// from a cancel because the two are different facts for the caller (and for
	// a log reader), even though both forbid the backup and neither is evidence
	// about the far side.
	dialCallerDeadline
	// dialLocalFailure is this process/machine or its configuration: bind or
	// permission failures, a stopped SDK client, an invalid address, or a local
	// interface that cannot provide an address. It is deliberately not Caller
	// (nobody withdrew) and not Path (the member is not at fault), so the
	// exported fact is Dial/Local and no consumer may retry or demote. It also
	// does NOT try the other transport: the same local condition would fail it
	// the same way.
	dialLocalFailure
	// dialEndpointFailure is preparation of the PROXY ENDPOINT's address: DNS
	// resolution or address lookup of the configured server. It is local to
	// this endpoint rather than to the requester or the member's path, so the
	// fact is Dial/Local; but the fallback endpoint may carry a different
	// server (fallback.server can be another name or a literal IP), so one
	// attempt on the other transport is legitimate. Keeping the two ideas
	// apart is what makes "try the backup, but do not blame the node" possible.
	dialEndpointFailure
	// dialAmbiguousFailure is the conservative bucket. A handshake that ends
	// with a bare EOF can be an authentication failure, a server-side close or
	// a dead underlay; the SDK does not expose a stable discriminator. Keeping
	// the primary preference and returning the real error is safer than
	// claiming an automatic recovery.
	dialAmbiguousFailure
	// dialSocketFailure is DEFINITE evidence from the socket layer: the kernel
	// refused the attempt, or reported that this endpoint cannot be reached.
	// The evidence is the typed error captured by the bridge (see
	// dial_observation.go), classified with the same errno sets as the rest of
	// the tree (common/dialer.ErroredWith), not a text guess: Windows formats
	// the message in the system language, so text is not a stable source.
	//
	// It behaves like dialTransportFailure for retry and cooldown, and differs
	// in exactly one decision: two definite socket failures are proof that both
	// endpoints are unusable right now, so the secondary preference may persist
	// through its cooldown instead of being reset after every request.
	dialSocketFailure
	// dialSocketTimeout is a socket-stage failure whose error is a kernel
	// connect timeout or a reset during connect. It is transport evidence and
	// must try the other transport, but it is NOT proof about the endpoint: a
	// silent path and a slow endpoint are indistinguishable.
	//
	// It deliberately carries NO FailureFacts. The SDK flattens this error to
	// text ("NewTCPUnderlay() failed: ... i/o timeout"), so the group's
	// isTimeoutFailure can no longer see a net.Error; a Path fact at the dial
	// stage would then demote a member for a mere stall, which is exactly the
	// demotion the group's timeout rule exists to prevent. Unknown is the
	// honest value, and it keeps the group's conservative default.
	dialSocketTimeout
	// dialAttemptTimeout is THIS ADAPTER's per-attempt budget expiring while
	// the requester still had time. It is not the caller's deadline and it is
	// not evidence about the far side: a slow-but-working handshake looks the
	// same. Two decisions are deliberately separate for this class:
	//
	//   - it MAY try the other transport for this dial (that is the fallback's
	//     whole purpose, and the backup attempt is bounded by the caller's
	//     remaining time);
	//   - it publishes the bounded secondary preference (a primary that stayed
	//     silent for a whole attempt is exactly what the fallback exists for),
	//     but it carries NO FailureFacts, so no consumer reads it as a proof
	//     about the member's path.
	dialAttemptTimeout
)

func (c dialFailureClass) String() string {
	switch c {
	case dialSuccess:
		return "success"
	case dialTransportFailure:
		return "transport"
	case dialTargetFailure:
		return "target"
	case dialCallerCancel:
		return "caller-cancel"
	case dialCallerDeadline:
		return "caller-deadline"
	case dialLocalFailure:
		return "local"
	case dialEndpointFailure:
		return "endpoint"
	case dialAmbiguousFailure:
		return "ambiguous"
	case dialSocketFailure:
		return "socket"
	case dialSocketTimeout:
		return "socket-timeout"
	case dialAttemptTimeout:
		return "attempt-timeout"
	default:
		return "unknown"
	}
}

// callerFailureClass separates the requester's two withdrawals. Both forbid the
// backup transport and neither is evidence about the far side, but the route
// logs and the tests must be able to tell "the caller cancelled" from "the
// caller's deadline expired".
func callerFailureClass(err error) dialFailureClass {
	if errors.Is(err, context.DeadlineExceeded) {
		return dialCallerDeadline
	}
	return dialCallerCancel
}

func isCallerClass(class dialFailureClass) bool {
	return class == dialCallerCancel || class == dialCallerDeadline
}

// classifyDialError separates a failed SDK DialContext into the only decisions
// this selector is allowed to make.
//
// The SDK returns plain fmt errors from PostDialHandshake; only the final SOCKS
// reply is a stable protocol fact. Socket dial errors, write errors and read
// timeouts are transport evidence. A bare EOF is intentionally ambiguous:
// wrong credentials, a server-side target close and an underlay FIN all look
// the same at this API boundary. A valid non-success SOCKS reply is target
// evidence and is never allowed to mark the transport unhealthy.
//
// `observed` is the bridge's typed record of what the fork dialer returned
// during this attempt. It is consulted before the text rules because the SDK
// flattens the error with fmt.Errorf("%v") and the type - the only thing that
// survives localization - is gone by now. See dial_observation.go.
func classifyDialError(ctx context.Context, err error, transport mieruTransport, observed *dialObservation) dialFailureClass {
	if err == nil {
		return dialSuccess
	}
	if ctx != nil && ctx.Err() != nil {
		return callerFailureClass(ctx.Err())
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return callerFailureClass(err)
	}
	if resourceguard.IsLocalRejection(err) {
		// This process's admission policy refused the underlay, or the requester withdrew while it
		// waited. Neither is evidence about the far side, so it must not become a transport switch
		// or a node penalty.
		return dialLocalFailure
	}
	if errors.Is(err, mieruclient.ErrClientIsNotRunning) {
		// This process's lifecycle, not the requester's: the client was
		// stopped while this dial was pending.
		return dialLocalFailure
	}
	var dnsError *net.DNSError
	if errors.As(err, &dnsError) {
		return dialEndpointFailure
	}
	var addressError *net.AddrError
	if errors.As(err, &addressError) {
		return dialEndpointFailure
	}
	if errors.Is(err, os.ErrPermission) {
		return dialLocalFailure
	}

	// Typed socket evidence, recovered from the fork dialer before the SDK
	// replaced the chain with a string.
	if observed != nil {
		if setupErr := observed.setupFailure(); setupErr != nil {
			if resourceguard.IsLocalRejection(setupErr) {
				// The admission refusal was recorded while it still had its type; see
				// serverDialer.admit. It is this process's decision, not the path's.
				return dialLocalFailure
			}
			if class, classified := classifySocketError(setupErr); classified {
				return reclassifyTimeoutForCaller(ctx, class)
			}
		}
	}

	var typedError stderror.TypedError
	if errors.As(err, &typedError) {
		switch stderror.GetErrorType(typedError) {
		case stderror.NETWORK_ERROR, stderror.PROTOCOL_ERROR:
			return dialTransportFailure
		case stderror.CRYPTO_ERROR, stderror.REPLAY_ERROR:
			return dialAmbiguousFailure
		}
	}

	message := err.Error()
	lower := strings.ToLower(message)
	if strings.Contains(message, "server returned socks5 error code") {
		return dialTargetFailure
	}
	// Our OWN lifecycle message, not an OS string: the packet dialer refused to
	// register a socket because the outbound was closed (or a generation was
	// replaced). The SDK wraps it as "NewUDPUnderlay() failed: ...", so the
	// underlay rule below would otherwise report a teardown as a transport
	// failure and could switch transports after Close. The English text is
	// stable because this package writes it.
	if strings.Contains(message, "mieru: outbound was closed") ||
		strings.Contains(message, "mieru: outbound is closed") {
		return dialLocalFailure
	}
	if strings.Contains(message, "failed to read socks5 connection response") {
		// A read timeout can be the CALLER's deadline rather than a silent server: the SDK bounds this
		// read by the same context, and when the budget has passed the I/O error surfaces as
		// "…: TIMEOUT" while ctx.Err() is not observable yet. Counting that as a transport failure
		// starts a cooldown and switches the next request to the backup transport on the strength of
		// the caller's own budget. Measured: -count=20 on
		// TestCallerDeadlineBoundsASilentServerResponse failed 5 times, always with the caller's 2 s
		// budget returning at 2.0002 s and this timeout in the chain.
		if (isTimeout(err) || strings.Contains(lower, "timeout") || strings.Contains(lower, "deadline exceeded")) &&
			callerDeadlineExpired(ctx) {
			return dialCallerDeadline
		}
		if isTimeout(err) || strings.Contains(lower, "timeout") || strings.Contains(lower, "deadline exceeded") {
			return dialTransportFailure
		}
		if strings.Contains(lower, "connection reset") ||
			strings.Contains(lower, "connection aborted") ||
			strings.Contains(lower, "forcibly closed") ||
			strings.Contains(lower, "broken pipe") {
			return dialTransportFailure
		}
		if errors.Is(err, io.EOF) || strings.Contains(lower, "eof") {
			if transport.udp {
				// Linux reports an unreachable UDP peer as a bare EOF. A UDP
				// primary with no reply is exactly the blackhole this fallback
				// exists for; unlike a TCP EOF it cannot be a server-side
				// target close after an accepted stream.
				return dialTransportFailure
			}
			return dialAmbiguousFailure
		}
		return dialAmbiguousFailure
	}
	if strings.Contains(message, "failed to write socks5 connection request") {
		return dialTransportFailure
	}
	if strings.Contains(message, "NewTCPUnderlay() failed") ||
		strings.Contains(message, "NewUDPUnderlay() failed") ||
		strings.Contains(message, "AddSession() failed") {
		return dialTransportFailure
	}
	if isTimeout(err) {
		return dialTransportFailure
	}
	if strings.Contains(lower, "connection refused") ||
		strings.Contains(lower, "no connection could be made") ||
		strings.Contains(lower, "connection reset") ||
		strings.Contains(lower, "connection aborted") ||
		strings.Contains(lower, "network is unreachable") ||
		strings.Contains(lower, "host is unreachable") {
		return dialTransportFailure
	}
	if strings.Contains(lower, "client password is not set") ||
		strings.Contains(lower, "no server listening endpoint") ||
		strings.Contains(lower, "unsupported network") {
		// Configuration/lifecycle, not the requester: this process must not
		// switch transports or blame the member for it.
		return dialLocalFailure
	}
	return dialAmbiguousFailure
}

func isTimeout(err error) bool {
	var netError net.Error
	return errors.As(err, &netError) && netError.Timeout()
}

// callerDeadlineExpired reports whether the caller's own deadline has already passed, even if
// `ctx.Err()` is still nil.
//
// The two facts differ: the std library arms the context's error from a timer goroutine, so between
// the deadline instant and that goroutine running, `Err()` is nil while the deadline is behind us.
// A transport timeout observed in that window is the caller's budget expiring, not evidence about
// the far side - and counting it as transport evidence starts a cooldown and switches the NEXT
// request to the backup transport.
//
// Measured (2026-12-02): `TestFailedSessionOnASharedUnderlayLeavesTheHealthyFlowAlive` failed on
// macOS with a 250 ms caller budget that returned at 252 ms and was recorded as a primary TRANSPORT
// failure; the same family reproduced 2 of 3 full-package runs on Windows, always in the
// caller-deadline tests.
func callerDeadlineExpired(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	deadline, hasDeadline := ctx.Deadline()
	return hasDeadline && !time.Now().Before(deadline)
}

// reclassifyTimeoutForCaller attributes a TIMEOUT-class failure to the caller when the caller's own
// deadline had already passed. Only the two timeout classes are reclassified: an explicit transport
// failure (a refusal, a reset, a broken handshake) stays transport evidence even if the budget ran
// out afterwards, because the far side was still demonstrably at fault.
func reclassifyTimeoutForCaller(ctx context.Context, class dialFailureClass) dialFailureClass {
	if class != dialSocketTimeout && class != dialAttemptTimeout {
		return class
	}
	if !callerDeadlineExpired(ctx) {
		return class
	}
	return dialCallerDeadline
}

// classifySocketError reads the bridge-captured socket error with the shared
// errno sets instead of matching English text.
//
// The sets and ErroredWith come from common/dialer because it is already the
// single place where the POSIX and Winsock spellings of these conditions live
// (see common/dialer/windows_socket_errors.go): on Windows the raw 10061
// "refused" never equals syscall.ECONNREFUSED, and the message itself is
// formatted in the system language, so neither a syscall constant nor an
// English string is a portable test.
//
// The distinction this function adds is between DEFINITE and soft evidence:
//
//	refused / unreachable / cannot assign     definite (dialSocketFailure)
//	kernel connect timeout, reset at connect  transport evidence, not proof
//
// A refused listener is a fact about this moment: something on the path
// answered and declined. An unreachable network is a fact that the packet
// never left. A timeout is not proof of anything - only that nobody answered.
func classifySocketError(err error) (dialFailureClass, bool) {
	// Address preparation of the endpoint comes first: a resolver error is
	// typed here even when the SDK flattened it for the caller. The other
	// transport may use a different server, so it is worth one attempt, but the
	// fact is Local (see dialEndpointFailure).
	var dnsError *net.DNSError
	if errors.As(err, &dnsError) {
		return dialEndpointFailure, true
	}
	var addressError *net.AddrError
	if errors.As(err, &addressError) {
		return dialEndpointFailure, true
	}
	switch {
	case dialer.ErroredWith(err, dialer.PeerAnsweredErrnos...):
		// Something answered: the TCP listener refused, or a connected UDP
		// socket received ICMP port-unreachable. The proxy endpoint is not
		// accepting this transport right now, which is definite.
		return dialSocketFailure, true
	case dialer.ErroredWith(err, dialer.UnreachableErrnos...):
		// The kernel says this address family/route cannot carry the packet.
		// Whatever the remote endpoint is doing, this attempt could not reach
		// it, so the other transport is the only useful next step.
		return dialSocketFailure, true
	case dialer.ErroredWith(err, dialer.PathFailureErrnos...):
		// The leftovers of that set are EADDRNOTAVAIL/ENETDOWN: this MACHINE's
		// interface could not provide an address. That is local, not the
		// member's path, and the other transport would fail the same way, so
		// it must neither switch preference nor demote the member.
		return dialLocalFailure, true
	case dialer.ErroredWith(err, dialer.TimeoutErrnos...):
		// The kernel's own connect timeout is not proof the endpoint is down.
		return dialSocketTimeout, true
	case dialer.ErroredWith(err, dialer.ResetErrnos...):
		// A reset during connect: something answered and closed, but one
		// answer is not proof that a later attempt fails.
		return dialSocketTimeout, true
	case errors.Is(err, os.ErrPermission):
		return dialLocalFailure, true
	case isTimeout(err):
		// A media timeout from the connect path (not a bare errno): the
		// attempt died before any protocol byte, but a stall is not proof.
		return dialSocketTimeout, true
	}
	return dialSuccess, false
}

// isTransportClass reports whether this class licenses trying the other
// transport in the same dial. The definite socket class does, because the
// evidence names the first hop to the proxy endpoint rather than the target;
// the endpoint-resolution class does, because the fallback endpoint may carry a
// different server; the attempt-budget class does, because that is the whole
// purpose of the per-attempt budget.
//
// This is DELIBERATELY a separate decision from report(): whether the backup is
// attempted for THIS dial and whether the NEXT dial prefers it are different
// questions. A caller withdrawal answers "no" to both; an attempt timeout
// answers "yes" to both but carries no FailureFacts; a target failure answers
// "no" to both.
func isTransportClass(class dialFailureClass) bool {
	return class == dialTransportFailure || class == dialSocketFailure || class == dialSocketTimeout ||
		class == dialEndpointFailure || class == dialAttemptTimeout
}

// isDefiniteSetupClass reports whether a failed attempt carries a STABLE,
// locally-proven fact that this endpoint cannot be used right now: the kernel
// refused/unreachable it, or its address does not resolve. Only
// reportBothFailed reads this: two such failures mean neither endpoint can be
// used, while a silent handshake may be wrong credentials on a healthy
// endpoint and an endpoint failure followed by a silent one is cheap to
// re-test on the primary.
func isDefiniteSetupClass(class dialFailureClass) bool {
	return class == dialSocketFailure || class == dialEndpointFailure
}

// aggregateFailureClass decides which attempt's evidence the AGGREGATE of a
// failed primary + failed secondary reports.
//
// # Why the secondary's class alone is not enough
//
// Before this round the aggregate was wrapped with the secondary class,
// because the secondary is the last attempt and every class that reached here
// produced a fact. The socket classes broke that assumption in two directions:
//
//   - a definite socket failure on the PRIMARY is stronger evidence (Dial/Path)
//     than a handshake timeout on the secondary (Handshake/Path), and it is the
//     stage the directive requires to be accurate;
//   - a socket connect timeout carries NO fact on purpose, so taking the
//     secondary class erased the primary's proof completely (a group then
//     stopped retrying/penalising evidence that still existed).
//
// The rule below is the smallest one that keeps both the old contract and the
// new evidence:
//
//	target reply anywhere            -> Target/Target
//	a definite socket failure        -> Dial/Path
//	secondary handshake transport    -> Handshake/Path   (the pre-round-1 rule)
//	secondary socket timeout after a
//	handshake failure on the primary -> Handshake/Path   (it was `transport`
//	                                      before this round; do not lose it)
//	secondary attempt timeout after a
//	handshake failure on the primary -> Handshake/Path   (our own cap is weaker
//	                                      than the primary's handshake evidence,
//	                                      but it must not erase it)
//	anything else                    -> no fact
//
// Target outranks a definite failure because a SOCKS reply proves the proxy
// path worked through the secondary; the member is healthy and the target is
// the failure. A secondary-only soft class (timeout, attempt timeout,
// ambiguous, caller) stays fact-less: soft evidence from the LAST attempt
// cannot borrow certainty from nothing, and the primary's handshake evidence is
// only restored for the pair that published it before.
func aggregateFailureClass(primaryClass, secondaryClass dialFailureClass) (dialFailureClass, bool) {
	switch {
	case secondaryClass == dialTargetFailure:
		return secondaryClass, true
	case primaryClass == dialSocketFailure || secondaryClass == dialSocketFailure:
		return dialSocketFailure, true
	case secondaryClass == dialTransportFailure:
		return secondaryClass, true
	case (secondaryClass == dialSocketTimeout || secondaryClass == dialAttemptTimeout) &&
		primaryClass == dialTransportFailure:
		return primaryClass, true
	}
	return dialSuccess, false
}

// wrapFailureFacts attaches the narrow adapter failure fact to a Mieru dial
// error. This is the only producer needed for the cross-protocol policy: a
// group can then tell a target refusal from a first-hop path failure without
// parsing strings. Ambiguous EOF stays fact-less (Unknown), so the group's
// existing conservative errno policy still applies.
func wrapFailureFacts(err error, class dialFailureClass) error {
	if err == nil {
		return nil
	}
	var facts adapter.FailureFacts
	switch class {
	case dialTargetFailure:
		facts = adapter.TargetFailureFacts()
	case dialTransportFailure:
		facts = adapter.PathFailureFacts(adapter.FailureStageHandshake)
	case dialSocketFailure:
		// The proof came from the socket to the proxy endpoint, before any
		// Mieru byte could be exchanged: the dial stage, this member's path.
		facts = adapter.PathFailureFacts(adapter.FailureStageDial)
	case dialCallerCancel, dialCallerDeadline:
		facts = adapter.FailureFacts{Stage: adapter.FailureStageDial, Origin: adapter.FailureOriginCaller}
	case dialLocalFailure, dialEndpointFailure:
		// DNS policy, permission, configuration, this process's lifecycle, or
		// the proxy endpoint's own address lookup. Local is a neutral origin:
		// no flow retry and no global penalty. Endpoint failures are allowed to
		// TRY the other transport (see isTransportClass), but the fact must not
		// blame the member's path for a name that did not resolve.
		facts = adapter.FailureFacts{Stage: adapter.FailureStageDial, Origin: adapter.FailureOriginLocal}
	case dialAttemptTimeout:
		// This adapter's own budget expired; the handshake may still be slow
		// rather than dead, so there is no proof to publish. Same rule as
		// dialSocketTimeout, one step weaker.
		return err
	default:
		// dialSocketTimeout and dialAmbiguousFailure stay fact-less on purpose:
		// see the class comments. Unknown is not a verdict.
		return err
	}
	return adapter.WrapFailure(err, facts)
}

type fallbackPreference uint8

const (
	fallbackPrimary fallbackPreference = iota
	fallbackSecondary
)

func (p fallbackPreference) String() string {
	if p == fallbackSecondary {
		return "secondary"
	}
	return "primary"
}

type fallbackSnapshot struct {
	Generation     uint64
	Preferred      fallbackPreference
	PrimaryUntil   time.Time
	Probing        bool
	Probes         uint64
	PrimaryFailure uint64
	SecondaryWins  uint64
}

// fallbackSelector is the entire mutable fallback state. It never performs
// network I/O, never starts a goroutine and never holds a lock across a dial.
// A generation token makes a late completion from an old network unable to
// publish a preference for the current one.
type fallbackSelector struct {
	access       sync.Mutex
	now          func() time.Time
	baseCooldown time.Duration
	cooldown     time.Duration

	generation   uint64
	preferred    fallbackPreference
	primaryUntil time.Time
	probing      bool
	// probingEarly is true when the in-flight probe was claimed after the
	// preferred secondary failed, instead of by choose() once the cooldown
	// elapsed. earlyProbeSpent bounds that demand-driven re-probe to one per
	// cooldown window: a failed early probe is evidence from the primary and
	// must not turn every later secondary failure into another probe.
	probingEarly    bool
	earlyProbeSpent bool
	// bothDefinite records the existing stable-outage state: both transports
	// failed with definite setup evidence and the next probes wait for the
	// cooldown instead of re-dialling the primary on every request.
	bothDefinite bool
	closed       bool

	probes         uint64
	primaryFailure uint64
	secondaryWins  uint64
}

func newFallbackSelector(generation uint64) *fallbackSelector {
	return &fallbackSelector{
		now:          time.Now,
		baseCooldown: fallbackCooldown,
		cooldown:     fallbackCooldown,
		generation:   generation,
		preferred:    fallbackPrimary,
	}
}

// choose decides which transport a new session should try.
//
// While the secondary is preferred, one caller at a time may be designated as
// the primary recovery probe once the cooldown has elapsed. Every other caller
// continues on the secondary; there is no global lock or probe storm.
func (s *fallbackSelector) choose(generation uint64) (fallbackPreference, bool, bool) {
	s.access.Lock()
	defer s.access.Unlock()
	if s.closed || generation != s.generation {
		return fallbackPrimary, false, false
	}
	if s.preferred == fallbackPrimary {
		return fallbackPrimary, false, true
	}
	now := s.now()
	if now.Before(s.primaryUntil) {
		return fallbackSecondary, false, true
	}
	if s.probing {
		return fallbackSecondary, false, true
	}
	s.probing = true
	s.probingEarly = false
	s.probes++
	return fallbackPrimary, true, true
}

// chooseRecoveryProbeAfterSecondaryFailure claims the bounded primary recovery
// probe after a dial sent to the preferred secondary failed with a
// transport-class error. The secondary report itself stays inert: only the
// primary probe's report below can move the preference. The probe uses the
// same single-flight latch as the scheduled probe and is spent at most once per
// cooldown window, so a still-dead primary is not retried by every later
// secondary failure.
func (s *fallbackSelector) chooseRecoveryProbeAfterSecondaryFailure(generation uint64) bool {
	s.access.Lock()
	defer s.access.Unlock()
	if s.closed || generation != s.generation || s.preferred != fallbackSecondary || s.probing || s.earlyProbeSpent || s.bothDefinite {
		return false
	}
	s.probing = true
	s.probingEarly = true
	s.earlyProbeSpent = true
	s.probes++
	return true
}

// report publishes the outcome of one attempt. A target reply or a successful
// handshake proves the transport itself is healthy; only a transport-class
// failure starts or extends the primary cooldown.
func (s *fallbackSelector) report(generation uint64, choice fallbackPreference, probe bool, class dialFailureClass) {
	s.access.Lock()
	defer s.access.Unlock()
	if s.closed || generation != s.generation {
		return
	}
	if choice == fallbackSecondary {
		if class == dialSuccess {
			s.secondaryWins++
		}
		return
	}
	wasEarlyProbe := probe && s.probingEarly
	switch class {
	case dialSuccess, dialTargetFailure:
		s.preferred = fallbackPrimary
		s.primaryUntil = time.Time{}
		s.cooldown = s.baseCooldown
		s.probing = false
	case dialTransportFailure, dialSocketFailure, dialSocketTimeout, dialAttemptTimeout:
		if probe {
			s.cooldown *= 2
			if s.cooldown > fallbackCooldownMax {
				s.cooldown = fallbackCooldownMax
			}
		} else {
			s.cooldown = s.baseCooldown
		}
		s.preferred = fallbackSecondary
		s.primaryUntil = s.now().Add(s.cooldown)
		s.probing = false
		s.primaryFailure++
	case dialCallerCancel, dialCallerDeadline, dialLocalFailure:
		if probe {
			s.probing = false
		}
	case dialEndpointFailure:
		// The primary endpoint could not even be named/resolved. Prefer the
		// other transport (its server may differ) and start a cooldown, but do
		// not count a probe as a transport verdict beyond the normal schedule.
		if probe {
			s.cooldown *= 2
			if s.cooldown > fallbackCooldownMax {
				s.cooldown = fallbackCooldownMax
			}
		} else {
			s.cooldown = s.baseCooldown
		}
		s.preferred = fallbackSecondary
		s.primaryUntil = s.now().Add(s.cooldown)
		s.probing = false
		s.primaryFailure++
	case dialAmbiguousFailure:
		if probe {
			// A silent probe (credentials, server close or a dead underlay)
			// must not turn the next request into another immediate probe.
			s.cooldown *= 2
			if s.cooldown > fallbackCooldownMax {
				s.cooldown = fallbackCooldownMax
			}
			s.primaryUntil = s.now().Add(s.cooldown)
			s.probing = false
		}
	}
	s.probingEarly = false
	s.bothDefinite = false
	if !wasEarlyProbe || class == dialSuccess || class == dialTargetFailure {
		s.earlyProbeSpent = false
	}
}

// reportBothFailed handles the case where the primary was classified as a
// transport-class failure but the secondary also failed before producing any
// SOCKS reply.
//
// Two proven setup failures are a stable fact: neither endpoint can be used
// right now (the kernel refused/unreachable it, or its name does not resolve).
// Resetting to the primary there would make EVERY request re-dial a refused
// endpoint and then the secondary - twice the connection churn for the whole
// outage, with no additional information. So when both sides are definite, the
// secondary preference stands and the existing cooldown is what schedules the
// single recovery probe.
//
// Two silent handshakes are NOT that fact: they are exactly what a wrong
// password looks like through the official API (the server drops both
// transports), and staying on the secondary would strand a misconfigured
// account on the backup path. The same holds for two attempt-budget timeouts:
// our own cap says nothing about the far side. The conservative result there
// remains "try the primary again on the next business request".
//
// Mixed evidence (primary proven down, secondary silent) also resets: the
// primary is cheap to re-test, so re-testing it is how a recovered primary is
// noticed without waiting out a cooldown that only the primary's own failure
// earned.
func (s *fallbackSelector) reportBothFailed(generation uint64, primaryClass, secondaryClass dialFailureClass) {
	s.access.Lock()
	defer s.access.Unlock()
	if s.closed || generation != s.generation {
		return
	}
	if isDefiniteSetupClass(primaryClass) && isDefiniteSetupClass(secondaryClass) {
		s.bothDefinite = true
		return
	}
	if !isSilentHandshakeClass(primaryClass) && !isDefiniteSetupClass(primaryClass) {
		return
	}
	s.preferred = fallbackPrimary
	s.primaryUntil = time.Time{}
	s.cooldown = s.baseCooldown
	s.probing = false
	s.bothDefinite = false
}

func isSilentHandshakeClass(class dialFailureClass) bool {
	return class == dialTransportFailure || class == dialAmbiguousFailure || class == dialAttemptTimeout
}

func (s *fallbackSelector) reset(generation uint64) {
	s.access.Lock()
	s.generation = generation
	s.preferred = fallbackPrimary
	s.primaryUntil = time.Time{}
	s.cooldown = s.baseCooldown
	s.probing = false
	s.probingEarly = false
	s.earlyProbeSpent = false
	s.bothDefinite = false
	s.closed = false
	s.access.Unlock()
}

func (s *fallbackSelector) close() {
	s.access.Lock()
	s.closed = true
	s.probing = false
	s.probingEarly = false
	s.access.Unlock()
}

func (s *fallbackSelector) snapshot() fallbackSnapshot {
	s.access.Lock()
	defer s.access.Unlock()
	return fallbackSnapshot{
		Generation:     s.generation,
		Preferred:      s.preferred,
		PrimaryUntil:   s.primaryUntil,
		Probing:        s.probing,
		Probes:         s.probes,
		PrimaryFailure: s.primaryFailure,
		SecondaryWins:  s.secondaryWins,
	}
}

// transportRuntime is one official Mieru client generation bound to exactly
// one underlay transport. Primary and secondary never share a client, a
// configuration, a serverDialer or a PacketConn registry.
type transportRuntime struct {
	label        string
	transport    mieruTransport
	client       mieruclient.Client
	config       *mieruclient.ClientConfig
	packetDialer *serverDialer

	startOnce sync.Once
	startErr  error
	started   bool

	stopOnce sync.Once
	stopErr  error
}

func newTransportRuntime(spec *transportSpec) (*transportRuntime, error) {
	transport, err := parseTransport(spec.options.Transport)
	if err != nil {
		return nil, err
	}
	serverDialer, err := newServerDialer(spec.dialer, spec.options.Server, spec.guard)
	if err != nil {
		return nil, err
	}
	config, err := buildClientConfig(spec.options, serverDialer, serverDialer, spec.resolver)
	if err != nil {
		return nil, err
	}
	// The box's unread-payload budget, when it can be honoured by this profile. A budget that this
	// profile cannot take is not written at all; the outbound's log line says which case it was.
	applyReceiveBudget(config, spec.budget)
	client := mieruclient.NewClient()
	if err = client.Store(config); err != nil {
		return nil, fmt.Errorf("mieru: store %s client config: %w", spec.label, err)
	}
	return &transportRuntime{
		label:        spec.label,
		transport:    transport,
		client:       client,
		config:       config,
		packetDialer: serverDialer,
	}, nil
}

func (t *transportRuntime) start() error {
	t.startOnce.Do(func() {
		t.startErr = t.client.Start()
		t.started = t.startErr == nil
	})
	return t.startErr
}

// stop is idempotent. The SDK Client cannot be restarted after Stop, so every
// runtime is used for exactly one generation.
func (t *transportRuntime) stop() error {
	t.stopOnce.Do(func() {
		if t.started {
			t.stopErr = t.client.Stop()
		}
		if t.packetDialer != nil {
			t.packetDialer.shutdownPacketConns()
		}
		t.started = false
	})
	return t.stopErr
}

// dial performs one SDK dial. The SDK closes a session whose handshake failed
// and returns no connection with the error; the defensive close below is kept
// because a non-nil connection with a handshake error was the old contract and
// a dropped session is a leak either way.
func (t *transportRuntime) dial(ctx context.Context, caller context.Context, destination mierumodel.NetAddrSpec) (net.Conn, dialFailureClass, error) {
	// A caller that has already given up must not cost an SDK handshake: the
	// public DialContext checks the context while building an underlay and the
	// fork SDK now bounds the SOCKS5 request write and response read by the
	// same context, but an attempt budget can still be zero-length.
	if ctx != nil && ctx.Err() != nil {
		return nil, callerFailureClass(ctx.Err()), ctx.Err()
	}
	// The SDK flattens the underlay error to a string before returning it; the
	// ledger keeps the typed proof for the classifier. See dial_observation.go.
	observedContext, observation := withDialObservation(ctx)
	conn, err := t.client.DialContext(observedContext, destination)
	if err != nil {
		if conn != nil {
			_ = conn.Close()
		}
		// The CALLER's context decides the class, never this attempt's budget context.
		//
		// `ctx` here is the attempt context, bounded by h.attemptTimeout so the backup has time of
		// its own. Classifying against it made the adapter's own budget look like the caller giving up:
		// once that budget passed, a read timeout was attributed to the caller, the fallback was
		// suppressed, and TestFallbackAttemptBudgetLeavesTimeForTheBackup dropped to 6/10 (10/10 on the
		// baseline, same machine, same batch) while its message says exactly what went wrong - "a
		// silent TCP primary must not eat the caller's whole budget".
		class := classifyDialError(caller, err, t.transport, observation)
		// The SDK's SOCKS5 handshake is context-aware now, but the caller's
		// reason must stay recognisable even if the I/O error won the race:
		// both are true and both belong in the chain.
		//
		// E.Cause1, not E.Cause: causeError.Unwrap returns only the original
		// error, so E.Cause would drop the DeadlineExceeded this whole branch
		// exists to preserve. The window below is the one where ctx.Err() is
		// still nil because the std library arms it from a timer goroutine.
		if caller != nil && isCallerClass(class) {
			if callerErr := caller.Err(); callerErr != nil {
				return nil, class, E.Cause1(err, callerErr)
			}
			if callerDeadlineExpired(caller) {
				return nil, class, E.Cause1(err, context.DeadlineExceeded)
			}
		}
		return nil, class, err
	}
	return conn, dialSuccess, nil
}

// transportSpec owns the immutable inputs needed to create a fresh runtime on
// every Start/InterfaceUpdated. The raw dialer and resolver are stateless with
// respect to Mieru sessions; the per-generation serverDialer and client are
// created by newTransportRuntime.
type transportSpec struct {
	label    string
	options  option.MieruOutboundOptions
	dialer   N.Dialer
	resolver *resolverBridge
	// guard is the process admission policy for the underlay's real socket creation. Nil on a
	// build without a budget.
	guard *resourceguard.Guard
	// budget is the box's unread-payload budget. The zero policy disables the mechanism, which is
	// what every platform without a Network Extension budget gets.
	budget receivebudget.Policy
}
