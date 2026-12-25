package powerreport

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// D21-R2 accelerated budget equivalence. This is the same synthetic one-second scheduler as
// TestD21LongRunEquivalentHorizons, but it drives a real Manager/Recorder with the production
// default 32 MiB draft budget while the worker is alive. Reaching the budget therefore goes
// through checkDraftBudget -> Close -> archive -> Manager continuation, and the completed
// archive chain is read back to prove every segment is below the 64 MiB retention budget. It is
// NOT wall-clock 24h/72h/7d: it shows sample counts/bytes and the budget mechanism only.
func TestD21R2LongRunBudgetEquivalence(t *testing.T) {
	if os.Getenv("D21R2_LONG") != "1" {
		t.Skip("set D21R2_LONG=1 to run the accelerated budget equivalence (24h/72h/7d)")
	}
	const reportRetentionMaxTotalBytes = int64(64 << 20)
	auxPayload := json.RawMessage(`{"pad":"` + strings.Repeat("x", 4400) + `"}`)
	for _, hours := range []int{24, 72, 168} {
		for _, variant := range []struct {
			name       string
			burstEvery time.Duration
			aux        bool
		}{
			{"regular", 0, false},
			{"regular-aux", 0, true},
			{"burst-saturated", 7 * time.Minute, false},
			{"burst-saturated-aux", 7 * time.Minute, true},
		} {
			burstEvery := variant.burstEvery
			aux := variant.aux
			t.Run(fmt.Sprintf("%s-%dh", variant.name, hours), func(t *testing.T) {
				basePath := t.TempDir()
				manager := NewManager()
				require.NoError(t, manager.Start(Options{BasePath: basePath}))
				t.Cleanup(func() { _ = manager.Close() })
				initial := manager.Recorder()
				require.NotNil(t, initial)
				require.EqualValues(t, defaultDraftBudgetBytes, initial.draftBudgetBytes,
					"equivalence must use the shipped default budget")
				eventsPath := filepath.Join(basePath, DraftDirectoryName, eventsFileName)
				require.Eventually(t, func() bool {
					content, err := os.ReadFile(eventsPath)
					return err == nil && len(content) > 0
				}, 5*time.Second, 10*time.Millisecond)

				start := initial.baseTime.Add(time.Second)
				end := start.Add(time.Duration(hours) * time.Hour)
				nextTrigger := start
				// Simulated last-flush clock: production also flushes when 15 minutes elapsed.
				// Using rec.lastFlushAt here would compare a synthetic future time with real
				// time and flush every tick, so the synthetic schedule keeps its own clock.
				simLastFlush := start
				for now := start; !now.After(end); now = now.Add(time.Second) {
					rec := manager.Recorder()
					require.NotNil(t, rec)
					if rec.draftBudgetSealed.Load() {
						deadline := time.Now().Add(20 * time.Second)
						for manager.Recorder() == rec || manager.Recorder() == nil {
							if time.Now().After(deadline) {
								t.Fatal("the budget-sealed recorder never restarted with a continuation")
							}
							time.Sleep(time.Millisecond)
						}
						rec = manager.Recorder()
						simLastFlush = now
					}
					rec.access.Lock()
					if burstEvery > 0 && !now.Before(nextTrigger) {
						rec.armBurstLocked("reclaim", now)
						nextTrigger = now.Add(burstEvery)
					}
					burstActive := rec.inBurstLocked(now)
					interval := rec.sampleNano
					if burstActive {
						interval = int64(rec.burstInterval)
					}
					if int64(now.Sub(rec.baseTime))-rec.lastSampleAt.Load() >= interval {
						rec.lastSampleAt.Store(int64(now.Sub(rec.baseTime)))
						if aux {
							captured := capturedAuxiliarySnapshot{
								provider: "d21r2.equivalent", observed: now,
								completeness: DiagnosticComplete, data: auxPayload,
							}
							rec.sampleLockedWithAuxiliary(now, &captured)
						} else {
							rec.sampleLocked(now)
						}
						if burstActive {
							rec.burstSamples++
						}
					}
					if !rec.burstUntil.IsZero() && !now.Before(rec.burstUntil) {
						rec.endBurstLocked(now)
					}
					rowsDue := len(rec.rows) >= rowCapacity
					timeDue := !now.Before(simLastFlush.Add(rec.flushInterval))
					sealedNow := rec.draftBudgetSealed.Load()
					rec.access.Unlock()
					if (rowsDue || timeDue) && !sealedNow {
						require.NoError(t, rec.flush(now))
						simLastFlush = now
						rec.checkDraftBudget()
					}
				}
				require.NoError(t, manager.Close())

				archives := d21r2ReadArchives(t, basePath)
				require.NotEmpty(t, archives, "the budgeted run must produce at least one complete report")
				var maxArchive, totalBytes int64
				var sealedCount int
				for index := range archives {
					archive := &archives[index]
					if archive.size > maxArchive {
						maxArchive = archive.size
					}
					totalBytes += archive.size
					require.LessOrEqual(t, archive.size, int64(reportRetentionMaxTotalBytes),
						"every sealed/closed segment must fit inside the 64 MiB directory retention budget")
					_, err := os.Stat(filepath.Join(archive.path, completionMarkerFileName))
					require.NoError(t, err)
					require.EqualValues(t, defaultDraftBudgetBytes, archive.meta.SamplingStats.DraftBudgetBytes)
					require.Zero(t, archive.meta.SamplingStats.RecordsDropped)
					if archive.meta.SamplingStats.DraftBudgetReached {
						sealedCount++
						require.GreaterOrEqual(t, archive.meta.SamplingStats.DraftBytesAtSeal, defaultDraftBudgetBytes)
					}
				}
				require.GreaterOrEqual(t, sealedCount, len(archives)-1,
					"every non-final segment must have been sealed by the budget")
				t.Logf("D21R2_EQUIV hours=%d mode=%s segments=%d sealed=%d totalArchiveBytes=%d maxArchiveBytes=%d budget=%d",
					hours, variant.name, len(archives), sealedCount, totalBytes, maxArchive, defaultDraftBudgetBytes)
			})
		}
	}
}
