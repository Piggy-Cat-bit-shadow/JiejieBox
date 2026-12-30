package adapter

// IOSMemoryFusePlatformReporter is an optional capability implemented by a
// platform wrapper. It is deliberately separate from PlatformInterface and
// from the tunnel-failure reporter. Bind snapshots the actual published tunnel
// generation and captures that same identity for emit; Generation is not the
// OOM Service lifecycle generation. Implementations reject a stale emit.
type IOSMemoryFusePlatformReporter interface {
	CanReportIOSMemoryFuse() bool
	// BindIOSMemoryFuseGeneration snapshots the actual published tunnel
	// generation for this binding. It returns false when no tunnel is published.
	BindIOSMemoryFuseGeneration() (uint64, bool)
	ReportIOSMemoryFuse(generation uint64, footprintBytes uint64) bool
}
