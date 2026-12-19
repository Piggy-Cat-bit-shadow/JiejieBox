package adapter

// CopyDrainStats reports the actual owners of proxied stream and packet copies. ActiveCopies
// counts copy goroutines that have not returned yet. CompletedCopies increments only after such a
// goroutine has unloaded its copy buffers and is about to leave its defer stack. The counter is
// monotonic for the lifetime of a ConnectionManager and is meant to be differenced, never used as
// a boolean.
//
// A CloseAll can return after the sockets were closed while copy goroutines are still unwinding.
// The post-close reclaim timer uses this optional observation to align its first pass with actual
// owner completion and to decide whether a later one-shot recheck is justified. Manager
// implementations without this capability keep the pre-existing close/reclaim schedule.
type CopyDrainStats struct {
	ActiveCopies    int
	CompletedCopies uint64
}

// CopyDrainObserver is an optional capability of a ConnectionManager. It is deliberately not
// part of ConnectionManager so unrelated implementations do not need a fabricated zero.
type CopyDrainObserver interface {
	CopyDrainStats() CopyDrainStats
}

// CopyOwnerBatch is the lightweight completion credential for the copy goroutines that were
// active when one CloseAll detached its tracked connections. It deliberately exposes only counts:
// a pending reclaim may retain this credential, never the connections or their buffers.
// Remaining reaches zero only after every captured copy owner has really returned.
type CopyOwnerBatch interface {
	Total() int
	Remaining() int
}

// CopyOwnerBatchObserver is the optional ConnectionManager capability that publishes the
// credential captured by the most recent CloseAll. A manager that does not implement it keeps the
// pre-existing fixed-grace reclaim schedule.
type CopyOwnerBatchObserver interface {
	LastCloseAllCopyBatch() CopyOwnerBatch
}

// CopyOwnerBatchCloser lets a caller receive the exact credential captured by the CloseAll it
// invoked. It must be passed together with the operationID to the post-close request; reading a
// manager-global "last batch" later can be overwritten by a concurrent traversal.
type CopyOwnerBatchCloser interface {
	CloseAllAndCaptureCopyOwners() CopyOwnerBatch
}
