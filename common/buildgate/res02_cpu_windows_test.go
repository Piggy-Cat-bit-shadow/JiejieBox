//go:build windows

package buildgate

import (
	"time"

	"golang.org/x/sys/windows"
)

// res02ProcessCPU is the process CPU time (user + kernel) in seconds.
//
// runtime/metrics returns a valid kind for /cpu/classes/total:cpu-seconds on Windows but the value
// is always zero in this toolchain, so the experiment reads the kernel's own accounting instead.
// -1 means the measurement failed and the report must say so rather than print a fake zero.
func res02ProcessCPU() float64 {
	handle, err := windows.GetCurrentProcess()
	if err != nil {
		return -1
	}
	var creation, exit, kernel, user windows.Filetime
	if err = windows.GetProcessTimes(handle, &creation, &exit, &kernel, &user); err != nil {
		return -1
	}
	return float64(kernel.Nanoseconds()+user.Nanoseconds()) / float64(time.Second)
}
