package adapter

// IOSMemoryFusePlatformReporter is an optional capability implemented by a
// platform wrapper. It is deliberately separate from PlatformInterface and
// from the tunnel-failure reporter. Generation is the OOM Service lifecycle
// generation bound at Start; implementations reject a stale emit.
type IOSMemoryFusePlatformReporter interface {
	CanReportIOSMemoryFuse() bool
	BindIOSMemoryFuseGeneration(generation uint64)
	ReportIOSMemoryFuse(generation uint64, footprintBytes uint64) bool
}
