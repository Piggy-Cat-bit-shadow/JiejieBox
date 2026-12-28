//go:build with_tailscale && linux

package tailssh

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
)

var _ func(string, []string, []string, string, int, int, []int) (*os.File, *os.Process, error) = StartSocketpairProcess
var _ func(string, []string, []string, string, int, int, []int) (*os.File, *os.File, *os.Process, error) = StartSocketpairProcessWithStderr

type b312AllReadResult struct {
	data []byte
	err  error
}

func readShellAll(t *testing.T, reader io.Reader) ([]byte, error) {
	t.Helper()
	result := make(chan b312AllReadResult, 1)
	go func() {
		data, err := io.ReadAll(reader)
		result <- b312AllReadResult{data: data, err: err}
	}()
	select {
	case got := <-result:
		return got.data, got.err
	case <-time.After(10 * time.Second):
		t.Fatal("timed out reading shell stream")
		return nil, nil
	}
}

func writeB312SFTPServer(t *testing.T) string {
	t.Helper()
	script := filepath.Join(t.TempDir(), "sftp-server")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nprintf 'diagnostic\\n' >&2\nprintf '\\000\\000\\000\\005\\002\\000\\000\\000\\003'\n"), 0o700); err != nil {
		t.Fatalf("write SFTP probe server: %v", err)
	}
	return script
}

func TestSFTPCommandSuppressesMergedStreamAndForwardsSeparatedDiagnostics(t *testing.T) {
	script := writeB312SFTPServer(t)
	frame := []byte{0, 0, 0, 5, 2, 0, 0, 0, 3}

	t.Run("default suppresses merged legacy stream", func(t *testing.T) {
		command := sftpCommand(script, "/bin/sh")
		if !strings.Contains(command, "2>/dev/null") {
			t.Fatalf("default SFTP command lacks suppression: %q", command)
		}
		shell, err := OpenSocketpairShellWithMergedStderr(
			"/bin/sh", []string{"sh", "-c", command}, os.Environ(), "/",
			os.Getuid(), os.Getgid(), nil,
		)
		if err != nil {
			t.Fatalf("open merged shell: %v", err)
		}
		defer shell.Close()
		if shell.Stderr() != nil {
			t.Fatal("merged legacy shell unexpectedly has separate stderr")
		}
		payload, err := readShellAll(t, shell)
		if err != nil {
			t.Fatalf("read merged shell: %v", err)
		}
		if status, err := shell.Wait(); err != nil || status != 0 {
			t.Fatalf("wait merged shell: status=%d err=%v", status, err)
		}
		if !bytes.Equal(payload, frame) {
			t.Fatalf("SFTP frame corrupted by legacy merged stream: %x", payload)
		}
	})

	t.Run("explicit separated stream forwards diagnostic", func(t *testing.T) {
		command := sftpCommand(script, "/bin/sh", true)
		if strings.Contains(command, "2>/dev/null") {
			t.Fatalf("separate SFTP command unexpectedly suppresses stderr: %q", command)
		}
		shell, err := OpenSocketpairShell(
			"/bin/sh", []string{"sh", "-c", command}, os.Environ(), "/",
			os.Getuid(), os.Getgid(), nil,
		)
		if err != nil {
			t.Fatalf("open separated shell: %v", err)
		}
		defer shell.Close()
		stderrFile := shell.Stderr()
		if stderrFile == nil {
			t.Fatal("separated shell has no stderr stream")
		}
		payload, err := readShellAll(t, shell)
		if err != nil {
			t.Fatalf("read separated shell: %v", err)
		}
		diagnostic, err := readShellAll(t, stderrFile)
		if err != nil {
			t.Fatalf("read separated stderr: %v", err)
		}
		if status, err := shell.Wait(); err != nil || status != 0 {
			t.Fatalf("wait separated shell: status=%d err=%v", status, err)
		}
		if !bytes.Equal(payload, frame) {
			t.Fatalf("SFTP frame corrupted on separated stream: %x", payload)
		}
		if string(diagnostic) != "diagnostic\n" {
			t.Fatalf("separated diagnostic = %q, want %q", diagnostic, "diagnostic\n")
		}
	})
}

func TestDirectBackendOpenSFTPSessionForwardsSeparatedDiagnostic(t *testing.T) {
	script := writeB312SFTPServer(t)
	frame := []byte{0, 0, 0, 5, 2, 0, 0, 0, 3}
	request := shellRequest{
		User: &adapter.PlatformUser{
			Shell:   "/bin/sh",
			HomeDir: "/",
			Uid:     os.Getuid(),
			Gid:     os.Getgid(),
		},
		Env: os.Environ(),
	}
	session, err := (&directShellBackend{}).OpenSFTPSession(request, script)
	if err != nil {
		t.Fatalf("open direct SFTP session: %v", err)
	}
	defer session.Close()
	if session.Stderr() == nil {
		t.Fatal("direct non-PTY SFTP session has no separate stderr")
	}
	payload, err := readShellAll(t, session)
	if err != nil {
		t.Fatalf("read direct SFTP payload: %v", err)
	}
	diagnostic, err := readShellAll(t, session.Stderr())
	if err != nil {
		t.Fatalf("read direct SFTP stderr: %v", err)
	}
	if status, err := session.Wait(); err != nil || status != 0 {
		t.Fatalf("wait direct SFTP session: status=%d err=%v", status, err)
	}
	if !bytes.Equal(payload, frame) {
		t.Fatalf("direct SFTP frame = %x", payload)
	}
	if string(diagnostic) != "diagnostic\n" {
		t.Fatalf("direct SFTP diagnostic = %q", diagnostic)
	}
}

type b312LegacySFTPPlatform struct {
	adapter.PlatformInterface
	command string
}

func (p *b312LegacySFTPPlatform) OpenShellSession(_ *adapter.PlatformUser, command string, _ []string, _ string, _ int32, _ int32) (adapter.ShellSession, error) {
	p.command = command
	return nil, os.ErrInvalid
}

func TestPlatformBackendWithoutAtomicSFTPSupportSuppressesStderr(t *testing.T) {
	platform := &b312LegacySFTPPlatform{}
	request := shellRequest{
		User: &adapter.PlatformUser{Shell: "/bin/sh"},
		Env:  os.Environ(),
	}
	_, err := (&platformShellBackend{platform: platform}).OpenSFTPSession(request, "/usr/lib/sftp-server")
	if !errors.Is(err, os.ErrInvalid) {
		t.Fatalf("legacy platform SFTP error = %v, want os.ErrInvalid", err)
	}
	if !strings.Contains(platform.command, "2>/dev/null") {
		t.Fatalf("legacy platform SFTP command lacks suppression: %q", platform.command)
	}
}
