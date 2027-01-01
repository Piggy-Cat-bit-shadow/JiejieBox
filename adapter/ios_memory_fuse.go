package adapter

// IOSMemoryFusePlatformReporter is an optional capability implemented by a
// platform wrapper. It is deliberately separate from PlatformInterface and
// from the tunnel-failure reporter. Bind snapshots the actual published tunnel
// generation and captures that same identity for emit; Generation is not the
// OOM Service lifecycle generation. Implementations reject a stale emit.
type IOSMemoryFusePlatformReporter interface {
	CanReportIOSMemoryFuse() bool
	// HasIOSMemoryFuseReporter reports installed capability plus a valid current
	// generation snapshot. Apply does not suspend it; only replacement/stop
	// retires the binding. It is false for a published-TUN/generation snapshot
	// with no installed reporter.
	HasIOSMemoryFuseReporter() bool
	// BindIOSMemoryFuseGeneration snapshots the actual published tunnel
	// generation for this binding. It returns false when no tunnel is published.
	BindIOSMemoryFuseGeneration() (uint64, bool)
	// ReportIOSMemoryFuse invokes the host terminal path with the bound numeric
	// identity. True means the host terminal gate acknowledged/recorded it.
	// False leaves one pending copy only if the host rejected the callback. Apply
	// itself never suspends delivery. The OOM claim remains irreversible and will
	// not emit a duplicate; replacement/stop discards the pending old event.
	ReportIOSMemoryFuse(generation uint64, footprintBytes uint64) bool
}
