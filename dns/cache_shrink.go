package dns

import (
	"cmp"
	"slices"
	"sync"
	"time"

	"github.com/sagernet/sing-box/adapter"
)

var _ adapter.MemoryCacheTrimmer = (*Client)(nil)

// Pressure shrink for the rebuildable DNS memory caches.
//
// # Why this exists
//
// cache_budget.go bounds how many bytes the exact and name-level negative caches may retain, but
// the bound was fixed at construction: under memory pressure there was no way to lower it and
// actually give entries back. The only alternatives were TrimExpiredCaches (drops only what the
// read path already refuses; cannot reduce a live cache) and ClearCache/Router.ClearCache (also
// clears the persistent bbolt cache, advances the policy generation, calls the platform DNS hook
// and flushes the system resolver - far more than "give back rebuildable memory").
//
// TrimMemoryCache is that missing middle step. It is deliberately memory-only:
//
//   - it lowers the SHARED exact+negative byte limit to the target (never below zero, never
//     raising it above the current value) and removes real entries through the caches' own
//     OnEvict path until the ledger's Used is at or below the target, or only protected entries
//     remain;
//   - it never advances policyGeneration/networkGeneration, never touches the persistent
//     DNSCacheStore, never calls a platform DNS hook, never cancels an in-flight exchange, and
//     never purges reverse mappings (Router.TrimMemoryCache only removes expired ones, like
//     TrimExpiredCaches does);
//   - entries the read path still serves are protected: live entries are evicted oldest-first only
//     to reach the target, and an optimistic-window stale entry is never evicted at all (it is
//     counted in ProtectedOptimistic; the target may consequently stay unreached, which the
//     receipt says with AtTarget=false and Reason=protected-optimistic).
//
// The caller restores the configured limit with RestoreMemoryCacheBudget when the pressure that
// justified the shrink has passed. The limit is otherwise sticky: new stores are admitted only up
// to the lowered target, so a concurrent refill cannot undo the shrink.
//
// # Why the client keeps a key index
//
// freelru exposes no way to enumerate entries without also purging every expired one: Keys() calls
// PurgeExpired(), and RemoveOldest on a sharded cache only inspects the shard of the zero key.
// Purging expired entries unconditionally is precisely the optimistic contract violation this file
// must avoid, so the client maintains its own insertion-order index: keys are added by the two
// store paths and removed by the single OnEvict callback (the one release path every removal -
// eviction, replacement, Remove, Purge, PurgeExpired, reader-triggered expiry - goes through).
// The index is only a key list; the authoritative values, lifetimes and recency stay in freelru.
// Reading an entry without purging uses GetWithLifetimeNoExpire, which returns lapsed entries
// instead of removing them so their state can be classified first.
//
// Lock order: cacheBudgetAccess (stores, ClearCache, both trims) -> freelru shard lock ->
// cacheKeyIndex.access (inside OnEvict). cacheKeyIndex.access is a leaf: it is never held while
// taking another lock. cacheBudgetAccess is held across a trim so a store cannot reserve between
// the Used measurement and an eviction; reserves after the trim see the lowered limit.

// indexedCacheKey is one key in the insertion-order index.
type indexedCacheKey[K comparable] struct {
	key      K
	sequence uint64
}

// cacheKeyIndex is a concurrency-safe set of the keys currently in one freelru cache, with the
// insertion sequence that lets a trim choose the oldest entries first. See the file comment.
type cacheKeyIndex[K comparable] struct {
	access sync.Mutex
	keys   map[K]uint64
}

func newCacheKeyIndex[K comparable]() *cacheKeyIndex[K] {
	return &cacheKeyIndex[K]{keys: make(map[K]uint64)}
}

func (i *cacheKeyIndex[K]) add(key K, sequence uint64) {
	if i == nil {
		return
	}
	i.access.Lock()
	i.keys[key] = sequence
	i.access.Unlock()
}

func (i *cacheKeyIndex[K]) remove(key K) {
	if i == nil {
		return
	}
	i.access.Lock()
	delete(i.keys, key)
	i.access.Unlock()
}

// snapshot returns the indexed keys ordered oldest-inserted first.
func (i *cacheKeyIndex[K]) snapshot() []indexedCacheKey[K] {
	if i == nil {
		return nil
	}
	i.access.Lock()
	entries := make([]indexedCacheKey[K], 0, len(i.keys))
	for key, sequence := range i.keys {
		entries = append(entries, indexedCacheKey[K]{key: key, sequence: sequence})
	}
	i.access.Unlock()
	slices.SortFunc(entries, func(a, b indexedCacheKey[K]) int {
		return cmp.Compare(a.sequence, b.sequence)
	})
	return entries
}

type memoryCacheEntryState uint8

const (
	memoryCacheEntryLive memoryCacheEntryState = iota
	// memoryCacheEntryExpired is past its lifetime and (for an optimistic exact entry) past its
	// optimistic window: the read path would refuse it, so it can be removed first.
	memoryCacheEntryExpired
	// memoryCacheEntryOptimistic is past expireAt but inside optimisticTimeout: loadResponse still
	// serves it (stale-while-revalidate), so a memory pass must keep it.
	memoryCacheEntryOptimistic
)

// exactEntryState applies the same predicate loadResponse uses to a lapsed exact entry.
func (c *Client) exactEntryState(expireAt time.Time, now time.Time) memoryCacheEntryState {
	// freelru stores "no lifetime" as expire == 0, which GetWithLifetimeNoExpire returns as
	// time.UnixMilli(0). The disable_expire configuration relies on this and must stay live.
	if expireAt.UnixMilli() == 0 {
		return memoryCacheEntryLive
	}
	if !now.After(expireAt) {
		return memoryCacheEntryLive
	}
	if c.optimisticTimeout > 0 && now.Before(expireAt.Add(c.optimisticTimeout)) {
		return memoryCacheEntryOptimistic
	}
	return memoryCacheEntryExpired
}

// negativeEntryExpired: the negative cache has no optimistic exception (loadNXDomain removes a
// lapsed verdict on read rather than serving it).
func negativeEntryExpired(expireAt time.Time, now time.Time) bool {
	return expireAt.UnixMilli() != 0 && now.After(expireAt)
}

func (c *Client) memoryCacheEntries() int {
	entries := 0
	if c.cache != nil {
		entries += c.cache.Len()
	}
	if c.nxdomainCache != nil {
		entries += c.nxdomainCache.Len()
	}
	return entries
}

// memoryCacheGenerations reads the injected generation accessors. It must be called WITHOUT
// cacheBudgetAccess held: the Router's network-generation accessor observes the DNS environment,
// which takes dnsEnvironmentAccess and may purge the reverse mapping. That is the normal query
// path's behaviour, but it is not something to do underneath the cache-ledger lock.
func (c *Client) memoryCacheGenerations() (policyGeneration uint64, networkGeneration uint64) {
	if c.policyGeneration != nil {
		policyGeneration = c.policyGeneration()
	}
	if c.networkGeneration != nil {
		networkGeneration = c.networkGeneration()
	}
	return
}

// TrimMemoryCache shrinks the byte-budgeted in-memory DNS caches toward targetBytes and reports
// what really happened. See adapter.MemoryCacheTrimReceipt for the fields and
// adapter.MemoryCacheTrimReason* for the outcome vocabulary.
//
// Behaviour in one paragraph: a negative target is rejected (Executed=false). With no in-memory
// cache (cache disabled, or only a persistent exact store without a negative cache) it is
// Executed=false / no-memory-cache. Otherwise the effective byte limit is lowered to
// min(currentLimit, targetBytes); if the ledger is already at or below the target the call stops
// there (within-target, zero evictions). Otherwise entries are removed - first entries already
// past their lifetime/optimistic window, then the oldest live ones across both caches by shared
// insertion sequence - until Used <= targetBytes. Optimistic-window stale entries are invisible to
// eviction: they stay, ProtectedOptimistic counts them and AtTarget may remain false. The
// persisted exact store is untouched because this path is only reached for the memory cache.
func (c *Client) TrimMemoryCache(targetBytes int64) adapter.MemoryCacheTrimReceipt {
	c.cacheBudgetAccess.Lock()
	receipt := c.trimMemoryCacheLocked(targetBytes)
	c.cacheBudgetAccess.Unlock()
	receipt.PolicyGeneration, receipt.NetworkGeneration = c.memoryCacheGenerations()
	return receipt
}

func (c *Client) trimMemoryCacheLocked(targetBytes int64) adapter.MemoryCacheTrimReceipt {
	receipt := adapter.MemoryCacheTrimReceipt{TargetBytes: targetBytes}
	if targetBytes < 0 {
		receipt.Reason = adapter.MemoryCacheTrimReasonInvalidTarget
		return receipt
	}
	if c.cacheBudget == nil || (c.cache == nil && c.nxdomainCache == nil) {
		receipt.Reason = adapter.MemoryCacheTrimReasonNoMemoryCache
		return receipt
	}
	budget := c.cacheBudget
	receipt.Executed = true
	receipt.Optimistic = c.optimisticTimeout > 0
	receipt.LimitBefore = budget.Limit()
	receipt.ConfiguredLimitBytes = budget.ConfiguredLimit()
	receipt.UsedBefore = budget.Used()
	receipt.EntriesBefore = c.memoryCacheEntries()
	if targetBytes < receipt.LimitBefore {
		budget.setLimit(targetBytes)
	}
	receipt.LimitAfter = budget.Limit()

	if receipt.UsedBefore <= targetBytes {
		receipt.UsedAfter = receipt.UsedBefore
		receipt.EntriesAfter = receipt.EntriesBefore
		receipt.AtTarget = true
		receipt.Reason = adapter.MemoryCacheTrimReasonWithinTarget
		receipt.ExcessReleases = budget.ExcessReleases()
		receipt.ProtectedOptimistic = c.countProtectedOptimisticLocked(time.Now())
		return receipt
	}

	exactCandidates := c.cacheIndex.snapshot()
	negativeCandidates := c.nxdomainCacheIndex.snapshot()
	// Two passes over the same age-ordered candidate list: dead entries first (they cost the
	// caller nothing), then live ones only if the target still demands it. The list is a snapshot
	// of keys; each candidate is verified against the live cache before it is removed, so a
	// concurrent reader that already removed it makes the Remove report false and it is not
	// counted as this call's release.
	for _, deadPass := range [2]bool{true, false} {
		if budget.Used() <= targetBytes {
			break
		}
		now := time.Now()
		candidates := mergeMemoryCacheTrimCandidates(exactCandidates, negativeCandidates)
		for index := range candidates {
			if budget.Used() <= targetBytes {
				break
			}
			candidate := &candidates[index]
			if candidate.exact != nil {
				key := *candidate.exact
				message, expireAt, loaded := c.cache.GetWithLifetimeNoExpire(key)
				if !loaded {
					c.cacheIndex.remove(key)
					continue
				}
				state := c.exactEntryState(expireAt, now)
				if deadPass {
					if state != memoryCacheEntryExpired {
						continue
					}
				} else if state == memoryCacheEntryOptimistic {
					// Still servable by contract. Leave it and count it below.
					continue
				}
				if c.cache.Remove(key) {
					receipt.EvictedEntries++
					receipt.EvictedExactEntries++
					receipt.EvictedBytes += int64(estimateDNSResponseBytes(message))
					if state == memoryCacheEntryExpired {
						receipt.EvictedExpiredEntries++
					}
				}
				continue
			}
			if candidate.negative == nil {
				continue
			}
			key := *candidate.negative
			entry, expireAt, loaded := c.nxdomainCache.GetWithLifetimeNoExpire(key)
			if !loaded {
				c.nxdomainCacheIndex.remove(key)
				continue
			}
			expired := negativeEntryExpired(expireAt, now)
			if expired != deadPass {
				continue
			}
			var believedBytes int
			if entry != nil {
				believedBytes = estimateDNSResponseBytes(entry.response)
			}
			if c.nxdomainCache.Remove(key) {
				receipt.EvictedEntries++
				receipt.EvictedNegativeEntries++
				receipt.EvictedBytes += int64(believedBytes)
				if expired {
					receipt.EvictedExpiredEntries++
				}
			}
		}
	}

	receipt.EntriesAfter = c.memoryCacheEntries()
	receipt.UsedAfter = budget.Used()
	receipt.AtTarget = receipt.UsedAfter <= targetBytes
	receipt.ExcessReleases = budget.ExcessReleases()
	receipt.ProtectedOptimistic = c.countProtectedOptimisticLocked(time.Now())
	switch {
	case receipt.AtTarget && receipt.EvictedEntries > 0:
		receipt.Reason = adapter.MemoryCacheTrimReasonTargetReached
	case receipt.AtTarget:
		// Concurrent readers may have released entries so that Used fell even though this call's
		// own Remove calls all reported the entry already gone. Nothing was evicted by this call
		// and the ledger is at target: report the hit truthfully rather than claiming a release.
		receipt.Reason = adapter.MemoryCacheTrimReasonWithinTarget
	case receipt.ProtectedOptimistic > 0:
		receipt.Reason = adapter.MemoryCacheTrimReasonProtectedOptimistic
	default:
		receipt.Reason = adapter.MemoryCacheTrimReasonTargetUnreached
	}
	return receipt
}

type memoryCacheTrimCandidate struct {
	sequence uint64
	exact    *dnsCacheKey
	negative *nxdomainCacheKey
}

func mergeMemoryCacheTrimCandidates(exact []indexedCacheKey[dnsCacheKey], negative []indexedCacheKey[nxdomainCacheKey]) []memoryCacheTrimCandidate {
	candidates := make([]memoryCacheTrimCandidate, 0, len(exact)+len(negative))
	for index := range exact {
		candidates = append(candidates, memoryCacheTrimCandidate{sequence: exact[index].sequence, exact: &exact[index].key})
	}
	for index := range negative {
		candidates = append(candidates, memoryCacheTrimCandidate{sequence: negative[index].sequence, negative: &negative[index].key})
	}
	slices.SortFunc(candidates, func(a, b memoryCacheTrimCandidate) int {
		return cmp.Compare(a.sequence, b.sequence)
	})
	return candidates
}

// countProtectedOptimisticLocked reports how many optimistic-window stale exact entries remain.
// The caller holds cacheBudgetAccess; the reads use the non-expiring lookup so they cannot
// accidentally purge the very entries being protected.
func (c *Client) countProtectedOptimisticLocked(now time.Time) int {
	if c.optimisticTimeout <= 0 || c.cache == nil {
		return 0
	}
	protected := 0
	for _, entry := range c.cacheIndex.snapshot() {
		_, expireAt, loaded := c.cache.GetWithLifetimeNoExpire(entry.key)
		if !loaded {
			c.cacheIndex.remove(entry.key)
			continue
		}
		if c.exactEntryState(expireAt, now) == memoryCacheEntryOptimistic {
			protected++
		}
	}
	return protected
}

// trimDeadExactOptimistic is the optimistic branch of TrimExpiredCaches: it removes only exact
// entries that are past expireAt AND past expireAt+optimisticTimeout - the same condition under
// which loadResponse would remove them on read. Entries inside the window are still served and
// are left alone. Without this branch the whole exact cache was skipped whenever optimistic was
// on, so an old-environment entry that is never read again stayed charged forever.
func (c *Client) trimDeadExactOptimistic() int {
	if c.cache == nil || c.optimisticTimeout <= 0 {
		return 0
	}
	c.cacheBudgetAccess.Lock()
	defer c.cacheBudgetAccess.Unlock()
	now := time.Now()
	trimmed := 0
	for _, entry := range c.cacheIndex.snapshot() {
		_, expireAt, loaded := c.cache.GetWithLifetimeNoExpire(entry.key)
		if !loaded {
			c.cacheIndex.remove(entry.key)
			continue
		}
		if c.exactEntryState(expireAt, now) != memoryCacheEntryExpired {
			continue
		}
		if c.cache.Remove(entry.key) {
			trimmed++
		}
	}
	return trimmed
}

// RestoreMemoryCacheBudget returns the effective byte limit to the configured maximum after a
// trim. It evicts nothing and never raises the limit above the configured value.
func (c *Client) RestoreMemoryCacheBudget() adapter.MemoryCacheTrimReceipt {
	c.cacheBudgetAccess.Lock()
	receipt := c.restoreMemoryCacheBudgetLocked()
	c.cacheBudgetAccess.Unlock()
	receipt.PolicyGeneration, receipt.NetworkGeneration = c.memoryCacheGenerations()
	return receipt
}

func (c *Client) restoreMemoryCacheBudgetLocked() adapter.MemoryCacheTrimReceipt {
	receipt := adapter.MemoryCacheTrimReceipt{}
	if c.cacheBudget == nil || (c.cache == nil && c.nxdomainCache == nil) {
		receipt.Reason = adapter.MemoryCacheTrimReasonNoMemoryCache
		return receipt
	}
	budget := c.cacheBudget
	receipt.Executed = true
	receipt.Optimistic = c.optimisticTimeout > 0
	receipt.LimitBefore = budget.Limit()
	receipt.ConfiguredLimitBytes = budget.ConfiguredLimit()
	receipt.TargetBytes = receipt.ConfiguredLimitBytes
	receipt.UsedBefore = budget.Used()
	receipt.EntriesBefore = c.memoryCacheEntries()
	budget.restoreLimit()
	receipt.LimitAfter = budget.Limit()
	receipt.UsedAfter = receipt.UsedBefore
	receipt.EntriesAfter = receipt.EntriesBefore
	receipt.AtTarget = receipt.UsedAfter <= receipt.ConfiguredLimitBytes
	receipt.ExcessReleases = budget.ExcessReleases()
	receipt.Reason = adapter.MemoryCacheTrimReasonRestored
	return receipt
}

// MemoryCacheStats returns a read-only snapshot of the in-memory cache ledger. It is intended for
// a scheduler that wants the pre-decision state without performing an action.
func (c *Client) MemoryCacheStats() adapter.MemoryCacheStats {
	c.cacheBudgetAccess.Lock()
	stats := adapter.MemoryCacheStats{
		Available:  c.cache != nil || c.nxdomainCache != nil,
		Optimistic: c.optimisticTimeout > 0,
	}
	if c.cache != nil {
		stats.ExactEntries = c.cache.Len()
	}
	if c.nxdomainCache != nil {
		stats.NegativeEntries = c.nxdomainCache.Len()
	}
	if c.cacheBudget != nil {
		stats.LimitBytes = c.cacheBudget.Limit()
		stats.ConfiguredLimitBytes = c.cacheBudget.ConfiguredLimit()
		stats.UsedBytes = c.cacheBudget.Used()
		stats.PeakBytes = c.cacheBudget.Peak()
		stats.Refused = c.cacheBudget.Refused()
		stats.ExcessReleases = c.cacheBudget.ExcessReleases()
	}
	c.cacheBudgetAccess.Unlock()
	stats.PolicyGeneration, stats.NetworkGeneration = c.memoryCacheGenerations()
	return stats
}
