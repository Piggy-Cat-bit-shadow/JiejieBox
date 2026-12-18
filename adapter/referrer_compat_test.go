package adapter_test

import (
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/stretchr/testify/require"
)

type legacyReferenceOwner struct{}

func (legacyReferenceOwner) References() []string { return []string{"outbound-a"} }

type splitReferenceOwner struct{}

func (splitReferenceOwner) References() ([]string, []string) {
	return []string{"outbound-b"}, []string{"dns-b"}
}

func TestReferencesOfAcceptsBothPublishedReferenceShapes(t *testing.T) {
	outbounds, dnsServers := adapter.ReferencesOf(legacyReferenceOwner{})
	require.Equal(t, []string{"outbound-a"}, outbounds)
	require.Nil(t, dnsServers)

	outbounds, dnsServers = adapter.ReferencesOf(splitReferenceOwner{})
	require.Equal(t, []string{"outbound-b"}, outbounds)
	require.Equal(t, []string{"dns-b"}, dnsServers)

	outbounds, dnsServers = adapter.ReferencesOf(struct{}{})
	require.Nil(t, outbounds)
	require.Nil(t, dnsServers)
}
