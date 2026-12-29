package sniff

import (
	"context"
	"encoding/binary"
	"os"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
)

// WireGuard message geometry, taken from the wire format itself and nothing else.
//
// Every WireGuard message starts with a one-byte type followed by three reserved bytes that the
// protocol mandates be zero. The type then fixes the total length for the three handshake
// messages; only transport data is variable, and it still carries the fixed 16-byte header plus
// the 16-byte Poly1305 tag, so 32 bytes is the floor even for an empty keepalive.
const (
	wireGuardMessageTypeInitiation   = 1
	wireGuardMessageTypeResponse     = 2
	wireGuardMessageTypeCookieReply  = 3
	wireGuardMessageTypeTransport    = 4
	wireGuardHandshakeInitiationSize = 148
	wireGuardHybridResponseSize      = 1196
	wireGuardHandshakeResponseSize   = 92
	wireGuardCookieReplySize         = 64
	wireGuardTransportMinSize        = 32
)

// WireGuard detects a WireGuard message, including one inside a Tailscale peer relay, from its
// header alone.
//
// This sniffer exists to stop a concrete false positive, not to fingerprint WireGuard traffic.
// A classic handshake initiation begins 01 00 00 00 and is 148 bytes long; a hybrid initiation
// uses the 1348-byte PQ handshake (optionally carrying the handshake retry bit), and a hybrid
// response uses the corresponding 1196-byte shape. uTP's weak heuristic reads version 1 / type 0
// and an empty extension chain from the same prefix and could claim such a packet for BitTorrent.
// UTP carries its own canonical WireGuard initiation-shape guard (constants in bittorrent.go), so
// it rejects those prefixes too; this structural sniffer remains ahead of UTP in
// defaultPacketSniffers as defense in depth and to name the protocol explicitly.
//
// Tailscale peers may carry WireGuard in a GENEVE relay packet. The canonical
// unwrapTailscalePeerRelay validates the eight-byte relay header and leaves all inner WireGuard
// checks below to run on the payload. A GENEVE packet not carrying a valid relay header is still
// examined only as a plain WireGuard datagram, as in the canonical implementation.
//
// The check is deliberately structural and cannot be otherwise: WireGuard payloads are encrypted
// and authenticated, so there is no magic value, no plaintext field and no length-independent
// marker to match. Deciding "not WireGuard" from the outside is therefore always a statement
// about the header, and the reserved bytes are the only part of that header with no degrees of
// freedom to guess at.
//
// Only the hybrid sizes permit the handshake retry bit in the most significant bit of the
// little-endian type word. All other bits of that word must still equal the message type, so the
// reserved bytes 1 and 2 and every non-retry bit of byte 3 remain strictly zero. Classic, cookie
// and transport messages require the full type word to match, preserving B327's stricter reserved
// byte checks.
//
// B327 accepted direct transport outside a Tailscale relay; canonical only accepts relayed
// transport. Direct transport is intentionally retained here as a strict superset (no accepted
// B327 behavior is removed), while relayed transport and both hybrid handshake shapes are added.
//
// A 148-byte uTP ST_DATA packet with a non-zero connection id remains BitTorrent: its first four
// bytes are not the initiation type plus mandatory zero reserved field, the uTP guard does not
// apply, and this parser rejects it on the reserved bytes. The formerly ambiguous zero-connection-
// id shape is intentionally settled by the canonical uTP guard in favor of the WireGuard reading,
// and keeping this parser first preserves the stronger structural classification as well.
func WireGuard(_ context.Context, metadata *adapter.InboundContext, packet []byte) error {
	packet, _ = unwrapTailscalePeerRelay(packet, geneveProtocolWireGuard)
	if !isWireGuardTransport(packet) && !isWireGuardHandshake(packet) {
		return os.ErrInvalid
	}
	metadata.Protocol = C.ProtocolWireGuard
	return nil
}

// isWireGuardHandshake recognizes the fixed-size handshake messages. Each type is matched
// against its exact length. Type 1 is the length that matters for the uTP bug, but leaving 2, 3
// or 4 to fall through would let a handshake response or cookie reply be claimed by whatever weak
// sniffer runs next, which is the same bug one message later.
//
// The hybrid sizes accept the handshake retry bit (bit 31, wire byte 3 bit 7) and otherwise
// require the exact type word, which keeps the reserved bytes zero. Classic sizes require the
// exact word, so they do not accept the retry bit.
func isWireGuardHandshake(packet []byte) bool {
	switch len(packet) {
	case wireGuardHandshakeInitiationSize:
		return binary.LittleEndian.Uint32(packet) == wireGuardMessageTypeInitiation
	case wireGuardHybridInitiationSize:
		return binary.LittleEndian.Uint32(packet)&^wireGuardHandshakeRetryMask == wireGuardMessageTypeInitiation
	case wireGuardHandshakeResponseSize:
		return binary.LittleEndian.Uint32(packet) == wireGuardMessageTypeResponse
	case wireGuardHybridResponseSize:
		return binary.LittleEndian.Uint32(packet)&^wireGuardHandshakeRetryMask == wireGuardMessageTypeResponse
	case wireGuardCookieReplySize:
		return binary.LittleEndian.Uint32(packet) == wireGuardMessageTypeCookieReply
	default:
		return false
	}
}

// isWireGuardTransport matches the full little-endian type word, including its zero reserved
// bytes, so a coincidental first-byte match is not enough. Transport data is padded to a 16-byte
// boundary on the wire, but padding is a property of a sender, not of the frame, so only the
// structural floor is asserted. Direct and Tailscale-relayed transport are both accepted here.
func isWireGuardTransport(packet []byte) bool {
	return len(packet) >= wireGuardTransportMinSize &&
		binary.LittleEndian.Uint32(packet) == wireGuardMessageTypeTransport
}
