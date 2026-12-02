package dns

// A failed exchange must be logged, and a policy reject must not be.
//
// # The two halves
//
// `Exchange` and `ExchangeAsync` are the entry points every query goes through. Upstream added an
// error log to both when the rules walk fails — the fork had none, so a dead upstream produced a
// failed query with no diagnostic at all.
//
// The guard is the interesting part: a reject ACTION has answered the query. It is reported upward as
// an error because DNS has no other way to say "refused", but logging it would drown real failures in
// the expected outcome of every blocked domain.

import (
	"testing"

	mDNS "github.com/miekg/dns"

	R "github.com/sagernet/sing-box/route/rule"
	E "github.com/sagernet/sing/common/exceptions"

	"github.com/stretchr/testify/require"
)

func TestExchangeFailureIsLoggedButARejectIsNot(t *testing.T) {
	failure := E.New("upstream unreachable")

	require.True(t, shouldLogExchangeFailure(exchangeWithRulesResult{err: failure}),
		"a real exchange failure must be logged")

	require.False(t, shouldLogExchangeFailure(exchangeWithRulesResult{
		err:          failure,
		rejectAction: &R.RuleActionReject{},
	}), "a reject action HAS answered the query; logging it as a failure would hide real ones")

	require.False(t, shouldLogExchangeFailure(exchangeWithRulesResult{}),
		"a successful exchange logs nothing")
}

func TestExchangeFailureMessageSurvivesAMalformedMessage(t *testing.T) {
	message := &mDNS.Msg{Question: []mDNS.Question{{
		Name:   "example.com.",
		Qtype:  mDNS.TypeA,
		Qclass: mDNS.ClassINET,
	}}}
	formatted := exchangeFailureMessage(message)
	require.Contains(t, formatted, "exchange failed for")
	require.Contains(t, formatted, "example.com.")

	// A log statement must never be able to panic the resolver, so a message without a question is
	// described rather than indexed.
	require.Equal(t, "exchange failed for a message with no question", exchangeFailureMessage(&mDNS.Msg{}))
	require.Equal(t, "exchange failed for a message with no question", exchangeFailureMessage(nil))
}
