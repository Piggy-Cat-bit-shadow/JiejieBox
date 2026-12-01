package clashapi

// The logs subscription, and the reader that goes away.
//
// # Why this is a test and not a code review note
//
// `/logs` is the one streaming endpoint with no ticker. `/traffic` and `/memory` wake on an
// interval, so a reader that has gone away is discovered the next time the handler writes and the
// write fails. `/logs` only wakes when a log line is produced. The handler therefore selects on the
// Box's context and on the subscription, but for a long time NOT on the reader's own request
// context - so a dashboard that closed its logs panel left the handler parked on `subscription`,
// holding one goroutine, one buffered subscription channel and one CLOSE_WAIT socket. Measured on
// the release candidate: five abandoned HTTP readers took the process from 11 to 16 goroutines and
// they did not come back until six log lines had been produced.
//
// # The contract this pins
//
// "When the reader disconnects, the handler returns" - with no log line ever produced, and with the
// Box still open. The factory is the NOP one precisely because it never delivers an entry: if the
// test produced a log line it would pass for the wrong reason, because the failed write is what
// used to release the reader.

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/sagernet/sing-box/log"

	"github.com/stretchr/testify/require"
)

// newSilentObservableLogFactory is an OBSERVABLE factory that writes nowhere, so a subscription can
// be taken and then never delivered to. `log.NewNOPFactory()` cannot be used: its Subscribe returns
// `os.ErrInvalid` and the handler answers 204 immediately, which would make both tests below pass
// without exercising the loop at all.
func newSilentObservableLogFactory(t *testing.T) log.ObservableFactory {
	t.Helper()
	factory := log.NewDefaultFactory(context.Background(), log.Formatter{}, io.Discard, "", nil, true)
	require.NoError(t, factory.Start())
	t.Cleanup(func() { _ = factory.Close() })
	return factory
}

// TestAnAbandonedLogsReaderReturnsWithoutALogLine is the leak, stated as the behaviour it broke.
func TestAnAbandonedLogsReaderReturnsWithoutALogLine(t *testing.T) {
	// The Box stays open for the whole test: nothing but the reader's own disconnection may be
	// allowed to release the handler, or the assertion would prove the wrong mechanism.
	boxContext, closeBox := context.WithCancel(context.Background())
	defer closeBox()

	requestContext, disconnectReader := context.WithCancel(context.Background())
	defer disconnectReader()
	request := httptest.NewRequest(http.MethodGet, "/logs?level=info", nil).WithContext(requestContext)

	handler := getLogs(boxContext, newSilentObservableLogFactory(t))
	returned := make(chan struct{})
	go func() {
		defer close(returned)
		handler(newDiscardResponseWriter(), request)
	}()

	// Give the handler time to subscribe and park in its select. A short wait is enough and is not
	// a substitute for a condition: the assertion below is "it returned", not "it returned quickly".
	time.Sleep(50 * time.Millisecond)
	select {
	case <-returned:
		t.Fatal("the handler returned before the reader disconnected, so this test cannot tell whether " +
			"the disconnection is what releases it")
	default:
	}

	disconnectReader()

	select {
	case <-returned:
	case <-time.After(5 * time.Second):
		t.Fatal("an abandoned /logs reader never returned: with no log line to fail a write on, the " +
			"handler stays parked on the subscription holding a goroutine, its buffered channel and " +
			"its socket, and a silent kernel never reclaims them")
	}
	require.NoError(t, boxContext.Err(), "the Box context was not cancelled: the reader's own "+
		"disconnection is the only thing that may have released the handler")
}

// TestAnOpenLogsReaderSurvivesTheRequestOfAnother keeps the fix from becoming "return immediately".
//
// A regression in the other direction - cancelling on any request context, or dropping the
// subscription eagerly - would silently turn `/logs` into a one-shot response, which a dashboard
// shows as a panel that never updates. This pins that an OPEN reader is still being served when a
// DIFFERENT reader goes away.
func TestAnOpenLogsReaderSurvivesTheRequestOfAnother(t *testing.T) {
	boxContext, closeBox := context.WithCancel(context.Background())
	defer closeBox()

	factory := newSilentObservableLogFactory(t)

	abandonedContext, disconnectAbandoned := context.WithCancel(context.Background())
	defer disconnectAbandoned()
	abandonedReturned := make(chan struct{})
	go func() {
		defer close(abandonedReturned)
		getLogs(boxContext, factory)(
			newDiscardResponseWriter(),
			httptest.NewRequest(http.MethodGet, "/logs?level=info", nil).WithContext(abandonedContext),
		)
	}()

	openContext, closeOpen := context.WithCancel(context.Background())
	defer closeOpen()
	openReturned := make(chan struct{})
	go func() {
		defer close(openReturned)
		getLogs(boxContext, factory)(
			newDiscardResponseWriter(),
			httptest.NewRequest(http.MethodGet, "/logs?level=info", nil).WithContext(openContext),
		)
	}()

	time.Sleep(50 * time.Millisecond)
	disconnectAbandoned()

	select {
	case <-abandonedReturned:
	case <-time.After(5 * time.Second):
		t.Fatal("the abandoned reader did not return")
	}

	select {
	case <-openReturned:
		t.Fatal("a reader was released by ANOTHER reader's disconnection: /logs would become a " +
			"one-shot response for every dashboard that opens more than one panel")
	default:
	}

	// And it still ends for its own reason.
	closeOpen()
	select {
	case <-openReturned:
	case <-time.After(5 * time.Second):
		t.Fatal("the open reader did not return when its own request context was cancelled")
	}
}
