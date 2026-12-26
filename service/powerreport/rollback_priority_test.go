package powerreport

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing/common/logger"
	"github.com/stretchr/testify/require"
)

// rollbackBlockingLogger pauses flush after appendRecords has reported a write error and before
// it rolls back or reinserts the failed batch. That is the exact window in which producers can
// fill the newly detached event buffer with newer records.
type rollbackBlockingLogger struct {
	logger.ContextLogger
	entered chan struct{}
	release chan struct{}
	once    sync.Once
}

func newRollbackBlockingLogger() *rollbackBlockingLogger {
	return &rollbackBlockingLogger{
		ContextLogger: logger.NOP(),
		entered:       make(chan struct{}),
		release:       make(chan struct{}),
	}
}

func (l *rollbackBlockingLogger) Error(args ...any) {
	l.once.Do(func() {
		close(l.entered)
		<-l.release
	})
}

func newRollbackRecorder(t *testing.T, log logger.Logger) *Recorder {
	t.Helper()
	recorder := NewRecorder(Options{
		BasePath:         t.TempDir(),
		Logger:           log,
		GateInterval:     time.Hour,
		SampleInterval:   time.Hour,
		FlushInterval:    time.Hour,
		FallbackInterval: time.Hour,
	})
	require.NoError(t, os.MkdirAll(recorder.draftPath, 0o777))
	return recorder
}

var rollbackCriticalTypes = []string{
	eventTypeMemoryCheckpoint,
	eventTypeMemoryObservation,
	eventTypeMemoryDiagnostic,
	eventTypeReclaim,
	eventTypeCloseAllRequested,
	eventTypeCloseAllTraversal,
}

func rollbackCriticalEvent(id uint64, monoMS int64) eventRecord {
	return eventRecord{
		Type:       rollbackCriticalTypes[int(id)%len(rollbackCriticalTypes)],
		EventID:    id,
		MonoMS:     monoMS,
		At:         time.Unix(0, monoMS*int64(time.Millisecond)).UTC().Format(time.RFC3339),
		Diagnostic: &memoryDiagnosticRecord{Checkpoint: fmt.Sprintf("rollback-%d", id), Payload: json.RawMessage(`{"ok":true}`)},
	}
}

func rollbackOrdinaryEvent(id uint64, monoMS int64) eventRecord {
	return eventRecord{
		Type:    eventTypeScreenOff,
		EventID: id,
		MonoMS:  monoMS,
		At:      time.Unix(0, monoMS*int64(time.Millisecond)).UTC().Format(time.RFC3339),
	}
}

func poisonRollbackPayload(event eventRecord) eventRecord {
	if event.Diagnostic == nil {
		event.Diagnostic = &memoryDiagnosticRecord{}
	}
	event.Diagnostic.Payload = json.RawMessage("{")
	return event
}

// seedEventPrefix creates the real events file that both successful rollback tests must restore
// byte for byte.
func seedEventPrefix(t *testing.T, recorder *Recorder) []byte {
	t.Helper()
	prefix := []byte("{\"t\":\"service\",\"at\":\"2026-01-01T00:00:00Z\",\"monoMS\":1,\"eventId\":1}\n")
	require.NoError(t, os.WriteFile(filepath.Join(recorder.draftPath, eventsFileName), prefix, 0o666))
	return prefix
}

func beginBlockedEventFlush(t *testing.T, recorder *Recorder, log *rollbackBlockingLogger) <-chan error {
	t.Helper()
	result := make(chan error, 1)
	go func() {
		result <- recorder.flush(time.Now())
	}()
	select {
	case <-log.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("flush never reached the blocked write-error logger")
	}
	return result
}

func healEventPayloadLocked(recorder *Recorder, eventID uint64) {
	for index := range recorder.events {
		if recorder.events[index].EventID == eventID {
			recorder.events[index].Diagnostic.Payload = json.RawMessage(`{"healed":true}`)
			return
		}
	}
}

// The old failed batch here is entirely critical. While its short write is blocked (the batch
// contains a malformed last record, so earlier critical records have already reached the file),
// the newly detached buffer is filled to eventCapacity with ordinary noise. Rollback must prefer
// critical evidence over that noise: every old critical event survives, the oldest ordinary
// pending events fill the free slots, the newest ordinary events are counted as dropped, and
// retained order is old batch first then retained pending events in their original order.
func TestFlushRollbackKeepsOldCriticalEventsOverNewFullOrdinaryBuffer(t *testing.T) {
	log := newRollbackBlockingLogger()
	recorder := newRollbackRecorder(t, log)
	eventsPath := filepath.Join(recorder.draftPath, eventsFileName)
	prefix := seedEventPrefix(t, recorder)

	old := make([]eventRecord, 4)
	for index := range old {
		old[index] = rollbackCriticalEvent(uint64(101+index), int64(1010+index))
	}
	old[len(old)-1] = poisonRollbackPayload(old[len(old)-1])
	pending := make([]eventRecord, eventCapacity)
	for index := range pending {
		pending[index] = rollbackOrdinaryEvent(uint64(1000+index), int64(100000+index))
	}

	recorder.access.Lock()
	recorder.events = append([]eventRecord(nil), old...)
	recorder.access.Unlock()

	result := beginBlockedEventFlush(t, recorder, log)
	recorder.access.Lock()
	require.Empty(t, recorder.events, "flush must detach the old batch before its failed write")
	recorder.events = append([]eventRecord(nil), pending...)
	recorder.access.Unlock()
	close(log.release)
	require.Error(t, <-result, "the malformed old critical record must fail the write")

	afterFailure, err := os.ReadFile(eventsPath)
	require.NoError(t, err)
	require.Equal(t, prefix, afterFailure, "a successful rollback must restore the exact pre-batch file")

	recorder.access.Lock()
	retained := append([]eventRecord(nil), recorder.events...)
	retainedCount := recorder.recordsDropped
	loss := recorder.recordLosses
	recorder.access.Unlock()

	require.Len(t, retained, eventCapacity, "rollback reinsertion must stay at the hard event cap")
	require.EqualValues(t, len(old), retainedCount, "exactly the ordinary records displaced by the old critical batch are lost")
	require.Zero(t, loss.TimelineRows)
	require.EqualValues(t, len(old), loss.Events)
	stats := recorder.samplingStatsDocument()
	require.EqualValues(t, len(old), stats.RecordsDropped)
	require.NotNil(t, stats.RecordLosses)
	require.Equal(t, loss, *stats.RecordLosses)

	for index := range old {
		require.Equal(t, old[index].EventID, retained[index].EventID,
			"every old critical event must stay ahead of the newer pending buffer")
		require.True(t, isCriticalEvent(retained[index]))
	}
	retainedPending := eventCapacity - len(old)
	for index := 0; index < retainedPending; index++ {
		require.Equal(t, pending[index].EventID, retained[len(old)+index].EventID,
			"the oldest pending ordinary records fill the free slots in order")
		require.False(t, isCriticalEvent(retained[len(old)+index]))
	}
	firstDropped := pending[retainedPending]
	lastDropped := pending[eventCapacity-1]
	require.Equal(t, firstDropped.EventID, loss.EventIDMin)
	require.Equal(t, lastDropped.EventID, loss.EventIDMax)
	require.Equal(t, firstDropped.MonoMS, loss.EventMonoMSMin)
	require.Equal(t, lastDropped.MonoMS, loss.EventMonoMSMax)

	// Heal the malformed record and let the restored batch replay. The file must contain the
	// untouched prefix followed by every retained event exactly once, in retained order.
	recorder.access.Lock()
	healEventPayloadLocked(recorder, old[len(old)-1].EventID)
	recorder.access.Unlock()
	require.NoError(t, recorder.flush(time.Now()))

	lines := readJSONLines[eventRecord](t, eventsPath)
	expectedIDs := make([]uint64, 0, 1+eventCapacity)
	expectedIDs = append(expectedIDs, 1)
	for index := range old {
		expectedIDs = append(expectedIDs, old[index].EventID)
	}
	for index := 0; index < retainedPending; index++ {
		expectedIDs = append(expectedIDs, pending[index].EventID)
	}
	actualIDs := make([]uint64, 0, len(lines))
	for _, event := range lines {
		actualIDs = append(actualIDs, event.EventID)
	}
	require.Equal(t, expectedIDs, actualIDs, "replay must preserve retained order, without duplicates")

	stats = recorder.samplingStatsDocument()
	require.EqualValues(t, len(old), stats.RecordsDropped, "a later successful replay does not erase the recorded loss")
	require.NotNil(t, stats.RecordLosses)
	require.Equal(t, loss, *stats.RecordLosses)
}

// If both the old batch and the newer pending buffer consist only of critical records, no
// ordinary victim exists. The normal append rule refuses the newest critical arrival, so rollback
// keeps the oldest eventCapacity critical records (the old batch) and counts all newer pending
// records as lost. Capacity, order and bounds must all reflect that policy.
func TestFlushRollbackAllCriticalFullKeepsOldBatchAndCountsPending(t *testing.T) {
	log := newRollbackBlockingLogger()
	recorder := newRollbackRecorder(t, log)
	eventsPath := filepath.Join(recorder.draftPath, eventsFileName)
	prefix := seedEventPrefix(t, recorder)

	old := make([]eventRecord, eventCapacity)
	for index := range old {
		old[index] = rollbackCriticalEvent(uint64(10000+index), int64(1000+index))
	}
	old[len(old)-1] = poisonRollbackPayload(old[len(old)-1])
	pending := make([]eventRecord, eventCapacity)
	for index := range pending {
		pending[index] = rollbackCriticalEvent(uint64(100000+index), int64(200000+index))
	}
	require.True(t, isCriticalEvent(pending[0]))
	require.True(t, isCriticalEvent(old[0]))

	recorder.access.Lock()
	recorder.events = append([]eventRecord(nil), old...)
	recorder.access.Unlock()

	result := beginBlockedEventFlush(t, recorder, log)
	recorder.access.Lock()
	require.Empty(t, recorder.events)
	recorder.events = append([]eventRecord(nil), pending...)
	recorder.access.Unlock()
	close(log.release)
	require.Error(t, <-result)

	afterFailure, err := os.ReadFile(eventsPath)
	require.NoError(t, err)
	require.Equal(t, prefix, afterFailure)

	recorder.access.Lock()
	retained := append([]eventRecord(nil), recorder.events...)
	loss := recorder.recordLosses
	recorder.access.Unlock()

	require.Len(t, retained, eventCapacity)
	for index := range old {
		require.Equal(t, old[index].EventID, retained[index].EventID,
			"with no ordinary victim, the oldest critical records win over newer critical arrivals")
	}
	require.EqualValues(t, eventCapacity, recorder.recordsDropped)
	require.EqualValues(t, eventCapacity, loss.Events)
	require.Equal(t, pending[0].EventID, loss.EventIDMin)
	require.Equal(t, pending[eventCapacity-1].EventID, loss.EventIDMax)
	require.Equal(t, pending[0].MonoMS, loss.EventMonoMSMin)
	require.Equal(t, pending[eventCapacity-1].MonoMS, loss.EventMonoMSMax)

	recorder.access.Lock()
	healEventPayloadLocked(recorder, old[len(old)-1].EventID)
	recorder.access.Unlock()
	require.NoError(t, recorder.flush(time.Now()))

	lines := readJSONLines[eventRecord](t, eventsPath)
	require.Len(t, lines, 1+eventCapacity, "the prefix and the old critical batch are the only records on disk")
	for index := range old {
		require.Equal(t, old[index].EventID, lines[1+index].EventID)
	}
	require.NotContains(t, func() []uint64 {
		ids := make([]uint64, 0, len(lines))
		for _, event := range lines {
			ids = append(ids, event.EventID)
		}
		return ids
	}(), pending[0].EventID, "newer refused critical records must not reappear on replay")
	stats := recorder.samplingStatsDocument()
	require.EqualValues(t, eventCapacity, stats.RecordsDropped)
	require.NotNil(t, stats.RecordLosses)
	require.Equal(t, loss, *stats.RecordLosses)
}

// A failed rollback cannot safely replay the old batch: the file may contain a partial line.
// That drop path must count every discarded old critical record and expose its id/time bounds,
// while leaving the newer pending buffer intact and bounded. The readable prefix is unchanged.
func TestFlushRollbackFailureAccountsDroppedOldBatchAndKeepsNewBuffer(t *testing.T) {
	log := newRollbackBlockingLogger()
	recorder := newRollbackRecorder(t, log)
	eventsPath := filepath.Join(recorder.draftPath, eventsFileName)
	prefix := seedEventPrefix(t, recorder)
	require.NoError(t, os.Chmod(eventsPath, 0o444))
	t.Cleanup(func() { _ = os.Chmod(eventsPath, 0o666) })

	old := make([]eventRecord, 5)
	for index := range old {
		old[index] = rollbackCriticalEvent(uint64(501+index), int64(5000+index))
	}
	pending := make([]eventRecord, eventCapacity)
	for index := range pending {
		pending[index] = rollbackOrdinaryEvent(uint64(7000+index), int64(70000+index))
	}

	recorder.access.Lock()
	recorder.events = append([]eventRecord(nil), old...)
	recorder.access.Unlock()

	result := beginBlockedEventFlush(t, recorder, log)
	recorder.access.Lock()
	require.Empty(t, recorder.events)
	recorder.events = append([]eventRecord(nil), pending...)
	recorder.access.Unlock()
	close(log.release)
	require.Error(t, <-result, "the read-only events file rejects both append and rollback")

	unchanged, err := os.ReadFile(eventsPath)
	require.NoError(t, err)
	require.Equal(t, prefix, unchanged, "a failed rollback must leave the readable prefix untouched")

	recorder.access.Lock()
	require.True(t, recorder.storageBroken)
	retained := append([]eventRecord(nil), recorder.events...)
	loss := recorder.recordLosses
	recorder.access.Unlock()

	require.Len(t, retained, eventCapacity, "the pending buffer remains intact and bounded")
	for index := range pending {
		require.Equal(t, pending[index].EventID, retained[index].EventID)
	}
	require.EqualValues(t, len(old), recorder.recordsDropped, "only the old batch is lost")
	require.Zero(t, loss.TimelineRows)
	require.EqualValues(t, len(old), loss.Events)
	require.Equal(t, old[0].EventID, loss.EventIDMin)
	require.Equal(t, old[len(old)-1].EventID, loss.EventIDMax)
	require.Equal(t, old[0].MonoMS, loss.EventMonoMSMin)
	require.Equal(t, old[len(old)-1].MonoMS, loss.EventMonoMSMax)
	stats := recorder.samplingStatsDocument()
	require.EqualValues(t, len(old), stats.RecordsDropped)
	require.NotNil(t, stats.RecordLosses)
	require.Equal(t, loss, *stats.RecordLosses)
}

// The timeline stream uses the same accounting on its rollback-failure drop path. The readable
// prefix stays intact, the old rows cannot be replayed, and their sample sequence and monotonic
// time bounds are exposed alongside the exact count.
func TestFlushRollbackFailureAccountsDroppedTimelineRows(t *testing.T) {
	recorder := newRollbackRecorder(t, nil)
	timelinePath := filepath.Join(recorder.draftPath, timelineFileName)
	prefix := []byte("{\"from\":\"2026-01-01T00:00:00Z\",\"to\":\"2026-01-01T00:00:01Z\",\"monoMS\":1}\n")
	require.NoError(t, os.WriteFile(timelinePath, prefix, 0o666))
	require.NoError(t, os.Chmod(timelinePath, 0o444))
	t.Cleanup(func() { _ = os.Chmod(timelinePath, 0o666) })

	old := make([]timelineRow, 3)
	for index := range old {
		old[index] = timelineRow{
			MonoMS:            int64(500 + index*10),
			MemoryDiagnostics: &sampleDiagnosticRecord{SampleSeq: uint64(50 + index)},
		}
	}
	recorder.rows = append([]timelineRow(nil), old...)
	require.Error(t, recorder.flush(time.Now()), "the read-only timeline rejects both append and rollback")

	unchanged, err := os.ReadFile(timelinePath)
	require.NoError(t, err)
	require.Equal(t, prefix, unchanged)

	recorder.access.Lock()
	require.True(t, recorder.storageBroken)
	require.Empty(t, recorder.rows)
	loss := recorder.recordLosses
	dropped := recorder.recordsDropped
	recorder.access.Unlock()

	require.EqualValues(t, len(old), dropped)
	require.EqualValues(t, len(old), loss.TimelineRows)
	require.Zero(t, loss.Events)
	require.EqualValues(t, 50, loss.TimelineSampleSeqMin)
	require.EqualValues(t, 52, loss.TimelineSampleSeqMax)
	require.Equal(t, int64(500), loss.TimelineMonoMSMin)
	require.Equal(t, int64(520), loss.TimelineMonoMSMax)
	stats := recorder.samplingStatsDocument()
	require.EqualValues(t, len(old), stats.RecordsDropped)
	require.NotNil(t, stats.RecordLosses)
	require.Equal(t, loss, *stats.RecordLosses)
}

// Normal append must keep its existing behavior: an arriving ordinary event is refused at the
// hard cap, an arriving critical event evicts the oldest ordinary event, and a critical event is
// refused only when every slot is critical. Each drop must be counted and reflected in the
// inclusive loss bounds without moving or renumbering retained records.
func TestAppendEventLockedPriorityPolicyRemainsUnchanged(t *testing.T) {
	recorder := NewRecorder(Options{})
	recorder.events = make([]eventRecord, 0, eventCapacity)
	for index := range eventCapacity {
		id := uint64(1000 + index)
		if index%2 == 0 {
			recorder.events = append(recorder.events, rollbackOrdinaryEvent(id, int64(1000+index)))
		} else {
			recorder.events = append(recorder.events, rollbackCriticalEvent(id, int64(1000+index)))
		}
	}
	original := append([]eventRecord(nil), recorder.events...)
	require.Nil(t, recorder.samplingStatsDocument().RecordLosses, "no loss means no additive detail")

	refusedOrdinary := rollbackOrdinaryEvent(900001, 500)
	acceptedCritical := rollbackCriticalEvent(900002, 600)

	recorder.access.Lock()
	require.False(t, recorder.appendEventLocked(refusedOrdinary), "ordinary traffic cannot evict anything at the hard cap")
	require.Len(t, recorder.events, eventCapacity)
	require.Equal(t, original, recorder.events, "a refused ordinary event must not change the buffer")
	require.EqualValues(t, 1, recorder.recordsDropped)
	require.True(t, recorder.appendEventLocked(acceptedCritical), "a critical event may displace the oldest ordinary event")
	require.Len(t, recorder.events, eventCapacity)
	require.Equal(t, original[1:], recorder.events[:eventCapacity-1], "surviving records stay in order after the oldest ordinary is removed")
	require.Equal(t, acceptedCritical, recorder.events[eventCapacity-1], "the new critical record is appended after the surviving records")
	require.EqualValues(t, 2, recorder.recordsDropped)
	for index := range recorder.events {
		recorder.events[index].Type = eventTypeMemoryCheckpoint
		if recorder.events[index].Diagnostic == nil {
			recorder.events[index].Diagnostic = &memoryDiagnosticRecord{}
		}
	}
	allCritical := append([]eventRecord(nil), recorder.events...)
	refusedCritical := rollbackCriticalEvent(900003, 700)
	require.False(t, recorder.appendEventLocked(refusedCritical), "when every slot is critical, a new critical record is refused")
	require.Equal(t, allCritical, recorder.events, "a refused critical event must not change the buffer")
	require.EqualValues(t, 3, recorder.recordsDropped)
	loss := recorder.recordLosses
	recorder.access.Unlock()

	require.Zero(t, loss.TimelineRows)
	require.EqualValues(t, 3, loss.Events)
	require.Equal(t, original[0].EventID, loss.EventIDMin, "the evicted oldest ordinary event is in the loss bounds")
	require.Equal(t, refusedCritical.EventID, loss.EventIDMax)
	require.Equal(t, refusedOrdinary.MonoMS, loss.EventMonoMSMin)
	require.Equal(t, original[0].MonoMS, loss.EventMonoMSMax)
	stats := recorder.samplingStatsDocument()
	require.EqualValues(t, 3, stats.RecordsDropped)
	require.NotNil(t, stats.RecordLosses)
	require.Equal(t, loss, *stats.RecordLosses)
}

// referenceAppendEvents states the normal appendEventLocked policy independently of the batch
// implementation, parameterized only by the capacity used in this test.
func referenceAppendEvents(admitted, arriving []eventRecord, capacity int) (retained, dropped []eventRecord) {
	retained = append([]eventRecord(nil), admitted...)
	for _, event := range arriving {
		if len(retained) < capacity {
			retained = append(retained, event)
			continue
		}
		if isCriticalEvent(event) {
			victim := -1
			for index := range retained {
				if !isCriticalEvent(retained[index]) {
					victim = index
					break
				}
			}
			if victim >= 0 {
				dropped = append(dropped, retained[victim])
				copy(retained[victim:], retained[victim+1:])
				retained[len(retained)-1] = event
				continue
			}
		}
		dropped = append(dropped, event)
	}
	return retained, dropped
}

// fitEventRecords is the rollback reinsertion gate. Exhaustively compare it with the normal
// append policy for every critical/ordinary pattern up to length 8, every split between the old
// batch and newer arrivals, and every small capacity. This checks priority, stable order,
// capacity, and the exact multiset of losses for both the over-capacity and in-capacity paths.
func TestFitEventRecordsMatchesSequentialAppendPolicy(t *testing.T) {
	ids := func(records []eventRecord) []uint64 {
		result := make([]uint64, 0, len(records))
		for _, record := range records {
			result = append(result, record.EventID)
		}
		slices.Sort(result)
		return result
	}
	orderedIDs := func(records []eventRecord) []uint64 {
		result := make([]uint64, 0, len(records))
		for _, record := range records {
			result = append(result, record.EventID)
		}
		return result
	}
	for capacity := 1; capacity <= 5; capacity++ {
		for length := 0; length <= 8; length++ {
			for mask := 0; mask < 1<<length; mask++ {
				stream := make([]eventRecord, length)
				for index := range stream {
					id := uint64(index + 1)
					if mask&(1<<index) != 0 {
						stream[index] = rollbackCriticalEvent(id, int64(index))
					} else {
						stream[index] = rollbackOrdinaryEvent(id, int64(index))
					}
				}
				for admittedLength := 0; admittedLength <= length; admittedLength++ {
					if admittedLength > capacity {
						continue
					}
					admitted := stream[:admittedLength]
					arriving := stream[admittedLength:]
					wantRetained, wantDropped := referenceAppendEvents(admitted, arriving, capacity)
					gotRetained, gotDropped := fitEventRecords(admitted, arriving, capacity)
					require.LessOrEqual(t, len(gotRetained), capacity)
					require.Equal(t, ids(wantRetained), ids(gotRetained),
						"capacity=%d length=%d mask=%d admitted=%d retained", capacity, length, mask, admittedLength)
					require.Equal(t, orderedIDs(wantRetained), orderedIDs(gotRetained),
						"capacity=%d length=%d mask=%d admitted=%d retained order", capacity, length, mask, admittedLength)
					require.Equal(t, ids(wantDropped), ids(gotDropped),
						"capacity=%d length=%d mask=%d admitted=%d dropped", capacity, length, mask, admittedLength)
					require.Equal(t, length, len(gotRetained)+len(gotDropped),
						"every admitted or arriving record is either retained or accounted as dropped")
				}
			}
		}
	}
}
