package v2rayxhttp

import (
	"context"
	"net"
	"net/http"
)

// packetUploadClient is one pooled client used by the upload side of a
// packet-up stream. A long stream can exhaust h_max_request_times or
// h_max_reusable_secs and continue on a replacement, as Xray's dynamic upload
// client does. The original handle is also held by the download half, so it is
// release-once owned by packetConn; every replacement is counted here and
// released when it is retired and its last exchange (including draining the
// POST response body) has finished.
type packetUploadClient struct {
	release  *xmuxRelease
	original bool
	inflight int
	retired  bool
}

// reserveUploadRequest selects the pooled client for one POST and reserves its
// request slot atomically with that decision. u.uploadMu is held across the
// potentially waiting pool get so concurrent overlapping POSTs cannot all keep
// charging the same exhausted client.
func (u *packetUplink) reserveUploadRequest(request *http.Request) (*packetUploadClient, *xmuxRelease, error) {
	u.uploadMu.Lock()
	if u.uploadStopped {
		u.uploadMu.Unlock()
		return nil, nil, net.ErrClosed
	}
	if u.uploadCurrent == nil {
		// packetUplink is normally built by newPacketUplink. Keep literal
		// constructions in tests and future wrappers on the old single-client
		// behaviour rather than dereferencing nil.
		u.uploadCurrent = &packetUploadClient{release: u.conn.xmux, original: true}
		if u.uploadClients == nil {
			u.uploadClients = make(map[*packetUploadClient]struct{})
		}
		u.uploadClients[u.uploadCurrent] = struct{}{}
	}
	state := u.uploadCurrent
	if state.release.reserveUploadRequest(timeNow()) {
		state.inflight++
		release := state.release
		u.uploadMu.Unlock()
		return state, release, nil
	}

	for {
		replacement, err := u.acquireUploadClientLocked(request.Context())
		if err != nil {
			u.uploadMu.Unlock()
			return nil, nil, err
		}
		if !replacement.release.reserveUploadRequest(timeNow()) {
			// Another logical stream sharing the freshly opened client consumed
			// its last slot before this one could reserve. Return the handle and
			// select again; a fresh client with a real range is normally >0.
			replacement.retired = true
			replacement.release.release()
			delete(u.uploadClients, replacement)
			continue
		}
		u.retireUploadStateLocked(state)
		u.uploadCurrent = replacement
		replacement.inflight++
		release := replacement.release
		u.uploadMu.Unlock()
		return replacement, release, nil
	}
}

// acquireUploadClientLocked gets a new generation-current pooled client. The
// network generation is checked because rotation can happen long after
// DialContext acknowledged the original client: a new-path request must not be
// built on an old pool merely because no new logical dial has arrived yet.
func (u *packetUplink) acquireUploadClientLocked(ctx context.Context) (*packetUploadClient, error) {
	client := u.conn.client
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		startGeneration := client.prepareGeneration()
		var release *xmuxRelease
		for {
			selected, err := client.xmux.getContext(ctx)
			if err != nil {
				return nil, err
			}
			if selected.acquireUsage() {
				release = newXmuxRelease(selected)
				break
			}
			client.xmux.discardRetired(selected)
		}
		if !client.acknowledgeGenerationIfCurrent(startGeneration) {
			release.release()
			// The network moved while the replacement was being acquired. Retry
			// from prepareGeneration so the next one is opened on the current
			// path rather than published as current with old-generation evidence.
			continue
		}
		state := &packetUploadClient{release: release}
		u.uploadClients[state] = struct{}{}
		return state, nil
	}
}

// finishUploadRequest releases one POST's hold on its upload client. The hold
// spans the complete exchange including drainPacketUpResponse, not just the
// response headers: releasing at RoundTrip return could close a retired
// transport while its upload response body is still being consumed.
func (u *packetUplink) finishUploadRequest(state *packetUploadClient) {
	u.uploadMu.Lock()
	state.inflight--
	if state.retired && state.inflight == 0 && !state.original {
		state.release.release()
		delete(u.uploadClients, state)
	}
	u.uploadMu.Unlock()
}

// retireUploadStateLocked stops handing out state and, for a replacement,
// releases it immediately when no exchange is in flight. The original handle
// belongs to packetConn (download + stream lifetime) and is never released here.
func (u *packetUplink) retireUploadStateLocked(state *packetUploadClient) {
	if state == nil || state.retired {
		return
	}
	state.retired = true
	if state.inflight == 0 && !state.original {
		state.release.release()
		delete(u.uploadClients, state)
	}
}

// stopUploadRotation runs when the flusher exits, after every launched POST has
// settled. It is also what releases the final replacement client on normal
// Close, whose drain path does not otherwise trigger a rotation.
func (u *packetUplink) stopUploadRotation() {
	u.uploadMu.Lock()
	u.uploadStopped = true
	for state := range u.uploadClients {
		state.retired = true
		if state.inflight == 0 && !state.original {
			state.release.release()
			delete(u.uploadClients, state)
		}
	}
	u.uploadMu.Unlock()
}
