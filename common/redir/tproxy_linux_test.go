//go:build linux

package redir

import (
	"encoding/binary"
	"net/netip"
	"testing"
	"unsafe"

	"golang.org/x/sys/unix"
)

func testControlMessage(level, typ int32, data []byte) []byte {
	message := make([]byte, unix.CmsgSpace(len(data)))
	header := (*unix.Cmsghdr)(unsafe.Pointer(&message[0]))
	header.Level = level
	header.Type = typ
	header.SetLen(unix.CmsgLen(len(data)))
	copy(message[unix.CmsgLen(0):], data)
	return message
}

func testIPv4OriginalDst(port uint16, address netip.Addr, size int) []byte {
	data := make([]byte, size)
	if size >= 2 {
		binary.BigEndian.PutUint16(data[0:2], unix.AF_INET)
	}
	if size >= 4 {
		binary.BigEndian.PutUint16(data[2:4], port)
	}
	if size >= 8 {
		copy(data[4:8], address.AsSlice())
	}
	return data
}

func testIPv6OriginalDst(port uint16, address netip.Addr, size int) []byte {
	data := make([]byte, size)
	if size >= 2 {
		binary.BigEndian.PutUint16(data[0:2], unix.AF_INET6)
	}
	if size >= 4 {
		binary.BigEndian.PutUint16(data[2:4], port)
	}
	if size >= 24 {
		address16 := address.As16()
		copy(data[8:24], address16[:])
	}
	return data
}

func TestGetOriginalDestinationFromOOBValidMessages(t *testing.T) {
	ipv4Address := netip.MustParseAddr("192.0.2.10")
	ipv6Address := netip.MustParseAddr("2001:db8::1")
	ipv4Minimal := testControlMessage(unix.SOL_IP, unix.IP_RECVORIGDSTADDR, testIPv4OriginalDst(12345, ipv4Address, 8))
	ipv4Full := testControlMessage(unix.SOL_IP, unix.IP_RECVORIGDSTADDR, testIPv4OriginalDst(12345, ipv4Address, 16))
	ipv6Minimal := testControlMessage(unix.SOL_IPV6, unix.IPV6_RECVORIGDSTADDR, testIPv6OriginalDst(443, ipv6Address, 24))
	ipv6Full := testControlMessage(unix.SOL_IPV6, unix.IPV6_RECVORIGDSTADDR, testIPv6OriginalDst(443, ipv6Address, 28))
	unrelated := testControlMessage(unix.SOL_SOCKET, unix.SCM_CREDENTIALS, make([]byte, 4))

	tests := []struct {
		name string
		oob  []byte
		want netip.AddrPort
	}{
		{name: "ipv4 minimal 8-byte data", oob: ipv4Minimal, want: netip.AddrPortFrom(ipv4Address, 12345)},
		{name: "ipv4 full sockaddr_in", oob: ipv4Full, want: netip.AddrPortFrom(ipv4Address, 12345)},
		{name: "ipv6 minimal 24-byte data", oob: ipv6Minimal, want: netip.AddrPortFrom(ipv6Address, 443)},
		{name: "ipv6 full sockaddr_in6", oob: ipv6Full, want: netip.AddrPortFrom(ipv6Address, 443)},
		{name: "unrelated before ipv4", oob: append(append([]byte(nil), unrelated...), ipv4Minimal...), want: netip.AddrPortFrom(ipv4Address, 12345)},
		{name: "unrelated before ipv6", oob: append(append([]byte(nil), unrelated...), ipv6Minimal...), want: netip.AddrPortFrom(ipv6Address, 443)},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got, err := GetOriginalDestinationFromOOB(testCase.oob)
			if err != nil {
				t.Fatalf("GetOriginalDestinationFromOOB: %v", err)
			}
			if got != testCase.want {
				t.Fatalf("got %v, want %v", got, testCase.want)
			}
		})
	}
}

// ParseSocketControlMessage accepts a header whose Len is self-consistent but
// smaller than the address the IPv4/IPv6 branch reads. Both branches must reject
// that message instead of slicing out of bounds.
func TestGetOriginalDestinationFromOOBRejectsShortMessages(t *testing.T) {
	for _, length := range []int{0, 1, 2, 3, 4, 7} {
		oob := testControlMessage(unix.SOL_IP, unix.IP_RECVORIGDSTADDR, make([]byte, length))
		if got, err := GetOriginalDestinationFromOOB(oob); err == nil {
			t.Fatalf("ipv4 data length %d: got %v, want an explicit length error", length, got)
		}
	}
	for _, length := range []int{0, 1, 2, 4, 8, 16, 23} {
		oob := testControlMessage(unix.SOL_IPV6, unix.IPV6_RECVORIGDSTADDR, make([]byte, length))
		if got, err := GetOriginalDestinationFromOOB(oob); err == nil {
			t.Fatalf("ipv6 data length %d: got %v, want an explicit length error", length, got)
		}
	}
}

func TestGetOriginalDestinationFromOOBMalformedHeader(t *testing.T) {
	tests := [][]byte{
		nil,
		{1, 2, 3},
		make([]byte, unix.CmsgLen(0)-1),
		func() []byte {
			// Len larger than the supplied buffer: ParseSocketControlMessage
			// rejects it before any data slice is exposed.
			oob := testControlMessage(unix.SOL_IP, unix.IP_RECVORIGDSTADDR, make([]byte, 8))
			header := (*unix.Cmsghdr)(unsafe.Pointer(&oob[0]))
			header.Len = uint64(len(oob) + 1)
			return oob
		}(),
	}
	for index, oob := range tests {
		if got, err := GetOriginalDestinationFromOOB(oob); err == nil {
			t.Fatalf("malformed case %d: got %v, want an error", index, got)
		}
	}
}
