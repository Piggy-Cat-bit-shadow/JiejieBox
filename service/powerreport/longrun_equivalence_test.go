package powerreport

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// D21-R accelerated-clock equivalence. The worker is stopped after the real Start path and the
// same sampleLocked / armBurstLocked / endBurstLocked / flush functions are driven by a synthetic
// one-second scheduler. This is NOT 24h/72h/7d of wall-clock runtime: it is a controlled-clock
// upper-bound schedule using the production defaults (60s regular, 5s/2m burst, 5m cooldown,
// 12/h cap) plus a saturated trigger rhythm. The 7-day run with the most burst windows writes the
// real timeline/events files and reports row counts, bytes and the last synthetic mono timestamp.
func TestD21LongRunEquivalentHorizons(t *testing.T) {
	if os.Getenv("D21R_LONG") != "1" {
		t.Skip("set D21R_LONG=1 to run the accelerated 24h/72h/7d-equivalent schedules")
	}
	auxPayload := json.RawMessage(`{"pad":"` + strings.Repeat("x", 4400) + `"}`)
	for _, hours := range []int{24, 72, 168} {
		for _, variant := range []struct {
			burstEvery time.Duration
			aux        bool
		}{{0, false}, {7 * time.Minute, false}, {7 * time.Minute, true}} {
			burstEvery := variant.burstEvery
			mode := "regular"
			if burstEvery > 0 {
				mode = "burst-saturated"
				if variant.aux {
					mode = "burst-saturated-aux"
				}
			}
			t.Run(fmt.Sprintf("%s-%dh", mode, hours), func(t *testing.T) {
				basePath := t.TempDir()
				recorder := NewRecorder(Options{BasePath: basePath})
				require.NoError(t, recorder.Start())
				eventsPath := filepath.Join(basePath, DraftDirectoryName, eventsFileName)
				require.Eventually(t, func() bool {
					content, err := os.ReadFile(eventsPath)
					return err == nil && len(content) > 0
				}, 5*time.Second, 10*time.Millisecond)
				// The real Start worker is no longer needed: closing its wake channel ends it
				// without writing a marker, and this test drives the same recorder functions.
				close(recorder.done)
				<-recorder.workerDone

				start := recorder.baseTime.Add(time.Second)
				end := start.Add(time.Duration(hours) * time.Hour)
				nextTrigger := start
				for now := start; !now.After(end); now = now.Add(time.Second) {
					if burstEvery > 0 && !now.Before(nextTrigger) {
						recorder.armBurstLocked("reclaim", now)
						nextTrigger = now.Add(burstEvery)
					}
					burstActive := recorder.inBurstLocked(now)
					interval := recorder.sampleNano
					if burstActive {
						interval = int64(recorder.burstInterval)
					}
					if int64(now.Sub(recorder.baseTime))-recorder.lastSampleAt.Load() >= interval {
						recorder.lastSampleAt.Store(int64(now.Sub(recorder.baseTime)))
						if variant.aux {
							captured := capturedAuxiliarySnapshot{
								provider:     "d21.accelerated.equivalent",
								observed:     now,
								completeness: DiagnosticComplete,
								data:         auxPayload,
							}
							recorder.sampleLockedWithAuxiliary(now, &captured)
						} else {
							recorder.sampleLocked(now)
						}
						if burstActive {
							recorder.burstSamples++
						}
					}
					if !recorder.burstUntil.IsZero() && !now.Before(recorder.burstUntil) {
						recorder.endBurstLocked(now)
					}
					if len(recorder.rows) >= rowCapacity {
						require.NoError(t, recorder.flush(now))
					}
				}
				require.NoError(t, recorder.flush(end))

				timelinePath := filepath.Join(basePath, DraftDirectoryName, timelineFileName)
				content, err := os.ReadFile(timelinePath)
				require.NoError(t, err)
				rows := bytes.Count(content, []byte("\n"))
				eventsRaw, err := os.ReadFile(eventsPath)
				require.NoError(t, err)
				t.Logf("D21_EQUIV hours=%d mode=%s rows=%d timelineBytes=%d eventsBytes=%d recordsDropped=%d burstStarts=%d burstSamples=%d",
					hours, mode, rows, len(content), len(eventsRaw), recorder.recordsDropped,
					recorder.burstsStarted, recorder.burstSamples)
				require.Zero(t, recorder.recordsDropped, "the accelerated schedule must not need to drop records")
				require.Zero(t, len(recorder.rows), "the final flush must leave no pending rows")
				require.Greater(t, rows, 0)
				if burstEvery == 0 {
					require.Zero(t, recorder.burstsStarted, "regular mode never opens a burst")
				} else {
					require.Greater(t, recorder.burstsStarted, uint64(0), "saturated mode must open bursts")
				}
				// The last row's mono time must reach the end of the synthetic horizon (within the
				// sampling interval), proving the schedule covered the full span.
				lastLine := content[bytes.LastIndexByte(bytes.TrimRight(content, "\n"), '\n')+1:]
				lastLine = bytes.TrimSpace(lastLine)
				var last struct {
					MonoMS int64 `json:"monoMS"`
				}
				require.NoError(t, json.Unmarshal(lastLine, &last))
				wantMS := int64(end.Sub(recorder.baseTime) / time.Millisecond)
				require.LessOrEqual(t, wantMS-last.MonoMS, int64(time.Minute/time.Millisecond),
					"the accelerated schedule must reach the requested horizon, not just its start")
			})
		}
	}
}
