package httpclient

import "time"

// The HTTP/3 degradation ladder is ONE policy, shared by every HTTP/3 consumer in this tree.
//
// # The two consumers
//
//   - transport/http (the proxy CONNECT tunnel): its own CAS ladder, because its verdict is
//     per-client and reset by a network change;
//   - this package's http3FallbackTransport (DoH, remote providers, the control plane): a
//     per-authority ladder with its own probe interval.
//
// They observe the same physical fact - whether QUIC to an authority works - so they must not
// disagree about how long a failure is remembered. They used to: the tunnel started at 5s and
// capped at 5m, while this package started at 5m and capped at 48h. The same server, failing the
// same way, was pinned to HTTP/2 for 5 seconds by one consumer and for two days by the other.
//
// # Why 5s -> 5m is the policy both use
//
// It is the ladder the QP2-05 work established and measured: one failure is one episode, a 5s
// first rung recovers quickly from a server restart, and the 5m ceiling bounds how often a path
// that is persistently unusable is re-charged. The longer 48h ceiling made a namespace-wide H3
// outage turn into a two-day HTTP/2 pin with no way to observe recovery except the 30s probe.
//
// Keeping the ladder's arithmetic duplicated is deliberate: the two consumers need different
// scopes and ordering (per client vs per authority, network-epoch reset vs prune), and forcing
// them through one mutable process-wide registry would make every request path share a lock and
// every test share state. What must not diverge is the POLICY, and that is these two values.
const (
	// H3BackoffInitial is the window armed by the first HTTP/3 failure of an episode.
	H3BackoffInitial = 5 * time.Second
	// H3BackoffMax is the ceiling the ladder doubles up to.
	H3BackoffMax = 5 * time.Minute
)
