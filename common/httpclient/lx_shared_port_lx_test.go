package httpclient

// A shared loopback port for the HTTP/3 fixtures, chosen so that the host's PER-PROTOCOL port
// exclusions cannot exhaust the retry budget.
//
// # The failure this replaces
//
// Three fixtures (the dual server here, the relay in h3_broken_probe_test.go, and the two-listener
// stand) need a TCP listener and a UDP socket on the SAME loopback port, because the client dials one
// host:port and the transport decides between TCP and UDP itself. The natural implementation asks the
// OS for a TCP ephemeral port on 127.0.0.1:0 and then binds UDP to that number:
//
//	TestA_F07_ProbeOnStaleEntryReportsNotSent: could not bind TCP and UDP to the same loopback port
//	after 200 attempts ... udp 127.0.0.1:54629: bind: An attempt was made to access a socket in a way
//	forbidden by its access permissions.
//
// The OS hands out TCP ephemeral ports SEQUENTIALLY, and Windows keeps separate exclusion lists per
// protocol (Hyper-V / WSL / Docker reserve UDP ranges). Once the TCP allocator is parked inside a
// UDP-excluded block, every retry asks for the next port of that same block. On the host that failed
// above the UDP exclusions include 54405-55204 - eight hundred contiguous ports, four times the retry
// budget - so the fixture cannot succeed until some other part of the suite moves the allocator.
//
// # What this does instead
//
// Half the attempts still take the OS-assigned port (it is the cheapest and it normally works). The
// other half asks for a port from the REGISTERED range, which the ephemeral allocator never walks, so
// a parked allocator cannot trap the loop. A port in that range is only used when both binds succeed,
// and a collision with a real service simply costs one attempt.

import (
	"fmt"
	"math/rand"
	"net"
	"strconv"
)

const (
	// lxRegisteredPortLow and lxRegisteredPortHigh bracket the registered range the random arm draws
	// from. Below the Windows dynamic range (49152+) and above the privileged range, so neither the
	// ephemeral allocator nor a system service is likely to be there.
	lxRegisteredPortLow  = 20000
	lxRegisteredPortHigh = 49000
)

// lxSharedPortStrategy reports how attempt should obtain its candidate port: 0 from the OS ephemeral
// pool, 1 from the registered range. It is a function so the retry PLAN can be tested against a
// simulated allocator parked inside an exclusion block, instead of depending on this host's state.
func lxSharedPortStrategy(attempt int) int {
	if attempt%2 == 0 {
		return 0
	}
	return 1
}

// lxRegisteredCandidate returns the port the random arm tries for an attempt. Deterministic in the
// attempt so the plan test can replay it; the real bind still validates the port.
func lxRegisteredCandidate(attempt int) int {
	span := lxRegisteredPortHigh - lxRegisteredPortLow
	return lxRegisteredPortLow + (attempt*7919+rand.Intn(span))%span
}

// bindSharedLoopbackUDPAndTCP returns a TCP listener and a UDP socket on one loopback port.
//
// On failure it returns every bind error it collected, because the difference between a transient
// collision and a host-wide exclusion is exactly what an error message has to carry.
func bindSharedLoopbackUDPAndTCP(attempts int) (net.Listener, *net.UDPConn, []string) {
	failures := make([]string, 0, 4)
	for attempt := 0; attempt < attempts; attempt++ {
		var (
			listener net.Listener
			port     int
			err      error
		)
		switch lxSharedPortStrategy(attempt) {
		case 0:
			listener, err = net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				failures = append(failures, fmt.Sprintf("attempt %d: tcp 127.0.0.1:0: %v", attempt, err))
				continue
			}
			port = listener.Addr().(*net.TCPAddr).Port
		default:
			port = lxRegisteredCandidate(attempt)
			listener, err = net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
			if err != nil {
				failures = append(failures, fmt.Sprintf("attempt %d: tcp 127.0.0.1:%d: %v", attempt, port, err))
				continue
			}
		}
		packetConn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port})
		if err != nil {
			failures = append(failures, fmt.Sprintf("attempt %d: udp 127.0.0.1:%d: %v", attempt, port, err))
			_ = listener.Close()
			continue
		}
		return listener, packetConn, failures
	}
	return nil, nil, failures
}
