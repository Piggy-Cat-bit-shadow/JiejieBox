package group

import (
	"context"
	"net"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json/badoption"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

// The forced health round a demotion asks for, end to end.
//
// # Why this file exists
//
// loadBalanceRetestValve is pinned on its own (TestLoadBalanceRetestValveThrottlesFromTheEndOfTheRun)
// and the URL-test group's forced-round shapes are pinned in urltest_context_test.go, but nothing
// joined the two: no test drove recordPenalty to the threshold and then observed the
// requestForcedRetest -> health.CheckOutbounds(ctx, force=true) hop. The ledger row g11-dsrt/RT07 is
// that missing join. The test comment the debt cites said it plainly - "the alternative, a real
// forced round, would need a health checker and a clock" - so this file supplies a real checker and
// a real measurement instead of another valve assertion.
//
// # What is real, and what is faked
//
// Real: LoadBalance.Start builds the URLTestGroup checker and stores it; the demotion path runs the
// group's own DialWithFailover; CheckOutbounds runs the production round (freshness gate, HTTP
// measurement, history write). Faked at the NETWORK boundary only: the member is a dialer double
// that fails the flow destinations and dials a loopback HTTP server for the probe, so "the probe ran"
// is a real HTTP 204 rather than an internal flag.

// probeWitnessOutbound is the member the group measures. It separates the two things the group asks
// of it - carrying a flow, and answering a probe - so the test can count them independently.
//
// Type() is "stub", the proxy-like kind: a synchronous errno from it is its OWN first hop, which is
// what makes the demotion path run (see stubOutbound's comment). A direct kind would classify the
// same errno as the destination's answer and refuse to penalise.
type probeWitnessOutbound struct {
	adapter.Outbound
	tag string

	access     sync.Mutex
	flowDials  int
	probeDials int
}

func (o *probeWitnessOutbound) Type() string      { return "stub" }
func (o *probeWitnessOutbound) Tag() string       { return o.tag }
func (o *probeWitnessOutbound) Network() []string { return []string{N.NetworkTCP, N.NetworkUDP} }

func (o *probeWitnessOutbound) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	if destination.Addr.IsLoopback() {
		// The health probe. Dialing the loopback server for real means the measurement exercises
		// the production HTTP path rather than a stand-in for it.
		o.access.Lock()
		o.probeDials++
		o.access.Unlock()
		var dialer net.Dialer
		return dialer.DialContext(ctx, network, destination.String())
	}
	o.access.Lock()
	o.flowDials++
	o.access.Unlock()
	// A path-dead member: this is the failure the ledger classifies as the member's own, which is
	// what drives the penalty to the demotion threshold.
	return nil, syscall.ENETUNREACH
}

func (o *probeWitnessOutbound) ListenPacket(context.Context, M.Socksaddr) (net.PacketConn, error) {
	return nil, syscall.ENETUNREACH
}

func (o *probeWitnessOutbound) counts() (flows int, probes int) {
	o.access.Lock()
	defer o.access.Unlock()
	return o.flowDials, o.probeDials
}

// TestADemotionStartsOneRealForcedHealthRound pins the whole hop the ledger row is about.
func TestADemotionStartsOneRealForcedHealthRound(t *testing.T) {
	server := newRecordingServer(t)
	witness := &probeWitnessOutbound{tag: "node-witness"}

	harness := newFailoverHarness(t)
	harness.add(witness)

	group := harness.group(t, "lb", nil, option.LoadBalanceOutboundOptions{
		Strategy: "round_robin",
		Failover: true,
		URL:      "http://" + server.address + "/generate_204",
		// Ten minutes, and PostStart is never called, so no periodic ticker exists at all. The
		// seeded evidence above is one minute old, so the periodic path would skip this member
		// anyway; the only producer of a measurement here is the demotion.
		Interval: badoption.Duration(10 * time.Minute),
	})
	require.NotNil(t, group.health.Load(), "a configured URL must install the health checker the demotion asks")

	// Fresh evidence, as a group that has just been checked would have. This is what separates the
	// two round shapes: the PERIODIC path skips a member whose evidence is younger than the interval
	// (urltest.go:2328), so a measurement observed below proves the round was FORCED.
	seeded := time.Now().Add(-time.Minute)
	harness.storage.StoreURLTestHistoryFor(witness.tag, group.healthScope, &adapter.URLTestHistory{
		Time:  seeded,
		Delay: 12,
	})

	ctx := failoverContext(t)
	for index := 0; index < loadBalancePenaltyThreshold; index++ {
		_, err := group.DialWithFailover(ctx, failoverMetadata("example.com"), N.NetworkTCP, failoverDestination())
		require.Error(t, err, "the only member's path is dead, so every flow fails")
	}
	require.Equal(t, loadBalancePenaltyThreshold, penaltyCountOf(group, witness.tag),
		"the demotion threshold is what asks for the round")

	// The round runs on a goroutine and performs a REAL HTTP round trip before it publishes. The
	// barrier must therefore be the publication, not the probe dial: waiting only for the dial left
	// the test reading history in the window between "probe dialled" and "measurement written", which
	// is the flake g11-dsrt/RT07 measured in full-package runs (dialled but not published).
	require.Eventually(t, func() bool {
		refreshed := harness.storage.LoadURLTestHistoryFor(witness.tag, group.healthScope)
		return refreshed != nil && refreshed.Time.After(seeded)
	}, 5*time.Second, 5*time.Millisecond,
		"the forced health round never published a measurement for the demoted member")

	// Read the counters at the publication barrier. A probe count of one is now a stable fact
	// rather than a race against the write: the round is over once it has published.
	flows, probes := witness.counts()
	require.Equal(t, loadBalancePenaltyThreshold, flows,
		"three flows must make three flow dials; the round must not be counted as a flow")
	require.Equal(t, 1, probes,
		"a demotion must run exactly ONE health round on its own checker; two would be a reconnect"+
			" storm asking the same question, and zero is the defect this row exists for")

	// The round really measured: it replaced the seeded evidence through the production write path.
	refreshed := harness.storage.LoadURLTestHistoryFor(witness.tag, group.healthScope)
	require.NotNil(t, refreshed)
	require.True(t, refreshed.Time.After(seeded),
		"the seeded evidence is still the newest, so no measurement was published")

	// And the valve still bounds it: the next demotion inside the two-minute window must not start
	// another round. This is the same fact the valve's unit test pins, now measured on the round.
	_, err := group.DialWithFailover(ctx, failoverMetadata("example.com"), N.NetworkTCP, failoverDestination())
	require.Error(t, err)
	// A negative barrier: the probe count must STAY at one for a window long enough to cover a
	// round's start, instead of sleeping and sampling once. A wrongly started round increments
	// `probes` before it can be observed by a single read after the sleep, which is the same class
	// of barrier error the publication wait above removes.
	require.Never(t, func() bool {
		_, currentProbes := witness.counts()
		return currentProbes != 1
	}, 500*time.Millisecond, 5*time.Millisecond,
		"a second demotion inside the window started another forced round; the valve must collapse "+
			"a burst into one round")
}
