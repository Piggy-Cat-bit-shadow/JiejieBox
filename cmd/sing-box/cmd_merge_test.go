package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/tls"
	"github.com/sagernet/sing-box/include"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json"

	"github.com/stretchr/testify/require"
)

func writeMergeTestKeyPair(t *testing.T, certificatePath, keyPath, commonName string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: commonName},
		DNSNames:     []string{commonName},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	require.NoError(t, err)
	keyDER, err := x509.MarshalECPrivateKey(key)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(certificatePath,
		pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600))
	require.NoError(t, os.WriteFile(keyPath,
		pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}), 0o600))
}

func TestMergeTLSInboundOptionsInlinesAndClearsPaths(t *testing.T) {
	directory := t.TempDir()
	certificatePath := filepath.Join(directory, "server.pem")
	keyPath := filepath.Join(directory, "server.key")
	writeMergeTestKeyPair(t, certificatePath, keyPath, "merge-clear.test")
	certificatePEM, err := os.ReadFile(certificatePath)
	require.NoError(t, err)
	keyPEM, err := os.ReadFile(keyPath)
	require.NoError(t, err)
	_, echKeyPEM, err := tls.ECHKeygenDefault("merge-clear.test")
	require.NoError(t, err)
	echKeyPath := filepath.Join(directory, "ech.key")
	require.NoError(t, os.WriteFile(echKeyPath, []byte(echKeyPEM), 0o600))

	testCases := []struct {
		name    string
		options *option.InboundTLSOptions
		check   func(t *testing.T, options *option.InboundTLSOptions)
	}{
		{
			name: "certificate",
			options: &option.InboundTLSOptions{
				CertificatePath: certificatePath,
			},
			check: func(t *testing.T, options *option.InboundTLSOptions) {
				require.Equal(t,
					trimStringArray(strings.Split(string(certificatePEM), "\n")),
					[]string(options.Certificate))
			},
		},
		{
			name: "key",
			options: &option.InboundTLSOptions{
				KeyPath: keyPath,
			},
			check: func(t *testing.T, options *option.InboundTLSOptions) {
				require.Equal(t,
					trimStringArray(strings.Split(string(keyPEM), "\n")),
					[]string(options.Key))
			},
		},
		{
			name: "ech_key",
			options: &option.InboundTLSOptions{
				ECH: &option.InboundECHOptions{
					Enabled: true,
					KeyPath: echKeyPath,
				},
			},
			check: func(t *testing.T, options *option.InboundTLSOptions) {
				require.NotNil(t, options.ECH)
				require.Equal(t,
					trimStringArray(strings.Split(echKeyPEM, "\n")),
					[]string(options.ECH.Key))
				require.NotEmpty(t, options.ECH.Key)
			},
		},
		{
			name: "certificate_key_and_ech_key",
			options: &option.InboundTLSOptions{
				CertificatePath: certificatePath,
				KeyPath:         keyPath,
				ECH: &option.InboundECHOptions{
					Enabled: true,
					KeyPath: echKeyPath,
				},
			},
			check: func(t *testing.T, options *option.InboundTLSOptions) {
				require.NotEmpty(t, options.Certificate)
				require.NotEmpty(t, options.Key)
				require.NotNil(t, options.ECH)
				require.NotEmpty(t, options.ECH.Key)
			},
		},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			merged := mergeTLSInboundOptions(testCase.options)
			require.Same(t, testCase.options, merged)
			testCase.check(t, merged)
			require.Empty(t, merged.CertificatePath)
			require.Empty(t, merged.KeyPath)
			if merged.ECH != nil {
				require.Empty(t, merged.ECH.KeyPath)
			}
		})
	}
}

func TestMergeTLSInboundOptionsKeepsPathsWhenReadFails(t *testing.T) {
	directory := t.TempDir()
	missingCertificatePath := filepath.Join(directory, "missing-server.pem")
	missingKeyPath := filepath.Join(directory, "missing-server.key")
	missingECHKeyPath := filepath.Join(directory, "missing-ech.key")

	testCases := []struct {
		name    string
		options *option.InboundTLSOptions
	}{
		{
			name: "certificate",
			options: &option.InboundTLSOptions{
				CertificatePath: missingCertificatePath,
			},
		},
		{
			name: "key",
			options: &option.InboundTLSOptions{
				KeyPath: missingKeyPath,
			},
		},
		{
			name: "ech_key",
			options: &option.InboundTLSOptions{
				ECH: &option.InboundECHOptions{
					Enabled: true,
					KeyPath: missingECHKeyPath,
				},
			},
		},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			merged := mergeTLSInboundOptions(testCase.options)
			require.Empty(t, merged.Certificate)
			require.Empty(t, merged.Key)
			if testCase.name == "certificate" {
				require.Equal(t, missingCertificatePath, merged.CertificatePath)
			} else {
				require.Empty(t, merged.CertificatePath)
			}
			if testCase.name == "key" {
				require.Equal(t, missingKeyPath, merged.KeyPath)
			} else {
				require.Empty(t, merged.KeyPath)
			}
			if testCase.name == "ech_key" {
				require.NotNil(t, merged.ECH)
				require.Equal(t, missingECHKeyPath, merged.ECH.KeyPath)
				require.Empty(t, merged.ECH.Key)
			} else {
				require.Nil(t, merged.ECH)
			}
		})
	}

	t.Run("all_paths", func(t *testing.T) {
		merged := mergeTLSInboundOptions(&option.InboundTLSOptions{
			CertificatePath: missingCertificatePath,
			KeyPath:         missingKeyPath,
			ECH: &option.InboundECHOptions{
				Enabled: true,
				KeyPath: missingECHKeyPath,
			},
		})
		require.Equal(t, missingCertificatePath, merged.CertificatePath)
		require.Equal(t, missingKeyPath, merged.KeyPath)
		require.NotNil(t, merged.ECH)
		require.Equal(t, missingECHKeyPath, merged.ECH.KeyPath)
		require.Empty(t, merged.Certificate)
		require.Empty(t, merged.Key)
		require.Empty(t, merged.ECH.Key)
	})
}

func mergeTLSInboundOptionsRoundTrip(t *testing.T, tlsOptions option.InboundTLSOptions) (context.Context, option.InboundTLSOptions) {
	t.Helper()
	options := option.Options{
		Inbounds: []option.Inbound{
			{
				Type: "vless",
				Tag:  "tls-merge",
				Options: &option.VLESSInboundOptions{
					InboundTLSOptionsContainer: option.InboundTLSOptionsContainer{
						TLS: &tlsOptions,
					},
				},
			},
		},
	}
	require.NoError(t, mergePathResources(&options))
	buffer := new(bytes.Buffer)
	require.NoError(t, json.NewEncoder(buffer).Encode(options))
	ctx := include.Context(context.Background())
	mergedOptions, err := json.UnmarshalExtendedContext[option.Options](ctx, buffer.Bytes())
	require.NoError(t, err)
	require.Len(t, mergedOptions.Inbounds, 1)
	mergedInbound, isVLESS := mergedOptions.Inbounds[0].Options.(*option.VLESSInboundOptions)
	require.True(t, isVLESS)
	require.NotNil(t, mergedInbound.TLS)
	return ctx, *mergedInbound.TLS
}

func TestMergePathResourcesProducesSTDServerLoadableTLS(t *testing.T) {
	directory := t.TempDir()
	certificatePath := filepath.Join(directory, "server.pem")
	keyPath := filepath.Join(directory, "server.key")
	writeMergeTestKeyPair(t, certificatePath, keyPath, "merge-clear.test")
	_, echKeyPEM, err := tls.ECHKeygenDefault("merge-clear.test")
	require.NoError(t, err)
	echKeyPath := filepath.Join(directory, "ech.key")
	require.NoError(t, os.WriteFile(echKeyPath, []byte(echKeyPEM), 0o600))

	testCases := []struct {
		name       string
		tlsOptions *option.InboundTLSOptions
		check      func(t *testing.T, serverConfig *tls.STDServerConfig)
	}{
		{
			name: "certificate_and_key",
			tlsOptions: &option.InboundTLSOptions{
				Enabled:         true,
				CertificatePath: certificatePath,
				KeyPath:         keyPath,
			},
			check: func(t *testing.T, serverConfig *tls.STDServerConfig) {
				stdConfig, err := serverConfig.STDConfig()
				require.NoError(t, err)
				require.Len(t, stdConfig.Certificates, 1)
				require.Empty(t, stdConfig.EncryptedClientHelloKeys)
			},
		},
		{
			name: "ech_key",
			tlsOptions: &option.InboundTLSOptions{
				Enabled:  true,
				Insecure: true,
				ECH: &option.InboundECHOptions{
					Enabled: true,
					KeyPath: echKeyPath,
				},
			},
			check: func(t *testing.T, serverConfig *tls.STDServerConfig) {
				stdConfig, err := serverConfig.STDConfig()
				require.NoError(t, err)
				require.Len(t, stdConfig.Certificates, 0)
				require.NotEmpty(t, stdConfig.EncryptedClientHelloKeys)
			},
		},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			ctx, mergedTLSOptions := mergeTLSInboundOptionsRoundTrip(t, *testCase.tlsOptions)
			require.True(t, mergedTLSOptions.Enabled)

			serverConfig, err := tls.NewSTDServer(
				ctx,
				log.NewNOPFactory().NewLogger("merge-clear"),
				mergedTLSOptions,
			)
			require.NoError(t, err)
			require.Empty(t, mergedTLSOptions.CertificatePath)
			require.Empty(t, mergedTLSOptions.KeyPath)
			if mergedTLSOptions.ECH != nil {
				require.Empty(t, mergedTLSOptions.ECH.KeyPath)
			}
			require.NotNil(t, serverConfig)
			typed, isTyped := serverConfig.(*tls.STDServerConfig)
			require.True(t, isTyped)
			t.Cleanup(func() {
				require.NoError(t, typed.Close())
			})
			testCase.check(t, typed)
		})
	}
}

func TestMergeTLSInboundOptionsPreservesPathsOnBlankContent(t *testing.T) {
	for _, content := range []struct {
		name string
		data string
	}{
		{name: "empty", data: ""},
		{name: "whitespace", data: " \t\r\n \n"},
	} {
		t.Run(content.name, func(t *testing.T) {
			directory := t.TempDir()
			certificatePath := filepath.Join(directory, "certificate.pem")
			keyPath := filepath.Join(directory, "key.pem")
			echKeyPath := filepath.Join(directory, "ech.key")
			for _, path := range []string{certificatePath, keyPath, echKeyPath} {
				require.NoError(t, os.WriteFile(path, []byte(content.data), 0o600))
			}
			testCases := []struct {
				name    string
				options *option.InboundTLSOptions
				check   func(t *testing.T, options *option.InboundTLSOptions)
			}{
				{
					name: "certificate",
					options: &option.InboundTLSOptions{
						CertificatePath: certificatePath,
					},
					check: func(t *testing.T, options *option.InboundTLSOptions) {
						require.Equal(t, certificatePath, options.CertificatePath)
						require.Empty(t, options.Certificate)
						require.Empty(t, options.Key)
						require.Empty(t, options.KeyPath)
						require.Nil(t, options.ECH)
					},
				},
				{
					name: "key",
					options: &option.InboundTLSOptions{
						KeyPath: keyPath,
					},
					check: func(t *testing.T, options *option.InboundTLSOptions) {
						require.Equal(t, keyPath, options.KeyPath)
						require.Empty(t, options.Key)
						require.Empty(t, options.Certificate)
						require.Empty(t, options.CertificatePath)
						require.Nil(t, options.ECH)
					},
				},
				{
					name: "ech_key",
					options: &option.InboundTLSOptions{
						ECH: &option.InboundECHOptions{
							Enabled: true,
							KeyPath: echKeyPath,
						},
					},
					check: func(t *testing.T, options *option.InboundTLSOptions) {
						require.NotNil(t, options.ECH)
						require.Equal(t, echKeyPath, options.ECH.KeyPath)
						require.Empty(t, options.ECH.Key)
						require.Empty(t, options.Certificate)
						require.Empty(t, options.CertificatePath)
						require.Empty(t, options.Key)
						require.Empty(t, options.KeyPath)
					},
				},
				{
					name: "certificate_key_and_ech_key",
					options: &option.InboundTLSOptions{
						CertificatePath: certificatePath,
						KeyPath:         keyPath,
						ECH: &option.InboundECHOptions{
							Enabled: true,
							KeyPath: echKeyPath,
						},
					},
					check: func(t *testing.T, options *option.InboundTLSOptions) {
						require.Equal(t, certificatePath, options.CertificatePath)
						require.Equal(t, keyPath, options.KeyPath)
						require.NotNil(t, options.ECH)
						require.Equal(t, echKeyPath, options.ECH.KeyPath)
						require.Empty(t, options.Certificate)
						require.Empty(t, options.Key)
						require.Empty(t, options.ECH.Key)
					},
				},
			}
			for _, testCase := range testCases {
				t.Run(testCase.name, func(t *testing.T) {
					merged := mergeTLSInboundOptions(testCase.options)
					require.Same(t, testCase.options, merged)
					testCase.check(t, merged)
				})
			}
		})
	}
}

func TestMergeTLSInboundOptionsPreservesExistingInlineOnBlankContent(t *testing.T) {
	directory := t.TempDir()
	certificatePath := filepath.Join(directory, "certificate.pem")
	keyPath := filepath.Join(directory, "key.pem")
	echKeyPath := filepath.Join(directory, "ech.key")
	for _, path := range []string{certificatePath, keyPath, echKeyPath} {
		require.NoError(t, os.WriteFile(path, []byte(" \n\t\n"), 0o600))
	}
	options := &option.InboundTLSOptions{
		Certificate:     []string{"existing-certificate"},
		CertificatePath: certificatePath,
		Key:             []string{"existing-key"},
		KeyPath:         keyPath,
		ECH: &option.InboundECHOptions{
			Enabled: true,
			Key:     []string{"existing-ech-key"},
			KeyPath: echKeyPath,
		},
	}
	merged := mergeTLSInboundOptions(options)
	require.Same(t, options, merged)
	require.Equal(t, []string{"existing-certificate"}, []string(merged.Certificate))
	require.Equal(t, certificatePath, merged.CertificatePath)
	require.Equal(t, []string{"existing-key"}, []string(merged.Key))
	require.Equal(t, keyPath, merged.KeyPath)
	require.NotNil(t, merged.ECH)
	require.Equal(t, []string{"existing-ech-key"}, []string(merged.ECH.Key))
	require.Equal(t, echKeyPath, merged.ECH.KeyPath)
}

func TestMergedBlankCertificateAndKeyDoNotEnableGeneratedCertificate(t *testing.T) {
	for _, content := range []struct {
		name string
		data string
	}{
		{name: "empty", data: ""},
		{name: "whitespace", data: " \t\r\n \n"},
	} {
		t.Run(content.name, func(t *testing.T) {
			directory := t.TempDir()
			certificatePath := filepath.Join(directory, "certificate.pem")
			keyPath := filepath.Join(directory, "key.pem")
			require.NoError(t, os.WriteFile(certificatePath, []byte(content.data), 0o600))
			require.NoError(t, os.WriteFile(keyPath, []byte(content.data), 0o600))
			for _, insecure := range []struct {
				name  string
				value bool
			}{
				{name: "secure", value: false},
				{name: "insecure", value: true},
			} {
				t.Run(insecure.name, func(t *testing.T) {
					unmerged := option.InboundTLSOptions{
						Enabled:         true,
						Insecure:        insecure.value,
						CertificatePath: certificatePath,
						KeyPath:         keyPath,
					}
					_, unmergedErr := tls.NewSTDServer(
						context.Background(),
						log.NewNOPFactory().NewLogger("merge-clear"),
						unmerged,
					)
					require.Error(t, unmergedErr)

					ctx, merged := mergeTLSInboundOptionsRoundTrip(t, unmerged)
					serverConfig, mergedErr := tls.NewSTDServer(
						ctx,
						log.NewNOPFactory().NewLogger("merge-clear"),
						merged,
					)
					if serverConfig != nil {
						t.Cleanup(func() {
							_ = serverConfig.Close()
						})
					}
					require.Nil(t, serverConfig)
					require.EqualError(t, mergedErr, unmergedErr.Error())
					require.Equal(t, certificatePath, merged.CertificatePath)
					require.Equal(t, keyPath, merged.KeyPath)
					require.Empty(t, merged.Certificate)
					require.Empty(t, merged.Key)
				})
			}
		})
	}
}

func TestMergedBlankECHKeyStillFailsClosed(t *testing.T) {
	for _, content := range []struct {
		name string
		data string
	}{
		{name: "empty", data: ""},
		{name: "whitespace", data: " \t\r\n \n"},
	} {
		t.Run(content.name, func(t *testing.T) {
			directory := t.TempDir()
			certificatePath := filepath.Join(directory, "server.pem")
			keyPath := filepath.Join(directory, "server.key")
			writeMergeTestKeyPair(t, certificatePath, keyPath, "merge-clear.test")
			echKeyPath := filepath.Join(directory, "ech.key")
			require.NoError(t, os.WriteFile(echKeyPath, []byte(content.data), 0o600))
			unmerged := option.InboundTLSOptions{
				Enabled:         true,
				CertificatePath: certificatePath,
				KeyPath:         keyPath,
				ECH: &option.InboundECHOptions{
					Enabled: true,
					KeyPath: echKeyPath,
				},
			}
			_, unmergedErr := tls.NewSTDServer(
				context.Background(),
				log.NewNOPFactory().NewLogger("merge-clear"),
				unmerged,
			)
			require.Error(t, unmergedErr)

			ctx, merged := mergeTLSInboundOptionsRoundTrip(t, unmerged)
			require.NotNil(t, merged.ECH)
			require.Equal(t, echKeyPath, merged.ECH.KeyPath)
			require.Empty(t, merged.ECH.Key)
			require.Empty(t, merged.CertificatePath)
			require.Empty(t, merged.KeyPath)
			require.NotEmpty(t, merged.Certificate)
			require.NotEmpty(t, merged.Key)
			serverConfig, mergedErr := tls.NewSTDServer(
				ctx,
				log.NewNOPFactory().NewLogger("merge-clear"),
				merged,
			)
			if serverConfig != nil {
				t.Cleanup(func() {
					_ = serverConfig.Close()
				})
			}
			require.Nil(t, serverConfig)
			require.EqualError(t, mergedErr, unmergedErr.Error())
		})
	}
}

func TestMergedPartiallyBlankTLSFilesStillFailClosed(t *testing.T) {
	directory := t.TempDir()
	validCertificatePath := filepath.Join(directory, "server.pem")
	validKeyPath := filepath.Join(directory, "server.key")
	writeMergeTestKeyPair(t, validCertificatePath, validKeyPath, "merge-clear.test")
	blankCertificatePath := filepath.Join(directory, "blank-certificate.pem")
	blankKeyPath := filepath.Join(directory, "blank-key.pem")
	require.NoError(t, os.WriteFile(blankCertificatePath, nil, 0o600))
	require.NoError(t, os.WriteFile(blankKeyPath, nil, 0o600))
	testCases := []struct {
		name                string
		certificatePath     string
		keyPath             string
		wantCertificatePath string
		wantKeyPath         string
	}{
		{
			name:                "empty_certificate",
			certificatePath:     blankCertificatePath,
			keyPath:             validKeyPath,
			wantCertificatePath: blankCertificatePath,
			wantKeyPath:         "",
		},
		{
			name:                "empty_key",
			certificatePath:     validCertificatePath,
			keyPath:             blankKeyPath,
			wantCertificatePath: "",
			wantKeyPath:         blankKeyPath,
		},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			unmerged := option.InboundTLSOptions{
				Enabled:         true,
				Insecure:        true,
				CertificatePath: testCase.certificatePath,
				KeyPath:         testCase.keyPath,
			}
			_, unmergedErr := tls.NewSTDServer(
				context.Background(),
				log.NewNOPFactory().NewLogger("merge-clear"),
				unmerged,
			)
			require.Error(t, unmergedErr)

			ctx, merged := mergeTLSInboundOptionsRoundTrip(t, unmerged)
			serverConfig, mergedErr := tls.NewSTDServer(
				ctx,
				log.NewNOPFactory().NewLogger("merge-clear"),
				merged,
			)
			if serverConfig != nil {
				t.Cleanup(func() {
					_ = serverConfig.Close()
				})
			}
			require.Nil(t, serverConfig)
			require.EqualError(t, mergedErr, unmergedErr.Error())
			require.Equal(t, testCase.wantCertificatePath, merged.CertificatePath)
			require.Equal(t, testCase.wantKeyPath, merged.KeyPath)
			if testCase.wantCertificatePath == "" {
				require.NotEmpty(t, merged.Certificate)
			} else {
				require.Empty(t, merged.Certificate)
			}
			if testCase.wantKeyPath == "" {
				require.NotEmpty(t, merged.Key)
			} else {
				require.Empty(t, merged.Key)
			}
		})
	}
}
