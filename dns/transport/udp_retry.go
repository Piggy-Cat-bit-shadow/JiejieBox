package transport

import (
	"context"
	"errors"
	"net"
	"sync"
	"time"

	mDNS "github.com/miekg/dns"
)

// One UDP exchange is answered by the first matching response, bounded by its
// attempt deadline. A retry gets a new attempt deadline; the last attempt keeps
// the parent request deadline. The parent remains the single owner of the
// query: cancellation or its deadline ends both waiting and retrying.
//
// These are the three waits after the initial attempt. They cap the wrapper at
// four attempts. A quiet server normally receives at most four datagrams, but
// the multiplexer may also resend once inside an attempt when it retires a
// reused connection: the fixed wire bound is two sends per attempt, at most 8.
var udpRetryWaits = [...]time.Duration{
	time.Second,
	2 * time.Second,
	4 * time.Second,
}

// exchangeUDP drives the same multiplexer as before and retains its serial and
// reset handling. It resends only when the multiplexer reports a timeout or
// net.ErrClosed; an ordinary dial error remains terminal for the caller.
// net.ErrClosed from an already-closed pool or dialer is retried by the same
// rule, but sends no datagram: at most three extra ExchangeAsync calls return
// the same error. An attempt that timed out or lost its connection is retired
// by the multiplexer, so a subsequent wire retry acquires a fresh socket. A
// late response to an old attempt cannot be accepted on the new socket, and
// the old attempt's completion is ignored.
func (t *UDPTransport) exchangeUDP(ctx context.Context, message *mDNS.Msg) (*mDNS.Msg, error) {
	done := make(chan struct{})
	var (
		response *mDNS.Msg
		err      error
	)
	t.exchangeUDPAsync(ctx, message, func(callbackResponse *mDNS.Msg, callbackErr error) {
		response = callbackResponse
		err = callbackErr
		close(done)
	})
	<-done
	return response, err
}

func (t *UDPTransport) exchangeUDPAsync(ctx context.Context, message *mDNS.Msg, callback func(response *mDNS.Msg, err error)) {
	var finishOnce sync.Once
	finish := func(response *mDNS.Msg, err error) {
		finishOnce.Do(func() {
			callback(response, err)
		})
	}
	var attempt func(int)
	attempt = func(index int) {
		if err := ctx.Err(); err != nil {
			finish(nil, err)
			return
		}
		attemptCtx := ctx
		cancel := context.CancelFunc(func() {})
		if index < len(udpRetryWaits) {
			attemptCtx, cancel = context.WithTimeout(ctx, udpRetryWaits[index])
		}
		var attemptOnce sync.Once
		t.multiplexer.ExchangeAsync(attemptCtx, message, func(response *mDNS.Msg, err error) {
			attemptOnce.Do(func() {
				cancel()
				retryable := errors.Is(err, context.DeadlineExceeded) || errors.Is(err, net.ErrClosed)
				if err != nil && retryable && ctx.Err() == nil && index < len(udpRetryWaits) {
					attempt(index + 1)
					return
				}
				finish(response, err)
			})
		})
	}
	attempt(0)
}
