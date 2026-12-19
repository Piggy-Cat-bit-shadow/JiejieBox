//go:build with_utls

package tls

// TLS 1.2 keeps the handshake state for renegotiation. The lx wrapper's
// steady-state Read/Write fast path may skip the wrapper after a completed
// handshake (UConn.Read/Write still performs its own handshake handling), but
// an explicit HandshakeContext must keep synchronizing on UConn's handshake
// mutex and return its cached handshakeErr. These tests drive a real TLS 1.2
// handshake plus a HelloRequest record and a deliberately stalled renegotiation
// handshake, rather than asserting only the retained HandshakeState shape.

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"encoding/binary"
	"encoding/hex"
	"io"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	utls "github.com/metacubex/utls"
	"github.com/stretchr/testify/require"
)

// lxTLS12InterceptConn lets the test inject a server-to-client TLS record and
// hold the client's renegotiation flight so the second handshake stays in
// progress deterministically. It also counts complete records read from the
// real TLS 1.2 server, which is the server write sequence number needed to
// encrypt the injected HelloRequest.
type lxTLS12InterceptConn struct {
	net.Conn

	mu                     sync.Mutex
	injected               []byte
	holdWrites             bool
	writeObserved          chan struct{}
	recordPending          []byte
	serverRecords          int
	serverCCS              bool
	serverEncryptedRecords int
	heldBytes              int
}

func newLX01TLS12InterceptConn(conn net.Conn) *lxTLS12InterceptConn {
	return &lxTLS12InterceptConn{
		Conn:          conn,
		writeObserved: make(chan struct{}, 1),
	}
}

func (c *lxTLS12InterceptConn) Read(buffer []byte) (int, error) {
	c.mu.Lock()
	if len(c.injected) > 0 {
		n := copy(buffer, c.injected)
		c.injected = c.injected[n:]
		c.mu.Unlock()
		return n, nil
	}
	c.mu.Unlock()
	n, err := c.Conn.Read(buffer)
	if n > 0 {
		c.mu.Lock()
		c.recordPending = append(c.recordPending, buffer[:n]...)
		for len(c.recordPending) >= 5 {
			recordLen := int(binary.BigEndian.Uint16(c.recordPending[3:5]))
			if len(c.recordPending) < 5+recordLen {
				break
			}
			if c.serverCCS {
				c.serverEncryptedRecords++
			}
			if c.recordPending[0] == 20 { // TLS 1.2 ChangeCipherSpec resets the record sequence.
				c.serverCCS = true
			}
			c.serverRecords++
			c.recordPending = c.recordPending[5+recordLen:]
		}
		c.mu.Unlock()
	}
	return n, err
}

func (c *lxTLS12InterceptConn) Write(buffer []byte) (int, error) {
	c.mu.Lock()
	if c.holdWrites {
		c.heldBytes += len(buffer)
		c.mu.Unlock()
		select {
		case c.writeObserved <- struct{}{}:
		default:
		}
		return len(buffer), nil
	}
	c.mu.Unlock()
	return c.Conn.Write(buffer)
}

func (c *lxTLS12InterceptConn) inject(data []byte) {
	c.mu.Lock()
	c.injected = append(c.injected, data...)
	c.mu.Unlock()
}

func (c *lxTLS12InterceptConn) holdClientWrites() {
	c.mu.Lock()
	c.holdWrites = true
	c.mu.Unlock()
}

func (c *lxTLS12InterceptConn) serverRecordCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.serverRecords
}

func (c *lxTLS12InterceptConn) serverEncryptedRecordCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.serverEncryptedRecords
}

func (c *lxTLS12InterceptConn) heldWriteBytes() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.heldBytes
}

type lxTLS12ServerRecordCounter struct {
	mu      sync.Mutex
	pending []byte
	records int
}

func (c *lxTLS12ServerRecordCounter) observe(data []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.pending = append(c.pending, data...)
	for len(c.pending) >= 5 {
		recordLen := int(binary.BigEndian.Uint16(c.pending[3:5]))
		if len(c.pending) < 5+recordLen {
			break
		}
		c.records++
		c.pending = c.pending[5+recordLen:]
	}
}

func (c *lxTLS12ServerRecordCounter) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.records
}

type lxTLS12CountingConn struct {
	net.Conn
	counter *lxTLS12ServerRecordCounter
}

func (c *lxTLS12CountingConn) Write(data []byte) (int, error) {
	n, err := c.Conn.Write(data)
	if n > 0 {
		c.counter.observe(data[:n])
	}
	return n, err
}

func startLX01TLS12RecordServer(t *testing.T) (string, *bytes.Buffer, <-chan error, *lxTLS12ServerRecordCounter) {
	t.Helper()
	certificate, err := GenerateKeyPair(nil, nil, time.Now, "example.com")
	require.NoError(t, err)
	keyLog := new(bytes.Buffer)
	config := &tls.Config{
		Certificates:           []tls.Certificate{*certificate},
		MinVersion:             tls.VersionTLS12,
		MaxVersion:             tls.VersionTLS12,
		NextProtos:             []string{"http/1.1"},
		SessionTicketsDisabled: true,
		CipherSuites:           []uint16{tls.TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256},
		KeyLogWriter:           keyLog,
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	handshakeDone := make(chan error, 1)
	serverRecords := new(lxTLS12ServerRecordCounter)
	go func() {
		conn, acceptErr := listener.Accept()
		if acceptErr != nil {
			handshakeDone <- acceptErr
			return
		}
		go func() {
			defer conn.Close()
			tlsConn := tls.Server(&lxTLS12CountingConn{Conn: conn, counter: serverRecords}, config)
			handshakeErr := tlsConn.HandshakeContext(context.Background())
			handshakeDone <- handshakeErr
			if handshakeErr == nil {
				_, _ = io.Copy(io.Discard, tlsConn)
			}
		}()
	}()
	return listener.Addr().String(), keyLog, handshakeDone, serverRecords
}

func parseLX01TLS12KeyLog(t *testing.T, keyLog *bytes.Buffer) (clientRandom, masterSecret []byte) {
	t.Helper()
	for _, line := range strings.Split(strings.TrimSpace(keyLog.String()), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 3 || fields[0] != "CLIENT_RANDOM" {
			continue
		}
		var err error
		clientRandom, err = hex.DecodeString(fields[1])
		require.NoError(t, err)
		masterSecret, err = hex.DecodeString(fields[2])
		require.NoError(t, err)
		return clientRandom, masterSecret
	}
	t.Fatalf("no CLIENT_RANDOM line in key log %q", keyLog.String())
	return nil, nil
}

// lxTLS12PRF is the TLS 1.2 P_SHA256 PRF. Only the key expansion label is used.
func lxTLS12PRF(secret []byte, label string, seed []byte, length int) []byte {
	labelAndSeed := append([]byte(label), seed...)
	hmacSum := func(input []byte) []byte {
		mac := hmac.New(sha256.New, secret)
		_, _ = mac.Write(input)
		return mac.Sum(nil)
	}
	a := hmacSum(labelAndSeed)
	var output []byte
	for len(output) < length {
		block := hmac.New(sha256.New, secret)
		_, _ = block.Write(a)
		_, _ = block.Write(labelAndSeed)
		output = append(output, block.Sum(nil)...)
		a = hmacSum(a)
	}
	return output[:length]
}

// lxTLS12HelloRequestRecord builds the encrypted TLS 1.2 HelloRequest record a
// server with write sequence number seq would send for the negotiated
// TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256 connection.
func lxTLS12HelloRequestRecord(t *testing.T, masterSecret, clientRandom, serverRandom []byte, seq uint64) []byte {
	t.Helper()
	// TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256: keyLen=16, macLen=0, ivLen=4.
	// key_block = client_write_key | server_write_key | client_write_IV | server_write_IV.
	seed := append(append([]byte(nil), serverRandom...), clientRandom...)
	keyBlock := lxTLS12PRF(masterSecret, "key expansion", seed, 2*(16+4))
	serverKey := keyBlock[16:32]
	serverIV := keyBlock[36:40]
	aesBlock, err := aes.NewCipher(serverKey)
	require.NoError(t, err)
	gcm, err := cipher.NewGCM(aesBlock)
	require.NoError(t, err)

	plaintext := []byte{0, 0, 0, 0} // typeHelloRequest, zero length
	seqBytes := make([]byte, 8)
	binary.BigEndian.PutUint64(seqBytes, seq)
	nonce := append(append([]byte(nil), serverIV...), seqBytes...)
	// TLS 1.2 AEAD additional_data = seq_num + type + version + plaintext length.
	additionalData := append([]byte(nil), seqBytes...)
	additionalData = append(additionalData, 22, 3, 3, 0, byte(len(plaintext)))
	ciphertext := gcm.Seal(nil, nonce, plaintext, additionalData)
	recordLen := len(seqBytes) + len(ciphertext)
	record := []byte{22, 3, 3, byte(recordLen >> 8), byte(recordLen)}
	record = append(record, seqBytes...)
	record = append(record, ciphertext...)
	return record
}

// TestLX01TLS12ExplicitHandshakeKeepsUConnSynchronization completes a real TLS
// 1.2 handshake, injects an encrypted HelloRequest, and leaves the resulting
// renegotiation blocked waiting for the server. An explicit HandshakeContext
// must enter the synchronized UConn path (holding access while waiting on the
// renegotiation mutex), then report the cached handshake error once the
// renegotiation fails, rather than returning the TLS 1.3-only fast-path nil.
func TestLX01TLS12ExplicitHandshakeKeepsUConnSynchronization(t *testing.T) {
	address, keyLog, serverHandshakeDone, serverRecordCounter := startLX01TLS12RecordServer(t)
	raw, err := net.Dial("tcp", address)
	require.NoError(t, err)
	t.Cleanup(func() { _ = raw.Close() })
	require.NoError(t, raw.SetDeadline(time.Now().Add(15*time.Second)))
	intercept := newLX01TLS12InterceptConn(raw)
	clientConfig := newLX01ImplicitConfig(t, address)
	conn, err := clientConfig.Client(intercept)
	require.NoError(t, err)
	lx, ok := conn.(*lxUTLSConn)
	require.True(t, ok, "Config.Client must return *lxUTLSConn, got %T", conn)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	require.NoError(t, lx.HandshakeContext(ctx))
	cancel()
	select {
	case serverErr := <-serverHandshakeDone:
		require.NoError(t, serverErr)
	case <-time.After(5 * time.Second):
		t.Fatal("TLS 1.2 server did not finish the initial handshake")
	}
	require.EqualValues(t, utls.VersionTLS12, lx.ConnectionState().Version)
	require.Equal(t, uint16(tls.TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256), lx.ConnectionState().CipherSuite)
	require.True(t, lx.handshakeDone.Load(), "steady-state Read/Write fast path should be armed")
	require.False(t, lx.handshakeDoneTLS13.Load(), "a TLS 1.2 handshake must not arm the explicit TLS 1.3 fast path")
	uConn := lx01UConn(t, lx)
	require.NotNil(t, uConn.HandshakeState.Hello, "TLS 1.2 handshake state must be kept for renegotiation")

	// The baseline explicit second call still returns nil; it must go through
	// UConn (not the TLS 1.3-only shortcut).
	require.NoError(t, lx.HandshakeContext(context.Background()))

	clientRandom, masterSecret := parseLX01TLS12KeyLog(t, keyLog)
	require.Equal(t, uConn.HandshakeState.Hello.Random, clientRandom)
	serverRandom := uConn.HandshakeState.ServerHello.Random
	require.Equal(t, serverRecordCounter.count(), intercept.serverRecordCount())
	record := lxTLS12HelloRequestRecord(t, masterSecret, clientRandom, serverRandom, uint64(intercept.serverEncryptedRecordCount()))

	intercept.holdClientWrites()
	intercept.inject(record)
	readDone := make(chan error, 1)
	go func() {
		buffer := make([]byte, 1)
		_, readErr := lx.Read(buffer)
		readDone <- readErr
	}()
	select {
	case <-intercept.writeObserved:
		require.Greater(t, intercept.heldWriteBytes(), 0)
	case readErr := <-readDone:
		t.Fatalf("client Read ended before starting the renegotiation handshake: %v", readErr)
	case <-time.After(5 * time.Second):
		t.Fatal("client did not start the renegotiation handshake (HelloRequest not accepted?)")
	}

	explicitDone := make(chan error, 1)
	go func() {
		explicitDone <- lx.HandshakeContext(context.Background())
	}()
	// Under the fix the explicit call takes lx.access and then blocks on
	// UConn.handshakeMutex, which the in-progress renegotiation holds. TryLock
	// observes that the goroutine entered HandshakeContext; the old TLS
	// version-agnostic fast path instead returned nil immediately.
	enteredSynchronizedPath := false
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case explicitErr := <-explicitDone:
			t.Fatalf("explicit HandshakeContext returned while TLS 1.2 renegotiation was in progress: %v", explicitErr)
		default:
		}
		if !lx.access.TryLock() {
			enteredSynchronizedPath = true
			break
		}
		lx.access.Unlock()
		time.Sleep(time.Millisecond)
	}
	require.True(t, enteredSynchronizedPath, "explicit HandshakeContext did not enter the synchronized UConn path")
	select {
	case explicitErr := <-explicitDone:
		t.Fatalf("explicit HandshakeContext returned while the renegotiation was still blocked: %v", explicitErr)
	case <-time.After(50 * time.Millisecond):
	}

	// Close the real server connection: the in-progress renegotiation fails,
	// UConn caches that handshake error, and both the blocked Read and the
	// explicit second HandshakeContext must report it.
	require.NoError(t, raw.Close())
	var readErr error
	select {
	case readErr = <-readDone:
		require.Error(t, readErr)
	case <-time.After(5 * time.Second):
		t.Fatal("blocked client Read did not fail after closing the connection")
	}
	var explicitErr error
	select {
	case explicitErr = <-explicitDone:
		require.Error(t, explicitErr, "explicit HandshakeContext returned nil after the renegotiation failed")
		require.EqualError(t, explicitErr, readErr.Error(),
			"explicit HandshakeContext must return UConn's cached handshakeErr")
	case <-time.After(5 * time.Second):
		t.Fatal("explicit HandshakeContext did not return after the renegotiation failed")
	}
	retryErr := lx.HandshakeContext(context.Background())
	require.Error(t, retryErr, "a retry after a failed TLS 1.2 renegotiation must not return nil")
	require.EqualError(t, retryErr, explicitErr.Error())
	require.True(t, lx.handshakeDone.Load())
	require.False(t, lx.handshakeDoneTLS13.Load())
}
