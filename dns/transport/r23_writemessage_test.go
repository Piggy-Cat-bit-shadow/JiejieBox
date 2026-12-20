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

// Round 23 review follow-up: a caller may already have Compress=true on the source message.
// miekg/dns Msg.Len() returns the COMPRESSED size when Compress is true, so using
// message.Len() to size the fixed buffer makes PackBuffer allocate a fresh slice; the original
// buffer's body stays zero and the receiver gets an all-zero DNS message. The buffer size must
// be computed from the uncompressed form regardless of the source message's Compress flag, then
// the actual packed (possibly compressed) frame length must be written into the prefix.
func TestR23WriteMessagePrefixMatchesAlreadyCompressedMessage(t *testing.T) {
	request := new(mDNS.Msg)
	request.SetQuestion("already-compressed.example.", mDNS.TypeA)
	response := r23AnswerResponse(request, "192.0.2.10")
	response.Compress = true
	var buffer bytes.Buffer
	require.NoError(t, WriteMessage(&buffer, request.Id, response))
	frame := buffer.Bytes()
	require.GreaterOrEqual(t, len(frame), 2)
	require.Equal(t, len(frame)-2, int(binary.BigEndian.Uint16(frame[:2])))
	decoded, err := ReadMessage(&buffer)
	require.NoError(t, err)
	require.NotEmpty(t, decoded.Question, "the response body must not be zeroes")
	require.Equal(t, "already-compressed.example.", decoded.Question[0].Name)
	require.NotEmpty(t, decoded.Answer)
	require.Equal(t, "192.0.2.10", decoded.Answer[0].(*mDNS.A).A.String())
}
