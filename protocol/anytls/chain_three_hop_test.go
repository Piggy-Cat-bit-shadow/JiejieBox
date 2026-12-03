package anytls

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/resourceguard"
	M "github.com/sagernet/sing/common/metadata"

	"github.com/stretchr/testify/require"
)

// H7's end-to-end shape: a chain of three hops whose MIDDLE hop is a real AnyTLS dial must get
// through with Limit=1 and Queue=0.
//
// The existing coverage was one outer permit plus one inner AnyTLS seam. A real chain crosses
// three expensive creations — the outer TLS handshake, the AnyTLS session the outer dial detours
// through, and the inner TLS handshake that session performs — and each of them asks admission in
// production. With one slot and no queue, any hop that re-asks the gate instead of reusing the
// held-permit marker is refused immediately, so this fails loudly rather than timing out.
//
// The outer and inner seams run resourceguard.AdmitCreation directly: that is the exact body
// common/tls's handshakeWithAdmission runs around a handshake (the function itself is unexported
// in another package). The middle seam is the production AnyTLS wrapper, dialWithAdmissionFor.
func TestAThreeHopChainWithARealAnyTLSHopUsesOnePermit(t *testing.T) {
	guard := resourceguard.NewGuard(resourceguard.Config{
		Limit:           1,
		Queue:           0,
		Wait:            50 * time.Millisecond,
		DemoteAfter:     time.Second,
		StarvationAfter: time.Second,
	}, func() resourceguard.Level { return resourceguard.LevelNormal })

	var order []string
	var heldAtSeam []bool

	err := guard.AdmitCreation(context.Background(), "outer-tls", func(outerCtx context.Context) error {
		order = append(order, "outer-tls")
		heldAtSeam = append(heldAtSeam, resourceguard.HasHeldPermit(outerCtx))
		// The outer hop detours through an AnyTLS outbound: this is the production seam, and the
		// session it creates performs the inner handshake below.
		_, dialErr := dialWithAdmissionFor(outerCtx, guard, "anytls-server", func(hopCtx context.Context, destination M.Socksaddr) (net.Conn, error) {
			order = append(order, "anytls")
			heldAtSeam = append(heldAtSeam, resourceguard.HasHeldPermit(hopCtx))
			innerErr := guard.AdmitCreation(hopCtx, "inner-tls", func(innerCtx context.Context) error {
				order = append(order, "inner-tls")
				heldAtSeam = append(heldAtSeam, resourceguard.HasHeldPermit(innerCtx))
				// The control: the one slot is genuinely held, so a creation that starts from an
				// unmarked context must be refused. Without this the green chain could just mean
				// the gate was never armed.
				controlErr := guard.AdmitCreation(context.Background(), "control", func(context.Context) error {
					order = append(order, "control")
					return nil
				})
				require.ErrorIs(t, controlErr, resourceguard.ErrQueueFull)
				return nil
			})
			if innerErr != nil {
				return nil, innerErr
			}
			return nil, nil
		}, M.Socksaddr{})
		return dialErr
	})
	require.NoError(t, err, "a three-hop chain through AnyTLS was refused by its own outer permit")
	require.Equal(t, []string{"outer-tls", "anytls", "inner-tls"}, order)
	require.Equal(t, []bool{true, true, true}, heldAtSeam,
		"the held-permit marker did not survive the AnyTLS seam")
	require.False(t, resourceguard.HasHeldPermit(context.Background()),
		"the marker leaked out of the dial")

	stats := guard.Stats().Gate
	require.EqualValues(t, 1, stats.Admitted, "the chain took more than one slot")
	require.EqualValues(t, 2, stats.Requested, "the chain asked the gate more than once plus the control")
	require.EqualValues(t, 1, stats.Refused, "only the control should have been refused")
	require.EqualValues(t, 1, stats.Released)
	require.Zero(t, stats.Inflight, "the chain leaked a permit")
}
