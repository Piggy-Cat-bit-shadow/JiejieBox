// Command overlaymerge is invoked by the runtime-overlay `go` shim when the go
// invocation already carries its own -overlay flag (sing-ffi always passes one
// for its generated bindings source). It merges the runtime overlay into that
// overlay instead of letting one -overlay silently replace the other.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

type overlayFile struct {
	Replace map[string]string `json:"Replace"`
}

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) < 4 {
		fmt.Fprintln(os.Stderr, "usage: go-overlay-merge <go> <runtime-overlay> <injection-log> <subcommand> [args...]")
		return 2
	}
	realGo, runtimeOverlay, logPath, subcommand := args[0], args[1], args[2], args[3]
	originalArgs := args[4:]
	if err := recordInjection(logPath, subcommand); err != nil {
		fmt.Fprintln(os.Stderr, "go-overlay-merge:", err)
		return 1
	}
	goArgs, cleanup, err := buildGoArgs(runtimeOverlay, originalArgs)
	if err != nil {
		fmt.Fprintln(os.Stderr, "go-overlay-merge:", err)
		return 1
	}
	defer cleanup()
	command := exec.Command(realGo, append([]string{subcommand}, goArgs...)...)
	command.Stdin = os.Stdin
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr
	if err = command.Run(); err != nil {
		var exitError *exec.ExitError
		if errors.As(err, &exitError) {
			return exitError.ExitCode()
		}
		fmt.Fprintln(os.Stderr, "go-overlay-merge:", err)
		return 1
	}
	return 0
}

func recordInjection(logPath, subcommand string) error {
	file, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer file.Close()
	_, err = fmt.Fprintln(file, subcommand)
	return err
}

func buildGoArgs(runtimeOverlay string, originalArgs []string) ([]string, func(), error) {
	overlays := []string{runtimeOverlay}
	cleaned := make([]string, 0, len(originalArgs))
	for index := 0; index < len(originalArgs); index++ {
		argument := originalArgs[index]
		if argument == "-overlay" {
			if index+1 >= len(originalArgs) {
				return nil, func() {}, errors.New("missing value for -overlay")
			}
			overlays = append(overlays, originalArgs[index+1])
			index++
			continue
		}
		if value, ok := strings.CutPrefix(argument, "-overlay="); ok {
			if value == "" {
				return nil, func() {}, errors.New("empty -overlay value")
			}
			overlays = append(overlays, value)
			continue
		}
		cleaned = append(cleaned, argument)
	}
	if len(overlays) == 1 {
		return append([]string{"-overlay=" + runtimeOverlay}, cleaned...), func() {}, nil
	}
	merged, err := mergeOverlays(overlays)
	if err != nil {
		return nil, func() {}, err
	}
	encoded, err := json.Marshal(merged)
	if err != nil {
		return nil, func() {}, err
	}
	file, err := os.CreateTemp("", "jiejiebox-merged-overlay-*.json")
	if err != nil {
		return nil, func() {}, err
	}
	path := file.Name()
	cleanup := func() { _ = os.Remove(path) }
	if _, err = file.Write(encoded); err != nil {
		file.Close()
		cleanup()
		return nil, func() {}, err
	}
	if err = file.Close(); err != nil {
		cleanup()
		return nil, func() {}, err
	}
	return append([]string{"-overlay=" + path}, cleaned...), cleanup, nil
}

func mergeOverlays(paths []string) (*overlayFile, error) {
	merged := &overlayFile{Replace: make(map[string]string)}
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read overlay %s: %w", path, err)
		}
		var current overlayFile
		if err = json.Unmarshal(data, &current); err != nil {
			return nil, fmt.Errorf("parse overlay %s: %w", path, err)
		}
		for source, replacement := range current.Replace {
			if existing, ok := merged.Replace[source]; ok && existing != replacement {
				return nil, fmt.Errorf("overlay conflict for %s: %s vs %s", source, existing, replacement)
			}
			merged.Replace[source] = replacement
		}
	}
	return merged, nil
}
