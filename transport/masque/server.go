package masque

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	transportHTTP "github.com/sagernet/sing-box/transport/http"
	"github.com/sagernet/sing-tun"
	"github.com/sagernet/sing-tun/gtcpip/header"
	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/auth"
	"github.com/sagernet/sing/common/buf"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"

	"go4.org/netipx"
)

type ServerHandler interface {
	WriteInboundBuffers(packetBuffers []*buf.Buffer) error
	FrontHeadroom() int
	NewOutboundQueue(handler func(packetBuffers []*buf.Buffer)) *tun.OutboundQueue
}

// SessionReleaser is the optional capability a handler implements when it owns resources that belong
// to one session's inner addresses.
//
// A CONNECT-IP session's inner flows live in the userspace stack, which keys them by 4-tuple and has
// no idea which session carried them. The handler handed those connections to the router, so it is
// the only layer that can close the generation that just left; a handler that does not implement this
// keeps the previous behaviour exactly.
type SessionReleaser interface {
	ReleaseSession(addresses []netip.Addr)
}

// SessionOwner is an opaque identity for one established CONNECT-IP session.
//
// A handler uses it to associate an inner flow with the session that carried it. An address set
// is not a sufficient identity: a configured site-to-site client may also send packets whose
// source lies in a prefix the server locally granted to that identity and which the client
// advertised inside that grant. Those sources are neither in the server's address pool nor in
// the session's ADDRESS_ASSIGN list. The token is stable for the lifetime of the session and is
// never reused.
type SessionOwner struct {
	session *serverSession
	// retired is set before releaseSession removes the session's addresses/advertisements and
	// before the handler's owner-aware release scan. A flow registration checks it under the
	// flow-registry lock: a registration that already holds that lock is seen by the scan, and
	// one that arrives after the scan sees retired and is refused. Without this gate the lookup
	// (OwnerForSource) and the registration are two separate lock acquisitions and a flow can
	// be added after closeOwner has already scanned the registry.
	retired atomic.Bool
}

// Retired reports whether the owning session has started retirement. A handler must not register
// new state (flows) against a retired owner: its owner-aware release has run or is running, so
// anything registered afterwards would never be closed by it.
func (o *SessionOwner) Retired() bool {
	return o != nil && o.retired.Load()
}

func (o *SessionOwner) retire() {
	if o != nil {
		o.retired.Store(true)
	}
}

// SessionOwnerReleaser is the optional capability a handler implements when it keeps state keyed
// by the exact session identity rather than by assigned addresses alone.
type SessionOwnerReleaser interface {
	ReleaseSessionOwner(owner *SessionOwner)
}

// OwnerForSource reports the session whose inner source scope contains source.
//
// It follows the same ownership precedence as lookup() and ingress source validation: an assigned
// address belongs to the session that owns it; the server's own addresses and reserved pool
// addresses belong to no session; a source beyond those is owned only by the session whose
// locally granted site-to-site scope and effective, grant-filtered advertisement both cover it.
// The caller uses the returned token to tag an inner flow at the moment the flow is created,
// which is what lets session retirement close granted-site-to-site flows (see SessionOwnerReleaser).
func (s *Server) OwnerForSource(source netip.Addr) *SessionOwner {
	s.access.RLock()
	defer s.access.RUnlock()
	current := s.sourceOwnerLocked(source)
	if current == nil {
		return nil
	}
	return current.owner
}

// sourceOwnerLocked is the single ownership resolver shared by source validation,
// OwnerForSource, lookup and Contains. Callers hold s.access.
func (s *Server) sourceOwnerLocked(source netip.Addr) *serverSession {
	source = canonicalOwnershipAddr(source)
	if current, loaded := s.addresses[source]; loaded {
		return current
	}
	if source == s.inet4Address || source == s.inet6Address || s.isReserved(source) {
		return nil
	}
	// Address-level precedence is intentional and protocol-independent: the most recent
	// effective advertisement covering the address is its owner. lookup() then checks that
	// this owner's routes permit the requested protocol instead of falling through to an
	// older overlapping session, which could split source, return route and SessionOwner.
	for _, advertisement := range slices.Backward(s.advertisements) {
		if rangesContain(advertisement.peerRoutes, source) {
			return advertisement
		}
	}
	return nil
}

// canonicalOwnershipAddr makes IPv4-mapped IPv6 addresses compare as the IPv4
// identity they denote. Without this, ::ffff:198.18.0.3 misses the assigned
// map entry for 198.18.0.3 and could be treated as an unrelated IPv6 source by
// an overlapping IPv6 advertisement. Canonicalizing both local grants and all
// ownership lookups closes every alternate textual/wire representation.
func canonicalOwnershipAddr(address netip.Addr) netip.Addr {
	if address.Is4In6() {
		return address.Unmap()
	}
	return address
}

type ServerOptions struct {
	Context          context.Context
	Logger           logger.ContextLogger
	Path             string
	Address          []netip.Prefix
	UserAddressPools map[string][]netip.Prefix
	AdvertiseRoutes  []netip.Prefix
	// SourceGrants authorizes site-to-site source prefixes to authenticated identities.
	// The map key is the authenticated username. Without an entry here, a client has no
	// source permission beyond its assigned addresses and its ROUTE_ADVERTISEMENT is not
	// accepted as a routing or source statement. Grants are server-local policy; a client
	// advertisement can only narrow an existing grant and never create one.
	SourceGrants map[string][]netip.Prefix
	// DNSConfigurations, when non-empty, are sent to each client as a DNS_ASSIGN
	// capsule after the routes have been advertised.
	//
	// The ordering is deliberate and required: draft-ietf-masque-connect-ip-dns-06 §5
	// says implementations "need to ensure that DNS_ASSIGN capsules are not sent before
	// the corresponding ROUTE_ADVERTISEMENT capsule", because a resolver the client
	// cannot yet route through the tunnel would be reached outside it.
	DNSConfigurations []DNSConfiguration
	// PREF64Prefixes, when non-nil, are sent as a PREF64 capsule after the DNS
	// assignment. A non-nil empty slice sends an empty capsule, which INVALIDATES any
	// previously advertised prefixes rather than being a no-op -- that distinction is
	// the reason this is a slice rather than a bool plus a list.
	PREF64Prefixes []netip.Prefix
	Resolve        func(ctx context.Context, domain string) ([]netip.Addr, error)
	Handler        ServerHandler
}

type Server struct {
	ctx             context.Context
	logger          logger.ContextLogger
	template        *Template
	pools           []*addressPool
	reserved        *netipx.IPSet
	inet4Address    netip.Addr
	inet6Address    netip.Addr
	advertiseRoutes *netipx.IPSet
	sourceGrants    map[string]*netipx.IPSet
	// dnsConfigurations and pref64 are the assignment this server pushes to every
	// client, validated once at construction so a bad configuration fails at startup
	// rather than per-connection.
	dnsConfigurations []DNSConfiguration
	pref64            []netip.Prefix
	pref64Configured  bool
	resolve           func(ctx context.Context, domain string) ([]netip.Addr, error)
	handler           ServerHandler
	access            sync.RWMutex
	addresses         map[netip.Addr]*serverSession
	advertisements    []*serverSession
}

type serverSession struct {
	*session
	queue            *tun.OutboundQueue
	server           *Server
	ctx              context.Context
	owner            *SessionOwner
	user             string
	addresses        []netip.Addr
	advertisedRoutes []AddressRange
	peerRoutes       []AddressRange
}

func NewServer(options ServerOptions) (*Server, error) {
	template, err := ParseTemplate(options.Path)
	if err != nil {
		return nil, err
	}
	if len(options.Address) == 0 {
		return nil, E.New("missing address")
	}
	// The DNS assignment is validated HERE rather than when a client connects, so a
	// malformed configuration fails at startup with a clear message instead of
	// presenting as a per-session error. The same validation the client applies to a
	// received capsule is applied to what this server intends to send: a server must
	// not emit a configuration a conforming peer would have to reject.
	for index, configuration := range options.DNSConfigurations {
		if err = configuration.validate(); err != nil {
			return nil, E.Cause(err, "invalid DNS configuration ", index)
		}
	}
	for _, prefix := range options.PREF64Prefixes {
		switch prefix.Bits() {
		case 32, 40, 48, 56, 64, 96:
		default:
			return nil, E.New("invalid NAT64 prefix length: ", prefix.Bits())
		}
	}
	server := &Server{
		ctx:       options.Context,
		logger:    options.Logger,
		template:  template,
		resolve:   options.Resolve,
		handler:   options.Handler,
		addresses: make(map[netip.Addr]*serverSession),
		// A nil slice means "send nothing"; an empty non-nil slice means "send an empty
		// capsule", which invalidates previously advertised prefixes. Recording which
		// one the caller asked for is what keeps those two cases distinct.
		dnsConfigurations: options.DNSConfigurations,
		pref64:            options.PREF64Prefixes,
		pref64Configured:  options.PREF64Prefixes != nil,
	}
	var reserved netipx.IPSetBuilder
	for _, prefixes := range options.UserAddressPools {
		for _, prefix := range prefixes {
			reserved.AddPrefix(prefix)
		}
	}
	server.reserved, err = reserved.IPSet()
	if err != nil {
		return nil, E.Cause(err, "build user address pools")
	}
	var builder netipx.IPSetBuilder
	for _, address := range options.Address {
		builder.AddPrefix(address.Masked())
		if address.Addr().Is4() {
			if server.inet4Address.IsValid() {
				return nil, E.New("multiple IPv4 addresses are not supported")
			}
			server.inet4Address = address.Addr()
		} else {
			if server.inet6Address.IsValid() {
				return nil, E.New("multiple IPv6 addresses are not supported")
			}
			server.inet6Address = address.Addr()
		}
		pool, poolErr := newAddressPool(address, options.UserAddressPools, server.reserved)
		if poolErr != nil {
			return nil, poolErr
		}
		server.pools = append(server.pools, pool)
	}
	if len(options.AdvertiseRoutes) == 0 {
		builder.AddPrefix(netip.PrefixFrom(netip.IPv4Unspecified(), 0))
		builder.AddPrefix(netip.PrefixFrom(netip.IPv6Unspecified(), 0))
	}
	for _, route := range options.AdvertiseRoutes {
		builder.AddPrefix(route)
	}
	server.advertiseRoutes, err = builder.IPSet()
	if err != nil {
		return nil, E.Cause(err, "build advertised routes")
	}
	server.sourceGrants, err = buildSourceGrants(options.SourceGrants, options.Address)
	if err != nil {
		return nil, err
	}
	return server, nil
}

// buildSourceGrants validates the operator-owned site-to-site source scopes. Grants
// are exclusive between identities and may not overlap server tunnel pools: otherwise
// the same source could simultaneously name an assigned address, a server gateway,
// or a different site, and OwnerForSource/lookup could not agree on one owner.
func buildSourceGrants(grants map[string][]netip.Prefix, tunnelAddresses []netip.Prefix) (map[string]*netipx.IPSet, error) {
	if len(grants) == 0 {
		return nil, nil
	}
	type sourceGrantEntry struct {
		user   string
		prefix netip.Prefix
	}
	users := make([]string, 0, len(grants))
	for user := range grants {
		users = append(users, user)
	}
	slices.Sort(users)
	var entries []sourceGrantEntry
	for _, user := range users {
		if user == "" {
			return nil, E.New("source_grants requires an authenticated identity")
		}
		for index, prefix := range grants[user] {
			if !prefix.IsValid() || prefix != prefix.Masked() {
				return nil, E.New("source_grants[", user, "][", index, "]: expected a network prefix, got ", prefix)
			}
			if prefix.Addr().Is4In6() || (prefix.Addr().Is6() &&
				prefix.Overlaps(netip.MustParsePrefix("::ffff:0:0/96"))) {
				return nil, E.New("source_grants[", user, "][", index,
					"]: IPv4-mapped IPv6 prefixes are not allowed: ", prefix)
			}
			for _, tunnelPrefix := range tunnelAddresses {
				if prefix.Overlaps(tunnelPrefix.Masked()) {
					return nil, E.New("source_grants[", user, "][", index, "]: ", prefix,
						" overlaps the server tunnel prefix ", tunnelPrefix.Masked())
				}
			}
			entries = append(entries, sourceGrantEntry{user: user, prefix: prefix})
		}
	}
	for index := range entries {
		for earlier := 0; earlier < index; earlier++ {
			if entries[index].user == entries[earlier].user {
				continue
			}
			if entries[index].prefix.Overlaps(entries[earlier].prefix) {
				return nil, E.New("source_grants overlap between identities ",
					entries[earlier].user, " (", entries[earlier].prefix, ") and ",
					entries[index].user, " (", entries[index].prefix, ")")
			}
		}
	}
	result := make(map[string]*netipx.IPSet, len(users))
	for _, user := range users {
		if len(grants[user]) == 0 {
			continue
		}
		var builder netipx.IPSetBuilder
		for _, prefix := range grants[user] {
			builder.AddPrefix(prefix)
		}
		set, err := builder.IPSet()
		if err != nil {
			return nil, E.Cause(err, "build source_grants[", user, "]")
		}
		result[user] = set
	}
	if len(result) == 0 {
		return nil, nil
	}
	return result, nil
}

func (s *Server) NewTunnelRequest(ctx context.Context, request transportHTTP.TunnelRequest) {
	scope, matched, err := s.template.Match(request.Request().URL)
	if !matched {
		s.logger.ErrorContext(ctx, "process connection from ", request.Source(), ": unexpected path: ", request.Request().URL.Path)
		request.Reject(http.StatusNotFound, nil)
		return
	}
	if err != nil {
		s.logger.ErrorContext(ctx, E.Cause(err, "process connection from ", request.Source()))
		request.Reject(http.StatusBadRequest, nil)
		return
	}
	var builder netipx.IPSetBuilder
	switch {
	case scope.Domain != "":
		addresses, resolveErr := s.resolve(ctx, scope.Domain)
		if resolveErr != nil {
			s.logger.ErrorContext(ctx, E.Cause(resolveErr, "process connection from ", request.Source(), ": resolve ", scope.Domain))
			request.Reject(http.StatusBadGateway, http.Header{"Proxy-Status": []string{"sing-box; error=dns_error"}})
			return
		}
		for _, address := range addresses {
			builder.Add(address)
		}
		builder.Intersect(s.advertiseRoutes)
	case scope.Prefix.IsValid():
		builder.AddPrefix(scope.Prefix)
		builder.Intersect(s.advertiseRoutes)
	default:
		builder.AddSet(s.advertiseRoutes)
	}
	current := &serverSession{
		server: s,
		ctx:    ctx,
	}
	current.owner = &SessionOwner{session: current}
	current.user, _ = auth.UserFromContext[string](ctx)
	for _, pool := range s.pools {
		address, allocated := pool.allocate(current.user)
		if !allocated {
			continue
		}
		current.addresses = append(current.addresses, address)
	}
	defer s.releaseSession(current)
	if len(current.addresses) == 0 {
		s.logger.ErrorContext(ctx, "process connection from ", request.Source(), ": address pool exhausted")
		request.Reject(http.StatusServiceUnavailable, nil)
		return
	}
	var familyBuilder netipx.IPSetBuilder
	for _, address := range current.addresses {
		if address.Is4() {
			familyBuilder.AddPrefix(netip.PrefixFrom(netip.IPv4Unspecified(), 0))
		} else {
			familyBuilder.AddPrefix(netip.PrefixFrom(netip.IPv6Unspecified(), 0))
		}
	}
	families, _ := familyBuilder.IPSet()
	builder.Intersect(families)
	routeSet, err := builder.IPSet()
	if err != nil {
		s.logger.ErrorContext(ctx, E.Cause(err, "process connection from ", request.Source(), ": build routes"))
		request.Reject(http.StatusInternalServerError, nil)
		return
	}
	current.advertisedRoutes = common.Map(routeSet.Ranges(), func(it netipx.IPRange) AddressRange {
		return AddressRange{Start: it.From(), End: it.To(), Protocol: scope.Protocol}
	})
	if len(current.advertisedRoutes) == 0 {
		s.logger.ErrorContext(ctx, "process connection from ", request.Source(), ": requested target is not routable")
		request.Reject(http.StatusForbidden, nil)
		return
	}
	stream, err := request.Accept()
	if err != nil {
		s.logger.ErrorContext(ctx, E.Cause(err, "process connection from ", request.Source()))
		return
	}
	current.session = newSession(s.ctx, stream, current, s.receivedPacketHeadroom)
	current.queue = s.handler.NewOutboundQueue(func(packetBuffers []*buf.Buffer) {
		err := current.writePackets(packetBuffers)
		if err != nil {
			current.cancel(err)
		}
	})
	s.access.Lock()
	for _, address := range current.addresses {
		s.addresses[address] = current
	}
	s.access.Unlock()
	assignedAddresses := strings.Join(common.Map(current.addresses, netip.Addr.String), " ")
	if current.user != "" {
		s.logger.InfoContext(ctx, "[", current.user, "] inbound tunnel from ", request.Source(), " assigned ", assignedAddresses)
	} else {
		s.logger.InfoContext(ctx, "inbound tunnel from ", request.Source(), " assigned ", assignedAddresses)
	}
	err = current.writeCapsule(newAddressCapsule(capsuleTypeAddressAssign, current.assignedAddresses(nil)))
	if err == nil {
		err = current.writeCapsule(newRouteCapsule(current.advertisedRoutes))
	}
	// DNS_ASSIGN and PREF64 go AFTER the route advertisement, in that order.
	//
	// draft-ietf-masque-connect-ip-dns-06 §5: implementations "need to ensure that
	// DNS_ASSIGN capsules are not sent before the corresponding ROUTE_ADVERTISEMENT
	// capsule", because a resolver the client cannot route through the tunnel would be
	// reached outside it -- a cleartext leak caused by capsule ordering.
	//
	// This fork's client does not reject an early DNS_ASSIGN, and the comment here used to
	// claim it did by naming a helper that does not exist. It fails CLOSED instead:
	// compileDNSAssignment filters every resolver address through reachableForProtocol
	// (protocol/masque/dns_assignment.go), so an assignment compiled before any routes has
	// no usable resolver, lookupInner refuses the names it claims, and the assignment
	// recovers when handleRouteAdvertisement triggers a recompile. Sending the capsules out
	// of order here therefore cannot leak, but it would disable the assignment for as long
	// as the routes are missing.
	if err == nil && len(s.dnsConfigurations) > 0 {
		var dnsCapsule *buf.Buffer
		dnsCapsule, err = encodeDNSAssign(s.dnsConfigurations)
		if err == nil {
			err = current.writeCapsule(dnsCapsule)
		}
	}
	if err == nil && s.pref64Configured {
		var pref64Capsule *buf.Buffer
		pref64Capsule, err = encodePREF64(s.pref64)
		if err == nil {
			err = current.writeCapsule(pref64Capsule)
		}
	}
	if err != nil {
		current.cancel(err)
	}
	err = current.run()
	// The log level comes from sessionErrorIsExpected, which applies typed classification before
	// any generic closed/canceled test. See its doc comment for why the order matters.
	fatal := err != nil && !sessionErrorIsExpected(err)
	if fatal {
		s.logger.ErrorContext(ctx, E.Cause(err, "tunnel from ", request.Source(), " closed"))
	} else {
		s.logger.DebugContext(ctx, "tunnel from ", request.Source(), " closed")
	}
}

func (s *Server) releaseSession(current *serverSession) {
	// Publish the retirement decision before removing the session's addresses/advertisements.
	// OwnerForSource and flow registration are separate lock acquisitions; a flow that already
	// looked up this owner must be refused at registration time once this is set, and a flow
	// already in the registry is covered by the handler's release scan below.
	current.owner.retire()
	s.access.Lock()
	for _, address := range current.addresses {
		if s.addresses[address] == current {
			delete(s.addresses, address)
		}
	}
	s.advertisements = slices.DeleteFunc(s.advertisements, func(it *serverSession) bool {
		return it == current
	})
	s.access.Unlock()
	if current.queue != nil {
		current.queue.Close()
	}
	// Tell the handler which generation left BEFORE the addresses return to their pools. The
	// registry matches flows by source address, so if a pool released first, a new session could
	// receive one of these addresses and register a fresh flow that this old session's release would
	// then close. Keeping the address out of the pool until its generation's flows are released makes
	// that impossible.
	if releaser, isReleaser := s.handler.(SessionReleaser); isReleaser {
		releaser.ReleaseSession(current.addresses)
	}
	// The address set is enough for flows whose source is a server-assigned address, but a client
	// may also send from a source inside a route it advertised (or a static local address). Those
	// flows were tagged with this exact session token at creation time, so the owner-aware half
	// closes them as well. It runs before the addresses return to their pools for the same reason
	// as the address-based release above.
	if ownerReleaser, isOwnerReleaser := s.handler.(SessionOwnerReleaser); isOwnerReleaser && current.owner != nil {
		ownerReleaser.ReleaseSessionOwner(current.owner)
	}
	for _, address := range current.addresses {
		for _, pool := range s.pools {
			if pool.prefix.Contains(address) {
				pool.release(address)
			}
		}
	}
}

func (s *Server) lookup(destination netip.Addr, protocol uint8) *serverSession {
	destination = canonicalOwnershipAddr(destination)
	s.access.RLock()
	defer s.access.RUnlock()
	current, loaded := s.addresses[destination]
	if loaded {
		return current
	}
	if destination == s.inet4Address || destination == s.inet6Address || s.isReserved(destination) {
		return nil
	}
	// Select the owning session by address first, then check whether that SAME
	// session's effective routes permit this protocol. Falling through to an
	// older overlapping advertisement on a protocol miss would let source
	// validation, OwnerForSource and this return lookup disagree on the owner.
	for _, advertisement := range slices.Backward(s.advertisements) {
		covered := false
		for _, route := range advertisement.peerRoutes {
			if testRoutesContainCounter != nil {
				testRoutesContainCounter()
			}
			if !route.Contains(destination) {
				continue
			}
			covered = true
			if route.Protocol == 0 || route.Protocol == protocol || isControlProtocol(protocol) {
				return advertisement
			}
		}
		if covered {
			// This is the address owner, but it did not authorize this protocol.
			// An older advertisement cannot take over a known owner's address.
			return nil
		}
	}
	return nil
}

func (s *Server) route(source netip.Addr, destination netip.Addr, protocol uint8) *serverSession {
	target := s.lookup(destination, protocol)
	if target == nil || !target.accepts(source, protocol) {
		return nil
	}
	return target
}

func (s *Server) RouteOutbound(packet []byte) *tun.OutboundQueue {
	source, destination, protocol, valid := packetAddresses(packet)
	if !valid {
		return nil
	}
	target := s.route(source, destination, protocol)
	if target == nil {
		return nil
	}
	return target.queue
}

// Contains reports whether this server would route traffic for an address into one of its
// tunnels.
//
// It must agree with lookup() and OwnerForSource(). It uses the same sourceOwnerLocked
// resolver, so assignments, the server's own/reserved addresses, and only locally granted,
// effective advertisements follow one precedence. Unauthorized client advertisements never
// enter server.advertisements and therefore cannot extend Contains or PreferredAddress.
//
// The consequence is a routing decision, not a misdelivery: Contains() backs
// PreferredAddress, which lets a `preferred_by` rule select this outbound for a
// destination. With the guard missing, the server's own traffic is routed into a tunnel
// that then refuses it.
func (s *Server) Contains(address netip.Addr) bool {
	s.access.RLock()
	defer s.access.RUnlock()
	return s.sourceOwnerLocked(address) != nil
}

func (s *Server) isReserved(address netip.Addr) bool {
	return s.reserved != nil && s.reserved.Contains(address)
}

func (s *Server) WritePacketBuffers(packetBuffers []*buf.Buffer, forwarded bool) error {
	var (
		replies       []*buf.Buffer
		currentTarget *serverSession
	)
	currentBatch := make([]*buf.Buffer, 0, len(packetBuffers))
	for _, packetBuffer := range packetBuffers {
		source, destination, protocol, valid := packetAddresses(packetBuffer.Bytes())
		if !valid {
			packetBuffer.Release()
			continue
		}
		errorType := tun.ICMPErrorNoRoute
		target := s.route(source, destination, protocol)
		if target != nil && forwarded && !decrementHopLimit(packetBuffer.Bytes()) {
			target = nil
			errorType = tun.ICMPErrorHopLimitExceeded
		}
		if target == nil {
			reply, built := buildICMPError(packetBuffer.Bytes(), errorType, s.inet4Address, s.inet6Address, 0, s.handler.FrontHeadroom())
			if built {
				replies = append(replies, reply)
			}
			packetBuffer.Release()
			continue
		}
		if len(currentBatch) > 0 && target != currentTarget {
			currentTarget.queue.WriteBuffers(currentBatch)
			currentBatch = currentBatch[:0]
		}
		currentTarget = target
		currentBatch = append(currentBatch, packetBuffer)
	}
	if len(currentBatch) > 0 {
		currentTarget.queue.WriteBuffers(currentBatch)
	}
	if len(replies) > 0 {
		return s.handler.WriteInboundBuffers(replies)
	}
	return nil
}

func (s *Server) receivedPacketHeadroom() int {
	return max(PacketHeadroom, s.handler.FrontHeadroom())
}

func (s *Server) Close() error {
	s.access.RLock()
	sessions := make([]*serverSession, 0, len(s.addresses))
	for _, current := range s.addresses {
		sessions = append(sessions, current)
	}
	s.access.RUnlock()
	for _, current := range sessions {
		current.cancel(net.ErrClosed)
	}
	return nil
}

func (s *serverSession) accepts(source netip.Addr, protocol uint8) bool {
	source = canonicalOwnershipAddr(source)
	return isControlProtocol(protocol) || RoutesContain(s.advertisedRoutes, source, protocol)
}

// allowsIngressSource applies the ingress source policy through the same resolver
// as OwnerForSource, lookup and Contains. Only an assigned address or an address in
// this session's locally granted, currently effective route scope is allowed. Source
// and return-route ownership therefore cannot be split across overlapping clients.
func (s *serverSession) allowsIngressSource(source netip.Addr, protocol uint8) bool {
	if source.Is4In6() {
		// Ownership lookups canonicalize mapped forms for identity comparison,
		// but a mapped IPv6 packet is not an acceptable alternate wire spelling
		// of an authorized source on ingress.
		return false
	}
	s.server.access.RLock()
	defer s.server.access.RUnlock()
	if s.server.sourceOwnerLocked(source) != s {
		return false
	}
	if slices.Contains(s.addresses, source) {
		return true
	}
	return RoutesContain(s.peerRoutes, source, protocol)
}

func (s *serverSession) assignedAddresses(requests []AssignedAddress) []AssignedAddress {
	assigned := make([]AssignedAddress, 0, len(s.addresses)+len(requests))
	answered := make(map[netip.Addr]bool)
	for _, request := range requests {
		index := slices.IndexFunc(s.addresses, func(address netip.Addr) bool {
			return address.Is4() == request.Prefix.Addr().Is4() && !answered[address]
		})
		if index == -1 {
			unspecified := netip.IPv4Unspecified()
			if request.Prefix.Addr().Is6() {
				unspecified = netip.IPv6Unspecified()
			}
			assigned = append(assigned, AssignedAddress{RequestID: request.RequestID, Prefix: netip.PrefixFrom(unspecified, unspecified.BitLen())})
			continue
		}
		address := s.addresses[index]
		answered[address] = true
		assigned = append(assigned, AssignedAddress{RequestID: request.RequestID, Prefix: netip.PrefixFrom(address, address.BitLen())})
	}
	for _, address := range s.addresses {
		if !answered[address] {
			assigned = append(assigned, AssignedAddress{Prefix: netip.PrefixFrom(address, address.BitLen())})
		}
	}
	return assigned
}

// handleDNSAssign records nothing.
//
// draft-ietf-masque-connect-ip-dns-06 §3.5 is explicit that a DNS_ASSIGN capsule is
// only acted on by a peer that trusts the sender and expects configuration from it:
// "clients will trust the IP proxy and apply received DNS configuration, whereas IP
// proxies will ignore any DNS configuration sent by the client."
//
// So the server parses and validates the capsule -- giving a malformed one a clear
// protocol error instead of silence -- and then discards it, which is the same shape
// handleAddressAssign already uses for the client-sent address assignments it does not
// honour.
func (s *serverSession) handleDNSAssign(configurations []DNSConfiguration) error {
	s.server.logger.DebugContext(s.ctx, "ignoring client-sent DNS configuration (",
		len(configurations), " configurations)")
	return nil
}

// handlePREF64 records nothing, for the same reason as handleDNSAssign: a client does
// not get to configure the proxy's NAT64 prefixes.
func (s *serverSession) handlePREF64(prefixes []netip.Prefix) error {
	s.server.logger.DebugContext(s.ctx, "ignoring client-sent PREF64 (",
		len(prefixes), " prefixes)")
	return nil
}

func (s *serverSession) handleAddressAssign(addresses []AssignedAddress) error {
	return nil
}

func (s *serverSession) handleAddressRequest(addresses []AssignedAddress) error {
	return s.writeCapsule(newAddressCapsule(capsuleTypeAddressAssign, s.assignedAddresses(addresses)))
}

func (s *serverSession) handleRouteAdvertisement(routes []AddressRange) error {
	effectiveRoutes := s.server.filterAdvertisedRoutes(s.user, routes)
	s.server.access.Lock()
	s.peerRoutes = effectiveRoutes
	s.server.advertisements = slices.DeleteFunc(s.server.advertisements, func(it *serverSession) bool {
		return it == s
	})
	if len(effectiveRoutes) > 0 {
		s.server.advertisements = append(s.server.advertisements, s)
	}
	s.server.access.Unlock()
	s.server.logger.InfoContext(s.ctx, "peer advertised ", len(routes), " routes (",
		len(effectiveRoutes), " locally authorized)")
	return nil
}

// filterAdvertisedRoutes limits a client ROUTE_ADVERTISEMENT to the source
// prefixes the server locally granted to this authenticated identity. A client
// advertisement is a claim about destinations, not a source authorization: with
// no matching grant the effective result is empty. Intersecting a broader claim
// with the grant lets a site advertise a whole network while never extending its
// routing or source scope beyond the operator's policy.
func (s *Server) filterAdvertisedRoutes(user string, routes []AddressRange) []AddressRange {
	grants := s.sourceGrants[user]
	if grants == nil {
		return nil
	}
	var effective []AddressRange
	for _, route := range routes {
		var builder netipx.IPSetBuilder
		builder.AddRange(netipx.IPRangeFrom(route.Start, route.End))
		routeSet, err := builder.IPSet()
		if err != nil {
			// parseRoutes already checked each range; IPSet cannot fail for them.
			continue
		}
		var allowedBuilder netipx.IPSetBuilder
		allowedBuilder.AddSet(routeSet)
		allowedBuilder.Intersect(grants)
		allowedSet, err := allowedBuilder.IPSet()
		if err != nil {
			continue
		}
		for _, allowedRange := range allowedSet.Ranges() {
			effective = append(effective, AddressRange{
				Start:    allowedRange.From(),
				End:      allowedRange.To(),
				Protocol: route.Protocol,
			})
		}
	}
	return effective
}

func (s *serverSession) handlePacket(buffer *buf.Buffer) {
	source, destination, protocol, valid := packetAddresses(buffer.Bytes())
	if !valid {
		buffer.Release()
		return
	}
	errorType := tun.ICMPErrorNoRoute
	switch {
	case !s.allowsIngressSource(source, protocol):
		errorType = tun.ICMPErrorSourcePolicy
	case destination.IsLinkLocalUnicast() || destination.IsLinkLocalMulticast() || destination.IsInterfaceLocalMulticast():
		buffer.Release()
		return
	case !RoutesContain(s.advertisedRoutes, destination, protocol):
	default:
		target := s.server.lookup(destination, protocol)
		if target == nil && destination != s.server.inet4Address && destination != s.server.inet6Address && slices.ContainsFunc(s.server.pools, func(pool *addressPool) bool {
			return pool.prefix.Contains(destination)
		}) {
			errorType = tun.ICMPErrorAddressUnreachable
			break
		}
		if target == nil {
			err := writeInboundBuffersWithUser(s.server.handler, []*buf.Buffer{buffer}, s.user)
			if err != nil {
				s.server.logger.DebugContext(s.ctx, E.Cause(err, "write packet to device"))
			}
			return
		}
		if !target.accepts(source, protocol) {
			break
		}
		if !decrementHopLimit(buffer.Bytes()) {
			errorType = tun.ICMPErrorHopLimitExceeded
			break
		}
		target.queue.WriteBuffers([]*buf.Buffer{buffer})
		return
	}
	reply, built := buildICMPError(buffer.Bytes(), errorType, s.server.inet4Address, s.server.inet6Address, 0, transportHTTP.CapsuleHeadroom)
	buffer.Release()
	if built {
		s.queue.WriteBuffers([]*buf.Buffer{reply})
	}
}

// handlePacketTooBig reports a Packet Too Big for a packet the endpoint could not fit into
// this peer's tunnel.
//
// # Two copies, and why neither is redundant
//
// The packet that failed was handed to this session's outbound queue, so it came either
// from the endpoint's own device or from a peer-to-peer forward. In BOTH cases the IP source
// is the party that has to lower its path MTU, and the most direct way to reach that party
// is the local stack: for a locally generated packet - the common case, e.g. a TCP segment
// of a tunnelled connection - the local stack IS the source, and the error written into the
// device is what makes it retransmit with smaller segments. Upstream sing-box delivered only
// this copy. Dropping it (as an earlier revision of this function did) lets the local TCP
// source keep emitting full-MTU packets forever: every one is refused, the peer is told, and
// the peer cannot do anything with an error quoting a packet it never sent. MEASURED as
// TestMASQUEPacketTooBig hanging until its deadline with a live tunnel that never dies.
//
// The peer-directed copy is kept as well, because the endpoint's own stack is not always the
// party that can act - a peer that sized its request so that the reply cannot fit can shrink
// it - and because it is the delivery the live CONNECT-IP PTB contract pins
// (test/jiejie/reference/connect_ip_ptb_live_test.go). It is harmless to a peer that did not
// send the quoted packet: a stack only acts on an ICMP error whose quoted packet matches one
// of its own sends, so the copy is ignored rather than misattributed.
//
// # Why the peer copy is addressed, not routed
//
// buildICMPError answers the quoted packet's source, which for an endpoint-generated packet
// is the endpoint's own tunnel address. Routing that error by its destination looks up the
// ENDPOINT's address, which lookup() refuses by design because that address is the server's
// and not a client's, so no session is found. The peer copy is therefore addressed to this
// session's own assigned address and queued on this session.
func (s *serverSession) handlePacketTooBig(buffer *buf.Buffer, mtu int) {
	packet := buffer.Bytes()
	localReply, localBuilt := buildICMPError(packet, tun.ICMPErrorPacketTooBig, s.server.inet4Address, s.server.inet6Address, mtu, s.server.handler.FrontHeadroom())
	if localBuilt {
		// The oversized packet was produced by the local stack on behalf of this session, whose
		// flows are keyed by the authenticated user sing-tun received with the inbound packets.
		// Delivering the local copy anonymously would miss the named flow (lookupTCP only falls
		// back from a named key to the anonymous socket, never the other way round), so the
		// stack would never lower its MSS and the full-MTU retransmissions would be refused
		// forever - the exact TestMASQUEPacketTooBig hang this copy exists to prevent.
		err := writeInboundBuffersWithUser(s.server.handler, []*buf.Buffer{localReply}, s.user)
		if err != nil {
			s.server.logger.DebugContext(s.ctx, E.Cause(err, "write packet to device"))
		}
	}
	peerAddress := firstPeerAddress(packet, s.assignedAddresses(nil))
	if !peerAddress.IsValid() {
		// No address is assigned in the packet's family, so there is no peer to report to.
		// The local copy above has already reported it to the source, which is the only
		// party that can act on it.
		buffer.Release()
		return
	}
	reply, built := buildICMPErrorTo(packet, tun.ICMPErrorPacketTooBig, s.server.inet4Address, s.server.inet6Address, peerAddress, mtu, s.server.receivedPacketHeadroom())
	buffer.Release()
	if !built {
		return
	}
	s.queue.WriteBuffers([]*buf.Buffer{reply})
}

// firstPeerAddress returns the assigned address matching the packet's family, so an IPv4
// error is never addressed to an IPv6 peer or the reverse.
func firstPeerAddress(packet []byte, addresses []AssignedAddress) netip.Addr {
	wantIPv6 := header.IPVersion(packet) == header.IPv6Version
	for _, address := range addresses {
		candidate := address.Prefix.Addr()
		if candidate.Is6() == wantIPv6 {
			return candidate
		}
	}
	return netip.Addr{}
}

// sessionErrorIsExpected reports whether a finished tunnel ended for an expected reason.
//
// It is the single decision point for the session's log level. The order is deliberate: an error
// carrying quic-go or HTTP/3 semantics is decided by the typed classification ALONE, because the
// generic closed/canceled test would otherwise answer "closed" for a protocol violation. Only an
// error with no typed semantics falls back to the generic sentinels.
func sessionErrorIsExpected(err error) bool {
	if err == nil {
		return true
	}
	if transportHTTP.CarriesQuicSemantics(err) {
		return transportHTTP.IsExpectedH3Closure(err)
	}
	return E.IsClosedOrCanceled(err)
}
