package anytls

// MH06, second judgement: the application-layer half-close exchange already proves the response path
// stays open (TestOutboundHalfCloseKeepsResponsePathOpen). This case adds the socket-state half on a
// host that can report it: after the exchange and a drain window, no socket on the carrier's port may
// still sit in FIN-WAIT-2.
//
// Two honest limits, both recorded rather than papered over:
//   - the probe reads the carrier's port, not the proxied target's (the target conn is not exposed);
//   - it needs `ss`, so the case SKIPs where the tool is absent instead of passing vacuously.

import (
	"context"
	"io"
	"net"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

// carrierPortInFinWait2 lists the sockets in FIN-WAIT-2 that mention the carrier port.
func carrierPortInFinWait2(t *testing.T, port uint16) []string {
	t.Helper()
	output, err := exec.Command("ss", "-tanH", "state", "fin-wait-2").CombinedOutput()
	require.NoError(t, err, "ss failed: %s", string(output))
	suffix := ":" + strconv.Itoa(int(port))
	var matches []string
	for _, line := range strings.Split(string(output), "\n") {
		if strings.Contains(line, suffix) {
			matches = append(matches, strings.TrimSpace(line))
		}
	}
	return matches
}

// TestTheFinWait2ProbeSeesAResidue is the control for the case below: a socket that really is in
// FIN-WAIT-2 must be reported. Without it, "no residue found" could just mean the probe reads
// nothing at all.
func TestTheFinWait2ProbeSeesAResidue(t *testing.T) {
	if _, err := exec.LookPath("ss"); err != nil {
		t.Skip("ss is not available on this host, so the probe cannot be checked")
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	port := uint16(listener.Addr().(*net.TCPAddr).Port)
	released := make(chan struct{})
	t.Cleanup(func() {
		_ = listener.Close()
		close(released)
	})
	go func() {
		conn, acceptErr := listener.Accept()
		if acceptErr != nil {
			return
		}
		defer conn.Close()
		_, _ = conn.Read(make([]byte, 16))
		// Half-close the server side and keep the socket open: the peer has not closed, so this side
		// sits in FIN-WAIT-2 instead of finishing.
		_ = conn.(*net.TCPConn).CloseWrite()
		<-released
	}()

	client, err := net.Dial("tcp", listener.Addr().String())
	require.NoError(t, err)
	defer client.Close()
	_, err = client.Write([]byte("probe"))
	require.NoError(t, err)
	// Read the FIN, then keep this side open so the server side stays in FIN-WAIT-2.
	_, _ = io.ReadAll(client)

	require.Eventually(t, func() bool {
		return len(carrierPortInFinWait2(t, port)) > 0
	}, 3*time.Second, 100*time.Millisecond,
		"the probe did not report a socket that is genuinely in FIN-WAIT-2")
}

func TestHalfCloseLeavesNoFinWait2OnTheTargetPort(t *testing.T) {
	if _, err := exec.LookPath("ss"); err != nil {
		t.Skip("ss is not available on this host, so the socket state cannot be read")
	}

	response := []byte("response written only after the request FIN")
	target := startRespondAfterEOF(t, response)
	_, targetPortText, err := net.SplitHostPort(target)
	require.NoError(t, err)
	targetPort, err := strconv.ParseUint(targetPortText, 10, 16)
	require.NoError(t, err)

	port := startCarrierServer(t, &carrierHandler{target: target})
	outbound := newCarrierOutbound(t, port)

	ctx, cancel := context.WithTimeout(context.Background(), carrierSettle)
	defer cancel()
	conn, err := outbound.DialContext(ctx, N.NetworkTCP, M.ParseSocksaddr("echo.test:443"))
	require.NoError(t, err)
	require.NoError(t, conn.SetDeadline(time.Now().Add(carrierSettle)))

	_, err = conn.Write([]byte("request"))
	require.NoError(t, err)

	// The upload direction half-closes; the target must therefore see EOF and answer, which is the
	// condition this case needs before it may say anything about socket state.
	destinationWriter, _ := N.UnwrapCountWriter(conn, nil)
	duplexDestination, isDuplex := N.UnwrapWriter(destinationWriter).(N.WriteCloser)
	require.True(t, isDuplex, "the outbound no longer hands a half-close-capable writer")
	require.NoError(t, duplexDestination.CloseWrite())

	got := make([]byte, len(response))
	_, err = io.ReadFull(conn, got)
	require.NoError(t, err, "the target did not answer after the half-close, so it never saw the EOF")
	require.Equal(t, response, got)

	require.NoError(t, conn.Close())

	// Both sides are closed now. A socket on the TARGET's own port that still sits in FIN-WAIT-2 after
	// the drain window is a residue; the carrier's port is deliberately not used here, because a reused
	// carrier can stay ESTABLISHED and would make "no residue" pass without proving anything.
	require.Eventually(t, func() bool {
		return len(carrierPortInFinWait2(t, uint16(targetPort))) == 0
	}, 5*time.Second, 100*time.Millisecond,
		"a socket on the target port stayed in FIN-WAIT-2 after both sides closed")
}
