package transport

import (
	"bytes"
	"encoding/binary"
	"testing"

	mDNS "github.com/miekg/dns"
	"github.com/stretchr/testify/require"
)

// Round 23 related helper finding: WriteMessage computed the 2-byte DNS-over-TCP length prefix
// with message.Len() before enabling compression on the copy it actually writes. A response with
// an answer repeats the question name, so compression shrinks the body and the emitted prefix is
// larger than the bytes written; ReadMessage then waits for bytes that never arrive (short
// read/unexpected EOF). Production query writes are usually one-question/no-answer, but this is
// an exported framing helper used by consumers and tests.
func TestR23WriteMessageLengthPrefixMatchesCompressedFrame(t *testing.T) {
	request := new(mDNS.Msg)
	request.SetQuestion("framed.example.", mDNS.TypeA)
	response := r23AnswerResponse(request, "192.0.2.9")
	var buffer bytes.Buffer
	require.NoError(t, WriteMessage(&buffer, request.Id, response))
	frame := buffer.Bytes()
	require.GreaterOrEqual(t, len(frame), 2)
	require.Equal(t, len(frame)-2, int(binary.BigEndian.Uint16(frame[:2])),
		"the DNS-over-TCP length prefix must describe the compressed frame actually written")
	decoded, err := ReadMessage(&buffer)
	require.NoError(t, err)
	require.Equal(t, "framed.example.", decoded.Question[0].Name)
}
