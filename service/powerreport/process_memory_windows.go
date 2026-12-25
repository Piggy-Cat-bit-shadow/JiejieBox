//go:build windows

package powerreport

import (
	"errors"
	"fmt"
	"sync"
	"time"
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

// diagWindowsThreadCountRefreshInterval bounds how old a thread count may be. The thread
// count is auxiliary; enumerating the process list still takes milliseconds on a busy host, so
// it is refreshed at most once per interval instead of on every memory snapshot. A snapshot
// that did not refresh it omits threadCount and says so in processUnavailable (processStatus
// becomes partial); an older value is never attached as if it were this snapshot's reading.
const diagWindowsThreadCountRefreshInterval = 30 * time.Second

type diagWindowsThreadCountResult struct {
	count  *uint64
	age    time.Duration
	reason string
	fresh  bool
}

type diagWindowsThreadCountCacheEntry struct {
	at     time.Time
	count  uint64
	reason string
	valid  bool
}

var diagWindowsThreadCountCache struct {
	access sync.Mutex
	entry  diagWindowsThreadCountCacheEntry
}

// diagWindowsThreadCount returns a fresh enumeration or a cache hit no older than
// diagWindowsThreadCountRefreshInterval. fresh=false means the caller must not present the
// value as this snapshot's measurement (readProcessMemoryV2 turns that into a missing reason).
func diagWindowsThreadCount() diagWindowsThreadCountResult {
	diagWindowsThreadCountCache.access.Lock()
	defer diagWindowsThreadCountCache.access.Unlock()
	now := time.Now()
	if entry := diagWindowsThreadCountCache.entry; entry.valid {
		age := now.Sub(entry.at)
		if age < diagWindowsThreadCountRefreshInterval {
			if entry.reason != "" {
				return diagWindowsThreadCountResult{age: age, reason: entry.reason}
			}
			count := entry.count
			return diagWindowsThreadCountResult{count: &count, age: age}
		}
	}
	count, reason := diagWindowsThreadCountNow()
	diagWindowsThreadCountCache.entry = diagWindowsThreadCountCacheEntry{at: now, reason: reason, valid: true}
	if count != nil {
		diagWindowsThreadCountCache.entry.count = *count
	}
	return diagWindowsThreadCountResult{count: count, reason: reason, fresh: true}
}

// diagWindowsThreadCountNow reads the thread count of the current process from the process
// list. PROCESSENTRY32 carries the same cntThreads value as the OS thread list, but enumerating
// processes is O(processes) instead of O(all system threads): TH32CS_SNAPTHREAD on a busy
// machine cost tens of milliseconds per snapshot and held the recorder lock for that long.
func diagWindowsThreadCountNow() (*uint64, string) {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, "CreateToolhelp32Snapshot: " + err.Error()
	}
	defer func() { _ = windows.CloseHandle(snapshot) }()
	own := windows.GetCurrentProcessId()
	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	for err = windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		if entry.ProcessID == own {
			count := uint64(entry.Threads)
			return &count, ""
		}
	}
	if !errors.Is(err, windows.ERROR_NO_MORE_FILES) {
		return nil, "Process32Next: " + err.Error()
	}
	return nil, "current process is absent from the toolhelp process snapshot"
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
	threads := diagWindowsThreadCount()
	switch {
	case threads.fresh && threads.count != nil:
		process.ThreadCount = threads.count
	case threads.count != nil:
		missing["threadCount"] = fmt.Sprintf("not refreshed in this snapshot: cached value is %s old; refresh interval is %s",
			threads.age.Round(time.Millisecond), diagWindowsThreadCountRefreshInterval)
	case threads.age > 0:
		missing["threadCount"] = fmt.Sprintf("%s (cached failure is %s old; retried after %s)",
			threads.reason, threads.age.Round(time.Millisecond), diagWindowsThreadCountRefreshInterval)
	default:
		missing["threadCount"] = threads.reason
	}
	status := memoryStatusOK
	if len(missing) > 0 {
		status = memoryStatusPartial
	}
	return process, status, missing
}
