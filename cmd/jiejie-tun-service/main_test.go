//go:build darwin

package main

import (
	"bufio"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/localpeer"
)

func serviceFixture(t *testing.T) (dir, socketPath string, record localpeer.OwnerRecord) {
	t.Helper()
	// /var/folders paths are routinely longer than sockaddr_un allows, so the
	// fixture is under /tmp, like the product layout under /Library.
	dir, err := os.MkdirTemp("/tmp", "tunservice-")
	if err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	record = localpeer.NewOwnerRecord(uint32(os.Geteuid()), uint32(os.Getegid()))
	return dir, filepath.Join(dir, "command.sock"), record
}

func fakeCore(t *testing.T, dir string) string {
	t.Helper()
	path := filepath.Join(dir, "fake-core")
	script := "#!/bin/sh\ntrap 'exit 0' TERM\nwhile true; do sleep 0.1; done\n"
	if err := os.WriteFile(path, []byte(script), 0o700); err != nil {
		t.Fatalf("write fake core: %v", err)
	}
	return path
}

func TestSupervisorStartsAndStopsTheCore(t *testing.T) {
	dir, _, _ := serviceFixture(t)
	supervisor := NewSupervisor(fakeCore(t, dir), filepath.Join(dir, "config.json"))

	started := supervisor.Start()
	if !started.OK || started.State != stateRunning || started.PID <= 0 {
		t.Fatalf("start = %+v", started)
	}
	if status := supervisor.Status(); status.State != stateRunning || status.PID != started.PID {
		t.Fatalf("status = %+v", status)
	}
	stopped := supervisor.Stop()
	if stopped.State != stateStopped || stopped.PID != 0 {
		t.Fatalf("stop = %+v", stopped)
	}
}

func TestSupervisorReportsAnImmediatelyExitingCore(t *testing.T) {
	dir, _, _ := serviceFixture(t)
	supervisor := NewSupervisor("/usr/bin/false", filepath.Join(dir, "config.json"))
	response := supervisor.Start()
	if response.OK {
		t.Fatalf("a core that exits immediately was reported healthy: %+v", response)
	}
	if response.State != stateFailed {
		t.Fatalf("state = %q, want failed", response.State)
	}
}

// The end-to-end prototype path, exercised for real on an unprivileged host:
// bind the owner-only socket, accept the owner's connection, start the
// supervised core, read status, stop it. The only part that needs root is the
// core's own utun creation, which is the next test's job to state honestly.
func TestControlSocketRoundTrip(t *testing.T) {
	dir, socketPath, record := serviceFixture(t)
	recordPath := filepath.Join(dir, "owner.json")
	if err := localpeer.SaveOwnerRecord(recordPath, record, false); err != nil {
		t.Fatalf("save record: %v", err)
	}
	loaded, err := localpeer.LoadOwnerRecord(recordPath, false)
	if err != nil {
		t.Fatalf("load record: %v", err)
	}
	listener, err := localpeer.Listen(socketPath, loaded, localpeer.Options{})
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer listener.Close()

	supervisor := NewSupervisor(fakeCore(t, dir), filepath.Join(dir, "config.json"))
	served := make(chan struct{})
	go func() {
		defer close(served)
		for {
			conn, acceptErr := listener.AcceptOne()
			if acceptErr != nil {
				return
			}
			serve(conn, supervisor)
			return
		}
	}()

	connection, err := net.Dial("unix", socketPath)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer connection.Close()
	_ = connection.SetDeadline(time.Now().Add(10 * time.Second))
	encoder := json.NewEncoder(connection)
	scanner := bufio.NewScanner(connection)

	ask := func(command string) Response {
		t.Helper()
		if err = encoder.Encode(Request{Command: command}); err != nil {
			t.Fatalf("send %s: %v", command, err)
		}
		if !scanner.Scan() {
			t.Fatalf("no answer to %s: %v", command, scanner.Err())
		}
		var response Response
		if err = json.Unmarshal(scanner.Bytes(), &response); err != nil {
			t.Fatalf("decode answer to %s: %v", command, err)
		}
		return response
	}

	started := ask("start")
	if !started.OK || started.State != stateRunning {
		t.Fatalf("start over the socket = %+v", started)
	}
	if started.UID != record.UID {
		t.Fatalf("service authorized uid=%d, want %d", started.UID, record.UID)
	}
	status := ask("status")
	if status.State != stateRunning || status.PID != started.PID {
		t.Fatalf("status over the socket = %+v", status)
	}
	stopped := ask("stop")
	if stopped.State != stateStopped {
		t.Fatalf("stop over the socket = %+v", stopped)
	}
	unknown := ask("take-over")
	if unknown.OK {
		t.Fatalf("unknown command accepted: %+v", unknown)
	}
	_ = connection.Close()
	<-served
}

func TestInstallOwnerRefusesNonRoot(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can legitimately install the record")
	}
	dir, _, _ := serviceFixture(t)
	err := installOwner([]string{"-owner-record", filepath.Join(dir, "owner.json"), "-uid", "501"})
	if err == nil {
		t.Fatal("install-owner succeeded without root")
	}
}

// The owner record must not be creatable by the unprivileged user it names: if it
// were, the record would authorize whatever that user wrote. This is asserted
// through the same validation a root service applies.
func TestRunRefusesAUserWrittenRecordWhenRootIsExpected(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("the fixture needs a non-root owner")
	}
	dir, socketPath, record := serviceFixture(t)
	recordPath := filepath.Join(dir, "owner.json")
	if err := localpeer.SaveOwnerRecord(recordPath, record, false); err != nil {
		t.Fatalf("save record: %v", err)
	}
	if _, err := localpeer.LoadOwnerRecord(recordPath, true); err == nil {
		t.Fatal("a user-owned record passed the root expectation")
	}
	_ = socketPath
}
