// Package dispatchprobe is the real Go side of the Darwin FFI lifetime probe.
//
// Call and CallDeadline mirror sing-ffi's reviewed synchronous DispatchProbe
// fixture and its error round trip: one callback carries a string back to
// Swift. CallDeadline additionally returns context.DeadlineExceeded so the
// generated failed=3 path is reachable through the public API (an importing
// consumer cannot construct DispatchProbeError(isDeadlineExceeded: true)).
// CallFromWorker invokes the same generated callback bridge from a real Go
// worker goroutine (started here, result returned over a channel), so the
// harness also exercises a callback initiated by Go rather than by Swift.
// No package here has any external dependency.
package dispatchprobe

import "context"

type Callback interface {
	Echo(text string) (string, error)
	Notify(title string)
}

type callResult struct {
	value string
	err   error
}

func Call(callback Callback, text string) (string, error) {
	callback.Notify(text)
	return callback.Echo(text)
}

func CallDeadline(callback Callback, text string) (string, error) {
	callback.Notify(text)
	return "", context.DeadlineExceeded
}

// CallFromWorker starts a fresh Go goroutine that calls Notify and Echo and
// sends the result back over a channel; CallFromWorker waits for that result.
// The Swift callback (generated _dispatch) therefore runs from a Go worker
// goroutine, not synchronously on the Swift caller's stack.
func CallFromWorker(callback Callback, text string) (string, error) {
	done := make(chan callResult, 1)
	go func() {
		callback.Notify(text)
		value, err := callback.Echo(text)
		done <- callResult{value: value, err: err}
	}()
	result := <-done
	return result.value, result.err
}
