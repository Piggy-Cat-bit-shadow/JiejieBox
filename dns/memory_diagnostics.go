package dns

import (
	"time"

	"github.com/sagernet/sing-box/adapter"
)

// reverseMappingCapacity is the fixed LRU bound of the router-level address-to-name cache.
const reverseMappingCapacity = 1024

// ReverseMappingDiagnostics is the router-level address-to-name cache, a DNS holder that is NOT
// part of the byte-budgeted exact/negative cache ledger. Entries is its real stored count, read
// without purging expired items; Capacity is its configured LRU bound. This cache records no byte
// ledger, so no byte value is invented for it. Available=false means ReverseMapping is not enabled,
// not that it holds zero entries.
type ReverseMappingDiagnostics struct {
	Available bool
	Entries   int
	Capacity  int
}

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
//   - ReverseMapping is the separate router-level address-to-name LRU. It has an exact entry count
//     and a fixed capacity, but no byte ledger; it is a different holder from Cache and the two
//     must not be added together. Available=false means the feature is off.
//
// CacheBytesAreEstimated and HistoryBytesAreEstimated mark the unit of those byte fields: both
// are owner ledgers (per-response / per-record accounted sizes), not measured heap or RSS. The
// flags are true only while the corresponding feature is available.
//
// Every read is O(1) and takes only the owners' own statistic locks. It does not query DNS, trim a
// cache, subscribe to a bus or create a history.
type MemoryDiagnostics struct {
	CapturedAt time.Time

	Cache          adapter.MemoryCacheStats
	CacheAvailable bool
	// CacheBytesAreEstimated is true when CacheAvailable: Cache.UsedBytes/PeakBytes are the
	// accounting estimates of the cache, not a measured heap.
	CacheBytesAreEstimated bool

	ReverseMapping ReverseMappingDiagnostics

	History          HistoryStats
	HistoryAvailable bool
	// HistoryBytesAreEstimated is true when HistoryAvailable: History.Bytes is the history's own
	// per-record size accounting, not a measured heap.
	HistoryBytesAreEstimated bool
	HistoryBusDropped        uint64
	HistoryUnavailableReason string
}

// MemoryDiagnostics returns the current DNS cache/history snapshot. A disabled cache or history
// stays explicitly unavailable instead of being presented as zero occupancy.
func (r *Router) MemoryDiagnostics() MemoryDiagnostics {
	now := time.Now()
	cacheStats := r.MemoryCacheStats()
	diagnostics := MemoryDiagnostics{
		CapturedAt:             now,
		Cache:                  cacheStats,
		CacheAvailable:         cacheStats.Available,
		CacheBytesAreEstimated: cacheStats.Available,
		ReverseMapping:         r.reverseMappingDiagnostics(),
	}
	historyStats, dropped, err := r.HistoryStats()
	if err != nil {
		diagnostics.HistoryUnavailableReason = err.Error()
		return diagnostics
	}
	diagnostics.History = historyStats
	diagnostics.HistoryAvailable = true
	diagnostics.HistoryBytesAreEstimated = true
	diagnostics.HistoryBusDropped = dropped
	return diagnostics
}

// reverseMappingDiagnostics reads the optional reverse-mapping cache's exact entry count. The
// cache is a thread-safe LRU whose Len takes only read locks and does not purge or expire records;
// reading the report therefore changes no cache state and starts no query.
func (r *Router) reverseMappingDiagnostics() ReverseMappingDiagnostics {
	if r == nil || r.dnsReverseMapping == nil {
		return ReverseMappingDiagnostics{}
	}
	return ReverseMappingDiagnostics{
		Available: true,
		Entries:   r.dnsReverseMapping.Len(),
		Capacity:  reverseMappingCapacity,
	}
}
