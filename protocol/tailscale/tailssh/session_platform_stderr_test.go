//go:build with_tailscale && linux

package tailssh

import (
	"errors"
	"io"
	"os"
	"syscall"
	"testing"

	"github.com/sagernet/sing-box/adapter"

	"golang.org/x/sys/unix"
)

type b312PlatformSession struct {
	masterFD   int32
	closeCalls int
}

func (s *b312PlatformSession) MasterFD() int32           { return s.masterFD }
func (s *b312PlatformSession) Resize(int32, int32) error { return nil }
func (s *b312PlatformSession) Signal(int32) error        { return nil }
func (s *b312PlatformSession) WaitExit() (int32, error)  { return 0, nil }
func (s *b312PlatformSession) Close() error              { s.closeCalls++; return nil }

type b312PlatformSessionWithStderr struct {
	*b312PlatformSession
	stderrFD int32
}

func (s *b312PlatformSessionWithStderr) StderrFD() int32 { return s.stderrFD }

type b312Platform struct {
	adapter.PlatformInterface
	session adapter.ShellSession
	calls   int
}

func (p *b312Platform) OpenShellSession(*adapter.PlatformUser, string, []string, string, int32, int32) (adapter.ShellSession, error) {
	p.calls++
	return p.session, nil
}

func TestPlatformShellSessionDuplicatesOptionalStderr(t *testing.T) {
	masterR, masterW, err := os.Pipe()
	if err != nil {
		t.Fatalf("create master pipe: %v", err)
	}
	defer masterR.Close()
	defer masterW.Close()
	stderrR, stderrW, err := os.Pipe()
	if err != nil {
		t.Fatalf("create stderr pipe: %v", err)
	}
	defer stderrR.Close()
	defer stderrW.Close()

	base := &b312PlatformSession{masterFD: int32(masterR.Fd())}
	platformSession := &b312PlatformSessionWithStderr{
		b312PlatformSession: base,
		stderrFD:            int32(stderrR.Fd()),
	}
	platform := &b312Platform{session: platformSession}
	session, err := (&platformShellBackend{platform: platform}).OpenSession(shellRequest{
		User: &adapter.PlatformUser{},
	})
	if err != nil {
		t.Fatalf("open platform session: %v", err)
	}
	if platform.calls != 1 {
		t.Fatalf("legacy OpenShellSession calls = %d, want 1", platform.calls)
	}
	stderrFile := session.Stderr()
	if stderrFile == nil {
		t.Fatal("platform session did not duplicate optional stderr")
	}
	dupFD := int(stderrFile.Fd())
	if dupFD == int(stderrR.Fd()) {
		t.Fatal("platform session reused the borrowed stderr descriptor instead of duplicating")
	}
	if _, err = stderrW.Write([]byte("ERR")); err != nil {
		t.Fatalf("write stderr: %v", err)
	}
	stderrBytes := make([]byte, 3)
	if _, err = io.ReadFull(stderrFile, stderrBytes); err != nil {
		t.Fatalf("read duplicated stderr: %v", err)
	}
	if string(stderrBytes) != "ERR" {
		t.Fatalf("stderr = %q, want %q", stderrBytes, "ERR")
	}
	if err = session.Close(); err != nil {
		t.Fatalf("close platform session: %v", err)
	}
	if base.closeCalls != 1 {
		t.Fatalf("underlying Close calls = %d, want 1", base.closeCalls)
	}
	if _, err = unix.FcntlInt(uintptr(dupFD), unix.F_GETFD, 0); !errors.Is(err, syscall.EBADF) {
		t.Fatalf("duplicated stderr after Close: err=%v, want EBADF", err)
	}
	if _, err = unix.FcntlInt(uintptr(int(stderrR.Fd())), unix.F_GETFD, 0); err != nil {
		t.Fatalf("borrowed original stderr was closed by platform session: %v", err)
	}
}

func TestPlatformShellSessionLegacyWithoutStderrFD(t *testing.T) {
	masterR, masterW, err := os.Pipe()
	if err != nil {
		t.Fatalf("create master pipe: %v", err)
	}
	defer masterR.Close()
	defer masterW.Close()
	base := &b312PlatformSession{masterFD: int32(masterR.Fd())}
	platform := &b312Platform{session: base}
	session, err := (&platformShellBackend{platform: platform}).OpenSession(shellRequest{
		User: &adapter.PlatformUser{},
	})
	if err != nil {
		t.Fatalf("open legacy platform session: %v", err)
	}
	if session.Stderr() != nil {
		t.Fatal("legacy platform session unexpectedly exposed stderr")
	}
	if err = session.Close(); err != nil {
		t.Fatalf("close legacy platform session: %v", err)
	}
	if base.closeCalls != 1 {
		t.Fatalf("legacy underlying Close calls = %d, want 1", base.closeCalls)
	}
}
