//go:build linux && with_tailscale

package libbox

import (
	"errors"
	"io"
	"os"
	"syscall"
	"testing"

	"github.com/sagernet/sing-box/adapter"

	"golang.org/x/sys/unix"
)

var _ ShellSession = (*nativeShellSession)(nil)
var _ ShellSessionWithStderr = (*nativeShellSession)(nil)
var _ adapter.PlatformShellSFTPSession = (*platformInterfaceWrapper)(nil)

func b312DupFile(t *testing.T, fd int32, name string) *os.File {
	t.Helper()
	dupFD, err := syscall.Dup(int(fd))
	if err != nil {
		t.Fatalf("duplicate %s descriptor %d: %v", name, fd, err)
	}
	file := os.NewFile(uintptr(dupFD), name)
	t.Cleanup(func() { _ = file.Close() })
	return file
}

func TestNativeShellSessionWithStderrPTYReturnsMinusOne(t *testing.T) {
	session, err := OpenNativeShellSessionWithStderr(
		"/bin/sh",
		"/",
		[]string{"sh", "-c", "printf PTY_OK; exit 0"},
		os.Environ(),
		"xterm",
		24,
		80,
		int32(os.Getuid()),
		int32(os.Getgid()),
		nil,
	)
	if err != nil {
		t.Fatalf("open native PTY shell session: %v", err)
	}
	closed := false
	t.Cleanup(func() {
		if !closed {
			_ = session.Close()
		}
	})
	if session.StderrFD() != -1 {
		t.Fatalf("PTY StderrFD = %d, want -1", session.StderrFD())
	}
	if _, err = session.WaitExit(); err != nil {
		t.Fatalf("wait native PTY shell: %v", err)
	}
	if err = session.Close(); err != nil {
		t.Fatalf("close native PTY shell: %v", err)
	}
	closed = true
}

func TestNativePipeSessionWithStderrBorrowsDescriptor(t *testing.T) {
	session, err := OpenNativePipeSessionWithStderr(
		"/bin/sh",
		"/",
		[]string{"sh", "-c", "printf OUT; printf ERR >&2"},
		os.Environ(),
		int32(os.Getuid()),
		int32(os.Getgid()),
		nil,
	)
	if err != nil {
		t.Fatalf("open native pipe shell session: %v", err)
	}
	closed := false
	t.Cleanup(func() {
		if !closed {
			_ = session.Close()
		}
	})
	masterFD := session.MasterFD()
	stderrFD := session.StderrFD()
	if stderrFD < 0 {
		t.Fatalf("pipe StderrFD = %d, want a valid borrowed descriptor", stderrFD)
	}
	if stderrFD == masterFD {
		t.Fatalf("stdout and stderr share descriptor %d", stderrFD)
	}
	if _, err = unix.FcntlInt(uintptr(stderrFD), unix.F_GETFD, 0); err != nil {
		t.Fatalf("borrowed stderr descriptor %d is invalid: %v", stderrFD, err)
	}
	stdoutDup := b312DupFile(t, masterFD, "native-stdout-dup")
	stderrDup := b312DupFile(t, stderrFD, "native-stderr-dup")
	if _, err = session.WaitExit(); err != nil {
		t.Fatalf("wait native pipe shell: %v", err)
	}
	if err = session.Close(); err != nil {
		t.Fatalf("close native pipe shell: %v", err)
	}
	closed = true
	if _, err = unix.FcntlInt(uintptr(stderrFD), unix.F_GETFD, 0); !errors.Is(err, syscall.EBADF) {
		t.Fatalf("borrowed stderr after session Close: err=%v, want EBADF", err)
	}
	if _, err = unix.FcntlInt(uintptr(masterFD), unix.F_GETFD, 0); !errors.Is(err, syscall.EBADF) {
		t.Fatalf("borrowed master after session Close: err=%v, want EBADF", err)
	}
	stdout := make([]byte, 3)
	if _, err = io.ReadFull(stdoutDup, stdout); err != nil {
		t.Fatalf("read duplicated stdout after Close: %v", err)
	}
	stderr := make([]byte, 3)
	if _, err = io.ReadFull(stderrDup, stderr); err != nil {
		t.Fatalf("read duplicated stderr after Close: %v", err)
	}
	if string(stdout) != "OUT" || string(stderr) != "ERR" {
		t.Fatalf("separated streams stdout=%q stderr=%q, want OUT and ERR", stdout, stderr)
	}
}

func TestLegacyNativePipeSessionKeepsMergedStderr(t *testing.T) {
	session, err := OpenNativePipeSession(
		"/bin/sh",
		"/",
		[]string{"sh", "-c", "printf OUT; printf ERR >&2"},
		os.Environ(),
		int32(os.Getuid()),
		int32(os.Getgid()),
		nil,
	)
	if err != nil {
		t.Fatalf("open legacy native pipe shell session: %v", err)
	}
	closed := false
	t.Cleanup(func() {
		if !closed {
			_ = session.Close()
		}
	})
	if stderrSession, hasStderrFD := session.(interface{ StderrFD() int32 }); !hasStderrFD {
		t.Fatal("native session implementation does not expose StderrFD")
	} else if got := stderrSession.StderrFD(); got != -1 {
		t.Fatalf("legacy merged session StderrFD = %d, want -1", got)
	}
	masterDup := b312DupFile(t, session.MasterFD(), "legacy-merged-stdout-dup")
	if _, err = session.WaitExit(); err != nil {
		t.Fatalf("wait legacy native pipe shell: %v", err)
	}
	if err = session.Close(); err != nil {
		t.Fatalf("close legacy native pipe shell: %v", err)
	}
	closed = true
	merged := make([]byte, 6)
	if _, err = io.ReadFull(masterDup, merged); err != nil {
		t.Fatalf("read legacy merged output: %v", err)
	}
	if string(merged) != "OUTERR" {
		t.Fatalf("legacy merged output = %q, want %q", merged, "OUTERR")
	}
}

type b312LegacyShellSession struct {
	closeCalls int
}

func (s *b312LegacyShellSession) MasterFD() int32           { return 0 }
func (s *b312LegacyShellSession) Resize(int32, int32) error { return nil }
func (s *b312LegacyShellSession) Signal(int32) error        { return nil }
func (s *b312LegacyShellSession) WaitExit() (int32, error)  { return 0, nil }
func (s *b312LegacyShellSession) Close() error {
	s.closeCalls++
	return nil
}

type b312StderrShellSession struct {
	*b312LegacyShellSession
	stderrFD int32
}

func (s *b312StderrShellSession) StderrFD() int32 { return s.stderrFD }

type b312LegacyShellPlatform struct {
	PlatformInterface
	session     ShellSession
	calls       int
	lastCommand string
}

func (p *b312LegacyShellPlatform) OpenShellSession(_ PlatformUser, command string, _ []string, _ string, _ int32, _ int32) (ShellSession, error) {
	p.calls++
	p.lastCommand = command
	return p.session, nil
}

type b312StderrShellPlatform struct {
	PlatformInterface
	session     ShellSessionWithStderr
	calls       int
	lastCommand string
}

func (p *b312StderrShellPlatform) OpenShellSessionWithStderr(_ PlatformUser, command string, _ []string, _ string, _ int32, _ int32) (ShellSessionWithStderr, error) {
	p.calls++
	p.lastCommand = command
	return p.session, nil
}

var _ PlatformShellSessionWithStderr = (*b312StderrShellPlatform)(nil)

func TestOptionalPlatformShellSessionWithStderrRouting(t *testing.T) {
	legacyPlatform := &b312LegacyShellPlatform{session: &b312LegacyShellSession{}}
	wrapper := &platformInterfaceWrapper{iif: legacyPlatform}
	user := &adapter.PlatformUser{
		Username: "user",
		Uid:      1,
		Gid:      1,
		HomeDir:  "/",
		Shell:    "/bin/sh",
	}
	session, err := wrapper.OpenShellSession(user, "command", nil, "", 0, 0)
	if err != nil {
		t.Fatalf("open legacy platform shell session: %v", err)
	}
	if legacyPlatform.calls != 1 {
		t.Fatalf("legacy platform calls = %d, want 1", legacyPlatform.calls)
	}
	if _, hasStderrFD := session.(ShellSessionWithStderr); hasStderrFD {
		t.Fatal("legacy platform session unexpectedly exposes StderrFD")
	}

	stderrPlatform := &b312StderrShellPlatform{
		session: &b312StderrShellSession{
			b312LegacyShellSession: &b312LegacyShellSession{},
			stderrFD:               37,
		},
	}
	wrapper.setShellSessionWithStderrHost(stderrPlatform)
	session, err = wrapper.OpenShellSession(user, "command", nil, "", 0, 0)
	if err != nil {
		t.Fatalf("open optional stderr platform shell session: %v", err)
	}
	withStderr, hasStderrFD := session.(ShellSessionWithStderr)
	if !hasStderrFD {
		t.Fatal("optional platform shell session does not expose StderrFD")
	}
	if withStderr.StderrFD() != 37 {
		t.Fatalf("optional platform StderrFD = %d, want 37", withStderr.StderrFD())
	}
	if stderrPlatform.calls != 1 {
		t.Fatalf("stderr platform calls = %d, want 1", stderrPlatform.calls)
	}
	if legacyPlatform.calls != 1 {
		t.Fatalf("legacy platform was called while stderr host attached: calls=%d", legacyPlatform.calls)
	}

	wrapper.setShellSessionWithStderrHost(nil)
	if _, err = wrapper.OpenShellSession(user, "command", nil, "", 0, 0); err != nil {
		t.Fatalf("open shell session after detaching stderr host: %v", err)
	}
	if legacyPlatform.calls != 2 {
		t.Fatalf("legacy platform calls after detach = %d, want 2", legacyPlatform.calls)
	}
}

func TestPlatformSFTPProviderSnapshotIsAtomic(t *testing.T) {
	legacyPlatform := &b312LegacyShellPlatform{session: &b312LegacyShellSession{}}
	wrapper := &platformInterfaceWrapper{iif: legacyPlatform}
	user := &adapter.PlatformUser{
		Username: "user",
		Uid:      1,
		Gid:      1,
		HomeDir:  "/",
		Shell:    "/bin/sh",
	}

	seenSeparate := true
	session, err := wrapper.OpenShellSessionForSFTP(user, func(separateStderr bool) string {
		seenSeparate = separateStderr
		if separateStderr {
			return "unexpected-forwarded-command"
		}
		return "sftp-suppressed-legacy"
	}, nil, "", 0, 0)
	if err != nil {
		t.Fatalf("open legacy SFTP session: %v", err)
	}
	if seenSeparate {
		t.Fatal("legacy SFTP command builder was told stderr is separate")
	}
	if legacyPlatform.calls != 1 || legacyPlatform.lastCommand != "sftp-suppressed-legacy" {
		t.Fatalf("legacy SFTP session calls=%d command=%q", legacyPlatform.calls, legacyPlatform.lastCommand)
	}
	if _, hasStderrFD := session.(ShellSessionWithStderr); hasStderrFD {
		t.Fatal("legacy SFTP session unexpectedly exposes StderrFD")
	}

	provider := &b312StderrShellPlatform{
		session: &b312StderrShellSession{
			b312LegacyShellSession: &b312LegacyShellSession{},
			stderrFD:               37,
		},
	}
	wrapper.setShellSessionWithStderrHost(provider)
	builderCalls := 0
	builderSeparate := false
	session, err = wrapper.OpenShellSessionForSFTP(user, func(separateStderr bool) string {
		builderCalls++
		builderSeparate = separateStderr
		if separateStderr {
			// Detach after the provider snapshot was taken but before the
			// snapshot opens the session. The selected provider must persist.
			wrapper.setShellSessionWithStderrHost(nil)
			return "sftp-forwarded-selected"
		}
		return "unexpected-suppressed-command"
	}, nil, "", 0, 0)
	if err != nil {
		t.Fatalf("open snapshot provider SFTP session: %v", err)
	}
	if builderCalls != 1 || !builderSeparate {
		t.Fatalf("snapshot builder calls=%d separate=%v, want 1/true", builderCalls, builderSeparate)
	}
	if provider.calls != 1 || provider.lastCommand != "sftp-forwarded-selected" {
		t.Fatalf("snapshot provider calls=%d command=%q", provider.calls, provider.lastCommand)
	}
	if legacyPlatform.calls != 1 {
		t.Fatalf("legacy provider was called despite selected snapshot: calls=%d", legacyPlatform.calls)
	}
	withStderr, hasStderrFD := session.(ShellSessionWithStderr)
	if !hasStderrFD || withStderr.StderrFD() != 37 {
		t.Fatalf("snapshot session does not expose the selected separate stderr descriptor")
	}

	seenSeparate = true
	session, err = wrapper.OpenShellSessionForSFTP(user, func(separateStderr bool) string {
		seenSeparate = separateStderr
		if separateStderr {
			return "unexpected-forwarded-command"
		}
		return "sftp-suppressed-after-detach"
	}, nil, "", 0, 0)
	if err != nil {
		t.Fatalf("open SFTP session after detach: %v", err)
	}
	if seenSeparate {
		t.Fatal("detached SFTP command builder was told stderr is separate")
	}
	if legacyPlatform.calls != 2 || legacyPlatform.lastCommand != "sftp-suppressed-after-detach" {
		t.Fatalf("post-detach legacy session calls=%d command=%q", legacyPlatform.calls, legacyPlatform.lastCommand)
	}
	if legacyPlatform.calls != 2 || provider.calls != 1 {
		t.Fatalf("post-detach provider route mismatch legacy=%d withStderr=%d", legacyPlatform.calls, provider.calls)
	}
	_ = session
}
