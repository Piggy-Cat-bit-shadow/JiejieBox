//go:build with_naive_outbound

package naive

import (
	"context"
	"errors"
	"testing"
	"time"

	outboundadapter "github.com/sagernet/sing-box/adapter/outbound"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

// countingPrimaryFactory counts how many times the dial path asked the primary engine to start. It
// always fails, because the point is not what the engine returns but whether the flow touched it at
// all: on a cooldown hit the flow is going over HTTP/2 and the primary is irrelevant to it.
type countingPrimaryFactory struct {
	calls int
	err   error
}

func (f *countingPrimaryFactory) create() (naiveEngine, error) {
	f.calls++
	return nil, f.err
}

// TestCooldownHitNeverAcquiresThePrimaryEngine pins the half of H3-02 that the old order missed.
//
// The previous dial path acquired the primary engine BEFORE consulting the cooldown window, so a
// node whose H3 window was already closed still paid for a primary start - and when that start was
// the thing that had failed (cold Cronet initialisation, an engine the platform refused), the flow
// that the fallback exists for waited on it before reaching a healthy independent H2.
//
// `primaryCalls` is the discriminator: zero proves the flow never depended on the engine that
// failed. On the old order it is 1 even though the H2 leg served the flow, which is exactly why the
// end-to-end "it worked" assertion alone could not catch this.
func TestCooldownHitNeverAcquiresThePrimaryEngine(t *testing.T) {
	primary := &countingPrimaryFactory{err: errors.New("cold engine start refused")}
	fallbackClient := &countingH2Client{}
	outbound := &Outbound{
		Adapter:      outboundadapter.NewAdapter(C.TypeNaive, "cooldown-serves", []string{N.NetworkTCP, N.NetworkUDP}, nil),
		ctx:          context.Background(),
		logger:       logger.NOP(),
		fallbackToH2: true,
		primary:      newEngineHolder(primary.create),
		h2Fallback: newH2FallbackClient(func() (naiveH2Client, error) {
			return fallbackClient, nil
		}),
	}
	// Arm the cooldown: a new CONNECT must go over HTTP/2 without trying H3 first.
	outbound.h3Fallback.brokenUntil = time.Now().Add(time.Minute)

	conn, err := outbound.DialContext(context.Background(), N.NetworkTCP, M.ParseSocksaddr("example.com:443"))
	require.NoError(t, err, "a cooldown hit must be served by the independent H2 engine")
	require.NotNil(t, conn)
	require.Equal(t, 0, primary.calls,
		"a cooldown hit must not acquire the primary engine: the flow is served by the standalone H2")
	require.Equal(t, 1, fallbackClient.dials, "the H2 fallback must be dialled exactly once")
	require.NoError(t, conn.Close())
}

// TestOpenWindowStillAcquiresThePrimaryEngine is the positive control for the branch above: with the
// window open the H3 attempt runs on the primary, so the engine must still be acquired. Without this
// the cooldown-first branch could be widened into "never use the primary" and no test would object.
func TestOpenWindowStillAcquiresThePrimaryEngine(t *testing.T) {
	primary := &countingPrimaryFactory{err: errors.New("cold engine start refused")}
	fallbackClient := &countingH2Client{}
	outbound := &Outbound{
		Adapter:      outboundadapter.NewAdapter(C.TypeNaive, "open-window-acquires", []string{N.NetworkTCP, N.NetworkUDP}, nil),
		ctx:          context.Background(),
		logger:       logger.NOP(),
		fallbackToH2: true,
		primary:      newEngineHolder(primary.create),
		h2Fallback: newH2FallbackClient(func() (naiveH2Client, error) {
			return fallbackClient, nil
		}),
	}

	conn, err := outbound.DialContext(context.Background(), N.NetworkTCP, M.ParseSocksaddr("example.com:443"))
	require.NoError(t, err, "a primary that cannot start must still fall back to H2")
	require.NotNil(t, conn)
	require.Equal(t, 1, primary.calls,
		"an open window needs the primary engine for the H3 attempt")
	require.Equal(t, 1, fallbackClient.dials)
	require.NoError(t, conn.Close())
}

// TestCooldownHitDoesNotDependOnThePrimaryComingUpAtAll is the same fact stated as a user result:
// the H2 leg answers even when the primary could not be created at all, and it never asks twice.
func TestCooldownHitDoesNotDependOnThePrimaryComingUpAtAll(t *testing.T) {
	primary := &countingPrimaryFactory{err: errors.New("engine creation refused")}
	fallbackClient := &countingH2Client{}
	outbound := &Outbound{
		Adapter:      outboundadapter.NewAdapter(C.TypeNaive, "cooldown-no-primary", []string{N.NetworkTCP, N.NetworkUDP}, nil),
		ctx:          context.Background(),
		logger:       logger.NOP(),
		fallbackToH2: true,
		primary:      newEngineHolder(primary.create),
		h2Fallback: newH2FallbackClient(func() (naiveH2Client, error) {
			return fallbackClient, nil
		}),
	}
	outbound.h3Fallback.brokenUntil = time.Now().Add(time.Minute)

	for i := 0; i < 3; i++ {
		conn, err := outbound.DialContext(context.Background(), N.NetworkTCP, M.ParseSocksaddr("example.com:443"))
		require.NoError(t, err)
		require.NotNil(t, conn)
		require.NoError(t, conn.Close())
	}
	require.Equal(t, 0, primary.calls, "three cooldown flows must not start the primary even once")
	require.Equal(t, 3, fallbackClient.dials)
}
