package resourceguard

// BudgetAuthority is the single accounting authority for the process memory budget.
//
// # Scope of this file
//
// This is the PURE ledger: immutable policy snapshots, one mutex around publication and
// reservation, and per-ticket reserve/commit/cancel/release state. It owns no measurement, timer,
// goroutine, logger or callback, and it never calls an owner or releases a resource. Wiring the
// existing Guard, GrowthBudget, buildgate, deferred reclaim or DNS cache to it is a separate
// change; this file deliberately leaves every existing type and its behaviour untouched.
//
// # Why a ticket instead of a counter
//
// The existing policies each hold their own integer and release it when their own operation ends.
// That is enough for a single counter but cannot express "this requested 8, actually grew 3 and
// returned the other 5", "this reservation belonged to the previous policy version and must not be
// committed", or "two categories are both borrowing from the same slack". A BudgetTicket is the
// identity of one such promise; the ledger moves units between used, reserved and returned exactly
// once per ticket, and exposes a receipt for what actually happened. Receipts are evidence, not a
// promise that the owning resource really shrank.
//
// # Units are never mixed
//
// Every category carries a BudgetUnit (count, byte, or unknown). A byte total only ever sums
// categories declared in BudgetUnitByte; counts and unknown-cost objects are reported in their own
// unit bucket and never added to bytes. A category cannot change its unit after it has been
// reserved, and an unknown category cannot be reserved at all (ErrBudgetUnknownCategory), so
// geometry-like or unmeasured gaps cannot silently turn into bytes.
//
// # Policy version
//
// Publish is the only writer of Version. Every publication - valid or invalid - increments it by
// one. A ticket remembers the version it was reserved under; Commit after any later publication is
// rejected as ErrBudgetStale and the whole reservation is returned without changing Used. A
// ticket that was already committed is not invalidated by a later publication: its held amount is
// real usage and becomes debt if the new cap is smaller. Only an explicit Release or Shrink returns
// it. This is the "do not cut Used on a cap decrease" rule: truth over a tidy-looking number.
//
// # Borrowing and revoking
//
// A Borrow ticket draws from two limits: its own category's Borrow allowance and the unit-wide
// Shared pool. Both are checked and charged under the same lock as Cap, so two categories cannot
// be promised the same slack. When a publication lowers either ceiling below what is already
// outstanding, the affected Borrow tickets are only marked Revoked (cooperative: the owner polls
// Revoked or has its own safe-point check), never force-zeroed by the ledger. Their amounts remain
// real until the owner calls Release or Shrink; until then they show up as debt and block new
// reservations. The ledger never calls into an owner under its lock.
//
// # Locking
//
// One authority mutex guards snapshot publication, all account mutations and the ticket state
// machine. Ticket accessors that need the ledger take the same lock; immutable ticket identity
// (ID, Version, Category, Unit, Owner, Epoch, Borrow) does not. Revoked is an atomic flag so an
// owner can poll it without entering the authority lock. There is no lock inversion because this
// type never calls a Gate, an owner, a logger or the runtime while holding the mutex.
//
// # What is intentionally absent
//
// TTL/expiry, callbacks and any automatic reclamation are not part of this batch. A Borrow ticket
// is revoked by the next publication, not by a timer. Adding time behaviour would make this a
// scheduler, which is the caller's job.

import (
	"errors"
	"sort"
	"sync"
	"sync/atomic"
)

// BudgetVersion is a monotonic publication sequence. Zero is the initial unpublished snapshot.
type BudgetVersion uint64

// BudgetUnit identifies what a budget amount measures. Amounts of different units are never added
// together: a byte total sums only BudgetUnitByte categories.
type BudgetUnit uint8

const (
	// BudgetUnitCount counts permits, grown-buffer units, expanded nodes, etc.
	BudgetUnitCount BudgetUnit = iota
	// BudgetUnitByte is an estimated or measured byte amount. Estimates must be named as such by
	// the owner feeding the ledger; this pure ledger cannot tell an estimate from a measurement.
	BudgetUnitByte
	// BudgetUnitUnknown is for objects whose cost is not measurable in a common unit. They are
	// tracked so they are not lost, and are never added to either count or byte totals.
	BudgetUnitUnknown
)

func (u BudgetUnit) String() string {
	switch u {
	case BudgetUnitByte:
		return "byte"
	case BudgetUnitUnknown:
		return "unknown"
	default:
		return "count"
	}
}

// BudgetCategory names the owner class whose quota this is. It is intentionally a string so the
// policy owner can introduce categories without this package changing every time; the named
// constants are the existing classes from the memory task book.
type BudgetCategory string

const (
	BudgetCategoryCreation BudgetCategory = "creation"
	BudgetCategoryGrowth   BudgetCategory = "growth"
	BudgetCategoryDeferred BudgetCategory = "deferred"
	BudgetCategoryDNSCache BudgetCategory = "dns-cache"
	// BudgetCategoryGeometry is for geometry-required growth: it is counted for visibility but is
	// normally published with no byte accounting. It must never be folded into a byte total.
	BudgetCategoryGeometry BudgetCategory = "growth-geometry"
	// BudgetCategoryUnknown is for a cost the owner cannot express in bytes or counts.
	BudgetCategoryUnknown BudgetCategory = "unknown"
)

// BudgetLimit is the published policy for one category at one version.
//
// Cap is the normal admission ceiling. Borrow is the maximum extra amount this category may draw
// from the unit-wide Shared pool; zero disables borrowing. Floor is the protected share reported
// for the policy's consumers; it must not exceed Cap. This pure ledger enforces Cap and
// Cap+Borrow as the admission ceilings and reports Floor; it does not implement a separate floor
// reservation mechanism (a later wiring may choose to hold a floor and publish a smaller Cap).
type BudgetLimit struct {
	Unit   BudgetUnit
	Floor  int64
	Cap    int64
	Borrow int64
}

// BudgetSnapshot is one immutable-on-read publication of the policy. Callers receive a deep copy
// from Snapshot/Publish, so mutating the returned maps cannot change the authority.
//
// Shared is the total amount of same-unit slack that may be borrowed across all categories.
// A unit absent from Shared has zero shared borrowing capacity.
type BudgetSnapshot struct {
	Version    BudgetVersion
	Level      Level
	Valid      bool
	Generation uint64
	Limits     map[BudgetCategory]BudgetLimit
	Shared     map[BudgetUnit]int64
}

func cloneBudgetLimitMap(source map[BudgetCategory]BudgetLimit) map[BudgetCategory]BudgetLimit {
	cloned := make(map[BudgetCategory]BudgetLimit, len(source))
	for category, limit := range source {
		cloned[category] = limit
	}
	return cloned
}

func cloneBudgetSharedMap(source map[BudgetUnit]int64) map[BudgetUnit]int64 {
	cloned := make(map[BudgetUnit]int64, len(source))
	for unit, amount := range source {
		cloned[unit] = amount
	}
	return cloned
}

func (snapshot BudgetSnapshot) clone() BudgetSnapshot {
	snapshot.Limits = cloneBudgetLimitMap(snapshot.Limits)
	snapshot.Shared = cloneBudgetSharedMap(snapshot.Shared)
	return snapshot
}

// BudgetPublication is one input to Publish.
//
// Valid=false means the measurement was unavailable. In that case Level, Limits and Shared are
// ignored and the last valid values are kept; the Version still advances so consumers can observe
// that a publication happened. A valid publication replaces Limits and Shared as a whole: a unit
// or category missing from the maps has capacity zero.
type BudgetPublication struct {
	Level      Level
	Valid      bool
	Generation uint64
	Limits     map[BudgetCategory]BudgetLimit
	Shared     map[BudgetUnit]int64
}

// BudgetRequest is one reservation request. Class, Owner and Epoch are carried into the ticket and
// receipt for attribution; the ledger does not change admission by class and does not interpret
// Epoch (it belongs to the caller's instance/network generation).
type BudgetRequest struct {
	Category BudgetCategory
	Amount   int64
	Borrow   bool
	Class    Class
	Owner    string
	Epoch    uint64
}

// BudgetReceipt is what one ticket operation actually did to the ledger. Charged is the amount
// moved into Used by this operation (Commit only). Returned is the amount this operation gave back
// (a reservation remainder, a cancellation, a release or a shrink). Held is the still-committed
// amount after the operation. A repeated Cancel/Release returns the same terminal ticket identity
// with Returned zero and changes no counter.
type BudgetReceipt struct {
	TicketID uint64
	Version  BudgetVersion
	Category BudgetCategory
	Unit     BudgetUnit
	Owner    string
	Epoch    uint64
	Charged  int64
	Returned int64
	Held     int64
	State    BudgetTicketState
}

// BudgetTicketState is the explicit ticket state machine:
//
//	BudgetTicketReserved --Commit--> BudgetTicketCommitted --Release/Shrink(全部)--> BudgetTicketClosed
//	BudgetTicketReserved --Cancel (or Release before Commit)--> BudgetTicketClosed
//	BudgetTicketReserved --Commit on stale version--> BudgetTicketClosed (+ErrBudgetStale)
//
// Once Closed a ticket never reopens; repeated Cancel/Release are idempotent no-ops. A Commit is
// only valid from Reserved. Release is accepted from Reserved (failure return) and Committed.
type BudgetTicketState uint8

const (
	BudgetTicketReserved BudgetTicketState = iota
	BudgetTicketCommitted
	BudgetTicketClosed
)

func (state BudgetTicketState) String() string {
	switch state {
	case BudgetTicketReserved:
		return "reserved"
	case BudgetTicketCommitted:
		return "committed"
	default:
		return "closed"
	}
}

var (
	// ErrBudgetExhausted means the category's Cap (or Cap+Borrow for a borrow request), its
	// Borrow allowance, or the unit-wide Shared pool has no room for this reservation. It is not
	// a promise that memory itself is exhausted: it is this ledger refusing to over-issue.
	ErrBudgetExhausted = errors.New("resourceguard: budget exhausted")
	// ErrBudgetStale means the ticket belongs to a previous BudgetVersion. The entire reservation
	// is returned by the failed Commit; nothing is charged.
	ErrBudgetStale = errors.New("resourceguard: budget ticket is stale")
	// ErrBudgetTicketInactive means the ticket is already closed (or was never a real ticket).
	ErrBudgetTicketInactive = errors.New("resourceguard: budget ticket is inactive")
	// ErrBudgetTicketState means the operation is not valid from the ticket's current state, e.g.
	// Cancel after Commit or Shrink on a reserved ticket. The ledger is unchanged.
	ErrBudgetTicketState = errors.New("resourceguard: budget ticket state does not allow this operation")
	// ErrBudgetUnknownCategory means the category is not in the current publication. An unknown
	// category is refused rather than charged to a guessed unit (especially never to bytes).
	ErrBudgetUnknownCategory = errors.New("resourceguard: budget category is unknown")
	// ErrBudgetInvalidAmount is a non-positive reservation, negative commit/release amount, or
	// Commit(actual) with actual outside [0, reserved].
	ErrBudgetInvalidAmount = errors.New("resourceguard: invalid budget amount")
	// ErrBudgetInvalidPolicy is a malformed publication: negative limits, Floor > Cap, an invalid
	// unit, or a negative shared amount.
	ErrBudgetInvalidPolicy = errors.New("resourceguard: invalid budget publication")
	// ErrBudgetUnitMismatch means a category that already has an account was republished with a
	// different unit. That would reinterpret its history and mix units, so the publication is
	// rejected without changing the version or snapshot.
	ErrBudgetUnitMismatch = errors.New("resourceguard: budget category unit mismatch")
	// ErrBudgetCategoryInUse means a valid publication omitted a category that still has Used or
	// Reserved amounts. Its cap may be lowered to zero but it must remain present until drained.
	ErrBudgetCategoryInUse = errors.New("resourceguard: budget category still has usage")
)

// budgetAccount is one category's ledger. All fields are guarded by BudgetAuthority.mu.
type budgetAccount struct {
	unit           BudgetUnit
	used           int64
	reserved       int64
	borrowUsed     int64
	borrowReserved int64
	peak           int64
	granted        uint64
	committed      uint64
	cancelled      uint64
	released       uint64
	refused        uint64
	staleRejects   uint64
}

// BudgetAuthority is the single-mutex budget ledger. The zero value is usable; NewBudgetAuthority
// is the conventional constructor.
type BudgetAuthority struct {
	mu sync.Mutex

	snapshot BudgetSnapshot

	accounts       map[BudgetCategory]*budgetAccount
	sharedBorrowed map[BudgetUnit]int64
	openTickets    map[*BudgetTicket]struct{}
	nextTicketID   uint64
}

// NewBudgetAuthority returns an empty authority: Version 0, Valid false, Level LevelNormal, no
// categories and no shared borrowing. Publish a valid snapshot before reserving.
func NewBudgetAuthority() *BudgetAuthority {
	authority := &BudgetAuthority{}
	authority.ensureLocked()
	return authority
}

func (a *BudgetAuthority) ensureLocked() {
	if a.accounts == nil {
		a.accounts = make(map[BudgetCategory]*budgetAccount)
	}
	if a.sharedBorrowed == nil {
		a.sharedBorrowed = make(map[BudgetUnit]int64)
	}
	if a.openTickets == nil {
		a.openTickets = make(map[*BudgetTicket]struct{})
	}
	if a.snapshot.Limits == nil {
		a.snapshot.Limits = make(map[BudgetCategory]BudgetLimit)
	}
	if a.snapshot.Shared == nil {
		a.snapshot.Shared = make(map[BudgetUnit]int64)
	}
}

// Snapshot returns a deep copy of the currently published immutable snapshot. For a nil authority
// it returns the empty, unpublished snapshot.
func (a *BudgetAuthority) Snapshot() BudgetSnapshot {
	if a == nil {
		return BudgetSnapshot{Limits: map[BudgetCategory]BudgetLimit{}, Shared: map[BudgetUnit]int64{}}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.ensureLocked()
	return a.snapshot.clone()
}

// Version is a convenience read of Snapshot().Version.
func (a *BudgetAuthority) Version() BudgetVersion {
	return a.Snapshot().Version
}

func validBudgetUnit(unit BudgetUnit) bool {
	switch unit {
	case BudgetUnitCount, BudgetUnitByte, BudgetUnitUnknown:
		return true
	default:
		return false
	}
}

func (a *BudgetAuthority) validatePublicationLocked(publication BudgetPublication) error {
	for category, limit := range publication.Limits {
		if !validBudgetUnit(limit.Unit) {
			return ErrBudgetInvalidPolicy
		}
		if limit.Floor < 0 || limit.Cap < 0 || limit.Borrow < 0 || limit.Floor > limit.Cap {
			return ErrBudgetInvalidPolicy
		}
		if account := a.accounts[category]; account != nil && account.unit != limit.Unit {
			return ErrBudgetUnitMismatch
		}
	}
	for unit, amount := range publication.Shared {
		if !validBudgetUnit(unit) || amount < 0 {
			return ErrBudgetInvalidPolicy
		}
	}
	for category, account := range a.accounts {
		if account.used == 0 && account.reserved == 0 {
			continue
		}
		if _, exists := publication.Limits[category]; !exists {
			return ErrBudgetCategoryInUse
		}
	}
	return nil
}

// Publish installs one publication atomically and returns a copy of the resulting snapshot.
//
// A valid publication replaces the policy as a whole and increments Version. A valid publication
// that would lower a category's Unit (for an existing account) or omit a category that still has
// Used/Reserved is rejected with ErrBudgetUnitMismatch / ErrBudgetCategoryInUse and leaves the
// version and snapshot untouched.
//
// An invalid publication (Valid=false) ignores its Level/Limits/Shared and keeps the last valid
// ones ("last-safe"): it cannot raise or lower the pressure level, open a cap, add a category or
// change a borrow pool. Only Version (and the informational Generation) move, so a consumer can
// see that a fresh observation was missing without the budget quietly reopening. Reservations
// still use the retained last-safe caps; outstanding reservations are stale in the usual way
// because the version moved.
//
// After a valid publication, Borrow tickets whose category is over Cap+Borrow or whose unit's
// shared borrowing exceeds Shared are marked Revoked. The ledger never modifies their amounts
// itself; they remain debt until the owner releases them (see the file comment).
func (a *BudgetAuthority) Publish(publication BudgetPublication) (BudgetSnapshot, error) {
	if a == nil {
		return BudgetSnapshot{}, ErrBudgetInvalidPolicy
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.ensureLocked()

	if !publication.Valid {
		a.snapshot.Version++
		a.snapshot.Valid = false
		a.snapshot.Generation = publication.Generation
		return a.snapshot.clone(), nil
	}

	if err := a.validatePublicationLocked(publication); err != nil {
		return a.snapshot.clone(), err
	}

	a.snapshot = BudgetSnapshot{
		Version:    a.snapshot.Version + 1,
		Level:      publication.Level,
		Valid:      true,
		Generation: publication.Generation,
		Limits:     cloneBudgetLimitMap(publication.Limits),
		Shared:     cloneBudgetSharedMap(publication.Shared),
	}
	a.enforceBorrowRevocationLocked()
	return a.snapshot.clone(), nil
}

// enforceBorrowRevocationLocked marks outstanding Borrow tickets when the freshly published
// ceilings no longer cover them. Newest tickets are marked first so a burst is asked to return
// before older steady-state borrowing. Already revoked tickets still count towards coverage (they
// have not returned anything yet), and marking is idempotent. No ledger amount is changed here.
func (a *BudgetAuthority) enforceBorrowRevocationLocked() {
	tickets := make([]*BudgetTicket, 0, len(a.openTickets))
	for ticket := range a.openTickets {
		if ticket != nil && ticket.borrow && ticket.reserved+ticket.held > 0 {
			tickets = append(tickets, ticket)
		}
	}
	if len(tickets) == 0 {
		return
	}
	sort.Slice(tickets, func(left, right int) bool { return tickets[left].id > tickets[right].id })

	for category, account := range a.accounts {
		limit, exists := a.snapshot.Limits[category]
		if !exists {
			continue
		}
		need := account.used + account.reserved - (limit.Cap + limit.Borrow)
		if need <= 0 {
			continue
		}
		for _, ticket := range tickets {
			if need <= 0 {
				break
			}
			if ticket.category != category {
				continue
			}
			need -= ticket.reserved + ticket.held
			ticket.revoked.Store(true)
		}
	}

	for unit, borrowed := range a.sharedBorrowed {
		need := borrowed - a.snapshot.Shared[unit]
		if need <= 0 {
			continue
		}
		for _, ticket := range tickets {
			if need <= 0 {
				break
			}
			if ticket.unit != unit {
				continue
			}
			need -= ticket.reserved + ticket.held
			ticket.revoked.Store(true)
		}
	}
}

func (a *BudgetAuthority) accountLocked(category BudgetCategory, unit BudgetUnit) *budgetAccount {
	account := a.accounts[category]
	if account == nil {
		account = &budgetAccount{unit: unit}
		a.accounts[category] = account
	}
	return account
}

// Reserve makes one non-blocking reservation against the current version. Waiting is deliberately
// left to the existing Gate queue: this ledger only decides whether the current budget can promise
// the amount now. On success the amount is Reserved (not Used) until Commit.
//
// For a normal request the check is Used+Reserved+Amount <= Cap. A Borrow request additionally
// requires the category's Borrow allowance and the unit-wide Shared pool to cover it, and the
// overall ceiling is Cap+Borrow. The checks and charges happen under one mutex, so two callers can
// never both see the same free capacity. A request on an unpublished category is refused rather
// than guessed into a unit.
func (a *BudgetAuthority) Reserve(request BudgetRequest) (*BudgetTicket, error) {
	if a == nil {
		return nil, ErrBudgetExhausted
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.ensureLocked()

	limit, exists := a.snapshot.Limits[request.Category]
	if !exists {
		return nil, ErrBudgetUnknownCategory
	}
	if request.Amount <= 0 {
		return nil, ErrBudgetInvalidAmount
	}
	account := a.accountLocked(request.Category, limit.Unit)

	outstanding := account.used + account.reserved
	ceiling := limit.Cap
	if request.Borrow {
		if limit.Borrow <= 0 || !validBudgetUnit(limit.Unit) {
			account.refused++
			return nil, ErrBudgetExhausted
		}
		ceiling = limit.Cap + limit.Borrow
	}
	if outstanding > ceiling || request.Amount > ceiling-outstanding {
		account.refused++
		return nil, ErrBudgetExhausted
	}
	if request.Borrow {
		borrowOutstanding := account.borrowUsed + account.borrowReserved
		if borrowOutstanding > limit.Borrow || request.Amount > limit.Borrow-borrowOutstanding {
			account.refused++
			return nil, ErrBudgetExhausted
		}
		sharedOutstanding := a.sharedBorrowed[limit.Unit]
		sharedLimit := a.snapshot.Shared[limit.Unit]
		if sharedOutstanding > sharedLimit || request.Amount > sharedLimit-sharedOutstanding {
			account.refused++
			return nil, ErrBudgetExhausted
		}
	}

	account.reserved += request.Amount
	if request.Borrow {
		account.borrowReserved += request.Amount
		a.sharedBorrowed[limit.Unit] += request.Amount
	}
	if outstanding+request.Amount > account.peak {
		account.peak = outstanding + request.Amount
	}
	account.granted++

	a.nextTicketID++
	ticket := &BudgetTicket{
		auth:     a,
		id:       a.nextTicketID,
		category: request.Category,
		version:  a.snapshot.Version,
		unit:     limit.Unit,
		owner:    request.Owner,
		epoch:    request.Epoch,
		class:    request.Class,
		borrow:   request.Borrow,
		state:    BudgetTicketReserved,
		amount:   request.Amount,
		reserved: request.Amount,
	}
	a.openTickets[ticket] = struct{}{}
	return ticket, nil
}

// BudgetTicket is one reservation/promise. Its identity fields are immutable after Reserve; its
// state and amounts are guarded by the owning BudgetAuthority's mutex. Tickets are not safe to copy.
type BudgetTicket struct {
	auth     *BudgetAuthority
	id       uint64
	category BudgetCategory
	version  BudgetVersion
	unit     BudgetUnit
	owner    string
	epoch    uint64
	class    Class
	borrow   bool
	amount   int64

	// Guarded by auth.mu.
	state    BudgetTicketState
	reserved int64
	held     int64
	revoked  atomic.Bool
}

// ID is the process-local ticket identity, unique for the authority's lifetime.
func (t *BudgetTicket) ID() uint64 {
	if t == nil {
		return 0
	}
	return t.id
}

// Version is the budget version this ticket was reserved under.
func (t *BudgetTicket) Version() BudgetVersion {
	if t == nil {
		return 0
	}
	return t.version
}

// Category is the category this ticket was charged to.
func (t *BudgetTicket) Category() BudgetCategory {
	if t == nil {
		return ""
	}
	return t.category
}

// Unit is the unit fixed for this ticket at reservation.
func (t *BudgetTicket) Unit() BudgetUnit {
	if t == nil {
		return BudgetUnitCount
	}
	return t.unit
}

// Owner is the caller-supplied attribution string.
func (t *BudgetTicket) Owner() string {
	if t == nil {
		return ""
	}
	return t.owner
}

// Epoch is the caller-supplied resource generation carried into receipts. The ledger never
// interprets or compares it.
func (t *BudgetTicket) Epoch() uint64 {
	if t == nil {
		return 0
	}
	return t.epoch
}

// Borrow reports whether this ticket draws on its Borrow allowance and the Shared pool.
func (t *BudgetTicket) Borrow() bool {
	if t == nil {
		return false
	}
	return t.borrow
}

// Amount is the amount originally reserved.
func (t *BudgetTicket) Amount() int64 {
	if t == nil {
		return 0
	}
	return t.amount
}

// State reports the ticket's current state under the authority lock.
func (t *BudgetTicket) State() BudgetTicketState {
	if t == nil || t.auth == nil {
		return BudgetTicketClosed
	}
	authority := t.auth
	authority.mu.Lock()
	defer authority.mu.Unlock()
	return t.state
}

// Reserved is the amount still waiting for Commit/Cancel (0 after Commit).
func (t *BudgetTicket) Reserved() int64 {
	if t == nil || t.auth == nil {
		return 0
	}
	authority := t.auth
	authority.mu.Lock()
	defer authority.mu.Unlock()
	return t.reserved
}

// Held is the amount currently charged to Used for this ticket (0 until Commit, 0 after Release).
func (t *BudgetTicket) Held() int64 {
	if t == nil || t.auth == nil {
		return 0
	}
	authority := t.auth
	authority.mu.Lock()
	defer authority.mu.Unlock()
	return t.held
}

// Revoked reports whether a publication has asked this Borrow ticket to return its amount. It is
// a cooperative flag: the ledger does not change the ticket by itself. An owner that observes true
// should Release or Shrink at its next safe point. It is safe to poll without the authority lock.
func (t *BudgetTicket) Revoked() bool {
	if t == nil {
		return false
	}
	return t.revoked.Load()
}

func (t *BudgetTicket) receiptLocked() BudgetReceipt {
	if t == nil {
		return BudgetReceipt{}
	}
	return BudgetReceipt{
		TicketID: t.id,
		Version:  t.version,
		Category: t.category,
		Unit:     t.unit,
		Owner:    t.owner,
		Epoch:    t.epoch,
		Held:     t.held,
		State:    t.state,
	}
}

func (t *BudgetTicket) closeLocked() {
	t.state = BudgetTicketClosed
	if t.auth != nil {
		delete(t.auth.openTickets, t)
	}
}

// refundReservedLocked returns the still-reserved part. The caller holds auth.mu and has checked
// the ticket is in BudgetTicketReserved state.
func (t *BudgetTicket) refundReservedLocked() int64 {
	authority := t.auth
	account := authority.accounts[t.category]
	returned := t.reserved
	if account != nil {
		account.reserved -= returned
		if t.borrow {
			account.borrowReserved -= returned
			authority.sharedBorrowed[t.unit] -= returned
		}
	}
	t.reserved = 0
	t.closeLocked()
	return returned
}

// Commit turns some or all of the reservation into Used.
//
// actual must be in [0, reserved]. The difference reserved-actual is returned in the same
// operation (receipt.Returned); only actual counts towards Used, Peak or aggregate totals. A
// Commit whose ticket version is older than the authority's current version is rejected with
// ErrBudgetStale: the whole reservation is returned, nothing is charged, and the ticket is closed.
// Commit after any terminal state (or twice) is ErrBudgetTicketInactive.
//
// When actual is zero the ticket closes immediately (nothing is held). Otherwise it becomes
// BudgetTicketCommitted and must later be balanced by Release (possibly gradually via Shrink).
func (t *BudgetTicket) Commit(actual int64) (BudgetReceipt, error) {
	if t == nil || t.auth == nil {
		return BudgetReceipt{}, ErrBudgetTicketInactive
	}
	authority := t.auth
	authority.mu.Lock()
	defer authority.mu.Unlock()

	if t.state == BudgetTicketClosed || t.state == BudgetTicketCommitted {
		receipt := t.receiptLocked()
		if t.state == BudgetTicketClosed {
			return receipt, ErrBudgetTicketInactive
		}
		// Committing a committed ticket is a second Commit: no state or ledger change.
		return receipt, ErrBudgetTicketInactive
	}
	receipt := t.receiptLocked()
	if actual < 0 || actual > t.reserved {
		return receipt, ErrBudgetInvalidAmount
	}

	account := authority.accounts[t.category]
	if t.version != authority.snapshot.Version {
		returned := t.refundReservedLocked()
		if account != nil {
			account.staleRejects++
		}
		receipt.State = BudgetTicketClosed
		receipt.Returned = returned
		receipt.Held = 0
		return receipt, ErrBudgetStale
	}

	if account == nil {
		// Should be impossible: a ticket is only created from a published category, and Publish
		// refuses to remove a category with usage. Return everything rather than charging a
		// missing account.
		returned := t.refundReservedLocked()
		receipt.State = BudgetTicketClosed
		receipt.Returned = returned
		receipt.Held = 0
		return receipt, ErrBudgetStale
	}

	oldReserved := t.reserved
	remainder := oldReserved - actual
	account.reserved -= oldReserved
	account.used += actual
	if t.borrow {
		account.borrowReserved -= oldReserved
		account.borrowUsed += actual
		authority.sharedBorrowed[t.unit] -= remainder
	}
	t.reserved = 0
	t.held = actual
	account.committed++
	if actual == 0 {
		t.closeLocked()
		account.released++
	} else {
		t.state = BudgetTicketCommitted
	}
	receipt.State = t.state
	receipt.Charged = actual
	receipt.Returned = remainder
	receipt.Held = actual
	return receipt, nil
}

// Cancel returns a reservation that was never committed. It is only valid from Reserved; a
// committed ticket must go through Release/Shrink. Cancel on an already closed ticket is an
// idempotent no-op (nil error, Returned 0), so a double Cancel can never double-refund.
func (t *BudgetTicket) Cancel() (BudgetReceipt, error) {
	if t == nil || t.auth == nil {
		return BudgetReceipt{}, nil
	}
	authority := t.auth
	authority.mu.Lock()
	defer authority.mu.Unlock()

	switch t.state {
	case BudgetTicketClosed:
		return t.receiptLocked(), nil
	case BudgetTicketCommitted:
		return t.receiptLocked(), ErrBudgetTicketState
	}
	receipt := t.receiptLocked()
	returned := t.refundReservedLocked()
	if account := authority.accounts[t.category]; account != nil {
		account.cancelled++
	}
	receipt.State = BudgetTicketClosed
	receipt.Returned = returned
	receipt.Held = 0
	return receipt, nil
}

// Release returns the ticket's still-held (or, before Commit, still-reserved) amount exactly once.
//
// It accepts both Reserved (failure return without a separate Cancel) and Committed tickets, and
// is an idempotent no-op after the ticket is Closed. This is the single cleanup callers can defer
// after Reserve. An owner returns only what this ticket actually holds: Release never affects
// another ticket's usage.
func (t *BudgetTicket) Release() (BudgetReceipt, error) {
	if t == nil || t.auth == nil {
		return BudgetReceipt{}, nil
	}
	authority := t.auth
	authority.mu.Lock()
	defer authority.mu.Unlock()

	switch t.state {
	case BudgetTicketClosed:
		return t.receiptLocked(), nil
	case BudgetTicketReserved:
		receipt := t.receiptLocked()
		returned := t.refundReservedLocked()
		if account := authority.accounts[t.category]; account != nil {
			account.cancelled++
		}
		receipt.State = BudgetTicketClosed
		receipt.Returned = returned
		receipt.Held = 0
		return receipt, nil
	case BudgetTicketCommitted:
		receipt := t.receiptLocked()
		returned := t.held
		if account := authority.accounts[t.category]; account != nil {
			account.used -= returned
			if t.borrow {
				account.borrowUsed -= returned
				authority.sharedBorrowed[t.unit] -= returned
			}
			account.released++
		}
		t.held = 0
		t.closeLocked()
		receipt.State = BudgetTicketClosed
		receipt.Returned = returned
		receipt.Held = 0
		return receipt, nil
	default:
		return t.receiptLocked(), ErrBudgetTicketState
	}
}

// Shrink returns part of a committed amount while keeping the rest held. It is only valid from
// Committed and 0 < amount <= Held. Reaching zero held closes the ticket (equivalent to Release of
// that remainder). It is the primitive a cooperative owner calls after seeing Revoked.
func (t *BudgetTicket) Shrink(amount int64) (BudgetReceipt, error) {
	if t == nil || t.auth == nil {
		return BudgetReceipt{}, ErrBudgetTicketInactive
	}
	authority := t.auth
	authority.mu.Lock()
	defer authority.mu.Unlock()

	if t.state != BudgetTicketCommitted {
		return t.receiptLocked(), ErrBudgetTicketState
	}
	if amount <= 0 || amount > t.held {
		return t.receiptLocked(), ErrBudgetInvalidAmount
	}
	account := authority.accounts[t.category]
	if account != nil {
		account.used -= amount
		if t.borrow {
			account.borrowUsed -= amount
			authority.sharedBorrowed[t.unit] -= amount
		}
	}
	t.held -= amount
	receipt := t.receiptLocked()
	if t.held == 0 {
		t.closeLocked()
		if account != nil {
			account.released++
		}
	}
	receipt.State = t.state
	receipt.Returned = amount
	return receipt, nil
}

// BudgetCategoryStats is one category's ledger view. Borrowed is the part of Used+Reserved that
// came from Borrow tickets. Debt is the amount by which Used+Reserved exceeds Cap+Borrow (the
// effective ceiling); lowering only Cap does not cut Used, it turns the excess into Debt and makes
// new reservations fail until enough is released. Peak is the highest Used+Reserved ever promised
// (it includes a reservation that was later partly or wholly cancelled/returned; it is not current
// usage). All amounts are in the category's Unit and must not be added to another unit's totals.
type BudgetCategoryStats struct {
	Unit           BudgetUnit
	Floor          int64
	Cap            int64
	Borrow         int64
	Used           int64
	Reserved       int64
	Borrowed       int64
	Debt           int64
	Peak           int64
	Granted        uint64
	Committed      uint64
	Cancelled      uint64
	Released       uint64
	Refused        uint64
	StaleRejects   uint64
	OpenTickets    int
	RevokedTickets int
}

// BudgetUnitStats is the ONLY aggregation level across categories. Used/Reserved/Borrowed/Debt
// sum only categories whose published Unit equals this bucket's key. Byte totals therefore never
// include count or unknown-unit objects. Shared* is that unit's single borrowing pool.
type BudgetUnitStats struct {
	Used            int64
	Reserved        int64
	Borrowed        int64
	Debt            int64
	SharedLimit     int64
	SharedBorrowed  int64
	SharedAvailable int64
	SharedDebt      int64
}

// BudgetStats is a consistent snapshot of the ledger plus the published policy that shapes it.
type BudgetStats struct {
	Version        BudgetVersion
	Level          Level
	Valid          bool
	Generation     uint64
	Categories     map[BudgetCategory]BudgetCategoryStats
	Units          map[BudgetUnit]BudgetUnitStats
	OpenTickets    int
	RevokedTickets int
}

// Stats reads the ledger and the current snapshot under the authority lock. It is diagnostics and
// acceptance evidence; no decision reads it to admit work (Reserve does that atomically).
func (a *BudgetAuthority) Stats() BudgetStats {
	if a == nil {
		return BudgetStats{Categories: map[BudgetCategory]BudgetCategoryStats{}, Units: map[BudgetUnit]BudgetUnitStats{}}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.ensureLocked()

	stats := BudgetStats{
		Version:    a.snapshot.Version,
		Level:      a.snapshot.Level,
		Valid:      a.snapshot.Valid,
		Generation: a.snapshot.Generation,
		Categories: make(map[BudgetCategory]BudgetCategoryStats),
		Units:      make(map[BudgetUnit]BudgetUnitStats),
	}

	seenCategory := make(map[BudgetCategory]bool, len(a.snapshot.Limits))
	for category, limit := range a.snapshot.Limits {
		account := a.accounts[category]
		stats.Categories[category] = budgetCategoryStats(category, account, limit)
		seenCategory[category] = true
	}
	for category, account := range a.accounts {
		if seenCategory[category] {
			continue
		}
		stats.Categories[category] = budgetCategoryStats(category, account, BudgetLimit{Unit: account.unit})
	}

	for ticket := range a.openTickets {
		if ticket == nil {
			continue
		}
		stats.OpenTickets++
		isRevoked := ticket.revoked.Load()
		if isRevoked {
			stats.RevokedTickets++
		}
		categoryStats, exists := stats.Categories[ticket.category]
		if !exists {
			continue
		}
		categoryStats.OpenTickets++
		if isRevoked {
			categoryStats.RevokedTickets++
		}
		stats.Categories[ticket.category] = categoryStats
	}

	units := make(map[BudgetUnit]bool)
	for _, categoryStats := range stats.Categories {
		units[categoryStats.Unit] = true
	}
	for unit := range a.snapshot.Shared {
		units[unit] = true
	}
	for unit := range a.sharedBorrowed {
		units[unit] = true
	}
	for unit := range units {
		unitStats := BudgetUnitStats{}
		unitStats.SharedLimit = a.snapshot.Shared[unit]
		unitStats.SharedBorrowed = a.sharedBorrowed[unit]
		if unitStats.SharedBorrowed > unitStats.SharedLimit {
			unitStats.SharedDebt = unitStats.SharedBorrowed - unitStats.SharedLimit
		} else {
			unitStats.SharedAvailable = unitStats.SharedLimit - unitStats.SharedBorrowed
		}
		for _, categoryStats := range stats.Categories {
			if categoryStats.Unit != unit {
				continue
			}
			unitStats.Used += categoryStats.Used
			unitStats.Reserved += categoryStats.Reserved
			unitStats.Borrowed += categoryStats.Borrowed
			unitStats.Debt += categoryStats.Debt
		}
		stats.Units[unit] = unitStats
	}
	return stats
}

func budgetCategoryStats(category BudgetCategory, account *budgetAccount, limit BudgetLimit) BudgetCategoryStats {
	stats := BudgetCategoryStats{
		Unit:   limit.Unit,
		Floor:  limit.Floor,
		Cap:    limit.Cap,
		Borrow: limit.Borrow,
	}
	if account == nil {
		return stats
	}
	stats.Unit = account.unit
	stats.Used = account.used
	stats.Reserved = account.reserved
	stats.Borrowed = account.borrowUsed + account.borrowReserved
	stats.Peak = account.peak
	stats.Granted = account.granted
	stats.Committed = account.committed
	stats.Cancelled = account.cancelled
	stats.Released = account.released
	stats.Refused = account.refused
	stats.StaleRejects = account.staleRejects
	outstanding := account.used + account.reserved
	ceiling := limit.Cap + limit.Borrow
	if outstanding > ceiling {
		stats.Debt = outstanding - ceiling
	}
	return stats
}
