//go:build with_naive_outbound

package naive

import (
	"context"
	"errors"
	"testing"

	"github.com/sagernet/cronet-go"

	outboundadapter "github.com/sagernet/sing-box/adapter/outbound"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

// failingPrimaryFactory is a primary slot that cannot start at all: the shape of a cold Cronet
// initialisation failure, or of an engine creation the platform refused.
type failingPrimaryFactory struct {
	err error
}

func (f *failingPrimaryFactory) create() (naiveEngine, error) {
	return nil, f.err
}

// countingH2Client is a QUIC-disabled engine that can serve CONNECTs. It records how many times the
// H2 fallback was asked to dial, which is what separates "the fallback served the flow" from "the
// flow failed without ever trying it".
type countingH2Client struct {
	dials int
}

func (c *countingH2Client) DialEarly(_ context.Context, _ M.Socksaddr) (cronet.NaiveConn, error) {
	c.dials++
	return &fakeNaiveConn{}, nil
}

func (c *countingH2Client) DialEarlyWithQUIC(_ context.Context, _ M.Socksaddr, _ bool) (cronet.NaiveConn, error) {
	c.dials++
	return &fakeNaiveConn{}, nil
}

func (c *countingH2Client) Close() error         { return nil }
func (c *countingH2Client) CloseAllConnections() {}

// TestAHealthyH2FallbackServesWhenThePrimaryEngineCannotStart pins H3-02: the fallback engine is an
// INDEPENDENT engine, so a primary that cannot start must not deny the flow the H2 path.
//
// On H0 the dial path acquired the primary first and returned its error unchanged, so a cold engine
// failure turned every new flow into a failure even though the QUIC-disabled engine was ready to
// serve it. The `dials` assertion is the negative control: an implementation that falls back only
// after a failed H3 ATTEMPT (and not after a failed engine START) leaves it at zero.
func TestAHealthyH2FallbackServesWhenThePrimaryEngineCannotStart(t *testing.T) {
	primaryStartErr := errors.New("cold engine start refused")
	fallbackClient := &countingH2Client{}
	outbound := &Outbound{
		Adapter:      outboundadapter.NewAdapter(C.TypeNaive, "h2-only-serve", []string{N.NetworkTCP, N.NetworkUDP}, nil),
		ctx:          context.Background(),
		logger:       logger.NOP(),
		fallbackToH2: true, // the opt-in this whole path exists for
		primary:      newEngineHolder((&failingPrimaryFactory{err: primaryStartErr}).create),
		h2Fallback: newH2FallbackClient(func() (naiveH2Client, error) {
			return fallbackClient, nil
		}),
	}

	conn, err := outbound.DialContext(context.Background(), N.NetworkTCP, M.ParseSocksaddr("example.com:443"))
	require.NoError(t, err, "a healthy H2 fallback must serve the flow when the primary engine cannot start")
	require.NotNil(t, conn)
	require.Equal(t, 1, fallbackClient.dials, "the H2 fallback must be dialled exactly once")
	require.NoError(t, conn.Close())
}

// TestBothPathsFailingReturnsBothReasons pins the other half of H3-02: when the primary cannot
// start AND the H2 engine cannot be created, the caller gets one error naming both, and the dial
// path must not panic on a nil primary client.
func TestBothPathsFailingReturnsBothReasons(t *testing.T) {
	primaryStartErr := errors.New("cold engine start refused")
	h2CreateErr := errors.New("H2 engine creation refused")
	outbound := &Outbound{
		Adapter:      outboundadapter.NewAdapter(C.TypeNaive, "h2-create-fails", []string{N.NetworkTCP, N.NetworkUDP}, nil),
		ctx:          context.Background(),
		logger:       logger.NOP(),
		fallbackToH2: true,
		primary:      newEngineHolder((&failingPrimaryFactory{err: primaryStartErr}).create),
		h2Fallback: newH2FallbackClient(func() (naiveH2Client, error) {
			return nil, h2CreateErr
		}),
	}

	conn, err := outbound.DialContext(context.Background(), N.NetworkTCP, M.ParseSocksaddr("example.com:443"))
	require.Error(t, err)
	require.Nil(t, conn)
	require.Contains(t, err.Error(), h2CreateErr.Error())
	require.Contains(t, err.Error(), primaryStartErr.Error())
}
