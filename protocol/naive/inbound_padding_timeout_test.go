package naive

import (
	"errors"
	"io"
	"testing"

	"github.com/stretchr/testify/require"
)

var errPaddingTimeoutTest = errors.New("scripted padding read timeout")

// paddingTimeoutBoundaryReader returns short reads that end in a timeout at
// exact offsets in the wire stream. The next Read resumes at that offset.
type paddingTimeoutBoundaryReader struct {
	data       []byte
	boundaries []int
	offset     int
}

func (r *paddingTimeoutBoundaryReader) Read(buffer []byte) (int, error) {
	if r.offset >= len(r.data) {
		return 0, io.EOF
	}
	next := len(r.data)
	for _, boundary := range r.boundaries {
		if boundary > r.offset {
			next = boundary
			break
		}
	}
	count := min(len(buffer), next-r.offset)
	n := copy(buffer[:count], r.data[r.offset:r.offset+count])
	r.offset += n
	if n > 0 && r.offset == next && next < len(r.data) {
		return n, errPaddingTimeoutTest
	}
	return n, nil
}

func timedPaddingFrame(payload []byte, padding int) []byte {
	frame := []byte{byte(len(payload) >> 8), byte(len(payload)), byte(padding)}
	frame = append(frame, payload...)
	return append(frame, make([]byte, padding)...)
}

func TestPaddingConnReadWithTimeoutBoundariesPreservesTwoFrames(t *testing.T) {
	firstPayload := []byte("ABCDE")
	secondPayload := []byte("hello!")
	wire := append(timedPaddingFrame(firstPayload, 3), timedPaddingFrame(secondPayload, 4)...)

	// Frame 1: header [0,2], payload [3,7], padding [8,10].
	// Frame 2: header [11,13], payload [14,19], padding [20,23].
	reader := &paddingTimeoutBoundaryReader{
		data: wire,
		// Timeout after part of a header, payload, or padding in both frames.
		boundaries: []int{1, 5, 9, 12, 16, 22},
	}
	connection := &paddingConn{enabled: true}
	var received []byte
	timeouts := 0
	for range 64 {
		buffer := make([]byte, 64)
		n, err := connection.readWithPadding(reader, buffer)
		if n > 0 {
			received = append(received, buffer[:n]...)
		}
		if err != nil {
			if errors.Is(err, errPaddingTimeoutTest) {
				timeouts++
				continue
			}
			require.ErrorIs(t, err, io.EOF)
			break
		}
	}
	require.Equal(t, append(append([]byte(nil), firstPayload...), secondPayload...), received,
		"both frames must survive short reads that return n>0 with a timeout")
	require.Equal(t, 6, timeouts)
	require.Equal(t, 2, connection.readPadding)
	require.Zero(t, connection.readRemaining)
	require.Zero(t, connection.paddingRemaining)
	require.Zero(t, connection.readHeaderLen)
	require.Equal(t, len(wire), reader.offset, "all frame and padding bytes must be consumed")
}
