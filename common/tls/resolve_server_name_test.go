package tls

import (
	"testing"

	"github.com/sagernet/sing-box/option"
	"github.com/stretchr/testify/require"
)

func TestResolveServerName(t *testing.T) {
	for _, testCase := range []struct {
		name                 string
		serverAddress        string
		options              option.OutboundTLSOptions
		allowEmptyServerName bool
		want                 string
		wantErr              bool
	}{
		{
			name:          "explicit server name wins",
			serverAddress: "dial.example",
			options:       option.OutboundTLSOptions{ServerName: "sni.example"},
			want:          "sni.example",
		},
		{
			name:          "server address fallback",
			serverAddress: "dial.example",
			want:          "dial.example",
		},
		{
			name:          "server name wins over address with insecure",
			serverAddress: "dial.example",
			options:       option.OutboundTLSOptions{ServerName: "sni.example", Insecure: true},
			want:          "sni.example",
		},
		{
			name:          "missing both is rejected",
			serverAddress: "",
			wantErr:       true,
		},
		{
			name:          "missing both allowed when insecure",
			serverAddress: "",
			options:       option.OutboundTLSOptions{Insecure: true},
			want:          "",
		},
		{
			name:                 "missing both allowed by caller option",
			serverAddress:        "",
			allowEmptyServerName: true,
			want:                 "",
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			serverName, err := resolveServerName(testCase.serverAddress, testCase.options, testCase.allowEmptyServerName)
			if testCase.wantErr {
				require.ErrorIs(t, err, errMissingServerName)
				return
			}
			require.NoError(t, err)
			require.Equal(t, testCase.want, serverName)
		})
	}
}
