//go:build go1.25 && badlinkname

package badtls_test

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"io"
	"math/big"
	"net"
	"os"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/badtls"
	N "github.com/sagernet/sing/common/network"
	"github.com/stretchr/testify/require"
)

func badTLSReadWaitCertificate(t *testing.T) tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	template := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "badtls-read-wait-test"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
	}
	encoded, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	require.NoError(t, err)
	return tls.Certificate{Certificate: [][]byte{encoded}, PrivateKey: key}
}

type badTLSReadWaitResult struct {
	data []byte
	err  error
}

func badTLSReadWaitHistogram(data []byte) [256]int {
	var histogram [256]int
	for _, value := range data {
		histogram[value]++
	}
	return histogram
}

// TestReadWaitConnConcurrentWaitReadBuffer drives the real crypto/tls record layer through
// badtls's reflection/linkname wrappers. Several readers wait on the same wrapper while a real
// local TLS peer streams records and closes. WaitReadBuffer must serialize its rawConn.Input
// access, deliver every application byte exactly once, and reach EOF without a data race.
func TestReadWaitConnConcurrentWaitReadBuffer(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer listener.Close()

	chunks := make([][]byte, 0, 8)
	var expected []byte
	for index := 0; index < 8; index++ {
		chunk := bytes.Repeat([]byte{byte('A' + index)}, 257+index)
		chunks = append(chunks, chunk)
		expected = append(expected, chunk...)
	}
	certificate := badTLSReadWaitCertificate(t)
	serverErr := make(chan error, 1)
	go func() {
		raw, acceptErr := listener.Accept()
		if acceptErr != nil {
			serverErr <- acceptErr
			return
		}
		defer raw.Close()
		_ = raw.SetDeadline(time.Now().Add(5 * time.Second))
		server := tls.Server(raw, &tls.Config{
			MinVersion:   tls.VersionTLS13,
			Certificates: []tls.Certificate{certificate},
		})
		if handshakeErr := server.Handshake(); handshakeErr != nil {
			serverErr <- handshakeErr
			return
		}
		for _, chunk := range chunks {
			if _, writeErr := server.Write(chunk); writeErr != nil {
				serverErr <- writeErr
				return
			}
		}
		serverErr <- server.Close()
	}()

	raw, err := net.DialTimeout("tcp", listener.Addr().String(), 2*time.Second)
	require.NoError(t, err)
	defer raw.Close()
	client := tls.Client(raw, &tls.Config{MinVersion: tls.VersionTLS13, InsecureSkipVerify: true})
	_ = client.SetDeadline(time.Now().Add(5 * time.Second))
	require.NoError(t, client.Handshake())

	conn, err := badtls.NewReadWaitConn(client)
	require.NoError(t, err)
	reader, isReader := conn.(*badtls.ReadWaitConn)
	require.True(t, isReader)
	require.False(t, reader.InitializeReadWaiter(N.ReadWaitOptions{}))

	const readers = 4
	start := make(chan struct{})
	results := make(chan badTLSReadWaitResult, readers)
	for index := 0; index < readers; index++ {
		go func() {
			<-start
			var received []byte
			for {
				buffer, readErr := reader.WaitReadBuffer()
				if buffer != nil {
					received = append(received, buffer.Bytes()...)
					buffer.Release()
				}
				if readErr != nil {
					if errors.Is(readErr, io.EOF) {
						readErr = nil
					}
					results <- badTLSReadWaitResult{data: received, err: readErr}
					return
				}
			}
		}()
	}
	close(start)

	var actual []byte
	for index := 0; index < readers; index++ {
		select {
		case result := <-results:
			require.NoError(t, result.err)
			actual = append(actual, result.data...)
		case <-time.After(5 * time.Second):
			t.Fatal("concurrent WaitReadBuffer readers did not reach EOF")
		}
	}
	select {
	case err = <-serverErr:
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("TLS peer did not finish")
	}
	require.Len(t, actual, len(expected))
	require.Equal(t, badTLSReadWaitHistogram(expected), badTLSReadWaitHistogram(actual),
		"concurrent readers must deliver every byte exactly once")
}

type badTLSUnsupportedConn struct {
	net.Conn
}

func (c *badTLSUnsupportedConn) NetConn() net.Conn {
	return c.Conn
}

func (c *badTLSUnsupportedConn) HandshakeContext(context.Context) error {
	return nil
}

func (c *badTLSUnsupportedConn) ConnectionState() tls.ConnectionState {
	return tls.ConnectionState{}
}

func TestNewReadWaitConnRejectsUnsupportedConn(t *testing.T) {
	conn, err := badtls.NewReadWaitConn(&badTLSUnsupportedConn{})
	require.Nil(t, conn)
	require.ErrorIs(t, err, os.ErrInvalid)
}
