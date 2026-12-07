package daemon

// CFG-01: one real configuration operation, observed on four surfaces that must agree.
//
// The acceptance question is not "does a reload work" - whole-Box reloads are covered elsewhere -
// but "do the effective value, the persisted document, the object that is actually running and the
// receipt a consumer reads all describe the SAME operation". This test drives the production apply
// entry (`ApplyServiceChangeWithRequest`), a real Box with a real loopback SOCKS listener carrying
// real bytes, a real on-disk configtx store, and a real gRPC `StartedService` server through which
// the UI-side consumer (`GetLastServiceChange`) reads the receipt back.
//
// It also covers the two halves of the failure contract that a launch debug has to see:
//
//   - a candidate that does not even parse is refused BEFORE the running Box is touched, the old
//     value keeps serving, and the report says so (retained + the active revision unchanged);
//   - a candidate that parses but fails to build recovers to the stored last-good document, and the
//     next start from the same store returns to that same document.

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/protobuf/types/known/emptypb"
)

func cfg01Profile(port int) string {
	return fmt.Sprintf(`{
  "log": {"level": "error"},
  "inbounds": [{"type": "socks", "tag": "cfg01-in", "listen": "127.0.0.1", "listen_port": %d}],
  "outbounds": [{"type": "direct", "tag": "direct"}],
  "route": {"final": "direct"}
}`, port)
}

// cfg01EchoServer is the far end: a real TCP peer that echoes the bytes it receives.
func cfg01EchoServer(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for {
			conn, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}
			go func() {
				defer conn.Close()
				_, _ = io.Copy(conn, conn)
			}()
		}
	}()
	return listener.Addr().String()
}

// cfg01EchoThroughSocks sends payload through the configuration's SOCKS inbound to the echo
// server and returns the bytes that came back. A relay that accepts the CONNECT but does not carry
// bytes fails here, which is what makes this a check of the RUNNING OBJECT rather than of a status
// field.
func cfg01EchoThroughSocks(t *testing.T, socksPort int, destination string, payload []byte) []byte {
	t.Helper()
	address := fmt.Sprintf("127.0.0.1:%d", socksPort)
	deadline := time.Now().Add(10 * time.Second)
	var conn net.Conn
	var err error
	for {
		conn, err = net.DialTimeout("tcp", address, 2*time.Second)
		if err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the configured SOCKS listener %s never accepted: %v", address, err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	defer conn.Close()
	require.NoError(t, conn.SetDeadline(time.Now().Add(10*time.Second)))

	_, err = conn.Write([]byte{0x05, 0x01, 0x00})
	require.NoError(t, err)
	greeting := make([]byte, 2)
	_, err = io.ReadFull(conn, greeting)
	require.NoError(t, err)
	require.Equal(t, []byte{0x05, 0x00}, greeting)

	host, portText, err := net.SplitHostPort(destination)
	require.NoError(t, err)
	parsed := net.ParseIP(host).To4()
	require.NotNil(t, parsed, "the echo server must be an IPv4 loopback for this client")
	var port int
	_, err = fmt.Sscanf(portText, "%d", &port)
	require.NoError(t, err)
	request := []byte{0x05, 0x01, 0x00, 0x01}
	request = append(request, parsed...)
	request = append(request, byte(port>>8), byte(port))
	_, err = conn.Write(request)
	require.NoError(t, err)
	reply := make([]byte, 4)
	_, err = io.ReadFull(conn, reply)
	require.NoError(t, err)
	require.Equal(t, byte(0x00), reply[1], "SOCKS CONNECT refused: %x", reply)
	_, err = io.ReadFull(conn, make([]byte, 6))
	require.NoError(t, err)
	require.NoError(t, conn.SetDeadline(time.Now().Add(10*time.Second)))

	_, err = conn.Write(payload)
	require.NoError(t, err)
	echoed := make([]byte, len(payload))
	_, err = io.ReadFull(conn, echoed)
	require.NoError(t, err)
	return echoed
}

// cfg01PortRefused reports whether nothing is listening on a loopback port any more.
func cfg01PortRefused(port int) bool {
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 500*time.Millisecond)
	if err != nil {
		return true
	}
	_ = conn.Close()
	return false
}

func cfg01Payload() []byte {
	payload := make([]byte, 8192)
	_, err := rand.Read(payload)
	if err != nil {
		panic(err)
	}
	// Distinctive ends so a report can name the first and last byte without dumping the buffer.
	copy(payload[:8], []byte("FIRSTPKT"))
	copy(payload[len(payload)-8:], []byte("LASTPKT!"))
	return payload
}

// cfg01ReadReceipt is the UI-side consumer: the receipt is read back over a real gRPC connection,
// not from the in-process struct the test already holds.
func cfg01ReadReceipt(t *testing.T, client StartedServiceClient) ServiceChangeReport {
	t.Helper()
	document, err := client.GetLastServiceChange(context.Background(), &emptypb.Empty{})
	require.NoError(t, err)
	var report ServiceChangeReport
	require.NoError(t, json.Unmarshal([]byte(document.Json), &report))
	return report
}

func TestCFG01OneApplyIsTheSameOperationOnEverySurface(t *testing.T) {
	workDirectory := t.TempDir()
	storeDirectory := t.TempDir()
	echoAddress := cfg01EchoServer(t)
	payload := cfg01Payload()

	service := NewStartedService(ServiceOptions{
		Context:                 crossSystemContext(t, workDirectory, nil),
		ConfigRecoveryDirectory: storeDirectory,
		RecoverToLastGood:       true,
	})
	t.Cleanup(func() {
		_ = service.CloseService()
		service.Close()
	})

	// A real gRPC server for the consumer surface.
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	server := NewServer(service, "")
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)
	connection, err := grpc.NewClient(listener.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	t.Cleanup(func() { _ = connection.Close() })
	client := NewStartedServiceClient(connection)

	// ---- 1. start: config A becomes the persisted and the running document ----
	portA := freeLoopbackPort(t)
	configA := cfg01Profile(portA)
	reportA, err := service.ApplyServiceChangeWithRequest(context.Background(), "cfg01-apply-a", configA, nil)
	require.NoError(t, err)
	require.NotNil(t, reportA)
	require.Equal(t, ServiceChangeStatusStarted, reportA.Status)
	require.Equal(t, "cfg01-apply-a", reportA.RequestID, "the receipt must belong to THIS request")
	require.NotEmpty(t, reportA.InstanceID, "a started service must name the instance that runs")
	require.Equal(t, configRevisionOf(configA), reportA.ActiveRevision)
	require.Equal(t, persistenceSaved, reportA.Persistence, "the document must be persisted, not degraded")
	require.Equal(t, configA, storedActive(t, storeDirectory), "the store must hold exactly the running document")

	echoed := cfg01EchoThroughSocks(t, portA, echoAddress, payload)
	require.Equal(t, payload, echoed, "the configured inbound must carry the bytes unchanged")
	require.Equal(t, []byte("FIRSTPKT"), echoed[:8])
	require.Equal(t, []byte("LASTPKT!"), echoed[len(echoed)-8:])

	receiptA := cfg01ReadReceipt(t, client)
	require.Equal(t, reportA.RequestID, receiptA.RequestID, "the consumer read a DIFFERENT operation's report")
	require.Equal(t, reportA.Status, receiptA.Status)
	require.Equal(t, reportA.ActiveRevision, receiptA.ActiveRevision)
	require.Equal(t, reportA.InstanceID, receiptA.InstanceID)
	require.Equal(t, reportA.Persistence, receiptA.Persistence)

	// ---- 2. reload to config B: new value, new running object, new receipt ----
	portB := freeLoopbackPort(t)
	configB := cfg01Profile(portB)
	reportB, err := service.ApplyServiceChangeWithRequest(context.Background(), "cfg01-apply-b", configB, nil)
	require.NoError(t, err)
	require.Equal(t, ServiceChangeStatusRestarted, reportB.Status, "a changed inbound port cannot be applied live")
	require.Equal(t, "cfg01-apply-b", reportB.RequestID)
	require.NotEqual(t, reportA.InstanceID, reportB.InstanceID, "a restart must produce a new instance identity")
	require.Equal(t, configRevisionOf(configB), reportB.ActiveRevision)
	require.Equal(t, persistenceSaved, reportB.Persistence)
	require.Equal(t, configB, storedActive(t, storeDirectory), "the persisted document must be the one now running")

	echoed = cfg01EchoThroughSocks(t, portB, echoAddress, payload)
	require.Equal(t, payload, echoed, "the reloaded configuration must serve the same byte contract")
	require.True(t, cfg01PortRefused(portA), "the OLD inbound port is still accepting: the old object was not replaced")

	receiptB := cfg01ReadReceipt(t, client)
	require.Equal(t, reportB.RequestID, receiptB.RequestID)
	require.Equal(t, reportB.Status, receiptB.Status)
	require.Equal(t, reportB.ActiveRevision, receiptB.ActiveRevision)
	require.Equal(t, reportB.InstanceID, receiptB.InstanceID)

	// ---- 3. an invalid value is refused, the old value keeps serving, and the record explains it ----
	invalidConfig := `{
  "log": {"level": "error"},
  "inbounds": [{"type": "socks", "tag": "cfg01-in", "listen": "127.0.0.1", "listen_port": "not-a-port"}]
}`
	reportInvalid, invalidErr := service.ApplyServiceChangeWithRequest(context.Background(), "cfg01-apply-invalid", invalidConfig, nil)
	require.Error(t, invalidErr, "an illegal value must be refused")
	require.NotNil(t, reportInvalid)
	require.Equal(t, ServiceChangeStatusFailed, reportInvalid.Status)
	require.True(t, reportInvalid.Retained, "the old configuration must be retained")
	require.Equal(t, reportB.ActiveRevision, reportInvalid.ActiveRevision,
		"the receipt must name the document that is STILL running")
	require.Equal(t, "cfg01-apply-invalid", reportInvalid.RequestID)
	require.Contains(t, reportInvalid.Reason, "listen_port", "the refusal must name the offending field")
	require.Contains(t, reportInvalid.Reason, "uint16", "the refusal must say what type was expected")

	require.Equal(t, payload, cfg01EchoThroughSocks(t, portB, echoAddress, payload),
		"a refused candidate must not disturb the running configuration")
	require.Equal(t, configB, storedActive(t, storeDirectory), "a refused candidate must not reach the store")

	receiptInvalid := cfg01ReadReceipt(t, client)
	require.Equal(t, "cfg01-apply-invalid", receiptInvalid.RequestID,
		"the UI read the previous receipt instead of the refusal")
	require.Equal(t, ServiceChangeStatusFailed, receiptInvalid.Status)
	require.True(t, receiptInvalid.Retained)
	require.Equal(t, reportInvalid.ActiveRevision, receiptInvalid.ActiveRevision)

	// ---- 4. a parseable candidate that cannot build recovers to the stored document ----
	// The rule names a rule-set the document never declares: parsing succeeds, the Box build fails.
	buildFailing := `{"log":{"level":"error"},"route":{"rules":[{"rule_set":"missing","action":"reject"}]}}`
	reportRecovered, err := service.ApplyServiceChangeWithRequest(context.Background(), "cfg01-apply-recover", buildFailing, nil)
	require.NoError(t, err, "with recovery enabled the service is running again, so the call succeeds")
	require.Equal(t, ServiceChangeStatusRecovered, reportRecovered.Status)
	require.True(t, reportRecovered.Retained, "the recovered document is the one that was already running")
	require.Equal(t, reportB.ActiveRevision, reportRecovered.ActiveRevision)
	require.Contains(t, reportRecovered.Reason, "missing", "the recovery must keep the failure that caused it")
	require.Equal(t, configB, storedActive(t, storeDirectory),
		"a recovery must not overwrite the last-good document with the failed candidate")

	recoveryDocument, err := client.GetLastConfigRecovery(context.Background(), &emptypb.Empty{})
	require.NoError(t, err)
	var recoveryInfo ConfigRecoveryInfo
	require.NoError(t, json.Unmarshal([]byte(recoveryDocument.Json), &recoveryInfo))
	require.Contains(t, recoveryInfo.Error, "missing", "the UI-side recovery record must name the failure")
	require.NotEqual(t, recoveryInfo.FailedRevision, recoveryInfo.ActiveRevision)

	require.Equal(t, payload, cfg01EchoThroughSocks(t, portB, echoAddress, payload),
		"the recovered configuration must be the one serving")

	// ---- 5. the SAME failure again: a repeated recovery is not silently a fresh start ----
	reportAgain, err := service.ApplyServiceChangeWithRequest(context.Background(), "cfg01-apply-recover-2", buildFailing, nil)
	require.NoError(t, err)
	require.Equal(t, ServiceChangeStatusRecovered, reportAgain.Status)
	require.Equal(t, reportB.ActiveRevision, reportAgain.ActiveRevision,
		"the second recovery must converge on the same stored document")
	require.Equal(t, configB, storedActive(t, storeDirectory))
	require.Equal(t, payload, cfg01EchoThroughSocks(t, portB, echoAddress, payload))

	// ---- 6. a new service process over the same store returns to the same old configuration ----
	require.NoError(t, service.CloseService())
	service.Close()

	restarted := NewStartedService(ServiceOptions{
		Context:                 crossSystemContext(t, t.TempDir(), nil),
		ConfigRecoveryDirectory: storeDirectory,
		RecoverToLastGood:       true,
	})
	t.Cleanup(func() {
		_ = restarted.CloseService()
		restarted.Close()
	})
	reportRestart, err := restarted.ApplyServiceChangeWithRequest(context.Background(), "cfg01-apply-restart", anotherBuildFailingConfig, nil)
	require.NoError(t, err)
	require.Equal(t, ServiceChangeStatusRecovered, reportRestart.Status,
		"a fresh process over a populated store must recover rather than claim the candidate started")
	require.Equal(t, configRevisionOf(configB), reportRestart.ActiveRevision,
		"the restart returned to a different document than the stored one")
	require.Equal(t, configB, storedActive(t, storeDirectory))
	require.Equal(t, payload, cfg01EchoThroughSocks(t, portB, echoAddress, payload),
		"the configuration recovered from disk must serve the same bytes")
}
