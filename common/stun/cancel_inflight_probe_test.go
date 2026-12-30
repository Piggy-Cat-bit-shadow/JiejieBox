package stun

import (
	"context"
	"encoding/binary"
	"errors"
	"net"
	"testing"
	"time"
)

// Real UDP loopback responder which can hold specific responses and signals when
// a Binding or CHANGE-REQUEST reaches the server. No fake clock.
type inflightCancelConfig struct {
	firstDelay     time.Duration
	restDelay      time.Duration
	silentBinding  bool
	silentChange   bool
	bindingNoOther bool
}

type inflightCancelServer struct {
	conn   *net.UDPConn
	events chan string
}

func startInflightCancelServer(t *testing.T, config inflightCancelConfig) *inflightCancelServer {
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
	go func() {
		buf := make([]byte, 2048)
		served := 0
		for {
			n, from, readErr := mainConn.ReadFromUDP(buf)
			if readErr != nil {
				return
			}
			if n < headerSize || binary.BigEndian.Uint16(buf[0:2]) != bindingRequest {
				continue
			}
			served++
			change := binary.BigEndian.Uint16(buf[2:4]) != 0
			if change {
				events <- "change"
				if config.silentChange {
					continue
				}
				_, _ = otherConn.WriteToUDP(buildProbeResponse(buf[:n], from, otherPort), from)
				continue
			}
			events <- "binding"
			if config.silentBinding {
				continue
			}
			delay := config.restDelay
			if served == 1 {
				delay = config.firstDelay
			}
			if delay > 0 {
				time.Sleep(delay)
			}
			response := buildProbeResponse(buf[:n], from, otherPort)
			if config.bindingNoOther {
				response = response[:headerSize+12]
				binary.BigEndian.PutUint16(response[2:4], 12)
			}
			_, _ = mainConn.WriteToUDP(response, from)
		}
	}()
	t.Cleanup(func() {
		_ = mainConn.Close()
		_ = otherConn.Close()
	})
	return &inflightCancelServer{conn: mainConn, events: events}
}

func waitInflightEvent(t *testing.T, server *inflightCancelServer, want string) {
	t.Helper()
	timeout := time.After(3 * time.Second)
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

func TestSTUNCancelDuringInitialBindingWait(t *testing.T) {
	server := startInflightCancelServer(t, inflightCancelConfig{silentBinding: true})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { _, err := Run(Options{Server: server.conn.LocalAddr().String(), Context: ctx}); done <- err }()
	waitInflightEvent(t, server, "binding")
	canceledAt := time.Now()
	cancel()
	var err error
	select {
	case err = <-done:
	case <-time.After(8 * time.Second):
		t.Fatal("Run did not return after cancel during initial Binding wait")
	}
	elapsed := time.Since(canceledAt)
	t.Logf("M16_STUN_CANCEL phase=binding elapsed=%v err=%v", elapsed, err)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel during binding returned %v, want context.Canceled", err)
	}
	if elapsed > 400*time.Millisecond {
		t.Fatalf("cancel during binding took %v; expected prompt interruption, not RTO wait", elapsed)
	}
}

func TestSTUNCancelDuringSilentFilteringAtWorstRTO(t *testing.T) {
	// A 400ms first/warm latency makes responseTimeout hit the published 1s
	// cap. The silent CHANGE-REQUEST normally waits 1s+2s+4s=7s per filtering
	// step; with cancellation it must return promptly instead of finishing a
	// bounded RTO step (or the second silent step).
	server := startInflightCancelServer(t, inflightCancelConfig{
		firstDelay: 400 * time.Millisecond, restDelay: 400 * time.Millisecond, silentChange: true,
	})
	ctx, cancel := context.WithCancel(context.Background())
	type runResult struct {
		result *Result
		err    error
	}
	done := make(chan runResult, 1)
	started := time.Now()
	go func() {
		result, err := Run(Options{Server: server.conn.LocalAddr().String(), Context: ctx})
		done <- runResult{result: result, err: err}
	}()
	// Binding and mapping responses arrive; the first CHANGE-REQUEST marks the
	// filtering phase with bounded RTO already at maxRTO.
	waitInflightEvent(t, server, "binding")
	waitInflightEvent(t, server, "binding")
	waitInflightEvent(t, server, "change")
	canceledAt := time.Now()
	cancel()
	var got runResult
	select {
	case got = <-done:
	case <-time.After(20 * time.Second):
		t.Fatal("Run did not return after cancel during silent filtering wait")
	}
	elapsed := time.Since(canceledAt)
	t.Logf("M16_STUN_CANCEL phase=filtering_worst_rto elapsed=%v err=%v result=%+v total=%v", elapsed, got.err, got.result, time.Since(started))
	if elapsed > 500*time.Millisecond {
		t.Fatalf("cancel during worst-RTO silent filtering took %v; expected prompt interruption", elapsed)
	}
	if got.result != nil {
		if got.result.NATMapping != NATMappingEndpointIndependent {
			t.Fatalf("completed mapping result changed: %v", got.result.NATMapping)
		}
		if got.result.NATFiltering != NATFilteringUnknown {
			t.Fatalf("cancelled filtering reported invented result %v", got.result.NATFiltering)
		}
	}
}

func TestSTUNCompletedBindingUnaffectedByLaterCancel(t *testing.T) {
	// Responder gives only XOR-MAPPED-ADDRESS, so Binding completes and Run
	// returns before NAT mapping/filtering. Cancelling afterwards must not alter
	// the already completed result or its latency sample.
	server := startInflightCancelServer(t, inflightCancelConfig{bindingNoOther: true})
	ctx, cancel := context.WithCancel(context.Background())
	result, err := Run(Options{Server: server.conn.LocalAddr().String(), Context: ctx})
	if err != nil {
		t.Fatalf("completed Binding failed: %v", err)
	}
	if result == nil || result.ExternalAddr == "" || result.NATTypeSupported {
		t.Fatalf("unexpected completed Binding result: %+v", result)
	}
	latency := result.LatencyMs
	cancel()
	if result.ExternalAddr == "" || result.LatencyMs != latency || result.NATTypeSupported {
		t.Fatalf("cancelling after completion altered result: %+v", result)
	}
	t.Logf("M16_STUN_CANCEL control=completed_binding external=%s latency_ms=%d", result.ExternalAddr, latency)
}
