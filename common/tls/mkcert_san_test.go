package tls

import (
	"crypto/x509"
	"encoding/pem"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// parseGeneratedCertificate is the decoder the SAN assertions share: the pair returned by
// GenerateCertificate is PEM for both halves, and the certificate is what a client validates.
func parseGeneratedCertificate(t *testing.T, certificatePEM []byte) *x509.Certificate {
	t.Helper()
	block, _ := pem.Decode(certificatePEM)
	require.NotNil(t, block, "the generated certificate is not PEM")
	certificate, err := x509.ParseCertificate(block.Bytes)
	require.NoError(t, err)
	return certificate
}

// TestGenerateCertificateSANFollowsServerName covers the IP half of upstream b2dc806b0. A server_name
// that parses as an IP used to be written to DNSNames only, which produces a certificate that a client
// connecting by that IP rejects: Go's VerifyHostname matches an IP candidate against IPAddresses, not
// against DNSNames. Both halves are asserted, including the negative one - an IP must not also be
// recorded as a DNS name, or the certificate claims a name no resolver owns.
func TestGenerateCertificateSANFollowsServerName(t *testing.T) {
	t.Run("ip server name is an IP SAN", func(t *testing.T) {
		_, certificatePEM, err := GenerateCertificate(nil, nil, time.Now, "192.0.2.10", time.Now().Add(time.Hour))
		require.NoError(t, err)
		certificate := parseGeneratedCertificate(t, certificatePEM)
		require.Len(t, certificate.IPAddresses, 1, "an IP server_name must produce exactly one IP SAN")
		require.True(t, certificate.IPAddresses[0].Equal(net.ParseIP("192.0.2.10")),
			"the IP SAN is %v, not the server_name", certificate.IPAddresses)
		require.Empty(t, certificate.DNSNames, "an IP must not also be recorded as a DNS name")
		require.NoError(t, certificate.VerifyHostname("192.0.2.10"))
	})
	t.Run("dns server name is a DNS SAN", func(t *testing.T) {
		_, certificatePEM, err := GenerateCertificate(nil, nil, time.Now, "mkcert.example", time.Now().Add(time.Hour))
		require.NoError(t, err)
		certificate := parseGeneratedCertificate(t, certificatePEM)
		require.Empty(t, certificate.IPAddresses, "a DNS server_name must not produce an IP SAN")
		require.Equal(t, []string{"mkcert.example"}, certificate.DNSNames)
		require.NoError(t, certificate.VerifyHostname("mkcert.example"))
	})
}
