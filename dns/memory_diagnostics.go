package dns

import (
	"time"

	"github.com/sagernet/sing-box/adapter"
)

// MemoryDiagnostics is the read-only DNS accounting block for the memory report.
//
// It reuses the existing owner ledgers rather than copying them:
//
//   - Cache is the exact/negative in-memory cache ledger (limit, used, peak, entries, refused,
//     excess releases, policy/network generation). CacheAvailable=false means this configuration
//     has no in-memory cache; its zero fields are then UNKNOWN, not measured zero.
//   - History is the bounded DNS query history ledger (entries, bytes, rejected, expired, cleared).
//     HistoryAvailable=false means history is disabled or not enabled at this router; its zero
//     fields are unknown. HistoryBusDropped is the bus-side drop count, separate from the history's
//     own rejected count. History carries no policy/network generation link, so it is not
//     attributed to the cache generation.
//
// Every read is O(1) and takes only the owners' own statistic locks. It does not query DNS, trim a
// cache, subscribe to a bus or create a history.
type MemoryDiagnostics struct {
	CapturedAt time.Time

	Cache          adapter.MemoryCacheStats
	CacheAvailable bool

	History                  HistoryStats
	HistoryAvailable         bool
	HistoryBusDropped        uint64
	HistoryUnavailableReason string
}

// MemoryDiagnostics returns the current DNS cache/history snapshot. A disabled cache or history
// stays explicitly unavailable instead of being presented as zero occupancy.
func (r *Router) MemoryDiagnostics() MemoryDiagnostics {
	now := time.Now()
	cacheStats := r.MemoryCacheStats()
	diagnostics := MemoryDiagnostics{
		CapturedAt:     now,
		Cache:          cacheStats,
		CacheAvailable: cacheStats.Available,
	}
	historyStats, dropped, err := r.HistoryStats()
	if err != nil {
		diagnostics.HistoryUnavailableReason = err.Error()
		return diagnostics
	}
	diagnostics.History = historyStats
	diagnostics.HistoryAvailable = true
	diagnostics.HistoryBusDropped = dropped
	return diagnostics
}
