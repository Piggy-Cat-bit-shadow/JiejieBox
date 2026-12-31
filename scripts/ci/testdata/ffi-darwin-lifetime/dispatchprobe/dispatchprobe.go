// Package dispatchprobe is the real Go side of the Darwin FFI lifetime probe.
//
// Call and CallDeadline mirror sing-ffi's reviewed synchronous DispatchProbe
// fixture and its error round trip: one callback carries a string back to
// Swift. CallDeadline additionally returns context.DeadlineExceeded so the
// generated failed=3 path is reachable through the public API (an importing
// consumer cannot construct DispatchProbeError(isDeadlineExceeded: true)).
// No package here has any external dependency.
package dispatchprobe

import "context"

type Callback interface {
	Echo(text string) (string, error)
	Notify(title string)
}

func Call(callback Callback, text string) (string, error) {
	callback.Notify(text)
	return callback.Echo(text)
}

func CallDeadline(callback Callback, text string) (string, error) {
	callback.Notify(text)
	return "", context.DeadlineExceeded
}
