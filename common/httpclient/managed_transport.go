package httpclient

import (
	"io"
	"net"
	"net/http"
	"sync"
	"sync/atomic"

	"github.com/sagernet/sing-box/adapter"
	E "github.com/sagernet/sing/common/exceptions"
)

type innerTransport interface {
	http.RoundTripper
	CloseIdleConnections()
	Close() error
}

var _ adapter.HTTPTransport = (*ManagedTransport)(nil)

type ManagedTransport struct {
	epoch         atomic.Pointer[transportEpoch]
	rebuildAccess sync.Mutex
	factory       func() (innerTransport, error)
	cheapRebuild  bool
	// dialerReferences owns the detour-reference leases created while this transport's shared
	// dialer was constructed. Reset/rebuild reuse that dialer, so only final close releases them.
	dialerReferences *adapter.DialerReferenceCollector
	// closed marks a transport whose Close has run. Without it, close()'s Swap(nil) is
	// indistinguishable, at the next RoundTrip or Reset, from "nothing has been built yet": the
	// epoch is rebuilt inside a transport the manager has already released, and nothing ever closes
	// it. The check lives under rebuildAccess, the same lock the build takes, so a request cannot
	// pass it while a Close is swapping the epoch away.
	closed atomic.Bool

	headers         http.Header
	host            string
	tag             string
	detour          string
	defaultOutbound bool
	// domainResolver is the DNS transport tag captured from the DialerOptions this transport was
	// actually constructed with. It is a live reference even while the transport is idle, and it
	// must survive Reset/rebuild because every rebuilt inner transport uses the same dialer.
	domainResolver string
}

type transportEpoch struct {
	transport innerTransport
	active    atomic.Int64
	marked    atomic.Bool
	closeOnce sync.Once
}

type managedResponseBody struct {
	body    io.ReadCloser
	release func()
	once    sync.Once
}

func (e *transportEpoch) tryClose() {
	e.closeOnce.Do(func() {
		e.transport.Close()
	})
}

func (b *managedResponseBody) Read(p []byte) (int, error) {
	return b.body.Read(p)
}

func (b *managedResponseBody) Close() error {
	err := b.body.Close()
	b.once.Do(b.release)
	return err
}

func (t *ManagedTransport) getEpoch() (*transportEpoch, error) {
	epoch := t.epoch.Load()
	if epoch != nil {
		return epoch, nil
	}
	t.rebuildAccess.Lock()
	defer t.rebuildAccess.Unlock()
	if t.closed.Load() {
		// The owner is gone. Building here would install a transport that nothing will close: the
		// manager's Close has already run, and the caller (a provider refresh, a rule-set fetch, a
		// DNS query after shutdown) has no way to release it.
		return nil, E.Cause(net.ErrClosed, "http transport[", t.tag, "] was closed")
	}
	epoch = t.epoch.Load()
	if epoch != nil {
		return epoch, nil
	}
	inner, err := t.factory()
	if err != nil {
		return nil, err
	}
	epoch = &transportEpoch{transport: inner}
	t.epoch.Store(epoch)
	return epoch, nil
}

func (t *ManagedTransport) acquireEpoch() (*transportEpoch, error) {
	for {
		epoch, err := t.getEpoch()
		if err != nil {
			return nil, err
		}
		epoch.active.Add(1)
		if epoch == t.epoch.Load() {
			return epoch, nil
		}
		t.releaseEpoch(epoch)
	}
}

func (t *ManagedTransport) releaseEpoch(epoch *transportEpoch) {
	if epoch.active.Add(-1) == 0 && epoch.marked.Load() {
		epoch.tryClose()
	}
}

func (t *ManagedTransport) retireEpoch(epoch *transportEpoch) {
	if epoch == nil {
		return
	}
	epoch.marked.Store(true)
	if epoch.active.Load() == 0 {
		epoch.tryClose()
	}
}

func (t *ManagedTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	epoch, err := t.acquireEpoch()
	if err != nil {
		return nil, E.Cause(err, "rebuild http transport")
	}
	if t.tag != "" {
		if transportTag, loaded := transportTagFromContext(request.Context()); loaded && transportTag == t.tag {
			t.releaseEpoch(epoch)
			return nil, E.New("HTTP request loopback in transport[", t.tag, "]")
		}
		request = request.Clone(contextWithTransportTag(request.Context(), t.tag))
	} else if len(t.headers) > 0 || t.host != "" {
		request = request.Clone(request.Context())
	}
	if request.Response != nil {
		// A redirect is constructed by net/http, which applies its own
		// cross-host policy to credentials. Re-applying every configured header
		// here would put Authorization/Cookie (and a virtual Host) back onto a
		// target from which the standard client deliberately stripped them.
		applyRedirectHeaders(request, t.headers, t.host)
	} else {
		applyHeaders(request, t.headers, t.host)
	}
	response, roundTripErr := epoch.transport.RoundTrip(request)
	if roundTripErr != nil || response == nil || response.Body == nil {
		t.releaseEpoch(epoch)
		return response, roundTripErr
	}
	response.Body = &managedResponseBody{
		body:    response.Body,
		release: func() { t.releaseEpoch(epoch) },
	}
	return response, roundTripErr
}

// applyRedirectHeaders applies the static headers to a redirect request without
// undoing net/http's sensitive-header stripping at a cross-host boundary. A
// same-site (same host or subdomain) redirect keeps the configured values.
func applyRedirectHeaders(request *http.Request, headers http.Header, host string) {
	initial := initialRedirectURL(request)
	allowed := redirectHostAllowed(initial, request.URL)
	for header, values := range headers {
		if !allowed && isSensitiveRedirectHeader(header) {
			continue
		}
		request.Header[header] = append([]string(nil), values...)
	}
	if host != "" && allowed {
		request.Host = host
	}
}

// CloseIdleConnections releases the epoch's idle connections and keeps the epoch itself.
//
// # Why the epoch is NOT swapped out here
//
// This used to be Reset's body minus the cheap rebuild: Swap(nil), close the old epoch's idle
// connections, retire it. Swapping is what makes the difference, and it is the wrong difference for
// a trim. The pointer becoming nil is indistinguishable, at the next RoundTrip, from "no transport
// has been built yet", so getEpoch runs the factory - a NEW inner transport, a new base TLS config
// consumer, a new socket pool - and every request issued after the swap races a live stream on the
// OLD epoch: two transports dialing the same server at once, which is more connections and more
// memory than the trim released. It also discards the inner transport's remembered verdicts (the
// H3-broken memory, most visibly) on a network they were still true for, so the next request
// re-learns them at the cost of a failed dial.
//
// The two callers that must replace the inner transport both go through Reset, which is where the
// generation boundary lives: DNS ResetNetwork and the reference manager's unreferenced-transport
// reset. CloseIdleConnections is reached from the memory-trim pass, from a pause, from an
// unreferenced outbound and from a one-shot probe's defer - every one of them wants the pools
// dropped, not the transport replaced. A trim that replaced it would be a reconnect trigger
// wearing a memory-management name, which is the shape the memory-pressure path must not have.
//
// # Live streams
//
// The deferred close is untouched: the active count on the epoch still governs when the transport
// is torn down, so a stream mid-body keeps its connection until the body is closed. Nothing here
// waits on one either, which is what keeps the ramp-beside-a-blocked-writer teardown bounded.
func (t *ManagedTransport) CloseIdleConnections() {
	epoch := t.epoch.Load()
	if epoch == nil {
		return
	}
	epoch.transport.CloseIdleConnections()
}

func (t *ManagedTransport) Reset() {
	if t.closed.Load() {
		// A network change after Close has nothing to rebuild: the transport was released, and
		// building a replacement here would hand the closed transport a live socket pool again.
		return
	}
	oldEpoch := t.epoch.Swap(nil)
	if t.cheapRebuild {
		t.rebuildAccess.Lock()
		if t.epoch.Load() == nil && !t.closed.Load() {
			inner, err := t.factory()
			if err == nil {
				t.epoch.Store(&transportEpoch{transport: inner})
			}
		}
		t.rebuildAccess.Unlock()
	}
	t.retireEpoch(oldEpoch)
}

func (t *ManagedTransport) close() error {
	// First, so a request that reads the epoch below cannot rebuild it: the swap and the build are
	// serialised by rebuildAccess, and this flag is what makes "closed" a different answer from
	// "not built yet" inside that section.
	t.closed.Store(true)
	t.rebuildAccess.Lock()
	epoch := t.epoch.Swap(nil)
	t.rebuildAccess.Unlock()
	var closeErr error
	if epoch != nil {
		closeErr = epoch.transport.Close()
	}
	if t.dialerReferences != nil {
		t.dialerReferences.Release()
	}
	return closeErr
}

var _ adapter.HTTPTransport = (*sharedRef)(nil)

type sharedRef struct {
	managed *ManagedTransport
	shared  *sharedState
	idle    atomic.Bool
}

type sharedState struct {
	activeRefs atomic.Int32
}

func newSharedRef(managed *ManagedTransport, shared *sharedState) *sharedRef {
	shared.activeRefs.Add(1)
	return &sharedRef{
		managed: managed,
		shared:  shared,
	}
}

func (r *sharedRef) RoundTrip(request *http.Request) (*http.Response, error) {
	if r.idle.CompareAndSwap(true, false) {
		r.shared.activeRefs.Add(1)
	}
	return r.managed.RoundTrip(request)
}

func (r *sharedRef) CloseIdleConnections() {
	if r.idle.CompareAndSwap(false, true) {
		if r.shared.activeRefs.Add(-1) == 0 {
			r.managed.CloseIdleConnections()
		}
	}
}

func (r *sharedRef) Reset() {
	r.managed.Reset()
}
