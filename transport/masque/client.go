package masque

import (
	"context"
	"errors"
	"net/netip"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/uploadbudget"
	C "github.com/sagernet/sing-box/constant"
	transportHTTP "github.com/sagernet/sing-box/transport/http"
	"github.com/sagernet/sing-tun"
	"github.com/sagernet/sing/common/buf"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"
)

const (
	reconnectBackoffInitial = time.Second
	reconnectBackoffMax     = time.Minute
)

// masqueSetupTimeout bounds the post-CONNECT setup phase: the session must receive a usable
// address configuration and apply it through the handler before this deadline. It is a variable
// so deterministic tests can shrink the window.
var masqueSetupTimeout = C.TCPTimeout

// errMASQUESetupTimeout is the session owner's setup verdict. It wraps
// context.DeadlineExceeded for classification, while retaining its own identity so a caller's
// WaitReady deadline cannot be mistaken for an owner-driven generation abort.
var errMASQUESetupTimeout = E.Cause(context.DeadlineExceeded,
	"masque: setup timed out before a valid address assignment")

type Configuration struct {
	Address          []netip.Prefix
	Routes           []AddressRange
	RoutesAdvertised bool
	// DNS is the DNS configuration the server last assigned, or nil when none has
	// been received or the last one was empty.
	//
	// draft-ietf-masque-connect-ip-dns-06 §3.4: "If multiple DNS_ASSIGN capsules are
	// sent in one direction, each DNS_ASSIGN capsule supersedes prior ones." So this
	// is REPLACED on every capsule and never appended to. The value is owned by the
	// published snapshot, exactly like Address and Routes.
	DNS *DNSAssignment
	// PREF64 holds the NAT64 prefixes the server last advertised, or nil when the last
	// capsule was empty.
	//
	// §4.2: "The newly received PREF64 capsule overrides any previously received
	// PREF64 capsules", and "An empty PREF64 capsule invalidates any previously
	// received NAT64 Prefixes." Both are replacements, including the empty case, which
	// is why an empty capsule clears rather than being ignored.
	PREF64 []netip.Prefix
}

type ClientHandler interface {
	UpdateConfiguration(configuration Configuration) error
	WriteInboundBuffers(packetBuffers []*buf.Buffer) error
	FrontHeadroom() int
}

// ClientHandlerWithTunnelTransport is an OPTIONAL extra capability of a ClientHandler.
//
// # Why the session reports this rather than the handler guessing
//
// "This HTTP client can speak HTTP/3", "this HTTP client currently holds a live HTTP/3
// connection", and "THIS tunnel session was established over HTTP/3" are three different facts.
// A handler that inferred the third from either of the first two would be wrong whenever the
// tunnel path fell back: the fallback leaves an H3 connection object in place from an earlier
// success while the session itself runs over HTTP/2.
//
// That distinction has a concrete consequence for MASQUE DNS, so the session -- which is the
// only component that knows which branch actually succeeded -- reports it. A handler that does
// not implement this interface is unaffected; it simply never learns the transport.
type ClientHandlerWithTunnelTransport interface {
	// UpdateTunnelTransport reports the protocol the current session was established over.
	// It is called once per established session, and with TunnelTransportUnknown when the
	// session ends, so a stale value cannot outlive the session it described.
	UpdateTunnelTransport(ctx context.Context, transport transportHTTP.TunnelTransport)
}

type ClientOptions struct {
	Context              context.Context
	Logger               logger.ContextLogger
	HTTPClient           *transportHTTP.Client
	Protocol             string
	Path                 string
	HTTP2ConnectMode     string
	OmitCapsuleContextID bool
	Address              []netip.Prefix
	AdvertiseRoutes      []netip.Prefix
	Handler              ClientHandler
	// UploadBudget is the Box-scoped DATAGRAM upload budget, or nil for a Box that has none.
	//
	// It bounds the aggregate payload that has been dequeued from the TUN device and is waiting
	// behind the QUIC DATAGRAM queue across every session of every MASQUE endpoint that shares the
	// context. nil is the meaningful default: an embedder (or a server side) that installs no
	// policy keeps exactly the previous behaviour, where each stream's send was bounded only by the
	// device queue it had already left.
	UploadBudget *uploadbudget.Budget
}

type Client struct {
	ctx                  context.Context
	cancel               context.CancelFunc
	logger               logger.ContextLogger
	httpClient           *transportHTTP.Client
	request              *transportHTTP.ClientTunnelRequest
	omitCapsuleContextID bool
	staticAddresses      []netip.Prefix
	advertiseRoutes      []AddressRange
	handler              ClientHandler
	// uploadBudget is the Box-scoped DATAGRAM upload budget (nil when none is installed). It is
	// carried in ctx as well; the field exists so the wiring is inspectable and so a future
	// caller that builds a session from another context can still be given the same ledger.
	uploadBudget *uploadbudget.Budget
	access       sync.Mutex
	current      *clientSession
	suspended    bool
	// resumePending records a suspended -> resumed transition the loop has not consumed yet.
	// A demand can resume the client after Suspend/TrySuspendOnDemandIdle cancelled the generation
	// but before the loop reaches its interrupted check (GOMAXPROCS=1 makes that deterministic).
	// Without this flag the loop records the cancelled generation's error and sleeps the reconnect
	// backoff although it was the demand that woke the client: its stateUpdated notice is replaced
	// by the loop's next notifyStateLocked and becomes invisible. Cleared when the loop starts an
	// attempt, or when a newly published generation already consumes the wake.
	resumePending bool
	restarting    bool
	// resetAccess serialises RestartSession's network-change bracket (see client_reset.go).
	// resetDone is guarded by access: non-nil while a reset is in flight. openingCancel is the
	// cancel func of the attempt connect() is opening, guarded by access as well.
	resetAccess   sync.Mutex
	resetDone     chan struct{}
	openingCancel context.CancelFunc
	// lastDemand is updated under access when Resume is called for a new business demand
	// (DialContext/ListenPacket/WritePacketBuffers). It covers the interval from demand to the
	// first packet, while lastActivity lives per session and cannot name the not-yet-built one.
	lastDemand atomic.Int64
	// demandInFlight counts whole DialContext/ListenPacket/send operations that began after this
	// client was on-demand. Suspend must wait for them to finish or fail, not merely for the
	// timestamp window; a slow dial may outlive OnDemandIdleAfter.
	demandInFlight int
	lastError      error
	// generationFailed records that the current bring-up generation has already
	// had a failed attempt. lastError is cleared at every retry start and by
	// WaitReady, so it cannot answer "has this generation ever failed?"; this
	// sticky fact survives those clears and is reset only when a new carrier
	// session is actually created.
	generationFailed bool
	stateUpdated     chan struct{}
	loopDone         chan struct{}
	// activeLoops counts running event loops. It exists so the single-loop invariant is assertable
	// rather than merely intended: Suspend, Resume and RestartSession must all influence the one
	// loop, and a second Start (or a restart path that spawned a worker) must be visible as a
	// count above one instead of as a silent duplicate reconnect engine.
	activeLoops atomic.Int64
	// closeOnce and closeErr make Close idempotent: the endpoint and the scope share one release.
	closeOnce sync.Once
	closeErr  error
	// sessionsCreated and sessionsTerminated are the object-identity lifetime counters for the
	// residency ledger (audit Q15): one object is one published tunnel session.
	sessionsCreated    atomic.Uint64
	sessionsTerminated atomic.Uint64
	// Q36 segment counters: what the device handed to the tunnel, what the tunnel returned, and
	// the two local drops (no session, session not ready). Queue drops are the device's
	// OutboundQueue and are counted by its owner, not here.
	datagramsFromDevice       atomic.Uint64
	datagramsToDevice         atomic.Uint64
	datagramsDroppedNoSession atomic.Uint64
	datagramsDroppedNotReady  atomic.Uint64
}

// clientSession is one established MASQUE tunnel.
//
// # Why there are two views of the same state
//
// configuration and ready are written RARELY - only when an ADDRESS_ASSIGN or
// ROUTE_ADVERTISEMENT capsule arrives - and read on EVERY packet, from both the
// transmit path (WritePacketBuffers) and the receive path (handlePacket). That is
// the textbook "read very often, write rarely" shape.
//
// access still guards the WRITE side and the invariants that span several fields
// (it is what makes "compare, then update, then publish" atomic with respect to
// other writers). state is the READ side: an immutable snapshot published with a
// single atomic store, so the hot path never takes a lock.
//
// Measured on darwin/arm64 M1 before making this change (benchstat, n=6):
//
//	TestSessionConfigRead   mutex read   86-101 ns/op
//	TestSessionConfigRead   snapshot read 2.6-8.9 ns/op
//
// The mutex figure is the same whether or not a writer is running (~108 ns/op
// contended), so this is fast-path cost rather than futex contention - which is
// why the change is worth making even though a single tunnel has little lock
// contention.
//
// # The immutability rule
//
// A published snapshot is NEVER mutated in place, and neither are the slices it
// points at. Every update builds a NEW snapshot and swaps it in. That is what
// makes the lock-free read safe: a reader that loaded the pointer holds a fully
// formed value for as long as it keeps the reference, regardless of how many
// writers publish afterwards.
//
// The specific hazard this avoids is aliasing a backing array that a later write
// extends: `snapshot.Address = append(snapshot.Address, ...)` could write into an
// array a concurrent reader is still reading. The writers below therefore always
// assign freshly built slices, never append into a published one.
type clientSession struct {
	*session
	client *Client
	// access guards writes to configuration/ready and the compare-then-publish
	// sequences below. It is NOT taken on the packet read path.
	access        sync.Mutex
	configuration Configuration
	ready         bool
	// tunnelTransport is the protocol THIS session was established over, recorded where it
	// was decided. It is per-session state rather than client state, so a replaced session
	// cannot inherit the previous one's transport.
	tunnelTransport transportHTTP.TunnelTransport
	// state is the lock-free read view. It is written only under access and
	// always with a complete, immutable snapshot.
	state atomic.Pointer[sessionState]
	// lastActivity is the last time a packet moved in either direction on this session. It is
	// the Active/Idle distinction in the residency ledger; it is not a billing or QoS counter.
	lastActivity atomic.Int64
	// readySince is the wall-clock instant this generation first became ready. A tunnel that a
	// speculatively started client established before any business demand has zero activity and
	// zero lastDemand; this generation-local instant is its idle-window anchor.
	readySince atomic.Int64
	// retiring is set under Client.access when a safe suspend wins this captured generation. Ready,
	// WaitReady and both data admissions treat it as unusable; the session still owns its cleanup.
	retiring bool
	// inFlight counts admitted packet operations on this session. Client.access protects it, and
	// TrySuspendOnDemandIdle refuses to retire the session while an admitted packet is in progress.
	inFlight int
	// setupTimer, guarded by access, bounds the current not-ready phase of this generation. A
	// generation that starts ready (static addresses) never arms it; a later configuration
	// withdrawal arms it again so losing the only usable address also has a bounded recovery.
	setupTimer *time.Timer
	// setupDeadlineToken identifies the one armed deadline that may expire this generation. A
	// callback whose Stop already queued it can arrive after a later Ready/withdraw re-arm; it must
	// not clear that new timer or cancel the generation early.
	setupDeadlineToken uint64
}

// sessionState is the immutable snapshot the packet hot path reads.
//
// Every field is read-only after publication. The slices are owned by the
// snapshot: no other goroutine may append to them, and a writer that needs a
// different set builds a new slice.
type sessionState struct {
	configuration Configuration
	ready         bool
	// routes is the precompiled form of configuration.Routes, built when the snapshot is
	// PUBLISHED and read without a lock on the packet path. Compiling here rather than per packet
	// is what turns a linear scan into a binary search for free: a capsule arrives rarely, a
	// packet arrives constantly.
	//
	// It is derived state, so it must be built from the SAME routes value the snapshot carries.
	// publishStateLocked is the only place that pairs them.
	routes routeMatcher
}

// publishStateLocked rebuilds and publishes the snapshot. The caller MUST hold
// s.access, which is what serialises snapshot construction against other writers.
//
// configuration is copied by value and its slices are carried over as-is rather
// than cloned, because Configuration values are only ever ASSIGNED wholesale by
// the capsule handlers - they never append into the slices a previous snapshot
// published. That is the invariant that makes the shallow copy sufficient, and it
// is asserted by TestSessionSnapshotDoesNotAliasPublishedSlices.
func (s *clientSession) publishStateLocked() {
	configuration := s.configuration
	s.state.Store(&sessionState{
		configuration: configuration,
		ready:         s.ready,
		// Derived from the same value the snapshot carries, so the two cannot disagree.
		routes: compileRouteMatcher(configuration.Routes),
	})
}

// loadState returns the current snapshot. It is safe to call from any goroutine
// and never blocks.
//
// A nil result means no snapshot has been published yet, which cannot happen for
// a session built by newClientSession - it publishes before the session is visible
// to any reader. The nil check is kept anyway so a future construction path that
// forgets to publish returns zero values rather than panicking on the packet path.
func (s *clientSession) loadState() sessionState {
	current := s.state.Load()
	if current == nil {
		return sessionState{}
	}
	return *current
}

// inactiveCauseLocked reports why this generation can no longer publish configuration. The caller
// must hold s.access; the session context is cancelled by the owner (setup timeout, suspend,
// restart, close) and by the terminal session error. An unpublished test session has no session
// context and is treated as active, matching the pre-existing direct state tests.
func (s *clientSession) inactiveCauseLocked() error {
	if s.session == nil || s.ctx == nil || s.ctx.Err() == nil {
		return nil
	}
	if cause := context.Cause(s.ctx); cause != nil {
		return cause
	}
	return s.ctx.Err()
}

func NewClient(options ClientOptions) (*Client, error) {
	template, err := ParseTemplate(options.Path)
	if err != nil {
		return nil, err
	}
	if options.Protocol == "" {
		options.Protocol = upgradeToken
	}
	request, err := transportHTTP.NewClientTunnelRequest(options.Protocol, template.Expand(), options.HTTP2ConnectMode)
	if err != nil {
		return nil, err
	}
	advertiseRoutes, err := RangesFromPrefixes(options.AdvertiseRoutes, 0)
	if err != nil {
		return nil, E.Cause(err, "build advertised routes")
	}
	// The budget is installed in the client's OWN context, which is the context every session is
	// created from. That is what makes "one budget for every session of this client" structural
	// rather than a field each new session has to remember to copy.
	ctx, cancel := context.WithCancel(uploadbudget.WithContext(options.Context, options.UploadBudget))
	return &Client{
		ctx:                  ctx,
		cancel:               cancel,
		logger:               options.Logger,
		httpClient:           options.HTTPClient,
		request:              request,
		omitCapsuleContextID: options.OmitCapsuleContextID,
		staticAddresses:      options.Address,
		advertiseRoutes:      advertiseRoutes,
		handler:              options.Handler,
		uploadBudget:         options.UploadBudget,
		stateUpdated:         make(chan struct{}),
	}, nil
}

// UploadBudget returns the Box-scoped DATAGRAM upload budget this client's sessions charge, or nil
// when none was installed.
//
// It is a read-only query: it reports the LEDGER, not any state of this client's own. It exists
// because the wiring ("the endpoint read the budget from its construction context") is otherwise
// unobservable from outside the package, and a diagnostic wants to name the budget two endpoints
// share.
func (c *Client) UploadBudget() *uploadbudget.Budget {
	if c == nil {
		return nil
	}
	return c.uploadBudget
}

// ActiveLoops reports how many session loops are running.
//
// It is 0 or 1 by construction, and that is the point: it is exported so the single-engine
// invariant can be asserted from outside the package (runtime lifecycle tests, diagnostics) rather
// than taken on trust. A caller that observes a value above 1 has found a second reconnect engine,
// which no policy in this fork is designed to tolerate.
func (c *Client) ActiveLoops() int64 {
	if c == nil {
		return 0
	}
	return c.activeLoops.Load()
}

func (c *Client) Start() {
	c.loopDone = make(chan struct{})
	go c.loop()
}

// Close releases the tunnel and the HTTP client exactly once.
//
// Both the scope (which owns the started client) and the endpoint's own Close can reach this, and
// an endpoint that never started has nothing else to close its HTTP client: the duplicate-tag loser
// the manager builds and discards, for example. Making the close idempotent is what lets those two
// owners converge instead of guessing which one runs first.
func (c *Client) Close() error {
	c.closeOnce.Do(func() {
		c.cancel()
		if c.loopDone != nil {
			<-c.loopDone
		}
		c.closeErr = c.httpClient.Close()
	})
	return c.closeErr
}

// notifyTunnelTransport reports the session transport to a handler that asked for it.
//
// The optional interface keeps every existing handler working: one that does not implement it
// simply never learns the transport, which is the same as before this existed.
func (c *Client) notifyTunnelTransport(tunnelTransport transportHTTP.TunnelTransport) {
	handler, wantsTransport := c.handler.(ClientHandlerWithTunnelTransport)
	if !wantsTransport {
		return
	}
	handler.UpdateTunnelTransport(c.ctx, tunnelTransport)
}

func (c *Client) notifyStateLocked() {
	close(c.stateUpdated)
	c.stateUpdated = make(chan struct{})
}

// newSetupTimer starts one owner-side setup deadline for a published generation.
func (c *Client) newSetupTimer(current *clientSession, token uint64) *time.Timer {
	timeout := masqueSetupTimeout
	if timeout <= 0 {
		return nil
	}
	return time.AfterFunc(timeout, func() {
		c.expireSessionSetup(current, token)
	})
}

// armSetupDeadlineLocked starts the setup deadline unless a timer is already pending. The caller
// holds s.access. The timer itself only signals: connect() still owns current, its stream close
// and the retirement of the run loop.
func (s *clientSession) armSetupDeadlineLocked() {
	if s.client == nil || s.setupTimer != nil || s.session == nil || s.ctx == nil || s.ctx.Err() != nil {
		return
	}
	s.setupDeadlineToken++
	s.setupTimer = s.client.newSetupTimer(s, s.setupDeadlineToken)
}

// expireSessionSetup is the deadline callback. It revalidates the exact captured generation under
// both access locks: a later current must not be cancelled by an old generation's timer, and a
// ready generation (or one already cancelled by suspend/restart/close) is left alone. On a real
// expiry the captured session is cancelled with a distinct owner timeout cause, which closes the
// stream, clears c.current in connect(), and lets the single loop enter its controlled retry.
func (c *Client) expireSessionSetup(current *clientSession, token uint64) {
	c.access.Lock()
	if c.current != current || c.suspended || c.restarting || (c.ctx != nil && c.ctx.Err() != nil) {
		c.access.Unlock()
		return
	}
	current.access.Lock()
	if current.setupDeadlineToken != token {
		// The callback belongs to a deadline that was stopped and replaced on this same session
		// (Ready followed by a withdrawal re-arm). It must leave the live timer and generation alone.
		current.access.Unlock()
		c.access.Unlock()
		return
	}
	current.setupTimer = nil
	if current.ready || current.session == nil || current.ctx == nil || current.ctx.Err() != nil {
		current.access.Unlock()
		c.access.Unlock()
		return
	}
	current.ready = false
	current.readySince.Store(0)
	current.publishStateLocked()
	current.cancel(errMASQUESetupTimeout)
	current.access.Unlock()
	c.notifyStateLocked()
	c.access.Unlock()
}

func (c *Client) loop() {
	c.activeLoops.Add(1)
	defer c.activeLoops.Add(-1)
	defer close(c.loopDone)
	backoff := reconnectBackoffInitial
	for {
		if !c.lockAfterReset() {
			return
		}
		suspended := c.suspended
		stateUpdated := c.stateUpdated
		c.restarting = false
		if !suspended {
			c.lastError = nil
			// This attempt consumes any resume that woke the loop; a resume arriving after this
			// point sets the flag again and is seen by the interrupted check below.
			c.resumePending = false
		}
		c.access.Unlock()
		if suspended {
			select {
			case <-stateUpdated:
				continue
			case <-c.ctx.Done():
				return
			}
		}
		established, err := c.connect()
		if c.ctx.Err() != nil {
			return
		}
		c.access.Lock()
		interrupted := c.suspended || c.restarting || c.resumePending
		if !interrupted {
			c.lastError = err
			if err != nil {
				c.generationFailed = true
			}
		}
		c.notifyStateLocked()
		stateUpdated = c.stateUpdated
		c.access.Unlock()
		if interrupted {
			backoff = reconnectBackoffInitial
			continue
		}
		if err != nil {
			c.logger.Error(E.Cause(err, "connection closed"))
		}
		if established {
			backoff = reconnectBackoffInitial
		}
		timer := time.NewTimer(backoff)
		select {
		case <-timer.C:
		case <-stateUpdated:
			timer.Stop()
		case <-c.ctx.Done():
			timer.Stop()
			return
		}
		backoff = min(backoff*2, reconnectBackoffMax)
	}
}

func (c *Client) connect() (bool, error) {
	dialCtx, cancelDial := context.WithTimeout(c.ctx, C.TCPTimeout)
	// Register this opening with the owner before it can touch the network. A network change ends
	// it before the reset, so the open whose connections the reset closes cannot publish a
	// success or report a failure for the generation that comes after it.
	c.access.Lock()
	c.openingCancel = cancelDial
	if c.restarting {
		cancelDial()
	}
	c.access.Unlock()
	stream, tunnelTransport, err := c.httpClient.OpenTunnelWithInfoRequest(dialCtx, c.request)
	cancelDial()
	c.access.Lock()
	c.openingCancel = nil
	c.access.Unlock()
	if err != nil {
		return false, err
	}
	current := &clientSession{client: c}
	// Publish the initial (not-ready) snapshot BEFORE the session can be observed
	// through c.current. The hot path reads the snapshot without a lock, so a
	// session that reached a reader without one would take the nil branch of
	// loadState on every packet until the first capsule arrived. Doing it here
	// rather than in a constructor keeps the ordering explicit: publish, then
	// become visible.
	current.publishStateLocked()
	c.access.Lock()
	if c.suspended || c.restarting {
		suspended := c.suspended
		c.access.Unlock()
		stream.Close()
		if suspended {
			c.httpClient.ResetConnections()
		}
		return false, nil
	}
	current.session = newSession(c.ctx, stream, current, c.handler.FrontHeadroom)
	current.session.omitCapsuleContextID = c.omitCapsuleContextID
	current.tunnelTransport = tunnelTransport
	current.armCancelClose()
	current.access.Lock()
	current.armSetupDeadlineLocked()
	setupTimer := current.setupTimer
	current.access.Unlock()
	c.current = current
	// A successfully created carrier session is a new bring-up generation: a
	// failure of an earlier attempt/retry must not keep this one untyped.
	c.startCarrierGenerationLocked()
	c.sessionsCreated.Add(1)
	// The new generation is the answer to any resume that arrived while this opening was in
	// flight, so the wake belongs to it rather than to a later failure of this session.
	c.resumePending = false
	c.access.Unlock()
	if setupTimer != nil {
		defer setupTimer.Stop()
	}
	// Report the transport the session was actually established over, now that it is the
	// current one. The handler may use it to decide whether a same-connection transport is
	// available; it must never have to infer that from which connection objects exist.
	c.notifyTunnelTransport(tunnelTransport)
	if len(c.staticAddresses) == 0 {
		err = current.writeCapsule(newAddressCapsule(capsuleTypeAddressRequest, []AssignedAddress{
			{RequestID: 1, Prefix: netip.PrefixFrom(netip.IPv4Unspecified(), 32)},
			{RequestID: 2, Prefix: netip.PrefixFrom(netip.IPv6Unspecified(), 128)},
		}))
	}
	if err == nil && len(c.advertiseRoutes) > 0 {
		err = current.writeCapsule(newRouteCapsule(c.advertiseRoutes))
	}
	if err == nil && len(c.staticAddresses) > 0 {
		err = current.setAddresses(c.staticAddresses)
	}
	if err != nil {
		current.cancel(err)
	}
	err = current.run()
	current.access.Lock()
	if current.setupTimer != nil {
		current.setupTimer.Stop()
		current.setupTimer = nil
		current.setupDeadlineToken++
	}
	current.access.Unlock()
	if err != nil && tunnelTransport == transportHTTP.TunnelTransportHTTP3 {
		var mtuFailure *datagramMTUFailure
		if errors.As(err, &mtuFailure) {
			// The H3 handshake and CONNECT succeeded, so the H3 failure verdict was cleared at
			// setup. A DATAGRAM ceiling below the CONNECT-IP minimum link MTU is a data-plane
			// geometry failure of that same carrier: report it against this exact stream so the
			// next setup can take the existing HTTP/2 fallback instead of reopening the same
			// geometry-incapable H3 path on every reconnect.
			if reporter, isReporter := current.session.stream.(interface{ ReportDatagramGeometryFailure() }); isReporter {
				reporter.ReportDatagramGeometryFailure()
			}
		}
	}
	c.access.Lock()
	// Record a real failed attempt before clearing current and notifying the
	// retirement handler. The handler and any concurrent RefusalError observe
	// this failure through c.access; leaving it to loop() would open a window
	// where a finished failed carrier looks like fresh bring-up. Owner-driven
	// cancellation (Suspend/RestartSession/Resume/Close) is not a node failure.
	if err != nil && c.ctx.Err() == nil && !c.suspended && !c.restarting && !c.resumePending {
		c.lastError = err
		c.generationFailed = true
	}
	c.current = nil
	c.access.Unlock()
	c.sessionsTerminated.Add(1)
	// The session is over, so the transport fact it carried is no longer true. Reporting
	// Unknown rather than leaving the last value in place is what stops a handler from
	// treating a finished H3 session as a live one.
	c.notifyTunnelTransport(transportHTTP.TunnelTransportUnknown)
	// The session is finished: clear ready so a reader that still holds the
	// pointer observes the tunnel as not-ready rather than as the state it had
	// while it was up.
	current.access.Lock()
	established := current.ready
	current.ready = false
	current.readySince.Store(0)
	current.publishStateLocked()
	current.access.Unlock()
	return established, err
}

func (c *Client) activeSession() *clientSession {
	c.access.Lock()
	defer c.access.Unlock()
	return c.carrierSessionLocked()
}

// carrierSessionLocked is the one admission view of "the current session can still carry a newly
// admitted operation". The caller holds c.access. Cancelling a generation is synchronous (the
// session's CancelCauseFunc runs before Suspend/RestartSession returns), but clearing c.current and
// republishing the session snapshot as not-ready happen asynchronously when its run() unwinds.
// Checking only state.ready therefore lets WaitReady/Ready/business writes keep using a generation
// that the owner already revoked. The revocation flags and the session context are part of the
// same decision as retiring, and are read under the same Client.access that publishes them.
func (c *Client) carrierSessionLocked() *clientSession {
	if c.suspended || c.restarting || (c.ctx != nil && c.ctx.Err() != nil) {
		return nil
	}
	current := c.current
	if current == nil || current.retiring {
		return nil
	}
	if current.session != nil && current.ctx != nil && current.ctx.Err() != nil {
		return nil
	}
	return current
}

// sessionStillAdmissible reports whether a session that was admitted earlier is still the carrier
// that may deliver a new side effect to the shared handler. A packet batch can span a cancellation:
// its network write returns after the owner has already revoked the generation, and only then does
// the reply path hand an ICMP error back through the endpoint. That reply belongs to the old
// configuration and must not enter whatever device/new generation exists by the time it is ready.
func (c *Client) sessionStillAdmissible(s *clientSession) bool {
	c.access.Lock()
	defer c.access.Unlock()
	return s != nil && c.carrierSessionLocked() == s
}

// admitInboundPacket takes the shared packet admission for one received datagram. A rejected
// (retiring, suspended or no-longer-current) generation drops the packet without changing activity
// or admission state. The caller releases the in-flight count after handing the packet onward.
func (c *Client) admitInboundPacket(s *clientSession) bool {
	c.access.Lock()
	defer c.access.Unlock()
	if s == nil || c.carrierSessionLocked() != s {
		return false
	}
	s.lastActivity.Store(time.Now().UnixNano())
	s.inFlight++
	return true
}

func (c *Client) endSessionAdmission(s *clientSession) {
	c.access.Lock()
	if s.inFlight > 0 {
		s.inFlight--
	}
	c.access.Unlock()
}

// markActivity records that a packet moved in either direction on this session.
func (c *clientSession) markActivity() {
	if c != nil {
		c.lastActivity.Store(time.Now().UnixNano())
	}
}

// activeWithin reports whether a packet moved on this session inside the window.
func (c *clientSession) activeWithin(window time.Duration) bool {
	if c == nil {
		return false
	}
	last := c.lastActivity.Load()
	return last != 0 && time.Since(time.Unix(0, last)) < window
}

// ResidencyLedger implements adapter.ResidencyLedgerReporter (audit Q15).
//
// The resident object is one published MASQUE tunnel session. Creating covers the connect/ready
// window, Active/Idle is the last-packet window (60 s), Draining is a session cancelled by
// RestartSession/network change while the loop has not cleared it yet, and Terminated is the
// lifetime count of sessions whose run() completed. Inner flows are created and released by the
// device stack, which is a different owner and is named in the Note, not counted here.
func (c *Client) ResidencyLedger() adapter.ResidencyLedger {
	if c == nil {
		return adapter.ResidencyLedger{}
	}
	c.access.Lock()
	current := c.current
	restarting := c.restarting
	suspended := c.suspended
	loops := c.activeLoops.Load()
	c.access.Unlock()

	ledger := adapter.ResidencyLedger{
		Unit:       adapter.ResidencyUnitSession,
		Answered:   true,
		Exact:      false,
		Terminated: c.sessionsTerminated.Load(),
		Note: "MASQUE tunnel sessions (unit=session); Active/Idle uses a 60 s last-packet window, and " +
			"the inner flows are owned by the device stack and are not counted here",
	}
	if current == nil {
		if loops > 0 && !suspended && !restarting {
			ledger.Creating = 1
		}
		return ledger
	}
	switch {
	case restarting || (current.session != nil && current.session.ctx.Err() != nil):
		ledger.Draining = 1
	case !current.loadState().ready:
		ledger.Creating = 1
	case current.activeWithin(time.Minute):
		ledger.Active = 1
	default:
		ledger.Idle = 1
	}
	return ledger
}

func (c *Client) Ready() bool {
	current := c.activeSession()
	if current == nil {
		return false
	}
	return current.loadState().ready
}

// RefusalError reports why a new ordinary dial is refused at this instant, without
// waiting, resuming, retrying or changing any state. It returns nil when the current
// carrier session is ready. A not-ready client with no recorded failed attempt is a
// bring-up refusal and returns adapter.ErrEndpointNotReady. Every other case keeps
// the historical untyped "endpoint is not ready yet" error: a recorded attempt
// error may be a terminal credential/configuration failure (its details stay
// private), and a suspended, restarting or closed client is not a bring-up
// refusal. This deliberately does not guess which recorded errors are transient.
func (c *Client) RefusalError() error {
	if c == nil || c.ctx == nil {
		return E.New("endpoint is not ready yet")
	}
	c.access.Lock()
	defer c.access.Unlock()
	if c.ctx != nil && c.ctx.Err() != nil {
		return E.New("endpoint is not ready yet")
	}
	current := c.carrierSessionLocked()
	if current != nil {
		if current.loadState().ready {
			return nil
		}
	} else if c.current != nil {
		// A carrier that is cancelled or retiring is still the current
		// generation, but it is no longer fresh bring-up. Do not return the
		// typed sentinel while its retirement is being published.
		return E.New("endpoint is not ready yet")
	}
	if !c.suspended && !c.restarting && !c.generationFailed && c.lastError == nil {
		return adapter.ErrEndpointNotReady
	}
	return E.New("endpoint is not ready yet")
}

// startCarrierGenerationLocked records that connect() has successfully opened
// and published a new carrier session. The caller holds c.access.
func (c *Client) startCarrierGenerationLocked() {
	c.generationFailed = false
}

func (c *Client) WaitReady(ctx context.Context) error {
	for {
		c.access.Lock()
		current := c.current
		lastError := c.lastError
		stateUpdated := c.stateUpdated
		// retiring and ready are read under the same access that TrySuspend uses to publish
		// retiring. Checking the field after releasing the lock races with that write. The same
		// boundary also carries the owner-level revocation (Suspend/RestartSession) and the
		// session context cancellation that those paths perform synchronously; the loop's
		// clearing of c.current happens later and cannot be the only fence.
		ready := c.carrierSessionLocked() != nil && current.loadState().ready
		if ready {
			c.access.Unlock()
			return nil
		}
		if current == nil && lastError != nil {
			// A failed attempt leaves its error here while the loop sleeps in the reconnect
			// backoff: loop() clears lastError at the START of every attempt and sets it again
			// only after connect() returned. So this value is a verdict on a generation whose
			// session is already gone, and the current generation has not produced one yet.
			//
			// Returning it would lose a race against the retry: an on-demand wake-up (Resume
			// then WaitReady) would fail for a problem that is already being retried. Clear the
			// exact value observed here - re-checked under the same lock that guards the write -
			// and keep waiting for the retry to publish its own state. Only a suspended client
			// has no retry pending, and only there is the old error still the current answer.
			retryPending := !c.suspended && !c.restarting
			if retryPending {
				c.lastError = nil
			}
			c.access.Unlock()
			if !retryPending {
				return lastError
			}
		} else {
			c.access.Unlock()
		}
		select {
		case <-stateUpdated:
		case <-ctx.Done():
			return ctx.Err()
		case <-c.ctx.Done():
			return c.ctx.Err()
		}
	}
}

func (c *Client) Suspend() {
	c.access.Lock()
	if c.suspended {
		c.access.Unlock()
		return
	}
	c.suspended = true
	if c.current != nil {
		c.current.cancel(E.New("suspended"))
	}
	c.notifyStateLocked()
	c.access.Unlock()
	c.httpClient.ResetConnections()
}

// OnDemandSuspendSnapshot captures the exact session identity a later safe suspend proposal must
// still match. It is deliberately opaque to ReferenceManager.
func (c *Client) OnDemandSuspendSnapshot() any {
	snapshot, _ := c.OnDemandSuspendState()
	return snapshot
}

// OnDemandSuspendState reports the whole endpoint state from ONE Client.access observation:
// suspended/closed is terminal (stop scheduling), connecting/not-yet-ready is retryable under the
// current pause, and only a ready non-retiring current session is an evaluable snapshot. Route no
// longer needs a cached "last success" flag: a later demand that starts a replacement generation
// is seen as connecting even if the previous one was suspended in this same pause.
func (c *Client) OnDemandSuspendState() (any, adapter.OnDemandSuspendDisposition) {
	c.access.Lock()
	defer c.access.Unlock()
	if c.ctx.Err() != nil || c.suspended {
		return nil, adapter.OnDemandSuspendInactive
	}
	current := c.carrierSessionLocked()
	if c.restarting || current == nil || !current.loadState().ready {
		return nil, adapter.OnDemandSuspendConnecting
	}
	return current, adapter.OnDemandSuspendReady
}

// TrySuspendOnDemandIdle is the endpoint-owned commit point. It captures no "current" at commit
// time: the caller's expected session identity must still be the published current one. Under the
// same access lock that admits every receive/send operation, it verifies the pause generation and
// idle window, then marks ONLY the captured session retiring before releasing it. A rejected
// proposal changes no admission state. Only that session is cancelled; the HTTP carrier pool is not
// reset. All cleanup happens after unlock through the normal session loop; a future demand goes
// through Resume and waits for the next generation.
func (c *Client) TrySuspendOnDemandIdle(snapshot any, window time.Duration, pauseStillValid func() bool) bool {
	expected, ok := snapshot.(*clientSession)
	if !ok || expected == nil || pauseStillValid == nil {
		return false
	}
	// The pause callback must run OUTSIDE c.access: the route's permit is the lock that keeps the
	// pause pair stable across this commit, and callbacks/tests may also observe packet arrivals.
	// Two observations bracket the pre-commit admission snapshot. The ReferenceManager apply loop
	// holds its pause-state permit across this entire call, so a wake cannot interleave here.
	if !pauseStillValid() || !pauseStillValid() {
		return false
	}
	c.access.Lock()
	if c.suspended || c.current != expected || expected.retiring || c.restarting || c.ctx.Err() != nil ||
		expected.inactiveCauseLocked() != nil || !expected.loadState().ready {
		// The captured pointer is not enough: configuration can be withdrawn (ready flips false),
		// a network change can set restarting, or the client context can close before the queued
		// proposal is committed. Revalidate the same state that made OnDemandSuspendState return
		// Ready, inside this access boundary, or refuse without touching retirement.
		c.access.Unlock()
		return false
	}
	now := time.Now()
	lastActivity := expected.lastActivity.Load()
	lastDemand := c.lastDemand.Load()
	recentActivity := lastActivity != 0 && now.Sub(time.Unix(0, lastActivity)) < window
	recentDemand := lastDemand != 0 && now.Sub(time.Unix(0, lastDemand)) < window
	idleAnchor := lastActivity
	if idleAnchor == 0 {
		idleAnchor = lastDemand
	}
	if idleAnchor == 0 {
		idleAnchor = expected.readySince.Load()
	}
	noElapsedIdleWindow := idleAnchor == 0 || now.Sub(time.Unix(0, idleAnchor)) < window
	if recentActivity || recentDemand || noElapsedIdleWindow || expected.inFlight != 0 || c.demandInFlight != 0 {
		c.access.Unlock()
		return false
	}
	expected.retiring = true
	c.suspended = true
	expected.cancel(E.New("suspended"))
	c.notifyStateLocked()
	c.access.Unlock()
	return true
}

// resumeLocked wakes the one loop and records the demand timestamp. The caller holds c.access.
func (c *Client) resumeLocked() {
	c.lastDemand.Store(time.Now().UnixNano())
	if !c.suspended {
		return
	}
	c.suspended = false
	c.lastError = nil
	c.resumePending = true
	c.notifyStateLocked()
}

func (c *Client) Resume() {
	c.access.Lock()
	defer c.access.Unlock()
	c.resumeLocked()
}

// BeginDemand opens one operation-scoped demand admission for a dial, listen or send. It also
// wakes a suspended client exactly like Resume. The returned function must be called when the
// operation has handed off its packets or failed: until then TrySuspend cannot retire the current
// session, even if the fixed OnDemandIdleAfter timestamp has already elapsed while a slow dial or
// packet batch is still in progress. The lease is independent of session identity, so it also
// protects a newly created generation from a stale proposal for its predecessor.
func (c *Client) BeginDemand() func() {
	c.access.Lock()
	c.resumeLocked()
	c.demandInFlight++
	c.access.Unlock()
	return sync.OnceFunc(func() {
		c.access.Lock()
		if c.demandInFlight > 0 {
			c.demandInFlight--
		}
		c.access.Unlock()
	})
}

// testHookRestartSessionBeforeReset, when set, runs after RestartSession has published restarting
// and released Client.access, and before it resets the connections of the old network.
var testHookRestartSessionBeforeReset func()

func (c *Client) RestartSession() {
	release := c.holdReconnect()
	defer release()
	c.access.Lock()
	c.restarting = true
	if c.current != nil {
		c.current.cancel(E.New("network changed"))
	}
	c.lastError = nil
	c.notifyStateLocked()
	c.access.Unlock()
	if testHookRestartSessionBeforeReset != nil {
		testHookRestartSessionBeforeReset()
	}
	c.httpClient.ResetConnections()
}

func (c *Client) WritePacketBuffers(packetBuffers []*buf.Buffer, forwarded bool) error {
	c.datagramsFromDevice.Add(uint64(len(packetBuffers)))
	// Admission is one short c.access critical section shared with TrySuspendOnDemandIdle and the
	// receive path. It reads current/ready, registers activity and counts this admitted operation;
	// the actual parsing and network write below stay outside the lock. A rejected suspend changes
	// no admission state, and a committed suspend has set retiring before this lock can be taken.
	c.access.Lock()
	current := c.carrierSessionLocked()
	if current == nil {
		c.access.Unlock()
		c.datagramsDroppedNoSession.Add(uint64(len(packetBuffers)))
		buf.ReleaseMulti(packetBuffers)
		return nil
	}
	state := current.loadState()
	if !state.ready {
		c.access.Unlock()
		c.datagramsDroppedNotReady.Add(uint64(len(packetBuffers)))
		buf.ReleaseMulti(packetBuffers)
		return nil
	}
	current.lastActivity.Store(time.Now().UnixNano())
	current.inFlight++
	c.access.Unlock()
	defer c.endSessionAdmission(current)
	configuration := state.configuration
	inet4Address, inet6Address := firstAddresses(configuration.Address)
	var replies []*buf.Buffer
	routedBuffers := packetBuffers[:0]
	for _, packetBuffer := range packetBuffers {
		_, destination, protocol, valid := packetAddresses(packetBuffer.Bytes())
		if !valid {
			packetBuffer.Release()
			continue
		}
		errorType := tun.ICMPErrorNoRoute
		// The precompiled matcher from the SAME snapshot the configuration came from, so the
		// routing decision stays lock-free and consistent with the routes it was built for.
		routed := !configuration.RoutesAdvertised || state.routes.contains(destination, protocol)
		if routed && forwarded && !decrementHopLimit(packetBuffer.Bytes()) {
			routed = false
			errorType = tun.ICMPErrorHopLimitExceeded
		}
		if !routed {
			reply, built := buildICMPError(packetBuffer.Bytes(), errorType, inet4Address, inet6Address, 0, c.handler.FrontHeadroom())
			if built {
				replies = append(replies, reply)
			}
			packetBuffer.Release()
			continue
		}
		routedBuffers = append(routedBuffers, packetBuffer)
	}
	err := current.writePackets(routedBuffers)
	if err != nil {
		current.cancel(err)
	}
	if len(replies) > 0 {
		if !c.sessionStillAdmissible(current) {
			buf.ReleaseMulti(replies)
			return nil
		}
		return c.handler.WriteInboundBuffers(replies)
	}
	return nil
}

func (s *clientSession) handleAddressAssign(addresses []AssignedAddress) error {
	if s.client != nil && len(s.client.staticAddresses) > 0 {
		return nil
	}
	var assigned []netip.Prefix
	for _, address := range addresses {
		if address.Rejected() {
			continue
		}
		localAddress := address.Prefix.Addr()
		if !address.Prefix.IsSingleIP() {
			localAddress = localAddress.Next()
		}
		assigned = append(assigned, netip.PrefixFrom(localAddress, address.Prefix.Bits()))
	}
	return s.setAddresses(assigned)
}

func (s *clientSession) setAddresses(addresses []netip.Prefix) error {
	s.access.Lock()
	if cause := s.inactiveCauseLocked(); cause != nil {
		s.access.Unlock()
		return cause
	}
	if slices.Equal(s.configuration.Address, addresses) {
		s.access.Unlock()
		return nil
	}
	s.configuration.Address = addresses
	configuration := s.configuration
	s.publishStateLocked()
	s.access.Unlock()
	return s.updateConfiguration(configuration)
}

// handleDNSAssign replaces the session's DNS configuration.
//
// Replacement is unconditional, including by an EMPTY assignment: the draft makes each
// capsule supersede the last, and a configuration carrying no usable nameserver is a
// genuine withdrawal. Treating empty as "nothing to do" would leave a resolver the
// server has stopped advertising.
//
// The locking follows handleRouteAdvertisement exactly, and the shape matters: the
// lock is held only while building and publishing the snapshot, released BEFORE
// calling out to the handler, and never held across it. Calling out under the lock
// would let a slow handler block the packet path, and using `defer Unlock` together
// with an explicit Unlock is a double-unlock.
func (s *clientSession) handleDNSAssign(configurations []DNSConfiguration) error {
	s.access.Lock()
	if cause := s.inactiveCauseLocked(); cause != nil {
		s.access.Unlock()
		return cause
	}
	if len(configurations) == 0 {
		if s.configuration.DNS == nil {
			s.access.Unlock()
			return nil
		}
		s.configuration.DNS = nil
	} else {
		// A fresh value rather than a mutation, so nothing a reader already holds can
		// observe the change: a reader takes the pointer and the value it gets stays
		// valid and unchanged for as long as it holds it.
		s.configuration.DNS = &DNSAssignment{
			Configurations: configurations,
		}
	}
	configuration := s.configuration
	s.publishStateLocked()
	s.access.Unlock()
	if len(configuration.Address) == 0 {
		// The session is not ready yet, so there is nothing to notify. The state is
		// published and will be observed when ready is set.
		return nil
	}
	return s.updateConfiguration(configuration)
}

// handlePREF64 replaces the session's NAT64 prefixes.
//
// An empty slice clears them, which §4.2 states explicitly rather than leaving to
// inference. Same locking discipline as handleDNSAssign.
func (s *clientSession) handlePREF64(prefixes []netip.Prefix) error {
	s.access.Lock()
	if cause := s.inactiveCauseLocked(); cause != nil {
		s.access.Unlock()
		return cause
	}
	if len(prefixes) == 0 {
		if s.configuration.PREF64 == nil {
			s.access.Unlock()
			return nil
		}
		s.configuration.PREF64 = nil
	} else {
		// Copied, because the parser's slice must not become state a later caller
		// could mutate through its own reference.
		s.configuration.PREF64 = append([]netip.Prefix(nil), prefixes...)
	}
	configuration := s.configuration
	s.publishStateLocked()
	s.access.Unlock()
	if len(configuration.Address) == 0 {
		return nil
	}
	return s.updateConfiguration(configuration)
}

func (s *clientSession) handleRouteAdvertisement(routes []AddressRange) error {
	s.access.Lock()
	if cause := s.inactiveCauseLocked(); cause != nil {
		s.access.Unlock()
		return cause
	}
	if s.configuration.RoutesAdvertised && slices.Equal(s.configuration.Routes, routes) {
		s.access.Unlock()
		return nil
	}
	s.configuration.Routes = routes
	s.configuration.RoutesAdvertised = true
	configuration := s.configuration
	s.publishStateLocked()
	s.access.Unlock()
	if len(configuration.Address) == 0 {
		return nil
	}
	return s.updateConfiguration(configuration)
}

// compensateRejectedConfiguration reverses device state that a synchronous handler applied while
// this generation crossed its deadline (or was cancelled by suspend/restart/close). It runs on
// the old session loop before connect can retire that generation and start a replacement, so an
// older completion cannot overwrite the new generation's configuration. No Client/session lock is
// held while calling the handler.
func (s *clientSession) compensateRejectedConfiguration() {
	if s.client == nil || s.client.handler == nil {
		return
	}
	if err := s.client.handler.UpdateConfiguration(Configuration{}); err != nil && s.client.logger != nil {
		s.client.logger.Error(E.Cause(err, "roll back configuration applied by a cancelled MASQUE session"))
	}
}

func (s *clientSession) updateConfiguration(configuration Configuration) error {
	s.access.Lock()
	if cause := s.inactiveCauseLocked(); cause != nil {
		s.access.Unlock()
		return cause
	}
	if len(configuration.Address) == 0 {
		// Withdrawing the last assigned address must also withdraw it from the handler's device.
		// Without this the handler keeps the old local address (and any socket bound to it)
		// configured while the session stops being ready, so the next Ready change would run
		// against stale device state. Apply the complete configuration the session just
		// published rather than clearing a field: routes, DNS and PREF64 remain because their
		// capsules were not withdrawn, and UpdateConfiguration is the owning single entry point.
		// The nil check keeps synthetic client sessions (handler-less unit fixtures) working.
		// Release the session lock while the synchronous handler runs, then revalidate the
		// generation exactly as the non-empty branch does: a setup-deadline/cancel during this
		// call must not publish readiness or leave applied device state behind.
		s.ready = false
		s.readySince.Store(0)
		s.publishStateLocked()
		// Withdrawing the last usable address invalidates this generation just as surely as a
		// server that never assigns one. Re-arm the setup deadline if the first one had already
		// been disarmed by an earlier Ready.
		s.armSetupDeadlineLocked()
		s.access.Unlock()
		s.client.access.Lock()
		s.client.notifyStateLocked()
		s.client.access.Unlock()
		var err error
		if s.client.handler != nil {
			err = s.client.handler.UpdateConfiguration(configuration)
		}
		s.access.Lock()
		if cause := s.inactiveCauseLocked(); cause != nil {
			s.access.Unlock()
			s.compensateRejectedConfiguration()
			if err != nil {
				return E.Cause(err, "update configuration")
			}
			return cause
		}
		s.access.Unlock()
		if err != nil {
			return E.Cause(err, "update configuration")
		}
		return nil
	}
	s.access.Unlock()
	err := s.client.handler.UpdateConfiguration(configuration)
	s.access.Lock()
	if cause := s.inactiveCauseLocked(); cause != nil {
		s.access.Unlock()
		s.compensateRejectedConfiguration()
		if err != nil {
			return E.Cause(err, "update configuration")
		}
		return cause
	}
	if err != nil {
		s.access.Unlock()
		return E.Cause(err, "update configuration")
	}
	s.ready = true
	if s.readySince.Load() == 0 {
		s.readySince.Store(time.Now().UnixNano())
	}
	if s.setupTimer != nil {
		s.setupTimer.Stop()
		s.setupTimer = nil
		s.setupDeadlineToken++
	}
	s.publishStateLocked()
	s.access.Unlock()
	s.client.access.Lock()
	// No lastError/generationFailed clear here. The session lock was released
	// before this access critical section, so the run may already have ended
	// and the loop may have recorded a newer failure (or a replacement session
	// may be current). lastError is a retry-local cache; the ready fast path in
	// RefusalError/WaitReady returns before reading it. The sticky failure is
	// cleared only by startCarrierGenerationLocked at new-session creation.
	s.client.notifyStateLocked()
	s.client.access.Unlock()
	return nil
}

func (s *clientSession) handleAddressRequest(addresses []AssignedAddress) error {
	rejections := make([]AssignedAddress, 0, len(addresses))
	for _, address := range addresses {
		unspecified := netip.IPv4Unspecified()
		if address.Prefix.Addr().Is6() {
			unspecified = netip.IPv6Unspecified()
		}
		rejections = append(rejections, AssignedAddress{RequestID: address.RequestID, Prefix: netip.PrefixFrom(unspecified, unspecified.BitLen())})
	}
	return s.writeCapsule(newAddressCapsule(capsuleTypeAddressAssign, rejections))
}

type inboundBufferWriter interface {
	WriteInboundBuffers(packetBuffers []*buf.Buffer) error
}

type inboundBufferWaiter interface {
	WaitWriteInboundBuffers(packetBuffers []*buf.Buffer) error
}

type inboundBufferWriterWithUser interface {
	WriteInboundBuffersWithUser(packetBuffers []*buf.Buffer, user string) error
}

type inboundBufferWaiterWithUser interface {
	WaitWriteInboundBuffersWithUser(packetBuffers []*buf.Buffer, user string) error
}

// writeInboundBuffers prefers the blocking device write when the handler provides one. Handlers
// that only implement the non-blocking contract (tests, custom integrations) keep their old
// behaviour, so the interface change does not break them.
func writeInboundBuffers(handler inboundBufferWriter, packetBuffers []*buf.Buffer) error {
	if waiter, ok := handler.(inboundBufferWaiter); ok {
		return waiter.WaitWriteInboundBuffers(packetBuffers)
	}
	return handler.WriteInboundBuffers(packetBuffers)
}

// writeInboundBuffersWithUser carries an authenticated user from a CONNECT-IP session to a handler
// that can pass it on. Handlers without the user-aware capability keep their previous anonymous
// behaviour; the user is never dropped silently into a different identity.
func writeInboundBuffersWithUser(handler inboundBufferWriter, packetBuffers []*buf.Buffer, user string) error {
	if waiter, ok := handler.(inboundBufferWaiterWithUser); ok {
		return waiter.WaitWriteInboundBuffersWithUser(packetBuffers, user)
	}
	if writer, ok := handler.(inboundBufferWriterWithUser); ok {
		return writer.WriteInboundBuffersWithUser(packetBuffers, user)
	}
	if waiter, ok := handler.(inboundBufferWaiter); ok {
		return waiter.WaitWriteInboundBuffers(packetBuffers)
	}
	return handler.WriteInboundBuffers(packetBuffers)
}

func (s *clientSession) handlePacket(buffer *buf.Buffer) {
	if s.client != nil {
		// Receive admission shares Client.access with TrySuspendOnDemandIdle. The session must be
		// current and not retiring; activity and in-flight count are registered under that same
		// boundary. A rejected proposal leaves the policy untouched and cannot drop this packet.
		if !s.client.admitInboundPacket(s) {
			s.client.datagramsToDevice.Add(1)
			buffer.Release()
			return
		}
		s.client.datagramsToDevice.Add(1)
		defer s.client.endSessionAdmission(s)
	} else {
		s.markActivity()
	}
	_, destination, _, valid := packetAddresses(buffer.Bytes())
	if !valid {
		buffer.Release()
		return
	}
	// One lock-free snapshot read per received packet. This is the hottest read in
	// the tunnel: it runs for every datagram the peer sends.
	configuration := s.loadState().configuration
	if !prefixesContain(configuration.Address, destination) && !rangesContain(s.client.advertiseRoutes, destination) {
		inet4Address, inet6Address := firstAddresses(configuration.Address)
		reply, built := buildICMPError(buffer.Bytes(), tun.ICMPErrorNoRoute, inet4Address, inet6Address, 0, transportHTTP.CapsuleHeadroom)
		buffer.Release()
		if built {
			_ = s.writePackets([]*buf.Buffer{reply})
		}
		return
	}
	err := writeInboundBuffers(s.client.handler, []*buf.Buffer{buffer})
	if err != nil {
		s.client.logger.Debug(E.Cause(err, "write packet to device"))
	}
}

func (s *clientSession) handlePacketTooBig(buffer *buf.Buffer, mtu int) {
	if s.client != nil && !s.client.sessionStillAdmissible(s) {
		buffer.Release()
		return
	}
	inet4Address, inet6Address := firstAddresses(s.loadState().configuration.Address)
	reply, built := buildICMPError(buffer.Bytes(), tun.ICMPErrorPacketTooBig, inet4Address, inet6Address, mtu, s.client.handler.FrontHeadroom())
	buffer.Release()
	if !built {
		return
	}
	err := writeInboundBuffers(s.client.handler, []*buf.Buffer{reply})
	if err != nil {
		s.client.logger.Debug(E.Cause(err, "write packet to device"))
	}
}

func firstAddresses(addresses []netip.Prefix) (netip.Addr, netip.Addr) {
	var inet4Address netip.Addr
	var inet6Address netip.Addr
	for _, prefix := range addresses {
		if prefix.Addr().Is4() && !inet4Address.IsValid() {
			inet4Address = prefix.Addr()
		} else if prefix.Addr().Is6() && !inet6Address.IsValid() {
			inet6Address = prefix.Addr()
		}
	}
	return inet4Address, inet6Address
}

func prefixesContain(prefixes []netip.Prefix, address netip.Addr) bool {
	return slices.ContainsFunc(prefixes, func(prefix netip.Prefix) bool {
		return prefix.Contains(address)
	})
}

// testRoutesContainCounter, when set, is called once for every range the ownership scan visits.
//
// It is the observable the deterministic linearity gate counts. It is nil in production, where the
// only cost is one comparison against a package-level variable per visited range.
var testRoutesContainCounter func()

// RoutesContain reports whether an address falls inside any of the routes, for this protocol.
//
// # Why the loop is written out and the iteration is observable
//
// This is the inner loop of the per-packet ownership scan: Server.lookup walks its sessions and
// calls this once per session, and the session's advertised ranges are walked here, on EVERY packet
// that needs routing. Its complexity is therefore a per-packet cost, and "the scan is linear" is a
// claim that has to be measurable rather than assumed - a wall-clock ratio between two sizes does
// not measure it on a loaded host, because a spike on the small side inflates the ratio without any
// change to the algorithm.
//
// The loop therefore reports each range it visits to the optional counter above. The count is exact
// and host-independent: N ranges cost N visits when the address is inside none of them, i+1 visits
// when it is inside range i, and zero when the list is empty. A rewrite that stopped consulting the
// ranges shows up as a count of zero, and a scan that did more work per range shows up in the count
// only if it re-entered this loop - which is exactly the claim being pinned, so the gate is paired
// with a benchmark that would see a constant-factor regression instead.
//
// # Cost in production
//
// One comparison against a package-level variable per visited range, and nothing else: the counter
// is nil unless a test installs one, so the branch is predicted perfectly and no atomic or shared
// state is touched. There is deliberately no always-on global counter on this path.
func RoutesContain(routes []AddressRange, address netip.Addr, protocol uint8) bool {
	// Counting is unconditional rather than a loop-selecting branch: a hook that replaced the loop
	// would be a reimplementation of the thing under test, and a mutation inside this loop would
	// then be invisible. This is the production loop, with one nil-check added to its body.
	for _, route := range routes {
		if testRoutesContainCounter != nil {
			testRoutesContainCounter()
		}
		if route.Contains(address) && (route.Protocol == 0 || route.Protocol == protocol || isControlProtocol(protocol)) {
			return true
		}
	}
	return false
}

func rangesContain(routes []AddressRange, address netip.Addr) bool {
	for _, route := range routes {
		if testRoutesContainCounter != nil {
			testRoutesContainCounter()
		}
		if route.Contains(address) {
			return true
		}
	}
	return false
}
