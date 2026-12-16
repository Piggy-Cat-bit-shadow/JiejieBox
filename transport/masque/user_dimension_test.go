package masque

import (
	"testing"

	"github.com/sagernet/sing/common/buf"

	"github.com/stretchr/testify/require"
)

type userAwareInboundHandler struct {
	users  []string
	writes int
	waits  int
}

func (h *userAwareInboundHandler) WriteInboundBuffers(packetBuffers []*buf.Buffer) error {
	h.writes++
	buf.ReleaseMulti(packetBuffers)
	return nil
}

func (h *userAwareInboundHandler) WaitWriteInboundBuffers(packetBuffers []*buf.Buffer) error {
	h.waits++
	buf.ReleaseMulti(packetBuffers)
	return nil
}

func (h *userAwareInboundHandler) WaitWriteInboundBuffersWithUser(packetBuffers []*buf.Buffer, user string) error {
	h.waits++
	h.users = append(h.users, user)
	buf.ReleaseMulti(packetBuffers)
	return nil
}

type anonymousInboundWaiter struct {
	waits  int
	writes int
}

func (h *anonymousInboundWaiter) WriteInboundBuffers(packetBuffers []*buf.Buffer) error {
	h.writes++
	buf.ReleaseMulti(packetBuffers)
	return nil
}

func (h *anonymousInboundWaiter) WaitWriteInboundBuffers(packetBuffers []*buf.Buffer) error {
	h.waits++
	buf.ReleaseMulti(packetBuffers)
	return nil
}

type userAwareInboundWriter struct {
	users  []string
	writes int
}

func (h *userAwareInboundWriter) WriteInboundBuffers(packetBuffers []*buf.Buffer) error {
	h.writes++
	buf.ReleaseMulti(packetBuffers)
	return nil
}

func (h *userAwareInboundWriter) WriteInboundBuffersWithUser(packetBuffers []*buf.Buffer, user string) error {
	h.writes++
	h.users = append(h.users, user)
	buf.ReleaseMulti(packetBuffers)
	return nil
}

// A handler can expose both the older blocking anonymous write and the non-blocking
// user-aware one. Carrying the identity wins over the blocking optimization: choosing the
// anonymous waiter here would silently deliver an authenticated flow as anonymous.
type anonymousWaiterUserWriter struct {
	anonymousInboundWaiter
	users []string
}

func (h *anonymousWaiterUserWriter) WriteInboundBuffersWithUser(packetBuffers []*buf.Buffer, user string) error {
	h.users = append(h.users, user)
	buf.ReleaseMulti(packetBuffers)
	return nil
}

func TestWriteInboundBuffersWithUserPrefersTheUserAwareWaiter(t *testing.T) {
	handler := &userAwareInboundHandler{}
	require.NoError(t, writeInboundBuffersWithUser(handler, []*buf.Buffer{buf.New()}, "alice"))
	require.Equal(t, []string{"alice"}, handler.users)
	require.Equal(t, 1, handler.waits)
	require.Zero(t, handler.writes)
}

func TestWriteInboundBuffersWithUserKeepsTheAnonymousFallbackForOlderHandlers(t *testing.T) {
	handler := &anonymousInboundWaiter{}
	require.NoError(t, writeInboundBuffersWithUser(handler, []*buf.Buffer{buf.New()}, "alice"))
	require.Equal(t, 1, handler.waits)
	require.Zero(t, handler.writes)
}

func TestWriteInboundBuffersWithUserFallsBackToTheUserAwareNonBlockingWriter(t *testing.T) {
	handler := &userAwareInboundWriter{}
	require.NoError(t, writeInboundBuffersWithUser(handler, []*buf.Buffer{buf.New()}, "alice"))
	require.Equal(t, []string{"alice"}, handler.users)
	require.Equal(t, 1, handler.writes)
}

func TestWriteInboundBuffersWithUserPrefersAUserAwareWriterOverAnAnonymousWaiter(t *testing.T) {
	handler := &anonymousWaiterUserWriter{}
	require.NoError(t, writeInboundBuffersWithUser(handler, []*buf.Buffer{buf.New()}, "alice"))
	require.Equal(t, []string{"alice"}, handler.users)
	require.Zero(t, handler.waits, "the anonymous blocking path must not drop the authenticated user")
	require.Zero(t, handler.writes)
}
