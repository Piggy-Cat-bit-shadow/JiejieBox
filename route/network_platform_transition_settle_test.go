package route

// A platform interface notification that cannot be matched against the platform's own interface list
// must still converge the transition it has already claimed.
//
// # The defect
//
// notifyInterfaceUpdate claims the transition the instant the platform event arrives:
//
//	beginTransition()    transitionStable = false, transitionOwner = ++epoch   (network.go:2034-2046)
//	networkResetPending = true, networkResetPendingToken = the claim
//
// updateInterface is that event's body, and it contained this early return:
//
//	networkInterface := common.Find(r.networkInterfaces.Load(), ...)            (network.go:2124-2126)
//	if networkInterface.Name == "" {
//	    // race
//	    return                                                                 (network.go:2127-2130)
//	}
//
// The return happens AFTER the claim and BEFORE the one decision that consumes it (the
// networkResetPending block at :2211-2241). The token is then never settled:
//
//   - NetworkTransitionStable() stays false for the life of the process, so dns/client.go refuses
//     every query with errNetworkTransitioning at beginExchange (:972-977) and refuses every cache
//     write at generationStillCurrent (:478-482); the dialer refuses every hand-over as "network
//     changed while dialling".
//   - Router.ResetNetwork (:1714) and notifyNetworkChangeListeners (:1826) are skipped, so the DNS
//     transports are never re-pinned to the new environment and no outbound is told it moved.
//
// # Why the interface list can miss
//
// The platform supplies the list (UsePlatformNetworkInterfaces() == true: the Apple and Android
// libbox clients). The list is refreshed before the default is published
// (experimental/libbox/monitor.go:160-228), so the miss is *supposed* to be a race; it is reachable
// whenever that refresh fails - the monitor logs the error and publishes the callback anyway - or the
// new interface is filtered out of the stored list (updateInterfaces keeps FlagUp entries only). The
// miss is a fact about the LIST being stale, not about the event being fictional: the monitor has
// just reported a real default interface.
//
// # The convergence this pins
//
// The update continues with the interface the monitor passed; the platform-only metadata
// (type/expensive/constrained) is omitted and the reason is logged. The event then reaches the
// ordinary decision, which consumes its own claim, runs the reset body and commits.
//
// Deliberately NOT the convergence chosen: treating the miss as "no change" and settling without the
// reset body. That would clear the unstable state while leaving the DNS transports pinned to the
// network being left and no listener notified - the real handover would be silently lost, which is
// worse than the stranded claim it replaces.
//
// The nil-default-interface path in dispatchInterfaceUpdateLocked (:2076-2085) is a DIFFERENT case and
// is deliberately left alone: there the network is genuinely gone, so the pending transition is meant
// to stay unsettled until the recovery event consumes it. This file only pins the path where a real
// interface was reported and the transition machinery had everything it needed except the platform's
// decorative metadata.

import (
	"context"
	"fmt"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	mDNS "github.com/miekg/dns"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/netcap"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/dns"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing/common/control"
	"github.com/sagernet/sing/common/logger"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

// platformUpdateStub answers the platform questions updateInterface asks, and nothing else.
//
// It is a separate stub from platformInterfaceStub (network_family_refresh_failure_test.go) because
// this path asks two questions that file's fixture never reaches: whether the platform owns the Wi-Fi
// monitor (readWIFIState) and whether it owns the interface list at all (the branch under test). The
// embedded interface is nil, so any question this path is not supposed to ask panics instead of
// silently answering - which is the right failure for a fixture standing in for a platform.
type platformUpdateStub struct {
	adapter.PlatformInterface
	usePlatformInterfaces bool
	interfaces            []adapter.NetworkInterface
}

func (p *platformUpdateStub) UsePlatformNetworkInterfaces() bool { return p.usePlatformInterfaces }

func (p *platformUpdateStub) NetworkInterfaces() ([]adapter.NetworkInterface, error) {
	return p.interfaces, nil
}

func (p *platformUpdateStub) UsePlatformWIFIMonitor() bool { return false }

// settleSignalOutbound records the listener phase of a transition. performTransitionLocked commits
// BEFORE it notifies (network.go:1748-1753), so a signal from here is a join on "the transition has
// settled", not a sample of a state that may still be in flight.
type settleSignalOutbound struct {
	adapter.Outbound
	updated chan struct{}
	calls   atomic.Int32
}

func (o *settleSignalOutbound) InterfaceUpdated(context.Context) {
	o.calls.Add(1)
	select {
	case o.updated <- struct{}{}:
	default:
	}
}

// drain discards the signals already buffered, so a join cannot be satisfied by a transition that
// finished before the one under test started. The harness settles its FIRST transition while the
// listener is installed, and its notification would otherwise be indistinguishable from the event's.
func (o *settleSignalOutbound) drain() {
	for {
		select {
		case <-o.updated:
		default:
			return
		}
	}
}

// recordingLogger forwards every method it does not record to a NOP logger, so a fixture can assert
// that a path explains itself without implementing the whole logger surface.
type recordingLogger struct {
	logger.ContextLogger
	access sync.Mutex
	warns  []string
}

func newRecordingLogger() *recordingLogger {
	return &recordingLogger{ContextLogger: logger.NOP()}
}

func (l *recordingLogger) Warn(args ...any) {
	message := fmt.Sprint(args...)
	l.access.Lock()
	defer l.access.Unlock()
	l.warns = append(l.warns, message)
}

func (l *recordingLogger) warnings() []string {
	l.access.Lock()
	defer l.access.Unlock()
	return append([]string(nil), l.warns...)
}

// newPlatformSettleHarness wires the interface-transition fixture to a platform interface list and a
// listening outbound.
func newPlatformSettleHarness(t *testing.T, usePlatformInterfaces bool) (*interfaceTransitionHarness, *platformUpdateStub, *settleSignalOutbound) {
	t.Helper()
	harness := newInterfaceTransitionHarness(t)
	// The route observation is injected, or the capability is computed from the runner's own route
	// table and the fixture stops describing a machine the test controls. Same reason and same shape
	// as network_family_refresh_failure_test.go.
	harness.manager.routeObservation = func() netcap.RouteObservation { return netcap.RouteAbsent }
	stub := &platformUpdateStub{usePlatformInterfaces: usePlatformInterfaces}
	harness.manager.platformInterface = stub
	listener := &settleSignalOutbound{updated: make(chan struct{}, 8)}
	harness.manager.outbound = &listenerOutboundManager{outbounds: []adapter.Outbound{listener}}
	return harness, stub, listener
}

// awaitTransitionSettled joins on the listener notification, which the transition emits only after
// commitTransition. It returns nothing: every assertion belongs to the caller.
func awaitTransitionSettled(t *testing.T, listener *settleSignalOutbound, neverSettled string) {
	t.Helper()
	select {
	case <-listener.updated:
	case <-time.After(10 * time.Second):
		t.Fatal(neverSettled)
	}
}

// requirePendingResetConsumed asserts the notification's claim was consumed rather than left armed.
func requirePendingResetConsumed(t *testing.T, manager *NetworkManager) {
	t.Helper()
	manager.interfaceUpdateAccess.Lock()
	pending := manager.networkResetPending
	token := manager.networkResetPendingToken
	manager.interfaceUpdateAccess.Unlock()
	require.False(t, pending,
		"the notification's pending reset is still armed after the update returned: a later update "+
			"would coalesce onto a claim whose event is over")
	require.Equal(t, noTransition, token,
		"the pending transition token is still installed after the update returned")
}

// TestPlatformInterfaceMetadataMissStillSettlesTheTransition is the reproduction, with the environment
// genuinely moving: the monitor reports the new interface, the platform list still describes the old
// one, and the SSID moves with the handover.
func TestPlatformInterfaceMetadataMissStillSettlesTheTransition(t *testing.T) {
	harness, _, listener := newPlatformSettleHarness(t, true)
	harness.setSSID("wifi-A")
	harness.manager.updateNetworkEnvironment()
	require.True(t, harness.manager.NetworkTransitionStable(), "the harness must start settled")

	epochBefore := harness.manager.NetworkResetGeneration()
	fingerprintBefore := harness.manager.NetworkEnvironment()
	resetsBefore := harness.resetCount()
	listener.drain()
	listenerCallsBefore := listener.calls.Load()

	// A real handover. 4242 is an index no real adapter can match, so the platform list - which still
	// describes the interface the device left - misses it on every platform.
	monitor := harness.manager.interfaceMonitor.(*staticInterfaceMonitor)
	monitor.current = &control.Interface{Index: 4242, Name: "rmnet0"}
	harness.setSSID("cellular-B")
	recorder := newRecordingLogger()
	harness.manager.logger = recorder
	harness.manager.notifyInterfaceUpdate(&control.Interface{Index: 4242, Name: "rmnet0"}, 0)

	awaitTransitionSettled(t, listener,
		"the platform notification claimed a transition and never settled it. NetworkTransitionStable() "+
			"stays false, so every DNS query is refused with errNetworkTransitioning, every cache write "+
			"is refused, and every dial is refused as 'network changed while dialling' - for the life of "+
			"the process")

	require.True(t, harness.manager.NetworkTransitionStable(),
		"the transition must be settled once its update has run")
	require.Equal(t, resetsBefore+1, harness.resetCount(),
		"Router.ResetNetwork did not run for the handover: the DNS transports were never re-pinned to "+
			"the new environment (this is the DS09 half of the defect)")
	require.EqualValues(t, epochBefore+1, harness.manager.NetworkResetGeneration(),
		"one platform event must cost exactly one epoch")
	require.NotEqual(t, fingerprintBefore, harness.manager.NetworkEnvironment(),
		"the handover's new environment must still be published: the event is real, only the platform "+
			"metadata was missing")
	require.EqualValues(t, listenerCallsBefore+1, listener.calls.Load(),
		"the new generation's listeners must be told exactly once, or QUIC/H2/MASQUE sessions are "+
			"never migrated to the network the device is on")
	warnings := recorder.warnings()
	require.NotEmpty(t, warnings,
		"the update converged on the monitor's report without saying so: an operator seeing a "+
			"handover with no platform metadata must be able to tell which convergence was taken")
	require.Contains(t, strings.Join(warnings, "\n"), "platform interface list does not describe",
		"the log line must name the condition, not merely warn")
	requirePendingResetConsumed(t, harness.manager)
}

// TestPlatformInterfaceMetadataMissConsumesAPendingResetWithoutAnEnvironmentChange covers the other
// reason updateInterface resets: an interface event whose fingerprint did not move. Nothing has
// claimed through the environment, so the notification's token is the only owner and the pending
// branch is the only place it can be consumed.
func TestPlatformInterfaceMetadataMissConsumesAPendingResetWithoutAnEnvironmentChange(t *testing.T) {
	harness, _, listener := newPlatformSettleHarness(t, true)
	// No gateway on the fixture entry: the fingerprint is then the SSID alone. The move below changes
	// only the monitor's interface index, and the fallback for an unlisted interface carries no
	// gateway either, so the fingerprint really does not move - which is what isolates this branch.
	harness.manager.networkInterfaces.Store([]adapter.NetworkInterface{
		interfaceOn(1, "en0", C.InterfaceTypeWIFI, true),
	})
	harness.setSSID("wifi-A")
	harness.manager.updateNetworkEnvironment()
	require.True(t, harness.manager.NetworkTransitionStable(), "the harness must start settled")

	epochBefore := harness.manager.NetworkResetGeneration()
	fingerprintBefore := harness.manager.NetworkEnvironment()
	resetsBefore := harness.resetCount()
	listener.drain()
	listenerCallsBefore := listener.calls.Load()

	monitor := harness.manager.interfaceMonitor.(*staticInterfaceMonitor)
	monitor.current = &control.Interface{Index: 4242, Name: "rmnet0"}
	harness.manager.notifyInterfaceUpdate(&control.Interface{Index: 4242, Name: "rmnet0"}, 0)

	awaitTransitionSettled(t, listener,
		"the interface-only notification claimed a transition and never settled it. Nothing else will "+
			"ever consume that claim: the environment did not move, so no later recompute can adopt it")

	require.True(t, harness.manager.NetworkTransitionStable())
	require.Equal(t, resetsBefore+1, harness.resetCount(),
		"a pending interface reset with no environment change must still run the reset body")
	require.EqualValues(t, epochBefore+1, harness.manager.NetworkResetGeneration())
	require.Equal(t, fingerprintBefore, harness.manager.NetworkEnvironment(),
		"the fingerprint must not move for an interface event that did not change the network's identity")
	require.EqualValues(t, listenerCallsBefore+1, listener.calls.Load())
	requirePendingResetConsumed(t, harness.manager)
}

// TestPlatformHandoverWithAPlatformEntryStillResetsAndNotifies is the control for the normal platform
// path: when the list DOES describe the new interface, the handover must still reset and notify. It is
// the "real change still works" half the fix must not buy by making every update settle.
func TestPlatformHandoverWithAPlatformEntryStillResetsAndNotifies(t *testing.T) {
	harness, stub, listener := newPlatformSettleHarness(t, true)
	harness.setSSID("wifi-A")
	harness.manager.updateNetworkEnvironment()
	require.True(t, harness.manager.NetworkTransitionStable())

	epochBefore := harness.manager.NetworkResetGeneration()
	fingerprintBefore := harness.manager.NetworkEnvironment()
	resetsBefore := harness.resetCount()
	listener.drain()
	listenerCallsBefore := listener.calls.Load()

	newInterface := interfaceOn(7, "rmnet0", C.InterfaceTypeCellular, true, "10.20.0.5/24")
	stub.interfaces = []adapter.NetworkInterface{newInterface}
	// The platform's own order: refresh the LIST first, then publish the new default
	// (experimental/libbox/monitor.go). A finder is installed because the non-Darwin platform branch
	// pushes the list into it.
	harness.manager.interfaceFinder = newTestInterfaceFinder(nil)
	require.NoError(t, harness.manager.RefreshInterfaces())
	monitor := harness.manager.interfaceMonitor.(*staticInterfaceMonitor)
	monitor.current = &control.Interface{Index: 7, Name: "rmnet0"}
	harness.setSSID("cellular-B")
	harness.manager.notifyInterfaceUpdate(&control.Interface{Index: 7, Name: "rmnet0"}, 0)

	awaitTransitionSettled(t, listener, "a platform handover with a matching platform entry never settled")

	require.True(t, harness.manager.NetworkTransitionStable())
	require.Equal(t, resetsBefore+1, harness.resetCount(),
		"a real handover must still run the reset body")
	require.EqualValues(t, epochBefore+1, harness.manager.NetworkResetGeneration())
	require.NotEqual(t, fingerprintBefore, harness.manager.NetworkEnvironment())
	require.EqualValues(t, listenerCallsBefore+1, listener.calls.Load())
	requirePendingResetConsumed(t, harness.manager)
}

// TestDesktopInterfaceUpdateIgnoresThePlatformList pins the branch the fix must not touch: when the
// platform does not supply the interface list (UsePlatformNetworkInterfaces() == false, the desktop
// daemon and boxdd), a platform list that does not describe the reported interface is not consulted
// at all, and the update behaves exactly as it did before.
func TestDesktopInterfaceUpdateIgnoresThePlatformList(t *testing.T) {
	for _, testCase := range []struct {
		name     string
		platform adapter.PlatformInterface
	}{
		{"no platform interface installed", nil},
		{"platform interface that does not supply the list", &platformUpdateStub{}},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			harness := newInterfaceTransitionHarness(t)
			harness.manager.routeObservation = func() netcap.RouteObservation { return netcap.RouteAbsent }
			if testCase.platform != nil {
				harness.manager.platformInterface = testCase.platform
			}
			listener := &settleSignalOutbound{updated: make(chan struct{}, 8)}
			harness.manager.outbound = &listenerOutboundManager{outbounds: []adapter.Outbound{listener}}

			harness.setSSID("wifi-A")
			harness.manager.updateNetworkEnvironment()
			require.True(t, harness.manager.NetworkTransitionStable())

			epochBefore := harness.manager.NetworkResetGeneration()
			resetsBefore := harness.resetCount()
			listener.drain()
			listenerCallsBefore := listener.calls.Load()

			// The same stale list the platform path trips over. This branch never reads it.
			harness.manager.networkInterfaces.Store([]adapter.NetworkInterface{
				interfaceOn(1, "en0", C.InterfaceTypeWIFI, true),
			})
			monitor := harness.manager.interfaceMonitor.(*staticInterfaceMonitor)
			monitor.current = &control.Interface{Index: 4242, Name: "rmnet0"}
			harness.setSSID("cellular-B")
			harness.manager.notifyInterfaceUpdate(&control.Interface{Index: 4242, Name: "rmnet0"}, 0)

			awaitTransitionSettled(t, listener, "the desktop interface update never settled")

			require.True(t, harness.manager.NetworkTransitionStable())
			require.Equal(t, resetsBefore+1, harness.resetCount(),
				"the desktop path must still run the reset body for a real interface change")
			require.EqualValues(t, epochBefore+1, harness.manager.NetworkResetGeneration())
			require.EqualValues(t, listenerCallsBefore+1, listener.calls.Load())
			requirePendingResetConsumed(t, harness.manager)
		})
	}
}

// countingDNSTransport answers every query locally and counts the ones that reach it.
//
// The production DNS client returns errNetworkTransitioning from beginExchange, BEFORE the transport
// is consulted, so "the transport was reached" is exactly "the query was not refused as a
// transition" - and it is observed on the product's own client, not on a double of it.
type countingDNSTransport struct {
	adapter.DNSTransport
	exchanges atomic.Int32
}

func (t *countingDNSTransport) Type() string { return C.DNSTypeUDP }

func (t *countingDNSTransport) Tag() string { return "platform-miss-settle-test" }

func (t *countingDNSTransport) Exchange(_ context.Context, message *mDNS.Msg) (*mDNS.Msg, error) {
	t.exchanges.Add(1)
	response := new(mDNS.Msg)
	response.SetReply(message)
	response.Answer = append(response.Answer, &mDNS.A{
		Hdr: mDNS.RR_Header{
			Name:   message.Question[0].Name,
			Rrtype: mDNS.TypeA,
			Class:  mDNS.ClassINET,
			Ttl:    60,
		},
		A: net.IPv4(192, 0, 2, 1),
	})
	return response, nil
}

func (t *countingDNSTransport) ExchangeAsync(ctx context.Context, message *mDNS.Msg, callback func(response *mDNS.Msg, err error)) {
	response, err := t.Exchange(ctx, message)
	callback(response, err)
}

// TestDNSQueryAfterAPlatformMetadataMissIsNotRefusedAsTransitioning is the consumer half: the DNS
// client refuses a query when the network is unsettled, so its willingness to run one is what the
// stranded claim actually cost. It is asserted on the production dns.Client bound to this manager.
func TestDNSQueryAfterAPlatformMetadataMissIsNotRefusedAsTransitioning(t *testing.T) {
	harness, _, _ := newPlatformSettleHarness(t, true)
	harness.setSSID("wifi-A")
	harness.manager.updateNetworkEnvironment()
	require.True(t, harness.manager.NetworkTransitionStable())

	monitor := harness.manager.interfaceMonitor.(*staticInterfaceMonitor)
	monitor.current = &control.Interface{Index: 4242, Name: "rmnet0"}
	harness.setSSID("cellular-B")
	harness.manager.notifyInterfaceUpdate(&control.Interface{Index: 4242, Name: "rmnet0"}, 0)

	// Bounded wait, because this assertion is about the state later queries are issued in. It is not
	// a substitute for the listener join in the settle test above: this test's subject is the DNS
	// gate, not the epoch.
	require.Eventually(t, harness.manager.NetworkTransitionStable, 10*time.Second, 10*time.Millisecond,
		"the transition never settled, so every later DNS query is refused with errNetworkTransitioning "+
			"and the answers of the network being left are what the device keeps trying to use")

	transport := new(countingDNSTransport)
	clientContext := service.ContextWith[adapter.NetworkManager](context.Background(), harness.manager)
	client := dns.NewClient(dns.ClientOptions{
		Context:           clientContext,
		Logger:            log.NewNOPFactory().NewLogger("platform-miss-dns"),
		DisableCache:      true,
		NetworkGeneration: harness.manager.NetworkResetGeneration,
	})
	client.Start()

	query := new(mDNS.Msg)
	query.SetQuestion("platform-miss.example.", mDNS.TypeA)
	response, err := client.Exchange(context.Background(), transport, query, adapter.DNSQueryOptions{}, nil)
	require.NoError(t, err,
		"the DNS client refused a query issued on a settled network; errNetworkTransitioning is "+
			"returned by beginExchange before the transport is reached, so this is the stranded claim")
	require.NotNil(t, response)
	require.NotEmpty(t, response.Answer)
	require.EqualValues(t, 1, transport.exchanges.Load(),
		"the query never reached the transport, so the client refused it before the exchange")
}
