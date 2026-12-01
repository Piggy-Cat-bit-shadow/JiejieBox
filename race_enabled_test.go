//go:build race

package box_test

// raceDetectorEnabled reports whether this test binary was built with the race detector.
//
// It is true only under `-race`, where the byte-precise stack assertions in
// held_connection_cost_test.go are not comparable: the detector instruments every function frame, so a
// goroutine that parks in a relay holds a materially larger stack than the same goroutine in a normal
// build. Measured on the release candidate: 6-16 KiB per held connection without `-race` against
// 32 KiB with it, and a round-over-round stack growth that crosses a tolerance sized for the normal
// build.
//
// What is NOT skipped under `-race` is the assertion that actually names a leak: the goroutine count
// per held flow and the return to the baseline count. Those are counts, not bytes, and the detector
// does not change them. The byte budgets keep their full strictness in the build the release
// measures, which is the build CI runs them in.
const raceDetectorEnabled = true
