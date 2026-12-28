package naive

import (
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// A continuation read must preserve the fork's established Reader semantics:
// one successful Read returning an available payload byte is delivered
// immediately. Filling the caller's whole buffer here would turn an available
// byte into a timeout whenever the peer pauses mid-frame.
func TestReadWithPaddingContinuationReturnsAvailableByteImmediately(t *testing.T) {
	reader, writer := net.Pipe()
	defer reader.Close()
	defer writer.Close()
	received := make(chan struct{})
	defer close(received)
	go func() {
		if _, err := writer.Write([]byte{0, 4, 0, 'A'}); err != nil {
			return
		}
		if _, err := writer.Write([]byte{'B'}); err != nil {
			return
		}
		<-received
		_, _ = writer.Write([]byte{'C', 'D'})
	}()
	p := &paddingConn{enabled: true}
	require.NoError(t, reader.SetReadDeadline(time.Now().Add(time.Second)))
	first := make([]byte, 1)
	n, err := p.readWithPadding(reader, first)
	require.NoError(t, err)
	require.Equal(t, 1, n)
	require.Equal(t, "A", string(first[:n]))
	require.NoError(t, reader.SetReadDeadline(time.Now().Add(150*time.Millisecond)))
	next := make([]byte, 3)
	n, err = p.readWithPadding(reader, next)
	require.NoError(t, err)
	require.Equal(t, 1, n)
	require.Equal(t, "B", string(next[:n]))
	require.Equal(t, 2, p.readRemaining)
}
