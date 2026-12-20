package route

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	R "github.com/sagernet/sing-box/route/rule"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

func guardBenchmarkRules(count int) []adapter.Rule {
	rules := make([]adapter.Rule, count)
	action := &R.RuleActionRoute{Outbound: "direct"}
	for index := range rules {
		rules[index] = &fixedRule{action: action}
	}
	return rules
}

// BenchmarkPacketDestinationGuardCacheHitRules measures the per-datagram cost
// paid on an already-authorised destination (the steady-state cache hit) as
// the rule slice grows. The clock is fixed so the 1s TTL cannot turn a repeat
// into a miss during the measurement.
func BenchmarkPacketDestinationGuardCacheHitRules(b *testing.B) {
	for _, count := range []int{0, 100, 1000, 5000} {
		b.Run(fmt.Sprintf("rules=%d", count), func(b *testing.B) {
			ctx := context.Background()
			router := &Router{
				ctx:            ctx,
				rules:          guardBenchmarkRules(count),
				ruleNeedsPaths: make([]bool, count),
			}
			guard := newPacketDestinationGuard(ctx, router, nil, adapter.InboundContext{Network: N.NetworkUDP}, nil)
			fixedNow := time.Unix(1700000000, 0)
			guard.now = func() time.Time { return fixedNow }
			destination := M.ParseSocksaddr("203.0.113.10:443")
			if !guard.permits(destination) {
				b.Fatal("priming the cache failed")
			}
			b.ReportAllocs()
			b.ResetTimer()
			for index := 0; index < b.N; index++ {
				if !guard.permits(destination) {
					b.Fatal("cache hit refused")
				}
			}
		})
	}
}
