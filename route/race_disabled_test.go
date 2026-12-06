//go:build !race

package route

// raceDetectorEnabled reports whether this binary was built with the race detector.
// See race_enabled_test.go for why a measurement test needs to know.
const raceDetectorEnabled = false
