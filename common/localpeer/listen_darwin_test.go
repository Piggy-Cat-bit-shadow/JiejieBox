//go:build darwin

package localpeer

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func socketFixture(t *testing.T) (dir, path string, record OwnerRecord) {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "localpeer-")
	if err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	record = NewOwnerRecord(uint32(os.Geteuid()), uint32(os.Getegid()))
	return dir, filepath.Join(dir, "command.sock"), record
}

func TestDarwinListenerIsOwnerOnlyAndReportsPeerIdentity(t *testing.T) {
	_, path, record := socketFixture(t)
	listener, err := Listen(path, record, Options{})
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer listener.Close()

	info, err := os.Lstat(path)
	if err != nil {
		t.Fatalf("lstat socket: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("socket mode = %04o, want 0600", info.Mode().Perm())
	}
	owner, ok := fileOwner(info)
	if !ok || owner != record.UID {
		t.Fatalf("socket owner = %d (%v), want %d", owner, ok, record.UID)
	}

	client, err := net.Dial("unix", path)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer client.Close()
	accepted, err := listener.AcceptOne()
	if err != nil {
		t.Fatalf("accept: %v", err)
	}
	defer accepted.Close()
	if accepted.Credentials.UID != record.UID {
		t.Fatalf("peer uid = %d, want %d", accepted.Credentials.UID, record.UID)
	}
	if accepted.Credentials.PID != int32(os.Getpid()) {
		t.Fatalf("peer pid = %d, want %d", accepted.Credentials.PID, os.Getpid())
	}
	if listener.Rejected() != 0 {
		t.Fatalf("rejected = %d, want 0", listener.Rejected())
	}
}

// The kernel check that matters cannot be produced without a second uid on a
// non-root host, so the query is modelled while the decision, the close and the
// continue loop stay real. This is the product path: Accept must skip a refused
// connection and return the next authorized one, not fail, because gRPC stops
// serving on a non-temporary Accept error.
func TestDarwinAcceptSkipsUnauthorizedPeerAndKeepsServing(t *testing.T) {
	_, path, record := socketFixture(t)
	listener, err := Listen(path, record, Options{OnReject: func(PeerCredentials, error) {}})
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer listener.Close()

	original := peerCredentials
	t.Cleanup(func() { peerCredentials = original })
	calls := 0
	peerCredentials = func(conn *net.UnixConn) (PeerCredentials, error) {
		calls++
		if calls == 1 {
			// A different uid than the administrator recorded.
			return PeerCredentials{UID: record.UID + 501, GID: record.GID, PID: 4242}, nil
		}
		return original(conn)
	}

	foreign, err := net.Dial("unix", path)
	if err != nil {
		t.Fatalf("dial foreign: %v", err)
	}
	defer foreign.Close()
	if _, err = listener.AcceptOne(); !errors.Is(err, ErrUnauthorizedPeer) {
		t.Fatalf("foreign peer = %v, want ErrUnauthorizedPeer", err)
	}
	if listener.Rejected() != 1 {
		t.Fatalf("rejected = %d, want 1", listener.Rejected())
	}
	// The refused connection is closed by the listener.
	_ = foreign.SetReadDeadline(time.Now().Add(2 * time.Second))
	buffer := make([]byte, 1)
	if _, readErr := foreign.Read(buffer); readErr == nil {
		t.Fatal("refused connection was left open")
	}

	authorized, err := net.Dial("unix", path)
	if err != nil {
		t.Fatalf("dial authorized: %v", err)
	}
	defer authorized.Close()
	accepted, err := listener.Accept()
	if err != nil {
		t.Fatalf("accept authorized: %v", err)
	}
	defer accepted.Close()
	peer, ok := accepted.(*PeerConn)
	if !ok {
		t.Fatalf("accepted %T, want *PeerConn", accepted)
	}
	if peer.Credentials.UID != record.UID {
		t.Fatalf("authorized uid = %d", peer.Credentials.UID)
	}
}

// The contrast that makes the fix legible: the pre-existing shape (plain
// net.Listen + chmod 0666, exactly experimental/boxdd's Darwin listener before
// this change) exposes a world-writable endpoint and has no per-peer decision at
// all, so a connection from any uid is accepted. The new listener refuses it.
func TestDarwinPlainListenerHasNoPeerBoundary(t *testing.T) {
	_, path, record := socketFixture(t)
	old, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	if err = os.Chmod(path, 0o666); err != nil {
		t.Fatalf("chmod: %v", err)
	}
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatalf("lstat: %v", err)
	}
	if info.Mode().Perm() != 0o666 {
		t.Fatalf("old shape mode = %04o", info.Mode().Perm())
	}
	client, err := net.Dial("unix", path)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	conn, err := old.AcceptUnix()
	if err != nil {
		t.Fatalf("accept: %v", err)
	}
	// The old shape accepts with no reference to the owner record at all.
	if _, credErr := GetPeerCredentials(conn); credErr != nil {
		t.Fatalf("peer credentials: %v", credErr)
	}
	_ = conn.Close()
	_ = client.Close()
	_ = old.Close()
	_ = os.Remove(path)

	// Same fixture, new listener: the boundary exists.
	listener, err := Listen(path, record, Options{})
	if err != nil {
		t.Fatalf("new listen: %v", err)
	}
	defer listener.Close()
	refused, err := net.Dial("unix", path)
	if err != nil {
		t.Fatalf("dial new: %v", err)
	}
	defer refused.Close()
	original := peerCredentials
	t.Cleanup(func() { peerCredentials = original })
	peerCredentials = func(*net.UnixConn) (PeerCredentials, error) {
		return PeerCredentials{UID: record.UID + 1, GID: record.GID}, nil
	}
	if _, err = listener.AcceptOne(); !errors.Is(err, ErrUnauthorizedPeer) {
		t.Fatalf("new listener accepted a foreign uid: %v", err)
	}
}

func TestDarwinListenerRefusesStaleForeignObjects(t *testing.T) {
	dir, path, record := socketFixture(t)

	// A regular file at the bind path is not ours to delete.
	if err := os.WriteFile(path, []byte("not a socket"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	if _, err := Listen(path, record, Options{}); err == nil {
		t.Fatal("listener removed a non-socket")
	}
	_ = os.Remove(path)

	// A live listener on the path is another instance, not a stale file.
	first, err := Listen(path, record, Options{})
	if err != nil {
		t.Fatalf("first listen: %v", err)
	}
	defer first.Close()
	if _, err = Listen(path, record, Options{}); err == nil {
		t.Fatal("second instance took over a live socket")
	}

	// A crashed instance leaves the socket file behind; that one is reclaimable.
	_ = first.Close()
	stale, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatalf("stale listen: %v", err)
	}
	stale.SetUnlinkOnClose(false)
	_ = stale.Close()
	recovered, err := Listen(path, record, Options{})
	if err != nil {
		t.Fatalf("recover stale socket: %v", err)
	}
	_ = recovered.Close()

	if info, statErr := os.Lstat(dir); statErr != nil || !info.IsDir() {
		t.Fatalf("fixture directory disappeared: %v %v", info, statErr)
	}
}

func TestDarwinListenerRefusesWorldWritableDirectory(t *testing.T) {
	dir, _, record := socketFixture(t)
	if err := os.Chmod(dir, 0o777); err != nil {
		t.Fatalf("chmod: %v", err)
	}
	defer os.Chmod(dir, 0o700)
	if _, err := Listen(filepath.Join(dir, "command.sock"), record, Options{}); err == nil {
		t.Fatal("accepted a world-writable socket directory")
	}
}
