package libbox

type ShellSession interface {
	MasterFD() int32
	Resize(rows int32, cols int32) error
	Signal(signal int32) error
	WaitExit() (int32, error)
	Close() error
}

// ShellSessionWithStderr is the optional extension for platform and native
// shell sessions that can expose stderr separately from the merged output
// stream. StderrFD returns a borrowed descriptor, or -1 when stderr is not
// separate (PTY or the merged legacy path); the caller must duplicate the
// descriptor before closing the session. The legacy ShellSession interface
// remains unchanged for existing generated clients.
type ShellSessionWithStderr interface {
	ShellSession
	StderrFD() int32
}
