package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestNoShippedVariantSelectsTheStdlibH2Wrap guards a measured link failure, not a preference.
//
// `client_h2_wrap.go` carries //go:linkname declarations against net/http internals. On Go 1.27.4 the target of one of them
// (net/http.http2RoundTrip) does not exist, so compiling that file is fine but LINKING a test binary fails:
//
//	link: github.com/sagernet/sing-box/transport/http: invalid reference to net/http.http2RoundTrip
//
// The shipped variants select the legacy implementation by NOT naming `http2stdlibwrap` (the legacy file's constraint
// contains !http2stdlibwrap), and the three release profiles name `http2legacy` explicitly. This test pins both facts so a
// future tag edit cannot quietly move the product onto the wrap path and turn a working build into a link error.
func TestNoShippedVariantSelectsTheStdlibH2Wrap(t *testing.T) {
	for _, variant := range []string{"android-main", "android-legacy", "apple"} {
		t.Run(variant, func(t *testing.T) {
			if HasBuildTag(variant, "http2stdlibwrap") {
				t.Fatalf("variant %s selects the stdlib HTTP/2 wrap; its linkname target does not exist on this "+
					"toolchain and the artifact will fail to link (measured on Go 1.27.4)", variant)
			}
		})
	}

	root := repoRoot(t)
	for _, name := range []string{"DEFAULT_BUILD_TAGS", "DEFAULT_BUILD_TAGS_OTHERS", "DEFAULT_BUILD_TAGS_WINDOWS"} {
		content, err := os.ReadFile(filepath.Join(root, "release", name))
		if err != nil {
			t.Fatal(err)
		}
		text := string(content)
		if strings.Contains(text, "http2stdlibwrap") {
			t.Fatalf("release/%s names http2stdlibwrap; see the link failure above", name)
		}
		if !strings.Contains(text, "http2legacy") {
			t.Fatalf("release/%s must name http2legacy: it is what pins the shipped HTTP/2 implementation", name)
		}
	}
}
