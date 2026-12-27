package clashapi

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/urltest"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"

	"github.com/stretchr/testify/require"
)

// R2-46 probe: the node-level Clash delay endpoint must bind its display write to the
// measurement's provenance (the generation it was requested under and when the probe started).
// A manual result is display-only; it must never move health, and a result that lost its
// generation must not overwrite the replacement's history.

type r246Outbound struct {
	adapter.Outbound
	tag string
}

func (o *r246Outbound) Type() string { return "direct" }
func (o *r246Outbound) Tag() string  { return o.tag }

func (o *r246Outbound) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	var dialer net.Dialer
	return dialer.DialContext(ctx, network, destination.String())
}

func (o *r246Outbound) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	return nil, E.New("UDP is not supported")
}

type r246OutboundManager struct {
	adapter.OutboundManager
}

func (r246OutboundManager) Outbounds() []adapter.Outbound { return nil }

func r246NewServer() (*Server, *urltest.HistoryStorage) {
	storage := urltest.NewHistoryStorage()
	return &Server{
		ctx:            context.Background(),
		outbound:       r246OutboundManager{},
		urlTestHistory: storage,
	}, storage
}

func r246DelayRequest(t *testing.T, target string) *http.Request {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet,
		"/proxies/node/delay?timeout=5000&url="+url.QueryEscape(target), nil)
	return request.WithContext(context.WithValue(request.Context(), CtxKeyProxy, &r246Outbound{tag: "node"}))
}

func r246DelayRequestWithContext(t *testing.T, ctx context.Context, target string) *http.Request {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet,
		"/proxies/node/delay?timeout=30000&url="+url.QueryEscape(target), nil)
	return request.WithContext(context.WithValue(ctx, CtxKeyProxy, &r246Outbound{tag: "node"}))
}

// Control: a manual success is display-only.
func TestR246ManualSuccessIsDisplayOnly(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer target.Close()

	server, storage := r246NewServer()
	recorder := httptest.NewRecorder()
	getProxyDelay(server)(recorder, r246DelayRequest(t, target.URL+"/generate_204"))

	require.Equal(t, http.StatusOK, recorder.Code)
	require.Zero(t, storage.HealthEntryCount(), "a manual probe must not write health evidence")
	require.Equal(t, 1, storage.DisplayEntryCount())
	require.NotNil(t, storage.LoadURLTestHistory("node"))
}

// Control: a failed manual probe does not change health or the previous displayed success.
func TestR246ManualFailureLeavesHealthAndDisplayAlone(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer target.Close()

	server, storage := r246NewServer()
	scope, err := urltest.NewMeasurementScope(target.URL+"/generate_204", urltest.ExpectedStatus{})
	require.NoError(t, err)
	healthTime := time.Now().Add(-time.Minute)
	storage.StoreHealthHistory("node", scope, &adapter.URLTestHistory{Time: healthTime, Delay: 21})

	failing := httptest.NewRequest(http.MethodGet,
		"/proxies/node/delay?timeout=5000&expected=204&url="+url.QueryEscape(target.URL+"/generate_204"), nil)
	failing = failing.WithContext(context.WithValue(failing.Context(), CtxKeyProxy, &r246Outbound{tag: "node"}))
	recorder := httptest.NewRecorder()
	getProxyDelay(server)(recorder, failing)
	require.Equal(t, http.StatusServiceUnavailable, recorder.Code)

	require.Equal(t, 1, storage.HealthEntryCount())
	require.EqualValues(t, 21, storage.LoadURLTestHistoryFor("node", scope).Delay)
	require.EqualValues(t, 21, storage.LoadURLTestHistory("node").Delay)
}

// Control: cancelling the request stops the probe and publishes no history.
func TestR246RequestCancellationPublishesNothing(t *testing.T) {
	arrived := make(chan struct{}, 1)
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case arrived <- struct{}{}:
		default:
		}
		<-r.Context().Done()
	}))
	defer target.Close()

	server, storage := r246NewServer()
	requestCtx, cancelRequest := context.WithCancel(context.Background())
	request := r246DelayRequestWithContext(t, requestCtx, target.URL+"/generate_204")
	recorder := httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		defer close(done)
		getProxyDelay(server)(recorder, request)
	}()

	select {
	case <-arrived:
	case <-time.After(5 * time.Second):
		t.Fatal("the probe never reached its target")
	}
	cancelRequest()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the handler ignored request cancellation")
	}
	require.Zero(t, storage.DisplayEntryCount())
	require.Zero(t, storage.HealthEntryCount())
	require.Nil(t, storage.LoadURLTestHistory("node"))
}

// A manual probe that started before the node's evidence was dropped must not overwrite the
// replacement generation's display history when it completes afterwards.
func TestR246LateManualResultCannotOverwriteReplacementDisplay(t *testing.T) {
	arrived := make(chan struct{}, 1)
	release := make(chan struct{})
	var releaseOnce sync.Once
	releaseProbe := func() { releaseOnce.Do(func() { close(release) }) }

	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case arrived <- struct{}{}:
		default:
		}
		<-release
		w.WriteHeader(http.StatusNoContent)
	}))
	defer target.Close()
	// Registered after target.Close so it runs first (defers are LIFO): an early assertion
	// failure must unblock the handler before httptest.Server.Close waits for it.
	defer releaseProbe()

	server, storage := r246NewServer()
	request := r246DelayRequest(t, target.URL+"/generate_204")
	recorder := httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		defer close(done)
		getProxyDelay(server)(recorder, request)
	}()

	select {
	case <-arrived:
	case <-time.After(5 * time.Second):
		t.Fatal("the probe never reached its target")
	}

	// The node is replaced while the old probe is in flight: its evidence is dropped, and the
	// replacement publishes a fresh successful measurement for the same tag.
	storage.DeleteURLTestHistory("node")
	scope, err := urltest.NewMeasurementScope(target.URL+"/generate_204", urltest.ExpectedStatus{})
	require.NoError(t, err)
	storage.StoreHealthHistory("node", scope, &adapter.URLTestHistory{Time: time.Now(), Delay: 65000})

	releaseProbe()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the handler did not return after the probe was released")
	}

	require.Equal(t, http.StatusOK, recorder.Code, "the probe itself succeeded")
	display := storage.LoadURLTestHistory("node")
	require.NotNil(t, display)
	require.EqualValues(t, 65000, display.Delay,
		"a manual probe from the dropped generation must not overwrite the replacement's display history")
	require.EqualValues(t, 65000, storage.LoadURLTestHistoryFor("node", scope).Delay,
		"the replacement's health evidence must survive")
}

// Two manual probes run concurrently: the one that STARTED later is the newer evidence even if
// the one that started earlier finishes last.
func TestR246OlderManualProbeCannotOverwriteNewerDisplay(t *testing.T) {
	arrived := make(chan struct{}, 1)
	release := make(chan struct{})
	var releaseOnce sync.Once
	releaseProbe := func() { releaseOnce.Do(func() { close(release) }) }

	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case arrived <- struct{}{}:
		default:
		}
		<-release
		w.WriteHeader(http.StatusNoContent)
	}))
	defer slow.Close()
	// Registered after slow.Close so it runs first (defers are LIFO): an early assertion
	// failure must unblock the handler before httptest.Server.Close waits for it.
	defer releaseProbe()

	var newerRequests atomic.Int32
	newer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		newerRequests.Add(1)
		time.Sleep(35 * time.Millisecond)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer newer.Close()

	server, storage := r246NewServer()
	recorder := httptest.NewRecorder()
	olderDone := make(chan struct{})
	go func() {
		defer close(olderDone)
		getProxyDelay(server)(recorder, r246DelayRequest(t, slow.URL+"/generate_204"))
	}()

	select {
	case <-arrived:
	case <-time.After(5 * time.Second):
		t.Fatal("the older probe never reached its target")
	}

	// Wait past the platform clock's tick so the newer probe's start is strictly later than the
	// older probe's. (Equal start timestamps are deliberately accepted as newer evidence by the
	// storage, for coarse clocks; that is not the ordering case this test pins.)
	time.Sleep(30 * time.Millisecond)

	// The newer probe starts after the older one is already in flight and finishes first.
	newerRecorder := httptest.NewRecorder()
	getProxyDelay(server)(newerRecorder, r246DelayRequest(t, newer.URL+"/generate_204"))
	require.Equal(t, http.StatusOK, newerRecorder.Code)
	require.Greater(t, newerRequests.Load(), int32(0))
	newerDisplay := storage.LoadURLTestHistory("node")
	require.NotNil(t, newerDisplay)
	require.GreaterOrEqual(t, newerDisplay.Delay, uint16(20),
		"the newer probe's controlled delay is distinguishable from the older probe's")

	releaseProbe()
	select {
	case <-olderDone:
	case <-time.After(5 * time.Second):
		t.Fatal("the older probe did not return after release")
	}

	final := storage.LoadURLTestHistory("node")
	require.NotNil(t, final)
	require.Equal(t, newerDisplay.Delay, final.Delay,
		"the older-starting probe must not replace the newer probe's display result")
	require.Zero(t, storage.HealthEntryCount())
}
