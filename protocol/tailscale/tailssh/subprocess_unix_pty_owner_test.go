//go:build with_tailscale && linux

package tailssh

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func readPTYUntilMarker(t *testing.T, master *os.File, marker string) string {
	t.Helper()
	result := make(chan string, 1)
	go func() {
		buf := make([]byte, 256)
		var output []byte
		for {
			n, err := master.Read(buf)
			if n > 0 {
				output = append(output, buf[:n]...)
				if strings.Contains(string(output), marker) {
					result <- string(output)
					return
				}
			}
			if err != nil {
				result <- string(output)
				return
			}
		}
	}()
	select {
	case output := <-result:
		if !strings.Contains(output, marker) {
			t.Fatalf("PTY ended before %q arrived: %q", marker, output)
		}
		return output
	case <-time.After(10 * time.Second):
		t.Fatalf("timed out waiting for PTY output %q", marker)
		return ""
	}
}

// The bug: pty.StartWithAttrs created the slave after the credential was chosen, leaving the
// slave owned by the server's user. A root server that switches users must chown the slave to the
// target uid, or the shell cannot open its own terminal. This is Linux-only because the check
// reads the slave's device ownership through /proc/<child>/fd/0.
func TestStartPtyProcessChownsSlaveToTargetUser(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("needs root to chown a PTY slave to another uid and to switch the child credential")
	}
	const targetUID = 65534
	master, process, err := StartPtyProcess("/bin/sh",
		[]string{"sh", "-c", "echo PTY_OWNER_READY; id -u; echo PTY_OWNER_DONE; exec sleep 60"},
		os.Environ(), "/", targetUID, targetUID, nil, 24, 80, 0, 0)
	if err != nil {
		t.Fatalf("start pty for another uid: %v", err)
	}
	t.Cleanup(func() {
		_ = master.Close()
		_ = process.Kill()
		_, _ = process.Wait()
	})
	output := readPTYUntilMarker(t, master, "PTY_OWNER_DONE")
	if !strings.Contains(output, fmt.Sprintf("\r\n%d\r\n", targetUID)) {
		t.Fatalf("the shell did not run as the target uid %d: %q", targetUID, output)
	}
	link, err := os.Readlink(fmt.Sprintf("/proc/%d/fd/0", process.Pid))
	if err != nil {
		t.Fatalf("read child's stdin link: %v", err)
	}
	link = strings.TrimSuffix(link, " (deleted)")
	var info syscall.Stat_t
	if err := syscall.Stat(link, &info); err != nil {
		t.Fatalf("stat PTY slave %q: %v", link, err)
	}
	if info.Uid != targetUID {
		t.Fatalf("PTY slave %q owner uid=%d, want %d: the switched user cannot open its terminal",
			link, info.Uid, targetUID)
	}
}

// Same-user sessions (the common service-user path) must work without a chown, and the manually
// opened master must still receive the requested window size before exec.
func TestStartPtyProcessAppliesWindowSize(t *testing.T) {
	const rows, cols, widthPixels, heightPixels = 37, 101, 600, 400
	master, process, err := StartPtyProcess("/bin/sh",
		[]string{"sh", "-c", "echo PTY_WINSIZE_READY; exec sleep 60"},
		os.Environ(), "/", os.Getuid(), os.Getgid(), nil, rows, cols, widthPixels, heightPixels)
	if err != nil {
		t.Fatalf("start pty as the current user: %v", err)
	}
	t.Cleanup(func() {
		_ = master.Close()
		_ = process.Kill()
		_, _ = process.Wait()
	})
	_ = readPTYUntilMarker(t, master, "PTY_WINSIZE_READY")
	ws, err := unix.IoctlGetWinsize(int(master.Fd()), unix.TIOCGWINSZ)
	if err != nil {
		t.Fatalf("get PTY window size: %v", err)
	}
	if ws.Row != rows || ws.Col != cols || ws.Xpixel != widthPixels || ws.Ypixel != heightPixels {
		t.Fatalf("PTY window size = %dx%d (%dx%d pixels), want %dx%d (%dx%d pixels)",
			ws.Row, ws.Col, ws.Xpixel, ws.Ypixel, rows, cols, widthPixels, heightPixels)
	}
}

// The new manual open must not leak its master fd when cmd.Start fails (for example a missing
// shell): every failed attempt has to close both sides and return nil values.
func TestStartPtyProcessFailedStartClosesDescriptors(t *testing.T) {
	countDescriptors := func() int {
		entries, err := os.ReadDir("/proc/self/fd")
		if err != nil {
			t.Fatalf("read /proc/self/fd: %v", err)
		}
		return len(entries)
	}
	before := countDescriptors()
	missing := filepath.Join(t.TempDir(), "missing-shell")
	for i := 0; i < 8; i++ {
		master, process, err := StartPtyProcess(missing, []string{missing}, os.Environ(), "/",
			os.Getuid(), os.Getgid(), nil, 24, 80, 0, 0)
		if err == nil {
			if master != nil {
				_ = master.Close()
			}
			if process != nil {
				_ = process.Kill()
			}
			t.Fatal("a missing shell started successfully")
		}
		if master != nil || process != nil {
			t.Fatalf("failed start returned master=%v process=%v, want nils", master, process)
		}
	}
	after := countDescriptors()
	if after > before+1 {
		t.Fatalf("failed starts leaked PTY descriptors: /proc/self/fd grew from %d to %d", before, after)
	}
}
