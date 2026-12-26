package quic

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	mDNS "github.com/miekg/dns"
)

// Exercise the ConnPoolSingle lease with real DoQ streams on one loopback
// QUIC connection: two exchanges overlap, one deadline expires while the
// server is still withholding both replies, and the surviving query must
// complete on the same connection. This is the active consumer of the shared
// pool whose retirement semantics M-03 changes.
func TestM03R2ActualDoQConcurrentExchangeSurvivesSiblingTimeout(t *testing.T) {
	server := startDoQTestServer(t, true)
	dialer := &countingDialer{}
	clientTransport := newDoQTestTransport(t, dialer, server.addr)
	t.Cleanup(func() { _ = clientTransport.connection.Close() })

	type result struct {
		response *mDNS.Msg
		err      error
	}
	shortCtx, cancelShort := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancelShort()
	longCtx, cancelLong := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancelLong()
	shortDone := make(chan result, 1)
	longDone := make(chan result, 1)
	var exchanges atomic.Int32
	go func() {
		exchanges.Add(1)
		response, err := clientTransport.Exchange(shortCtx, m03DoQQuery("short.doq.m03.example."))
		shortDone <- result{response: response, err: err}
	}()
	go func() {
		exchanges.Add(1)
		response, err := clientTransport.Exchange(longCtx, m03DoQQuery("survivor.doq.m03.example."))
		longDone <- result{response: response, err: err}
	}()
	for i := 0; i < 2; i++ {
		select {
		case <-server.queryCh:
		case <-time.After(5 * time.Second):
			t.Fatal("both real DoQ exchanges did not reach the shared loopback QUIC connection")
		}
	}
	if exchanges.Load() != 2 || dialer.dials.Load() != 1 || server.conns.Load() != 1 {
		t.Fatalf("DoQ exchanges were not concurrent on one physical connection: started=%d dials=%d serverConns=%d",
			exchanges.Load(), dialer.dials.Load(), server.conns.Load())
	}
	var shortResult result
	select {
	case shortResult = <-shortDone:
	case <-time.After(5 * time.Second):
		t.Fatal("short-deadline DoQ exchange did not return")
	}
	if shortResult.err == nil {
		t.Fatal("short-deadline DoQ exchange unexpectedly succeeded while the server still withheld its reply")
	}
	select {
	case result := <-longDone:
		t.Fatalf("slow DoQ sibling returned before its withheld reply was released: response=%v err=%v", result.response, result.err)
	default:
	}
	select {
	case <-server.connGone:
		t.Fatalf("short query timeout tore down the shared DoQ connection while the sibling was active: short=%v", shortResult.err)
	default:
	}
	close(server.release)
	var longResult result
	select {
	case longResult = <-longDone:
	case <-time.After(5 * time.Second):
		t.Fatal("slow DoQ sibling did not finish after the server released its reply")
	}
	if longResult.err != nil {
		t.Fatalf("slow DoQ sibling failed after the other query timed out: %v", longResult.err)
	}
	if longResult.response == nil || len(longResult.response.Question) != 1 ||
		longResult.response.Question[0].Name != "survivor.doq.m03.example." {
		t.Fatalf("slow DoQ sibling got wrong response: %+v", longResult.response)
	}
	if dialer.dials.Load() != 1 || server.conns.Load() != 1 {
		t.Fatalf("surviving sibling was retried on another connection: dials=%d serverConns=%d",
			dialer.dials.Load(), server.conns.Load())
	}
	// The surviving healthy connection must remain reusable for the next real
	// query, with no extra dial or handshake.
	nextResponse, err := clientTransport.Exchange(longCtx, m03DoQQuery("next.doq.m03.example."))
	if err != nil {
		t.Fatalf("post-timeout reuse query failed: %v", err)
	}
	if nextResponse == nil || len(nextResponse.Question) != 1 || nextResponse.Question[0].Name != "next.doq.m03.example." {
		t.Fatalf("post-timeout reuse query got wrong response: %+v", nextResponse)
	}
	if dialer.dials.Load() != 1 || server.conns.Load() != 1 {
		t.Fatalf("post-timeout reuse dialled again: dials=%d serverConns=%d", dialer.dials.Load(), server.conns.Load())
	}
}

func m03DoQQuery(name string) *mDNS.Msg {
	message := new(mDNS.Msg)
	message.SetQuestion(name, mDNS.TypeA)
	message.RecursionDesired = true
	return message
}
