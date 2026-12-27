package stun

import (
	"context"
	"encoding/binary"
	"net"
	"sync/atomic"
	"testing"
	"time"
)

// Loopback responder used by the response-budget probes below.
//
// It answers Binding requests with a Binding Success carrying
// XOR-MAPPED-ADDRESS (the source it saw) and OTHER-ADDRESS (the main socket's
// loopback address and the other socket's port). Requests with a CHANGE-REQUEST
// attribute are either answered from the other socket (a full-cone-like
// answer) or ignored (the expected silence of an address/port-restricted NAT).
type probeServerConfig struct {
	firstDelay       time.Duration
	restDelay        time.Duration
	silentChange     bool
	dropFirstBinding int
	dropFirstChange  int
}

func startProbeServer(t *testing.T, config probeServerConfig) *net.UDPConn {
	t.Helper()
	mainConn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	otherConn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		_ = mainConn.Close()
		t.Fatal(err)
	}
	otherPort := uint16(otherConn.LocalAddr().(*net.UDPAddr).Port)
	var bindingServed atomic.Int32
	var changeServed atomic.Int32
	go func() {
		buf := make([]byte, 2048)
		for {
			n, from, readErr := mainConn.ReadFromUDP(buf)
			if readErr != nil {
				return
			}
			if n < headerSize || binary.BigEndian.Uint16(buf[0:2]) != bindingRequest {
				continue
			}
			hasChangeRequest := binary.BigEndian.Uint16(buf[2:4]) != 0
			response := buildProbeResponse(buf[:n], from, otherPort)
			if hasChangeRequest {
				served := int(changeServed.Add(1))
				if config.silentChange || served <= config.dropFirstChange {
					continue
				}
				_, _ = otherConn.WriteToUDP(response, from)
				continue
			}
			served := int(bindingServed.Add(1))
			if served <= config.dropFirstBinding {
				continue
			}
			if served == config.dropFirstBinding+1 {
				if config.firstDelay > 0 {
					time.Sleep(config.firstDelay)
				}
			} else if config.restDelay > 0 {
				time.Sleep(config.restDelay)
			}
			_, _ = mainConn.WriteToUDP(response, from)
		}
	}()
	t.Cleanup(func() {
		_ = mainConn.Close()
		_ = otherConn.Close()
	})
	return mainConn
}

func buildProbeResponse(request []byte, from *net.UDPAddr, otherPort uint16) []byte {
	response := make([]byte, headerSize+12+12)
	binary.BigEndian.PutUint16(response[0:2], bindingSuccessResponse)
	binary.BigEndian.PutUint16(response[2:4], 24)
	copy(response[4:20], request[4:20])

	xor := response[headerSize:]
	binary.BigEndian.PutUint16(xor[0:2], attrXORMappedAddress)
	binary.BigEndian.PutUint16(xor[2:4], 8)
	xor[5] = familyIPv4
	binary.BigEndian.PutUint16(xor[6:8], uint16(from.Port)^uint16(magicCookie>>16))
	binary.BigEndian.PutUint32(xor[8:12], binary.BigEndian.Uint32(from.IP.To4())^magicCookie)

	other := response[headerSize+12:]
	binary.BigEndian.PutUint16(other[0:2], attrOtherAddress)
	binary.BigEndian.PutUint16(other[2:4], 8)
	other[5] = familyIPv4
	binary.BigEndian.PutUint16(other[6:8], otherPort)
	copy(other[8:12], net.IPv4(127, 0, 0, 1).To4())
	return response
}

func runProbe(t *testing.T, server *net.UDPConn) (*Result, time.Duration, error) {
	t.Helper()
	started := time.Now()
	result, err := Run(Options{Server: server.LocalAddr().String()})
	return result, time.Since(started), err
}

// Normal warm chain: every answer is immediate, CHANGE-REQUEST stays silent.
// Binding latency is small, so the current RTO is already minRTO and the two
// expected-silent filtering steps cost 2*7*250ms. This must not change.
func TestSTUNBudgetNormalWarmChain(t *testing.T) {
	server := startProbeServer(t, probeServerConfig{silentChange: true})
	result, elapsed, err := runProbe(t, server)
	if err != nil {
		t.Fatal(err)
	}
	if !result.NATTypeSupported || result.NATMapping != NATMappingEndpointIndependent {
		t.Fatalf("mapping = %v, supported = %v", result.NATMapping, result.NATTypeSupported)
	}
	if result.NATFiltering != NATFilteringAddressAndPortDependent {
		t.Fatalf("filtering = %v", result.NATFiltering)
	}
	if elapsed > 5*time.Second {
		t.Fatalf("warm chain took %v", elapsed)
	}
	t.Logf("elapsed=%v latency=%dms mapping=%v filtering=%v", elapsed, result.LatencyMs, result.NATMapping, result.NATFiltering)
}

// All answers arrive at once, including the CHANGE-REQUEST answer from the
// other address: this is the shape of an endpoint-independent NAT.
func TestSTUNBudgetWarmFilteringAnswer(t *testing.T) {
	server := startProbeServer(t, probeServerConfig{})
	result, elapsed, err := runProbe(t, server)
	if err != nil {
		t.Fatal(err)
	}
	if result.NATFiltering != NATFilteringEndpointIndependent {
		t.Fatalf("filtering = %v", result.NATFiltering)
	}
	if elapsed > time.Second {
		t.Fatalf("warm filtering answer took %v", elapsed)
	}
	t.Logf("elapsed=%v latency=%dms filtering=%v", elapsed, result.LatencyMs, result.NATFiltering)
}

// A slow first answer (a cold proxy handshake in production) must not inflate
// the expected-silent filtering budget: the mapping test already ran on the
// warm path. Threshold 8s: the mapped warm path is ~0.4s+3.5s, while 3x the
// first latency makes the two filtering steps alone wait 16.8s.
func TestSTUNBudgetSlowFirstResponse(t *testing.T) {
	const firstDelay = 400 * time.Millisecond
	server := startProbeServer(t, probeServerConfig{firstDelay: firstDelay, silentChange: true})
	result, elapsed, err := runProbe(t, server)
	if err != nil {
		t.Fatal(err)
	}
	if !result.NATTypeSupported || result.NATMapping != NATMappingEndpointIndependent {
		t.Fatalf("mapping = %v, supported = %v", result.NATMapping, result.NATTypeSupported)
	}
	if result.NATFiltering != NATFilteringAddressAndPortDependent {
		t.Fatalf("filtering = %v", result.NATFiltering)
	}
	if result.LatencyMs < int32(firstDelay.Milliseconds()) {
		t.Fatalf("latency = %d ms, want >= %d", result.LatencyMs, firstDelay.Milliseconds())
	}
	if elapsed > 8*time.Second {
		t.Fatalf("slow first response inflated the wait to %v", elapsed)
	}
	t.Logf("elapsed=%v latency=%dms mapping=%v filtering=%v", elapsed, result.LatencyMs, result.NATMapping, result.NATFiltering)
}

// The cap: first answer 450ms, warm mapping answer 450ms too, filtering
// silent. 3*450ms=1.35s would wait 18.9s across the two filtering steps;
// with the 1s cap, 14s. Threshold 17s separates the two.
func TestSTUNBudgetSlowWarmMappingIsCapped(t *testing.T) {
	const delay = 450 * time.Millisecond
	server := startProbeServer(t, probeServerConfig{firstDelay: delay, restDelay: delay, silentChange: true})
	result, elapsed, err := runProbe(t, server)
	if err != nil {
		t.Fatal(err)
	}
	if result.NATMapping != NATMappingEndpointIndependent || result.NATFiltering != NATFilteringAddressAndPortDependent {
		t.Fatalf("mapping = %v filtering = %v", result.NATMapping, result.NATFiltering)
	}
	if elapsed > 17*time.Second {
		t.Fatalf("silent filtering waits %v, want a bounded budget", elapsed)
	}
	t.Logf("elapsed=%v latency=%dms", elapsed, result.LatencyMs)
}

// Retransmission must stay: with the first Binding request dropped, the second
// attempt after 500ms answers. With two dropped, the 500ms+1000ms backoff is
// visible. Both end with the same NAT result.
func TestSTUNBudgetBindingLossStillRetransmits(t *testing.T) {
	for _, testCase := range []struct {
		name    string
		drop    int
		maxWait time.Duration
	}{
		{"one_loss", 1, 2 * time.Second},
		{"two_losses", 2, 3 * time.Second},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			server := startProbeServer(t, probeServerConfig{dropFirstBinding: testCase.drop})
			result, elapsed, err := runProbe(t, server)
			if err != nil {
				t.Fatal(err)
			}
			if result.NATMapping != NATMappingEndpointIndependent || result.NATFiltering != NATFilteringEndpointIndependent {
				t.Fatalf("mapping = %v filtering = %v", result.NATMapping, result.NATFiltering)
			}
			if elapsed > testCase.maxWait {
				t.Fatalf("retransmit took %v, want <= %v", elapsed, testCase.maxWait)
			}
			t.Logf("dropped=%d elapsed=%v latency=%dms", testCase.drop, elapsed, result.LatencyMs)
		})
	}
}

func TestSTUNBudgetBindingAllLostTimesOut(t *testing.T) {
	server := startProbeServer(t, probeServerConfig{dropFirstBinding: 3})
	_, elapsed, err := runProbe(t, server)
	if err == nil {
		t.Fatal("want an error when all three Binding attempts are lost")
	}
	if elapsed < 3*time.Second || elapsed > 5*time.Second {
		t.Fatalf("binding failure after %v, want about 3.5s", elapsed)
	}
	t.Logf("elapsed=%v err=%v", elapsed, err)
}

// A lost CHANGE-REQUEST is answered after the RTO retransmission; the warm
// path must still recover instead of reporting the wrong filtering type.
func TestSTUNBudgetFilteringLossStillRetransmits(t *testing.T) {
	server := startProbeServer(t, probeServerConfig{dropFirstChange: 1})
	result, elapsed, err := runProbe(t, server)
	if err != nil {
		t.Fatal(err)
	}
	if result.NATFiltering != NATFilteringEndpointIndependent {
		t.Fatalf("filtering = %v", result.NATFiltering)
	}
	if elapsed > time.Second {
		t.Fatalf("filtering retransmit took %v", elapsed)
	}
	t.Logf("elapsed=%v latency=%dms", elapsed, result.LatencyMs)
}

// A cancelled context must still finish without starting the STUN exchange.
func TestSTUNBudgetCancelBeforeStart(t *testing.T) {
	server := startProbeServer(t, probeServerConfig{silentChange: true})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	started := time.Now()
	_, err := Run(Options{Server: server.LocalAddr().String(), Context: ctx})
	if err == nil {
		t.Fatal("want context.Canceled")
	}
	if elapsed := time.Since(started); elapsed > 100*time.Millisecond {
		t.Fatalf("cancelled run took %v", elapsed)
	}
}
