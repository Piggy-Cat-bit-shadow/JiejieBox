package route

// A rule can refuse a QUIC connection only after sniffing the ClientHello. Its client repeats the
// connection with one fragment of that ClientHello; the fragment has no domain, so the domain rule
// cannot match the repeat. This memory keeps the refusal for the connection's four router-visible
// values and answers the repeat with the same rule action.
//
// The state belongs to the Router. It is bounded at 1024 entries and expires 30 seconds after the
// last refusal or repeat. The generation is packetGuardEpoch: a network reset or a rule-set
// publication drops old entries on the next read/write. There is no timer and no goroutine.

import (
	"context"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	R "github.com/sagernet/sing-box/route/rule"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

const (
	udpRefusalLifetime = 30 * time.Second
	udpRefusalLimit    = 1024
)

type udpRefusalKey struct {
	inbound     string
	source      netip.AddrPort
	destination netip.AddrPort
}

func newUDPRefusalKey(metadata *adapter.InboundContext) udpRefusalKey {
	return udpRefusalKey{
		inbound:     metadata.Inbound,
		source:      netip.AddrPortFrom(metadata.Source.Addr.Unmap(), metadata.Source.Port),
		destination: netip.AddrPortFrom(metadata.Destination.Addr.Unmap(), metadata.Destination.Port),
	}
}

func (k udpRefusalKey) valid() bool {
	return k.source.IsValid() && k.destination.IsValid()
}

type udpRefusalEntry struct {
	ruleIndex   int
	action      *R.RuleActionReject
	destination M.Socksaddr
	domain      string
	client      string
	processInfo *adapter.ConnectionOwner
	deadline    time.Time
}

// udpRefusalMemory is usable as its zero value. now is nil in production and may be replaced by a
// test to move time without sleeping.
type udpRefusalMemory struct {
	size         atomic.Int32
	access       sync.Mutex
	entries      map[udpRefusalKey]udpRefusalEntry
	cleaned      time.Time
	generation   uint64
	generationOK bool
	now          func() time.Time
}

func (m *udpRefusalMemory) currentTime() time.Time {
	if m.now != nil {
		return m.now()
	}
	return time.Now()
}

// advanceLocked returns false when the caller carries an epoch older than the memory has already
// installed. Such a caller must not clear, replace or roll the newer generation back.
func (m *udpRefusalMemory) advanceLocked(now time.Time, epoch uint64) bool {
	if m.entries == nil {
		m.entries = make(map[udpRefusalKey]udpRefusalEntry)
		m.cleaned = now
	}
	if m.generationOK && epoch < m.generation {
		return false
	}
	if !m.generationOK || m.generation != epoch {
		clear(m.entries)
		m.size.Store(0)
		m.generation = epoch
		m.generationOK = true
		m.cleaned = now
	}
	return true
}

func (m *udpRefusalMemory) add(key udpRefusalKey, entry udpRefusalEntry, now time.Time, epoch uint64) {
	if !key.valid() {
		return
	}
	m.access.Lock()
	defer m.access.Unlock()
	if !m.advanceLocked(now, epoch) {
		return
	}
	_, loaded := m.entries[key]
	full := !loaded && len(m.entries) >= udpRefusalLimit
	if full || now.Sub(m.cleaned) > udpRefusalLifetime {
		m.cleanLocked(now)
		if full && len(m.entries) >= udpRefusalLimit {
			m.removeNearestLocked()
		}
	}
	entry.deadline = now.Add(udpRefusalLifetime)
	m.entries[key] = entry
	m.size.Store(int32(len(m.entries)))
}

func (m *udpRefusalMemory) cleanLocked(now time.Time) {
	for key, entry := range m.entries {
		if !now.Before(entry.deadline) {
			delete(m.entries, key)
		}
	}
	m.cleaned = now
}

func (m *udpRefusalMemory) removeNearestLocked() {
	var (
		nearest  udpRefusalKey
		deadline time.Time
	)
	found := false
	for key, entry := range m.entries {
		if !found || entry.deadline.Before(deadline) {
			nearest, deadline, found = key, entry.deadline, true
		}
	}
	if found {
		delete(m.entries, nearest)
	}
}

// hit returns a live entry and moves its deadline. An expired entry or one from an older
// generation is removed.
func (m *udpRefusalMemory) hit(key udpRefusalKey, now time.Time, epoch uint64) (udpRefusalEntry, bool) {
	m.access.Lock()
	defer m.access.Unlock()
	if !m.advanceLocked(now, epoch) {
		return udpRefusalEntry{}, false
	}
	entry, loaded := m.entries[key]
	if !loaded {
		if now.Sub(m.cleaned) > udpRefusalLifetime {
			m.cleanLocked(now)
			m.size.Store(int32(len(m.entries)))
		}
		return udpRefusalEntry{}, false
	}
	if !now.Before(entry.deadline) {
		delete(m.entries, key)
		m.size.Store(int32(len(m.entries)))
		return udpRefusalEntry{}, false
	}
	entry.deadline = now.Add(udpRefusalLifetime)
	m.entries[key] = entry
	return entry, true
}

// forget removes the entry only while it is still the action the caller saw. A concurrent write of
// a newer refusal must not be dropped by an older rule's invalidation.
func (m *udpRefusalMemory) forget(key udpRefusalKey, action *R.RuleActionReject) {
	m.access.Lock()
	defer m.access.Unlock()
	entry, loaded := m.entries[key]
	if loaded && entry.action == action {
		delete(m.entries, key)
		m.size.Store(int32(len(m.entries)))
	}
}

// refusalAction returns the saved reject action only while it is still the action at the same rule
// index. Replacing the rule list in place must not make the memory answer for the new configuration.
func (r *Router) refusalAction(entry udpRefusalEntry) *R.RuleActionReject {
	if entry.ruleIndex < 0 || entry.ruleIndex >= len(r.rules) {
		return nil
	}
	action, isReject := r.rules[entry.ruleIndex].Action().(*R.RuleActionReject)
	if !isReject || action != entry.action {
		return nil
	}
	return action
}

func (r *Router) rememberUDPRefusal(key udpRefusalKey, metadata *adapter.InboundContext, ruleIndex int, action *R.RuleActionReject, epoch uint64) {
	if metadata.Network != N.NetworkUDP || metadata.Protocol != C.ProtocolQUIC || !key.valid() || action == nil ||
		action.Method == C.RuleActionRejectMethodReply {
		return
	}
	// A decision begun before a rule-set/network publication belongs to that older generation.
	// Never stamp it with the epoch that happens to be current when the match finally returns.
	if r.packetGuardEpoch.Load() != epoch {
		return
	}
	r.udpRefusals.add(key, udpRefusalEntry{
		ruleIndex:   ruleIndex,
		action:      action,
		destination: metadata.Destination,
		domain:      metadata.Domain,
		client:      metadata.Client,
		processInfo: metadata.ProcessInfo,
	}, r.udpRefusals.currentTime(), epoch)
}

func (r *Router) lookupUDPRefusal(key udpRefusalKey) (udpRefusalEntry, bool) {
	if !key.valid() || r.udpRefusals.size.Load() == 0 {
		return udpRefusalEntry{}, false
	}
	entry, loaded := r.udpRefusals.hit(key, r.udpRefusals.currentTime(), r.packetGuardEpoch.Load())
	if !loaded {
		return udpRefusalEntry{}, false
	}
	if r.refusalAction(entry) == nil {
		r.udpRefusals.forget(key, entry.action)
		return udpRefusalEntry{}, false
	}
	return entry, true
}

// repeatedUDPRefusal ends a packet session with the answer of the rule that refused its first
// attempt. It is nil for every connection the memory does not know.
func (r *Router) repeatedUDPRefusal(ctx context.Context, key udpRefusalKey, metadata *adapter.InboundContext) error {
	entry, loaded := r.lookupUDPRefusal(key)
	if !loaded {
		return nil
	}
	action := r.refusalAction(entry)
	metadata.Protocol = C.ProtocolQUIC
	metadata.Domain = entry.domain
	metadata.Client = entry.client
	metadata.Destination = entry.destination
	metadata.ProcessInfo = entry.processInfo
	if r.logger != nil {
		r.logger.DebugContext(ctx, "repeat of a refused QUIC connection, match[", entry.ruleIndex, "] ", r.rules[entry.ruleIndex], " => ", action)
	}
	return action.Error(ctx)
}
