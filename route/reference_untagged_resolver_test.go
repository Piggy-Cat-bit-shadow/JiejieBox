package route

import (
	"context"
	"testing"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/stretchr/testify/require"
)

func TestDomainResolverTableUsesBoxRuntimeTagsForUntaggedOutbounds(t *testing.T) {
	options := option.Options{
		Outbounds: []option.Outbound{
			{Options: &option.HTTPOutboundOptions{DialerOptions: option.DialerOptions{AbstractDialerOptions: option.AbstractDialerOptions{DomainResolver: &option.DomainResolveOptions{Server: "resolver-a"}}}}},
			{Options: &option.HTTPOutboundOptions{DialerOptions: option.DialerOptions{AbstractDialerOptions: option.AbstractDialerOptions{DomainResolver: &option.DomainResolveOptions{Server: "resolver-b"}}}}},
		},
	}
	manager := NewReferenceManager(context.Background(), log.NewNOPFactory().Logger(), options)
	require.Equal(t, "resolver-a", manager.domainResolvers["0"])
	require.Equal(t, "resolver-b", manager.domainResolvers["1"])
	_, hasEmpty := manager.domainResolvers[""]
	require.False(t, hasEmpty, "two untagged declarations must not overwrite one empty-string key")
}
