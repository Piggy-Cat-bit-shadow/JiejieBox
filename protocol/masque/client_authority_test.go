package masque

import (
	"reflect"
	"testing"

	"github.com/sagernet/sing-box/option"
	"github.com/stretchr/testify/require"
)

func TestMASQUEClientUsesTLSServerNameAsDefaultAuthority(t *testing.T) {
	created, err := buildTestEndpoint(t, nil, "192.0.2.1", option.OutboundTLSOptions{
		Enabled:    true,
		ServerName: "sni.example",
		Insecure:   true,
	})
	require.NoError(t, err)
	endpoint := created.(*ClientEndpoint)
	t.Cleanup(func() { _ = endpoint.Close() })

	httpClient := httpClientOf(t, endpoint)
	require.NotNil(t, httpClient)
	authorityOverride := reflect.ValueOf(httpClient).Elem().FieldByName("authorityOverride").String()
	require.Equal(t, "sni.example", authorityOverride,
		"with no explicit Host, MASQUE must inherit the HTTP client's TLS ServerName authority fallback")
}
