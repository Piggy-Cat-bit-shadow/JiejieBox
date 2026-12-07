//go:build with_trusttunnel

package trusttunnel

import (
	"context"
	"net/http"
	"testing"
)

// TestECHFallbackSessionIsLabelledHTTP2WithoutBecomingRecoverable pins the split between the
// carrier label and the fallback marker.
//
// The ECH branch calls the plain HTTP/2 connector on purpose: an ECH configuration-level refusal
// says nothing about the node's UDP path, so the session must not become eligible for a later
// HTTP/3 candidate. Before this, the carrier was derived from the marker alone, so SessionReused
// reported `h3` for a session that was actually running HTTP/2 - and any carrier-specific decision
// read the wrong value.
func TestECHFallbackSessionIsLabelledHTTP2WithoutBecomingRecoverable(t *testing.T) {
	session := echHTTP2Session{conn: &aliveSession{}}

	if carrier := (&Client{protocol: ProtocolHTTP3}).carrierOfConn(session); carrier != ProtocolHTTP2 {
		t.Fatalf("ECH fallback carrier = %q, want %q: the session runs on HTTP/2", carrier, ProtocolHTTP2)
	}
	if usedFallback(session) {
		t.Fatal("the ECH fallback must not be recoverable: an ECH refusal says nothing about the UDP path")
	}
	if !session.alive() {
		t.Fatal("the wrapper must forward liveness to the session it labels")
	}
	if err := session.close(); err != nil {
		t.Fatalf("close: %v", err)
	}
}

// aliveSession is the smallest sessionConn that reports itself alive.
type aliveSession struct{}

func (s *aliveSession) roundTrip(context.Context, string, http.Header, bool) (*rawStream, error) {
	return nil, nil
}

func (s *aliveSession) alive() bool  { return true }
func (s *aliveSession) close() error { return nil }
