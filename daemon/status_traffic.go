package daemon

import (
	"fmt"
	"math"
	"runtime"

	"github.com/sagernet/sing/common/memory"
)

// statusTrafficBaseline is the traffic baseline of ONE status subscription.
//
// A traffic manager's totals are cumulative counters that belong to one running instance: they
// start from zero with it. A delta is only meaningful between two readings of the same instance,
// so a new instance's first frame is counted from zero instead of being subtracted from the
// previous instance's final total. Each subscription owns its baseline; nothing is shared between
// streams, so one subscriber closing or resetting cannot move another subscriber's baseline.
type statusTrafficBaseline struct {
	instanceID    string
	uplinkTotal   int64
	downlinkTotal int64
	valid         bool
}

// seed establishes the baseline a subscription starts from. The first frame keeps its zero
// deltas, as it always has; the first tick is measured from these totals.
func (b *statusTrafficBaseline) seed(instanceID string, uplinkTotal, downlinkTotal int64) {
	*b = statusTrafficBaseline{
		instanceID:    instanceID,
		uplinkTotal:   uplinkTotal,
		downlinkTotal: downlinkTotal,
		valid:         true,
	}
}

// observe records a status sample read from instanceID and returns the non-negative traffic
// deltas to publish.
//
// A different instance identity (including the empty identity while no instance is running)
// restarts the baseline from zero. The first frame of a new instance therefore counts its own
// totals and can never be negative because the old instance's final total was larger. A sample
// without an instance is all zero and reports zero deltas.
func (b *statusTrafficBaseline) observe(instanceID string, uplinkTotal, downlinkTotal int64) (uplink, downlink int64) {
	if !b.valid || b.instanceID != instanceID {
		b.valid = true
		b.instanceID = instanceID
		b.uplinkTotal = 0
		b.downlinkTotal = 0
	}
	uplink = statusTrafficDelta(b.uplinkTotal, uplinkTotal)
	downlink = statusTrafficDelta(b.downlinkTotal, downlinkTotal)
	b.uplinkTotal = uplinkTotal
	b.downlinkTotal = downlinkTotal
	return uplink, downlink
}

// statusTrafficDelta is the forward distance between two readings of the same counter.
//
// Totals are int64. Their modular difference keeps a counter that crosses MaxInt64 reporting the
// true positive distance through the wrap. A non-negative counter that moved backwards was reset
// inside the instance, so it is counted from zero again. A distance that does not fit an int64 is
// saturated. The result is never negative: a status frame must not report negative traffic.
func statusTrafficDelta(previous, current int64) int64 {
	delta := int64(uint64(current) - uint64(previous))
	if delta >= 0 {
		return delta
	}
	if previous >= 0 && current >= 0 {
		// The counter went backwards without wrapping: it was reset. Count this sample from
		// zero, exactly like the first sample of a new instance.
		return current
	}
	return math.MaxInt64
}

// readInstanceStatus reads the counters of one already-captured instance. It performs no
// serviceAccess lookup itself; the caller owns the identity validation around it.
func readInstanceStatus(instance *Instance) *Status {
	status := &Status{
		Memory:     memory.Total(),
		Goroutines: int32(runtime.NumGoroutine()),
	}
	if instance == nil {
		return status
	}
	if instance.connectionManager != nil {
		status.ConnectionsOut = int32(instance.connectionManager.Count())
	}
	if instance.trafficManager != nil {
		status.TrafficAvailable = true
		status.UplinkTotal, status.DownlinkTotal = instance.trafficManager.Total()
		status.ConnectionsIn = int32(instance.trafficManager.ConnectionsLen())
	}
	return status
}

// readStatusWithInstance returns a status snapshot together with the identity of the instance
// whose managers produced its fields.
//
// The instance and its identity are captured under the same serviceAccess read. The counters are
// read outside the lock, then the binding is verified again: if a replacement happened while the
// read was in flight, this sample belongs to a gone generation and is discarded (the read is
// retried), so a late old-instance result can never be delivered as, or move the baseline of,
// the new instance. The read lock is deliberately not held across the manager calls, so a slow
// status read does not block an instance replacement.
//
// The identity comes from the captured instance itself. setInstanceLocked keeps s.instanceID
// equal to instance.instanceIdentity for every published instance; taking it from the instance
// also covers test fixtures that assign the field directly, where the identity could otherwise
// look empty for two different instances. Such an identity-less fixture is keyed by its address.
func (s *StartedService) readStatusWithInstance() (*Status, string) {
	for {
		s.serviceAccess.RLock()
		nowInstance := s.instance
		publishedID := s.instanceID
		s.serviceAccess.RUnlock()
		instanceID := ""
		if nowInstance != nil {
			instanceID = nowInstance.instanceIdentity
			if instanceID == "" {
				instanceID = fmt.Sprintf("instance:%p", nowInstance)
			}
		}
		status := readInstanceStatus(nowInstance)
		s.serviceAccess.RLock()
		unchanged := s.instance == nowInstance && s.instanceID == publishedID
		s.serviceAccess.RUnlock()
		if unchanged {
			return status, instanceID
		}
	}
}
