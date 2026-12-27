// Package lxready is the bring-up window of a client endpoint whose tunnel
// comes up in the background (R2-62, LX SPEC-110 section 15, H1-H6).
//
// The upstream client endpoints openvpn, openconnect, sstp and ikev2 refuse
// a connection at once, without on_demand, until their tunnel is up. Their
// tunnel clients are external libraries: they give one wait for readiness
// that runs through failed attempts and do not tell a running attempt from
// a failed one. A connection is therefore not held by a time of its own:
// the endpoint has one window, opened when it is first seen not ready after
// it was ready or started, and connections wait for the tunnel until that
// window ends. After it the refusal at once is back until the tunnel has
// been seen ready again.
//
// The masque-client endpoint has finer rules of its own and is not a user of
// this package.
package lxready

import (
	"context"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
	"weak"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/urltest"
	C "github.com/sagernet/sing-box/constant"
)

// Timeout is the length of a bring-up window: the wait of the on_demand path.
// A variable for the tests.
var Timeout = C.TCPTimeout

// Held reports whether a dial with ctx waits for the tunnel. A delay
// measurement does not: the wait would end up in its record.
func Held(ctx context.Context) bool {
	return !urltest.IsMeasureContext(ctx)
}

// Window is the bring-up window of one endpoint.
type Window struct {
	// down is set while the endpoint has been seen not ready and not ready
	// again since; the path of a ready endpoint only loads it.
	down   atomic.Bool
	access sync.Mutex
	// generation identifies the current not-ready period. It changes only
	// when a window opens, so a late waiter can tell its own window from a
	// newer one and cannot clear or reset the newer window.
	generation uint64
	// end is when the window of the current not-ready period ends; it is in
	// the past once the window is over or closed.
	end time.Time
}

var windows sync.Map // weak.Pointer[T] of an endpoint -> *Window

// WindowOf returns the window of an endpoint. It lives as long as the
// endpoint: the endpoint structs are upstream's and get no field for it.
func WindowOf[T any](endpoint *T) *Window {
	key := weak.Make(endpoint)
	if window, loaded := windows.Load(key); loaded {
		return window.(*Window)
	}
	window, loaded := windows.LoadOrStore(key, &Window{})
	if !loaded {
		runtime.AddCleanup(endpoint, func(key weak.Pointer[T]) { windows.Delete(key) }, key)
	}
	return window.(*Window)
}

// Ready takes a dial that found the endpoint ready without a preceding
// readiness check to suspend at: the next time it is seen not ready, a new
// window opens. A caller that checks readiness first must capture Generation
// before that check and use ReadySince, so a check from an older window cannot
// clear a newer one.
func (w *Window) Ready() {
	if !w.down.Load() {
		return
	}
	w.access.Lock()
	w.down.Store(false)
	w.access.Unlock()
}

// Generation returns the current bring-up-window generation. A dial captures
// it before checking the endpoint and passes it to ReadySince, so the
// readiness it observed is tied to that window.
func (w *Window) Generation() uint64 {
	w.access.Lock()
	defer w.access.Unlock()
	return w.generation
}

// ReadySince takes a readiness observation that began at generation: only a
// success for the current window clears down. A late success of an older check
// or waiter cannot clear a newer not-ready period.
func (w *Window) ReadySince(generation uint64) {
	w.access.Lock()
	if w.generation == generation {
		w.down.Store(false)
	}
	w.access.Unlock()
}

// Wait takes a dial that found the endpoint not ready. The first one of a
// not-ready period opens the window; a dial inside it waits until the endpoint
// accepts dials or the window ends, a dial after it does not wait.
//
// A nil result leaves the dial to the endpoint: it goes on if the tunnel is
// up and gets the endpoint's own refusal otherwise. The error is the end of
// ctx. A terminal error of the client, such as rejected credentials, or a
// closed client closes the window.
func (w *Window) Wait(ctx context.Context, endpoint adapter.EndpointReadyWaiter) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	now := time.Now()
	w.access.Lock()
	if !w.down.Load() {
		w.generation++
		w.down.Store(true)
		w.end = now.Add(Timeout)
	}
	generation := w.generation
	end := w.end
	w.access.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if !now.Before(end) {
		return nil
	}
	waitCtx, cancel := context.WithDeadline(ctx, end)
	err := endpoint.WaitEndpointReady(waitCtx)
	ended := waitCtx.Err() != nil
	cancel()
	if err := ctx.Err(); err != nil {
		return err
	}
	switch {
	case err == nil:
		w.ReadySince(generation)
		return nil
	case ended:
		return nil
	default:
		w.access.Lock()
		if w.down.Load() && w.generation == generation && w.end.Equal(end) {
			w.end = time.Time{}
		}
		w.access.Unlock()
		return nil
	}
}
