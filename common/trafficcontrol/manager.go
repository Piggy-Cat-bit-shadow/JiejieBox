package trafficcontrol

import (
	"sync"
	"sync/atomic"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/compatible"
	"github.com/sagernet/sing/common/observable"
	"github.com/sagernet/sing/common/x/list"

	"github.com/gofrs/uuid/v5"
)

type ConnectionEventType int

const (
	ConnectionEventNew ConnectionEventType = iota
	ConnectionEventClosed
)

type ConnectionEvent struct {
	// Sequence is assigned at emission and increases by one per event.
	//
	// # Why the source counts, not the consumer
	//
	// The observable bus drops silently when a subscriber's buffer is full (`Subscriber.Emit` has
	// a default branch), so a consumer cannot see how many events it missed - it only sees that the
	// next one arrived. A per-event sequence lets the consumer measure the gap exactly, which is
	// what the platform's `dropped` counter needs; counting at the consumer without a sequence
	// would report zero forever.
	Sequence uint64
	Type     ConnectionEventType
	ID       uuid.UUID
	Metadata *TrackerMetadata
	ClosedAt time.Time
}

const closedConnectionsLimit = 1000

var (
	_ adapter.ConnectionTracker         = (*Manager)(nil)
	_ adapter.LifecycleService          = (*Manager)(nil)
	_ adapter.ConnectionHistoryReleaser = (*Manager)(nil)
)

type Manager struct {
	connections             compatible.Map[uuid.UUID, Tracker]
	closedConnectionsAccess sync.Mutex
	closedConnections       list.List[TrackerMetadata]
	closedUploadTotal       int64
	closedDownloadTotal     int64
	// closedConnectionsTotal counts every connection that actually left this manager, before the
	// bounded window above drops the record. The window length cannot be used as a total: it
	// saturates at closedConnectionsLimit.
	closedConnectionsTotal atomic.Uint64

	events *eventFanout
	// eventSequence stamps every emitted event; see ConnectionEvent.Sequence.
	eventSequence atomic.Uint64
	// eventPublish serialises "assign the sequence, publish the event".
	//
	// The increment and the channel send used to be two separate steps, so two goroutines could
	// allocate 1 and 2 and then publish 2 before 1. The subscriber then saw a descending sequence,
	// and the daemon's gap accounting read that as a real loss - a false `dropped` makes the client
	// discard a complete snapshot and resynchronise on a busy second. Holding this mutex across both
	// steps makes the delivered order the assigned order. The send itself stays non-blocking: the
	// observable bus drops on a full subscriber instead of blocking the data plane, and a dropped
	// event is exactly what a LATER sequence gap reveals.
	eventPublish sync.Mutex
}

func NewManager() *Manager {
	return &Manager{
		events: newEventFanout(),
	}
}

func (m *Manager) Name() string {
	return "traffic manager"
}

func (m *Manager) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	if stage == adapter.StartStateInitialize {
		scope.Add(m.events.close)
		// Register Clear DIRECTLY on the scope.
		//
		// cleanup.Add is finalizer-backed: the cleanup object can be collected before the scope
		// closes, and its finalizer then runs Clear at an arbitrary GC point. In the full-chain test
		// that wiped half the closed-connection window while a consumer was recovering, so the
		// recovery snapshot looked empty. The scope runs its cleanups once, in registration order,
		// which is the lifetime this belongs to.
		scope.Add(func() error {
			m.Clear()
			return nil
		})
	}
	return nil
}

func (m *Manager) SubscribeEvents() (observable.Subscription[ConnectionEvent], <-chan struct{}, error) {
	listener, err := m.events.subscribe()
	if err != nil {
		return nil, nil, err
	}
	return observable.Subscription[ConnectionEvent](listener.channel), listener.done, nil
}

// SubscribeEventsWithLoss is SubscribeEvents plus the subscription's exact drop counter.
//
// The counter is what makes a SILENT tail loss recoverable: a subscriber that fell behind learns how
// many events it never received even when no later event arrives to reveal a sequence gap. Events that
// are merely queued (not dropped) do not move it.
func (m *Manager) SubscribeEventsWithLoss() (observable.Subscription[ConnectionEvent], <-chan struct{}, func() uint64, error) {
	listener, err := m.events.subscribe()
	if err != nil {
		return nil, nil, nil, err
	}
	return observable.Subscription[ConnectionEvent](listener.channel), listener.done, listener.Dropped, nil
}

func (m *Manager) UnSubscribeEvents(subscription observable.Subscription[ConnectionEvent]) {
	m.events.unsubscribe(subscription)
}

func (m *Manager) join(tracker Tracker) {
	metadata := tracker.Metadata()
	m.connections.Store(metadata.ID, tracker)
	m.publishEvent(ConnectionEvent{
		Type:     ConnectionEventNew,
		ID:       metadata.ID,
		Metadata: metadata,
	})
}

func (m *Manager) leave(tracker Tracker) {
	metadata := tracker.Metadata()
	closedAt := time.Now()
	m.closedConnectionsAccess.Lock()
	_, loaded := m.connections.LoadAndDelete(metadata.ID)
	if !loaded {
		m.closedConnectionsAccess.Unlock()
		return
	}
	// Counted after the successful delete: a duplicate leave must not move the total, because the
	// power report differences this value across a sampling window.
	m.closedConnectionsTotal.Add(1)
	// ClosedAt is written to the COPY that goes into the closed list, never to metadata itself.
	//
	// metadata is the live tracker's own struct, and Connections hands that same pointer out.
	// Writing it here would race a reader that is still holding the pointer it got from
	// Connections - the shape the Clash API's connection list has, and one -race reports as a
	// read/write pair on ClosedAt. The value is only meaningful for a connection that has left,
	// so there is nothing to publish on the live view anyway.
	metadataCopy := closedMetadataSnapshot(metadata)
	metadataCopy.ClosedAt = closedAt
	if m.closedConnections.Len() >= closedConnectionsLimit {
		evicted := m.closedConnections.PopFront()
		m.closedUploadTotal += evicted.Upload.Load()
		m.closedDownloadTotal += evicted.Download.Load()
	}
	m.closedConnections.PushBack(metadataCopy)
	m.closedConnectionsAccess.Unlock()
	m.publishEvent(ConnectionEvent{
		Type:     ConnectionEventClosed,
		ID:       metadata.ID,
		Metadata: &metadataCopy,
		ClosedAt: closedAt,
	})
}

// closedMetadataSnapshot returns the TrackerMetadata a closed connection keeps.
//
// The live TrackerMetadata.Metadata is the flow's full adapter.InboundContext, and most of it
// belongs to the connection that is still running: OutboundChain pins the resolved outbound
// objects, DestinationAddresses/MatchAddresses pin the resolve candidate lists, DNSResponse and
// NamedDNSResponses pin the DNS message graph, and SniffContext/SnifferNames pin the sniff scratch.
// The closed window keeps up to closedConnectionsLimit entries for as long as the process lives, so
// copying that struct held the whole graph per closed connection, long after the flow was gone.
//
// The closed entry is only ever formatted, never routed: buildConnectionProto (daemon) and
// buildOOMConnection (libbox) read the scalar fields projected below, plus ID, timestamps, the
// traffic counters, Chain, Rule and the outbound identity. Dropping the rest changes no report,
// no close time, no sequence and no total; Upload/Download stay the same pointers so
// Total keeps accumulating exactly as before. The live metadata is not touched, so Connections()
// still hands out the complete flow state.
func closedMetadataSnapshot(metadata *TrackerMetadata) TrackerMetadata {
	snapshot := *metadata
	snapshot.Metadata = adapter.InboundContext{
		Inbound:     metadata.Metadata.Inbound,
		InboundType: metadata.Metadata.InboundType,
		IPVersion:   metadata.Metadata.IPVersion,
		Network:     metadata.Metadata.Network,
		Source:      metadata.Metadata.Source,
		Destination: metadata.Metadata.Destination,
		User:        metadata.Metadata.User,
		Outbound:    metadata.Metadata.Outbound,
		Protocol:    metadata.Metadata.Protocol,
		Domain:      metadata.Metadata.Domain,
		ProcessInfo: metadata.Metadata.ProcessInfo,
	}
	return snapshot
}

// publishEvent assigns the sequence and publishes the event as one step.
//
// See Manager.eventPublish: the order of the assigned sequences is the order the subscriber receives.
func (m *Manager) publishEvent(event ConnectionEvent) {
	m.eventPublish.Lock()
	event.Sequence = m.eventSequence.Add(1)
	m.events.publish(event)
	m.eventPublish.Unlock()
}

func (m *Manager) Total() (uplinkTotal int64, downlinkTotal int64) {
	m.closedConnectionsAccess.Lock()
	defer m.closedConnectionsAccess.Unlock()
	uplinkTotal = m.closedUploadTotal
	downlinkTotal = m.closedDownloadTotal
	for element := m.closedConnections.Front(); element != nil; element = element.Next() {
		uplinkTotal += element.Value.Upload.Load()
		downlinkTotal += element.Value.Download.Load()
	}
	m.connections.Range(func(_ uuid.UUID, tracker Tracker) bool {
		metadata := tracker.Metadata()
		uplinkTotal += metadata.Upload.Load()
		downlinkTotal += metadata.Download.Load()
		return true
	})
	return
}

func (m *Manager) ConnectionsLen() int {
	return m.connections.Len()
}

// ClosedConnectionsTotal is how many connections actually left this manager over its lifetime.
// It is not bounded by closedConnectionsLimit, so a report can difference it across a window.
func (m *Manager) ClosedConnectionsTotal() uint64 {
	return m.closedConnectionsTotal.Load()
}

func (m *Manager) Connections() []*TrackerMetadata {
	var connections []*TrackerMetadata
	m.connections.Range(func(_ uuid.UUID, tracker Tracker) bool {
		connections = append(connections, tracker.Metadata())
		return true
	})
	return connections
}

func (m *Manager) ClosedConnections() []*TrackerMetadata {
	m.closedConnectionsAccess.Lock()
	values := m.closedConnections.Array()
	m.closedConnectionsAccess.Unlock()
	if len(values) == 0 {
		return nil
	}
	connections := make([]*TrackerMetadata, len(values))
	for i := range values {
		connections[i] = &values[i]
	}
	return connections
}

func (m *Manager) Connection(id uuid.UUID) Tracker {
	connection, loaded := m.connections.Load(id)
	if !loaded {
		return nil
	}
	return connection
}

func (m *Manager) CloseAllConnections() {
	m.connections.Range(func(_ uuid.UUID, tracker Tracker) bool {
		tracker.Close()
		return true
	})
}

// Clear drops the retained closed-connection window.
//
// # One implementation, two triggers
//
// The scope cleanup registered in Start calls this at shutdown, and the progressive memory pass
// reaches it through TrimConnectionHistory. The two triggers share this body deliberately: the
// operation has a half that is easy to lose in a copy - folding each dropped record's counters into
// the closed totals - and a second clearing routine would eventually disagree with this one about
// it.
//
// Live connections are not history and are never touched here; the closed list is the only structure
// this owns. A trim that could drop a live connection would be a disconnect wearing a
// memory-management name.
func (m *Manager) Clear() {
	m.closedConnectionsAccess.Lock()
	defer m.closedConnectionsAccess.Unlock()
	for element := m.closedConnections.Front(); element != nil; element = element.Next() {
		m.closedUploadTotal += element.Value.Upload.Load()
		m.closedDownloadTotal += element.Value.Download.Load()
	}
	m.closedConnections.Init()
}

// TrimConnectionHistory implements adapter.ConnectionHistoryReleaser for the progressive memory
// pass.
//
// It is Clear under the name that pass uses, not a second implementation and not a second owner of
// the list: the history can only shrink through Clear, whether the trigger is shutdown or memory
// pressure.
func (m *Manager) TrimConnectionHistory() {
	m.Clear()
}
