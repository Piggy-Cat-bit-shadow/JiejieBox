package group

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/sagernet/sing-box/common/urltest"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

type r254ProbeOutbound struct {
	adapter.Outbound
	tag     string
	network []string
	err     error
}

func (o *r254ProbeOutbound) Type() string      { return "r254-probe" }
func (o *r254ProbeOutbound) Tag() string       { return o.tag }
func (o *r254ProbeOutbound) Network() []string { return o.network }
func (o *r254ProbeOutbound) DialContext(context.Context, string, M.Socksaddr) (net.Conn, error) {
	return nil, o.err
}
func (o *r254ProbeOutbound) ListenPacket(context.Context, M.Socksaddr) (net.PacketConn, error) {
	return nil, o.err
}

func TestR254ProbeLocalOutcomeVsHealth(t *testing.T) {
	const link = "https://probe.example/generate_204"
	both := []string{N.NetworkTCP, N.NetworkUDP}
	cases := []struct {
		name       string
		network    []string
		err        error
		wantHealth bool
	}{
		{"suspended", both, adapter.ErrResourceSuspended, true},
		{"caller-canceled", both, context.Canceled, true},
		{"target-facts", both, adapter.WrapFailure(errors.New("refused"), adapter.TargetFailureFacts()), true},
		{"local-facts", both, adapter.WrapFailure(errors.New("bind failed"), adapter.FailureFacts{Stage: adapter.FailureStageDial, Origin: adapter.FailureOriginLocal}), true},
		{"queue-full", both, resourceguard.ErrQueueFull, true},
		{"wait-timeout", both, errors.Join(context.DeadlineExceeded, resourceguard.ErrWaitTimeout), true},
		{"rate-limited", both, resourceguard.ErrRateLimited, true},
		{"no-tcp", []string{N.NetworkUDP}, E.Extend(N.ErrUnknownNetwork, "tcp"), true},
		{"real-timeout-control", both, context.DeadlineExceeded, false},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			member := &r254ProbeOutbound{tag: "node", network: testCase.network, err: testCase.err}
			group, storage := newGroupFixture(t, link, member)
			scope, err := urltest.NewMeasurementScope(link, nil)
			require.NoError(t, err)
			storage.StoreHealthHistory(member.tag, scope, &adapter.URLTestHistory{Time: time.Now(), Delay: 42})

			group.CheckOutbounds(context.Background(), true)

			after := storage.LoadURLTestHistoryFor(member.tag, scope)
			if testCase.wantHealth {
				require.NotNil(t, after, "local outcome removed the member's health evidence")
				require.EqualValues(t, 42, after.Delay)
			} else {
				require.Nil(t, after, "the genuine timeout did not remove health")
			}
		})
	}
}
