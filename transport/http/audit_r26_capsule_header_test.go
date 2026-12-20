package http

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestAuditR26CapsuleProtocolNonTrueIsHandledAsAbsent covers the receiver rule in
// RFC 9297 section 3.4: a false Boolean has the same semantics as an absent field,
// and every other non-Boolean type MUST be handled as if the field were absent.
// This tree intentionally tolerates an absent declaration because the request
// already established the CONNECT-IP/CONNECT-UDP protocol. Consequently ?0, an
// invalid Boolean, a list, and repeated field lines must not fail an otherwise
// successful tunnel either.
func TestAuditR26CapsuleProtocolNonTrueIsHandledAsAbsent(t *testing.T) {
	for _, testCase := range []struct {
		name   string
		values []string
	}{
		{name: "absent", values: nil},
		{name: "false Boolean", values: []string{"?0"}},
		{name: "invalid Boolean", values: []string{"?2"}},
		{name: "integer", values: []string{"1"}},
		{name: "token", values: []string{"true"}},
		{name: "list", values: []string{"?1, ?1"}},
		{name: "repeated field", values: []string{"?1", "?1"}},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			header := make(http.Header)
			for _, value := range testCase.values {
				header.Add("Capsule-Protocol", value)
			}
			require.NoError(t, requireCapsuleProtocol(header, false),
				"a non-true value has absent semantics and absence is accepted")
			require.NoError(t, requireCapsuleProtocol(header, true),
				"the same rule applies on a datagram-capable carrier")
		})
	}
}
