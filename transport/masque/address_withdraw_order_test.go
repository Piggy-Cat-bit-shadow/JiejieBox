package masque

// Address withdrawal ordering, through the real clientSession state machine.
//
// The empty ADDRESS_ASSIGN branch used to call the handler while the session still published
// ready=true, and returned on a handler error without ever clearing ready. The withdrawal
// notification must be ordered like this:
//   - under the session lock: ready=false, readySince=0, publish the empty-address snapshot
//     (on the integration branch also re-arm the Q01 setup deadline here), then unlock;
//   - notify waiters;
//   - call the handler with the COMPLETE configuration (empty Address, routes/DNS/PREF64 kept);
//   - re-lock, revalidate the generation, compensate applied state if it was cancelled meanwhile,
//     and treat a handler error as a failure that leaves the session not-ready.
//
// These tests use a hand-driven ClientHandler so the exact interleavings (blocked / failing /
// cancelled) are deterministic, without real QUIC.

import (
	"context"
	"errors"
	"net/netip"
	"sync"
	"testing"

	"github.com/sagernet/sing/common/buf"
	"github.com/sagernet/sing/common/logger"

	"github.com/stretchr/testify/require"
)

type q04WithdrawTestHandler struct {
	access sync.Mutex
	calls  []Configuration
	hook   func(index int, configuration Configuration) error
}

func (h *q04WithdrawTestHandler) UpdateConfiguration(configuration Configuration) error {
	h.access.Lock()
	index := len(h.calls)
	h.calls = append(h.calls, configuration)
	hook := h.hook
	h.access.Unlock()
	if hook != nil {
		return hook(index, configuration)
	}
	return nil
}

func (h *q04WithdrawTestHandler) WriteInboundBuffers(packetBuffers []*buf.Buffer) error {
	buf.ReleaseMulti(packetBuffers)
	return nil
}

func (h *q04WithdrawTestHandler) FrontHeadroom() int { return PacketHeadroom }

func (h *q04WithdrawTestHandler) snapshot() []Configuration {
	h.access.Lock()
	defer h.access.Unlock()
	return append([]Configuration(nil), h.calls...)
}

func newQ04WithdrawSession(handler ClientHandler) (*Client, *clientSession) {
	ctx, cancel := context.WithCancelCause(context.Background())
	client := &Client{
		handler:      handler,
		logger:       logger.NOP(),
		stateUpdated: make(chan struct{}),
	}
	current := &clientSession{
		client:  client,
		session: &session{ctx: ctx, cancel: cancel},
		ready:   true,
		configuration: Configuration{
			Address: []netip.Prefix{netip.MustParsePrefix("10.9.0.2/32")},
			Routes: []AddressRange{{
				Start:    netip.MustParseAddr("192.0.2.0"),
				End:      netip.MustParseAddr("192.0.2.255"),
				Protocol: 0,
			}},
			DNS: &DNSAssignment{Configurations: []DNSConfiguration{{
				InternalDomains: []string{""},
				Nameservers:     []DNSNameserver{{ServicePriority: 1, IPv4Addresses: []netip.Addr{netip.MustParseAddr("10.9.0.53")}}},
			}}},
			PREF64: []netip.Prefix{netip.MustParsePrefix("64:ff9b::/96")},
		},
	}
	current.publishStateLocked()
	client.current = current
	return client, current
}

// TestWithdrawalIsNotReadyWhileTheHandlerIsStillApplying pins the ordering: readiness is
// withdrawn before the synchronous handler call, so a slow device update cannot leave the
// session advertising Ready with an empty address set.
func TestWithdrawalIsNotReadyWhileTheHandlerIsStillApplying(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	handler := &q04WithdrawTestHandler{}
	handler.hook = func(index int, _ Configuration) error {
		if index == 0 {
			close(entered)
			<-release
		}
		return nil
	}
	client, current := newQ04WithdrawSession(handler)
	done := make(chan error, 1)
	go func() { done <- current.setAddresses(nil) }()
	<-entered

	// Observed WHILE the handler has not returned yet.
	readyDuring := client.Ready()
	stateReadyDuring := current.loadState().ready
	addressesDuring := current.loadState().configuration.Address
	close(release)
	err := <-done
	require.NoError(t, err)
	require.False(t, readyDuring, "Client.Ready must already be false while the handler is applying a withdrawal")
	require.False(t, stateReadyDuring, "the published snapshot must already be not-ready during the handler call")
	require.Empty(t, addressesDuring)
}

// TestWithdrawalHandlerErrorLeavesSessionNotReady pins the error path: a handler failure after
// the address was withdrawn must return the error and must not leave ready=true / state.ready=true
// with an empty address list.
func TestWithdrawalHandlerErrorLeavesSessionNotReady(t *testing.T) {
	handler := &q04WithdrawTestHandler{}
	handler.hook = func(int, Configuration) error {
		return errors.New("injected handler failure")
	}
	client, current := newQ04WithdrawSession(handler)
	err := current.setAddresses(nil)
	require.ErrorContains(t, err, "injected handler failure")
	require.False(t, current.ready)
	require.False(t, current.loadState().ready)
	require.Empty(t, current.loadState().configuration.Address)
	require.False(t, client.Ready())
}

// TestWithdrawalCancelledDuringHandlerCompensates pins the cancellation path: the handler applied
// the empty configuration after the generation had been cancelled; the old session must roll the
// applied handler state back (compensation call with the zero Configuration) and return the
// session's cancellation cause rather than success.
func TestWithdrawalCancelledDuringHandlerCompensates(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	handler := &q04WithdrawTestHandler{}
	handler.hook = func(index int, _ Configuration) error {
		if index == 0 {
			close(entered)
			<-release
		}
		return nil
	}
	client, current := newQ04WithdrawSession(handler)
	cancelCause := errors.New("injected session cancellation")
	done := make(chan error, 1)
	go func() { done <- current.setAddresses(nil) }()
	<-entered
	current.cancel(cancelCause)
	close(release)
	err := <-done
	require.ErrorIs(t, err, cancelCause)
	require.False(t, current.ready)
	require.False(t, current.loadState().ready)
	require.False(t, client.Ready())

	calls := handler.snapshot()
	require.Len(t, calls, 2, "the cancelled generation must compensate the configuration it applied")
	require.Empty(t, calls[0].Address)
	require.Empty(t, calls[1].Address)
	require.Empty(t, calls[1].Routes)
	require.Nil(t, calls[1].DNS)
	require.Empty(t, calls[1].PREF64)
}

// TestWithdrawalKeepsCompleteConfigurationAndNextAssignmentReady pins the success path: the
// handler gets the whole published configuration with only Address withdrawn (Routes/DNS/PREF64
// stay, because those capsules were not withdrawn), and the next ADDRESS_ASSIGN on the same
// generation makes the session Ready again with the new address.
func TestWithdrawalKeepsCompleteConfigurationAndNextAssignmentReady(t *testing.T) {
	handler := &q04WithdrawTestHandler{}
	client, current := newQ04WithdrawSession(handler)
	require.NoError(t, current.setAddresses(nil))
	calls := handler.snapshot()
	require.Len(t, calls, 1)
	require.Empty(t, calls[0].Address)
	require.Len(t, calls[0].Routes, 1, "routes were not withdrawn and must reach the handler")
	require.NotNil(t, calls[0].DNS, "DNS was not withdrawn and must reach the handler")
	require.Equal(t, []netip.Prefix{netip.MustParsePrefix("64:ff9b::/96")}, calls[0].PREF64)
	require.False(t, client.Ready())

	require.NoError(t, current.setAddresses([]netip.Prefix{netip.MustParsePrefix("10.9.0.3/32")}))
	require.True(t, client.Ready())
	require.True(t, current.loadState().ready)
	require.Equal(t, []netip.Prefix{netip.MustParsePrefix("10.9.0.3/32")}, current.loadState().configuration.Address)
	calls = handler.snapshot()
	require.Len(t, calls, 2)
	require.Equal(t, []netip.Prefix{netip.MustParsePrefix("10.9.0.3/32")}, calls[1].Address)
	require.Len(t, calls[1].Routes, 1)
	require.NotNil(t, calls[1].DNS)
}
