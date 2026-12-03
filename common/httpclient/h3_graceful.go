//go:build with_quic

package httpclient

import (
	"errors"

	"github.com/sagernet/quic-go/http3"
)

// IsH3GracefulShutdown reports whether err is a peer refusing new request streams because it is
// winding an HTTP/3 connection down (RFC 9114 GOAWAY), rather than a verdict about the path.
//
// # Why this predicate is shared
//
// A planned shutdown says nothing about whether HTTP/3 works: the peer answered, on time, that it
// is draining. Both HTTP/3 consumers must classify it the same way or the same server restart
// demotes one of them for five minutes while the other recovers immediately. Before this existed,
// transport/http excluded its own graceful sentinel from its ladder and this package charged the
// raw quic-go sentinel to its own - the M2-05 inconsistency.
//
// It lives beside IsH3IdentityFailure for the same reason: two transports see the same error
// chains, and a second copy of the classification is the kind of duplicate that drifts.
func IsH3GracefulShutdown(err error) bool {
	return errors.Is(err, http3.ErrNoMoreStreams)
}
