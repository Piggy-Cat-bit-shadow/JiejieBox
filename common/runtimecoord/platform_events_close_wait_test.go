package runtimecoord_test

import (
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/runtimecoord"
)

type blockingCloseTarget struct {
	entered chan struct{}
	release chan struct{}
}

func (b *blockingCloseTarget) TrimMemory(runtimecoord.TrimLevel) {
	close(b.entered)
	<-b.release
}
func (b *blockingCloseTarget) ReleaseMemory(runtimecoord.TrimLevel) {}
func (b *blockingCloseTarget) DevicePause()                         {}
func (b *blockingCloseTarget) DeviceWake()                          {}

// A concurrent Close must share the first closer's in-flight drain barrier. Returning early let a
// lifecycle teardown finish while a target call was still inside a resource owner.
func TestAConcurrentCloseWaitsForTheFirstClosersInFlightDrain(t *testing.T) {
	target := &blockingCloseTarget{entered: make(chan struct{}), release: make(chan struct{})}
	events := runtimecoord.NewPlatformEvents(target)
	trimDone := make(chan struct{})
	go func() {
		events.MemoryTrim(runtimecoord.TrimRunningLow)
		close(trimDone)
	}()
	<-target.entered
	firstDone := make(chan struct{})
	go func() {
		events.Close()
		close(firstDone)
	}()
	// Give the first Close time to mark closed and block in inFlight.Wait.
	time.Sleep(100 * time.Millisecond)
	secondDone := make(chan struct{})
	go func() {
		events.Close()
		close(secondDone)
	}()
	select {
	case <-secondDone:
		t.Fatal("a concurrent second Close returned while TrimMemory was still blocked inside the target")
	case <-time.After(200 * time.Millisecond):
	}
	close(target.release)
	<-trimDone
	select {
	case <-firstDone:
	case <-time.After(2 * time.Second):
		t.Fatal("first Close did not return after the blocked target call was released")
	}
	select {
	case <-secondDone:
	case <-time.After(2 * time.Second):
		t.Fatal("second Close did not finish after the first completed")
	}
}
