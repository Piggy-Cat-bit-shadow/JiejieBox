package main

import "testing"

// A completed power report keeps the recorder's report.complete marker inside the archived
// directory. ReadPowerReport's attachment listing must not offer that metadata as a profile.
func TestPowerReportProfileListingExcludesCompletionMarker(t *testing.T) {
	if powerReportCompletionMarkerFileName != "report.complete" {
		t.Fatalf("completion marker name drifted from service/powerreport: %q", powerReportCompletionMarkerFileName)
	}
	cases := []struct {
		name string
		want bool
	}{
		{"report.complete", false},
		{".read", false},
		{".owner", false},
		{"metadata.json", false},
		{"configuration.json", false},
		{"timeline.jsonl", false},
		{"events.jsonl", false},
		{"go.log", false},
		{"heap.pb.gz", true},
		{"goroutine.pb", true},
	}
	for _, testCase := range cases {
		if got := isPowerReportProfileFile(testCase.name); got != testCase.want {
			t.Errorf("isPowerReportProfileFile(%q) = %v, want %v", testCase.name, got, testCase.want)
		}
	}
}
