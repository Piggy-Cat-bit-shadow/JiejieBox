package sniff_test

import (
	"context"
	"encoding/binary"
	"hash/crc32"
	"os"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/sniff"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/tailscale/net/stun"

	"github.com/stretchr/testify/require"
)

const (
	tailscaleDiscoMagic  = "TS💬"
	tailscaleRelayHeader = 8
)

func tailscaleDiscoMessage(size int) []byte {
	message := make([]byte, size)
	copy(message, tailscaleDiscoMagic)
	for index := len(tailscaleDiscoMagic); index < len(message); index++ {
		message[index] = byte(index*13 + 7)
	}
	return message
}

func tailscaleRelayMessage(packet []byte, protocol uint16, flags byte) []byte {
	relayed := make([]byte, tailscaleRelayHeader+len(packet))
	relayed[1] = flags
	binary.BigEndian.PutUint16(relayed[2:4], protocol)
	copy(relayed[tailscaleRelayHeader:], packet)
	return relayed
}

func TestTailscaleDiscoRecognizesCanonicalShapes(t *testing.T) {
	t.Parallel()
	minimum := len(tailscaleDiscoMagic) + 32 + 24
	tests := []struct {
		name   string
		packet []byte
	}{
		{
			name:   "minimum plain disco message",
			packet: tailscaleDiscoMessage(minimum),
		},
		{
			name:   "plain disco message with encrypted payload",
			packet: tailscaleDiscoMessage(minimum + 47),
		},
		{
			name:   "peer relay without control flag",
			packet: tailscaleRelayMessage(tailscaleDiscoMessage(minimum), 0x7A11, 0),
		},
		{
			name:   "peer relay with control flag",
			packet: tailscaleRelayMessage(tailscaleDiscoMessage(minimum+19), 0x7A11, 0x80),
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			var metadata adapter.InboundContext
			require.NoError(t, sniff.TailscaleDisco(context.Background(), &metadata, testCase.packet))
			require.Equal(t, C.ProtocolTailscaleDisco, metadata.Protocol)
			require.Equal(t, C.ClientTailscale, metadata.Client)
		})
	}
}

func TestTailscaleDiscoRejectsWrongMagicAndMalformedShapes(t *testing.T) {
	t.Parallel()
	minimum := len(tailscaleDiscoMagic) + 32 + 24
	wrongMagic := tailscaleDiscoMessage(minimum)
	wrongMagic[0] = 't'
	invalidFlag := tailscaleRelayMessage(tailscaleDiscoMessage(minimum), 0x7A11, 1)
	invalidVersion := tailscaleRelayMessage(tailscaleDiscoMessage(minimum), 0x7A11, 0)
	invalidVersion[0] = 1
	invalidReserved := tailscaleRelayMessage(tailscaleDiscoMessage(minimum), 0x7A11, 0)
	invalidReserved[7] = 1
	tests := []struct {
		name   string
		packet []byte
	}{
		{name: "empty", packet: nil},
		{name: "magic only", packet: []byte(tailscaleDiscoMagic)},
		{name: "one byte below minimum", packet: tailscaleDiscoMessage(minimum - 1)},
		{name: "wrong magic same length", packet: wrongMagic},
		{name: "relay wrong protocol", packet: tailscaleRelayMessage(tailscaleDiscoMessage(minimum), 0x7A12, 0)},
		{name: "relay invalid flags", packet: invalidFlag},
		{name: "relay invalid version", packet: invalidVersion},
		{name: "relay nonzero reserved tail", packet: invalidReserved},
		{name: "relay truncated inner", packet: tailscaleRelayMessage(tailscaleDiscoMessage(minimum-1), 0x7A11, 0)},
		{name: "relay wrong inner magic", packet: tailscaleRelayMessage(wrongMagic, 0x7A11, 0)},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			var metadata adapter.InboundContext
			err := sniff.TailscaleDisco(context.Background(), &metadata, testCase.packet)
			require.ErrorIs(t, err, os.ErrInvalid)
			require.Empty(t, metadata.Protocol)
			require.Empty(t, metadata.Client)
		})
	}
}

func TestSTUNMessageTailscaleClientAttribution(t *testing.T) {
	t.Parallel()
	tailscaleRequest := stun.Request(stun.TxID{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12})
	var metadata adapter.InboundContext
	require.NoError(t, sniff.STUNMessage(context.Background(), &metadata, tailscaleRequest))
	require.Equal(t, C.ProtocolSTUN, metadata.Protocol)
	require.Equal(t, C.ClientTailscale, metadata.Client)

	// A valid ordinary STUN binding request has the same packet geometry but different
	// SOFTWARE and fingerprint; it must be named STUN without Tailscale client attribution.
	ordinaryRequest := ordinarySTUNBindingRequest()
	var ordinaryMetadata adapter.InboundContext
	require.NoError(t, sniff.STUNMessage(context.Background(), &ordinaryMetadata, ordinaryRequest))
	require.Equal(t, C.ProtocolSTUN, ordinaryMetadata.Protocol)
	require.Empty(t, ordinaryMetadata.Client)
}

func ordinarySTUNBindingRequest() []byte {
	packet := []byte{
		0x00, 0x01, 0x00, 0x14, 0x21, 0x12, 0xA4, 0x42,
		0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11,
		0x80, 0x22, 0x00, 8,
	}
	packet = append(packet, []byte("otherstd")...)
	packet = append(packet, 0x80, 0x28, 0x00, 0x04)
	fingerprint := crc32.ChecksumIEEE(packet) ^ 0x5354554E
	packet = binary.BigEndian.AppendUint32(packet, fingerprint)
	return packet
}
