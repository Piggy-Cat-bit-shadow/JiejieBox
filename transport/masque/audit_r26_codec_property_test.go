package masque

import (
	"encoding/binary"
	"math/rand"
	"net/netip"
	"testing"

	transportHTTP "github.com/sagernet/sing-box/transport/http"

	"github.com/stretchr/testify/require"
)

// This file is an independent RFC 9484 wire oracle for the two variable-length
// capsule payloads. It does not call newAddressCapsule/newRouteCapsule to decide
// what the bytes should be: it writes the fields with the QUIC varint algorithm
// directly, then compares the production parser's result, canonical encoder, and
// routing matcher with an independent membership predicate.

func auditR26EncodeVarint(value uint64, width int) []byte {
	switch width {
	case 1:
		return []byte{byte(value)}
	case 2:
		out := make([]byte, 2)
		binary.BigEndian.PutUint16(out, uint16(value)|0x4000)
		return out
	case 4:
		out := make([]byte, 4)
		binary.BigEndian.PutUint32(out, uint32(value)|0x80000000)
		return out
	case 8:
		out := make([]byte, 8)
		binary.BigEndian.PutUint64(out, value|0xc000000000000000)
		return out
	default:
		panic("invalid QUIC varint width")
	}
}

func auditR26VarintWidth(value uint64) int {
	switch {
	case value < 1<<6:
		return 1
	case value < 1<<14:
		return 2
	case value < 1<<30:
		return 4
	default:
		return 8
	}
}

func auditR26RandomPrefix(rng *rand.Rand, ipv6 bool) netip.Prefix {
	if !ipv6 {
		var raw [4]byte
		binary.BigEndian.PutUint32(raw[:], rng.Uint32())
		address := netip.AddrFrom4(raw)
		bits := rng.Intn(33)
		return netip.PrefixFrom(address, bits).Masked()
	}
	var raw [16]byte
	binary.BigEndian.PutUint64(raw[:8], rng.Uint64())
	binary.BigEndian.PutUint64(raw[8:], rng.Uint64())
	address := netip.AddrFrom16(raw)
	bits := rng.Intn(129)
	return netip.PrefixFrom(address, bits).Masked()
}

func auditR26EncodeAssignedNonMinimal(rng *rand.Rand, entries []AssignedAddress) ([]byte, []int) {
	payload := make([]byte, 0, len(entries)*12)
	boundaries := make([]int, 0, len(entries))
	for _, entry := range entries {
		minimal := auditR26VarintWidth(entry.RequestID)
		width := minimal
		choices := []int{1, 2, 4, 8}
		for _, candidate := range choices {
			if candidate >= minimal && rng.Intn(3) == 0 {
				width = candidate
				break
			}
		}
		payload = append(payload, auditR26EncodeVarint(entry.RequestID, width)...)
		if entry.Prefix.Addr().Is4() {
			address := entry.Prefix.Addr().As4()
			payload = append(payload, 4)
			payload = append(payload, address[:]...)
			payload = append(payload, byte(entry.Prefix.Bits()))
		} else {
			address := entry.Prefix.Addr().As16()
			payload = append(payload, 6)
			payload = append(payload, address[:]...)
			payload = append(payload, byte(entry.Prefix.Bits()))
		}
		boundaries = append(boundaries, len(payload))
	}
	return payload, boundaries
}

func TestAuditR26AddressCodecIndependentOracleAndTruncation(t *testing.T) {
	rng := rand.New(rand.NewSource(0x26ad8844))
	for iteration := 0; iteration < 700; iteration++ {
		count := rng.Intn(9)
		var entries []AssignedAddress
		for index := 0; index < count; index++ {
			entries = append(entries, AssignedAddress{
				RequestID: rng.Uint64() & ((uint64(1) << 62) - 1),
				Prefix:    auditR26RandomPrefix(rng, rng.Intn(2) == 1),
			})
		}
		payload, boundaries := auditR26EncodeAssignedNonMinimal(rng, entries)
		parsed, err := parseAddresses(payload)
		require.NoError(t, err, "iteration %d must accept non-minimal RFC 9000 varints", iteration)
		require.Equal(t, entries, parsed, "iteration %d changed decoded assigned addresses", iteration)

		// Our independent bytes round-trip through the production canonical encoder.
		capsule := newAddressCapsule(capsuleTypeAddressAssign, entries)
		_, typeHeaderLength, valid := transportHTTP.DecodeVarint(capsule.Bytes())
		require.True(t, valid)
		length, lengthHeaderLength, valid := transportHTTP.DecodeVarint(capsule.Bytes()[typeHeaderLength:])
		require.True(t, valid)
		start := typeHeaderLength + lengthHeaderLength
		require.Equal(t, typeHeaderLength+transportHTTP.VarintLen(length)+int(length), capsule.Len())
		reparsed, err := parseAddresses(capsule.Bytes()[start:])
		capsule.Release()
		require.NoError(t, err)
		require.Equal(t, entries, reparsed)

		// Every proper non-boundary prefix ends inside a field and must be rejected.
		boundaryCounts := make(map[int]int, len(boundaries))
		for index, boundary := range boundaries {
			boundaryCounts[boundary] = index + 1
		}
		for cut := 1; cut < len(payload); cut++ {
			parsedPrefix, prefixErr := parseAddresses(payload[:cut])
			if expectedCount, isBoundary := boundaryCounts[cut]; isBoundary {
				require.NoError(t, prefixErr, "iteration %d cut %d is exactly between entries", iteration, cut)
				require.Len(t, parsedPrefix, expectedCount)
				continue
			}
			require.Error(t, prefixErr, "iteration %d accepted a truncated assigned-address field at %d/%d",
				iteration, cut, len(payload))
		}
	}
}

type auditR26RouteCase struct {
	routes []AddressRange
}

func auditR26RefRoutes(rng *rand.Rand) []AddressRange {
	var result []AddressRange
	for _, ipv6 := range []bool{false, true} {
		protocolChoices := [][]uint8{{6}, {17}, {6, 17}}
		protocols := protocolChoices[rng.Intn(len(protocolChoices))]
		offset := uint64(0x1000 + rng.Intn(0x1000))
		for _, protocol := range protocols {
			entries := rng.Intn(5)
			for index := 0; index < entries && offset < 0xe000; index++ {
				length := uint64(1 + rng.Intn(0x100))
				start := offset
				end := start + length
				offset = end + 1 + uint64(rng.Intn(0x100))
				if !ipv6 {
					var startBytes, endBytes [4]byte
					binary.BigEndian.PutUint32(startBytes[:], uint32(0x0a000000)+uint32(start))
					binary.BigEndian.PutUint32(endBytes[:], uint32(0x0a000000)+uint32(end))
					result = append(result, AddressRange{
						Start: netip.AddrFrom4(startBytes), End: netip.AddrFrom4(endBytes), Protocol: protocol,
					})
				} else {
					var startBytes, endBytes [16]byte
					startBytes[0], endBytes[0] = 0xfd, 0xfd
					startBytes[1], endBytes[1] = 0x26, 0x26
					binary.BigEndian.PutUint64(startBytes[8:], start)
					binary.BigEndian.PutUint64(endBytes[8:], end)
					result = append(result, AddressRange{
						Start: netip.AddrFrom16(startBytes), End: netip.AddrFrom16(endBytes), Protocol: protocol,
					})
				}
			}
		}
	}
	return result
}

func auditR26EncodeRoutes(routes []AddressRange) ([]byte, []int) {
	payload := make([]byte, 0, len(routes)*22)
	boundaries := make([]int, 0, len(routes))
	for _, route := range routes {
		if route.Start.Is4() {
			start := route.Start.As4()
			end := route.End.As4()
			payload = append(payload, 4)
			payload = append(payload, start[:]...)
			payload = append(payload, end[:]...)
		} else {
			start := route.Start.As16()
			end := route.End.As16()
			payload = append(payload, 6)
			payload = append(payload, start[:]...)
			payload = append(payload, end[:]...)
		}
		payload = append(payload, route.Protocol)
		boundaries = append(boundaries, len(payload))
	}
	return payload, boundaries
}

func auditR26ReferenceRouteContains(routes []AddressRange, address netip.Addr, protocol uint8) bool {
	control := protocol == 1 || protocol == 58
	for _, route := range routes {
		if route.Start.BitLen() != address.BitLen() ||
			route.Start.Compare(address) > 0 || address.Compare(route.End) > 0 {
			continue
		}
		if route.Protocol == 0 || route.Protocol == protocol || control {
			return true
		}
	}
	return false
}

func TestAuditR26RouteCodecOracleMatcherDifferentialAndTruncation(t *testing.T) {
	rng := rand.New(rand.NewSource(0x26ad9484))
	for iteration := 0; iteration < 450; iteration++ {
		routes := auditR26RefRoutes(rng)
		payload, boundaries := auditR26EncodeRoutes(routes)
		parsed, err := parseRoutes(payload)
		require.NoError(t, err, "iteration %d generated valid ordered ranges but parser rejected", iteration)
		require.Equal(t, routes, parsed)

		capsule := newRouteCapsule(routes)
		_, typeHeaderLength, valid := transportHTTP.DecodeVarint(capsule.Bytes())
		require.True(t, valid)
		_, lengthHeaderLength, valid := transportHTTP.DecodeVarint(capsule.Bytes()[typeHeaderLength:])
		require.True(t, valid)
		reparsed, err := parseRoutes(capsule.Bytes()[typeHeaderLength+lengthHeaderLength:])
		capsule.Release()
		require.NoError(t, err)
		require.Equal(t, routes, reparsed)

		boundarySet := make(map[int]bool, len(boundaries))
		boundaryCounts := make(map[int]int, len(boundaries))
		for index, boundary := range boundaries {
			boundarySet[boundary] = true
			boundaryCounts[boundary] = index + 1
		}
		for cut := 1; cut < len(payload); cut++ {
			prefix, prefixErr := parseRoutes(payload[:cut])
			if boundarySet[cut] {
				require.NoError(t, prefixErr, "iteration %d cut %d is between complete ranges", iteration, cut)
				require.Len(t, prefix, boundaryCounts[cut])
				continue
			}
			require.Error(t, prefixErr, "iteration %d accepted a route cut inside a field at %d/%d",
				iteration, cut, len(payload))
		}

		matcher := compileRouteMatcher(routes)
		samples := []netip.Addr{
			netip.MustParseAddr("0.0.0.0"), netip.MustParseAddr("10.0.20.0"),
			netip.MustParseAddr("10.0.20.255"), netip.MustParseAddr("203.0.113.9"),
			netip.MustParseAddr("::"), netip.MustParseAddr("fd26:26::1000"),
			netip.MustParseAddr("fd26:26::e000"), netip.MustParseAddr("2001:db8::1"),
		}
		for _, route := range routes {
			samples = append(samples, route.Start, route.End)
		}
		for _, address := range samples {
			for _, protocol := range []uint8{0, 1, 6, 17, 58, 255} {
				want := auditR26ReferenceRouteContains(routes, address, protocol)
				require.Equal(t, want, RoutesContain(routes, address, protocol),
					"iteration %d scan oracle address %s protocol %d", iteration, address, protocol)
				require.Equal(t, want, matcher.contains(address, protocol),
					"iteration %d matcher oracle address %s protocol %d", iteration, address, protocol)
			}
		}
	}
}
