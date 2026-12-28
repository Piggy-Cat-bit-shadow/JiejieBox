//go:build linux || android || darwin || ios

package libbox

import (
	"github.com/sagernet/sing-box/protocol/tailscale/tailssh"
	"github.com/sagernet/sing/common"
)

type nativeShellSession struct {
	shell *tailssh.Shell
}

func OpenNativeShellSession(
	shell, cwd string,
	args, environ []string,
	term string,
	rows, cols, uid, gid int32,
	groups []int32,
) (ShellSession, error) {
	return openNativeShellSession(shell, cwd, args, environ, term, rows, cols, uid, gid, groups)
}

// OpenNativeShellSessionWithStderr opens a PTY-backed native shell session with
// the optional stderr capability. PTY sessions are merged and return -1 from
// StderrFD.
func OpenNativeShellSessionWithStderr(
	shell, cwd string,
	args, environ []string,
	term string,
	rows, cols, uid, gid int32,
	groups []int32,
) (ShellSessionWithStderr, error) {
	return openNativeShellSession(shell, cwd, args, environ, term, rows, cols, uid, gid, groups)
}

func openNativeShellSession(
	shell, cwd string,
	args, environ []string,
	term string,
	rows, cols, uid, gid int32,
	groups []int32,
) (*nativeShellSession, error) {
	sh, err := tailssh.OpenPtyShell(
		shell,
		args,
		environ,
		cwd,
		int(uid), int(gid),
		common.Map(groups, func(g int32) int { return int(g) }),
		uint16(rows), uint16(cols), 0, 0,
	)
	if err != nil {
		return nil, err
	}
	return &nativeShellSession{shell: sh}, nil
}

func OpenNativePipeSession(
	shell, cwd string,
	args, environ []string,
	uid, gid int32,
	groups []int32,
) (ShellSession, error) {
	return openNativePipeSession(shell, cwd, args, environ, uid, gid, groups, false)
}

// OpenNativePipeSessionWithStderr opens a non-PTY native shell session whose
// stderr is a separate pipe, exposed as a borrowed descriptor by StderrFD.
func OpenNativePipeSessionWithStderr(
	shell, cwd string,
	args, environ []string,
	uid, gid int32,
	groups []int32,
) (ShellSessionWithStderr, error) {
	return openNativePipeSession(shell, cwd, args, environ, uid, gid, groups, true)
}

func openNativePipeSession(
	shell, cwd string,
	args, environ []string,
	uid, gid int32,
	groups []int32,
	separateStderr bool,
) (*nativeShellSession, error) {
	var sh *tailssh.Shell
	var err error
	if separateStderr {
		sh, err = tailssh.OpenSocketpairShell(
			shell,
			args,
			environ,
			cwd,
			int(uid), int(gid),
			common.Map(groups, func(g int32) int { return int(g) }),
		)
	} else {
		sh, err = tailssh.OpenSocketpairShellWithMergedStderr(
			shell,
			args,
			environ,
			cwd,
			int(uid), int(gid),
			common.Map(groups, func(g int32) int { return int(g) }),
		)
	}
	if err != nil {
		return nil, err
	}
	return &nativeShellSession{shell: sh}, nil
}

func (s *nativeShellSession) MasterFD() int32 {
	return int32(s.shell.MasterFD())
}

func (s *nativeShellSession) StderrFD() int32 {
	stderr := s.shell.Stderr()
	if s.shell.IsPty() || stderr == nil {
		return -1
	}
	return int32(stderr.Fd())
}

func (s *nativeShellSession) Resize(rows, cols int32) error {
	return s.shell.Resize(uint16(rows), uint16(cols), 0, 0)
}

func (s *nativeShellSession) Signal(sig int32) error {
	return s.shell.Signal(int(sig))
}

func (s *nativeShellSession) WaitExit() (int32, error) {
	status, err := s.shell.Wait()
	if err != nil {
		return 0, err
	}
	return int32(status), nil
}

func (s *nativeShellSession) Close() error {
	return s.shell.Close()
}
