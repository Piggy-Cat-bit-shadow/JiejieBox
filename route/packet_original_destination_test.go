package route

import (
	"net/netip"
	"testing"

	"github.com/sagernet/sing/common/buf"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/stretchr/testify/require"
)

type originalProvenanceRecorder struct {
	plainCalls    int
	originalCalls int
	destination   M.Socksaddr
	original      M.Socksaddr
	closeCalls    int
}

func (w *originalProvenanceRecorder) WritePacket(buffer *buf.Buffer, destination M.Socksaddr) error {
	w.plainCalls++
	w.destination = destination
	buffer.Release()
	return nil
}

func (w *originalProvenanceRecorder) WritePacketWithOriginal(buffer *buf.Buffer, destination M.Socksaddr, original M.Socksaddr) error {
	w.originalCalls++
	w.destination = destination
	w.original = original
	buffer.Release()
	return nil
}

func (w *originalProvenanceRecorder) Close() error {
	w.closeCalls++
	return nil
}

type plainOriginalDestinationWriter struct {
	recorder *originalProvenanceRecorder
}

func (w plainOriginalDestinationWriter) WritePacket(buffer *buf.Buffer, destination M.Socksaddr) error {
	return w.recorder.WritePacket(buffer, destination)
}

func originalProvenanceBuffer() *buf.Buffer {
	buffer := buf.NewSize(3)
	_, _ = buffer.WriteString("abc")
	return buffer
}

func TestOriginalDestinationPacketWriterCarriesGuardProvenance(t *testing.T) {
	recorder := &originalProvenanceRecorder{}
	authorized := M.SocksaddrFrom(netip.MustParseAddr("203.0.113.60"), 53)
	original := M.ParseSocksaddr("owned.example:53")
	decorated := newOriginalDestinationPacketWriter(recorder, func() (M.Socksaddr, bool) {
		return original, true
	})

	require.NoError(t, decorated.WritePacket(originalProvenanceBuffer(), authorized))
	require.Equal(t, 1, recorder.originalCalls)
	require.Zero(t, recorder.plainCalls)
	require.Equal(t, authorized, recorder.destination, "the wire destination stays the authorised literal")
	require.Equal(t, original, recorder.original, "the guard's original provenance reaches the writer")
}

func TestOriginalDestinationPacketWriterFallsBackWithoutProvenance(t *testing.T) {
	authorized := M.SocksaddrFrom(netip.MustParseAddr("203.0.113.60"), 53)
	for _, testCase := range []struct {
		name     string
		provider func() (M.Socksaddr, bool)
	}{
		{"nil provider", nil},
		{"not loaded", func() (M.Socksaddr, bool) { return M.Socksaddr{}, false }},
		{"invalid original", func() (M.Socksaddr, bool) { return M.Socksaddr{}, true }},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			recorder := &originalProvenanceRecorder{}
			decorated := newOriginalDestinationPacketWriter(recorder, testCase.provider)
			require.NoError(t, decorated.WritePacket(originalProvenanceBuffer(), authorized))
			require.Equal(t, 1, recorder.plainCalls)
			require.Zero(t, recorder.originalCalls)
			require.Equal(t, authorized, recorder.destination)
		})
	}
}

func TestOriginalDestinationPacketWriterFallsBackForPlainWriter(t *testing.T) {
	recorder := &originalProvenanceRecorder{}
	original := M.ParseSocksaddr("owned.example:53")
	authorized := M.SocksaddrFrom(netip.MustParseAddr("203.0.113.60"), 53)
	decorated := newOriginalDestinationPacketWriter(plainOriginalDestinationWriter{recorder: recorder}, func() (M.Socksaddr, bool) {
		return original, true
	})
	require.NoError(t, decorated.WritePacket(originalProvenanceBuffer(), authorized))
	require.Equal(t, 1, recorder.plainCalls)
	require.Zero(t, recorder.originalCalls)
	require.Equal(t, authorized, recorder.destination)
}

func TestOriginalDestinationPacketWriterForwardsCloseAndUpstream(t *testing.T) {
	recorder := &originalProvenanceRecorder{}
	decorated := newOriginalDestinationPacketWriter(recorder, nil)
	require.Same(t, recorder, decorated.Upstream())
	require.NoError(t, decorated.Close())
	require.Equal(t, 1, recorder.closeCalls)
}
