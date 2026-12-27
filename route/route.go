package route

import (
	"context"
	"errors"
	"io"
	"net"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/dialer"
	"github.com/sagernet/sing-box/common/interrupt"
	"github.com/sagernet/sing-box/common/sniff"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	R "github.com/sagernet/sing-box/route/rule"
	"github.com/sagernet/sing-mux"
	"github.com/sagernet/sing-tun"
	"github.com/sagernet/sing-vmess"
	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/buf"
	"github.com/sagernet/sing/common/bufio"
	"github.com/sagernet/sing/common/bufio/deadline"
	E "github.com/sagernet/sing/common/exceptions"
	F "github.com/sagernet/sing/common/format"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/common/uot"
	"github.com/sagernet/sing/service"
)

// defaultPacketSniffers is the plan used when a sniff action names no packet sniffer.
//
// The order is a correctness contract rather than a preference, and the list itself lives in
// common/sniff so that the packet-sniff benchmarks measure the plan the router actually runs. The
// reasoning behind the order - and behind WireGuard sitting immediately before UTP - is on the
// list there.
var defaultPacketSniffers = sniff.DefaultPacketSniffers

// maxSniffPacketBuffers bounds how many packet buffers one sniff may hold. Every
// round retains a 16 KiB buffer and QUICClientHello allocates from the running
// fragment total, so an unbounded loop grows both.
const maxSniffPacketBuffers = 16

// Deprecated: use RouteConnectionEx instead.
func (r *Router) RouteConnection(ctx context.Context, conn net.Conn, metadata adapter.InboundContext) error {
	done := make(chan any)
	r.RouteConnectionEx(ctx, conn, metadata, N.OnceClose(func(it error) {
		close(done)
	}))
	select {
	case <-done:
	case <-r.ctx.Done():
	}
	return nil
}

// observeTraffic reports real device traffic to the power governor, if one is installed.
//
// It is a named method rather than a nil check inlined twice, so the glue can be tested without
// building a Router: a Router built directly in a test has no governor, and the interesting
// behaviour - that the call is nil-safe and that it actually forwards - is one line that would
// otherwise only ever be exercised by an integration test nobody writes.
func (r *Router) observeTraffic() {
	if r.powerGovernor != nil {
		r.powerGovernor.ObserveTraffic()
	}
}

// onDemandActivity resolves the on-demand tunnel a chain carries traffic through, records the flow's
// setup against it, and returns the record its bytes are counted into.
//
// It is nil when this chain does not end at an on-demand tunnel, which is the common case, and when
// there is no reference manager to own the ledger (a Router built directly in a test). It is never
// nil for a chain the device's own traffic is about to enter a WireGuard, MASQUE, OpenVPN,
// OpenConnect or Tailscale tunnel through - that flow is exactly the evidence a device pause is not
// allowed to cut it.
//
// # The three data paths, and why all three are here
//
// A flow can reach a tunnel three ways, and a tunnel is "carrying traffic" if any of them moved:
//
//   - a stream, which the router wraps at setup and the flow then carries (trackOnDemandActivity);
//   - a packet session, wrapped the same way (trackOnDemandPacketActivity);
//   - a DIRECT-OFFLOAD flow, which the TUN stack hands straight to a flow-capable endpoint and never
//     turns into a conn at all. That one is counted by a tun.FlowTracker added where the flow's
//     trackers are created, because it is the only object that sees the packets.
//
// Counting here rather than inside each endpoint is the decision recorded in
// route/traffic_activity.go: one implementation covers all five kinds, and a sixth kind is covered
// without touching its protocol. The limit of that choice is written down there too - traffic that
// reaches a tunnel as another outbound's DETOUR does not pass through the chain walk and is not
// counted.
func (r *Router) onDemandActivity(chain []adapter.Outbound) *tunnelActivitySlot {
	if r.referenceManager == nil {
		return nil
	}
	return r.referenceManager.onDemandActivitySlot(chain)
}

// trackOnDemandActivity wraps a stream flow with the activity counter for the tunnel it enters.
func (r *Router) trackOnDemandActivity(conn net.Conn, chain []adapter.Outbound) net.Conn {
	slot := r.onDemandActivity(chain)
	if slot == nil {
		return conn
	}
	return slot.wrapConn(conn)
}

// trackOnDemandPacketActivity is trackOnDemandActivity for a packet session.
func (r *Router) trackOnDemandPacketActivity(conn N.PacketConn, chain []adapter.Outbound) N.PacketConn {
	slot := r.onDemandActivity(chain)
	if slot == nil {
		return conn
	}
	return slot.wrapPacketConn(conn)
}

func (r *Router) RouteConnectionEx(ctx context.Context, conn net.Conn, metadata adapter.InboundContext, onClose N.CloseHandlerFunc) {
	// Real traffic, observed at the one place that can distinguish it.
	//
	// This is the router's entry for a flow the DEVICE asked for, after rule matching and before any
	// outbound: the TUN inbound, a local inbound, an inbound detour. The core's own liveness traffic
	// does not come through here - a URLTest probe and a DNS query dial their outbound or their
	// transport directly - which is exactly the discrimination the governor needs. Waking it on the
	// health checks it gates would be a loop: the governor's own maintenance would keep the device
	// out of the idle state that maintenance is supposed to stop in.
	//
	// Per CONNECTION rather than per byte, deliberately. A connection is a strong, cheap signal that
	// somebody is using the device, and the forwarding path already pays enough per byte without a
	// shared atomic on top. A transfer that outlives the pause is not harmed by the governor going
	// idle: it gates speculative work and closes nothing. See common/power.
	r.observeTraffic()
	err := r.routeConnection(ctx, conn, metadata, onClose)
	if err != nil {
		N.CloseOnHandshakeFailure(conn, onClose, err)
		if E.IsClosedOrCanceled(err) || R.IsRejected(err) {
			r.logger.DebugContext(ctx, "connection closed: ", err)
		} else {
			r.logger.ErrorContext(ctx, err)
		}
	}
}

func (r *Router) routeConnection(ctx context.Context, conn net.Conn, metadata adapter.InboundContext, onClose N.CloseHandlerFunc) error {
	//nolint:staticcheck
	if metadata.InboundDetour != "" {
		if metadata.LastInbound == metadata.InboundDetour {
			return E.New("routing loop on detour: ", metadata.InboundDetour)
		}
		detour, loaded := r.inbound.Get(metadata.InboundDetour)
		if !loaded {
			return E.New("inbound detour not found: ", metadata.InboundDetour)
		}
		injectable, isInjectable := detour.(adapter.TCPInjectableInbound)
		if !isInjectable {
			return E.New("inbound detour is not TCP injectable: ", metadata.InboundDetour)
		}
		metadata.LastInbound = metadata.Inbound
		metadata.Inbound = metadata.InboundDetour
		metadata.InboundDetour = ""
		injectable.NewConnection(ctx, conn, metadata, onClose)
		return nil
	}
	metadata.Network = N.NetworkTCP
	switch metadata.Destination.Fqdn {
	case mux.Destination.Fqdn:
		return E.New("global multiplex is deprecated since sing-box v1.7.0, enable multiplex in Inbound fields instead.")
	case vmess.MuxDestination.Fqdn:
		return E.New("global multiplex (v2ray legacy) not supported since sing-box v1.7.0.")
	case uot.MagicAddress:
		return E.New("global UoT not supported since sing-box v1.7.0.")
	case uot.LegacyMagicAddress:
		return E.New("global UoT (legacy) not supported since sing-box v1.7.0.")
	}
	if metadata.InboundType == C.TypeTun && metadata.Protocol == C.ProtocolDNS {
		N.CloseOnHandshakeFailure(conn, onClose, r.hijackDNSStream(ctx, conn, metadata))
		return nil
	}
	if deadline.NeedAdditionalReadDeadline(conn) {
		conn = deadline.NewConn(conn)
	}
	selectedRule, _, buffers, _, err := r.matchRule(ctx, &metadata, conn, nil)
	if err != nil {
		buf.ReleaseMulti(buffers)
		return err
	}
	var selectedOutbound adapter.Outbound
	if selectedRule != nil {
		switch action := selectedRule.Action().(type) {
		case *R.RuleActionRoute:
			var loaded bool
			selectedOutbound, loaded = r.outbound.Outbound(action.Outbound)
			if !loaded {
				buf.ReleaseMulti(buffers)
				return E.New("outbound not found: ", action.Outbound)
			}
		case *R.RuleActionBypass:
			if action.Outbound == "" {
				break
			}
			var loaded bool
			selectedOutbound, loaded = r.outbound.Outbound(action.Outbound)
			if !loaded {
				buf.ReleaseMulti(buffers)
				return E.New("outbound not found: ", action.Outbound)
			}
		case *R.RuleActionReject:
			buf.ReleaseMulti(buffers)
			if action.Method == C.RuleActionRejectMethodReply {
				return E.New(action.RejectionDetail(N.NetworkTCP))
			}
			return action.Error(ctx)
		case *R.RuleActionHijackDNS:
			for _, buffer := range slices.Backward(buffers) {
				conn = bufio.NewCachedConn(conn, buffer)
			}
			N.CloseOnHandshakeFailure(conn, onClose, r.hijackDNSStream(ctx, conn, metadata))
			return nil
		}
	}
	if selectedRule == nil {
		selectedOutbound = r.outbound.Default()
	}
	// A group that implements the failover capability owns this flow's dial, and therefore
	// the selection the dial commits. routeDialDecision does both halves of that: it resolves
	// the chain as a preview when the group owns the dial - which the preview answers with
	// the member the committed choice would use, so the chain the trackers see is still the
	// chain the flow takes - and it commits the walk for every other outbound, exactly as
	// before.
	chain, dialOwner, err := routeDialDecision(selectedOutbound, &metadata, N.NetworkTCP)
	if err != nil {
		buf.ReleaseMulti(buffers)
		return err
	}
	for _, buffer := range slices.Backward(buffers) {
		conn = bufio.NewCachedConn(conn, buffer)
	}
	if selectedRule != nil {
		metadata.RouteRule = selectedRule.String()
	}
	metadata.RouteOutbound = selectedOutbound.Tag()
	// The dial candidates were published by a resolve action and are about to become network
	// operations. Judge each of them against THIS flow's selected outbound first: a candidate the
	// policy would send elsewhere, or refuse, must never reach the dialer (F-2). A refusal here
	// leaves nothing to dial, so it fails closed rather than falling back to the destination.
	if candidateErr := r.admitDialCandidates(ctx, &metadata, selectedOutbound.Tag()); candidateErr != nil {
		return candidateErr
	}
	// Resolve the class BEFORE the chain is published.
	//
	// Ordering is the contract: trackers and the connection manager are handed this metadata
	// immediately below, so the class has to be final by then. Resolving afterwards would leave
	// every consumer of OutboundChain looking at an unclassified flow.
	metadata.TrafficClass = resolveTrafficClass(chain, r.trafficClassPolicies)
	metadata.OutboundChain = chain
	// Before the trackers and before the connection manager: a flow through an on-demand tunnel is
	// what makes that tunnel "active" for the device-pause verdict, and this is where its payload is
	// both visible and attributable. See route/traffic_activity.go.
	conn = r.trackOnDemandActivity(conn, chain)
	for _, tracker := range r.trackers {
		conn = tracker.RoutedConnection(ctx, conn, metadata, selectedRule, selectedOutbound)
	}
	ctx = interrupt.ContextWithIsExternalConnection(ctx, true)
	onClose = registerInterrupt(chain, conn, onClose)
	outbound := chain[len(chain)-1]
	// Pin the leaf for the whole hand-off. The chain was resolved BEFORE this point, so a provider
	// refresh may already have replaced the tag and completed its publication round; without the
	// lease the object could be closed while the connection manager is still dialling through it.
	// The release runs after NewConnection/NewPacketConnection returned, which is the point where
	// setup authority ends: a connection that exists from then on no longer needs the object.
	releaseOutbound, leased := r.acquireOutbound(outbound)
	if !leased {
		// The tag was replaced between the chain resolution and this hand-off (an endpoint rebind
		// or a provider refresh publishes a new object under the same tag). The object the chain
		// named is closed, so it cannot be dialled, but the TAG still routes: resolve it once more
		// and dial the live object. Refusing here turned a transient replacement into a failed
		// connection, which is what an AWG endpoint rebind produced on every first attempt.
		replacement, found := r.outbound.Outbound(outbound.Tag())
		if !found {
			return E.New("outbound ", outbound.Tag(), " was replaced while the connection was being set up; refusing to dial a closed object")
		}
		outbound = replacement
		releaseOutbound, leased = r.acquireOutbound(outbound)
		if !leased {
			return E.New("outbound ", outbound.Tag(), " was replaced while the connection was being set up; refusing to dial a closed object")
		}
	}
	defer releaseOutbound()
	if outboundHandler, isHandler := outbound.(adapter.ConnectionHandler); isHandler {
		// A member that owns the whole connection never returns one to this layer, so there
		// is no attempt to replace and the capability does not apply. Falling through keeps
		// such a member's behaviour exactly as it was.
		outboundHandler.NewConnection(ctx, conn, metadata, onClose)
	} else {
		r.connection.NewConnection(ctx, routeDialer(outbound, dialOwner, &metadata), conn, metadata, onClose)
	}
	return nil
}

// resolveOutbound walks the matched outbound down to the leaf that will carry the flow.
//
// # commit
//
// A group whose choice depends on the flow - a load balancing group - has to know whether
// the caller will own the connection this chain is for. The pre-match preview runs this
// same walk for a verdict that may be discarded when the connection is created, and a
// balancing group that consumed its rotation or wrote an affinity pin for a preview would
// spend a slot on nothing: the two walks for one flow would disagree, and one of them would
// be wrong about which member carried it.
//
// Callers that own the connection pass true; the speculative preview passes false. Groups
// without the flow-aware capability ignore the question entirely, so an existing
// configuration routes through exactly the code it did before.
//
// # Termination
//
// The walk has NO depth limit, and that is deliberate: a legal chain is as deep as the
// configuration makes it, so a fixed hop count would truncate a legal graph - which is exactly what
// the bounded loop this replaced did. Termination therefore comes from a record of what has been
// visited, and the chain being built IS that record, so the guard costs nothing extra.
//
// The startup sort in adapter/outbound/manager.go is the primary guard: it reads Dependencies() and
// refuses a circular graph before any traffic exists, and every group in this tree declares its
// members there. It cannot be the only one, because this walk follows Selected() - and, for a
// flow-aware group, SelectForFlow() - rather than Dependencies(), and the two are the same set only
// as long as every group answers with an edge it declared. A group that answered with an edge it
// did not declare would make every flow through it an unbounded mutual loop, and once the stack is
// exhausted no recover() can report it.
func resolveOutbound(outbound adapter.Outbound, metadata *adapter.InboundContext, network string, commit bool) ([]adapter.Outbound, error) {
	chain := []adapter.Outbound{outbound}
	for {
		group, isGroup := outbound.(adapter.OutboundGroup)
		if !isGroup {
			break
		}
		if flowAware, isFlowAware := group.(adapter.FlowAwareOutboundGroup); isFlowAware {
			outbound = flowAware.SelectForFlow(metadata, network, commit)
		} else {
			outbound = group.Selected(network)
		}
		if outbound == nil {
			return nil, E.New(strings.ToUpper(network), " is not supported by outbound: ", group.Tag())
		}
		// A member the walk has already been through closes a loop. Reported rather than followed:
		// the caller gets a diagnostic naming the node, which a hang can never produce.
		if common.Contains(chain, outbound) {
			return nil, E.New("outbound group cycle detected at ", outbound.Tag())
		}
		chain = append(chain, outbound)
	}
	if !common.Contains(outbound.Network(), network) {
		return nil, E.New(strings.ToUpper(network), " is not supported by outbound: ", outbound.Tag())
	}
	return chain, nil
}

func registerInterrupt(chain []adapter.Outbound, closer io.Closer, onClose N.CloseHandlerFunc) N.CloseHandlerFunc {
	var removers []func()
	for _, outbound := range chain {
		group, isGroup := outbound.(adapter.OutboundGroup)
		if !isGroup {
			continue
		}
		removers = append(removers, group.AttachConnection(closer))
	}
	if len(removers) == 0 {
		return onClose
	}
	return N.AppendClose(onClose, func(it error) {
		for _, remove := range removers {
			remove()
		}
	})
}

func (r *Router) RoutePacketConnection(ctx context.Context, conn N.PacketConn, metadata adapter.InboundContext) error {
	done := make(chan any)
	r.RoutePacketConnectionEx(ctx, conn, metadata, N.OnceClose(func(it error) {
		close(done)
	}))
	select {
	case <-done:
	case <-r.ctx.Done():
	}
	return nil
}

func (r *Router) RoutePacketConnectionEx(ctx context.Context, conn N.PacketConn, metadata adapter.InboundContext, onClose N.CloseHandlerFunc) {
	// As above: a UDP session the device asked for is real traffic, and the core's own probes do not
	// arrive here.
	r.observeTraffic()
	err := r.routePacketConnection(ctx, conn, metadata, onClose)
	if err != nil {
		N.CloseOnHandshakeFailure(conn, onClose, err)
		if E.IsClosedOrCanceled(err) || R.IsRejected(err) {
			r.logger.DebugContext(ctx, "connection closed: ", err)
		} else {
			r.logger.ErrorContext(ctx, err)
		}
	}
}

func (r *Router) routePacketConnection(ctx context.Context, conn N.PacketConn, metadata adapter.InboundContext, onClose N.CloseHandlerFunc) error {
	// The refusal key is taken before the rules can rewrite the destination. The state is consulted
	// after the inbound detour and the TUN DNS hijack, where the ordinary rule walk begins.
	refusalKey := newUDPRefusalKey(&metadata)
	refusalEpoch := r.packetGuardEpoch.Load()
	// A packet connection that declares a FIXED destination takes the connected-UDP path.
	//
	// # Why this is the FIRST thing done, before anything can return early
	//
	// The capability belongs to the ORIGINAL inbound connection, and two things downstream would
	// otherwise hide it:
	//
	//   - the InboundDetour early return below, which hands the connection to another inbound
	//     before the later read was ever reached, so a detoured fixed-destination tunnel arrived
	//     with UDPConnect unset;
	//   - every wrapper the routing path applies afterwards (cache, destination guard, tracker,
	//     FakeIP NAT), none of which forward the type assertion. A read placed after them would
	//     silently stop working.
	//
	// Converting the capability into metadata here means the rest of the chain carries plain
	// state and no consumer has to know the interface exists.
	//
	// # What authorises this
	//
	// The declaration alone. It is NOT inferred from "the session seems to have one
	// destination": an ordinary SOCKS UDP session also has a destination on its first datagram,
	// and treating that as fixed would pin the session to one address.
	//
	// The per-datagram guard is what keeps a UoT session that carries a destination on EVERY
	// datagram out of the connected path: connecting it would pin the session to whichever
	// address the first datagram happened to use and break the rest. It has to be checked here
	// too, not only at the later site, because the detour return would skip that check.
	if !metadata.UoTDatagramDestinations {
		adapter.ApplyUDPConnect(&metadata, conn)
	}

	//nolint:staticcheck
	if metadata.InboundDetour != "" {
		if metadata.LastInbound == metadata.InboundDetour {
			return E.New("routing loop on detour: ", metadata.InboundDetour)
		}
		detour, loaded := r.inbound.Get(metadata.InboundDetour)
		if !loaded {
			return E.New("inbound detour not found: ", metadata.InboundDetour)
		}
		injectable, isInjectable := detour.(adapter.UDPInjectableInbound)
		if !isInjectable {
			return E.New("inbound detour is not UDP injectable: ", metadata.InboundDetour)
		}
		metadata.LastInbound = metadata.Inbound
		metadata.Inbound = metadata.InboundDetour
		metadata.InboundDetour = ""
		injectable.NewPacketConnection(ctx, conn, metadata, onClose)
		return nil
	}
	// TODO: move to UoT
	metadata.Network = N.NetworkUDP

	if metadata.InboundType == C.TypeTun && metadata.Protocol == C.ProtocolDNS {
		return r.hijackDNSPacket(ctx, conn, nil, metadata, onClose)
	}
	if metadata.Network == N.NetworkUDP {
		if refusalErr := r.repeatedUDPRefusal(ctx, refusalKey, &metadata); refusalErr != nil {
			return refusalErr
		}
	}
	if deadline.NeedAdditionalReadDeadline(conn) {
		conn = deadline.NewPacketConn(bufio.NewNetPacketConn(conn))
	}
	selectedRule, selectedRuleIndex, _, packetBuffers, err := r.matchRule(ctx, &metadata, nil, conn)
	if err != nil {
		// The buffers a packet sniff read belong to this call and must leave with it.
		//
		// `matchRule` allocates them (see the `buf.NewPacket()` sites it reaches) and hands them back
		// for the caller to release; the four sibling error paths below all do
		// (`N.ReleaseMultiPacketBuffer`), and this one did not. Measured: 1817 bytes released vs 18255
		// unreleased across repeated calls - the 16 KiB pooled allocation was never recycled for every
		// flow that failed here.
		if len(packetBuffers) > 0 {
			N.ReleaseMultiPacketBuffer(packetBuffers)
		}
		return err
	}
	var selectedOutbound adapter.Outbound
	var selectReturn bool
	if selectedRule != nil {
		switch action := selectedRule.Action().(type) {
		case *R.RuleActionRoute:
			var loaded bool
			selectedOutbound, loaded = r.outbound.Outbound(action.Outbound)
			if !loaded {
				N.ReleaseMultiPacketBuffer(packetBuffers)
				return E.New("outbound not found: ", action.Outbound)
			}
		case *R.RuleActionBypass:
			if action.Outbound == "" {
				break
			}
			var loaded bool
			selectedOutbound, loaded = r.outbound.Outbound(action.Outbound)
			if !loaded {
				N.ReleaseMultiPacketBuffer(packetBuffers)
				return E.New("outbound not found: ", action.Outbound)
			}
		case *R.RuleActionReject:
			N.ReleaseMultiPacketBuffer(packetBuffers)
			if action.Method == C.RuleActionRejectMethodReply {
				return E.New(action.RejectionDetail(N.NetworkUDP))
			}
			r.rememberUDPRefusal(refusalKey, &metadata, selectedRuleIndex, action, refusalEpoch)
			return action.Error(ctx)
		case *R.RuleActionHijackDNS:
			return r.hijackDNSPacket(ctx, conn, packetBuffers, metadata, onClose)
		}
	}
	if selectedRule == nil || selectReturn {
		selectedOutbound = r.outbound.Default()
	}
	chain, err := resolveOutbound(selectedOutbound, &metadata, N.NetworkUDP, true)
	if err != nil {
		N.ReleaseMultiPacketBuffer(packetBuffers)
		return err
	}
	for _, buffer := range slices.Backward(packetBuffers) {
		conn = bufio.NewCachedPacketConn(conn, buffer.Buffer, buffer.Destination)
		N.PutPacketBuffer(buffer)
	}
	// A packet session is authorised once, from its session destination. Some
	// transports (notably the non-connect forms of UoT v1 and v2) then carry a
	// DIFFERENT destination on every datagram, so the session decision does not
	// cover them. Guard those per-datagram destinations with the same rules, so
	// a session approved for one address cannot be used to reach another -
	// which would otherwise expose loopback and internal services.
	var packetGuard *packetDestinationGuard
	if metadata.UoTDatagramDestinations {
		guard := newPacketDestinationGuard(ctx, r, conn, metadata, func(destination M.Socksaddr, reason error) {
			// The reason distinguishes "the rules refused this" from "this could not be judged",
			// which are different investigations. Before it was passed through, a resolver failure
			// on a domain destination was reported as a rule rejection, and the reader would go
			// looking at rules that had never been consulted.
			r.logger.DebugContext(ctx, "drop datagram to ", destination, ": ", reason)
		})
		guard.bindSessionOutbound(selectedOutbound, chain)
		packetGuard = guard
		conn = guard
	}
	if selectedRule != nil {
		metadata.RouteRule = selectedRule.String()
	}
	metadata.RouteOutbound = selectedOutbound.Tag()
	// Same arbitration as the stream path, and it covers BOTH packet dial sites at once: the
	// connected one (NewPacketConnection -> DialSerialNetwork) and the listening one
	// (NewPacketConnection -> ListenSerialNetworkPacket) consume the same candidate list.
	if candidateErr := r.admitDialCandidates(ctx, &metadata, selectedOutbound.Tag()); candidateErr != nil {
		return candidateErr
	}
	// Resolve the class BEFORE the chain is published.
	//
	// Ordering is the contract: trackers and the connection manager are handed this metadata
	// immediately below, so the class has to be final by then. Resolving afterwards would leave
	// every consumer of OutboundChain looking at an unclassified flow.
	metadata.TrafficClass = resolveTrafficClass(chain, r.trafficClassPolicies)
	metadata.OutboundChain = chain
	// As on the stream path: count the session's datagrams against the tunnel carrying them, before
	// anything else wraps the conn.
	conn = r.trackOnDemandPacketActivity(conn, chain)
	for _, tracker := range r.trackers {
		conn = tracker.RoutedPacketConnection(ctx, conn, metadata, selectedRule, selectedOutbound)
	}
	if metadata.FakeIP {
		fakeIPConn := newFakeIPNATPacketConn(bufio.NewNetPacketConn(conn), metadata.OriginDestination, metadata.Destination)
		if packetGuard != nil {
			fakeIPConn.setReadOriginalDestinationObserver(packetGuard.LastReadOriginalDestination)
		}
		conn = fakeIPConn
	}
	ctx = interrupt.ContextWithIsExternalConnection(ctx, true)
	onClose = registerInterrupt(chain, conn, onClose)
	outbound := chain[len(chain)-1]
	releaseOutbound, leased := r.acquireOutbound(outbound)
	if !leased {
		// Same transient as the stream hand-off above: the tag still routes,
		// while the object the chain captured has been retired and closed.
		// Resolve the tag once more and dial that live object; a second miss
		// still refuses.
		replacement, found := r.outbound.Outbound(outbound.Tag())
		if !found {
			return E.New("outbound ", outbound.Tag(), " was replaced while the packet session was being set up; refusing to dial a closed object")
		}
		outbound = replacement
		releaseOutbound, leased = r.acquireOutbound(outbound)
		if !leased {
			return E.New("outbound ", outbound.Tag(), " was replaced while the packet session was being set up; refusing to dial a closed object")
		}
	}
	defer releaseOutbound()
	if outboundHandler, isHandler := outbound.(adapter.PacketConnectionHandler); isHandler {
		outboundHandler.NewPacketConnection(ctx, conn, metadata, onClose)
	} else {
		r.connection.NewPacketConnection(ctx, outbound, conn, metadata, onClose)
	}
	return nil
}

// acquireOutbound pins a leaf for the hand-off that is about to dial through it. It is a no-op when
// the outbound manager does not implement leases (test doubles) or when the object is still the
// published one; a RETIRED object that a provider refresh replaced is kept open until the release.
func (r *Router) acquireOutbound(object adapter.Outbound) (func(), bool) {
	if object == nil || r.outbound == nil {
		return func() {}, true
	}
	if manager, isManager := r.outbound.(adapter.OutboundLeaseManager); isManager {
		return manager.AcquireOutbound(object)
	}
	return func() {}, true
}

func (r *Router) PreMatch(metadata adapter.InboundContext, firstPacket []byte) adapter.PreMatchResult {
	ctx := log.ContextWithNewID(r.ctx)
	metadata.PreMatch = true
	continueResult := adapter.PreMatchResult{Action: adapter.PreMatchContinue}
	refusalKey := newUDPRefusalKey(&metadata)
	refusalEpoch := r.packetGuardEpoch.Load()
	packetDestination := metadata.Destination
	// A known refusal continues to the stack instead of refusing in the pre-match pass: the caller
	// may cache a pre-match rejection for longer than this memory's 30 seconds. The full pass
	// answers the packet with the remembered rule.
	if metadata.Network == N.NetworkUDP {
		if _, loaded := r.lookupUDPRefusal(refusalKey); loaded {
			return continueResult
		}
	}
	err := r.prepareMatchMetadata(ctx, &metadata)
	if err != nil {
		return continueResult
	}
	// The full lookup was already done when it had to happen up front; otherwise a path rule
	// completes it when the walk reaches it (see the loop below).
	pathsCompleted := r.needProcessPaths
	// reachedProcessNeed accumulates WHAT the walk asked the process lookup for. The up-front full
	// lookup answers for the whole flow; a deferred completion answers for the rules at or after
	// the one that triggered it. The bypass decision reads this together with what the record
	// actually contains, so an owner-only answer cannot be mistaken for "the path rule does not
	// apply" (see processTruth).
	reachedProcessNeed := r.upfrontProcessNeed
	for currentRuleIndex, currentRule := range r.rules {
		metadata.ResetRuleCache()
		ruleProcessNeed := r.processNeedAt(currentRuleIndex)
		if ruleProcessNeed != processNeedNone {
			reachedProcessNeed |= ruleProcessNeed
			if !pathsCompleted {
				// The rule about to be evaluated reads a process field, so complete the owner-only
				// answer now. Everything evaluated BEFORE this point was decided without needing
				// one, which is the saving: a flow that matches an earlier rule never walks /proc.
				r.ensureProcessPaths(ctx, &metadata)
				pathsCompleted = true
			}
		}
		if !currentRule.Match(&metadata) {
			continue
		}
		ruleDescription := currentRule.String()
		if ruleDescription != "" {
			r.logger.DebugContext(ctx, "pre-match[", currentRuleIndex, "] ", currentRule, " => ", currentRule.Action())
		} else {
			r.logger.DebugContext(ctx, "pre-match[", currentRuleIndex, "] => ", currentRule.Action())
		}
		switch action := currentRule.Action().(type) {
		case *R.RuleActionSniff:
			if metadata.Network == N.NetworkICMP {
				continue
			}
			if metadata.Network != N.NetworkUDP || len(firstPacket) == 0 {
				return continueResult
			}
			if sniff.Skip(&metadata) || metadata.Protocol != "" {
				continue
			}
			if len(action.PacketSniffers) == 0 && len(action.StreamSniffers) > 0 {
				r.logger.DebugContext(ctx, "pre-match packet sniff skipped: the configured sniffers are stream-only")
				continue
			}
			// A previous round already sniffed this packet with the same sniffer set and produced an error.
			//
			// This skips even for `ErrNeedMoreData`, which `actionSniff` treats as permission to RETRY. The
			// difference is that this loop re-runs for every matching sniff rule AND has no more data to
			// offer than the same `firstPacket`, so a retry would ask the sniffers the identical question.
			// `actionSniff` reads further bytes between attempts, which is why the retry is progress there
			// and would be a spin here.
			if slices.Equal(metadata.SnifferNames, action.SnifferNames) && metadata.SniffError != nil {
				r.logger.DebugContext(ctx, "pre-match packet sniff skipped: this packet was already sniffed with this set: ", metadata.SniffError)
				continue
			}
			packetSniffers := action.PacketSniffers
			if len(packetSniffers) == 0 {
				packetSniffers = defaultPacketSniffers
			}
			sniffErr := sniff.PeekPacket(ctx, &metadata, firstPacket, packetSniffers...)
			metadata.SnifferNames = action.SnifferNames
			metadata.SniffError = sniffErr
			if sniffErr != nil {
				if errors.Is(sniffErr, sniff.ErrNeedMoreData) {
					return continueResult
				}
				continue
			}
			//goland:noinspection GoDeprecation
			if action.OverrideDestination {
				// A rewritten destination is a different target: the address evidence produced for the
				// previous one (matching-only and dial candidates alike) stops describing this flow.
				if _, dropped := applySniffOverride(&metadata); dropped {
					r.logger.DebugContext(ctx, "sniff override to ", metadata.Domain, " dropped the address evidence of the previous target")
				}
			}
			if metadata.Domain != "" && metadata.Client != "" {
				r.logger.DebugContext(ctx, "sniffed packet protocol: ", metadata.Protocol, ", domain: ", metadata.Domain, ", client: ", metadata.Client)
			} else if metadata.Domain != "" {
				r.logger.DebugContext(ctx, "sniffed packet protocol: ", metadata.Protocol, ", domain: ", metadata.Domain)
			} else if metadata.Client != "" {
				r.logger.DebugContext(ctx, "sniffed packet protocol: ", metadata.Protocol, ", client: ", metadata.Client)
			} else {
				r.logger.DebugContext(ctx, "sniffed packet protocol: ", metadata.Protocol)
			}
		case *R.RuleActionRouteOptions:
			applyActionRouteOptions(&metadata, action)
		case *R.RuleActionRoute:
			// Applied before the flow decision, so the metadata canFastBypass inspects matches
			// what the slow path would have seen.
			applyActionRouteOptions(&metadata, action)
			return r.preMatchFlowWithNeed(ctx, &metadata, packetDestination, currentRule, action.Outbound, reachedProcessNeed)
		case *R.RuleActionBypass:
			// This is an explicit operator instruction, not the implicit Direct Fast Path: it
			// returns the bypass verdict without consulting canFastBypass, so a tracker, a power
			// report or a dial semantic does not refuse it. The asymmetry is deliberate - the
			// action's meaning is "let the platform carry this", and the configuration author
			// wrote it - and it is pinned by
			// route/fast_path_adversarial_test.go::TestAnExplicitBypassRuleIgnoresTheFastPathGate.
			// The consequence, recorded rather than discovered later: on Linux redirect mode these
			// flows leave userspace by explicit choice and are not counted.
			//
			// A bypass without an outbound contributes nothing, which is what keeps the verdict
			// below reachable: its own options can no longer rewrite the destination out from
			// under it.
			applyActionRouteOptions(&metadata, action)
			if action.Outbound == "" {
				if metadata.Destination.IsDomain() || metadata.Destination != packetDestination {
					return continueResult
				}
				return adapter.PreMatchResult{Action: adapter.PreMatchBypass}
			}
			if metadata.Destination.IsDomain() || metadata.Destination != packetDestination {
				return r.preMatchFlowWithNeed(ctx, &metadata, packetDestination, currentRule, action.Outbound, reachedProcessNeed)
			}
			result := r.preMatchFlowWithNeed(ctx, &metadata, packetDestination, currentRule, action.Outbound, reachedProcessNeed)
			if result.Action != adapter.PreMatchFlow {
				return adapter.PreMatchResult{Action: adapter.PreMatchBypass}
			}
			result.Action = adapter.PreMatchBypass
			return result
		case *R.RuleActionReject:
			rejectErr := action.Error(r.ctx)
			if rejectErr == nil && metadata.Network == N.NetworkICMP {
				return continueResult
			}
			if errors.Is(rejectErr, R.ErrDrop) {
				r.rememberUDPRefusal(refusalKey, &metadata, currentRuleIndex, action, refusalEpoch)
				return adapter.PreMatchResult{Action: adapter.PreMatchDrop}
			}
			r.rememberUDPRefusal(refusalKey, &metadata, currentRuleIndex, action, refusalEpoch)
			return adapter.PreMatchResult{Action: adapter.PreMatchReject}
		case *R.RuleActionHijackDNS:
			if metadata.Network != N.NetworkUDP {
				return continueResult
			}
			return adapter.PreMatchResult{Action: adapter.PreMatchHijackDNS}
		case *R.RuleActionResolve:
			resolveErr := r.actionResolve(adapter.WithContext(ctx, &metadata), &metadata, action)
			if resolveErr != nil {
				r.logger.DebugContext(ctx, "pre-match[", currentRuleIndex, "] ", currentRule, " => ", action, ": ", resolveErr)
				return adapter.PreMatchResult{Action: adapter.PreMatchReject}
			}
		default:
			return continueResult
		}
	}
	return r.preMatchFlowWithNeed(ctx, &metadata, packetDestination, nil, "", reachedProcessNeed)
}

// applyRouteOptionsMetadata applies a route action's options to the connection metadata.
//
// # Why this is one function
//
// The pre-match path and the full match path both have to apply these options, and they used to do
// it separately: pre-match applied address, port and UDP timeout, while the full path applied
// eleven fields. The difference was invisible until the Direct Fast Path started making decisions
// in pre-match, and then it became a correctness bug - the fast path judged a connection eligible
// before options such as tls_fragment, udp_connect or a network strategy had been recorded, so a
// connection the user had explicitly configured took the native path and those options were
// silently discarded.
//
// One implementation means the two paths cannot drift again: a field added here is added for both,
// and a field that pre-match needs in order to decide correctly cannot be forgotten.
//
// It must be called BEFORE any verdict is produced, because its whole purpose is to make the
// metadata the fast path inspects identical to the metadata the slow path would have seen.
// routeOptionsForAction returns the route options an action contributes to the connection
// metadata, or nil when the action contributes none.
//
// It exists because two passes decide which actions change how a connection is handled - the
// pre-match decision and the full match path - and a connection judged in pre-match is only
// equivalent to the full path if both saw the same options. They were decided in two places and
// disagreed about exactly one case:
//
//	bypass() with no outbound
//
// The full match path applied nothing, and the pre-match pass applied the action's options. The
// pre-match behaviour was the wrong one: a bypass action without an outbound routes nothing, so
// there is no route for its options to configure, and the packet destination guard already treats
// that same action as "not a decision" and keeps looking. Applying its options anyway rewrote the
// destination before the bypass verdict was computed, the verdict's own "is this still the packet's
// destination" test then failed, and the rule silently stopped bypassing while the full path
// applied nothing at all - a flow the two passes genuinely disagreed about, with no error and no
// log.
func routeOptionsForAction(action adapter.RuleAction) *R.RuleActionRouteOptions {
	switch action := action.(type) {
	case *R.RuleActionRoute:
		return &action.RuleActionRouteOptions
	case *R.RuleActionRouteOptions:
		return action
	case *R.RuleActionBypass:
		if action.Outbound == "" {
			return nil
		}
		return &action.RuleActionRouteOptions
	default:
		return nil
	}
}

// applyActionRouteOptions applies whatever route options the action contributes, and reports
// whether it contributed any.
//
// Both passes call this and nothing else applies an action's options, so the question "which
// actions change how a connection is handled" has one answer. The field-level work stays in
// applyRouteOptionsMetadata; this is only the decision of whether to do it.
func applyActionRouteOptions(metadata *adapter.InboundContext, action adapter.RuleAction) bool {
	routeOptions := routeOptionsForAction(action)
	if routeOptions == nil {
		return false
	}
	applyRouteOptionsMetadata(metadata, routeOptions)
	return true
}

// invalidateResolvedAddressEvidence drops the per-flow address evidence that belongs to the target
// the flow HAD, and reports whether there was any.
//
// # Why both lists move together
//
// Address evidence describes ONE destination. `DestinationAddresses` is the dial candidate list a
// plain `resolve` published, `MatchAddresses` is what a `match_only` resolve published for rule
// matching - two publications of the same observation, not two independent caches. When a rule
// changes the flow's destination, neither describes the flow any more:
//
//   - a stale `MatchAddresses` would let `ip_cidr` / `ip_is_private` judge the NEW target with the
//     OLD target's addresses (the same flow could be rejected or routed by a name it no longer
//     dials);
//   - a stale `DestinationAddresses` would keep dialling the old name's address for the new name.
//
// # What it deliberately does not touch
//
// Only the two address lists. `OriginDestination`, `RouteOriginalDestination`, `Domain`, the DNS
// response cache (`DNSResponse` / `NamedDNSResponses`) and the source metadata all describe
// different facts and keep their meaning across a rewrite.
func invalidateResolvedAddressEvidence(metadata *adapter.InboundContext) bool {
	hadEvidence := len(metadata.DestinationAddresses) > 0 || len(metadata.MatchAddresses) > 0
	metadata.DestinationAddresses = nil
	metadata.MatchAddresses = nil
	return hadEvidence
}

// applySniffOverride applies the legacy `override_destination` rewrite to the flow's destination and
// reports whether the destination's IDENTITY changed and whether the previous target's address
// evidence had to be dropped.
//
// The two questions are separate on purpose. A sniff that merely confirms the name the client already
// used rewrites nothing (`rewritten == metadata.Destination`), so the evidence produced for that same
// name is still valid and must not be thrown away; a sniff that replaces the target makes every
// address observation about the previous target stale. The port is preserved, which is what makes the
// comparison meaningful: only the name decides whether this is the same target.
func applySniffOverride(metadata *adapter.InboundContext) (targetChanged bool, evidenceDropped bool) {
	if !M.IsDomainName(metadata.Domain) {
		return false, false
	}
	rewritten := M.Socksaddr{
		Fqdn: metadata.Domain,
		Port: metadata.Destination.Port,
	}
	if rewritten == metadata.Destination {
		return false, false
	}
	evidenceDropped = invalidateResolvedAddressEvidence(metadata)
	metadata.Destination = rewritten
	return true, evidenceDropped
}

func applyRouteOptionsMetadata(metadata *adapter.InboundContext, routeOptions *R.RuleActionRouteOptions) {
	// The original destination is captured before any rewrite, and only the first time: it records
	// what the application asked for, which later rules must not overwrite.
	if (routeOptions.OverrideAddress.IsValid() || routeOptions.OverridePort > 0) && !metadata.RouteOriginalDestination.IsValid() {
		metadata.RouteOriginalDestination = metadata.Destination
	}
	if routeOptions.OverrideAddress.IsValid() {
		// A resolved address list belongs to the pre-rewrite destination, and so does an address
		// published for matching only: after the rewrite they describe a target this flow no longer
		// has, and leaving them would let an IP rule match the OLD destination or dial it.
		invalidateResolvedAddressEvidence(metadata)
	}
	if routeOptions.OverrideAddress.IsValid() {
		metadata.Destination = M.Socksaddr{
			Addr: routeOptions.OverrideAddress.Addr,
			Port: metadata.Destination.Port,
			Fqdn: routeOptions.OverrideAddress.Fqdn,
		}
	}
	if routeOptions.OverridePort > 0 {
		metadata.Destination = M.Socksaddr{
			Addr: metadata.Destination.Addr,
			Port: routeOptions.OverridePort,
			Fqdn: metadata.Destination.Fqdn,
		}
	}
	if routeOptions.UDPTimeout > 0 {
		metadata.UDPTimeout = routeOptions.UDPTimeout
	}
	if routeOptions.NetworkStrategy != nil {
		metadata.NetworkStrategy = routeOptions.NetworkStrategy
	}
	if len(routeOptions.NetworkType) > 0 {
		metadata.NetworkType = routeOptions.NetworkType
	}
	if len(routeOptions.FallbackNetworkType) > 0 {
		metadata.FallbackNetworkType = routeOptions.FallbackNetworkType
	}
	if routeOptions.FallbackDelay != 0 {
		metadata.FallbackDelay = routeOptions.FallbackDelay
	}
	if routeOptions.UDPDisableDomainUnmapping {
		metadata.UDPDisableDomainUnmapping = true
	}
	if routeOptions.UDPConnect {
		metadata.UDPConnect = true
	}
	if routeOptions.TLSFragment != "" {
		metadata.TLSFragment = routeOptions.TLSFragment
		metadata.TLSFragmentFallbackDelay = routeOptions.TLSFragmentFallbackDelay
	}
	if routeOptions.TLSSpoof != "" {
		metadata.TLSSpoof = routeOptions.TLSSpoof
		metadata.TLSSpoofMethod = routeOptions.TLSSpoofMethod
	}
}

// canFastBypass reports whether this connection may skip the userspace data path entirely, and if
// not, which condition refused it.
//
// # Allow-list, not deny-list
//
// Everything not explicitly proven safe is refused. The conditions below are the complete set of
// reasons a plain direct connection is equivalent to an OS connect; anything the router cannot see
// through - a sniffed domain, a rewritten destination, a tracker that must observe the flow -
// disqualifies the connection. A refusal costs one predicate call and falls through to exactly the
// behaviour that existed before, so being conservative is free.
//
// # The one condition that is about the FLOW rather than the configuration
//
// The last check delegates to the outbound, and the outbound answers for the flow it was handed.
// That distinction is the whole point of the owner's profile: a dial option only disqualifies a
// flow if the userspace path would actually apply it to that flow. Comparing configurations
// instead refused every flow through an outbound that carried a domain_resolver, including the
// literal-IP flows that never reach a resolver.
//
// # Ordering
//
// Cheapest and most selective first: type and string comparisons, then slice lengths, then the
// interface assertion, and the outbound's own check last because it is the only part that
// touches other state. This runs on every pre-match for every rule that routes to an outbound,
// so the common miss must not do real work.
//
// # Why the arguments
//
// packetDestination is the destination the TUN flow was created for, before any rule could
// rewrite it. Comparing against metadata.Destination is how an override, a FakeIP rewrite or a
// sniff override_destination is detected - the fast path may only carry a connection to the
// address the platform already put on the wire.
// # The chain condition, and the one narrow branch it has
//
// A group introduces selection, lifecycle and accounting of its own, so a chain that passes through
// one is refused - which is what keeps a flow from silently skipping a group's semantics. That
// invariant is old and it still holds for every group whose semantics would be lost.
//
// It is refined, not removed, by fastPathAuthorized. The premise of the fast_path feature is that
// the flows routed INTO a group are authorised to attempt the fast path, and such a flow
// unavoidably has the group in its chain - so without this branch the whole feature would resolve
// to a no-op on every group configuration. The branch is therefore narrow on purpose:
//
//   - the caller must have resolved an authorisation for this flow (see resolveFastPathRequest);
//   - every element in front of the leaf must be a transparent pure-selection group
//     (fastPathChainReachesLeaf), so `loadbalance` and anything else with flow semantics still
//     refuses here exactly as before;
//   - the leaf itself is then checked below by the same interface assertion and CanBypass call as
//     any other flow, so an unauthorised or non-bypassable leaf still refuses.
//
// An unauthorised group flow therefore still gets BypassRefusedOutboundChain, unchanged, and no
// other blocker in this function is touched.
// canFastBypass is the form used by callers that have no process-truth to report (tests, and any
// future caller whose flow never touched a process rule). Production goes through
// canFastBypassWithTruth from preMatchFlowWithTruth.
func (r *Router) canFastBypass(metadata *adapter.InboundContext, packetDestination M.Socksaddr, chain []adapter.Outbound, outbound adapter.Outbound, fastPathAuthorized bool) BypassVerdict {
	return r.canFastBypassWithTruth(metadata, packetDestination, chain, outbound, fastPathAuthorized, processTruth{})
}

// canFastBypassWithTruth is canFastBypass plus what the rule walk proved about the process metadata.
func (r *Router) canFastBypassWithTruth(metadata *adapter.InboundContext, packetDestination M.Socksaddr, chain []adapter.Outbound, outbound adapter.Outbound, fastPathAuthorized bool, truth processTruth) BypassVerdict {
	// v1 targets TUN only. ActionBypass is the platform handing the flow back to the OS's own
	// routing; other inbounds have no equivalent, so they keep their existing path.
	if metadata.InboundType != C.TypeTun {
		return BypassRefusedInboundType
	}

	// Only the two protocols the optimisation was reasoned about. ICMP keeps its existing flow
	// handling, and an unknown network is not this function's business.
	if metadata.Network != N.NetworkTCP && metadata.Network != N.NetworkUDP {
		return BypassRefusedNetwork
	}

	// A domain destination still needs resolution, so it cannot be bypassed.
	if metadata.Destination.IsDomain() {
		return BypassRefusedDomainDestination
	}

	// FakeIP addresses are placeholders belonging to the virtual range. Handing one to the OS
	// routing table would send it somewhere meaningless, and the mapping back to the real
	// destination is exactly the work the userspace path exists to do.
	if metadata.FakeIP {
		return BypassRefusedFakeIP
	}

	// A recovered or sniffed domain means this connection may use dual-stack recovery, which
	// lives in the dialer and would be skipped entirely. Preserving that behaviour is worth more
	// than the bypass.
	if metadata.Domain != "" {
		return BypassRefusedSniffedDomain
	}

	// A populated candidate list means resolve, recovery or candidate planning already took
	// part in this connection.
	if len(metadata.DestinationAddresses) > 0 {
		return BypassRefusedResolvedCandidates
	}

	// The destination must be exactly what the flow was created for. Any difference means a
	// rule rewrote it - override_address, override_port, a FakeIP rewrite, or a sniff that
	// replaced the target - and the rewritten destination is the one the userspace path must
	// dial.
	if metadata.Destination != packetDestination {
		return BypassRefusedDestinationRewritten
	}
	if metadata.RouteOriginalDestination.IsValid() {
		return BypassRefusedRouteOriginalDestination
	}

	// A UoT session carrying per-datagram destinations is not a fixed target; treating it as one
	// would pin the session to whichever address arrived first.
	if metadata.UoTDatagramDestinations {
		return BypassRefusedUoTDatagramDestinations
	}

	// Connected UDP has its own socket and NAT semantics that this optimisation does not
	// reproduce. Left on the existing path deliberately.
	if metadata.UDPConnect {
		return BypassRefusedUDPConnect
	}

	// Domain unmapping is performed by the userspace NAT path (splice and conn decide
	// unidirectional NAT from it). A native bypass never reaches that code, so the option would
	// be silently ignored for a connection that is not already an IP destination.
	if metadata.UDPDisableDomainUnmapping {
		return BypassRefusedUDPDomainUnmapping
	}

	// A custom UDP timeout is applied by the userspace UDP path. The native bypass has its own
	// lifetime semantics, so the two are not interchangeable.
	if metadata.UDPTimeout > 0 {
		return BypassRefusedCustomUDPTimeout
	}

	// Network selection, interface pinning and fallback are dialer behaviour that a bypass does
	// not perform.
	if metadata.NetworkStrategy != nil ||
		len(metadata.NetworkType) > 0 ||
		len(metadata.FallbackNetworkType) > 0 ||
		metadata.FallbackDelay > 0 {
		return BypassRefusedNetworkOptions
	}

	// TLS fragmentation and spoofing rewrite the handshake in the userspace path. Bypassing
	// would silently disable them.
	if metadata.TLSFragment != "" || metadata.TLSSpoof != "" {
		return BypassRefusedTLSOptions
	}

	// A tracker observes connections; a bypassed flow would simply never appear in traffic
	// statistics or the connections API. Silently losing accounting is not an acceptable
	// optimisation, so the presence of any tracker disables the fast path for now.
	if len(r.trackers) > 0 {
		return BypassRefusedTracker
	}

	// The power report is the OTHER accounting consumer, and it is installed on every userspace
	// connection rather than by configuration: a build with a recorder running counts each dial it
	// performs, and a bypassed flow never reaches that code at all. The tracker rule above is the same
	// argument with a configured tracker; leaving this one out made "silently losing accounting is not
	// an acceptable optimisation" true for one consumer and false for the other, which is how the
	// second one would have been found - by a user asking why the report undercounts traffic during a
	// session where the fast path happened to be eligible.
	//
	// It is keyed on the RECORDER, not on the manager: a build registers the manager whether or not
	// reporting is on, so the manager's presence says nothing about whether anything is being counted.
	if r.powerReport != nil && r.powerReport.Recorder() != nil {
		return BypassRefusedPowerReport
	}

	// Process metadata must have been OBTAINED, not merely absent.
	//
	// The rules above are consulted in PreMatch, which walks the whole rule set. A process rule
	// evaluated against a nil ProcessInfo does not match, so a transient lookup failure is
	// indistinguishable from "no process rule applies" - and the default direct outbound would
	// then take an irreversible bypass chosen by missing data rather than by the configuration.
	if !r.processMetadataIsProven(metadata, truth) {
		return BypassRefusedProcessMetadataUnproven
	}

	// Only a connection that resolves to exactly one outbound, with nothing in front of it - or to
	// an authorised, fully transparent logical group chain in front of a leaf. A group introduces
	// selection, lifecycle and accounting semantics of its own, and bypassing it would skip all of
	// them even when the selected outbound happens to be direct; the second branch is the single
	// exception, and it applies only to groups that assert they have no such semantics and only when
	// the configuration authorised this flow. See the doc comment above.
	if len(chain) != 1 {
		if !(fastPathAuthorized && len(chain) >= 2 && fastPathChainReachesLeaf(chain)) {
			return BypassRefusedOutboundChain
		}
	}

	// Finally, the outbound itself must declare that it would do nothing special for this flow.
	// This is the one condition the router cannot evaluate, so it is delegated rather than
	// assumed - and it is delegated with the flow, not with the configuration: a dial option the
	// flow never reaches is not a reason to refuse.
	bypassable, isBypassable := outbound.(adapter.BypassableOutbound)
	if !isBypassable {
		return BypassRefusedOutboundNotBypassable
	}
	if !bypassable.CanBypass(metadata.Network, metadata.Destination.Addr) {
		return BypassRefusedOutboundSemantics
	}
	return BypassAllowed
}

// preMatchFlow resolves the outbound for a matched rule and decides how the flow proceeds. It is the
// form for callers with no process truth to report; the production walk uses preMatchFlowWithNeed.
func (r *Router) preMatchFlow(ctx context.Context, metadata *adapter.InboundContext, packetDestination M.Socksaddr, matchedRule adapter.Rule, outboundTag string) adapter.PreMatchResult {
	return r.preMatchFlowWithTruth(ctx, metadata, packetDestination, matchedRule, outboundTag, processTruth{})
}

// preMatchFlowWithNeed derives the process truth from what the walk reached and delegates.
func (r *Router) preMatchFlowWithNeed(ctx context.Context, metadata *adapter.InboundContext, packetDestination M.Socksaddr, matchedRule adapter.Rule, outboundTag string, reached processNeed) adapter.PreMatchResult {
	return r.preMatchFlowWithTruth(ctx, metadata, packetDestination, matchedRule, outboundTag, r.processTruthFor(metadata, reached))
}

// fakeIPFlowRejectionDetail explains, for the operator, why a FakeIP flow cannot be committed to a
// flow outbound.
//
// Two different states reach the same refusal and they need different actions: a configuration with
// no resolve action has a rule missing, while one whose resolve action runs with `match_only: true`
// has the rule and chose, correctly, not to publish a dialable address. Reporting both as "a resolve
// action is required" sends the reader to add a rule they already have.
func fakeIPFlowRejectionDetail(metadata *adapter.InboundContext) string {
	if len(metadata.MatchAddresses) > 0 {
		return "the resolve action used match_only, which publishes no address to dial through"
	}
	return "a resolve action is required before routing to"
}

// preMatchFlowWithTruth is preMatchFlow with what the rule walk proved about the process metadata.
func (r *Router) preMatchFlowWithTruth(ctx context.Context, metadata *adapter.InboundContext, packetDestination M.Socksaddr, matchedRule adapter.Rule, outboundTag string, truth processTruth) adapter.PreMatchResult {
	continueResult := adapter.PreMatchResult{Action: adapter.PreMatchContinue}
	var (
		outbound adapter.Outbound
		// decisionTag is the tag the RULES named - or, on the default path, the tag of the default
		// outbound object. It has to be captured BEFORE the chain is expanded, because from then on
		// `outbound` is the LEAF (a selector member, a WireGuard endpoint) and its tag is not the
		// decision this flow made. The FakeIP candidate arbitration compares against the decision,
		// so passing the leaf tag - or worse, the empty tag of the default path - refuses every
		// legitimate candidate and turns a working flow into PreMatchReject.
		decisionTag string
	)
	if outboundTag == "" {
		outbound = r.outbound.Default()
		if outbound != nil {
			decisionTag = outbound.Tag()
		}
	} else {
		var loaded bool
		outbound, loaded = r.outbound.Outbound(outboundTag)
		if !loaded {
			return continueResult
		}
		decisionTag = outboundTag
	}
	// A preview, not a commitment: this chain decides whether the pre-match verdict can
	// bypass, and for a direct flow the verdict is discarded when the connection is
	// created and the full route resolves again. Passing false is what keeps that second
	// walk from being a second selection of the same flow.
	chain, err := resolveOutbound(outbound, metadata, metadata.Network, false)
	if err != nil {
		return continueResult
	}
	outbound = chain[len(chain)-1]

	// Direct Fast Path: a plain direct outbound with nothing special about this connection takes
	// the platform's own path instead of a userspace one.
	//
	// This sits AFTER the rule loop has decided the outbound, so rule ordering is untouched: a
	// reject, a proxy or an explicit bypass earlier in the chain has already returned, and this
	// only ever applies to a connection that a normal match settled on direct.
	//
	// It sits BEFORE the FlowOutbound branch because the whole point is to avoid creating a
	// userspace flow; discovering the flow could not be created and then backing out would
	// already have paid the cost this exists to avoid.
	//
	// On any doubt canFastBypass returns false and nothing about the previous behaviour changes.
	//
	// The authorisation is resolved from THIS flow's chain, immediately before the gate that
	// consumes it, and is passed as an argument rather than stored anywhere. That is what makes it
	// per-flow: two concurrent flows whose chains share a leaf but enter through different groups
	// resolve different values, because the value is derived from the chain and lives only for the
	// duration of this call. Nothing is written to the outbound, to the group, or to any map keyed
	// by tag.
	//
	// The whole decision runs only for a caller whose transport applies a Bypass verdict; see
	// adapter.InboundContext.ConsumesBypassVerdict. The plain TUN stack turns the verdict into the
	// same accept entry as PreMatchContinue, so for it the authorisation scan and the eligibility
	// chain cannot change where the bytes go - and are not computed at all.
	if metadata.ConsumesBypassVerdict {
		fastPathAuthorized := resolveFastPathRequest(chain, r.fastPathPolicies)
		if r.canFastBypassWithTruth(metadata, packetDestination, chain, outbound, fastPathAuthorized, truth).BypassAllowed() {
			// The message is built only when it will be emitted.
			//
			// The arguments to a debug call are evaluated before the logger decides the level is off, and
			// this one is not free: AddrString allocates and the variadic slice allocates, which measured
			// at five allocations and about 95 ns per eligible flow - more than the eligibility decision
			// itself, on exactly the flows the fast path is supposed to make cheaper.
			if r.debugLogging() {
				// The three facts are named separately because they have different owners and only
				// the last one is a claim about the data path: the group POLICY authorised the
				// attempt, the ELIGIBILITY gate allowed it, and the ENTRY that called PreMatch is the
				// one that applies the verdict natively. This line is reached only from such an
				// entry, so it never reports a decision nobody can act on.
				r.logger.DebugContext(ctx, "pre-match: implicit Direct Fast Path authorised and eligible for ",
					metadata.Network, " connection from ", metadata.Source.AddrString(), " to ", metadata.Destination,
					"; this entry applies the verdict natively")
			}
			return adapter.PreMatchResult{Action: adapter.PreMatchBypass, Outbound: outbound}
		}
	}

	flowOutbound, isFlowOutbound := outbound.(adapter.FlowOutbound)
	if !isFlowOutbound {
		return continueResult
	}
	flowAction := flowOutbound.PreMatchFlow(metadata.Network, metadata.Destination.Addr)
	if flowAction != adapter.PreMatchFlow {
		return adapter.PreMatchResult{Action: flowAction, Outbound: outbound}
	}

	// This verdict COMMITS the flow, so the choice is committed here.
	//
	// A flow port receives this result and builds the connection from it; the flow does not
	// return to this function, and for a flow-capable port it does not reach the route path
	// again either. The walk above therefore decided only that the flow CAN be given a port,
	// and this walk decides which member owns it - the only one allowed to consume a
	// balancing decision. Without it, a balancing group whose members can own a port would
	// answer every such flow with the same previewed member, because nothing ever committed.
	//
	// A committed member that cannot own a port sends the flow back to the route path, which
	// resolves once more with the same commit flag. That costs that flow one extra balancing
	// decision, and it can only happen for a group mixing port-capable and port-less members;
	// the alternative - never committing here - would leave every port-capable flow on one
	// member for the life of the group, which is the silent failure this feature exists to
	// avoid.
	committedChain, committedErr := resolveOutbound(outbound, metadata, metadata.Network, true)
	if committedErr != nil {
		return continueResult
	}
	committedOutbound := committedChain[len(committedChain)-1]
	if committedOutbound != outbound {
		committedFlowOutbound, isCommittedFlowOutbound := committedOutbound.(adapter.FlowOutbound)
		if !isCommittedFlowOutbound || committedFlowOutbound.PreMatchFlow(metadata.Network, metadata.Destination.Addr) != adapter.PreMatchFlow {
			return continueResult
		}
		outbound = committedOutbound
		flowOutbound = committedFlowOutbound
		chain = committedChain
	}
	result := adapter.PreMatchResult{Action: adapter.PreMatchFlow, Outbound: outbound}
	if metadata.Network == N.NetworkUDP {
		if metadata.UDPTimeout > 0 {
			result.UDPTimeout = metadata.UDPTimeout
		} else {
			protocol := metadata.Protocol
			if protocol == "" {
				protocol = C.PortProtocols[metadata.Destination.Port]
			}
			if protocol != "" {
				result.UDPTimeout = C.ProtocolTimeouts[protocol]
			}
		}
	}
	if metadata.Destination.IsDomain() {
		if !metadata.FakeIP {
			return continueResult
		}
		// A FakeIP candidate is about to become the destination of a real flow, so this path is one
		// of the dial decisions and must be judged like the other two (F-2). Without this, the
		// FakeIP pre-match forward was the one place a refused address still reached a flow: the
		// address chosen here never passed through route/candidate_admission.go.
		// The tag the decision named (the matched rule, or the default outbound object), never the
		// leaf the chain resolved to - see decisionTag above.
		kept := r.permittingFakeIPCandidates(metadata, decisionTag)
		if len(kept) != len(metadata.DestinationAddresses) {
			r.logger.DebugContext(ctx, "pre-match: refused ", len(metadata.DestinationAddresses)-len(kept),
				" of ", len(metadata.DestinationAddresses), " candidate(s) for fake destination ",
				metadata.Destination.Fqdn, " on outbound/", outbound.Type(), "[", outbound.Tag(), "]")
			metadata.DestinationAddresses = kept
		}
		var newDestination netip.Addr
		for _, address := range metadata.DestinationAddresses {
			if (address.Is4() || address.Is4In6()) == (packetDestination.Addr.Is4() || packetDestination.Addr.Is4In6()) {
				newDestination = address
				break
			}
		}
		if !newDestination.IsValid() {
			if len(metadata.DestinationAddresses) == 0 {
				r.logger.WarnContext(ctx, "pre-match: reject ", metadata.Network, " connection from ", metadata.Source.AddrString(), " to fake destination ", metadata.Destination.Fqdn, ": ", fakeIPFlowRejectionDetail(metadata), " outbound/", outbound.Type(), "[", outbound.Tag(), "]")
			} else {
				r.logger.DebugContext(ctx, "pre-match: reject ", metadata.Network, " connection from ", metadata.Source.AddrString(), " to fake destination ", metadata.Destination.Fqdn, ": no resolved address for this address family")
			}
			return adapter.PreMatchResult{Action: adapter.PreMatchReject}
		}
		flowAction = flowOutbound.PreMatchFlow(metadata.Network, newDestination)
		if flowAction != adapter.PreMatchFlow {
			return adapter.PreMatchResult{Action: flowAction, Outbound: outbound}
		}
		result.Destination = netip.AddrPortFrom(newDestination, metadata.Destination.Port)
	} else if metadata.Destination != packetDestination {
		result.Destination = metadata.Destination.AddrPort()
	}
	metadata.TrafficClass = resolveTrafficClass(chain, r.trafficClassPolicies)
	metadata.OutboundChain = chain
	metadataCopy := *metadata
	result.NewTracker = func() tun.FlowTracker {
		r.logger.InfoContext(ctx, "pre-match: forward ", metadataCopy.Network, " connection from ", metadataCopy.Source, " to ", metadataCopy.Destination, " via outbound/", outbound.Type(), "[", outbound.Tag(), "]")
		flowTrackers := make([]tun.FlowTracker, 0, len(r.trackers)+3)
		flowTrackers = append(flowTrackers, adapter.NewFlowLogger(ctx, r.logger, metadataCopy, outbound))
		flowInterrupter := newFlowInterrupter(chain)
		if flowInterrupter != nil {
			flowTrackers = append(flowTrackers, flowInterrupter)
		}
		// The third and least obvious data path: a flow handed straight to a tun-like endpoint never
		// becomes a conn or a packet conn, so the ledger would see nothing of it without this. The
		// setup call is the same one the other two paths make, and it is what a demand that resumed a
		// suspended tunnel is counted by before it moves its first byte.
		if slot := r.onDemandActivity(chain); slot != nil {
			flowTrackers = append(flowTrackers, newActivityFlowTracker(slot))
		}
		for _, tracker := range r.trackers {
			flowTracker := tracker.RoutedFlow(ctx, metadataCopy, matchedRule, outbound)
			if flowTracker != nil {
				flowTrackers = append(flowTrackers, flowTracker)
			}
		}
		if len(flowTrackers) == 1 {
			return flowTrackers[0]
		}
		return &multiFlowTracker{trackers: flowTrackers}
	}
	return result
}

func (r *Router) prepareMatchMetadata(ctx context.Context, metadata *adapter.InboundContext) error {
	r.searchProcessInfo(ctx, metadata)
	if r.neighborResolver != nil && metadata.SourceMACAddress == nil && metadata.Source.Addr.IsValid() {
		mac, macFound := r.neighborResolver.LookupMAC(metadata.Source.Addr)
		if macFound {
			metadata.SourceMACAddress = mac
		}
		hostname, hostnameFound := r.neighborResolver.LookupHostname(metadata.Source.Addr)
		if hostnameFound {
			metadata.SourceHostname = hostname
			if macFound {
				r.logger.InfoContext(ctx, "found neighbor: ", mac, ", hostname: ", hostname)
			} else {
				r.logger.InfoContext(ctx, "found neighbor hostname: ", hostname)
			}
		} else if macFound {
			r.logger.InfoContext(ctx, "found neighbor: ", mac)
		}
	}
	// A FakeIP destination is a placeholder this process invented, and there are four states it can be
	// in. The first two are what the original code handled; the last two are why this function changed.
	//
	//  1. the current store maps it -> rewrite to the domain it was issued for (unchanged);
	//  2. it is inside the current range with NO mapping -> refuse, before any dial (unchanged);
	//  3. it is OUTSIDE the current range, and nothing can prove this instance issued it -> an ordinary
	//     literal, byte for byte as before. A blanket refusal of the range would break real traffic: on
	//     the machine this was measured on `198.18.0.0/15` is live routed space whose resolver answers
	//     real queries, so "looks like a placeholder" is not evidence of anything;
	//  4. it is outside the current range, and the issuance ledger can PROVE this process handed it out
	//     under an earlier configuration -> refuse before any dial. The client is still holding an
	//     address whose meaning died with the configuration that issued it, and forwarding it asks a
	//     peer to reach something that does not exist.
	//
	// The address is normalised FIRST, because a 4-in-6 destination is an IPv4 address written in
	// sixteen bytes: `netip.Prefix.Contains` compares bit lengths and answers false for an IPv4 range,
	// and `netip.Addr` equality is spelling-sensitive, so `Store.Lookup` would miss as well. The
	// normalised value is also what classifies the flow below, so a mapped destination stops being
	// reported as neither family.
	destinationAddress := metadata.Destination.Addr
	if destinationAddress.Is4In6() {
		destinationAddress = destinationAddress.Unmap()
	}
	if destinationAddress.IsValid() && r.dnsTransport != nil && r.dnsTransport.FakeIP() != nil && r.dnsTransport.FakeIP().Store().Contains(destinationAddress) {
		domain, loaded := r.dnsTransport.FakeIP().Store().Lookup(destinationAddress)
		if !loaded {
			return E.New("missing fakeip record, try enable `experimental.cache_file`")
		}
		if domain != "" {
			metadata.OriginDestination = metadata.Destination
			metadata.Destination = M.Socksaddr{
				Fqdn: domain,
				Port: metadata.Destination.Port,
			}
			metadata.FakeIP = true
			r.logger.DebugContext(ctx, "found fakeip domain: ", domain)
		}
	} else if issued, interval := r.issuedFakeIPAddress(destinationAddress); issued {
		return E.New("refusing destination ", destinationAddress,
			": this instance issued it as a fakeip placeholder in ", interval,
			", and no fakeip server currently maps it back to a domain. Forwarding it would ask the ",
			"peer to reach a synthetic address that exists only inside this process")
	} else if retired, retiredRange := r.retiredFakeIPAddress(destinationAddress); retired {
		// A range this installation issued from, retired, and with no record left for this address.
		//
		// # Why this is a refusal and not an ordinary literal
		//
		// The two facts together are what make it one. The client is holding an address this Box
		// MINTED - not one it resolved from its own DNS - and the record that would say which domain it
		// stood for is gone, because the range move that retired it also reset the mapping. Forwarding
		// it asks a peer to reach a synthetic address; on the reported machine that produced four real
		// dials of 198.18.0.6/.8/.9/.20 and four five-second timeouts.
		//
		// # Why it is still proof-based, and what the proof is
		//
		// The proof is the installation's own issuance history, not the shape of the address. A range
		// becomes refuse-able only by having been CONFIGURED as a FakeIP range here and then retired, so
		// `198.18.0.0/15` on a machine that never configured it stays live routed space and crosses
		// unchanged - the positive control that forbids a blanket range guard
		// (`TestFIPLiteralWithoutIssuanceStaysReachable`).
		//
		// The ledger's cursor-bounded intervals still narrow the same range where they exist, so an
		// address past everything a generation reached keeps crossing
		// (`TestFIPLiteralBeyondTheCursorStaysReachableAfterARangeMove`). This branch is the coarse,
		// cross-process half: it covers the case where the ledger is empty because the process that
		// issued the address is gone.
		return E.New("refusing destination ", destinationAddress,
			": this instance issued fakeip placeholders from ", retiredRange,
			" in an earlier generation and has no record of this address. Forwarding it would ask the ",
			"peer to reach a synthetic address that exists only inside this process")
	} else if destinationAddress.IsValid() && metadata.Domain == "" && r.dns != nil {
		// A name the reverse cache remembers for this address is a HINT, not target identity.
		//
		// # What was wrong
		//
		// This branch wrote the cached name into metadata.Domain, i.e. into the field every domain
		// rule reads, before ANY rule was evaluated. The cache is a by-product of ordinary DNS
		// traffic this process happened to observe: it stores the canonical name from a CNAME
		// chain, it accepts a name from an unrelated owner, one address keeps only the LAST name
		// written, and an entry with lifetime zero never expires. None of that is evidence that the
		// connection now arriving was made for that name - a shared CDN address, a pool address
		// handed to two applications, or a stale entry is enough to attribute one service's traffic
		// to another service's name. The consequence was not cosmetic: the name decided which
		// outbound the flow took and what it was resolved to (see resolveLookupName, which reads
		// Domain for an IP destination), so a flow could be routed - and dialled - as a service it
		// never contacted.
		//
		// # What replaces it
		//
		// The name is recorded on ReverseMappingDomain for diagnosis only. Nothing in the router may
		// read it to match rules, to rewrite the destination, to publish dial candidates, or to
		// authorise anything. Identity comes from the two sources that are evidence: an explicit
		// target name (metadata.Domain already set by the inbound, or the destination itself being a
		// name) and an address this process ISSUED as a FakeIP placeholder - that one is handled by
		// the branch above, from the issuance record, and still recovers its domain.
		domain, loaded := r.dns.LookupReverseMapping(destinationAddress)
		if loaded {
			metadata.ReverseMappingDomain = domain
			r.logger.DebugContext(ctx, "reverse mapping suggests ", domain, " for ", destinationAddress,
				" (hint only, not target identity)")
		}
	}
	if destinationAddress.Is4() || destinationAddress.Is4In6() {
		metadata.IPVersion = 4
	} else if destinationAddress.Is6() {
		metadata.IPVersion = 6
	}
	return nil
}

// issuedFakeIPAddress asks the issuance ledger whether this PROCESS handed the address out as a
// placeholder, and reports the interval it did so from.
//
// A nil ledger answers false, and that is the boundary rather than a gap: the ledger is owned by
// whoever owns the sequence of Boxes, so the CLI, `cmd_check`, libbox and every test harness - which
// build one Box for the process and register nothing - have no cross-Box issuance memory at all.
// Without a record covering the address there is nothing to attribute it to, and guessing from the
// address alone is the blanket guard this contract forbids.
func (r *Router) issuedFakeIPAddress(address netip.Addr) (bool, adapter.FakeIPIssuanceInterval) {
	if !address.IsValid() {
		return false, adapter.FakeIPIssuanceInterval{}
	}
	ledger := service.PtrFromContext[adapter.FakeIPIssuanceLedger](r.ctx)
	if ledger == nil {
		return false, adapter.FakeIPIssuanceInterval{}
	}
	// IssuedInterval reports (interval, loaded) in the order the ledger stores it; this helper
	// reports (issued, interval), which is the order the caller branches on.
	interval, issued := ledger.IssuedInterval(address)
	return issued, interval
}

// retiredFakeIPAddress asks whether this installation issued from an interval covering the address and
// has since retired it, reporting the interval that covers it.
//
// # Why the STORE answers, and not only the ledger
//
// The ledger is one per application session and dies with the process, so it can only attribute what
// THIS process issued or saw retired. A client holds a FakeIP answer for `constant.DefaultDNSTTL`,
// which spans a daemon restart, an update or a reboot - and after one of those the ledger is empty
// while the client is still dialling what it was given. The intervals are persisted for exactly that
// window, and the store is the object that owns them.
//
// # It is the SAME kind of statement the ledger makes, not a weaker one
//
// Both are cursor-bounded: `{first issuable address, cursor}` is what a generation really handed out,
// so an address past everything it reached is not covered by either. This was a RANGE in an earlier
// version of the change, and the difference is not cosmetic - the A7b end-to-end row failed on it,
// because a range record refuses `198.18.4.200` on a range whose cursor stopped near `198.18.0.2`.
func (r *Router) retiredFakeIPAddress(address netip.Addr) (bool, adapter.FakeIPIssuanceInterval) {
	if !address.IsValid() {
		return false, adapter.FakeIPIssuanceInterval{}
	}
	var retired []adapter.FakeIPIssuanceInterval
	if r.dnsTransport != nil {
		if fakeIP := r.dnsTransport.FakeIP(); fakeIP != nil && fakeIP.Store() != nil {
			retired = fakeIP.Store().RetiredAddresses()
		}
	}
	// # Why the durable record is the fallback, not a duplicate
	//
	// Everything above needs a LIVE fakeip transport. When the current configuration has none - the
	// operator removed fake-IP, or moved it to a different range and dropped the server - nothing
	// answers, and this function used to return "not ours" for an address this installation really
	// did mint. The address was then dialled as an ordinary literal: the exact sequence the record
	// was added for, with each such dial burning a connect timeout.
	//
	// The cache file's record is the only surviving statement of that history (it is written before
	// the reset that destroys the range metadata), so it is consulted whenever the live store cannot
	// answer. When a live store CAN answer it already includes this record (Store.RetiredAddresses
	// reads its own storage), so the two are never added together.
	if len(retired) == 0 {
		retired = r.durableFakeIPRetired()
	}
	if len(retired) == 0 {
		return false, adapter.FakeIPIssuanceInterval{}
	}
	interval, covered := adapter.FakeIPRetiredCovers(retired, address)
	return covered, interval
}

// durableFakeIPRetired reads the cache file's retirement record once.
func (r *Router) durableFakeIPRetired() []adapter.FakeIPIssuanceInterval {
	r.fakeIPRetiredOnce.Do(func() {
		if r.ctx == nil {
			return
		}
		cacheFile := service.FromContext[adapter.CacheFile](r.ctx)
		if cacheFile == nil || !cacheFile.StoreFakeIP() {
			return
		}
		r.fakeIPRetiredDurable = cacheFile.FakeIPRetired()
	})
	return r.fakeIPRetiredDurable
}

func (r *Router) matchRule(
	ctx context.Context, metadata *adapter.InboundContext,
	inputConn net.Conn, inputPacketConn N.PacketConn,
) (
	selectedRule adapter.Rule, selectedRuleIndex int,
	buffers []*buf.Buffer, packetBuffers []*N.PacketBuffer, fatalErr error,
) {
	fatalErr = r.prepareMatchMetadata(ctx, metadata)
	if fatalErr != nil {
		return
	}

	// The full lookup was already done when it had to happen up front; otherwise a path rule
	// completes it when the walk reaches it.
	pathsCompleted := r.needProcessPaths
match:
	for currentRuleIndex, currentRule := range r.rules {
		metadata.ResetRuleCache()
		if !pathsCompleted && currentRuleIndex < len(r.ruleNeedsPaths) && r.ruleNeedsPaths[currentRuleIndex] {
			r.ensureProcessPaths(ctx, metadata)
			pathsCompleted = true
		}
		if !currentRule.Match(metadata) {
			continue
		}
		ruleDescription := currentRule.String()
		if ruleDescription != "" {
			r.logger.DebugContext(ctx, "match[", currentRuleIndex, "] ", currentRule, " => ", currentRule.Action())
		} else {
			r.logger.DebugContext(ctx, "match[", currentRuleIndex, "] => ", currentRule.Action())
		}
		if applyActionRouteOptions(metadata, currentRule.Action()) {
			// TODO: add nat
		}
		switch action := currentRule.Action().(type) {
		case *R.RuleActionSniff:
			newBuffer, newPacketBuffers, newErr := r.actionSniff(ctx, metadata, action, inputConn, inputPacketConn, buffers, packetBuffers)
			if newBuffer != nil {
				buffers = append(buffers, newBuffer)
			} else if len(newPacketBuffers) > 0 {
				// actionSniff returns only the datagrams it read; the caller's existing set is
				// still owned here and the new ones follow it. Appending is therefore correct.
				packetBuffers = append(packetBuffers, newPacketBuffers...)
			}
			if newErr != nil {
				fatalErr = newErr
				return
			}
		case *R.RuleActionResolve:
			fatalErr = r.actionResolve(ctx, metadata, action)
			if fatalErr != nil {
				return
			}
		}
		actionType := currentRule.Action().Type()
		if actionType == C.RuleActionTypeRoute ||
			actionType == C.RuleActionTypeReject ||
			actionType == C.RuleActionTypeHijackDNS {
			selectedRule = currentRule
			selectedRuleIndex = currentRuleIndex
			break match
		}
		if actionType == C.RuleActionTypeBypass {
			bypassAction := currentRule.Action().(*R.RuleActionBypass)
			if bypassAction.Outbound == "" {
				continue match
			}
			selectedRule = currentRule
			selectedRuleIndex = currentRuleIndex
			break match
		}
	}
	return
}

// maxSniffRounds bounds the fragmented-packet sniff loop (see actionSniff).
//
// Each round retains a 16 KiB pooled buffer and makes the QUIC fragment reassembly allocate a buffer
// sized by everything seen so far, so the loop's cost grows quadratically with rounds. A genuine
// fragmented ClientHello completes in a handful of datagrams; this ceiling exists so that input which
// never completes cannot grow the router's heap without limit.
const maxSniffRounds = 64

// packetSniffUsesKnownFakeIPDomain is the decision to stop waiting for a fragmented QUIC
// ClientHello when the FakeIP reverse mapping already supplied the domain. It is a pure helper so
// the branch can be pinned without constructing a real QUIC Initial packet: the production caller
// reaches it only on sniff.ErrNeedMoreData, with the configured sniffers empty (an explicit packet
// sniffer keeps its protocol contract), and with a domain that is already authoritative.
//
// The real FakeIP path rewrites Destination to Fqdn and sets FakeIP, leaving Domain empty; the
// sniffer writes Domain. (The reverse cache no longer writes Domain at all: since D06 its name is a
// hint on ReverseMappingDomain and never becomes identity, so it cannot and must not shorten the
// sniff wait. A FakeIP-issued address is the other source and is handled above.) Checking only
// Domain made the production
// TUN path wait for the rest of the ClientHello even though the name was known. A Fqdn without
// FakeIP is not treated as authoritative: it can be another transport's per-datagram destination.
func packetSniffUsesKnownFakeIPDomain(metadata *adapter.InboundContext, action *R.RuleActionSniff, err error) bool {
	if len(action.PacketSniffers) != 0 || !errors.Is(err, sniff.ErrNeedMoreData) {
		return false
	}
	return metadata.Domain != "" || (metadata.FakeIP && metadata.Destination.Fqdn != "")
}

func (r *Router) actionSniff(
	ctx context.Context, metadata *adapter.InboundContext, action *R.RuleActionSniff,
	inputConn net.Conn, inputPacketConn N.PacketConn, inputBuffers []*buf.Buffer, inputPacketBuffers []*N.PacketBuffer,
) (buffer *buf.Buffer, packetBuffers []*N.PacketBuffer, fatalErr error) {
	if sniff.Skip(metadata) {
		r.logger.DebugContext(ctx, "sniff skipped due to port considered as server-first")
		return
	} else if metadata.Protocol != "" {
		r.logger.DebugContext(ctx, "duplicate sniff skipped")
		return
	}
	if inputConn != nil {
		if len(action.StreamSniffers) == 0 && len(action.PacketSniffers) > 0 {
			// The configured sniffer set cannot apply to this flow's transport: a TCP stream with only
			// packet sniffers. Silently returning made this state indistinguishable from "no sniff rule
			// matched at all", which is the opposite conclusion - here the rule DID match and did nothing.
			r.logger.DebugContext(ctx, "stream sniff skipped: the configured sniffers are packet-only")
			return
		} else if slices.Equal(metadata.SnifferNames, action.SnifferNames) && metadata.SniffError != nil && !errors.Is(metadata.SniffError, sniff.ErrNeedMoreData) {
			// "stream", not "packet": this is the STREAM arm and it said "packet sniff skipped", so the one
			// line a reader uses to tell "already tried and failed" from "never ran" named the wrong
			// transport. Measured on a TCP flow whose sniff had already failed.
			r.logger.DebugContext(ctx, "stream sniff skipped due to previous error: ", metadata.SniffError)
			return
		}
		streamSniffers := action.StreamSniffers
		if len(streamSniffers) == 0 {
			streamSniffers = sniff.DefaultStreamSniffers
		}
		// A small starting buffer that grows on demand, instead of buf.NewPacket() up front.
		//
		// The old line allocated the whole packet buffer before the first byte could arrive, so a flow
		// that never sent one - a server-first peer, a slow client, a stalled handshake - held
		// buf.UDPBufferSize (16 KiB desktop, 8 KiB with_low_memory) for the whole sniff and released it
		// unused. The CEILING is unchanged: PeekStreamGrow grows only up to buf.UDPBufferSize, so a
		// payload that fills it ends the sniff with the same io.ErrShortBuffer/aggregate path as before,
		// and every byte read is still handed to the connection in order.
		//
		// The returned buffer may be a different object, because sing's Buffer is fixed-capacity and a
		// growth replaces it (common/sniff/stream_buffer.go). It is therefore reassigned here: hanging
		// on to the argument would hand the connection the small array and drop the bytes read after the
		// growth. Ownership is otherwise unchanged - on success, failure or a read error the same single
		// buffer is either handed off below or released when empty.
		sniffBuffer := sniff.NewStreamSniffBuffer()
		var err error
		sniffBuffer, err = sniff.PeekStreamGrow(
			ctx,
			metadata,
			inputConn,
			inputBuffers,
			sniffBuffer,
			buf.UDPBufferSize,
			action.Timeout,
			streamSniffers...,
		)
		metadata.SnifferNames = action.SnifferNames
		metadata.SniffError = err
		if err == nil {
			//goland:noinspection GoDeprecation
			if action.OverrideDestination {
				// Same target identity rule as the packet arm: evidence about the previous target must
				// not judge (or dial) the rewritten one.
				if _, dropped := applySniffOverride(metadata); dropped {
					r.logger.DebugContext(ctx, "sniff override to ", metadata.Domain, " dropped the address evidence of the previous target")
				}
			}
			if metadata.Domain != "" && metadata.Client != "" {
				r.logger.DebugContext(ctx, "sniffed protocol: ", metadata.Protocol, ", domain: ", metadata.Domain, ", client: ", metadata.Client)
			} else if metadata.Domain != "" {
				r.logger.DebugContext(ctx, "sniffed protocol: ", metadata.Protocol, ", domain: ", metadata.Domain)
			} else if metadata.Client != "" {
				// A protocol identity that carries a client string but no name - an SSH banner sets
				// `Client` and never `Domain`. Without this branch the client string was dropped on the STREAM
				// arm while the packet arm printed it, so the same sniff outcome was reported two ways
				// depending on the transport. Measured: `SSH-2.0-OpenSSH_8.9` produces
				// Protocol="ssh", Client="OpenSSH_8.9", Domain="" and the log said only `sniffed protocol: ssh`.
				r.logger.DebugContext(ctx, "sniffed protocol: ", metadata.Protocol, ", client: ", metadata.Client)
			} else {
				r.logger.DebugContext(ctx, "sniffed protocol: ", metadata.Protocol)
			}
		} else if errors.Is(err, sniff.ErrNeedMoreData) {
			// The sniffers asked for more bytes and the flow ended before they arrived. That is a DIFFERENT
			// fact from "no sniffer claimed this flow", and collapsing the two made the log unable to answer
			// the question it exists for: a payload that was too short is a normal protocol shape (a long
			// preface), while an unrecognised payload means the sniffer set does not cover this traffic. The
			// failure message used to fold both into one line, distinguishable only by reading "need more
			// data" out of the aggregate.
			r.logger.DebugContext(ctx, "sniff needed more data than the flow provided: ", err)
		} else {
			// The sniffers ran and none of them claimed this flow, or the read failed before one
			// could. Either way the outcome is that this connection reaches the dial layer with no
			// domain evidence - and that is exactly the fact an operator needs, because it is the
			// difference between "recovery had nothing to work with" and "recovery was skipped".
			//
			// Silence here is what made the production log's no-domain refusals unattributable. The
			// flow shows `match[0] => sniff`, then its route decision, then
			//
			//	open connection to [2409:...]:80 ... no usable ipv6 path
			//
			// with nothing between them saying whether the sniffer had looked and found nothing, or
			// had never run at all. Same defect class as the packet report that named no destination:
			// the failure path was the only one that did not speak.
			//
			// Debug rather than warn: failing to identify an unknown protocol is the normal outcome
			// for most flows a sniffer set does not cover, and warning would make the level useless.
			r.logger.DebugContext(ctx, "sniff found no protocol for this flow: ", err)
		}
		if !sniffBuffer.IsEmpty() {
			buffer = sniffBuffer
		} else {
			sniffBuffer.Release()
		}
	} else if inputPacketConn != nil {
		if len(action.PacketSniffers) == 0 && len(action.StreamSniffers) > 0 {
			// The mirror of the stream case: a packet flow with only stream sniffers configured. Reported
			// for the same reason - the rule matched, so a silent return reads as "nothing matched".
			r.logger.DebugContext(ctx, "packet sniff skipped: the configured sniffers are stream-only")
			return
		} else if slices.Equal(metadata.SnifferNames, action.SnifferNames) && metadata.SniffError != nil && !errors.Is(metadata.SniffError, sniff.ErrNeedMoreData) {
			r.logger.DebugContext(ctx, "packet sniff skipped due to previous error: ", metadata.SniffError)
			return
		}
		defer func() {
			metadata.SniffContext = nil
		}()
		quicMoreData := func() bool {
			return slices.Equal(metadata.SnifferNames, action.SnifferNames) && errors.Is(metadata.SniffError, sniff.ErrNeedMoreData)
		}
		var packetSniffers []sniff.PacketSniffer
		if len(action.PacketSniffers) > 0 {
			packetSniffers = action.PacketSniffers
		} else {
			packetSniffers = defaultPacketSniffers
		}
		sniffTimeout := C.ReadPayloadTimeout
		if action.Timeout > 0 {
			sniffTimeout = action.Timeout
		}
		// sniffDeadline, not deadline: the bufio/deadline package is used by the transport guard below.
		sniffDeadline := time.Now().Add(sniffTimeout)
		var err error
		sniffRounds := 0
		for _, packetBuffer := range inputPacketBuffers {
			if quicMoreData() {
				err = sniff.PeekPacket(
					ctx,
					metadata,
					packetBuffer.Buffer.Bytes(),
					sniff.QUICClientHello,
				)
			} else {
				err = sniff.PeekPacket(
					ctx, metadata,
					packetBuffer.Buffer.Bytes(),
					packetSniffers...,
				)
			}
			metadata.SnifferNames = action.SnifferNames
			metadata.SniffError = err
			if errors.Is(err, sniff.ErrNeedMoreData) {
				// TODO: replace with generic message when there are more multi-packet protocols
				r.logger.DebugContext(ctx, "attempt to sniff fragmented QUIC client hello")
				// A FakeIP flow already has an authoritative domain from the reverse mapping.
				// Waiting for the rest of a fragmented ClientHello cannot improve the routing
				// decision, and if the rest never arrives the flow is parked here until the read
				// deadline - holding the first QUIC datagram the application is waiting on. The
				// first datagram is in `packetBuffers` and is replayed by the caller, so the
				// handshake can proceed without this sniff. Protocol rules that need the QUIC
				// ClientHello still get it from the first datagram when it is not fragmented.
				if packetSniffUsesKnownFakeIPDomain(metadata, action, err) {
					r.logger.DebugContext(ctx, "packet sniff: fakeip domain known; not waiting for the rest of a fragmented ClientHello")
					goto finally
				}
				continue
			}
			goto finally
		}
		// A transport that declares it needs an EXTERNAL read deadline cannot be bounded here: the
		// SetReadDeadline below is a no-op error on it, the error is deliberately not treated as fatal
		// (a timeout is a normal sniff outcome), and the read would therefore park the FIRST datagram
		// for as long as the flow lives. That first datagram is already staged in `packetBuffers` and
		// is only replayed when this function returns, so the park stalls the flow, not just the
		// sniff. Measured shapes: TrustTunnel's server-side _udp2 flow reported the need while its
		// SetReadDeadline returned os.ErrInvalid (that flow now honours a real deadline - see
		// transport/trusttunnel/service_udp.go), and Trojan's and naive's inbound packet conns still
		// report it. Replay what we have instead of waiting for a datagram this layer cannot bound.
		if deadline.NeedAdditionalReadDeadline(inputPacketConn) {
			r.logger.DebugContext(ctx, "sniff needed another datagram, but this transport has no usable read deadline; replaying what was staged")
			goto finally
		}
		for len(inputPacketBuffers)+len(packetBuffers) < maxSniffPacketBuffers {
			var (
				sniffBuffer = buf.NewPacket()
				destination M.Socksaddr
				done        = make(chan struct{})
			)
			// Bound the number of rounds this loop may take.
			//
			// Every round allocates a 16 KiB packet buffer and retains it in `packetBuffers`, and
			// `sniff.QUICClientHello` allocates a fresh buffer sized by the sum of all CRYPTO
			// fragment lengths seen so far, so a peer that keeps a ClientHello fragmented keeps both
			// the retained set and the per-round allocation growing. The only exits used to be a read
			// error, a read timeout or context cancellation, and `ErrNeedMoreData` continues without
			// consulting any of them - so a flow that never stops sending fragments grows the router's
			// heap until the process dies.
			//
			// Measured before this cap: 1000/2000/4000 crafted datagrams retained 1000/2000/4000
			// buffers (+16.7 MB live at N=1000), and the per-round QUIC buffer grew from 33 KB at
			// round 1 to 1.06 MB at round 999 - 541,710,584 bytes allocated for 1,083,915 bytes of
			// input over 1000 rounds.
			//
			// The real limit is still the platform's: a genuine fragmented ClientHello completes in a
			// handful of datagrams, and a client that stalls is ended by the read deadline. This is a
			// ceiling on pathological input, not a protocol parameter.
			if sniffRounds >= maxSniffRounds {
				// Do NOT retain the buffer we just took: this round produced no verdict, and the
				// rounds already recorded are replayed by the caller.
				sniffBuffer.Release()
				r.logger.WarnContext(ctx, "sniff abandoned after ", sniffRounds, " fragmented rounds; treating as unsniffable")
				goto finally
			}
			sniffRounds++
			go func() {
				inputPacketConn.SetReadDeadline(sniffDeadline)
				destination, err = inputPacketConn.ReadPacket(sniffBuffer)
				inputPacketConn.SetReadDeadline(time.Time{})
				close(done)
			}()
			select {
			case <-done:
			case <-ctx.Done():
				inputPacketConn.Close()
				// This read still owns the packet buffer it was filling. Release it
				// once Close lets ReadPacket return; returning here without waiting
				// must not drop that buffer on the floor.
				go func() {
					<-done
					sniffBuffer.Release()
				}()
				fatalErr = ctx.Err()
				return
			}
			if err != nil {
				sniffBuffer.Release()
				if !E.IsTimeout(err) {
					fatalErr = err
					return
				}
			} else {
				if quicMoreData() {
					err = sniff.PeekPacket(
						ctx,
						metadata,
						sniffBuffer.Bytes(),
						sniff.QUICClientHello,
					)
				} else {
					err = sniff.PeekPacket(
						ctx, metadata,
						sniffBuffer.Bytes(),
						packetSniffers...,
					)
				}
				packetBuffer := N.NewPacketBuffer()
				*packetBuffer = N.PacketBuffer{
					Buffer:      sniffBuffer,
					Destination: destination,
				}
				packetBuffers = append(packetBuffers, packetBuffer)
				metadata.SnifferNames = action.SnifferNames
				metadata.SniffError = err
				if errors.Is(err, sniff.ErrNeedMoreData) {
					// TODO: replace with generic message when there are more multi-packet protocols
					r.logger.DebugContext(ctx, "attempt to sniff fragmented QUIC client hello")
					// This is the real TUN/FakeIP path: the first datagram has just been read and
					// kept for replay, and the authoritative name is in Destination.Fqdn. Waiting
					// for another datagram cannot improve routing and can park the flow until the
					// read deadline. The first loop above handles the caller-supplied-buffers shape;
					// this loop is the one the production TUN path reaches.
					if packetSniffUsesKnownFakeIPDomain(metadata, action, err) {
						r.logger.DebugContext(ctx, "packet sniff: fakeip domain known; not waiting for the rest of a fragmented ClientHello")
						goto finally
					}
					continue
				}
			}
			goto finally
		}
	finally:
		if err == nil {
			//goland:noinspection GoDeprecation
			if action.OverrideDestination {
				// The packet arm of the same rewrite. A UoT/TUN datagram whose payload revealed a name
				// gets a new target, so the previous target's address evidence is dropped here too.
				if _, dropped := applySniffOverride(metadata); dropped {
					r.logger.DebugContext(ctx, "sniff override to ", metadata.Domain, " dropped the address evidence of the previous target")
				}
			}
			if metadata.Domain != "" && metadata.Client != "" {
				r.logger.DebugContext(ctx, "sniffed packet protocol: ", metadata.Protocol, ", domain: ", metadata.Domain, ", client: ", metadata.Client)
			} else if metadata.Domain != "" {
				r.logger.DebugContext(ctx, "sniffed packet protocol: ", metadata.Protocol, ", domain: ", metadata.Domain)
			} else if metadata.Client != "" {
				r.logger.DebugContext(ctx, "sniffed packet protocol: ", metadata.Protocol, ", client: ", metadata.Client)
			} else {
				r.logger.DebugContext(ctx, "sniffed packet protocol: ", metadata.Protocol)
			}
		} else if errors.Is(err, sniff.ErrNeedMoreData) {
			// The packet flow ended while the sniffers still wanted bytes. The per-round
			// "attempt to sniff fragmented QUIC client hello" lines above show the attempts, but nothing
			// says the flow ENDED still undecided, so this state had no verdict line at all while the
			// stream arm had one. Reported at the same level and with the same wording as its stream twin
			// so the two transports read alike.
			r.logger.DebugContext(ctx, "sniff needed more data than the packet flow provided: ", err)
		} else {
			// Same reason as the stream side: a packet flow whose sniff produced nothing reaches the
			// dial layer with no domain evidence, and that has to be visible.
			r.logger.DebugContext(ctx, "sniff found no packet protocol for this flow: ", err)
		}
	}
	return
}

// actionResolve resolves a name into dial candidates.
//
// # Why a literal destination with a sniffed domain also resolves
//
// The action used to resolve only when Destination was itself a domain. In a TUN
// deployment the application has usually already resolved the name and connects to an
// address, so Destination is a literal and the action did nothing - even though sniffing
// had recovered the domain into metadata.Domain. The result was a connection with exactly
// one candidate: whichever family the application happened to pick. With a broken IPv6 path
// and a healthy IPv4 one, there was no alternative to fall back to, so Happy Eyeballs had
// nothing to race.
//
// # Destination is NOT rewritten
//
// Resolving a sniffed domain produces dial CANDIDATES. The routing decision has already
// been made, and rules such as geoip, ip_cidr, ip_version and private-IP checks are
// specified in terms of the address the client actually connected to. Replacing
// metadata.Destination with a resolved address would silently change which rules match.
// Destination therefore keeps meaning "what the client asked for" and
// DestinationAddresses means "where we may dial instead".
//
// # Two publication points, one decision
//
// `match_only: true` runs the SAME lookup with the same options and publishes the answer as
// matching evidence instead of a dial candidate; see publishResolvedAddresses.
func (r *Router) actionResolve(ctx context.Context, metadata *adapter.InboundContext, action *R.RuleActionResolve) error {
	addresses, strategy, _, err := r.lookupResolveAction(ctx, metadata, action)
	if err != nil {
		return err
	}
	if addresses == nil {
		return nil
	}
	publishResolvedAddresses(metadata, action, addresses, strategy)
	if action.MatchOnly {
		r.logger.DebugContext(ctx, "resolved [", strings.Join(F.MapToString(metadata.MatchAddresses), " "), "] for matching only")
	} else {
		r.logger.DebugContext(ctx, "resolved [", strings.Join(F.MapToString(metadata.DestinationAddresses), " "), "]")
	}
	return nil
}

// publishResolvedAddresses publishes one resolve action's answer on the flow metadata.
//
// # Why the split lives here and nowhere else
//
// The lookup, its options, its effective strategy and its error handling are IDENTICAL for both
// modes - that is what makes `match_only` a publication choice rather than a second resolver. The
// only question this function answers is which of the two per-flow lists the answer belongs to, and
// every producer (the production walk and the active diagnostic) goes through it so the two cannot
// drift into publishing different things for the same configuration.
//
//   - dial candidates (the default): the historical behaviour, unchanged. The answer is merged with
//     the literal destination the client chose so a recovery never drops an address the client can
//     demonstrably reach, and ordered by the EFFECTIVE strategy so the plan matches the resolver's.
//   - matching only: the answer is published as matching evidence and the candidate list is left
//     exactly as it was. The action must not delete candidates another legitimate action produced,
//     and it must not add this answer to them - a proxy that receives a name keeps receiving the
//     name, which is the whole point of the option.
//
// A dialling answer CLEARS the match-only list: it is the newer statement about this target, and
// keeping both would let a rule match an address the newest resolution no longer returns.
func publishResolvedAddresses(metadata *adapter.InboundContext, action *R.RuleActionResolve, addresses []netip.Addr, strategy C.DomainStrategy) {
	if action.MatchOnly {
		metadata.MatchAddresses = addresses
		return
	}
	metadata.MatchAddresses = nil
	metadata.DestinationAddresses = mergeOriginalDestination(metadata.Destination, addresses, strategy)
}

// lookupResolveAction performs one resolve action's DNS query and reports the EFFECTIVE strategy.
//
// It is the half shared by the production walk and the active diagnostic: the same server, the same
// options and the same strategy resolution, so a diagnostic reports the decision production made
// instead of re-deriving one. It returns nil addresses when the request has nothing to resolve,
// which is not an error.
//
// The strategy it returns is the EFFECTIVE one, not the raw field: the lookup honours AsIS by
// applying the router's configured default, and the planner needs the value that was actually
// applied. A router that cannot report its strategy keeps the previous behaviour, which is the safe
// default: the original's family leads.
func (r *Router) lookupResolveAction(ctx context.Context, metadata *adapter.InboundContext, action *R.RuleActionResolve) ([]netip.Addr, C.DomainStrategy, string, error) {
	lookupName := resolveLookupName(metadata)
	if lookupName == "" {
		return nil, action.Strategy, "", nil
	}

	var transport adapter.DNSTransport
	serverType := ""
	if action.Server != "" {
		var loaded bool
		transport, loaded = r.dnsTransport.Transport(action.Server)
		if !loaded {
			return nil, action.Strategy, "", E.New("DNS server not found: ", action.Server)
		}
		serverType = transport.Type()
	}
	addresses, err := r.dns.Lookup(adapter.WithContext(ctx, metadata), lookupName, adapter.DNSQueryOptions{
		Transport:              transport,
		Strategy:               action.Strategy,
		DisableCache:           action.DisableCache,
		DisableOptimisticCache: action.DisableOptimisticCache,
		RewriteTTL:             action.RewriteTTL,
		Timeout:                action.Timeout,
		ClientSubnet:           action.ClientSubnet,
	})
	if err != nil {
		return nil, action.Strategy, serverType, err
	}
	// Plan with the EFFECTIVE strategy, not the raw one.
	//
	// The lookup above honours AsIS by applying the router's configured default, and returns
	// addresses ordered accordingly. The planner has its own rule for AsIS - "keep the
	// application's own family first, because a recovery is a fallback rather than an override" -
	// and it cannot tell "the caller expressed no preference" from "the literal value AsIS
	// arrived". Handing it the raw value therefore discarded the preference the resolver had just
	// applied: a router configured for prefer_ipv6 with an IPv4 original produced an IPv4-first
	// plan.
	strategy := action.Strategy
	if strategy == C.DomainStrategyAsIS {
		if resolver, isResolver := r.dns.(adapter.DNSStrategyResolver); isResolver {
			strategy = resolver.ResolveStrategy(adapter.DNSQueryOptions{
				Transport: transport,
				Strategy:  action.Strategy,
			})
		}
	}
	return addresses, strategy, serverType, nil
}

// resolveLookupName reports which name to resolve, or empty when there is nothing to do.
//
// A domain destination is resolved directly. An IP destination is resolved through the
// sniffed domain when one was recovered, because that is the name the client actually
// wanted and it is the only source of the other address family.
func resolveLookupName(metadata *adapter.InboundContext) string {
	if metadata.Destination.IsDomain() {
		return metadata.Destination.Fqdn
	}
	if !metadata.Destination.IsIP() {
		return ""
	}
	// A protocol sentinel is not an application domain and must never be resolved.
	//
	// # How one gets here
	//
	// common/uot.Router recognises the UoT magic address, reads the session header, and then rewrites
	// the metadata: Domain keeps the magic address to record the flow's provenance, and Destination
	// becomes the real target. That target is usually a literal IP, which is the shape that makes
	// this function fall back to metadata.Domain - so without this check the resolver is asked for
	// "sp.v2.udp-over-tcp.arpa".
	//
	// The lookup cannot succeed: it is not a real name, so the query runs to its timeout and the flow
	// is abandoned before the per-datagram target policy it exists to exercise is ever consulted.
	//
	// # Why only the sentinels are excluded
	//
	// An IP destination WITH a genuine sniffed domain is a deliberate shape - 4ca74d69f added the
	// recovery so dual-stack planning can work against the real name - and excluding everything would
	// revert that fix. Only a value that is a protocol marker rather than a name learned from the
	// traffic is filtered, which is why the comparison is against the canonical constants and not
	// against a string pattern.
	switch metadata.Domain {
	case uot.MagicAddress, uot.LegacyMagicAddress:
		return ""
	}
	return validSniffedDomain(metadata.Domain)
}

// validSniffedDomain returns the domain to resolve, or empty when the sniffed value is not
// usable.
//
// The check is deliberately strict. A sniffed domain is attacker-influenced input - it is
// derived from bytes the remote peer chose - and it is about to be sent to a resolver. A
// value that is empty, over-long, contains a NUL or a space, or carries an IP literal is
// rejected rather than resolved.
func validSniffedDomain(domain string) string {
	switch {
	case domain == "":
		return ""
	case len(domain) > 253:
		return ""
	case strings.ContainsAny(domain, "\x00 \t\r\n/"):
		return ""
	}
	// A sniffed "domain" that is actually an address literal must not be resolved.
	if _, err := netip.ParseAddr(domain); err == nil {
		return ""
	}
	// A single trailing dot is the FQDN form; anything else must contain a dot to be a
	// plausible domain rather than a bare hostname fragment from a partial parse.
	trimmed := strings.TrimSuffix(domain, ".")
	if trimmed == "" || !strings.Contains(trimmed, ".") {
		return ""
	}
	for _, label := range strings.Split(trimmed, ".") {
		if label == "" || len(label) > 63 {
			return ""
		}
		for _, char := range label {
			isAlnum := (char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z') || (char >= '0' && char <= '9')
			if !isAlnum && char != '-' && char != '_' {
				return ""
			}
		}
	}
	return trimmed
}

// mergeOriginalDestination combines resolved candidates with the address the client chose,
// using the shared planner so the order published on the metadata is the order the dialer
// will use.
//
// The original is kept because the resolved set may not contain it: a CDN answering
// differently per query, a split-horizon resolver, or a cached mapping. Dropping it would
// discard a destination the client is demonstrably able to reach. It is appended within its
// own family rather than promoted, so the configured family preference survives - a recovery
// must not quietly overrule the strategy.
func mergeOriginalDestination(original M.Socksaddr, resolved []netip.Addr, strategy C.DomainStrategy) []netip.Addr {
	if !original.IsIP() {
		return resolved
	}
	return dialer.MergeOriginalDestination(original.Addr, resolved, strategy)
}
