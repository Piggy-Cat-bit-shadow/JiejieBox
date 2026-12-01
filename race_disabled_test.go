//go:build !race

package box_test

// raceDetectorEnabled reports whether this test binary was built with the race detector. See
// race_enabled_test.go for what the flag guards and why the byte budgets are only comparable here.
const raceDetectorEnabled = false
