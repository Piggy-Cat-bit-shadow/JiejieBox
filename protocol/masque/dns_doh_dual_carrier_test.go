package masque

// D02b (second half): when both carriers of one assigned resolver fail, the caller must be able to
// recognise BOTH reasons.
//
// exchangeAssignedDoH tries same-connection DoH and then tunnel DoH. The aggregation used E.Cause,
// which keeps only the first error's unwrap chain, so a second-carrier refusal
// (ErrHTTP1FallbackNotAdvertised - "this advertisement does not allow an HTTP/1.1 fallback") was
// visible in the text but not to errors.Is. A caller deciding whether to retry a different
// resolver, or whether to report a policy refusal, could not tell the two apart.
//
// This case drives the real assigned entry with no same-connection carrier available and an h2-only
// tunnel advertisement, so both carriers fail: the aggregate must match the first failure by text
// and the second failure by identity.

import (
	"context"
	"strings"
	"testing"

	dnsTransport "github.com/sagernet/sing-box/dns/transport"

	mDNS "github.com/miekg/dns"
	"github.com/stretchr/testify/require"
)

func TestAssignedDoHBothCarriersFailedKeepsBothReasons(t *testing.T) {
	serverAddress, pool, server := startRecordedAssignedDoHServer(t, nil)
	dialer := newAssignedDoHDialer(serverAddress)

	// A nameserver whose advertisement names h2 only, so the tunnel carrier refuses an HTTP/1.1
	// fallback, and whose resolver asks for the same-connection carrier (unavailable here because
	// the executor is nil).
	nameserver := assignedH2DoHResolver()
	snapshot := compile(t, tcpRoutedCapability(), []string{""}, nameserver)
	decision := snapshot.decide("host.internal.example.")
	require.True(t, decision.usable)
	decision.configuration.resolvers[0].doh.sameConnection = true

	transport := assignedDoHTransport(t, dialer, decision.configuration, pool, nil)
	query := new(mDNS.Msg)
	query.SetQuestion("host.internal.example.", mDNS.TypeA)
	response, err := transport.Exchange(context.Background(), query)

	offered, requests := server.snapshot()
	t.Logf("dual-carrier failure: offered=%v requests=%v err=%v", offered, requests, err)

	require.Nil(t, response)
	require.Error(t, err)
	require.ErrorIs(t, err, dnsTransport.ErrHTTP1FallbackNotAdvertised,
		"the second carrier's refusal must stay reachable through the aggregate")
	require.True(t, strings.Contains(err.Error(), "same-connection DoH is not available"),
		"the first carrier's reason must stay in the message: %v", err)
	require.Equal(t, [][]string{{"h2"}}, offered,
		"the tunnel carrier must not widen the advertised ALPN set on the way to its failure")
	require.Empty(t, requests, "no HTTP/1.1 request may be sent when the advertisement is h2-only")
}
