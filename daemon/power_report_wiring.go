package daemon

import (
	"github.com/sagernet/sing-box/service/oomkiller"
	"github.com/sagernet/sing-box/service/powerreport"
	singtun "github.com/sagernet/sing-tun"
)

// daemonPowerReportMemoryPressure maps the oomkiller/tun band into the recorder's small enum. It
// mirrors experimental/libbox.mapPowerReportMemoryPressure; the daemon cannot import libbox
// (libbox imports daemon), so this pure mapping is kept next to the lifecycle wiring that uses it.
func daemonPowerReportMemoryPressure(pressure singtun.MemoryPressure) powerreport.MemoryPressure {
	switch pressure {
	case singtun.MemoryPressureCritical:
		return powerreport.MemoryPressureCritical
	case singtun.MemoryPressureWarning:
		return powerreport.MemoryPressureWarning
	case singtun.MemoryPressureNone:
		return powerreport.MemoryPressureNormal
	default:
		return powerreport.MemoryPressureUnknown
	}
}

// installPowerReportPressureHooksLocked is called only with powerReportAccess held and only when
// the OOM service and active recorder are both present. The closures capture the manager pointer;
// manager methods re-read the active recorder, so recording-off and recorder replacement remain
// safe even if a hook invocation already started. Caller holds powerReportAccess.
func (i *Instance) installPowerReportPressureHooksLocked() {
	manager := i.powerReportManager
	oomService := i.powerReportOOM
	if manager == nil || oomService == nil {
		return
	}
	oomService.SetPowerReportHooks(
		func() {
			// Read the Service's live band after publication (authority or atom) rather than
			// mapping a timer-local copy that may disagree with the public pressure callback.
			manager.RecordMemoryPressure(daemonPowerReportMemoryPressure(oomService.MemoryPressure()))
		},
		func() {
			// Non-blocking coalesced request; it never waits for the optional provider.
			manager.RequestResourceSnapshot("before-reclaim")
		},
		func(sample oomkiller.PowerReportPollObservation) {
			// Existing OOM poll scalar facts only: add to the bounded recent ring without
			// sampling a full snapshot, starting a profile or notifying another wake.
			manager.RecordPollObservation(sample.ObservationSeq, sample.ObservedAt,
				sample.FootprintBytes, sample.FootprintValid,
				uint64(sample.Goroutines), int64(sample.Connections), sample.ConnectionsValid)
		},
	)
}
