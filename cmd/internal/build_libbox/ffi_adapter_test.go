package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sagernet/sing-box/cmd/internal/applebuildtags"
	"github.com/sagernet/sing-box/cmd/internal/mobilebuildtags"
	"github.com/sagernet/sing-box/cmd/internal/modlayout"
)

func TestBuildWorkDirectoryIsIsolatedAndNotEnumerable(t *testing.T) {
	root := repoRoot(t)
	workDir := libboxWorkDir(root)
	if filepath.Clean(workDir) == filepath.Clean(root) {
		t.Fatalf("build work directory %s equals the module root", workDir)
	}
	if !strings.HasPrefix(workDir, root+string(filepath.Separator)) {
		t.Fatalf("build work directory %s is not inside the module root %s", workDir, root)
	}
	relative, err := filepath.Rel(root, workDir)
	if err != nil {
		t.Fatal(err)
	}
	if first := strings.TrimPrefix(filepath.ToSlash(relative), "./")[0]; first != '.' && first != '_' {
		t.Errorf("build work directory %q does not begin with '.' or '_'", relative)
	}
	if generated, denied := modlayout.GeneratedRootOf(relative); !denied || generated != relative {
		t.Errorf("build work directory %q is not listed by name in modlayout.GeneratedRoots (%q, %v)", relative, generated, denied)
	}
}

func TestSingFFIArgumentsNamePlatformVariablesAndConfig(t *testing.T) {
	savedRoot := rootDir
	rootDir = repoRoot(t)
	defer func() { rootDir = savedRoot }()
	savedDebug := debugEnabled
	debugEnabled = false
	defer func() { debugEnabled = savedDebug }()

	args := singFFIArgs("android-main", "android/arm64", []string{
		"VERSION=1.2.3",
		"COMMIT=abc123",
		"OUT=/tmp/out",
		"GODEBUG=compat",
	})
	joined := strings.Join(args, " ")
	for _, required := range []string{
		"--platform android-main",
		"--set VERSION=1.2.3",
		"--set COMMIT=abc123",
		"--set OUT=/tmp/out",
		"--set GODEBUG=compat",
		"--target android/arm64",
		filepath.Join(rootDir, ffiConfigPath),
	} {
		if !strings.Contains(joined, required) {
			t.Errorf("sing-ffi arguments %q do not contain %q", joined, required)
		}
	}
	if strings.Contains(joined, "gomobile") {
		t.Fatalf("sing-ffi arguments still mention gomobile: %s", joined)
	}

	debugEnabled = true
	debugArgs := singFFIArgs("apple", "", nil)
	if !slices.Contains(debugArgs, "--debug") {
		t.Fatalf("debug build did not pass --debug: %v", debugArgs)
	}
}

func TestProvenanceRecordsTheSingFFIToolchain(t *testing.T) {
	lines := toolchainProvenanceLines()
	joined := strings.Join(lines, "\n")
	for _, key := range []string{
		"toolchain.sing_ffi=",
		"toolchain.go=",
		"toolchain.kotlin=",
		"toolchain.ndk=",
		"toolchain.jdk=",
	} {
		if !strings.Contains(joined, key) {
			t.Errorf("toolchain provenance does not record %s:\n%s", key, joined)
		}
	}
	if !strings.Contains(joined, "github.com/sagernet/sing-ffi@") {
		t.Errorf("toolchain.sing_ffi does not name the pinned sing-ffi module:\n%s", joined)
	}
	if strings.Contains(joined, "gomobile") {
		t.Errorf("toolchain provenance still mentions gomobile:\n%s", joined)
	}
}

func TestNormalizeAppleTargetsFollowsTheForkDelivery(t *testing.T) {
	defaults, err := normalizeAppleTargets("")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(defaults, ",") != defaultAppleTargets {
		t.Fatalf("default Apple targets = %v, want %s", defaults, defaultAppleTargets)
	}
	if _, err := normalizeAppleTargets("ios,macos"); err == nil {
		t.Fatal("the fat ios,macos target was accepted; this fork ships arm64 slices only")
	}
	if _, err := normalizeAppleTargets("tvos/arm64"); err == nil {
		t.Fatal("an undelivered tvOS target was accepted")
	}
	if _, err := normalizeAppleTargets("ios/simulator/arm64"); err == nil {
		t.Fatal("an undelivered simulator target was accepted")
	}
}

type ffiConfig struct {
	Version   int               `json:"version"`
	Name      string            `json:"name"`
	Package   string            `json:"package"`
	Exclude   []string          `json:"exclude"`
	Variables map[string]string `json:"variables"`
	Build     struct {
		Tags     []string `json:"tags"`
		LDFlags  string   `json:"ldflags"`
		BuildVCS *bool    `json:"buildvcs"`
		Trimpath bool     `json:"trimpath"`
	} `json:"build"`
	Platforms []struct {
		ID            string   `json:"id"`
		Type          string   `json:"type"`
		Targets       []string `json:"targets"`
		Format        string   `json:"format"`
		Output        string   `json:"output"`
		TagsAppend    []string `json:"tags_append"`
		TagsRemove    []string `json:"tags_remove"`
		LDFlagsAppend string   `json:"ldflags_append"`
		Overrides     []struct {
			Match struct {
				OS string `json:"os"`
			} `json:"match"`
			TagsAppend []string `json:"tags_append"`
		} `json:"overrides"`
	} `json:"platforms"`
}

func loadFFIConfig(t *testing.T) ffiConfig {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(repoRoot(t), "experimental", "libbox", "ffi.json"))
	if err != nil {
		t.Fatal(err)
	}
	var config ffiConfig
	if err = json.Unmarshal(data, &config); err != nil {
		t.Fatal(err)
	}
	return config
}

func applyTags(base []string, remove []string, appendTags []string) []string {
	tags := slices.DeleteFunc(slices.Clone(base), func(tag string) bool { return slices.Contains(remove, tag) })
	for _, tag := range appendTags {
		if !slices.Contains(tags, tag) {
			tags = append(tags, tag)
		}
	}
	return tags
}

func TestFFIJSONKeepsForkTagContract(t *testing.T) {
	config := loadFFIConfig(t)
	if config.Version != 2 || config.Name != "Libbox" || config.Package != "." {
		t.Fatalf("unexpected ffi.json identity: version=%d name=%q package=%q", config.Version, config.Name, config.Package)
	}
	if !slices.Equal(config.Exclude, []string{"NewLeakReporter", "OOMRecorderOptions", "PowerReportOptions"}) {
		t.Fatalf("exclude = %v, want the unsupported option types and leak reporter factory", config.Exclude)
	}
	base := config.Build.Tags
	wantBase := []string{
		"with_quic", "with_utls", "with_naive_outbound", "with_xhttp", "with_trusttunnel",
		"with_clash_api", "badlinkname", "tfogo_checklinkname0", "grpcnotrace", "http2legacy",
	}
	if !slices.Equal(base, wantBase) {
		t.Fatalf("build.tags = %v, want the retained v0.1.75 Lite whitelist %v", base, wantBase)
	}
	for _, removed := range []string{
		"with_wireguard", "with_awg", "with_tailscale", "with_openvpn", "with_openconnect",
		"with_ikev2", "with_sstp", "with_usbip", "with_dhcp", "with_acme", "with_ccm", "with_ocm",
		"with_cloudflared",
	} {
		if slices.Contains(base, removed) {
			t.Errorf("build.tags unexpectedly carries removed Lite tag %s", removed)
		}
	}
	for _, tag := range base {
		if strings.HasPrefix(tag, "ts_omit_") {
			t.Errorf("build.tags unexpectedly carries removed Tailscale tag %s", tag)
		}
	}
	if slices.Contains(base, "with_gvisor") {
		t.Fatal("build.tags carries with_gvisor")
	}
	if slices.Contains(base, "with_low_memory") {
		t.Fatal("with_low_memory must be scoped per target, not global")
	}
	for _, value := range []string{config.Variables["GODEBUG"], config.Variables["APPLE_GODEBUG"]} {
		for _, setting := range []string{"multipathtcp=0", "tlssha1=1", "tlssecpmlkem=0", "tlsdemote256ecc=0", "tracebacklabels=0", "x509sslcertoverrideplatform=0"} {
			if !strings.Contains(value, setting) {
				t.Errorf("godebug default %q is missing %s", value, setting)
			}
		}
	}
	if !strings.Contains(config.Variables["APPLE_GODEBUG"], "memprofilerate=0,adaptivestackstart=0") {
		t.Fatalf("APPLE_GODEBUG does not carry the Apple startup policy: %q", config.Variables["APPLE_GODEBUG"])
	}
	for _, required := range []string{"constant.Version=${VERSION}", "constant.Commit=${COMMIT}", "-checklinkname=0"} {
		if !strings.Contains(config.Build.LDFlags, required) {
			t.Errorf("build.ldflags %q is missing %s", config.Build.LDFlags, required)
		}
	}

	platforms := make(map[string]int)
	for index, platform := range config.Platforms {
		platforms[platform.ID] = index
	}
	androidMain := config.Platforms[platforms["android-main"]]
	androidLegacy := config.Platforms[platforms["android-legacy"]]
	if androidMain.Output != "${OUT}/libbox.aar" || androidLegacy.Output != "${OUT}/libbox-legacy.aar" {
		t.Fatalf("Android output names = %q, %q", androidMain.Output, androidLegacy.Output)
	}
	if !slices.Equal(applyTags(base, androidMain.TagsRemove, androidMain.TagsAppend), ResolveBuildTags("android-main")) {
		t.Fatalf("android-main tags in ffi.json disagree with ResolveBuildTags:\n%v\n%v",
			applyTags(base, androidMain.TagsRemove, androidMain.TagsAppend), ResolveBuildTags("android-main"))
	}
	if !slices.Equal(applyTags(base, androidLegacy.TagsRemove, androidLegacy.TagsAppend), ResolveBuildTags("android-legacy")) {
		t.Fatalf("android-legacy tags in ffi.json disagree with ResolveBuildTags:\n%v\n%v",
			applyTags(base, androidLegacy.TagsRemove, androidLegacy.TagsAppend), ResolveBuildTags("android-legacy"))
	}
	for _, platformID := range []string{"android-main", "android-legacy"} {
		if !strings.Contains(config.Platforms[platforms[platformID]].LDFlagsAppend, "runtime.godebugDefault=${GODEBUG}") {
			t.Errorf("%s does not link the fork GODEBUG defaults", platformID)
		}
	}

	appleIndex, ok := platforms["apple"]
	if !ok {
		t.Fatal("ffi.json has no apple platform")
	}
	apple := config.Platforms[appleIndex]
	if !slices.Equal(apple.Targets, []string{"ios/arm64", "macos/arm64"}) {
		t.Fatalf("apple targets = %v; the fork delivers only ios/arm64 and macos/arm64", apple.Targets)
	}
	if !strings.Contains(apple.LDFlagsAppend, "runtime.godebugDefault=${APPLE_GODEBUG}") {
		t.Fatal("apple does not link the startup-policy GODEBUG defaults")
	}
	for _, target := range []string{"ios", "macos"} {
		tags := applyTags(base, nil, nil)
		for _, override := range apple.Overrides {
			if override.Match.OS == target {
				tags = applyTags(tags, nil, override.TagsAppend)
			}
		}
		slices.Sort(tags)
		want := applebuildtags.FullDeploymentTags(target)
		if !slices.Equal(tags, want) {
			t.Errorf("%s ffi.json tags = %v, want %v", target, tags, want)
		}
		if target == "macos" && slices.Contains(tags, mobilebuildtags.LowMemoryTag) {
			t.Fatal("macOS gained with_low_memory")
		}
		if target == "ios" && !slices.Contains(tags, mobilebuildtags.LowMemoryTag) {
			t.Fatal("iOS lost with_low_memory")
		}
	}
	if _, ok := platforms["windows"]; ok {
		t.Fatal("ffi.json enables the Windows csharp platform although this fork's Windows deliverable is the boxdd daemon")
	}
}
