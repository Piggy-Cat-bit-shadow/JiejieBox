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

// EnableCopyBufferObservation makes new stream copies of this Box attach the optional sing
// capacity observer. It is called only by an active Power Report sampling callback, never by
// the diagnostics snapshot itself.
func (s *Box) EnableCopyBufferObservation() {
	if s != nil && s.connection != nil {
		s.connection.EnableCopyBufferObservation()
	}
}

// DisableCopyBufferObservation closes observation eligibility for new stream copies. Copies
// that already borrowed buffers keep their observer and settle into their original generation
// bucket at final Release.
func (s *Box) DisableCopyBufferObservation() {
	if s != nil && s.connection != nil {
		s.connection.DisableCopyBufferObservation()
	}
}

// CopyBufferObservationEnabled reports whether new stream copies currently attach the
// capacity observer. It is the eligibility flag, not a claim that any buffer is held.
func (s *Box) CopyBufferObservationEnabled() bool {
	return s != nil && s.connection != nil && s.connection.CopyBufferObservationEnabled()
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
