package adapter

// IOSMemoryFusePlatformReporter is an optional capability implemented by a
// platform wrapper. It is deliberately separate from PlatformInterface and
// from the tunnel-failure reporter. Bind snapshots the actual published tunnel
// generation and captures that same identity for emit; Generation is not the
// OOM Service lifecycle generation. Implementations reject a stale emit.
type IOSMemoryFusePlatformReporter interface {
	CanReportIOSMemoryFuse() bool
	// HasIOSMemoryFuseReporter reports installed capability plus a valid bound
	// generation snapshot. Unlike CanReport it remains true while delivery is
	// temporarily suspended for an apply on the same live tunnel, so sampling
	// can still record an irreversible terminal claim for later acknowledgement.
	// It is false for a mere published-TUN/generation snapshot with no reporter.
	HasIOSMemoryFuseReporter() bool
	// BindIOSMemoryFuseGeneration snapshots the actual published tunnel
	// generation for this binding. It returns false when no tunnel is published.
	BindIOSMemoryFuseGeneration() (uint64, bool)
	// ReportIOSMemoryFuse invokes the host terminal path with the bound numeric
	// identity. True means the host terminal gate acknowledged/recorded it.
	// False leaves the one event pending inside the wrapper for the same tunnel
	// across a suspended retained apply; the OOM claim remains irreversible and
	// will not emit a duplicate. Replacement/stop discards the pending event.
	ReportIOSMemoryFuse(generation uint64, footprintBytes uint64) bool
}
