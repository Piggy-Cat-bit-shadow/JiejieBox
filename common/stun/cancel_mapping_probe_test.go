package stun

import (
	"context"
	"encoding/binary"
	"net"
	"sync/atomic"
	"testing"
	"time"
)

type mappingCancelServerConfig struct {
	firstDelay time.Duration
	// silentII withholds Mapping Test II responses after answering Binding.
	// silentIII answers Test II with a different mapped port so Test III is
	// sent to the second real UDP socket, whose response is withheld.
	silentII  bool
	silentIII bool
}

type mappingCancelServer struct {
	main   *net.UDPConn
	other  *net.UDPConn
	events chan string
}

func startMappingCancelServer(t *testing.T, config mappingCancelServerConfig) *mappingCancelServer {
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
	events := make(chan string, 128)
	var mainBindings atomic.Int32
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
			if binary.BigEndian.Uint16(buf[2:4]) != 0 {
				continue // this responder only drives Mapping phase cancellation
			}
			count := mainBindings.Add(1)
			switch count {
			case 1:
				events <- "binding"
				if config.firstDelay > 0 {
					time.Sleep(config.firstDelay)
				}
				_, _ = mainConn.WriteToUDP(buildProbeResponse(buf[:n], from, otherPort), from)
			case 2:
				events <- "mappingII"
				if config.silentII || config.silentIII {
					if config.silentIII {
						// Make mapped address2 differ from mapped address1 while
						// still sending from the real main socket. Test III is then
						// directed to the real other socket/port.
						alteredFrom := *from
						alteredFrom.Port++
						_, _ = mainConn.WriteToUDP(buildProbeResponse(buf[:n], &alteredFrom, otherPort), from)
					}
					continue
				}
				_, _ = mainConn.WriteToUDP(buildProbeResponse(buf[:n], from, otherPort), from)
			default:
				events <- "binding-extra"
				_, _ = mainConn.WriteToUDP(buildProbeResponse(buf[:n], from, otherPort), from)
			}
		}
	}()
	go func() {
		buf := make([]byte, 2048)
		for {
			n, from, readErr := otherConn.ReadFromUDP(buf)
			if readErr != nil {
				return
			}
			if n >= headerSize && binary.BigEndian.Uint16(buf[0:2]) == bindingRequest {
				events <- "mappingIII"
				if !config.silentIII {
					// Not used by cancellation tests; keep a valid answer if enabled.
					_, _ = otherConn.WriteToUDP(buildProbeResponse(buf[:n], from, otherPort), from)
				}
			}
		}
	}()
	t.Cleanup(func() {
		_ = mainConn.Close()
		_ = otherConn.Close()
	})
	return &mappingCancelServer{main: mainConn, other: otherConn, events: events}
}

func waitMappingEvent(t *testing.T, server *mappingCancelServer, want string) {
	t.Helper()
	timeout := time.After(4 * time.Second)
	for {
		select {
		case got := <-server.events:
			if got == want {
				return
			}
		case <-timeout:
			t.Fatalf("responder did not receive %s", want)
		}
	}
}

type mappingCancelRunResult struct {
	result *Result
	err    error
}

func runMappingCancelCase(t *testing.T, config mappingCancelServerConfig, events []string) {
	t.Helper()
	const elapsedLimit = 500 * time.Millisecond
	const trials = 4
	var worst time.Duration
	for trial := 0; trial < trials; trial++ {
		server := startMappingCancelServer(t, config)
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan mappingCancelRunResult, 1)
		started := time.Now()
		go func() {
			result, err := Run(Options{Server: server.main.LocalAddr().String(), Context: ctx})
			done <- mappingCancelRunResult{result: result, err: err}
		}()
		for _, event := range events {
			waitMappingEvent(t, server, event)
		}
		canceledAt := time.Now()
		cancel()
		var got mappingCancelRunResult
		select {
		case got = <-done:
		case <-time.After(4 * time.Second):
			t.Fatalf("trial %d: Run did not return after cancel during Mapping wait", trial)
		}
		elapsed := time.Since(canceledAt)
		if elapsed > worst {
			worst = elapsed
		}
		if elapsed > elapsedLimit {
			t.Fatalf("trial %d: cancel during Mapping took %v, want prompt interruption", trial, elapsed)
		}
		if got.err != nil {
			t.Fatalf("trial %d: completed-Binding partial result semantics expected nil error, got %v", trial, got.err)
		}
		if got.result == nil {
			t.Fatalf("trial %d: nil partial result after Mapping cancellation", trial)
		}
		if got.result.ExternalAddr == "" || got.result.LatencyMs < 350 {
			t.Fatalf("trial %d: completed Binding result lost/changed: %+v", trial, got.result)
		}
		if !got.result.NATTypeSupported {
			t.Fatalf("trial %d: NATTypeSupported changed: %+v", trial, got.result)
		}
		if got.result.NATMapping != NATMappingUnknown {
			t.Fatalf("trial %d: canceled Mapping invented classification %v", trial, got.result.NATMapping)
		}
		if got.result.NATFiltering != NATFilteringUnknown {
			t.Fatalf("trial %d: unrun filtering phase has classification %v", trial, got.result.NATFiltering)
		}
		if total := time.Since(started); total < config.firstDelay {
			t.Fatalf("trial %d: total %v shorter than first answer delay", trial, total)
		}
		t.Logf("R242_MAPPING_CANCEL trial=%d elapsed=%v total=%v NATMapping=%v NATFiltering=%v latency_ms=%d", trial, elapsed, time.Since(started), got.result.NATMapping, got.result.NATFiltering, got.result.LatencyMs)
	}
	t.Logf("R242_MAPPING_CANCEL summary trials=%d worst_elapsed=%v", trials, worst)
}

func TestSTUNCancelDuringMappingTestII(t *testing.T) {
	runMappingCancelCase(t, mappingCancelServerConfig{firstDelay: 400 * time.Millisecond, silentII: true}, []string{"binding", "mappingII"})
}

func TestSTUNCancelDuringMappingTestIII(t *testing.T) {
	runMappingCancelCase(t, mappingCancelServerConfig{firstDelay: 400 * time.Millisecond, silentIII: true}, []string{"binding", "mappingII", "mappingIII"})
}
