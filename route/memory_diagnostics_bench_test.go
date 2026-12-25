package route

import (
	"testing"

	"github.com/sagernet/sing-box/log"
)

// BenchmarkConnectionMemoryDiagnostics measures the added read path on an idle manager. It is the
// scalar-counter cost a periodic report pays; it is not a full Power Report sample benchmark.
func BenchmarkConnectionMemoryDiagnostics(b *testing.B) {
	manager := NewConnectionManager(log.NewNOPFactory().Logger())
	b.Cleanup(func() { _ = manager.Close() })
	b.ReportAllocs()
	b.ResetTimer()
	for index := 0; index < b.N; index++ {
		_ = manager.ConnectionMemoryDiagnostics()
	}
}
