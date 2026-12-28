package daemon

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestServiceChangeReportHasRunningService(t *testing.T) {
	testCases := []struct {
		name   string
		report *ServiceChangeReport
		want   bool
	}{
		{"nil", nil, false},
		{"started", &ServiceChangeReport{Status: ServiceChangeStatusStarted}, true},
		{"unchanged", &ServiceChangeReport{Status: ServiceChangeStatusUnchanged}, true},
		{"applied live", &ServiceChangeReport{Status: ServiceChangeStatusAppliedLive}, true},
		{"restarted", &ServiceChangeReport{Status: ServiceChangeStatusRestarted}, true},
		{"recovered", &ServiceChangeReport{Status: ServiceChangeStatusRecovered}, true},
		{"failed retained", &ServiceChangeReport{Status: ServiceChangeStatusFailed, Retained: true}, true},
		{"failed with nothing running", &ServiceChangeReport{Status: ServiceChangeStatusFailed}, false},
		{"interrupted", &ServiceChangeReport{Status: ServiceChangeStatusInterrupted}, false},
		{"interrupted never counts as running", &ServiceChangeReport{Status: ServiceChangeStatusInterrupted, Retained: true, InstanceID: "stale"}, false},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			require.Equal(t, testCase.want, testCase.report.HasRunningService())
		})
	}
}
