//go:build race

package route

// raceDetectorEnabled reports whether this binary was built with the race detector.
//
// It exists for MEASUREMENT tests, not behaviour tests. The race runtime intercepts every
// memory access and schedules goroutines differently, which changes how many bytes the copy
// loop is handed per read and therefore how many read syscalls a fixed payload costs. A
// syscall-count bound calibrated without the detector is not a behaviour claim under it, and
// pinning it made the push gate's race step flaky (run 47594763246: granted 711 vs noseam 524
// against a bound of 163). The behaviour assertions around it stay unconditional.
const raceDetectorEnabled = true
