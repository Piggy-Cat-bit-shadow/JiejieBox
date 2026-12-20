package originca

import (
	"context"
	"errors"
	"io/fs"
	"testing"

	"github.com/caddyserver/certmagic"
	"github.com/stretchr/testify/require"
)

// failingCertStorage is a minimal in-memory certmagic.Storage. Embedding the interface
// supplies the locking/metadata methods this test never reaches; Store, Load and Delete
// are the three storeCertificateResource uses.
type failingCertStorage struct {
	certmagic.Storage
	values map[string][]byte
	failOn string
}

func (s *failingCertStorage) Store(_ context.Context, key string, value []byte) error {
	if key == s.failOn {
		return errors.New("simulated storage write failure")
	}
	s.values[key] = append([]byte(nil), value...)
	return nil
}

func (s *failingCertStorage) Load(_ context.Context, key string) ([]byte, error) {
	value, loaded := s.values[key]
	if !loaded {
		return nil, fs.ErrNotExist
	}
	return append([]byte(nil), value...), nil
}

func (s *failingCertStorage) Delete(_ context.Context, key string) error {
	delete(s.values, key)
	return nil
}

// TestAuditOriginCAFailedRenewalKeepsLastGoodCache covers the certificate cache's failure
// cleanup. A renewal writes private key, certificate and metadata under the SAME keys the
// previous (still valid) certificate occupies. If a later Store fails, the old code rolled
// back by DELETEing the keys it had already written. Those keys held the last-good pair:
// a transient write error during renewal destroyed a perfectly usable cached certificate.
// On the next start the store looks empty and must contact Cloudflare again; offline or on
// an expired API token the TLS listener cannot serve at all, even though its last-good
// certificate was still valid moments earlier.
func TestAuditOriginCAFailedRenewalKeepsLastGoodCache(t *testing.T) {
	const issuerKey = "cloudflare-origin-ca-origin-rsa"
	namesKey := (&certmagic.CertificateResource{SANs: []string{"origin.test"}}).NamesKey()
	privateKeyFile := certmagic.StorageKeys.SitePrivateKey(issuerKey, namesKey)
	certificateFile := certmagic.StorageKeys.SiteCert(issuerKey, namesKey)
	metadataFile := certmagic.StorageKeys.SiteMeta(issuerKey, namesKey)

	oldValues := map[string][]byte{
		privateKeyFile:  []byte("last-good-private-key"),
		certificateFile: []byte("last-good-certificate"),
		metadataFile:    []byte("last-good-metadata"),
	}
	for _, failingKey := range []string{metadataFile, certificateFile} {
		t.Run(failingKey, func(t *testing.T) {
			storage := &failingCertStorage{values: map[string][]byte{}, failOn: failingKey}
			for key, value := range oldValues {
				storage.values[key] = append([]byte(nil), value...)
			}

			err := storeCertificateResource(context.Background(), storage, issuerKey, certmagic.CertificateResource{
				SANs:           []string{"origin.test"},
				CertificatePEM: []byte("new-certificate"),
				PrivateKeyPEM:  []byte("new-private-key"),
				IssuerData:     []byte(`{"request_type":"origin-rsa"}`),
			})
			require.Error(t, err, "the injected write failure must be reported")

			for _, key := range []string{privateKeyFile, certificateFile, metadataFile} {
				value, loadErr := storage.Load(context.Background(), key)
				require.NoError(t, loadErr, "a failed renewal must not delete the last-good cache entry %s", key)
				require.Equal(t, string(oldValues[key]), string(value),
					"a failed renewal must leave the last-good cached value at %s", key)
			}
			// And the store must still be usable for the next successful renewal.
			storage.failOn = ""
			require.NoError(t, storeCertificateResource(context.Background(), storage, issuerKey, certmagic.CertificateResource{
				SANs:           []string{"origin.test"},
				CertificatePEM: []byte("new-certificate"),
				PrivateKeyPEM:  []byte("new-private-key"),
				IssuerData:     []byte(`{"request_type":"origin-rsa"}`),
			}))
			value, loadErr := storage.Load(context.Background(), certificateFile)
			require.NoError(t, loadErr)
			require.Equal(t, "new-certificate", string(value))
		})
	}
}
