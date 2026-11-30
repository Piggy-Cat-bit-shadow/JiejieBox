//go:build with_naive_outbound && windows

package naive

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// processThreadCount reports how many OS threads this process currently owns.
//
// It exists because the engine's cost is mostly NATIVE: the Go goroutine count cannot see Chromium's
// network-service threads, and "the engine is not started" is only half of the claim - the threads
// are the other half. Toolhelp is enough here: the count is used as before/after evidence around a
// start and a release in one process, never as a precise attribution.
func processThreadCount() (int, bool) {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPTHREAD, 0)
	if err != nil {
		return 0, false
	}
	defer windows.CloseHandle(snapshot)
	processID := windows.GetCurrentProcessId()
	entry := windows.ThreadEntry32{Size: uint32(unsafe.Sizeof(windows.ThreadEntry32{}))}
	count := 0
	for err = windows.Thread32First(snapshot, &entry); err == nil; err = windows.Thread32Next(snapshot, &entry) {
		if entry.OwnerProcessID == processID {
			count++
		}
	}
	return count, true
}
