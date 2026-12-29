//go:build windows

package rule

import (
	"testing"

	"github.com/sagernet/sing-box/adapter"

	"github.com/stretchr/testify/require"
)

func TestProcessRulesFoldNativeWindowsPaths(t *testing.T) {
	t.Parallel()

	require.Equal(t, "curl.exe", processMatchKey("CURL.EXE"))
	for _, testCase := range []struct {
		nameConfig string
		pathConfig string
		runtime    string
	}{
		{
			nameConfig: "CURL.EXE",
			pathConfig: `C:\Windows\System32\CURL.EXE`,
			runtime:    `c:\windows\system32\curl.exe`,
		},
		{
			nameConfig: "curl.exe",
			pathConfig: `c:\windows\system32\curl.exe`,
			runtime:    `C:\Windows\System32\CURL.EXE`,
		},
	} {
		name := NewProcessItem([]string{testCase.nameConfig})
		path := NewProcessPathItem([]string{testCase.pathConfig})
		metadata := processCaseContext(testCase.runtime)
		require.True(t, name.Match(metadata), "process_name must fold the native basename")
		require.True(t, path.Match(metadata), "process_path must fold the native full path")
		require.Equal(t, "process_name="+testCase.nameConfig, name.String())
		require.Equal(t, "process_path="+testCase.pathConfig, path.String())
		require.Equal(t, []string{testCase.runtime}, metadata.ProcessInfo.ProcessPaths)
	}

	// A Windows service owner can return the service DLL and executable paths. The second entry
	// must remain reachable by both matchers.
	servicePaths := []string{
		`C:\Program Files\Vendor\ServiceHost.EXE`,
		`C:\Program Files\Vendor\Actual-Service.exe`,
	}
	serviceName := NewProcessItem([]string{"ACTUAL-SERVICE.EXE"})
	servicePath := NewProcessPathItem([]string{`C:\Program Files\Vendor\ACTUAL-SERVICE.EXE`})
	metadata := &adapter.InboundContext{
		ProcessInfo: &adapter.ConnectionOwner{ProcessPaths: servicePaths},
	}
	require.True(t, serviceName.Match(metadata))
	require.True(t, servicePath.Match(metadata))
	require.Equal(t, servicePaths, metadata.ProcessInfo.ProcessPaths)
}
