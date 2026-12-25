//go:build windows

package powerreport

import (
	"errors"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Windows reports working set and private commit, not Darwin phys_footprint. These are the
// same Win32 counters used by cmd/internal/memorystudy, kept separate from the policy engine
// and read from the process executing the Power Report worker.
var (
	diagModKernel32                 = windows.NewLazySystemDLL("kernel32.dll")
	diagProcGetProcessHandleCount   = diagModKernel32.NewProc("GetProcessHandleCount")
	diagProcK32GetProcessMemoryInfo = diagModKernel32.NewProc("K32GetProcessMemoryInfo")
	diagModPSAPI                    = windows.NewLazySystemDLL("psapi.dll")
	diagProcGetProcessMemoryInfo    = diagModPSAPI.NewProc("GetProcessMemoryInfo")
)

// diagWindowsMemoryCounters mirrors PROCESS_MEMORY_COUNTERS (the larger EX layout is accepted by
// both entry points). uintptr is SIZE_T on 32/64-bit Windows; CB is checked by the API.
type diagWindowsMemoryCounterSet struct {
	CB                         uint32
	PageFaultCount             uint32
	PeakWorkingSetSize         uintptr
	WorkingSetSize             uintptr
	QuotaPeakPagedPoolUsage    uintptr
	QuotaPagedPoolUsage        uintptr
	QuotaPeakNonPagedPoolUsage uintptr
	QuotaNonPagedPoolUsage     uintptr
	PagefileUsage              uintptr
	PeakPagefileUsage          uintptr
	PrivateUsage               uintptr
}

func diagWindowsMemoryCounters() (workingSet *uint64, privateCommit *uint64, reason string) {
	handle, err := windows.GetCurrentProcess()
	if err != nil {
		return nil, nil, "GetCurrentProcess: " + err.Error()
	}
	var counters diagWindowsMemoryCounterSet
	counters.CB = uint32(unsafe.Sizeof(counters))
	for _, procedure := range []*windows.LazyProc{diagProcK32GetProcessMemoryInfo, diagProcGetProcessMemoryInfo} {
		if err = procedure.Find(); err != nil {
			continue
		}
		ok, _, callErr := procedure.Call(uintptr(handle), uintptr(unsafe.Pointer(&counters)), uintptr(counters.CB))
		if ok == 0 {
			return nil, nil, procedure.Name + ": " + callErr.Error()
		}
		working := uint64(counters.WorkingSetSize)
		private := uint64(counters.PrivateUsage)
		return &working, &private, ""
	}
	return nil, nil, "no GetProcessMemoryInfo entry point is available on this Windows version"
}

func diagWindowsHandleCount() (*uint64, string) {
	if err := diagProcGetProcessHandleCount.Find(); err != nil {
		return nil, "GetProcessHandleCount unavailable: " + err.Error()
	}
	handle, err := windows.GetCurrentProcess()
	if err != nil {
		return nil, "GetCurrentProcess: " + err.Error()
	}
	var count uint32
	ok, _, callErr := diagProcGetProcessHandleCount.Call(uintptr(handle), uintptr(unsafe.Pointer(&count)))
	if ok == 0 {
		return nil, "GetProcessHandleCount: " + callErr.Error()
	}
	value := uint64(count)
	return &value, ""
}

// diagWindowsThreadCount reads all threads in a toolhelp snapshot and keeps only the current
// process. It is intentionally called at the normal memory snapshot cadence, not per poll.
func diagWindowsThreadCount() (*uint64, string) {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPTHREAD, 0)
	if err != nil {
		return nil, "CreateToolhelp32Snapshot: " + err.Error()
	}
	defer func() { _ = windows.CloseHandle(snapshot) }()
	own := windows.GetCurrentProcessId()
	var entry windows.ThreadEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	count := uint64(0)
	for err = windows.Thread32First(snapshot, &entry); err == nil; err = windows.Thread32Next(snapshot, &entry) {
		if entry.OwnerProcessID == own {
			count++
		}
	}
	if !errors.Is(err, windows.ERROR_NO_MORE_FILES) {
		return nil, "Thread32Next: " + err.Error()
	}
	return &count, ""
}

func readProcessMemoryV2() (*processMemoryV2, string, map[string]string) {
	working, private, memoryReason := diagWindowsMemoryCounters()
	missing := make(map[string]string)
	if memoryReason != "" {
		missing["workingSetBytes"] = memoryReason
		missing["privateCommitBytes"] = memoryReason
	}
	if working == nil {
		return nil, memoryStatusUnavailable, missing
	}
	process := &processMemoryV2{
		Measurement:        "working_set",
		TotalBytes:         working,
		WorkingSetBytes:    working,
		PrivateCommitBytes: private,
		ProcessID:          windows.GetCurrentProcessId(),
	}
	if handles, reason := diagWindowsHandleCount(); handles != nil {
		process.HandleCount = handles
	} else {
		missing["handleCount"] = reason
	}
	if threads, reason := diagWindowsThreadCount(); threads != nil {
		process.ThreadCount = threads
	} else {
		missing["threadCount"] = reason
	}
	status := memoryStatusOK
	if len(missing) > 0 {
		status = memoryStatusPartial
	}
	return process, status, missing
}
