package daemon

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/service/oomkiller"
	"github.com/sagernet/sing/service"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/emptypb"
)

// gatedConnectionManager blocks the first CloseAll after CloseAllConnections captured its instance.
// A reload may close the old instance through the embedded manager; only the first, parked call
// waits for the test's barrier.
type gatedConnectionManager struct {
	adapter.ConnectionManager
	entered chan struct{}
	release chan struct{}
	once    sync.Once
}

func (m *gatedConnectionManager) CloseAll() {
	m.once.Do(func() {
		close(m.entered)
		<-m.release
	})
	m.ConnectionManager.CloseAll()
}

// TestG08CloseAllCapturedBeforeReloadStaysOnOldGenerationAndNewTrafficWorks composes the
// CloseAll × whole-Box reload pair in one execution. A real TCP flow and a real UDP association
// exist on generation A. CloseAll captures A and is parked inside its connection CloseAll; a
// changed document then reloads, publishing B. After B is serving, the old CloseAll is released.
// The request must stay on A's own oom-killer service, A's live flows must end, and B must serve
// fresh TCP and UDP traffic on the same ports with no delivery redirected from A to B.
func TestG08CloseAllCapturedBeforeReloadStaysOnOldGenerationAndNewTrafficWorks(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path == "/hold" {
			flusher, _ := writer.(http.Flusher)
			_, _ = writer.Write([]byte("held-first\n"))
			if flusher != nil {
				flusher.Flush()
			}
			<-request.Context().Done()
			return
		}
		_, _ = writer.Write([]byte("ok"))
	}))
	t.Cleanup(target.Close)
	udpEcho := startG08UDPEcho(t)
	library := newW7LibraryServer(t, w7LibraryDocument(2, 0, -1, 0))
	httpPort := freeLoopbackPort(t)
	socksPort := freeLoopbackPort(t)
	started := productStartedService(t)
	require.NoError(t, started.StartOrReloadService(context.Background(),
		g08Profile(httpPort, socksPort, library.server.URL), nil))
	first := started.Instance()
	require.NotNil(t, first)
	firstReclaim := service.FromContext[*oomkiller.Service](first.ctx)
	require.NotNil(t, firstReclaim)

	proxyURL := &url.URL{Scheme: "http", Host: fmt.Sprintf("127.0.0.1:%d", httpPort)}
	tcpClient := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(proxyURL)}, Timeout: 30 * time.Second}
	tcpResponse, err := tcpClient.Get(target.URL + "/hold")
	require.NoError(t, err)
	tcpReader := bufio.NewReader(tcpResponse.Body)
	firstLine, err := tcpReader.ReadString('\n')
	require.NoError(t, err)
	require.Equal(t, "held-first\n", firstLine)

	association := startSocksUDPAssociation(t, socksPort)
	defer association.udp.Close()
	association.send(t, udpEcho, []byte("udp-before-reload"))
	reply, err := association.receive(t, 10*time.Second)
	require.NoError(t, err)
	require.Equal(t, "udp-before-reload", string(reply))

	gate := &gatedConnectionManager{
		ConnectionManager: first.connectionManager,
		entered:           make(chan struct{}),
		release:           make(chan struct{}),
	}
	first.connectionManager = gate

	closeAllDone := make(chan error, 1)
	go func() {
		_, closeErr := started.CloseAllConnections(context.Background(), &emptypb.Empty{})
		closeAllDone <- closeErr
	}()
	select {
	case <-gate.entered:
	case <-time.After(10 * time.Second):
		t.Fatal("CloseAll never reached the connection-manager traversal")
	}

	reloadDone := make(chan struct{})
	var reloadReport *ServiceChangeReport
	var reloadErr error
	go func() {
		reloadReport, reloadErr = started.ApplyServiceChange(context.Background(),
			g08ProfileWithLog(httpPort, socksPort, library.server.URL, "warn"), nil)
		close(reloadDone)
	}()
	select {
	case <-reloadDone:
	case <-time.After(30 * time.Second):
		t.Fatal("reload did not complete while the old CloseAll traversal was parked")
	}
	require.NoError(t, reloadErr)
	require.Equal(t, ServiceChangeStatusRestarted, reloadReport.Status, "%+v", reloadReport)
	second := started.Instance()
	require.NotNil(t, second)
	require.NotSame(t, first, second)
	secondReclaim := service.FromContext[*oomkiller.Service](second.ctx)
	require.NotNil(t, secondReclaim)

	// The reload ended A's live flows while the first CloseAll was still parked.
	_, readErr := tcpReader.ReadString('\n')
	require.Error(t, readErr, "the old instance's live TCP flow must end at the reload")
	tcpResponse.Body.Close()
	association.send(t, udpEcho, []byte("udp-after-close"))
	_, udpErr := association.receive(t, 2*time.Second)
	require.Error(t, udpErr, "the old instance's UDP association must stop serving at the reload")

	// B serves both transports on the same ports before A's parked traversal is released.
	newTCP, err := tcpClient.Get(target.URL + "/plain")
	require.NoError(t, err)
	newBody, err := io.ReadAll(newTCP.Body)
	newTCP.Body.Close()
	require.NoError(t, err)
	require.Equal(t, "ok", string(newBody))
	newAssociation := startSocksUDPAssociation(t, socksPort)
	defer newAssociation.udp.Close()
	newAssociation.send(t, udpEcho, []byte("udp-after-reload"))
	newReply, err := newAssociation.receive(t, 10*time.Second)
	require.NoError(t, err)
	require.Equal(t, "udp-after-reload", string(newReply))

	close(gate.release)
	select {
	case closeErr := <-closeAllDone:
		require.NoError(t, closeErr)
	case <-time.After(15 * time.Second):
		t.Fatal("the parked CloseAll did not finish after the reload published B")
	}

	require.Equal(t, uint64(1), firstReclaim.PostCloseReclaimRequests(),
		"the close that captured A must deliver its explicit reclaim request to A")
	require.Zero(t, secondReclaim.PostCloseReclaimRequests(),
		"B must not be charged for the CloseAll that captured A")

	// B is still usable after the old traversal completes; the old request did not poison it.
	finalTCP, err := tcpClient.Get(target.URL + "/plain")
	require.NoError(t, err)
	finalBody, err := io.ReadAll(finalTCP.Body)
	finalTCP.Body.Close()
	require.NoError(t, err)
	require.Equal(t, "ok", string(finalBody))
}
