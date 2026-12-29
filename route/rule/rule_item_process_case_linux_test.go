//go:build linux && !android

package rule

import (
	"testing"

	"github.com/sagernet/sing-box/adapter"

	"github.com/stretchr/testify/require"
)

func TestProcessRulesKeepLinuxExactCase(t *testing.T) {
	t.Parallel()

	require.Equal(t, "CURL.EXE", processMatchKey("CURL.EXE"))
	metadata := processCaseContext("/usr/bin/curl.exe", "/opt/bin/other")
	require.True(t, NewProcessItem([]string{"curl.exe"}).Match(metadata))
	require.False(t, NewProcessItem([]string{"CURL.EXE"}).Match(metadata))
	require.True(t, NewProcessPathItem([]string{"/usr/bin/curl.exe"}).Match(metadata))
	require.False(t, NewProcessPathItem([]string{"/usr/bin/CURL.EXE"}).Match(metadata))
	require.False(t, NewProcessPathItem([]string{"/USR/bin/curl.exe"}).Match(metadata))

	packageMetadata := &adapter.InboundContext{
		ProcessInfo: &adapter.ConnectionOwner{PackageNames: []string{"com.example.Tool"}},
	}
	require.False(t, NewProcessPathItem([]string{"com.example.Tool"}).Match(packageMetadata),
		"non-Android Linux must not use the package fallback")
}
