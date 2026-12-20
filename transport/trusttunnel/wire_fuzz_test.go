package trusttunnel

// The frame decoders take bytes straight from a peer. Their length fields are attacker-controlled,
// so an invalid value must end in an error, never in a panic, an unbounded read or a buffer larger
// than the declared protocol bound. These fuzz targets keep that property in the ordinary test run
// (seed corpus) and are also runnable with -fuzz.

import (
	"bytes"
	"encoding/binary"
	"testing"

	"github.com/sagernet/sing/common/buf"
)

func fuzzClientSeed(appName string, payload []byte) []byte {
	frame := make([]byte, 4+clientFrameHeaderSize+len(appName)+len(payload))
	binary.BigEndian.PutUint32(frame, uint32(clientFrameHeaderSize+len(appName)+len(payload)))
	frame[4+2*frameEndpointSize] = byte(len(appName))
	copy(frame[4+clientFrameHeaderSize:], appName)
	copy(frame[4+clientFrameHeaderSize+len(appName):], payload)
	return frame
}

func fuzzServerSeed(payload []byte) []byte {
	frame := make([]byte, 4+serverFrameHeaderSize+len(payload))
	binary.BigEndian.PutUint32(frame, uint32(serverFrameHeaderSize+len(payload)))
	copy(frame[4+serverFrameHeaderSize:], payload)
	return frame
}

func FuzzReadClientFrame(f *testing.F) {
	f.Add([]byte{})
	f.Add([]byte{0, 0, 0, 0})
	f.Add(fuzzClientSeed("", nil))
	f.Add(fuzzClientSeed("app", []byte("payload")))
	badApp := fuzzClientSeed("", []byte("payload"))
	badApp[4+2*frameEndpointSize] = 255
	f.Add(badApp)
	f.Fuzz(func(t *testing.T, data []byte) {
		reader := frameReader{reader: bytes.NewReader(data)}
		_, _, payload, err := reader.ReadClientFrame()
		if err != nil && payload != nil {
			t.Fatalf("ReadClientFrame returned payload %p with error %v", payload, err)
		}
		if err == nil {
			if payload == nil {
				t.Fatal("ReadClientFrame returned a nil payload without an error")
			}
			if payload.Len() > MaxPayloadSize {
				t.Fatalf("ReadClientFrame returned %d payload bytes, above %d", payload.Len(), MaxPayloadSize)
			}
			payload.Release()
		}
	})
}

func FuzzReadServerFrame(f *testing.F) {
	f.Add([]byte{})
	f.Add([]byte{0, 0, 0, 0})
	f.Add(fuzzServerSeed(nil))
	f.Add(fuzzServerSeed([]byte("payload")))
	f.Fuzz(func(t *testing.T, data []byte) {
		reader := frameReader{reader: bytes.NewReader(data)}
		for _, capacity := range []int{0, 16, 64, 65536} {
			payload := buf.NewSize(capacity)
			_, _, err := reader.ReadServerFrame(payload)
			if err == nil && payload.Len() > MaxPayloadSize {
				t.Errorf("ReadServerFrame returned %d payload bytes at capacity %d", payload.Len(), capacity)
			}
			payload.Release()
			if err != nil {
				break
			}
		}
	})
}
