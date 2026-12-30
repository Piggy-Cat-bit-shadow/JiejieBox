package stun

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"sync"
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

type cancelRunResult struct {
	result *Result
	err    error
}

// legacyWeakFilteringCancelOutcomeAccepted mirrors the original filtering
// assertion: it checked mapping/filtering fields only when a result was present
// and never checked err. It is kept test-only as a negative control so the
// regression that the hardened contract must reject is explicit.
func legacyWeakFilteringCancelOutcomeAccepted(got cancelRunResult) bool {
	_ = got.err
	if got.result != nil {
		if got.result.NATMapping != NATMappingEndpointIndependent {
			return false
		}
		if got.result.NATFiltering != NATFilteringUnknown {
			return false
		}
	}
	return true
}

// validateFilteringCancelOutcome is the hardened result/error contract for a
// cancel during the bounded silent filtering wait. A cancellation is an expected
// partial diagnostic outcome, not an error and not a completed classification:
// the verified mapping and Binding data must survive with no invented filtering.
func validateFilteringCancelOutcome(got cancelRunResult) error {
	if got.err != nil {
		return fmt.Errorf("canceled filtering returned error %v, want nil", got.err)
	}
	if got.result == nil {
		return errors.New("canceled filtering returned nil result, want preserved partial result")
	}
	result := got.result
	if result.NATMapping != NATMappingEndpointIndependent {
		return fmt.Errorf("completed mapping result changed: got %v, want EndpointIndependent", result.NATMapping)
	}
	if result.NATFiltering != NATFilteringUnknown {
		return fmt.Errorf("canceled filtering reported invented classification %v, want Unknown", result.NATFiltering)
	}
	if !result.NATTypeSupported {
		return errors.New("canceled filtering lost supported NAT-type capability")
	}
	if result.ExternalAddr == "" {
		return errors.New("canceled filtering lost completed Binding external address")
	}
	if result.LatencyMs <= 0 {
		return fmt.Errorf("canceled filtering lost completed Binding latency: %d", result.LatencyMs)
	}
	return nil
}

type filteringCancelProgressRecorder struct {
	mu          sync.Mutex
	canceled    bool
	progresses  []Progress
	afterCancel []Progress
}

func (r *filteringCancelProgressRecorder) OnProgress(progress Progress) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.progresses = append(r.progresses, progress)
	if r.canceled {
		r.afterCancel = append(r.afterCancel, progress)
	}
}

func (r *filteringCancelProgressRecorder) markCanceled() {
	r.mu.Lock()
	r.canceled = true
	r.mu.Unlock()
}

func (r *filteringCancelProgressRecorder) snapshot() (progresses []Progress, afterCancel []Progress) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]Progress(nil), r.progresses...), append([]Progress(nil), r.afterCancel...)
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
	recorder := &filteringCancelProgressRecorder{}
	done := make(chan cancelRunResult, 1)
	started := time.Now()
	go func() {
		result, err := Run(Options{Server: server.conn.LocalAddr().String(), Context: ctx, OnProgress: recorder.OnProgress})
		done <- cancelRunResult{result: result, err: err}
	}()
	// Binding and mapping responses arrive; the first CHANGE-REQUEST marks the
	// filtering phase with bounded RTO already at maxRTO.
	waitInflightEvent(t, server, "binding")
	waitInflightEvent(t, server, "binding")
	waitInflightEvent(t, server, "change")
	canceledAt := time.Now()
	recorder.markCanceled()
	cancel()
	var got cancelRunResult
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
	if validationErr := validateFilteringCancelOutcome(got); validationErr != nil {
		t.Fatalf("canceled filtering result contract failed: %v (result=%+v)", validationErr, got.result)
	}
	progresses, afterCancel := recorder.snapshot()
	t.Logf("M16_STUN_CANCEL phase=filtering_worst_rto elapsed=%v result=%+v total=%v progress=%+v after_cancel_progress=%+v", elapsed, got.result, time.Since(started), progresses, afterCancel)
	if len(progresses) == 0 || progresses[len(progresses)-1].Phase != PhaseNATFiltering {
		t.Fatalf("canceled filtering progress ended at %+v, want last phase NATFiltering", progresses)
	}
	for _, progress := range progresses {
		if progress.Phase == PhaseDone {
			t.Fatalf("canceled filtering reported PhaseDone progress: %+v", progresses)
		}
	}
	if len(afterCancel) != 0 {
		t.Fatalf("OnProgress fired after cancel during filtering: %+v", afterCancel)
	}
	completedMappingProgress := false
	for _, progress := range progresses {
		if progress.Phase == PhaseNATMapping && progress.NATMapping == NATMappingEndpointIndependent {
			completedMappingProgress = true
		}
	}
	if !completedMappingProgress {
		t.Fatalf("no completed EndpointIndependent NATMapping progress was reported before filtering cancellation: %+v", progresses)
	}
}

func TestSTUNFilteringCancellationOutcomeAssertionControls(t *testing.T) {
	errUnexpected := errors.New("unexpected error from canceled filtering")
	// Each wrong outcome is accepted by the original weak clause because it
	// either skips field checks on nil result or never inspects err.
	legacyAcceptedWrong := []struct {
		name string
		got  cancelRunResult
	}{
		{name: "nil-result-nil-error", got: cancelRunResult{}},
		{name: "nil-result-with-error", got: cancelRunResult{err: errUnexpected}},
		{name: "plausible-result-with-error", got: cancelRunResult{
			result: &Result{NATMapping: NATMappingEndpointIndependent, NATFiltering: NATFilteringUnknown},
			err:    errUnexpected,
		}},
	}
	for _, testCase := range legacyAcceptedWrong {
		t.Run(testCase.name, func(t *testing.T) {
			if !legacyWeakFilteringCancelOutcomeAccepted(testCase.got) {
				t.Fatalf("control is not an old-weak-assertion acceptance case: %+v", testCase.got)
			}
			if validationErr := validateFilteringCancelOutcome(testCase.got); validationErr == nil {
				t.Fatalf("hardened filtering cancellation contract accepted wrong outcome: %+v", testCase.got)
			} else {
				t.Logf("CONTROL_OLD_WEAK_ACCEPTED_WRONG=%s rejected=%v", testCase.name, validationErr)
			}
		})
	}
	valid := cancelRunResult{result: &Result{
		ExternalAddr:     "192.0.2.1:40000",
		LatencyMs:        400,
		NATMapping:       NATMappingEndpointIndependent,
		NATFiltering:     NATFilteringUnknown,
		NATTypeSupported: true,
	}}
	if validationErr := validateFilteringCancelOutcome(valid); validationErr != nil {
		t.Fatalf("hardened filtering cancellation contract rejected valid partial result: %v", validationErr)
	}
	for _, invalid := range []struct {
		name string
		got  cancelRunResult
	}{
		{name: "mapping-lost", got: cancelRunResult{result: &Result{NATMapping: NATMappingUnknown, NATFiltering: NATFilteringUnknown, NATTypeSupported: true, ExternalAddr: "192.0.2.1:40000", LatencyMs: 400}}},
		{name: "invented-filtering", got: cancelRunResult{result: &Result{NATMapping: NATMappingEndpointIndependent, NATFiltering: NATFilteringEndpointIndependent, NATTypeSupported: true, ExternalAddr: "192.0.2.1:40000", LatencyMs: 400}}},
		{name: "unsupported-lost", got: cancelRunResult{result: &Result{NATMapping: NATMappingEndpointIndependent, NATFiltering: NATFilteringUnknown, ExternalAddr: "192.0.2.1:40000", LatencyMs: 400}}},
	} {
		t.Run(invalid.name, func(t *testing.T) {
			if validationErr := validateFilteringCancelOutcome(invalid.got); validationErr == nil {
				t.Fatalf("hardened filtering cancellation contract accepted invalid result: %+v", invalid.got.result)
			}
		})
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
