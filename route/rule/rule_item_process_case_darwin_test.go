//go:build darwin && !ios

package rule

import (
	"testing"

	"github.com/sagernet/sing-box/adapter"

	"github.com/stretchr/testify/require"
)

func TestProcessRulesFoldBothDarwinPaths(t *testing.T) {
	t.Parallel()

	require.Equal(t, "tool", processMatchKey("TOOL"))
	paths := []string{
		"/Applications/Example.app/Contents/MacOS/Tool",
		"/Applications/Example.app/Contents/MacOS/Helper",
	}
	metadata := &adapter.InboundContext{
		ProcessInfo: &adapter.ConnectionOwner{ProcessPaths: paths},
	}

	// Exercise the first (effective) and second (original) returned path separately.
	for _, testCase := range []struct {
		nameConfig string
		pathConfig string
	}{
		{
			nameConfig: "TOOL",
			pathConfig: "/Applications/Example.app/Contents/MacOS/TOOL",
		},
		{
			nameConfig: "helper",
			pathConfig: "/applications/example.app/contents/macos/helper",
		},
	} {
		name := NewProcessItem([]string{testCase.nameConfig})
		path := NewProcessPathItem([]string{testCase.pathConfig})
		require.True(t, name.Match(metadata))
		require.True(t, path.Match(metadata))
		require.Equal(t, "process_name="+testCase.nameConfig, name.String())
		require.Equal(t, "process_path="+testCase.pathConfig, path.String())
	}
	require.Equal(t, paths, metadata.ProcessInfo.ProcessPaths)
}
