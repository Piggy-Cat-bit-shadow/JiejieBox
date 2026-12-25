package box

import (
	"context"
	"sync"

	"github.com/sagernet/sing-box/common/uploadbudget"
	"github.com/sagernet/sing-box/transport/v2rayxhttp"
)

// uploadBudgetDatagramCapacity is the Box-wide bound on MASQUE DATAGRAM payload that has been
// dequeued from a TUN device and is waiting behind a QUIC DATAGRAM queue.
//
// # Where the number comes from
//
// It is a quarter of the per-device TUN outbound budget (sing-tun's
// DefaultMemoryTunMaxQueuedBytes = 8 MiB): the device already bounds what it has NOT yet handed
// over, and this budget bounds what every endpoint of the Box has handed over but the QUIC queue has
// not yet accepted. A quarter of the device bound is the same relationship the XHTTP shared pool
// uses (its main pool is four streams' worth of the per-stream bound), and it is enough for about
// eleven TUN read bursts (64 packets x ~1.4 KiB each) to be in flight at once, which is far above
// the steady state and still a bounded aggregate.
const uploadBudgetDatagramCapacity = 2 << 20

// withBoxUploadBudgets installs both of the Box's upload budgets into the construction context:
// the XHTTP packet-up provider, and the shared budget for HTTP/3 DATAGRAM payloads.
//
// # Why one function
//
// They are the two halves of the same question - "how much upload may this Box hold outside its
// protocol queues" - and the protocols reach them through the same context. Keeping the
// installation in one place is what lets a Box-level test assert both are present without building
// an XHTTP or MASQUE outbound, and it is what keeps a future third consumer from inventing a
// context key of its own.
func withBoxUploadBudgets(ctx context.Context, holder *boxUploadBudget) context.Context {
	ctx = v2rayxhttp.WithUploadBudgetProvider(ctx, holder)
	return uploadbudget.WithContext(ctx, holder.datagramBudget())
}

// The Box-scoped packet-up upload budget.
//
// Each XHTTP client used to own one upload pool, so a Box with N XHTTP outbounds bounded
// N times the memory. The transport now asks the construction context for a shared
// budget (v2rayxhttp.WithUploadBudgetProvider); this holder is what the Box puts there.
//
// # Why a holder instead of the budget itself
//
// The budget is sized from a client's own pool policy (sc_max_each_post_bytes), which is
// only known when the first XHTTP client is constructed - after the Box has created its
// context but before any traffic. The holder creates it on that first request and returns
// the same one for every later client, so the Box needs no second copy of the policy and
// no option/ABI change.
//
// # Heterogeneous outbounds
//
// The FIRST XHTTP client fixes the aggregate's sizing. Later XHTTP outbounds with a
// different sc_max_each_post_bytes keep their own per-stream bound but share that
// aggregate; a Box that really needs per-outbound aggregates should give those outbounds
// their own Box (or the transport could grow a per-sizing map - deliberately not invented
// until a configuration needs it).
type boxUploadBudget struct {
	access   sync.Mutex
	budget   *v2rayxhttp.UploadBudget
	requests int
	// datagram is the shared MASQUE DATAGRAM budget. It is created eagerly (the capacity is a
	// constant, not derived from a client's policy), so a Box that never builds a MASQUE endpoint
	// pays one small struct and nothing else.
	datagram *uploadbudget.Budget
}

func newBoxUploadBudget() *boxUploadBudget {
	return &boxUploadBudget{datagram: uploadbudget.New(uploadBudgetDatagramCapacity)}
}

// datagramBudget is the one MASQUE DATAGRAM budget of this Box. It never returns nil for a holder
// built by newBoxUploadBudget; a nil holder (or a Box built before this field existed) reports nil
// and every consumer keeps its previous behaviour.
func (b *boxUploadBudget) datagramBudget() *uploadbudget.Budget {
	if b == nil {
		return nil
	}
	b.access.Lock()
	defer b.access.Unlock()
	return b.datagram
}

// UploadBudgetFor implements v2rayxhttp.UploadBudgetProvider: one budget for the whole
// Box, created from the first client's sizing.
func (b *boxUploadBudget) UploadBudgetFor(sizing v2rayxhttp.UploadBudgetSizing) *v2rayxhttp.UploadBudget {
	if b == nil {
		return nil
	}
	b.access.Lock()
	defer b.access.Unlock()
	b.requests++
	if b.budget == nil {
		b.budget = sizing.NewBudget()
	}
	return b.budget
}

// requestCount reports how many XHTTP clients asked for the budget. A Box with two XHTTP
// outbounds calls it twice and still holds one budget; diagnostics and the root test use
// the count to tell "shared" from "never bound".
func (b *boxUploadBudget) requestCount() int {
	if b == nil {
		return 0
	}
	b.access.Lock()
	defer b.access.Unlock()
	return b.requests
}

// snapshot reports the shared budget's accounting, or a zero snapshot when no XHTTP
// client was ever constructed. Diagnostics read it; a test uses it to prove the clients
// actually charged one ledger.
func (b *boxUploadBudget) snapshot() v2rayxhttp.UploadBudgetSnapshot {
	if b == nil {
		return v2rayxhttp.UploadBudgetSnapshot{}
	}
	b.access.Lock()
	defer b.access.Unlock()
	if b.budget == nil {
		return v2rayxhttp.UploadBudgetSnapshot{}
	}
	return b.budget.Snapshot()
}

// queueSnapshot reports the per-stream packet-up queue aggregate of the same shared budget. It
// reads the budget pointer under the holder lock and releases it before taking the budget's own
// locks, so the report path never nests the holder lock with the streaming accounting.
func (b *boxUploadBudget) queueSnapshot() v2rayxhttp.UploadQueueSnapshot {
	if b == nil {
		return v2rayxhttp.UploadQueueSnapshot{}
	}
	b.access.Lock()
	budget := b.budget
	b.access.Unlock()
	if budget == nil {
		return v2rayxhttp.UploadQueueSnapshot{}
	}
	return budget.QueueSnapshot()
}

// XHTTPUploadBudgetStatus is the Box-wide packet-up upload budget as diagnostics see it:
// how many XHTTP clients asked for it (each asks once, at construction) and the shared
// ledger's snapshot. Queue is the aggregate of the packet-up stream queues that draw from that
// same budget (each stream once). A Box with two XHTTP outbounds reports Clients=2 and ONE
// snapshot; Queue.Observed is false when no XHTTP client constructed a budget.
type XHTTPUploadBudgetStatus struct {
	Clients  int
	Snapshot v2rayxhttp.UploadBudgetSnapshot
	Queue    v2rayxhttp.UploadQueueSnapshot
}

// XHTTPUploadBudgetStatus reports the Box's shared XHTTP upload budget. A Box that never
// constructed an XHTTP client reports the zero status: the budget is created on first
// use, not at assembly.
func (s *Box) XHTTPUploadBudgetStatus() XHTTPUploadBudgetStatus {
	if s == nil || s.uploadBudget == nil {
		return XHTTPUploadBudgetStatus{}
	}
	return XHTTPUploadBudgetStatus{
		Clients:  s.uploadBudget.requestCount(),
		Snapshot: s.uploadBudget.snapshot(),
		Queue:    s.uploadBudget.queueSnapshot(),
	}
}
