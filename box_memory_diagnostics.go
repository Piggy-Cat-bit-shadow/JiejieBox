package box

import (
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/outbound/catalog"
	"github.com/sagernet/sing-box/common/uploadbudget"
	"github.com/sagernet/sing-box/dns"
)

// BoxMemoryResourceDiagnostics is one immutable point-in-time gathering of the owner ledgers
// owned by this Box. Nested values retain their owner's units and coverage; they are deliberately
// separate fields and must never be summed into a byte estimate. It is read only from the
// existing Power Report sampling worker, not a scheduler or pressure hot path.
type BoxMemoryResourceDiagnostics struct {
	CapturedAt       time.Time
	Connection       adapter.ConnectionMemoryDiagnostics
	CarrierLeases    adapter.CarrierLeaseDiagnostics
	DNS              dns.MemoryDiagnostics
	TUN              adapter.TUNMemoryDiagnostics
	XHTTPUpload      XHTTPUploadBudgetStatus
	DatagramUpload   uploadbudget.Snapshot
	Catalog          catalog.Stats
	ResidencyOwners  adapter.ResidencySnapshot
	ResidencyObjects adapter.ResidencyObjectSnapshot
	DeferredInUse    int
}

// DatagramUploadBudgetStatus returns the Box-wide MASQUE datagram budget accounting. The
// snapshot is bounded scalar data; it never includes queued payload or quic-go private memory.
// A zero snapshot means this Box had no holder (or the test fixture did not create one).
func (s *Box) DatagramUploadBudgetStatus() uploadbudget.Snapshot {
	if s == nil || s.uploadBudget == nil {
		return uploadbudget.Snapshot{}
	}
	return s.uploadBudget.datagramBudget().Snapshot()
}

// MemoryResourceDiagnostics gathers the optional read-only snapshots exposed by the Box's
// actual owners. Missing capabilities remain zero/unavailable fields with their own meaning;
// this method never creates a Lazy outbound, dials, queries DNS, trims or signals a worker.
func (s *Box) MemoryResourceDiagnostics() BoxMemoryResourceDiagnostics {
	result := BoxMemoryResourceDiagnostics{CapturedAt: time.Now()}
	if s == nil {
		return result
	}
	if s.connection != nil {
		// The report's existing auxiliary sampler is the opt-in boundary for the sing
		// buffer-capacity hook: only after this point do new stream copies attach the
		// observer. A process that never samples the report pays no per-buffer callbacks.
		s.connection.EnableCopyBufferObservation()
		result.Connection = s.connection.ConnectionMemoryDiagnostics()
	}
	if s.outbound != nil {
		result.CarrierLeases = adapter.CollectCarrierLeaseDiagnostics(s.outbound.Outbounds())
	}
	if s.dnsRouter != nil {
		result.DNS = s.dnsRouter.MemoryDiagnostics()
	} else {
		result.DNS.CapturedAt = result.CapturedAt
	}
	if s.inbound != nil {
		result.TUN = adapter.CollectTUNMemoryDiagnostics(s.inbound)
	} else {
		result.TUN.CapturedAt = result.CapturedAt
	}
	result.XHTTPUpload = s.XHTTPUploadBudgetStatus()
	result.DatagramUpload = s.DatagramUploadBudgetStatus()
	if s.catalogStore != nil {
		result.Catalog = s.CatalogStats()
	}
	if s.referenceManager != nil {
		result.ResidencyOwners = s.referenceManager.ResidencySnapshot()
		result.ResidencyObjects = s.referenceManager.ObjectResidencySnapshot()
	}
	if s.outbound != nil {
		result.DeferredInUse = s.DeferredExpansionCount()
	}
	return result
}
