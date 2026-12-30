package leakcheck

import (
	"bytes"
	"iter"
	"math"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	C "github.com/sagernet/sing-box/constant"
)

const (
	ReasonStop         = "stop"
	ReasonStartError   = "start_error"
	ReasonCloseTimeout = "close_timeout"
)

var currentSession atomic.Uint64

func CurrentSession() uint64 {
	return currentSession.Load()
}

type Result struct {
	Session          uint64
	Reason           string
	StartedAt        time.Time
	ClosingAt        time.Time
	StoppedAt        time.Time
	CheckedAt        time.Time
	Stacks           []byte
	Configuration    []byte
	LeakedGoroutines int
}

type ReporterFactory func() func(Result)

// closeObservation is one bounded close observation shared by every active WatchClose
// holder in a session. Claims are counted, so a fast inner close cannot stop a timer that
// still protects a blocked outer close. Each token owns its timer and result: releasing an
// old token after Finish/Start can only touch that old token, never a newer session's watch.
type closeObservation struct {
	session   uint64
	active    int
	fired     bool
	cancelled bool
	timer     *time.Timer
	report    func(Result)
	result    Result
}

type Check struct {
	mu            sync.Mutex
	session       uint64
	startedAt     time.Time
	baseline      map[uint64]struct{}
	newReporter   ReporterFactory
	watch         *closeObservation
	Configuration []byte
}

func (c *Check) Start(newReporter ReporterFactory) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.session != 0 || newReporter == nil {
		return
	}
	// An observation from an older session still holds its own token and timer. Detaching it
	// here is intentional; its stop closures must not affect the new session.
	c.watch = nil
	c.Configuration = nil
	c.newReporter = newReporter
	c.session = currentSession.Add(1)
	c.startedAt = time.Now()
	dump := Dump(maxSnapshotSize)
	if dump == nil {
		return
	}
	c.baseline = make(map[uint64]struct{})
	for id := range stacks(dump) {
		c.baseline[id] = struct{}{}
	}
}

func (c *Check) WatchClose() func() {
	if c == nil {
		return func() {}
	}
	c.mu.Lock()
	if c.session == 0 {
		c.mu.Unlock()
		return func() {}
	}
	observation := c.watch
	if observation != nil {
		if observation.fired {
			// The session already produced its one timeout report. A later close episode in
			// the same session must not duplicate it.
			c.mu.Unlock()
			return func() {}
		}
		observation.active++
		c.mu.Unlock()
		return c.closeClaim(observation)
	}
	observation = &closeObservation{
		session: c.session,
		active:  1,
		report:  c.newReporter(),
		result: Result{
			Session:       c.session,
			Reason:        ReasonCloseTimeout,
			StartedAt:     c.startedAt,
			ClosingAt:     time.Now(),
			Configuration: c.Configuration,
		},
	}
	c.watch = observation
	observation.timer = time.AfterFunc(C.StopTimeout, func() {
		c.closeTimeout(observation)
	})
	c.mu.Unlock()
	return c.closeClaim(observation)
}

func (c *Check) closeClaim(observation *closeObservation) func() {
	var once sync.Once
	return func() {
		once.Do(func() {
			c.releaseClose(observation)
		})
	}
}

func (c *Check) releaseClose(observation *closeObservation) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if observation.active <= 0 {
		return
	}
	observation.active--
	if observation.active > 0 || observation.fired {
		return
	}
	observation.cancelled = true
	if observation.timer != nil {
		observation.timer.Stop()
		observation.timer = nil
	}
	if c.watch == observation {
		c.watch = nil
	}
}

func (c *Check) closeTimeout(observation *closeObservation) {
	c.mu.Lock()
	if observation.active <= 0 || observation.cancelled || observation.fired {
		c.mu.Unlock()
		return
	}
	observation.fired = true
	observation.timer = nil
	result := observation.result
	report := observation.report
	c.mu.Unlock()
	result.CheckedAt = time.Now()
	result.Stacks = Dump(math.MaxInt)
	report(result)
}

func (c *Check) Finish(reason string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.session == 0 {
		c.mu.Unlock()
		return
	}
	session := c.session
	startedAt := c.startedAt
	baseline := c.baseline
	newReporter := c.newReporter
	// Finish ends the session's leak baseline immediately, but an observation with an active
	// claim remains armed: a carrier can call Finish on one path while another carrier is still
	// blocked in Close. A fired observation also suppresses a second regular leak report.
	closeObserved := c.watch != nil && (c.watch.active > 0 || c.watch.fired)
	c.session = 0
	c.startedAt = time.Time{}
	c.baseline = nil
	c.newReporter = nil
	c.Configuration = nil
	c.watch = nil
	c.mu.Unlock()
	if baseline == nil || closeObserved {
		return
	}
	result := Result{
		Session:   session,
		Reason:    reason,
		StartedAt: startedAt,
		StoppedAt: time.Now(),
	}
	candidates := make(map[uint64]struct{})
	for id, stack := range stacks(Dump(maxSnapshotSize)) {
		if _, existed := baseline[id]; !existed && !ignore(stack) {
			candidates[id] = struct{}{}
		}
	}
	if len(candidates) == 0 || result.Session != CurrentSession() {
		return
	}
	report := newReporter()
	time.AfterFunc(C.StopTimeout, func() {
		result.CheckedAt = time.Now()
		var leaked [][]byte
		for id, stack := range stacks(Dump(maxSnapshotSize)) {
			if _, watching := candidates[id]; watching && !ignore(stack) {
				leaked = append(leaked, stack)
			}
		}
		if len(leaked) > 0 {
			result.Stacks = bytes.Join(leaked, []byte("\n\n"))
			result.LeakedGoroutines = len(leaked)
			report(result)
		}
	})
}

const maxSnapshotSize = 4 << 20

func Dump(limit int) []byte {
	for size := min(limit, max(64<<10, runtime.NumGoroutine()*2048)); ; size = min(limit, size*2) {
		buffer := make([]byte, size)
		n := runtime.Stack(buffer, true)
		if n < size {
			return buffer[:n]
		}
		if size == limit {
			return nil
		}
	}
}

func stacks(dump []byte) iter.Seq2[uint64, []byte] {
	return func(yield func(uint64, []byte) bool) {
		for stack := range bytes.SplitSeq(dump, []byte("\n\n")) {
			header, found := bytes.CutPrefix(stack, []byte("goroutine "))
			if !found {
				continue
			}
			number, _, _ := bytes.Cut(header, []byte(" "))
			id, err := strconv.ParseUint(string(number), 10, 64)
			if err == nil && !yield(id, stack) {
				return
			}
		}
	}
}

func ignore(stack []byte) bool {
	_, creator, _ := bytes.Cut(stack, []byte("\ncreated by "))
	return bytes.HasPrefix(creator, []byte("google.golang.org/grpc")) ||
		bytes.HasPrefix(creator, []byte("github.com/tailscale/go-winio.")) ||
		bytes.HasPrefix(creator, []byte("github.com/sagernet/sing-box/daemon.(*StartedService).followInstance ")) ||
		bytes.HasPrefix(creator, []byte("github.com/sagernet/sing-box/experimental/libbox.(*CommandClient).")) ||
		bytes.Contains(stack, []byte("\ngithub.com/sagernet/sing-box/common/leakcheck.")) ||
		bytes.Contains(stack, []byte("stack unavailable")) ||
		bytes.Contains(stack, []byte("\nos/signal.")) ||
		bytes.Contains(stack, []byte("\nruntime.ensureSigM(")) ||
		bytes.Contains(stack, []byte("\nruntime/trace.")) ||
		bytes.Contains(stack, []byte("\nruntime.goexit(")) && bytes.Contains(stack, []byte("[syscall"))
}
