package testport

import (
	"errors"
	"io"
	"net"
	"testing"
)

type ioCloser = io.Closer

// TestTheOldNumberHandoffFailsWhenTheIPv4HalfIsHeld is the RED counterexample.
//
// The current hysteria2/tuic fixtures bind udp6 [::1]:0, take the number, and
// then expect udp4 127.0.0.1:<that number> to be free. A UDP6 socket on ::1
// owns nothing in the IPv4 namespace, so an IPv4 socket can hold that number
// at the same time - and then the second bind fails exactly as the macOS CI
// reported. This is deterministic, not a race: only the owner of the number in
// the *second* family matters.
func TestTheOldNumberHandoffFailsWhenTheIPv4HalfIsHeld(t *testing.T) {
	// Another test/process owns the IPv4 side of a number.
	ipv4Holder, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatalf("bind the IPv4 holder: %v", err)
	}
	defer ipv4Holder.Close()
	port := ipv4Holder.LocalAddr().(*net.UDPAddr).Port

	// The old fixture's udp6 allocation: it SUCCEEDS on the same number.
	ipv6Server, err := net.ListenUDP("udp6", &net.UDPAddr{IP: net.IPv6loopback, Port: port})
	if err != nil {
		t.Fatalf("udp6 must bind the number the IPv4 holder owns; got %v", err)
	}
	defer ipv6Server.Close()

	// The old fixture's second bind (family_blackhole_test.go:100).
	if blackhole, bindErr := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port}); bindErr == nil {
		blackhole.Close()
		t.Fatalf("udp4 127.0.0.1:%d bound while another udp4 socket holds it; the red counterexample is invalid", port)
	}

	// The tuple is not (number, transport): it is (number, transport, address).
	// The same number is legal on ::1, and held on 127.0.0.1.
	t.Logf("confirmed: udp6 [::1]:%d bound while udp4 127.0.0.1:%d was held", port, port)
}

// TestPairHoldsBothHalves is the GREEN property: the helper returns two live
// sockets on one number, and while the pair is held neither half is available
// to anyone else.
func TestPairHoldsBothHalves(t *testing.T) {
	first, second, port := mustUDPPair(t)
	defer first.Close()
	defer second.Close()

	if port <= 0 {
		t.Fatal("no port")
	}
	if got := first.LocalAddr().(*net.UDPAddr).Port; got != port {
		t.Fatalf("first half port %d, want %d", got, port)
	}
	if got := second.LocalAddr().(*net.UDPAddr).Port; got != port {
		t.Fatalf("second half port %d, want %d", got, port)
	}
	if _, err := net.ListenUDP("udp6", &net.UDPAddr{IP: net.IPv6loopback, Port: port}); err == nil {
		t.Fatalf("a third udp6 bind of %d succeeded while the pair is held", port)
	}
	if _, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port}); err == nil {
		t.Fatalf("a third udp4 bind of %d succeeded while the pair is held", port)
	}
}

// TestPairSkipsACandidateHeldInTheOtherFamily is the GREEN negative control:
// with the first candidate's IPv4 half already held, ListenPairFrom must skip
// it and return a different number where both halves are actually bound.
func TestPairSkipsACandidateHeldInTheOtherFamily(t *testing.T) {
	held := findFreeCandidate(t)
	holder, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: held})
	if err != nil {
		t.Fatalf("hold candidate %d: %v", held, err)
	}
	defer holder.Close()

	pair, err := ListenPairFrom(ListenUDP6(net.IPv6loopback), ListenUDP4(net.IPv4(127, 0, 0, 1)), held-CandidateFirst, 8)
	if err != nil {
		t.Fatalf("ListenPairFrom with candidate %d held: %v", held, err)
	}
	defer pair.Close()
	if pair.Port == held {
		t.Fatalf("helper returned the held candidate %d", held)
	}
	if _, ok := pair.First.(*net.UDPConn); !ok {
		t.Fatal("first half is not a UDP socket")
	}
}

// TestPairNeverLeaksAPartiallyBoundCandidate closes the first half whenever the
// second bind fails. The recording binder keeps every socket it creates, so the
// test can prove each one was closed without racing the port table.
func TestPairNeverLeaksAPartiallyBoundCandidate(t *testing.T) {
	var created []*net.UDPConn
	first := func(port int) (ioCloser, error) {
		conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port})
		if err != nil {
			return nil, err
		}
		created = append(created, conn)
		return conn, nil
	}
	second := func(int) (ioCloser, error) {
		return nil, errors.New("second half always refused")
	}
	if _, err := ListenPairFrom(first, second, 0, 3); err == nil {
		t.Fatal("ListenPairFrom must report exhaustion")
	}
	if len(created) != 3 {
		t.Fatalf("created %d first halves, want 3", len(created))
	}
	for index, conn := range created {
		var buffer [1]byte
		if _, err := conn.Read(buffer[:]); !errors.Is(err, net.ErrClosed) {
			t.Fatalf("first half %d was not closed: Read error = %v", index, err)
		}
	}
}

// TestPairCoversTCP4AndTCP6 pins the other pairing the helper must support.
func TestPairCoversTCP4AndTCP6(t *testing.T) {
	first, second, port, err := ListenTCPPair(ListenTCP6(net.IPv6loopback), ListenTCP4(net.IPv4(127, 0, 0, 1)))
	if err != nil {
		t.Fatalf("TCP pair: %v", err)
	}
	defer first.Close()
	defer second.Close()
	if got := first.Addr().(*net.TCPAddr).Port; got != port {
		t.Fatalf("TCP6 half port %d, want %d", got, port)
	}
	if got := second.Addr().(*net.TCPAddr).Port; got != port {
		t.Fatalf("TCP4 half port %d, want %d", got, port)
	}
	if listener, err := net.Listen("tcp6", net.JoinHostPort("::1", itoa(port))); err == nil {
		listener.Close()
		t.Fatalf("a third tcp6 bind of %d succeeded while the pair is held", port)
	}
	if listener, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", itoa(port))); err == nil {
		listener.Close()
		t.Fatalf("a third tcp4 bind of %d succeeded while the pair is held", port)
	}
}

// TestPairCoversUDPThenTCP is the mieru shape: a UDP port and a TCP port with
// one number. The pair is returned live; ProbePort releases it for a subject
// that binds later (documented residual window).
func TestPairCoversUDPThenTCP(t *testing.T) {
	tcpPort, err := ProbePort(ListenUDP4(net.IPv4(127, 0, 0, 1)), ListenTCP4(net.IPv4(127, 0, 0, 1)))
	if err != nil {
		t.Fatalf("UDP/TCP probe: %v", err)
	}
	udpConn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: tcpPort})
	if err != nil {
		t.Fatalf("probe returned %d but udp4 did not bind: %v", tcpPort, err)
	}
	udpConn.Close()
	tcpListener, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", itoa(tcpPort)))
	if err != nil {
		t.Fatalf("probe returned %d but tcp4 did not bind: %v", tcpPort, err)
	}
	tcpListener.Close()
}

func mustUDPPair(t *testing.T) (first, second *net.UDPConn, port int) {
	t.Helper()
	first, second, port, err := ListenUDPPair(ListenUDP6(net.IPv6loopback), ListenUDP4(net.IPv4(127, 0, 0, 1)))
	if err != nil {
		t.Fatalf("UDP family pair: %v", err)
	}
	return first, second, port
}

func findFreeCandidate(t *testing.T) int {
	t.Helper()
	for port := CandidateFirst + 100; port < CandidateFirst+200; port++ {
		conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port})
		if err != nil {
			continue
		}
		conn.Close()
		return port
	}
	t.Fatal("no free candidate to hold")
	return 0
}

func itoa(port int) string {
	if port == 0 {
		return "0"
	}
	var digits [6]byte
	index := len(digits)
	value := port
	for value > 0 {
		index--
		digits[index] = byte('0' + value%10)
		value /= 10
	}
	return string(digits[index:])
}
