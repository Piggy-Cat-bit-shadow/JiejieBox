package sniff_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/sniff"
	C "github.com/sagernet/sing-box/constant"
	"github.com/stretchr/testify/require"
)

func m13DNSWithCounts(query []byte, qd, an, ns, ar uint16) []byte {
	packet := append([]byte(nil), query...)
	binary.BigEndian.PutUint16(packet[4:6], qd)
	binary.BigEndian.PutUint16(packet[6:8], an)
	binary.BigEndian.PutUint16(packet[8:10], ns)
	binary.BigEndian.PutUint16(packet[10:12], ar)
	return packet
}

// TestM13DNSQueryValidation locks the already-absorbed DNS non-query rejection in the packet
// parser. A matching ID is not evidence of DNS: the header flags and section counts, the
// question wire format, the additional RRs and exact message length must all agree.
func TestM13DNSQueryValidation(t *testing.T) {
	base := mustHex("740701000001000000000000012a06676f6f676c6503636f6d0000010001")
	edns := append(append([]byte(nil), base...), []byte{
		0x00,       // root name of the OPT pseudo-RR
		0x00, 0x29, // TYPE OPT
		0x10, 0x00, // UDP payload size 4096
		0x00, 0x00, 0x00, 0x00, // extended RCODE, version and flags
		0x00, 0x00, // RDLENGTH
	}...)
	edns = m13DNSWithCounts(edns, 1, 0, 0, 1)
	twoQuestions := m13DNSWithCounts(append(append([]byte(nil), base...), base[12:]...), 2, 0, 0, 0)
	valid := []struct {
		name   string
		packet []byte
	}{
		{"single-question", base},
		{"edns-opt-additional", edns},
		{"two-questions", twoQuestions},
	}
	for _, tc := range valid {
		t.Run("valid/"+tc.name, func(t *testing.T) {
			metadata := adapter.InboundContext{}
			require.NoError(t, sniff.DomainNameQuery(context.Background(), &metadata, tc.packet))
			require.Equal(t, C.ProtocolDNS, metadata.Protocol)
			require.Empty(t, metadata.Domain)
		})
	}

	invalid := []struct {
		name   string
		mutate func([]byte) []byte
	}{
		{"response-qr", func(packet []byte) []byte { packet[2] |= 0x80; return packet }},
		{"opcode-update", func(packet []byte) []byte { packet[2] = (packet[2] &^ 0x78) | (5 << 3); return packet }},
		{"authoritative-answer", func(packet []byte) []byte { packet[2] |= 0x04; return packet }},
		{"truncated-flag", func(packet []byte) []byte { packet[2] |= 0x02; return packet }},
		{"recursion-available", func(packet []byte) []byte { packet[3] |= 0x80; return packet }},
		{"reserved-z-flag", func(packet []byte) []byte { packet[3] |= 0x40; return packet }},
		{"nonzero-rcode", func(packet []byte) []byte { packet[3] |= 0x03; return packet }},
		{"zero-questions", func(packet []byte) []byte { return m13DNSWithCounts(packet, 0, 0, 0, 0) }},
		{"answer-count-nonzero", func(packet []byte) []byte { return m13DNSWithCounts(packet, 1, 1, 0, 0) }},
		{"authority-count-nonzero", func(packet []byte) []byte { return m13DNSWithCounts(packet, 1, 0, 1, 0) }},
		{"additional-count-without-rr", func(packet []byte) []byte { return m13DNSWithCounts(packet, 1, 0, 0, 1) }},
		{"two-additionals-without-rr", func(packet []byte) []byte { return m13DNSWithCounts(packet, 1, 0, 0, 2) }},
		{"second-additional-missing", func(packet []byte) []byte { return m13DNSWithCounts(edns, 1, 0, 0, 2) }},
		{"trailing-byte", func(packet []byte) []byte { return append(packet, 0x00) }},
		{"truncated-question", func(packet []byte) []byte { return packet[:len(packet)-1] }},
	}
	for _, tc := range invalid {
		t.Run("reject/"+tc.name, func(t *testing.T) {
			packet := tc.mutate(append([]byte(nil), base...))
			metadata := adapter.InboundContext{}
			err := sniff.DomainNameQuery(context.Background(), &metadata, packet)
			require.Error(t, err)
			require.NotErrorIs(t, err, sniff.ErrNeedMoreData)
			require.Empty(t, metadata.Protocol)
		})
	}
}

// TestM13StreamDNSPartialValidation covers the length-prefixed form on its two terminal
// outcomes: a valid complete message is recognised, while a bad header in a partial body is a
// definite rejection rather than a request to wait for more bytes.
func TestM13StreamDNSPartialValidation(t *testing.T) {
	base := mustHex("740701000001000000000000012a06676f6f676c6503636f6d0000010001")
	framed := func(packet []byte) []byte {
		return append([]byte{byte(len(packet) >> 8), byte(len(packet))}, packet...)
	}
	t.Run("valid-complete", func(t *testing.T) {
		metadata := adapter.InboundContext{}
		require.NoError(t, sniff.StreamDomainNameQuery(
			context.Background(), &metadata, bytes.NewReader(framed(base)),
		))
		require.Equal(t, C.ProtocolDNS, metadata.Protocol)
	})
	t.Run("valid-header-partial-question-needs-more", func(t *testing.T) {
		metadata := adapter.InboundContext{}
		err := sniff.StreamDomainNameQuery(
			context.Background(), &metadata, bytes.NewReader(framed(base)[:2+12]),
		)
		require.ErrorIs(t, err, sniff.ErrNeedMoreData)
		require.Empty(t, metadata.Protocol)
	})
	t.Run("bad-header-in-partial-body-is-definite", func(t *testing.T) {
		bad := append([]byte(nil), base...)
		bad[2] |= 0x80
		payload := framed(bad)[:2+12]
		metadata := adapter.InboundContext{}
		err := sniff.StreamDomainNameQuery(
			context.Background(), &metadata, bytes.NewReader(payload),
		)
		require.Error(t, err)
		require.NotErrorIs(t, err, sniff.ErrNeedMoreData)
		require.Empty(t, metadata.Protocol)
	})
}
