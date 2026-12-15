// Command build_libbox is the product-side adapter around sing-ffi.
//
// The binding generator is the pinned sing-ffi tool (go.mod's tool directive,
// configured by experimental/libbox/ffi.json), not gomobile. This command keeps the fork's build
// contract around it:
//
//   - the product tag composition and its provenance record (-print-resolved-tags,
//     libbox.provenance);
//   - the iOS runtime overlay and its verification (-runtime-overlay,
//     -print-runtime-overlay);
//   - the Apple runtime startup policy (-startup-policy, -print-startup-policy);
//   - the stable output layout the release scripts consume (_libbox_build/libbox.aar,
//     _libbox_build/libbox-legacy.aar, and the SwiftPM package _libbox_build/Libbox
//     containing Package.swift, Sources/Libbox and CLibbox.xcframework).
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"

	"github.com/sagernet/sing-box/cmd/internal/build_shared"
	"github.com/sagernet/sing-box/cmd/internal/mobilebuildtags"
	"github.com/sagernet/sing-box/cmd/internal/runtimeoverlay"
	"github.com/sagernet/sing-box/log"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/rw"
	"github.com/sagernet/sing/common/shell"
)

var (
	debugEnabled   bool
	target         string
	platform       string
	androidVariant string
)

const (
	androidVariantAll    = "all"
	androidVariantMain   = "main"
	androidVariantLegacy = "legacy"
)

const (
	libboxWorkDirName = "_libbox_build"
	ffiConfigPath     = "experimental/libbox/ffi.json"
)

const defaultAppleTargets = "ios/arm64,macos/arm64"

var (
	// printResolvedTags names a variant to report the resolved tags for, then exit.
	printResolvedTags string
	// printRuntimeOverlay names a sing-ffi/apple target list to report the resolved
	// runtime overlay mode for, then exit.
	printRuntimeOverlay string
	// printStartupPolicy reports the composed startup default and exits.
	printStartupPolicy bool
	sharedTags         []string
	debugTags          []string
)

// buildVersion is the value baked into constant.Version, and buildCommit is the
// source revision it was built from. Both are resolved ONCE here and then written
// to libbox.provenance next to the artifacts.
var (
	buildVersion string
	buildCommit  string
)

var rootDir string

func init() {
	flag.BoolVar(&debugEnabled, "debug", false, "enable debug")
	flag.StringVar(&target, "target", "android", "target platform")
	flag.StringVar(&platform, "platform", "", "specify platform")
	flag.StringVar(&printResolvedTags, "print-resolved-tags", "", "print the resolved build tags for a variant and exit")
	flag.StringVar(&androidVariant, "android-variant", androidVariantAll,
		`which Android AARs to build: "main", "legacy", or "all"`)
	flag.StringVar(&runtimeOverlayMode, "runtime-overlay", "",
		`Apple Go runtime overlay mode: base, small, cgo or both (default: the reviewed default, or $JJ_RUNTIME_OVERLAY)`)
	flag.StringVar(&printRuntimeOverlay, "print-runtime-overlay", "",
		"print the resolved runtime overlay mode for a target list and exit")
	flag.BoolVar(&printStartupPolicy, "print-startup-policy", false,
		"print the composed -X runtime.godebugDefault value for the Apple build and exit")
	flag.StringVar(&startupPolicyFlag, "startup-policy", "",
		`runtime startup defaults: memprofilerate=inherit|off|<bytes>,adaptivestackstart=inherit|on|off (default: the reviewed default, or $JJ_APPLE_STARTUP_POLICY)`)

	sharedTags = append(sharedTags, mobilebuildtags.SharedTags()...)
	debugTags = append(debugTags, "debug")
	currentTag, err := build_shared.ReadTag()
	if err != nil {
		currentTag = "unknown"
	}
	buildVersion = currentTag
	buildCommit = build_shared.ReadCommit()
}

func main() {
	flag.Parse()
	if printResolvedTags != "" {
		fmt.Println(strings.Join(ResolveBuildTags(printResolvedTags), ","))
		return
	}
	if printRuntimeOverlay != "" {
		mode, err := runtimeOverlayModeFromEnvironment()
		if err != nil {
			log.Fatal(err)
		}
		plan, err := runtimeoverlay.Resolve(mode, printRuntimeOverlay)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(plan.Mode)
		return
	}
	if printStartupPolicy {
		policy, err := startupPolicyFromEnvironment()
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(policy.GODEBUGDefaults())
		return
	}

	workingDirectory, err := os.Getwd()
	if err != nil {
		log.Fatal(E.Cause(err, "resolve the module root"))
	}
	rootDir = workingDirectory

	if target == "apple" {
		policy, err := startupPolicyFromEnvironment()
		if err != nil {
			log.Fatal(err)
		}
		appleStartupPolicy = policy
		log.Info("runtime startup policy: ", policy.String())
	}

	switch target {
	case "android":
		buildAndroid()
	case "apple":
		buildApple()
	default:
		log.Fatal("unknown -target ", target)
	}

	writeProvenance()
}

// ResolveBuildTags returns the build tags for the named shipped variant. It is the
// single source of truth for tag composition: the builders call it, the provenance
// record is written from it, and a test asserts the gVisor invariant against it.
func ResolveBuildTags(variant string) []string {
	switch variant {
	case "android-main":
		tags := append([]string{}, sharedTags...)
		tags = append(tags, mobilebuildtags.LowMemoryTags()...)
		if debugEnabled {
			tags = append(tags, debugTags...)
		}
		return tags
	case "android-legacy":
		tags := filterTags(sharedTags, "with_naive_outbound")
		tags = append(tags, mobilebuildtags.LowMemoryTags()...)
		if debugEnabled {
			tags = append(tags, debugTags...)
		}
		return tags
	case "apple":
		tags := appleCommonTags()
		if debugEnabled {
			tags = append(tags, debugTags...)
		}
		return tags
	default:
		return nil
	}
}

// HasBuildTag reports whether the resolved tag set for a variant includes a tag.
func HasBuildTag(variant, tag string) bool {
	return slices.Contains(ResolveBuildTags(variant), tag)
}

func filterTags(tags []string, exclude ...string) []string {
	excludeMap := make(map[string]bool)
	for _, tag := range exclude {
		excludeMap[tag] = true
	}
	var result []string
	for _, tag := range tags {
		if !excludeMap[tag] {
			result = append(result, tag)
		}
	}
	return result
}

func checkJavaVersion() {
	var javaPath string
	javaHome := os.Getenv("JAVA_HOME")
	if javaHome == "" {
		javaPath = "java"
	} else {
		javaPath = filepath.Join(javaHome, "bin", "java")
	}
	javaVersion, err := shell.Exec(javaPath, "--version").ReadOutput()
	if err != nil {
		log.Fatal(E.Cause(err, "check java version"))
	}
	if !strings.Contains(javaVersion, "openjdk 17") &&
		!strings.Contains(javaVersion, `"17.`) &&
		!strings.Contains(javaVersion, `"17"`) {
		log.Fatal("java version should be openjdk 17")
	}
}

func libboxWorkDir(root string) string {
	return filepath.Join(root, libboxWorkDirName)
}

// runSingFFI invokes the module's pinned `sing-ffi` tool from the module root.
//
// It builds the tool package into the work directory and executes that binary
// directly instead of going through `go tool sing-ffi`. The go command puts
// $GOROOT/bin first on PATH for commands run via a tool directive, which would
// bypass the Apple runtime-overlay shim and leave the artifact silently
// unprefixed (the `go` calls inside sing-ffi are what the shim intercepts).
func runSingFFI(args []string, env []string) error {
	workDir := libboxWorkDir(rootDir)
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		return E.Cause(err, "create build directory")
	}
	toolName := "sing-ffi"
	if runtime.GOOS == "windows" {
		toolName += ".exe"
	}
	toolPath := filepath.Join(workDir, toolName)
	buildCommand := exec.Command("go", "build", "-o", toolPath, "github.com/sagernet/sing-ffi/cmd/sing-ffi")
	buildCommand.Dir = rootDir
	buildCommand.Env = os.Environ()
	if output, err := buildCommand.CombinedOutput(); err != nil {
		return E.Cause(err, "build the pinned sing-ffi tool: ", string(output))
	}
	command := exec.Command(toolPath, append([]string{"build"}, args...)...)
	command.Dir = rootDir
	command.Stdin = os.Stdin
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr
	if env != nil {
		command.Env = env
	} else {
		command.Env = os.Environ()
	}
	return command.Run()
}

// singFFIArgs composes the arguments every build shares: the selected platform, the
// resolved project variables and the optional target filter.
func singFFIArgs(platformID string, targetFilter string, sets []string) []string {
	var args []string
	args = append(args, "--platform", platformID)
	for _, set := range sets {
		args = append(args, "--set", set)
	}
	if debugEnabled {
		args = append(args, "--debug")
	}
	if targetFilter != "" {
		args = append(args, "--target", targetFilter)
	}
	return append(args, filepath.Join(rootDir, ffiConfigPath))
}

func androidTargetFilter() string {
	if platform == "" || platform == "android" {
		return ""
	}
	return platform
}

func buildAndroid() {
	switch androidVariant {
	case androidVariantAll, androidVariantMain, androidVariantLegacy:
	default:
		log.Fatal(fmt.Sprintf("unknown -android-variant %q: want %q, %q or %q",
			androidVariant, androidVariantAll, androidVariantMain, androidVariantLegacy))
	}

	build_shared.FindSDK()
	checkJavaVersion()

	workDir := libboxWorkDir(rootDir)
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		log.Fatal(E.Cause(err, "create build directory"))
	}
	compatGODEBUG := build_shared.StartupPolicyInherit().GODEBUGDefaults()
	targetFilter := androidTargetFilter()
	type androidBuild struct {
		platformID string
		outputName string
	}
	var variants []androidBuild
	if androidVariant == androidVariantAll || androidVariant == androidVariantMain {
		variants = append(variants, androidBuild{platformID: "android-main", outputName: "libbox.aar"})
	}
	if androidVariant == androidVariantAll || androidVariant == androidVariantLegacy {
		variants = append(variants, androidBuild{platformID: "android-legacy", outputName: "libbox-legacy.aar"})
	}
	for _, variant := range variants {
		args := singFFIArgs(variant.platformID, targetFilter, []string{
			"VERSION=" + buildVersion,
			"COMMIT=" + buildCommit,
			"OUT=" + workDir,
			"GODEBUG=" + compatGODEBUG,
		})
		if err := runSingFFI(args, nil); err != nil {
			log.Fatal(err)
		}
		outputPath := filepath.Join(workDir, variant.outputName)
		if _, err := os.Stat(outputPath); err != nil {
			log.Fatal(E.Cause(err, "sing-ffi did not produce ", outputPath))
		}
		copyPath := filepath.Join(rootDir, "..", "sing-box-for-android", "app", "libs")
		if rw.IsDir(copyPath) {
			copyPath, _ = filepath.Abs(copyPath)
			err := rw.CopyFile(outputPath, filepath.Join(copyPath, variant.outputName))
			if err != nil {
				log.Fatal(err)
			}
			log.Info("copied ", variant.outputName, " to ", copyPath)
		}
	}
}

func normalizeAppleTargets(raw string) ([]string, error) {
	if strings.TrimSpace(raw) == "" {
		raw = defaultAppleTargets
	}
	var targets []string
	for _, item := range strings.Split(raw, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		if !slices.Contains([]string{"ios/arm64", "macos/arm64"}, item) {
			return nil, E.New("unsupported Apple target ", item, ": this fork ships ", defaultAppleTargets)
		}
		if slices.Contains(targets, item) {
			return nil, E.New("duplicate Apple target ", item)
		}
		targets = append(targets, item)
	}
	if len(targets) == 0 {
		return nil, E.New("no Apple target selected")
	}
	return targets, nil
}

func appleTargetFilter(targets []string) string {
	if len(targets) == 1 {
		return targets[0]
	}
	return ""
}

func buildApple() {
	targets, err := normalizeAppleTargets(platform)
	if err != nil {
		log.Fatal(err)
	}
	bindTarget := strings.Join(targets, ",")

	err = prepareRuntimeOverlay(bindTarget)
	if err != nil {
		log.Fatal(err)
	}
	if appleRuntimeOverlay != nil {
		defer appleRuntimeOverlay.Close()
	}

	workDir := libboxWorkDir(rootDir)
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		log.Fatal(E.Cause(err, "create build directory"))
	}
	args := singFFIArgs("apple", appleTargetFilter(targets), []string{
		"VERSION=" + buildVersion,
		"COMMIT=" + buildCommit,
		"OUT=" + workDir,
		"APPLE_GODEBUG=" + appleStartupPolicy.GODEBUGDefaults(),
	})
	// sing-ffi's build cache does not include PATH, and the runtime overlay reaches
	// the compiler only through the shim directory on PATH. A cached artifact from a
	// run without the shim would otherwise satisfy a cache hit and fail the marker
	// verification after the fact; force a rebuild whenever an overlay is planned.
	if appleRuntimeOverlay != nil {
		args = append(args, "--rebuild")
	}
	env := os.Environ()
	if appleRuntimeOverlay != nil {
		env = appleRuntimeOverlay.Env
	}
	if err := runSingFFI(args, env); err != nil {
		log.Fatal(err)
	}

	// sing-ffi emits a Swift package at ${OUT}/Libbox containing Package.swift,
	// Sources/Libbox/Bindings.swift and CLibbox.xcframework. The release scripts
	// consume that package directory directly and install it into the client's
	// Frameworks/Libbox; there is no second xcframework copy to drift from it.
	packageDir := filepath.Join(workDir, "Libbox")
	generatedFramework := filepath.Join(packageDir, "CLibbox.xcframework")
	if _, statErr := os.Stat(generatedFramework); statErr != nil {
		log.Fatal(E.Cause(statErr, "sing-ffi did not produce ", generatedFramework))
	}

	if appleRuntimeOverlay != nil {
		if err := verifyRuntimeOverlay(appleRuntimeOverlay, generatedFramework); err != nil {
			log.Fatal(err)
		}
	}

	if rw.IsDir(filepath.Join(rootDir, "..", "sing-box-for-apple")) {
		targetDir, _ := filepath.Abs(filepath.Join(rootDir, "..", "sing-box-for-apple", "Frameworks", "Libbox"))
		_ = os.RemoveAll(targetDir)
		if err := copyTree(packageDir, targetDir); err != nil {
			log.Fatal(err)
		}
		log.Info("copied to ", targetDir)
	}
}

func copyTree(source, destination string) error {
	return filepath.WalkDir(source, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		relative, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		targetPath := filepath.Join(destination, relative)
		if entry.IsDir() {
			return os.MkdirAll(targetPath, 0o755)
		}
		if entry.Type()&os.ModeSymlink != 0 {
			link, err := os.Readlink(path)
			if err != nil {
				return err
			}
			return os.Symlink(link, targetPath)
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		input, err := os.Open(path)
		if err != nil {
			return err
		}
		defer input.Close()
		output, err := os.OpenFile(targetPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode().Perm())
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(output, input)
		closeErr := output.Close()
		if copyErr != nil {
			return copyErr
		}
		return closeErr
	})
}

// sortedTagVariants lists the variants this builder CAN produce, in a stable order,
// for the provenance record. The record answers "what tags does the variant carry",
// not only the subset a given invocation built.
func sortedTagVariants() []string {
	return []string{"android-main", "android-legacy", "apple"}
}

func writeProvenance() {
	content := "commit=" + buildCommit + "\n" +
		"version=" + buildVersion + "\n"
	for _, variant := range sortedTagVariants() {
		content += "tags." + variant + "=" + strings.Join(ResolveBuildTags(variant), ",") + "\n"
	}
	for _, line := range toolchainProvenanceLines() {
		content += line + "\n"
	}
	for _, line := range runtimeOverlayProvenanceLines() {
		content += line + "\n"
	}
	for _, line := range startupPolicyProvenanceLines() {
		content += line + "\n"
	}
	for _, name := range []string{"libbox.provenance", filepath.Join("..", "sing-box-for-android", "app", "libs", "libbox.provenance")} {
		if dir := filepath.Dir(name); dir != "." {
			if info, err := os.Stat(dir); err != nil || !info.IsDir() {
				continue
			}
		}
		if err := os.WriteFile(name, []byte(content), 0o644); err != nil {
			log.Warn("write ", name, ": ", err)
			continue
		}
		log.Info("wrote ", name, " (commit=", buildCommit, " version=", buildVersion, ")")
	}
}

// toolchainProvenanceLines records the generators and native toolchains that
// produced the artifact, so a reader can attribute the bytes without inferring
// versions from the workflow file that happened to run. The Android client's
// verifyLibboxProvenance reads commit/version/tags.* only; these keys are
// additive provenance and never matched by a consumer.
func toolchainProvenanceLines() []string {
	return []string{
		"toolchain.sing_ffi=" + singFFIModuleVersion(),
		"toolchain.go=" + runtime.Version(),
		"toolchain.kotlin=" + firstToolVersion("kotlinc", "-version"),
		"toolchain.ndk=" + androidNDKVersion(),
		"toolchain.jdk=" + firstToolVersion("java", "--version"),
	}
}

func singFFIModuleVersion() string {
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, dependency := range info.Deps {
			if dependency.Path == "github.com/sagernet/sing-ffi" {
				if dependency.Replace != nil && dependency.Replace.Version != "" {
					return dependency.Replace.Path + "@" + dependency.Replace.Version
				}
				return dependency.Path + "@" + dependency.Version
			}
		}
	}
	// The tool directive's module is not necessarily linked into this command's build info
	// (the command builds and runs the sing-ffi package instead of importing it). Read
	// the module pin from go.mod, which is the same source `go tool` resolves.
	directory, err := os.Getwd()
	if err == nil {
		if rootDir != "" {
			directory = rootDir
		}
		for {
			content, readErr := os.ReadFile(filepath.Join(directory, "go.mod"))
			if readErr == nil {
				for _, line := range strings.Split(string(content), "\n") {
					fields := strings.Fields(line)
					if len(fields) >= 2 && fields[0] == "github.com/sagernet/sing-ffi" {
						return fields[0] + "@" + fields[1]
					}
				}
				break
			}
			parent := filepath.Dir(directory)
			if parent == directory {
				break
			}
			directory = parent
		}
	}
	return "unknown"
}

func firstToolVersion(name string, arguments ...string) string {
	output, err := exec.Command(name, arguments...).CombinedOutput()
	if err != nil && len(output) == 0 {
		return "unknown"
	}
	line := strings.TrimSpace(strings.Split(string(output), "\n")[0])
	line = strings.TrimSpace(strings.TrimPrefix(line, "info:"))
	line = strings.Map(func(character rune) rune {
		if character < 0x20 || character == 0x7f {
			return -1
		}
		return character
	}, line)
	if line == "" {
		return "unknown"
	}
	return line
}

func androidNDKVersion() string {
	for _, root := range []string{os.Getenv("ANDROID_NDK_HOME"), os.Getenv("ANDROID_NDK_ROOT")} {
		if root == "" {
			continue
		}
		content, err := os.ReadFile(filepath.Join(root, "source.properties"))
		if err == nil {
			for _, line := range strings.Split(string(content), "\n") {
				key, value, found := strings.Cut(line, "=")
				if found && strings.TrimSpace(key) == "Pkg.Revision" {
					return strings.TrimSpace(value)
				}
			}
		}
		return filepath.Base(root)
	}
	return "unknown"
}
