package tls

import (
	"context"
	"crypto/tls"
	"os"
	"path/filepath"
	"testing"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"

	"github.com/stretchr/testify/require"
)

func TestSTDServerRejectsConflictingInlineAndPathOptions(t *testing.T) {
	testCases := []struct {
		name        string
		options     option.InboundTLSOptions
		wantMessage string
	}{
		{
			name: "certificate",
			options: option.InboundTLSOptions{
				Certificate:     []string{"inline-certificate"},
				CertificatePath: "unused-certificate.pem",
			},
			wantMessage: "certificate is conflict with certificate_path",
		},
		{
			name: "key",
			options: option.InboundTLSOptions{
				Key:     []string{"inline-key"},
				KeyPath: "unused-key.pem",
			},
			wantMessage: "key is conflict with key_path",
		},
		{
			name: "client_certificate",
			options: option.InboundTLSOptions{
				ClientCertificate:     []string{"inline-client-certificate"},
				ClientCertificatePath: []string{"unused-client-certificate.pem"},
			},
			wantMessage: "client_certificate is conflict with client_certificate_path",
		},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			options := testCase.options
			options.Enabled = true
			serverConfig, err := NewSTDServer(
				context.Background(),
				log.NewNOPFactory().NewLogger("tls-conflict"),
				options,
			)
			require.Nil(t, serverConfig)
			require.EqualError(t, err, testCase.wantMessage)
		})
	}
}

func TestSTDServerAcceptsUnambiguousCertificateOptions(t *testing.T) {
	directory := t.TempDir()
	certificatePath := filepath.Join(directory, "server.pem")
	keyPath := filepath.Join(directory, "server.key")
	writeServerKeyPair(t, certificatePath, keyPath, "tls-conflict.test")
	certificatePEM, err := os.ReadFile(certificatePath)
	require.NoError(t, err)
	keyPEM, err := os.ReadFile(keyPath)
	require.NoError(t, err)

	testCases := []struct {
		name    string
		options option.InboundTLSOptions
	}{
		{
			name: "inline_only",
			options: option.InboundTLSOptions{
				Certificate: []string{string(certificatePEM)},
				Key:         []string{string(keyPEM)},
			},
		},
		{
			name: "path_with_nil_inline",
			options: option.InboundTLSOptions{
				CertificatePath: certificatePath,
				KeyPath:         keyPath,
			},
		},
		{
			name: "path_with_empty_inline",
			options: option.InboundTLSOptions{
				Certificate:     []string{},
				CertificatePath: certificatePath,
				Key:             []string{},
				KeyPath:         keyPath,
			},
		},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			options := testCase.options
			options.Enabled = true
			serverConfig, err := NewSTDServer(
				context.Background(),
				log.NewNOPFactory().NewLogger("tls-positive"),
				options,
			)
			require.NoError(t, err)
			require.NotNil(t, serverConfig)
			typed, isTyped := serverConfig.(*STDServerConfig)
			require.True(t, isTyped)
			stdConfig, err := typed.STDConfig()
			require.NoError(t, err)
			require.Len(t, stdConfig.Certificates, 1)
			require.NoError(t, typed.Close())
		})
	}
}

func TestSTDServerAcceptsUnambiguousClientCertificateOptions(t *testing.T) {
	directory := t.TempDir()
	certificatePath := filepath.Join(directory, "server.pem")
	keyPath := filepath.Join(directory, "server.key")
	clientCertificatePath := filepath.Join(directory, "client.pem")
	writeServerKeyPair(t, certificatePath, keyPath, "tls-conflict.test")
	writeServerKeyPair(t, clientCertificatePath, filepath.Join(directory, "client.key"), "tls-client.test")
	clientCertificatePEM, err := os.ReadFile(clientCertificatePath)
	require.NoError(t, err)

	testCases := []struct {
		name    string
		options option.InboundTLSOptions
	}{
		{
			name: "inline_only",
			options: option.InboundTLSOptions{
				ClientCertificate:     []string{string(clientCertificatePEM)},
				ClientCertificatePath: []string{},
			},
		},
		{
			name: "path_with_nil_inline",
			options: option.InboundTLSOptions{
				ClientCertificatePath: []string{clientCertificatePath},
			},
		},
		{
			name: "path_with_empty_inline",
			options: option.InboundTLSOptions{
				ClientCertificate:     []string{},
				ClientCertificatePath: []string{clientCertificatePath},
			},
		},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			options := testCase.options
			options.Enabled = true
			options.CertificatePath = certificatePath
			options.KeyPath = keyPath
			options.ClientAuthentication = option.ClientAuthType(tls.RequireAndVerifyClientCert)
			serverConfig, err := NewSTDServer(
				context.Background(),
				log.NewNOPFactory().NewLogger("tls-client-ca-positive"),
				options,
			)
			require.NoError(t, err)
			require.NotNil(t, serverConfig)
			typed, isTyped := serverConfig.(*STDServerConfig)
			require.True(t, isTyped)
			stdConfig, err := typed.STDConfig()
			require.NoError(t, err)
			require.Len(t, stdConfig.Certificates, 1)
			require.NotNil(t, stdConfig.ClientCAs)
			require.NoError(t, typed.Close())
		})
	}
}

func TestParseECHServerConfigRejectsConflictingInlineAndPathOptions(t *testing.T) {
	_, echKeyPEM, err := ECHKeygenDefault("tls-conflict.example")
	require.NoError(t, err)
	keyPath := filepath.Join(t.TempDir(), "ech.key")
	require.NoError(t, os.WriteFile(keyPath, []byte(echKeyPEM), 0o600))

	options := option.InboundTLSOptions{
		ECH: &option.InboundECHOptions{
			Enabled: true,
			Key:     []string{echKeyPEM},
			KeyPath: keyPath,
		},
	}
	tlsConfig := &tls.Config{}
	var resolvedKeyPath string
	err = parseECHServerConfig(context.Background(), options, tlsConfig, &resolvedKeyPath)
	require.EqualError(t, err, "ech.key is conflict with ech.key_path")
	require.Empty(t, resolvedKeyPath)
	require.Empty(t, tlsConfig.EncryptedClientHelloKeys)
}

func TestParseECHServerConfigAcceptsUnambiguousKeyOptions(t *testing.T) {
	_, echKeyPEM, err := ECHKeygenDefault("tls-conflict.example")
	require.NoError(t, err)
	keyPath := filepath.Join(t.TempDir(), "ech.key")
	require.NoError(t, os.WriteFile(keyPath, []byte(echKeyPEM), 0o600))

	testCases := []struct {
		name        string
		echOptions  *option.InboundECHOptions
		wantKeyPath string
	}{
		{
			name: "inline_only",
			echOptions: &option.InboundECHOptions{
				Enabled: true,
				Key:     []string{echKeyPEM},
			},
		},
		{
			name: "path_with_nil_inline",
			echOptions: &option.InboundECHOptions{
				Enabled: true,
				KeyPath: keyPath,
			},
			wantKeyPath: keyPath,
		},
		{
			name: "path_with_empty_inline",
			echOptions: &option.InboundECHOptions{
				Enabled: true,
				Key:     []string{},
				KeyPath: keyPath,
			},
			wantKeyPath: keyPath,
		},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			tlsConfig := &tls.Config{}
			var resolvedKeyPath string
			err := parseECHServerConfig(
				context.Background(),
				option.InboundTLSOptions{ECH: testCase.echOptions},
				tlsConfig,
				&resolvedKeyPath,
			)
			require.NoError(t, err)
			require.NotEmpty(t, tlsConfig.EncryptedClientHelloKeys)
			require.Equal(t, testCase.wantKeyPath, resolvedKeyPath)
		})
	}
}
