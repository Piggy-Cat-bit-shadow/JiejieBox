//go:build windows || linux

package main

// Wiring coverage for the restricted daemon's file manager: the real
// restrictedFileManager must satisfy filemanager.Manager (the registration in
// insecure_mode_{windows,linux}.go asserts it at compile time), must open the
// receive directory through the working directory's handle, and must keep the
// two modes the security policy distinguishes:
//
//   - restricted: only paths inside the working directory open, and a link that
//     resolves outside it is refused;
//   - insecure mode: the configured path is the policy, so an external
//     directory opens.
//
// The daemon chdirs into workingDirectory before registering the policy, so the
// test does the same and restores the process directory afterwards.

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sagernet/sing/service/filemanager"

	"github.com/stretchr/testify/require"
)

var _ filemanager.Manager = (*restrictedFileManager)(nil)

func TestRestrictedFileManagerOpenRoot(t *testing.T) {
	workdir := t.TempDir()
	outside := t.TempDir()
	receive := filepath.Join(workdir, "Taildrop")
	require.NoError(t, os.Mkdir(receive, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(outside, "outside.txt"), []byte("external"), 0o600))

	previousWorkingDirectory := workingDirectory
	workingDirectory = workdir
	previousDirectory, err := os.Getwd()
	require.NoError(t, err)
	require.NoError(t, os.Chdir(workdir))
	t.Cleanup(func() {
		workingDirectory = previousWorkingDirectory
		require.NoError(t, os.Chdir(previousDirectory))
	})

	manager := &restrictedFileManager{daemon: &Daemon{}}

	// Restricted mode: the receive directory opens through the working
	// directory handle and normal writes land there.
	root, err := manager.OpenRoot("Taildrop")
	require.NoError(t, err)
	require.NoError(t, root.WriteFile("inside.txt", []byte("inside"), 0o600))
	require.NoError(t, root.Close())
	content, err := os.ReadFile(filepath.Join(receive, "inside.txt"))
	require.NoError(t, err)
	require.Equal(t, "inside", string(content))

	// Restricted mode: the working directory itself is a valid receive root and
	// resolves to "." beneath its own handle.
	root, err = manager.OpenRoot(workdir)
	require.NoError(t, err)
	require.NoError(t, root.WriteFile("working-directory.txt", []byte("workdir"), 0o600))
	require.NoError(t, root.Close())
	content, err = os.ReadFile(filepath.Join(workdir, "working-directory.txt"))
	require.NoError(t, err)
	require.Equal(t, "workdir", string(content))

	// Restricted mode: an external root is refused by the policy.
	_, err = manager.OpenRoot(outside)
	require.Error(t, err, "an external root must be refused while insecure mode is off")

	// Restricted mode: a link inside the working directory that resolves
	// outside it is refused too.
	linkPath := filepath.Join(workdir, "external-link")
	if linkErr := os.Symlink(outside, linkPath); linkErr != nil {
		t.Logf("this environment cannot create directory symlinks, external-link sub-case not exercised: %v", linkErr)
	} else {
		_, err = manager.OpenRoot("external-link")
		require.Error(t, err, "a link that resolves outside the working directory must be refused")
	}

	// Insecure mode: the same external root opens, because the configured path
	// is the whole policy there.
	require.NoError(t, updateDaemonSettings(workdir, func(settings *daemonSettings) {
		settings.InsecureModeEnabled = true
	}))
	root, err = manager.OpenRoot(outside)
	require.NoError(t, err)
	require.NoError(t, root.WriteFile("insecure.txt", []byte("insecure"), 0o600))
	require.NoError(t, root.Close())
	content, err = os.ReadFile(filepath.Join(outside, "insecure.txt"))
	require.NoError(t, err)
	require.Equal(t, "insecure", string(content))
}
