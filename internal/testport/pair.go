// Package testport binds two sockets that must share one port number.
//
// The only safe way to obtain such a pair is to bind BOTH halves while the
// first one is still held: a port number that is free in one address family or
// one transport says nothing about the other, and once a number has been
// released another test (or the kernel's own allocator) can take it.
//
// Candidate numbers come from a fixed registered range below both the Windows
// (49152+) and the Linux (32768+) ephemeral ranges, so the OS ephemeral
// allocator never walks the same numbers. Each candidate is verified by an
// actual bind of both halves; the first half stays open while the second
// binds, and only a candidate where BOTH binds succeeded is returned. A
// partially bound candidate is closed before moving on, so no socket leaks.
// The scan is bounded and reports the last bind error, so a host-wide port
// problem fails loudly instead of degrading into a skip.
package testport

import (
	"fmt"
	"io"
	"net"
	"sync/atomic"
	"time"
)

const (
	// CandidateFirst is the first candidate number of the fixed range.
	CandidateFirst = 20000
	// CandidateSpan is how many consecutive numbers the range covers.
	CandidateSpan = 12000
	// CandidateTries bounds the scan; a registered range below the ephemeral
	// floors is free of the Windows per-transport exclusion bands, so a hit is
	// expected within the first few candidates.
	CandidateTries = 256
)

// Bind binds ONE socket on the given port number, or returns an error. The
// returned socket must own the number only in the family/transport it names.
type Bind func(port int) (io.Closer, error)

// ListenUDP binds a UDP socket on ip:port.
func ListenUDP4(ip net.IP) Bind {
	return func(port int) (io.Closer, error) {
		conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: ip, Port: port})
		if err != nil {
			return nil, err
		}
		return conn, nil
	}
}

// ListenUDP6 binds an IPv6 UDP socket on ip:port.
func ListenUDP6(ip net.IP) Bind {
	return func(port int) (io.Closer, error) {
		conn, err := net.ListenUDP("udp6", &net.UDPAddr{IP: ip, Port: port})
		if err != nil {
			return nil, err
		}
		return conn, nil
	}
}

// ListenTCP binds a TCP listener on ip:port.
func ListenTCP4(ip net.IP) Bind {
	return func(port int) (io.Closer, error) {
		listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: ip, Port: port})
		if err != nil {
			return nil, err
		}
		return listener, nil
	}
}

// ListenTCP6 binds an IPv6 TCP listener on ip:port.
func ListenTCP6(ip net.IP) Bind {
	return func(port int) (io.Closer, error) {
		listener, err := net.ListenTCP("tcp6", &net.TCPAddr{IP: ip, Port: port})
		if err != nil {
			return nil, err
		}
		return listener, nil
	}
}

// Pair is two live sockets sharing one port number.
type Pair struct {
	First  io.Closer
	Second io.Closer
	Port   int
}

// Close closes both halves; it is safe to call after the caller has already
// closed one of them.
func (p Pair) Close() {
	if p.First != nil {
		_ = p.First.Close()
	}
	if p.Second != nil {
		_ = p.Second.Close()
	}
}

var cursor atomic.Uint32

func nextStart() int {
	return int((uint64(time.Now().UnixNano()) + uint64(cursor.Add(1))*7919) % uint64(CandidateSpan))
}

// ListenPair walks up to CandidateTries candidates starting at a per-call
// offset and returns the first number for which BOTH binds succeed. The first
// socket is held while the second binds; a candidate whose second bind fails
// is closed and skipped.
func ListenPair(first, second Bind) (Pair, error) {
	return ListenPairFrom(first, second, nextStart(), CandidateTries)
}

// ListenPairFrom is ListenPair with an explicit start offset (0..CandidateSpan-1)
// and attempt budget. Tests use it to force a candidate that is known to be
// occupied.
func ListenPairFrom(first, second Bind, start, attempts int) (Pair, error) {
	if attempts <= 0 || attempts > CandidateSpan {
		attempts = CandidateTries
	}
	start = ((start % CandidateSpan) + CandidateSpan) % CandidateSpan
	var lastErr error
	for attempt := 0; attempt < attempts; attempt++ {
		port := CandidateFirst + (start+attempt)%CandidateSpan
		firstSocket, err := first(port)
		if err != nil {
			lastErr = fmt.Errorf("bind first half on %d: %w", port, err)
			continue
		}
		secondSocket, err := second(port)
		if err != nil {
			lastErr = fmt.Errorf("bind second half on %d: %w", port, err)
			if secondSocket != nil {
				_ = secondSocket.Close()
			}
			_ = firstSocket.Close()
			continue
		}
		return Pair{First: firstSocket, Second: secondSocket, Port: port}, nil
	}
	return Pair{}, fmt.Errorf("no port number in %d-%d could be bound by both halves after %d candidates (last error: %w)",
		CandidateFirst, CandidateFirst+CandidateSpan-1, attempts, lastErr)
}

// ListenUDPPair is ListenPair for two UDP halves, returning concrete sockets.
func ListenUDPPair(first, second Bind) (firstConn, secondConn *net.UDPConn, port int, err error) {
	pair, err := ListenPair(first, second)
	if err != nil {
		return nil, nil, 0, err
	}
	firstConn, firstOK := pair.First.(*net.UDPConn)
	secondConn, secondOK := pair.Second.(*net.UDPConn)
	if !firstOK || !secondOK {
		pair.Close()
		return nil, nil, 0, fmt.Errorf("ListenUDPPair: bind constructors did not return *net.UDPConn")
	}
	return firstConn, secondConn, pair.Port, nil
}

// ListenTCPPair is ListenPair for two TCP halves, returning concrete listeners.
func ListenTCPPair(first, second Bind) (firstListener, secondListener net.Listener, port int, err error) {
	pair, err := ListenPair(first, second)
	if err != nil {
		return nil, nil, 0, err
	}
	firstListener, firstOK := pair.First.(net.Listener)
	secondListener, secondOK := pair.Second.(net.Listener)
	if !firstOK || !secondOK {
		pair.Close()
		return nil, nil, 0, fmt.Errorf("ListenTCPPair: bind constructors did not return net.Listener")
	}
	return firstListener, secondListener, pair.Port, nil
}

// ProbePort verifies that both halves can bind one number, then releases both
// and returns the number for a subject that binds later. Callers that can keep
// the sockets must use ListenPair instead: the release/re-bind window in
// ProbePort is real, just as it is in mieru's probeLoopbackPort.
func ProbePort(first, second Bind) (int, error) {
	pair, err := ListenPair(first, second)
	if err != nil {
		return 0, err
	}
	port := pair.Port
	pair.Close()
	return port, nil
}
