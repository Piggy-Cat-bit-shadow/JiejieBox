package runtimeoverlay

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// sing-ffi always builds its generated bindings with `go build -overlay=...`.
// The runtime overlay shim must merge the two overlays instead of letting the
// later -overlay replace the runtime one. This test proves both replacements
// reach the compiler through the real shim and the real merger helper.
func TestGoShimMergesItsOverlayWithAnExistingOverlay(t *testing.T) {
	if testing.Short() {
		t.Skip("this test builds a module through the shim; -short skips it")
	}
	shell := posixShell(t)
	realGo := goBinary(t)
	toolchain := hostToolchain(t)
	baseEnv := append(os.Environ(), "GOROOT="+toolchain.GOROOT, "GOTOOLCHAIN=local", "GOFLAGS=", "GO111MODULE=on")

	moduleDir := t.TempDir()
	overlayDir := t.TempDir()
	original := "package main\n\nfunc main() { println(\"ORIGINAL\") }\n"
	runtimeMain := "package main\n\nfunc main() { println(\"RUNTIME+\" + generated()) }\n"
	diskGenerated := "package main\n\nfunc generated() string { return \"DISK\" }\n"
	overlaidGenerated := "package main\n\nfunc generated() string { return \"GENERATED\" }\n"
	if err := os.WriteFile(filepath.Join(moduleDir, "go.mod"), []byte("module shimmerge\n\ngo 1.26\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(moduleDir, "main.go"), []byte(original), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(moduleDir, "generated.go"), []byte(diskGenerated), 0o644); err != nil {
		t.Fatal(err)
	}
	runtimeReplacement := filepath.Join(overlayDir, "runtime_main.go")
	if err := os.WriteFile(runtimeReplacement, []byte(runtimeMain), 0o644); err != nil {
		t.Fatal(err)
	}
	generatedReplacement := filepath.Join(overlayDir, "generated_overlay.go")
	if err := os.WriteFile(generatedReplacement, []byte(overlaidGenerated), 0o644); err != nil {
		t.Fatal(err)
	}
	runtimeOverlayJSON := filepath.Join(overlayDir, "runtime-overlay.json")
	writeOverlay := func(path string, replacements map[string]string) {
		payload, err := json.Marshal(map[string]map[string]string{"Replace": replacements})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, payload, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeOverlay(runtimeOverlayJSON, map[string]string{
		filepath.Join(moduleDir, "main.go"): runtimeReplacement,
	})
	existingOverlayJSON := filepath.Join(overlayDir, "existing-overlay.json")
	writeOverlay(existingOverlayJSON, map[string]string{
		"generated.go": generatedReplacement,
	})

	shimRoot := t.TempDir()
	mergerPath := filepath.Join(shimRoot, "go-overlay-merge")
	buildHelper := exec.Command(realGo, "build", "-o", mergerPath, "./cmd/internal/runtimeoverlay/overlaymerge")
	buildHelper.Dir = repoRoot(t)
	buildHelper.Env = baseEnv
	if output, err := buildHelper.CombinedOutput(); err != nil {
		t.Fatalf("build the overlay merger helper: %v\n%s", err, output)
	}
	injectedLog := filepath.Join(shimRoot, "injections.log")
	binDir, err := WriteGoShimWithMerger(shimRoot, realGo, runtimeOverlayJSON, injectedLog, mergerPath)
	if err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(moduleDir, "probe")
	command := exec.Command(shell,
		filepath.Join(binDir, "go"),
		"build",
		"-overlay="+existingOverlayJSON,
		"-o", binary,
		".",
	)
	command.Dir = moduleDir
	command.Env = baseEnv
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("go build with both overlays failed: %v\n%s", err, output)
	}
	output, err := exec.Command(binary).CombinedOutput()
	if err != nil {
		t.Fatalf("built binary failed: %v\n%s", err, output)
	}
	if !strings.Contains(string(output), "RUNTIME+GENERATED") {
		t.Fatalf("the two overlays were not merged: binary printed %q", string(output))
	}
	data, err := os.ReadFile(injectedLog)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(strings.Fields(string(data))); got != 1 {
		t.Fatalf("injection log has %d entries, want 1", got)
	}
}
