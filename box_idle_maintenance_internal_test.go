package box

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// The generic trigger's ownership boundary is a pure decision so it can be checked on any build
// host: mobile platforms keep their own automatic memory owners, and a desktop/server Box that
// already has an automatic owner (the oom-killer service installed for a configured memory_limit)
// must not gain a second scheduling flow. Only a plain desktop/server Box installs it.
func TestIdleMaintenanceEligibilityMatrix(t *testing.T) {
	cases := []struct {
		name           string
		isIos          bool
		isAndroid      bool
		hasExistingOwn bool
		want           bool
	}{
		{name: "desktop or server, no existing automatic owner", want: true},
		{name: "iOS keeps its own memory owner", isIos: true, want: false},
		{name: "Android keeps its platform trim and oom-killer owner", isAndroid: true, want: false},
		{name: "desktop with an existing automatic owner", hasExistingOwn: true, want: false},
		{name: "iOS with an existing owner stays off", isIos: true, hasExistingOwn: true, want: false},
		{name: "Android with an existing owner stays off", isAndroid: true, hasExistingOwn: true, want: false},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			require.Equal(t, testCase.want,
				idleMaintenanceEligible(testCase.isIos, testCase.isAndroid, testCase.hasExistingOwn))
		})
	}
}
