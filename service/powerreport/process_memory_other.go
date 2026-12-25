//go:build !windows

package powerreport

import (
	"runtime"

	"github.com/sagernet/sing/common/memory"
)

// readProcessMemoryV2 preserves the previously verified platform reader on Darwin and the
// other non-Windows targets. On Darwin sing's native reader is task_info phys_footprint; on
// targets without that native reader the value is an in-process Go estimate and is labelled as
// such, never as a platform RSS or footprint.
func readProcessMemoryV2() (*processMemoryV2, string, map[string]string) {
	if !memory.TotalAvailable() {
		return nil, memoryStatusUnavailable, map[string]string{"process": "native process memory reader unavailable on " + runtime.GOOS}
	}
	value := memory.Total()
	if value == 0 {
		return nil, memoryStatusUnavailable, map[string]string{"process": "native process memory reader returned zero"}
	}
	measurement := "platform_process_total"
	if runtime.GOOS == "darwin" {
		measurement = "phys_footprint"
	}
	total := uint64(value)
	footprint := total
	process := &processMemoryV2{Measurement: measurement, TotalBytes: &total, ProcessID: currentProcessID()}
	if runtime.GOOS == "darwin" {
		process.Footprint = &footprint
	}
	return process, memoryStatusOK, nil
}
