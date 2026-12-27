package daemon

import (
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/urltest"
)

// recordNativeManualDisplay stores a native single-node manual URLTest result for display only.
// Both display layers must be ordered by the measurement's actual probe start rather than by when
// the request was created or by completion time: a later-completing older probe must not replace
// a newer result. Some early failures have no probe start, so the attempt start is the fallback.
func recordNativeManualDisplay(
	historyStorage *urltest.HistoryStorage,
	outboundTag string,
	scope urltest.MeasurementScope,
	delay uint16,
	probeStarted time.Time,
	attemptStart time.Time,
	completedAt time.Time,
	ownership urltest.EvidenceOwnership,
	success bool,
) {
	startedAt := probeStarted
	if startedAt.IsZero() {
		startedAt = attemptStart
	}
	if success {
		historyStorage.StoreDisplayHistoryOwned(outboundTag, scope, &adapter.URLTestHistory{
			Time:  startedAt,
			Delay: delay,
		}, ownership)
	}
	historyStorage.StoreDisplayResult(outboundTag, scope, delay, startedAt, completedAt, &ownership)
}
