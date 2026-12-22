package resourceguard

import (
	"errors"
	"sync"
	"sync/atomic"

	"github.com/sagernet/sing-box/common/trafficclass"
	"github.com/sagernet/sing/common/bufio"
)

// The relay copy-growth budget.
//
// # What it bounds
//
// route/conn.go copies each direction of a proxied stream with sing's copy engine, and
// sing grows the read buffer once the direction has copied IncreaseBufferAfter bytes:
// from buf.BufferSize to the MTU-sized (or 65535-byte) buffer. The threshold is chosen
// per direction (connectionIncreaseBufferAfter: 1 for a writer that opted in for
// geometry reasons, otherwise bufio.DefaultIncreaseBufferAfter), and NOTHING bounds how
// many directions are grown at the same time. Every grown direction retains roughly one
// larger read buffer for as long as it is copying, so N concurrent bulk streams cost N
// enlarged buffers: a desktop with a few hundred streams, or a phone pushing a sync and
// a backup at once, pays it without any policy seeing the sum.
//
// GrowthBudget is that missing sum. It hands out one permit per copy DIRECTION (the two
// directions of a connection are independent in the copy engine, and each has its own
// buffer, so they are counted separately):
//
//	permit granted    the direction grows at its configured threshold and holds the
//	                  permit while the enlarged buffer lives
//	permit refused    the direction keeps the small buffer and is re-asked at the copy
//	                  engine's bounded retry milestone
//
// A refused direction still copies correctly; it just keeps the small buffer.
// That is the reason this may deny growth at all: it is a memory choice, not a
// correctness one.
//
// # When a permit is taken, and when it returns
//
// A permit is taken at the copy engine's ACTUAL growth boundary, not when the copy
// starts. GrowthBoundary hands the copy loop a seam
// (bufio.IncreaseBufferPermit); sing calls it only after the direction has copied
// IncreaseBufferAfter bytes, and only then does this package count the direction and
// hand out a permit. A direction that never copies that many bytes - an idle
// keep-alive, a tunnel waiting for a request, a long poll - therefore holds nothing for
// its whole life, and cannot starve a later bulk direction of growth.
//
// The permit lives exactly as long as the direction uses the enlarged buffer: the copy
// engine keeps the release returned by the seam and calls it once when the outer copy
// returns (EOF, read error, write error and handshake restart included), after the last
// enlarged buffer has been written. route/conn.go no longer releases anything itself,
// because it no longer acquires anything itself.
//
// A refusal is not permanent. The copy engine re-asks at a bounded milestone
// (max(IncreaseBufferAfter, 1 MiB) further bytes), so a direction refused while the
// pool was full can still grow once another direction's permit returns. That is still
// no queue and no wait: a refused direction keeps copying on the small buffer, and the
// decision is never made on the data path more often than the milestone.
//
// # Fairness: the interactive reserve
//
// A long bulk stream holds its permit until it ends, so without a reserve a burst
// of bulk flows would take every permit and later, latency-sensitive flows would
// keep the small buffer even though their whole transfer is a few hundred KB. The
// reserve is a small number of permits beyond the ordinary cap that only
// high-priority classes (interactive, realtime) may use. It is the same shape as
// Guard's interactive reserve, for the same reason, and it is bounded in the same
// way: a reserve is a priority, not a second unlimited pool.
//
// Short flows are otherwise unaffected: a transfer that ends before the threshold
// never grows a buffer, so the cap neither helps nor costs it, and (after the
// growth-boundary wiring) it never even asks this policy.
//
// # Pressure
//
// The capacity is derived from the process pressure level, read through the same
// function the Guard uses (on iOS, the oomkiller service's published state), so
// the two policies cannot disagree about the level. The derivation is monotone and
// clamped to the level above, exactly like Config.planFor: higher pressure never
// admits more. Existing permits are NOT revoked when pressure rises, because the
// buffer is already grown and revoking the count would only make the bound
// untrue; a rising level stops NEW growth, and the already-grown directions shed
// when their copies end.
//
// # Wiring
//
// route/conn.go resolves one threshold and one seam per copy DIRECTION:
//
//	threshold, seam := m.growthThreshold(class, dialer, destination, source)
//	// connectionCopy passes both to bufio.CopyWithIncreateBufferPermit
//
// The threshold is connectionIncreaseBufferAfter's answer (1 for a writer whose framing
// needs the early larger buffer, bufio.DefaultIncreaseBufferAfter otherwise). The seam
// is GrowthBoundary, or nil when no budget is installed; nil keeps the pre-existing
// unconditional growth.
type GrowthBudget struct {
	config   GrowthConfig
	pressure func() Level
	// authority, when non-nil, makes admission reserve a BudgetAuthority ticket instead of
	// maintaining the local used/reservedUsed counters. The authority is then the single writer
	// of the quota; the local counters stay zero and are not consulted for admission. A nil
	// authority is exactly the legacy GrowthBudget (including its geometry exemption).
	authority *BudgetAuthority

	access sync.Mutex
	// used counts granted ordinary permits; reservedUsed counts the part of used
	// that came from the interactive reserve.
	used         int
	reservedUsed int
	peak         int
	granted      uint64
	released     uint64
	refused      uint64
	geometry     uint64
	// doubleReleases counts a permit released twice. It is a defect counter, not a
	// policy state, and must stay zero.
	doubleReleases uint64
}

// GrowthConfig is the growth policy at LevelNormal. Other levels are derived from it
// by growthPlanFor, so a change here moves every level together.
type GrowthConfig struct {
	// Flows is the cap in GROWN-BUFFER UNITS at LevelNormal, one unit being one
	// enlarged copy buffer (~64 KiB). It is not a count of directions: the copy
	// engine's vectorised path holds DefaultBatchSize grown buffers per direction,
	// so a vectorised direction is charged 8 units and a plain single-buffer
	// direction is charged 1. Charging what the direction actually holds is what
	// keeps the documented byte cap true; a per-direction count would under-count
	// the vectorised path by the batch size.
	// Zero (or less) disables ordinary growth entirely; a nil *GrowthBudget, not a
	// zero config, is how "keep the old behaviour" is spelled.
	Flows int
	// InteractiveReserve is how many UNITS beyond Flows high-priority classes may
	// use, so a bulk burst cannot keep an interactive flow on the small buffer.
	InteractiveReserve int
}

// DefaultGrowthConfig is the policy until the exclusive performance window says
// otherwise.
//
// 256 units is 16 MiB of grown buffers at ~64 KiB per unit, which is the number
// this policy is actually about; it is a bound on top of the per-flow behaviour,
// not a replacement for it. Because a vectorised direction is charged one unit per
// buffer it holds (DefaultBatchSize = 8), that is ~32 simultaneously grown
// vectorised directions, or 256 plain single-buffer directions. The earlier
// per-direction reading of this number under-counted the vectorised path by 8x,
// which is exactly what the P2-01 measurement found.
//
// These are POLICY defaults, not measurements. Choosing them by feel is exactly
// what the stage-03 record refused to do for the relay path, which is why the
// production wiring is gated on the exclusive benchmark window recording grown
// flows, throughput and tail latency at the same completed bytes.
func DefaultGrowthConfig() GrowthConfig {
	return GrowthConfig{
		Flows:              256,
		InteractiveReserve: 16,
	}
}

// growthPlan is the derived capacity for one pressure level.
type growthPlan struct {
	flows   int
	reserve int
}

// growthPlanFor derives the capacity for one level.
//
// The derivation mirrors Config.planFor: half at Armed, none at Critical, with
// every derived value clamped to the level above so the function cannot admit
// more under higher pressure. Critical is a hard zero rather than a quarter
// because the point of that level is that the process cannot afford another grown
// buffer at all.
func (c GrowthConfig) growthPlanFor(level Level) growthPlan {
	normal := growthPlan{
		flows:   max(c.Flows, 0),
		reserve: max(min(c.InteractiveReserve, max(c.Flows, 0)), 0),
	}
	if normal.flows == 0 {
		normal.reserve = 0
	}
	switch level {
	case LevelCritical:
		return growthPlan{}
	case LevelArmed:
		return growthPlan{
			flows:   min(max(normal.flows/2, 1), normal.flows),
			reserve: min(max(normal.reserve/2, 0), normal.reserve),
		}
	default:
		return normal
	}
}

// NewGrowthBudget builds a growth policy. pressure may be nil, which means the
// process is always at LevelNormal; in production pass the Guard's Level method
// (or the same source it reads) so the two policies share one pressure signal.
func NewGrowthBudget(config GrowthConfig, pressure func() Level) *GrowthBudget {
	return &GrowthBudget{
		config:   config,
		pressure: pressure,
	}
}

// NewGrowthBudgetWithAuthority builds the authority-backed growth budget.
//
// Admission is a BudgetTicket reservation in BudgetCategoryGrowth (mirroring this config's
// growthPlanFor: Cap=flows and Borrow=reserve). A high-priority direction first tries the
// ordinary Cap and, only when that is exhausted, draws on the authority's Borrow/Shared pool;
// ordinary directions never borrow. Geometry-required directions use their own bounded
// BudgetCategoryGeometry account (one vectorised direction's DefaultBatchSize units, fixed across
// levels as the protected geometry floor); unlike the legacy path they receive a real ticket and
// are refused when that account is exhausted. No local used counter participates in decisions.
//
// The caller must publish the matching limits with GrowthBudgetLimits(config, level) on the same
// authority (the oomkiller poll does this for the NE Service). Until a Growth category is
// published, an authority-mode admission is refused (never silently falls back to legacy
// unpressured growth). A nil authority returns the legacy NewGrowthBudget(config, nil).
func NewGrowthBudgetWithAuthority(config GrowthConfig, authority *BudgetAuthority) *GrowthBudget {
	if authority == nil {
		return NewGrowthBudget(config, nil)
	}
	return &GrowthBudget{
		config:    config,
		authority: authority,
	}
}

// growthGeometryCap is the bounded protected geometry account. One vectorised direction holds
// bufio.DefaultBatchSize grown buffers, so this keeps exactly that minimum available at every
// pressure level (including Critical), unlike the ordinary growth cap which scales to zero.
func growthGeometryCap() int {
	if bufio.DefaultBatchSize < 1 {
		return 1
	}
	return bufio.DefaultBatchSize
}

// GrowthBudgetLimits derives the BudgetAuthority limits for the relay growth categories from the
// SAME GrowthConfig/growthPlanFor numbers the legacy budget uses. It is the only place the
// Service and a GrowthBudget caller should use to build the publication:
//
//	BudgetCategoryGrowth:   Cap = plan.flows, Borrow = plan.reserve (DefaultGrowthConfig: 16 Normal / 8 Armed / 0 Critical)
//	BudgetCategoryGeometry: Cap = Floor = one vectorised direction (DefaultBatchSize units)
//	Shared[BudgetUnitCount] = plan.reserve (the reserve pool Growth may borrow from)
//
// The returned maps are newly allocated and safe for the caller to hand to Publish.
func GrowthBudgetLimits(config GrowthConfig, level Level) (map[BudgetCategory]BudgetLimit, map[BudgetUnit]int64) {
	plan := config.growthPlanFor(level)
	geometry := int64(growthGeometryCap())
	limits := map[BudgetCategory]BudgetLimit{
		BudgetCategoryGrowth: {
			Unit:   BudgetUnitCount,
			Cap:    int64(plan.flows),
			Borrow: int64(plan.reserve),
		},
		BudgetCategoryGeometry: {
			Unit:  BudgetUnitCount,
			Floor: geometry,
			Cap:   geometry,
		},
	}
	shared := map[BudgetUnit]int64{
		BudgetUnitCount: int64(plan.reserve),
	}
	return limits, shared
}

// Copy growth thresholds, mirroring what sing's copy loop understands.
const (
	// CopyGrowthNever is the threshold that means "do not enlarge the buffer":
	// sing's condition is `IncreaseBufferAfter > 0 && n >= IncreaseBufferAfter`.
	CopyGrowthNever int64 = 0
	// CopyGrowthImmediate grows after the first transfer instead of after
	// bufio.DefaultIncreaseBufferAfter. It is what a writer with a geometry reason
	// asks for through adapter.CopyBufferGrowthTuner.
	CopyGrowthImmediate int64 = 1
	// CopyGrowthDefault is sing's threshold for an ordinary connection.
	CopyGrowthDefault int64 = bufio.DefaultIncreaseBufferAfter
)

// Admit decides whether one copy direction may use an enlarged buffer NOW and returns
// the threshold that decision implies, plus the permit to release when the direction
// ends. It counts the permit immediately, so production code must call it at the actual
// growth boundary - GrowthBoundary is the seam that does that. Calling Admit when a copy
// starts would reintroduce the G07 defect: a direction that never grows would hold a
// permit for its whole life.
//
// The returned threshold is the one the decision implies (CopyGrowthDefault on a grant,
// CopyGrowthImmediate for a geometry direction, CopyGrowthNever on a refusal). The
// growth-boundary wiring uses the grant/refusal outcome rather than this value, because
// the threshold it passes to the copy engine is connectionIncreaseBufferAfter's answer
// and a refusal now means "keep the small buffer", not "never try again".
//
// geometryRequired marks a direction whose writer (or outbound) asked for early
// growth because its framing needs the larger buffer, through
// adapter.CopyBufferGrowthTuner or adapter.ConnectionCopyTuner. That is a property
// of the writer, not a policy choice, so such a direction is always allowed and
// keeps CopyGrowthImmediate; it is counted for diagnosis but not charged against
// the shared cap. Refusing it would change a protocol's padding behaviour to save
// memory its owner already accounted for.
//
// A nil *GrowthBudget keeps the pre-existing thresholds and returns no permit, so
// a Box without a budget behaves exactly as before it existed.
func (b *GrowthBudget) Admit(class trafficclass.Class, geometryRequired bool) (int64, *GrowthPermit) {
	return b.AdmitBuffers(class, geometryRequired, 1)
}

// AdmitBuffers is Admit with the number of GROWN BUFFERS this direction will hold.
//
// The copy engine decides how many buffers a grown direction keeps: a single-buffer
// direction holds one, and the vectorised path allocates DefaultBatchSize of them per
// read. The budget has to charge that same number, or the byte cap it documents is
// fiction: 256 "directions" of a vectorised copy is 128 MiB, not the 16 MiB the config
// promises. Callers that cannot tell pass 1, which is the old behaviour exactly.
func (b *GrowthBudget) AdmitBuffers(class trafficclass.Class, geometryRequired bool, buffers int) (int64, *GrowthPermit) {
	if geometryRequired {
		if b != nil && b.authority != nil {
			return b.admitGeometryAuthority(buffers)
		}
		if b != nil {
			b.access.Lock()
			b.geometry++
			b.access.Unlock()
		}
		return CopyGrowthImmediate, nil
	}
	if b == nil {
		return CopyGrowthDefault, nil
	}
	if buffers < 1 {
		buffers = 1
	}
	if b.authority != nil {
		return b.admitAuthority(class, buffers)
	}
	level := LevelNormal
	if b.pressure != nil {
		level = b.pressure()
	}
	plan := b.config.growthPlanFor(level)
	highPriority := class.IsHighPriority()

	b.access.Lock()
	defer b.access.Unlock()
	reserved := false
	// A downgrade never grants above the CURRENT level's total. Permits that were
	// handed out under a looser level stay in use and drain as their copies end, but
	// while InUse is at or above flows+reserve every new direction is refused, including
	// a high-priority one - otherwise arming the guard would still add occupancy on top
	// of a cap it just lowered. Checking only reservedUsed missed exactly that case:
	// Flows=4/InteractiveReserve=2 at Normal, four permits out, Armed is 2+1, and an
	// interactive direction took the fifth.
	//
	// The check is on the whole charge: a direction that needs 8 units is refused when
	// only 7 are free, and is never admitted "half grown".
	if b.used+buffers > plan.flows+plan.reserve {
		b.refused++
		return CopyGrowthNever, nil
	}
	if b.used+buffers > plan.flows {
		// The ordinary cap would be crossed. A high-priority flow may still draw on the
		// reserve up to the current total; anything else keeps the small buffer.
		if !highPriority || b.reservedUsed+buffers > plan.reserve {
			b.refused++
			return CopyGrowthNever, nil
		}
		reserved = true
		b.reservedUsed += buffers
	}
	b.used += buffers
	b.granted++
	if b.used > b.peak {
		b.peak = b.used
	}
	return CopyGrowthDefault, &GrowthPermit{budget: b, reserved: reserved, units: buffers}
}

// admitAuthority is the ticket-backed ordinary growth admission. The authority ledger is the
// only quota writer: no local used/reservedUsed field participates. A high-priority direction
// tries the ordinary Cap first and only on ErrBudgetExhausted draws on Borrow/Shared, which
// preserves the legacy rule that the interactive reserve is used only after the ordinary cap is
// crossed. A stable policy (Version unchanged by repeated polls) does not stale this ticket pair.
func (b *GrowthBudget) admitAuthority(class trafficclass.Class, buffers int) (int64, *GrowthPermit) {
	snapshot := b.authority.Snapshot()
	if !snapshot.GenerationActive {
		return CopyGrowthNever, nil
	}
	request := BudgetRequest{
		Category: BudgetCategoryGrowth,
		Amount:   int64(buffers),
		Owner:    "relay-growth",
		Epoch:    snapshot.Generation,
	}
	if class.IsHighPriority() {
		request.Class = ClassInteractive
	}
	ticket, err := b.authority.Reserve(request)
	if err != nil && errors.Is(err, ErrBudgetExhausted) && class.IsHighPriority() {
		request.Borrow = true
		ticket, err = b.authority.Reserve(request)
	}
	if err != nil {
		return CopyGrowthNever, nil
	}
	if _, err = ticket.Commit(int64(buffers)); err != nil {
		// Commit on a stale version/generation already returned and closed the reservation; on any
		// other error Cancel closes it once. Either way the caller gets no permit and the ledger is
		// left clean.
		_, _ = ticket.Cancel()
		return CopyGrowthNever, nil
	}
	return CopyGrowthDefault, &GrowthPermit{budget: b, ticket: ticket, units: buffers}
}

// admitGeometryAuthority charges the bounded geometry account. Unlike the legacy exemption this
// is a real ticket in BudgetCategoryGeometry: it is bounded, visible in Stats and refused when
// its floor is exhausted. GeometryNeeded counts every geometry attempt, granted or refused.
func (b *GrowthBudget) admitGeometryAuthority(buffers int) (int64, *GrowthPermit) {
	if buffers < 1 {
		buffers = 1
	}
	b.access.Lock()
	b.geometry++
	b.access.Unlock()
	snapshot := b.authority.Snapshot()
	if !snapshot.GenerationActive {
		return CopyGrowthNever, nil
	}
	ticket, err := b.authority.Reserve(BudgetRequest{
		Category: BudgetCategoryGeometry,
		Amount:   int64(buffers),
		Owner:    "relay-geometry",
		Epoch:    snapshot.Generation,
	})
	if err != nil {
		return CopyGrowthNever, nil
	}
	if _, err = ticket.Commit(int64(buffers)); err != nil {
		_, _ = ticket.Cancel()
		return CopyGrowthNever, nil
	}
	return CopyGrowthImmediate, &GrowthPermit{budget: b, ticket: ticket, units: buffers}
}

// GrowthBoundary returns the seam one copy direction hands to sing at its growth
// boundary. It is the production way to ask this budget: the seam is invoked by the copy
// engine only after the direction has copied IncreaseBufferAfter bytes, never when the
// copy starts, so a quiet direction charges nothing.
//
// On a grant the seam returns the permit's idempotent Release as the release function;
// the copy engine calls it exactly once when the copy returns, after the enlarged
// buffer has been written. On a refusal it returns granted=false, the direction keeps
// the small buffer and the engine re-asks at its bounded retry milestone.
//
// geometryRequired marks a writer whose framing needs the early larger buffer. Such a
// direction is always granted and takes no ordinary permit; Admit still counts it in
// GeometryNeeded for diagnosis.
//
// A nil *GrowthBudget returns a nil seam, which is the copy engine's "grow exactly as
// before" behaviour.
func (b *GrowthBudget) GrowthBoundary(class trafficclass.Class, geometryRequired bool) bufio.IncreaseBufferPermit {
	return b.GrowthBoundaryBuffers(class, geometryRequired, 1)
}

// GrowthBoundaryBuffers is GrowthBoundary for a direction that will hold `buffers`
// grown buffers per read, which is what the caller must know before the copy starts.
// The permit is still taken only at the actual growth boundary; `buffers` only sets
// how many units that permit costs.
func (b *GrowthBudget) GrowthBoundaryBuffers(class trafficclass.Class, geometryRequired bool, buffers int) bufio.IncreaseBufferPermit {
	return b.GrowthBoundaryFor(class, geometryRequired, func() int { return buffers })
}

// GrowthBoundaryFor is GrowthBoundaryBuffers with the weight resolved when the seam is
// INVOKED, at the copy engine's growth boundary, instead of when the seam is built.
//
// A writer's vectorisability is not always a constant. Protocol wrappers such as
// common/tlsfragment.Conn and common/tlsspoof.Conn answer WriterReplaceable=false until
// their first write and true afterwards, and the copy engine asks
// CreateVectorisedWriter only after that first write, at the growth boundary. A weight
// sampled at copy start therefore answers for a different writer state than the one the
// engine acts on, and charges 1 unit for a direction that then holds DefaultBatchSize
// buffers. Resolving it here, immediately before the engine makes the same decision on
// the same operands, keeps the charge equal to what is held.
func (b *GrowthBudget) GrowthBoundaryFor(class trafficclass.Class, geometryRequired bool, weight func() int) bufio.IncreaseBufferPermit {
	if b == nil {
		return nil
	}
	return func() (func(), bool) {
		buffers := 1
		if weight != nil {
			buffers = weight()
		}
		_, permit := b.AdmitBuffers(class, geometryRequired, buffers)
		if permit != nil {
			return permit.Release, true
		}
		if b.authority != nil {
			// Authority mode has real geometry tickets: a nil permit is a real refusal even when
			// the direction is geometryRequired (the legacy exemption is legacy-only).
			return nil, false
		}
		return nil, geometryRequired
	}
}

// release returns a permit's units to the pool.
func (b *GrowthBudget) release(reserved bool, units int) {
	if units < 1 {
		units = 1
	}
	b.access.Lock()
	b.used -= units
	if reserved {
		b.reservedUsed -= units
	}
	if b.used < 0 {
		// Defensive: an over-release is a bookkeeping defect, not a policy state.
		b.used = 0
		b.reservedUsed = 0
	}
	if b.reservedUsed < 0 {
		b.reservedUsed = 0
	}
	b.released++
	b.access.Unlock()
}

// noteDoubleRelease counts a permit released twice. The pool is not touched: the
// second release is the defect, and applying it would let one direction hold a
// slot it no longer owns.
func (b *GrowthBudget) noteDoubleRelease() {
	b.access.Lock()
	b.doubleReleases++
	b.access.Unlock()
}

// GrowthPermit is one direction's claim on an enlarged copy buffer. Release it when
// that direction's copy returns; Release is idempotent and nil-safe.
type GrowthPermit struct {
	budget   *GrowthBudget
	ticket   *BudgetTicket
	reserved bool
	units    int
	released atomic.Bool
}

// Release returns the permit to its budget. Calling it more than once is counted
// as a defect and has no other effect.
func (p *GrowthPermit) Release() {
	if p == nil || (p.budget == nil && p.ticket == nil) {
		return
	}
	if !p.released.CompareAndSwap(false, true) {
		if p.budget != nil {
			p.budget.noteDoubleRelease()
		}
		return
	}
	if p.ticket != nil {
		// A committed growth ticket: Release ignores budget generation/version so the old
		// holder can still return exactly the units it holds after a level change or Stop.
		_, _ = p.ticket.Release()
		return
	}
	p.budget.release(p.reserved, p.units)
}

// Revoked reports whether the authority has asked this Borrow ticket to return its units
// (cooperative: Release remains the owner's action). Legacy permits are never revoked.
func (p *GrowthPermit) Revoked() bool {
	if p == nil || p.ticket == nil {
		return false
	}
	return p.ticket.Revoked()
}

// GrowthStats is a consistent snapshot of the growth policy.
//
// The identities a reader can rely on:
//
//	InUse            == the UNITS currently held (one unit per grown buffer; a vectorised
//	                    direction holds DefaultBatchSize of them). It never exceeds the
//	                    cap that was in force when each permit was GRANTED; a permit
//	                    granted under a looser level stays held until its copy ends, so
//	                    after a tightening InUse (and ReservedInUse) can each sit above
//	                    the CURRENT cap - ordinary and reserve units drain separately,
//	                    and that is a drain, not a leak. A new admission is judged
//	                    against the current cap only.
//	ReservedInUse    <= the reserve that was in force when those permits were granted,
//	                    and <= InUse. Like InUse it can exceed the CURRENT reserve during
//	                    a drain.
//	Granted/Released count ADMISSION EVENTS, not units: one 8-unit permit adds 1 to
//	                    Granted and 1 to Released. InUse is therefore NOT
//	                    Granted - Released; derive it from the permits, not from these
//	                    counters.
//	DoubleReleases   == 0
type GrowthStats struct {
	Level          Level
	Flows          int
	Reserve        int
	InUse          int
	ReservedInUse  int
	Peak           int
	Granted        uint64
	Released       uint64
	Refused        uint64
	GeometryNeeded uint64
	// DoubleReleases is a defect counter and must be zero.
	DoubleReleases uint64

	// TicketMode reports that admission is ledgered by BudgetAuthority tickets (the fields below
	// are zero for the legacy NewGrowthBudget). Ticket counts are the authority's Growth category
	// counters: Granted=Reserve successes, Refused=capacity refusals, Stale=old-version Commit
	// refunds, Released=full ticket returns. Geometry is its own bounded category; GeometryLimit
	// and GeometryInUse are its cap and committed units (ordinary InUse excludes geometry).
	TicketMode              bool
	BudgetVersion           BudgetVersion
	BudgetSampleSeq         uint64
	BudgetGeneration        uint64
	BudgetGenerationActive  bool
	TicketGranted           uint64
	TicketCommitted         uint64
	TicketCancelled         uint64
	TicketRefused           uint64
	TicketStale             uint64
	TicketGenerationRejects uint64
	TicketReleased          uint64
	TicketOpen              int
	GeometryLimit           int
	GeometryInUse           int
	GeometryGranted         uint64
	GeometryRefused         uint64
}

// Stats snapshots the policy at the current pressure level.
func (b *GrowthBudget) Stats() GrowthStats {
	if b == nil {
		return GrowthStats{}
	}
	if b.authority != nil {
		return b.authorityStats()
	}
	level := LevelNormal
	if b.pressure != nil {
		level = b.pressure()
	}
	plan := b.config.growthPlanFor(level)
	b.access.Lock()
	defer b.access.Unlock()
	return GrowthStats{
		Level:          level,
		Flows:          plan.flows,
		Reserve:        plan.reserve,
		InUse:          b.used,
		ReservedInUse:  b.reservedUsed,
		Peak:           b.peak,
		Granted:        b.granted,
		Released:       b.released,
		Refused:        b.refused,
		GeometryNeeded: b.geometry,
		DoubleReleases: b.doubleReleases,
	}
}

// authorityStats reads the ledger's Growth and Geometry categories. The authority is the single
// source of the quota: no local used/granted field is added on top. A missing Growth category
// (the poll has not published one yet) reports Flows=0/InUse=0, matching Reserve's refusal.
func (b *GrowthBudget) authorityStats() GrowthStats {
	ledger := b.authority.Stats()
	stats := GrowthStats{
		Level:                  ledger.Level,
		TicketMode:             true,
		BudgetVersion:          ledger.Version,
		BudgetSampleSeq:        ledger.SampleSeq,
		BudgetGeneration:       ledger.Generation,
		BudgetGenerationActive: ledger.GenerationActive,
	}
	if growth, exists := ledger.Categories[BudgetCategoryGrowth]; exists {
		stats.Flows = int(growth.Cap)
		stats.Reserve = int(growth.Borrow)
		stats.InUse = int(growth.Used)
		stats.ReservedInUse = int(growth.Borrowed)
		stats.Peak = int(growth.Peak)
		stats.Granted = growth.Granted
		stats.Released = growth.Released
		stats.Refused = growth.Refused
		stats.TicketGranted = growth.Granted
		stats.TicketCommitted = growth.Committed
		stats.TicketCancelled = growth.Cancelled
		stats.TicketRefused = growth.Refused
		stats.TicketStale = growth.StaleRejects
		stats.TicketGenerationRejects = growth.GenerationRejects
		stats.TicketReleased = growth.Released
		stats.TicketOpen = growth.OpenTickets
	}
	if geometry, exists := ledger.Categories[BudgetCategoryGeometry]; exists {
		stats.GeometryLimit = int(geometry.Cap)
		stats.GeometryInUse = int(geometry.Used)
		stats.GeometryGranted = geometry.Granted
		stats.GeometryRefused = geometry.Refused
	}
	b.access.Lock()
	stats.GeometryNeeded = b.geometry
	stats.DoubleReleases = b.doubleReleases
	b.access.Unlock()
	return stats
}
