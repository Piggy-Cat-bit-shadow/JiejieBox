package v2raygrpclite

import (
	"bytes"
	"encoding/binary"
	"io"
	"testing"

	"github.com/sagernet/sing/common/varbin"

	"github.com/stretchr/testify/require"
)

func encodeGunLiteMessage(payload []byte) []byte {
	varLen := varbin.UvarintLen(uint64(len(payload)))
	frame := make([]byte, 6+varLen+len(payload))
	frame[0] = 0x00
	binary.BigEndian.PutUint32(frame[1:5], uint32(1+varLen+len(payload)))
	frame[5] = 0x0A
	binary.PutUvarint(frame[6:], uint64(len(payload)))
	copy(frame[6+varLen:], payload)
	return frame
}

func TestGunConnSkipsAnEmptyMessageAndReadsTheNextOne(t *testing.T) {
	var wire bytes.Buffer
	wire.Write([]byte{0x00, 0x00, 0x00, 0x00, 0x00})
	wire.Write(encodeGunLiteMessage([]byte("hello")))
	wire.Write([]byte{0x00, 0x00, 0x00, 0x00, 0x00})
	wire.Write(encodeGunLiteMessage([]byte("world")))

	conn := newGunConn(&wire, io.Discard, nil)
	buffer := make([]byte, 5)
	read, err := conn.Read(buffer)
	require.NoError(t, err)
	require.Equal(t, 5, read)
	require.Equal(t, "hello", string(buffer[:read]))

	read, err = conn.Read(buffer)
	require.NoError(t, err)
	require.Equal(t, 5, read)
	require.Equal(t, "world", string(buffer[:read]))

	_, err = conn.Read(buffer)
	require.ErrorIs(t, err, io.EOF)
}
