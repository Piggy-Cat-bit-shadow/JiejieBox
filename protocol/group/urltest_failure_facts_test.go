package group

import (
	"context"
	"errors"
	"net"
	"syscall"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

// What a failed traffic dial is allowed to conclude about the COMMITTED member of a URL-test group.
//
// # The gap these close (g11-dsrt/DS10)
//
// A failed DialContext clears the cached selection and requests a forced health round, unless the
// failure is a cancellation or a diagnostic dial. The check never read adapter.FailureFacts, so a
// failure the producer had already attributed to the DESTINATION - a refused target, a reset - still
// discarded the committed member and started a probe round against every member. The balancing
// group has drawn the narrow line for a long time (PenalizeMemberGlobally); this is the same
// judgement at the URL-test selection:
//
//   - direct/block member: its dial IS the destination dial (adapter.DialsDestination), so no errno
//     it reports is evidence about the member;
//   - a classified failure (mieru, naive): caller, local-policy and target origins are not evidence
//     about the member's path;
//   - everything else - a path/proxy failure, or an unclassified error - still moves the selection,
//     exactly as before. The last two tests are the controls that keep the change narrow.

// failureFactsMember fails every traffic dial with the error the test installs. It is a member, not
// a dialer double: Type/Tag/Network/DialContext/ListenPacket are the real interface.
type failureFactsMember struct {
	adapter.Outbound
	tag        string
	typeName   string
	trafficErr error
}

func (o *failureFactsMember) Type() string {
	if o.typeName != "" {
		return o.typeName
	}
	return "stub"
}
func (o *failureFactsMember) Tag() string       { return o.tag }
func (o *failureFactsMember) Network() []string { return []string{N.NetworkTCP, N.NetworkUDP} }

func (o *failureFactsMember) DialContext(context.Context, string, M.Socksaddr) (net.Conn, error) {
	return nil, o.trafficErr
}

func (o *failureFactsMember) ListenPacket(context.Context, M.Socksaddr) (net.PacketConn, error) {
	return nil, o.trafficErr
}

// TestATargetSideDialFailureDoesNotClearTheSelectionOrRequestARecheck is the acceptance assertion.
func TestATargetSideDialFailureDoesNotClearTheSelectionOrRequestARecheck(t *testing.T) {
	targetFailure := adapter.WrapFailure(errors.New("connection refused"), adapter.TargetFailureFacts())
	member := &failureFactsMember{tag: "node-a", trafficErr: targetFailure}

	group, storage := newGroupFixture(t, "https://probe.example/generate_204", member)
	storage.StoreURLTestHistoryFor("node-a", group.scope, &adapter.URLTestHistory{Time: time.Now(), Delay: 20})
	group.selected.Store(&selectedState{tcp: member, udp: member})

	outbound := newTestURLTestWrapper(group, log.NewNOPFactory().NewLogger("urltest"))
	_, err := outbound.DialContext(context.Background(), N.NetworkTCP, M.ParseSocksaddr("203.0.113.9:443"))
	require.Error(t, err, "the caller must still be told the dial failed")

	// The error itself is unchanged: this is about what the group concluded, not about rewriting it.
	facts, hasFacts := adapter.FailureFactsOf(err)
	require.True(t, hasFacts, "the producer's classification must survive to the caller")
	require.Equal(t, adapter.FailureOriginTarget, facts.Origin)

	state := group.selected.Load()
	require.NotNil(t, state, "the selection must not be replaced by an empty state")
	require.NotNil(t, state.tcp,
		"a target-side refusal is not evidence about the member: clearing the committed selection "+
			"would let a website that is down move the group")
	require.Same(t, member, state.tcp, "the committed member must still be the member that failed")
	require.Zero(t, group.recheckRequested,
		"and it must not request a health round: a round probes every member, and its verdict could "+
			"then move the whole group on evidence about the target")
	require.NotNil(t, storage.LoadURLTestHistoryFor("node-a", group.scope),
		"the measurement is still correct, because nothing about the member failed")
}

// TestATargetSideTimeoutDoesNotClearTheSelection is the second half of the acceptance: a TIMEOUT the
// producer attributed to the destination is the same non-evidence as a refusal.
func TestATargetSideTimeoutDoesNotClearTheSelection(t *testing.T) {
	// A net timeout, NOT context.DeadlineExceeded: the latter was already excluded before this
	// change, so using it would make the assertion pass without the facts rule.
	targetTimeout := adapter.WrapFailure(timeoutDialError{}, adapter.TargetFailureFacts())
	member := &failureFactsMember{tag: "node-a", trafficErr: targetTimeout}

	group, storage := newGroupFixture(t, "https://probe.example/generate_204", member)
	storage.StoreURLTestHistoryFor("node-a", group.scope, &adapter.URLTestHistory{Time: time.Now(), Delay: 20})
	group.selected.Store(&selectedState{tcp: member, udp: member})

	outbound := newTestURLTestWrapper(group, log.NewNOPFactory().NewLogger("urltest"))
	_, err := outbound.DialContext(context.Background(), N.NetworkTCP, M.ParseSocksaddr("203.0.113.9:443"))
	require.Error(t, err)

	state := group.selected.Load()
	require.NotNil(t, state)
	require.NotNil(t, state.tcp, "a target-side timeout must not clear the selection")
	require.Same(t, member, state.tcp)
	require.Zero(t, group.recheckRequested, "nor request a health round")
}

// TestADirectMembersTargetFailureDoesNotClearTheSelection pins the structural rule: a direct/block
// member's dial IS the destination dial, so its error describes the target even when no producer
// attached a fact.
func TestADirectMembersTargetFailureDoesNotClearTheSelection(t *testing.T) {
	member := &failureFactsMember{tag: "direct", typeName: C.TypeDirect, trafficErr: syscall.ECONNREFUSED}

	group, storage := newGroupFixture(t, "https://probe.example/generate_204", member)
	storage.StoreURLTestHistoryFor("direct", group.scope, &adapter.URLTestHistory{Time: time.Now(), Delay: 20})
	group.selected.Store(&selectedState{tcp: member, udp: member})

	outbound := newTestURLTestWrapper(group, log.NewNOPFactory().NewLogger("urltest"))
	_, err := outbound.DialContext(context.Background(), N.NetworkTCP, M.ParseSocksaddr("203.0.113.9:443"))
	require.Error(t, err)

	state := group.selected.Load()
	require.NotNil(t, state)
	require.NotNil(t, state.tcp,
		"a direct member dials the destination itself, so a refusal from it is the target's answer, "+
			"not evidence about the member")
	require.Same(t, member, state.tcp)
	require.Zero(t, group.recheckRequested)
}

// TestAPathSideDialFailureStillClearsTheSelectionAndRequestsARecheck is the first negative control:
// the narrow judgement must not become "never clear anything". A classified PATH failure is exactly
// the evidence a health round exists to re-examine.
func TestAPathSideDialFailureStillClearsTheSelectionAndRequestsARecheck(t *testing.T) {
	pathFailure := adapter.WrapFailure(syscall.ENETUNREACH, adapter.PathFailureFacts(adapter.FailureStageDial))
	member := &failureFactsMember{tag: "node-a", trafficErr: pathFailure}

	group, storage := newGroupFixture(t, "https://probe.example/generate_204", member)
	storage.StoreURLTestHistoryFor("node-a", group.scope, &adapter.URLTestHistory{Time: time.Now(), Delay: 20})
	group.selected.Store(&selectedState{tcp: member, udp: member})

	outbound := newTestURLTestWrapper(group, log.NewNOPFactory().NewLogger("urltest"))
	_, err := outbound.DialContext(context.Background(), N.NetworkTCP, M.ParseSocksaddr("203.0.113.9:443"))
	require.Error(t, err)

	state := group.selected.Load()
	require.NotNil(t, state)
	require.Nil(t, state.tcp,
		"a path failure is evidence about the member, so the committed selection must be cleared")
	require.Positive(t, group.recheckRequested,
		"and a health round must be requested, because a probe is the only thing that can re-examine it")
}

// TestAnUnclassifiedDialFailureStillClearsTheSelection is the compatibility control: a member whose
// producer attached no facts keeps the historical behaviour, so this change is narrow rather than a
// silent redefinition of "the dial failed".
func TestAnUnclassifiedDialFailureStillClearsTheSelection(t *testing.T) {
	member := &failureFactsMember{tag: "node-a", trafficErr: errors.New("connection refused")}

	group, storage := newGroupFixture(t, "https://probe.example/generate_204", member)
	storage.StoreURLTestHistoryFor("node-a", group.scope, &adapter.URLTestHistory{Time: time.Now(), Delay: 20})
	group.selected.Store(&selectedState{tcp: member, udp: member})

	outbound := newTestURLTestWrapper(group, log.NewNOPFactory().NewLogger("urltest"))
	_, err := outbound.DialContext(context.Background(), N.NetworkTCP, M.ParseSocksaddr("203.0.113.9:443"))
	require.Error(t, err)

	state := group.selected.Load()
	require.NotNil(t, state)
	require.Nil(t, state.tcp,
		"without a classification the conservative historical rule still applies: the member that "+
			"failed a real dial is cleared until a probe says otherwise")
	require.Positive(t, group.recheckRequested)
}
