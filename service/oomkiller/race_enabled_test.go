//go:build race

package oomkiller

// The race detector's instrumented runtime reports one more allocation for the same
// planner call. Keep the production-behavior allocation assertion exact everywhere else.
const raceDetectorAllocSlack = 1.0
