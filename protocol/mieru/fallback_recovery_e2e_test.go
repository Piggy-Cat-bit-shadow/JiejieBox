package mieru

import (
	"context"
	"testing"
	"time"

	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/stretchr/testify/require"
)

// The real-consumer form of the M03 recovery gap: the selector is already in
// the secondary-preferred cooldown, the primary TCP server is reachable, and
// the secondary UDP endpoint is a blackhole. The secondary attempt uses its
// full per-attempt budget, then the bounded recovery probe must succeed on the
// primary and this same request must carry data instead of failing for the
// rest of the cooldown.
func TestMieruFallbackSecondaryFailureRecoversPrimaryWithinCooldown(t *testing.T) {
	primaryPort := freePortForBothTransports(t)
	secondaryPort := differentFreePort(t, primaryPort)
	startTestInbound(t, inboundOptionsForPort(primaryPort, "tcp"))
	startBlackholeUDP(t, secondaryPort)
	outboundInstance, _ := startTestOutbound(t, fallbackOutboundOptions(primaryPort, "tcp", secondaryPort, "udp"))
	now := time.Unix(8100, 0)
	outboundInstance.fallback.now = func() time.Time { return now }
	outboundInstance.fallback.report(outboundInstance.fallback.snapshot().Generation, fallbackPrimary, false, dialTransportFailure)
	require.Equal(t, fallbackSecondary, outboundInstance.fallback.snapshot().Preferred)
	require.False(t, now.After(outboundInstance.fallback.snapshot().PrimaryUntil))

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	destination := M.ParseSocksaddr("192.0.2.76:443")
	start := time.Now()
	conn, err := outboundInstance.DialContext(ctx, N.NetworkTCP, destination)
	require.NoError(t, err)
	t.Logf("secondary attempt + recovered primary probe took %s", time.Since(start))
	readAndWriteEcho(t, conn, "recovered-primary-in-cooldown")

	snapshot := outboundInstance.fallback.snapshot()
	require.Equal(t, fallbackPrimary, snapshot.Preferred)
	require.GreaterOrEqual(t, snapshot.Probes, uint64(1))
	require.False(t, snapshot.Probing)
	require.NoError(t, conn.Close())
	require.NoError(t, outboundInstance.Close())
}
