//go:build android

package rule

import (
	"testing"

	"github.com/sagernet/sing-box/adapter"

	"github.com/stretchr/testify/require"
)

func TestProcessRulesKeepAndroidExactCaseAndPackageFallback(t *testing.T) {
	t.Parallel()

	require.Equal(t, "CURL.EXE", processMatchKey("CURL.EXE"))
	metadata := processCaseContext("/system/bin/tool", "/system/bin/other")
	require.True(t, NewProcessItem([]string{"tool"}).Match(metadata))
	require.False(t, NewProcessItem([]string{"TOOL"}).Match(metadata))
	require.True(t, NewProcessPathItem([]string{"/system/bin/tool"}).Match(metadata))
	require.False(t, NewProcessPathItem([]string{"/system/bin/TOOL"}).Match(metadata))

	packageMetadata := &adapter.InboundContext{
		ProcessInfo: &adapter.ConnectionOwner{PackageNames: []string{"com.example.Tool"}},
	}
	require.True(t, NewProcessPathItem([]string{"com.example.Tool"}).Match(packageMetadata))
	require.False(t, NewProcessPathItem([]string{"com.example.tool"}).Match(packageMetadata))
	require.False(t, NewProcessItem([]string{"com.example.Tool"}).Match(packageMetadata))
	require.Equal(t, []string{"com.example.Tool"}, packageMetadata.ProcessInfo.PackageNames)
}
