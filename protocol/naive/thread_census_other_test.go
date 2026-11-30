//go:build with_naive_outbound && !windows

package naive

// processThreadCount has no cheap portable implementation; the native thread census is only used as
// Windows evidence and the caller treats ok=false as "not measured", never as zero threads.
func processThreadCount() (int, bool) {
	return 0, false
}
