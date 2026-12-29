package rule

import (
	"strings"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"

	"github.com/stretchr/testify/require"
)

func processRulesFoldCase() bool {
	return C.IsWindows || C.IsDarwin && !C.IsIos
}

func processCaseContext(paths ...string) *adapter.InboundContext {
	return &adapter.InboundContext{
		ProcessInfo: &adapter.ConnectionOwner{ProcessPaths: paths},
	}
}

func TestProcessMatchKeyUsesCanonicalPlatformLowercase(t *testing.T) {
	t.Parallel()

	value := "CURL.EXE/Σ/İ/Straße"
	want := value
	if processRulesFoldCase() {
		want = strings.ToLower(value)
	}
	require.Equal(t, want, processMatchKey(value))
	require.Equal(t, processRulesFoldCase(), processMatchKey("ABC.EXE") == "abc.exe")

	// strings.ToLower maps capital sigma to σ and leaves final sigma as ς, while strings.EqualFold
	// considers them equal. This pins the canonical per-rune lowercase map, not full case folding.
	require.NotEqual(t, processMatchKey("Σ.EXE"), processMatchKey("ς.EXE"))
	require.NotEqual(t, processMatchKey("Café.exe"), processMatchKey("Cafe\u0301.exe"),
		"no NFC/NFD normalization is part of the canonical helper")
}

func TestProcessNameCaseMatrix(t *testing.T) {
	t.Parallel()

	folding := processRulesFoldCase()
	testCases := []struct {
		name       string
		configured []string
		paths      []string
		exact      bool
		folded     bool
	}{
		{
			name:       "exact spelling",
			configured: []string{"curl.exe"},
			paths:      []string{"/usr/bin/curl.exe"},
			exact:      true,
			folded:     true,
		},
		{
			name:       "configured uppercase runtime lowercase",
			configured: []string{"CURL.EXE"},
			paths:      []string{`C:\Windows\System32\curl.exe`},
			folded:     true,
		},
		{
			name:       "configured lowercase runtime uppercase",
			configured: []string{"curl.exe"},
			paths:      []string{`C:\Windows\System32\CURL.EXE`},
			folded:     true,
		},
		{
			name:       "mixed case basename",
			configured: []string{"CuRl.ExE"},
			paths:      []string{"C:/Windows/System32/cURL.eXe"},
			folded:     true,
		},
		{
			name:       "different executable does not match",
			configured: []string{"curl.exe"},
			paths:      []string{"/usr/bin/wget.exe"},
		},
		{
			name:       "match is on basename not full configured path",
			configured: []string{"/usr/bin/curl.exe"},
			paths:      []string{"/usr/bin/curl.exe"},
		},
		{
			name:       "all returned paths are scanned and second matches",
			configured: []string{"CURL.EXE"},
			paths:      []string{"/opt/vendor/other-helper", "/opt/vendor/curl.exe"},
			folded:     true,
		},
		{
			name:       "duplicate spellings preserve raw description",
			configured: []string{"CURL.EXE", "curl.exe", "Curl.Exe"},
			paths:      []string{"C:/Windows/System32/CuRl.ExE"},
			folded:     true,
		},
		{
			name:       "simple Unicode lowercase",
			configured: []string{"ÄPFEL.EXE"},
			paths:      []string{"/opt/bin/äpfel.exe"},
			folded:     true,
		},
		{
			name:       "final sigma is not EqualFold",
			configured: []string{"Σ.EXE"},
			paths:      []string{"/opt/bin/ς.exe"},
		},
		{
			name:       "decomposed Unicode is not normalized",
			configured: []string{"Café.exe"},
			paths:      []string{"/opt/bin/Cafe\u0301.exe"},
		},
		{
			name:       "no process paths",
			configured: []string{"curl.exe"},
			paths:      nil,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			configured := append([]string(nil), testCase.configured...)
			paths := append([]string(nil), testCase.paths...)
			item := NewProcessItem(configured)
			metadata := processCaseContext(paths...)

			require.Equal(t, testCase.exact || folding && testCase.folded, item.Match(metadata))
			require.Equal(t, configured, item.processes, "constructor must preserve source spelling")
			require.Equal(t, paths, metadata.ProcessInfo.ProcessPaths, "matching must not rewrite metadata")
			var description string
			if len(configured) == 1 {
				description = "process_name=" + configured[0]
			} else {
				description = "process_name=[" + strings.Join(configured, " ") + "]"
			}
			require.Equal(t, description, item.String())
		})
	}
}

func TestProcessPathCaseMatrix(t *testing.T) {
	t.Parallel()

	folding := processRulesFoldCase()
	testCases := []struct {
		name       string
		configured []string
		paths      []string
		exact      bool
		folded     bool
	}{
		{
			name:       "exact spelling",
			configured: []string{"/usr/bin/tool"},
			paths:      []string{"/usr/bin/tool"},
			exact:      true,
			folded:     true,
		},
		{
			name:       "configured uppercase runtime lowercase",
			configured: []string{"/Applications/MyTool.app/Contents/MacOS/MYTOOL"},
			paths:      []string{"/Applications/MyTool.app/Contents/MacOS/mytool"},
			folded:     true,
		},
		{
			name:       "configured lowercase runtime uppercase across directories",
			configured: []string{"/applications/mytool.app/contents/macos/tool"},
			paths:      []string{"/Applications/MyTool.app/Contents/MacOS/TOOL"},
			folded:     true,
		},
		{
			name:       "mixed case Windows full path",
			configured: []string{`C:\Apps\MyTool.EXE`},
			paths:      []string{`c:\apps\mytool.exe`},
			folded:     true,
		},
		{
			name:       "all returned paths are scanned and second matches",
			configured: []string{"/Applications/Example.app/Contents/MacOS/WRAPPER"},
			paths: []string{
				"/Applications/Example.app/Contents/MacOS/example",
				"/Applications/Example.app/Contents/MacOS/wrapper",
			},
			folded: true,
		},
		{
			name:       "first returned path matches",
			configured: []string{"/Applications/Tool.app/Contents/MacOS/tool"},
			paths: []string{
				"/Applications/Tool.app/Contents/MacOS/TOOL",
				"/Applications/Tool.app/Contents/MacOS/other",
			},
			folded: true,
		},
		{
			name:       "different path does not match",
			configured: []string{"/usr/bin/tool"},
			paths:      []string{"/usr/bin/other"},
		},
		{
			name:       "path matching is exact apart from case",
			configured: []string{"tool"},
			paths:      []string{"/usr/bin/tool"},
		},
		{
			name:       "separator spelling is not normalized",
			configured: []string{`C:\Apps\Tool.exe`},
			paths:      []string{"C:/Apps/Tool.exe"},
		},
		{
			name:       "simple Unicode lowercase across full path",
			configured: []string{"/BIN/ÄPFEL"},
			paths:      []string{"/bin/äpfel"},
			folded:     true,
		},
		{
			name:       "duplicate spellings preserve raw description",
			configured: []string{"/Applications/Tool", "/applications/tool", "/APPLICATIONS/TOOL"},
			paths:      []string{"/applications/TOOL"},
			folded:     true,
		},
		{
			name:       "no process paths",
			configured: []string{"/usr/bin/tool"},
			paths:      nil,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			configured := append([]string(nil), testCase.configured...)
			paths := append([]string(nil), testCase.paths...)
			item := NewProcessPathItem(configured)
			metadata := processCaseContext(paths...)

			require.Equal(t, testCase.exact || folding && testCase.folded, item.Match(metadata))
			require.Equal(t, configured, item.processes, "constructor must preserve source spelling")
			require.Equal(t, paths, metadata.ProcessInfo.ProcessPaths, "matching must not rewrite metadata")
			var description string
			if len(configured) == 1 {
				description = "process_path=" + configured[0]
			} else {
				description = "process_path=[" + strings.Join(configured, " ") + "]"
			}
			require.Equal(t, description, item.String())
		})
	}
}

func TestProcessPathPackageFallbackKeepsRawAndroidName(t *testing.T) {
	t.Parallel()

	metadata := &adapter.InboundContext{
		ProcessInfo: &adapter.ConnectionOwner{PackageNames: []string{"com.example.Tool"}},
	}
	exact := NewProcessPathItem([]string{"com.example.Tool"})
	differentCase := NewProcessPathItem([]string{"com.example.tool"})

	require.Equal(t, C.IsAndroid, exact.Match(metadata), "package fallback is Android-only")
	require.False(t, differentCase.Match(metadata), "package names are not case-folded")
	require.False(t, NewProcessItem([]string{"com.example.Tool"}).Match(metadata),
		"package fallback belongs only to ProcessPathItem")
	require.Equal(t, []string{"com.example.Tool"}, metadata.ProcessInfo.PackageNames)
	require.Equal(t, "process_path=com.example.Tool", exact.String())
}

func TestProcessPathRegexRemainsRawAndCaseSensitive(t *testing.T) {
	t.Parallel()

	pattern := `/Applications/Tool.app/Contents/MacOS/tool\.exe$`
	raw, err := NewProcessPathRegexItem([]string{pattern})
	require.NoError(t, err)
	insensitive, err := NewProcessPathRegexItem([]string{"(?i)" + pattern})
	require.NoError(t, err)

	paths := []string{
		"/Applications/Other.app/Contents/MacOS/tool.exe",
		"/Applications/Tool.app/Contents/MacOS/TOOL.EXE",
	}
	metadata := processCaseContext(paths...)
	require.False(t, raw.Match(metadata), "regex must stay case-sensitive on folding platforms")
	require.True(t, insensitive.Match(metadata), "an explicit (?i) pattern keeps its own semantics")
	require.Equal(t, paths, metadata.ProcessInfo.ProcessPaths, "regex must not rewrite metadata")
	require.Equal(t, "process_path_regex="+pattern, raw.String())
}

func TestProcessItemsRejectNilProcessInfo(t *testing.T) {
	t.Parallel()

	metadata := &adapter.InboundContext{}
	require.False(t, NewProcessItem([]string{"tool"}).Match(metadata))
	require.False(t, NewProcessPathItem([]string{"/usr/bin/tool"}).Match(metadata))
}
