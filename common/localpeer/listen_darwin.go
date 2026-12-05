//go:build darwin

package localpeer

import (
	"errors"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"sync/atomic"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// localPeerPID is <sys/un.h> LOCAL_PEERPID. x/sys/unix defines the credential
// (LOCAL_PEERCRED) and not this one, and the value is ABI, not policy.
const localPeerPID = 0x002

// PeerCredentials is the identity the kernel reports for the process on the
// other end of an accepted UNIX-domain socket.
type PeerCredentials struct {
	UID uint32
	GID uint32
	// PID is the peer's process id at connect time. It can be reused after the
	// peer exits, so it is diagnostics, never the authorization decision.
	PID int32
}

// PeerCredentials reads the peer identity of conn.
//
// getsockopt(LOCAL_PEERCRED) returns the effective credentials of the process
// that called connect(2); a process cannot claim another uid here. LOCAL_PEERPID
// is best-effort: it can fail on a socket that has already lost its peer, and
// that failure must not turn into "authorized".
func GetPeerCredentials(conn *net.UnixConn) (PeerCredentials, error) {
	var credentials PeerCredentials
	raw, err := conn.SyscallConn()
	if err != nil {
		return credentials, err
	}
	var credErr error
	err = raw.Control(func(fd uintptr) {
		cred, err := unix.GetsockoptXucred(int(fd), unix.SOL_LOCAL, unix.LOCAL_PEERCRED)
		if err != nil {
			credErr = err
			return
		}
		credentials.UID = cred.Uid
		credentials.GID = cred.Groups[0]
		// LOCAL_PEERPID is absent from some socket states; zero is a valid
		// answer, not a reason to reject.
		if pid, pidErr := unix.GetsockoptInt(int(fd), unix.SOL_LOCAL, localPeerPID); pidErr == nil {
			credentials.PID = int32(pid)
		}
	})
	if err != nil {
		return credentials, err
	}
	return credentials, credErr
}

// Options tunes Listen. The zero value is the production configuration.
type Options struct {
	// ExpectRoot makes the listener require a root-owned directory and root
	// ownership of the bind path before it takes it over. A root daemon sets it;
	// an unprivileged prototype or a test leaves it false.
	ExpectRoot bool
	// OnReject is called (on the accept goroutine) for every refused connection.
	// It must not block. It exists so an install can log "uid N tried to connect
	// and was refused" instead of the rejection being invisible.
	OnReject func(credentials PeerCredentials, reason error)
}

// peerCredentials is the kernel query AcceptOne uses. It is a variable so a test
// can model a second uid on a host where changing uid needs root: the decision,
// the close, and the continue-on-refusal loop are all still exercised for real.
var peerCredentials = GetPeerCredentials

// Listener is a UNIX-domain listener that admits exactly one uid.
type Listener struct {
	*net.UnixListener
	path     string
	record   OwnerRecord
	options  Options
	rejected atomic.Int64
}

// PeerConn is an accepted connection together with the identity it was accepted
// for. The credentials are a snapshot from accept time, not a live query.
type PeerConn struct {
	*net.UnixConn
	Credentials PeerCredentials
}

// Listen binds path and restricts it to record.UID.
//
// # What is checked, and in which order
//
// The directory must already exist (the administrator creates it) and must not
// be world-writable: a socket inside a directory any user can rewrite is a name
// any user can replace. An existing socket at path is removed only if it is a
// socket and nothing answers on it; a live one means the service is already
// running and a regular file there is somebody else's object.
//
// After bind the socket is chmodded 0600 and, when running as root, chowned to
// the recorded uid so the kernel admits that user and refuses the others. The
// final stat is the assertion that the mode and owner are what this function
// promised: returning a listener whose permissions silently differ would leave
// the rest of the boundary resting on the peer check alone.
func Listen(path string, record OwnerRecord, options Options) (*Listener, error) {
	if record.Version != OwnerRecordVersion {
		return nil, ErrInvalidOwnerRecord
	}
	dir := filepath.Dir(path)
	dirInfo, err := os.Lstat(dir)
	if err != nil {
		return nil, err
	}
	if !dirInfo.IsDir() {
		return nil, errors.New("localpeer: socket directory is not a directory")
	}
	if dirInfo.Mode().Perm()&0o002 != 0 {
		return nil, errors.New("localpeer: socket directory is world-writable")
	}
	if options.ExpectRoot {
		if owner, ok := fileOwner(dirInfo); !ok || owner != 0 {
			return nil, errors.New("localpeer: socket directory is not owned by root")
		}
	}

	if info, statErr := os.Lstat(path); statErr == nil {
		if info.Mode()&fs.ModeSocket == 0 {
			return nil, errors.New("localpeer: refusing to remove a non-socket at the bind path")
		}
		if probe := probeUnixSocket(path); probe == socketLive {
			return nil, errors.New("localpeer: another instance is already listening")
		} else if probe == socketUnknown {
			return nil, errors.New("localpeer: cannot tell whether the bind path is live; refusing to remove it")
		}
		if err = os.Remove(path); err != nil {
			return nil, err
		}
	} else if !errors.Is(statErr, fs.ErrNotExist) {
		return nil, statErr
	}

	unixListener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, err
	}
	closeOnError := func(err error) (*Listener, error) {
		_ = unixListener.Close()
		_ = os.Remove(path)
		return nil, err
	}
	if err = os.Chmod(path, 0o600); err != nil {
		return closeOnError(err)
	}
	if os.Geteuid() == 0 {
		if err = os.Chown(path, int(record.UID), int(record.GID)); err != nil {
			return closeOnError(err)
		}
	} else if uint32(os.Geteuid()) != record.UID {
		// An unprivileged process cannot hand its socket to another uid, and a
		// listener whose file owner disagrees with the record would authorize a
		// different identity than the one the administrator named.
		return closeOnError(errors.New("localpeer: unprivileged listener cannot be owned by the recorded uid"))
	}

	info, err := os.Lstat(path)
	if err != nil {
		return closeOnError(err)
	}
	if info.Mode().Perm()&0o077 != 0 {
		return closeOnError(errors.New("localpeer: socket mode is not 0600"))
	}
	if owner, ok := fileOwner(info); ok && owner != record.UID {
		return closeOnError(errors.New("localpeer: socket owner does not match the owner record"))
	}

	listener := &Listener{
		UnixListener: unixListener,
		path:         path,
		record:       record,
		options:      options,
	}
	return listener, nil
}

// Path is the bound path, for diagnostics that must not disclose a container.
func (l *Listener) Path() string { return l.path }

// Owner is the record this listener admits.
func (l *Listener) Owner() OwnerRecord { return l.record }

// Rejected is the number of connections refused so far.
func (l *Listener) Rejected() int64 { return l.rejected.Load() }

// AcceptOne accepts one connection and either returns it with its verified
// credentials or refuses it.
//
// It exists as the single-decision form so a test can observe a refusal directly
// instead of inferring it from a blocked Accept. Accept is the loop that product
// code uses.
func (l *Listener) AcceptOne() (*PeerConn, error) {
	conn, err := l.UnixListener.AcceptUnix()
	if err != nil {
		return nil, err
	}
	credentials, credErr := peerCredentials(conn)
	reason := credErr
	if credErr == nil && credentials.UID != l.record.UID {
		reason = ErrUnauthorizedPeer
	}
	if reason != nil {
		l.rejected.Add(1)
		if l.options.OnReject != nil {
			l.options.OnReject(credentials, reason)
		}
		_ = conn.Close()
		return nil, reason
	}
	return &PeerConn{UnixConn: conn, Credentials: credentials}, nil
}

// Accept returns the next AUTHORIZED connection.
//
// A refused peer is closed here and accept continues: the listener is the
// service's front door, so one unauthorized connection must not end the accept
// loop and must not be handed to gRPC as an error (gRPC treats a non-temporary
// Accept error as "the listener is dead" and stops serving). This is the reason
// Accept does not simply return ErrUnauthorizedPeer.
func (l *Listener) Accept() (net.Conn, error) {
	for {
		conn, err := l.AcceptOne()
		if err == nil {
			return conn, nil
		}
		if errors.Is(err, ErrUnauthorizedPeer) {
			continue
		}
		if isTemporaryAcceptError(err) {
			continue
		}
		return nil, err
	}
}

func isTemporaryAcceptError(err error) bool {
	var netErr net.Error
	return errors.As(err, &netErr) && netErr.Timeout()
}

type socketLiveness int

const (
	socketStale socketLiveness = iota
	socketLive
	socketUnknown
)

// probeUnixSocket asks the path whether anything is accepting on it.
func probeUnixSocket(path string) socketLiveness {
	dialer := net.Dialer{Timeout: 200 * time.Millisecond}
	connection, err := dialer.Dial("unix", path)
	if err == nil {
		_ = connection.Close()
		return socketLive
	}
	if errors.Is(err, fs.ErrNotExist) {
		return socketStale
	}
	// A socket file whose owner exited without unlinking refuses the connect.
	// That is the crashed-instance case, and it is the one a restart must
	// recover from; anything else (timeout, permission, unsupported transport)
	// is not evidence that the path is dead, so it is not removed.
	if errors.Is(err, syscall.ECONNREFUSED) {
		return socketStale
	}
	return socketUnknown
}
