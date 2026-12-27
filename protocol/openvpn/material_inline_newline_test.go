package openvpn

import (
	"encoding/pem"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	ovpn "github.com/sagernet/sing-openvpn"

	"github.com/stretchr/testify/require"
)

// crLineLines turns PEM lines into the lines left behind when a CRLF document is split on
// "\n": every retained line still ends in "\r".
func crLineLines(lines []string) []string {
	crLines := make([]string, len(lines))
	for index, line := range lines {
		crLines[index] = line + "\r"
	}
	return crLines
}

func TestInlineMaterialJoinNormalizesCarriageReturns(t *testing.T) {
	certificate, _ := serverTLSMaterial(t)
	lf := strings.Join(certificate, "\n")
	crlf := strings.ReplaceAll(lf, "\n", "\r\n")
	cases := []struct {
		name   string
		inline []string
		want   string
	}{
		{"lf-array", certificate, lf},
		{"cr-line-array", crLineLines(certificate), lf + "\n"},
		{"crlf-single-string", []string{crlf}, lf},
		{"bare-cr-single-string", []string{strings.ReplaceAll(lf, "\n", "\r")}, lf},
		{"cr-line-array-trailing-empty", append(crLineLines(certificate), ""), lf + "\n"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			material, err := materialSource("tls.certificate", testCase.inline, "")
			require.NoError(t, err)
			require.Equal(t, testCase.want, string(material.Content))
			block, _ := pem.Decode(material.Content)
			require.NotNil(t, block, "the joined content must still be a decodable PEM block")
		})
	}
}

func TestMaterialSourceEmptyAndPathBehaviorUnchanged(t *testing.T) {
	empty, err := materialSource("static_key", nil, "")
	require.NoError(t, err)
	require.False(t, empty.IsSet())
	require.Nil(t, empty.Content)
	require.Empty(t, empty.Path)

	onlyEmptyLine, err := materialSource("static_key", []string{""}, "")
	require.NoError(t, err)
	require.False(t, onlyEmptyLine.IsSet())
	require.Empty(t, onlyEmptyLine.Content)

	pathOnly, err := materialSource("tls.certificate", nil, "/nonexistent/synthetic.pem")
	require.NoError(t, err)
	require.Equal(t, "/nonexistent/synthetic.pem", pathOnly.Path)
	require.Nil(t, pathOnly.Content)
	require.True(t, pathOnly.IsSet())

	_, err = materialSource("tls.certificate", []string{"-----BEGIN CERTIFICATE-----"}, "/nonexistent/synthetic.pem")
	require.ErrorIs(t, err, ovpn.ErrMaterialSourceConflict)

	_, err = requiredMaterialSource("static_key", nil, "")
	require.ErrorContains(t, err, "missing `static_key`")
}

// TestInlineMaterialLineEndingsReachClientStart drives the same pinned sing-openvpn
// configuration check production reaches from Client.Start. A CRLF document split into inline
// lines must load like the same document passed as one LF string or as a CRLF file path.
func TestInlineMaterialLineEndingsReachClientStart(t *testing.T) {
	certificate, key := serverTLSMaterial(t)
	address, _, stopServer := startSilentTCPServer(t)
	defer stopServer()
	host, portText, err := net.SplitHostPort(address)
	require.NoError(t, err)
	port, err := net.LookupPort("tcp", portText)
	require.NoError(t, err)

	certPEM := strings.Join(certificate, "\n")
	keyPEM := strings.Join(key, "\n")
	directory := t.TempDir()
	writeFile := func(name, content string) string {
		t.Helper()
		path := filepath.Join(directory, name)
		require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
		return path
	}
	crlfCert := strings.ReplaceAll(certPEM, "\n", "\r\n")
	crlfKey := strings.ReplaceAll(keyPEM, "\n", "\r\n")
	crlfCertificatePath := writeFile("ca.crt", crlfCert)
	crlfClientCertificatePath := writeFile("client.crt", crlfCert)
	crlfClientKeyPath := writeFile("client.key", crlfKey)

	cases := map[string]func(tls *option.OpenVPNOutboundTLSOptions){
		"lf-array": func(tls *option.OpenVPNOutboundTLSOptions) {
			tls.Certificate = certificate
			tls.ClientCertificate = certificate
			tls.ClientKey = key
		},
		"cr-line-array": func(tls *option.OpenVPNOutboundTLSOptions) {
			tls.Certificate = crLineLines(certificate)
			tls.ClientCertificate = crLineLines(certificate)
			tls.ClientKey = crLineLines(key)
		},
		"crlf-single-string": func(tls *option.OpenVPNOutboundTLSOptions) {
			tls.Certificate = []string{crlfCert}
			tls.ClientCertificate = []string{crlfCert}
			tls.ClientKey = []string{crlfKey}
		},
		"bare-cr-single-string": func(tls *option.OpenVPNOutboundTLSOptions) {
			tls.Certificate = []string{strings.ReplaceAll(certPEM, "\n", "\r")}
			tls.ClientCertificate = []string{strings.ReplaceAll(certPEM, "\n", "\r")}
			tls.ClientKey = []string{strings.ReplaceAll(keyPEM, "\n", "\r")}
		},
		"crlf-file-path": func(tls *option.OpenVPNOutboundTLSOptions) {
			tls.CertificatePath = crlfCertificatePath
			tls.ClientCertificatePath = crlfClientCertificatePath
			tls.ClientKeyPath = crlfClientKeyPath
		},
	}
	for _, name := range []string{"lf-array", "crlf-single-string", "cr-line-array", "bare-cr-single-string", "crlf-file-path"} {
		t.Run(name, func(t *testing.T) {
			tlsOptions := &option.OpenVPNOutboundTLSOptions{}
			cases[name](tlsOptions)
			endpoint, err := NewClientEndpoint(endpointTestContext(), nil, log.NewNOPFactory().Logger(), "r244-"+name,
				option.OpenVPNClientEndpointOptions{
					ServerOptions: option.ServerOptions{Server: host, ServerPort: uint16(port)},
					Network:       "tcp",
					TLS:           tlsOptions,
				})
			require.NoError(t, err)
			clientEndpoint, ok := endpoint.(*ClientEndpoint)
			require.True(t, ok)
			t.Cleanup(clientEndpoint.cancelLoop)
			require.NoError(t, clientEndpoint.client.Start(), "inline TLS material must load regardless of line endings")
			require.NoError(t, clientEndpoint.client.Close())
		})
	}
}
