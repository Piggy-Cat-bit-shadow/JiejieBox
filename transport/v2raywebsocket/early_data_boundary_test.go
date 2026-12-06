package v2raywebsocket

// The package had no tests at all: every acceptance row that ran
// `go test ./transport/v2raywebsocket/` got `[no test files]` and exit 0, which reads as a pass
// while proving nothing. This file is the first real case. It pins the two boundaries the early
// data path can silently move:
//
//  1. the FIRST-PACKET boundary: `writeRequest` splits the first Write at exactly
//     `max_early_data`, sends the prefix inside the request target (base64url, appended to the
//     configured path) and the remainder as the first websocket frame. A split that is off by one -
//     or that forwards the whole first Write as a frame - still "works" end to end, so only a
//     server-side observation of the decoded early data can catch it.
//  2. the FRAME boundary: one Write is one binary message, and a Write whose length is exactly
//     max_early_data produces no frame at all.
//
// Two streams run concurrently and carry distinct payloads; each must get its own bytes back, and
// each server connection must report the split for its own stream.

import (
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/option"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/ws"
	"github.com/sagernet/ws/wsutil"
	"github.com/stretchr/testify/require"
)

// earlyStreamPlan is what the server side expects for one stream, so it can stop reading at a
// known total instead of waiting for a deadline.
type earlyStreamPlan struct {
	late   int // bytes that must arrive as frames after the early-data prefix
	second int // bytes of the stream's second Write
}

type earlyStreamObservation struct {
	early  []byte
	frames [][]byte
}

type earlyDataHarness struct {
	prefix string // request path prefix, "/e"
	plans  map[string]earlyStreamPlan

	mutex    sync.Mutex
	observed map[string]earlyStreamObservation
	failure  error
}

func newEarlyDataHarness(prefix string, plans map[string]earlyStreamPlan) *earlyDataHarness {
	return &earlyDataHarness{
		prefix:   prefix,
		plans:    plans,
		observed: make(map[string]earlyStreamObservation),
	}
}

func (h *earlyDataHarness) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	// The client appends the base64url early data to the configured path, so the request target is
	// /e/<stream>/<base64url>.
	rest := strings.TrimPrefix(request.URL.RequestURI(), h.prefix+"/")
	separator := strings.IndexByte(rest, '/')
	if separator <= 0 {
		writer.WriteHeader(http.StatusBadRequest)
		return
	}
	stream := rest[:separator]
	earlyData, err := base64.RawURLEncoding.DecodeString(rest[separator+1:])
	if err != nil {
		writer.WriteHeader(http.StatusBadRequest)
		return
	}
	plan, loaded := h.plans[stream]
	if !loaded {
		writer.WriteHeader(http.StatusNotFound)
		return
	}
	conn, buffered, _, err := ws.UpgradeHTTP(request, writer)
	if err != nil {
		return
	}
	var source io.Reader = conn
	if buffered != nil {
		source = buffered.Reader
	}
	expected := plan.late + plan.second
	frames := make([][]byte, 0, 2)
	total := 0
	for total < expected {
		conn.SetReadDeadline(time.Now().Add(10 * time.Second))
		frame, readErr := ws.ReadFrame(source)
		if readErr != nil {
			h.recordFailure(readErr)
			return
		}
		frame = ws.UnmaskFrame(frame)
		if frame.Header.OpCode.IsControl() {
			continue
		}
		payload := append([]byte(nil), frame.Payload...)
		frames = append(frames, payload)
		total += len(payload)
	}
	echo := append([]byte(nil), earlyData...)
	for _, frame := range frames {
		echo = append(echo, frame...)
	}
	if len(echo) > 0 {
		_ = wsutil.WriteMessage(conn, ws.StateServerSide, ws.OpBinary, echo)
	}
	h.record(stream, earlyStreamObservation{early: earlyData, frames: frames})
	conn.Close()
}

func (h *earlyDataHarness) record(stream string, observation earlyStreamObservation) {
	h.mutex.Lock()
	defer h.mutex.Unlock()
	h.observed[stream] = observation
}

func (h *earlyDataHarness) recordFailure(err error) {
	h.mutex.Lock()
	defer h.mutex.Unlock()
	if h.failure == nil {
		h.failure = err
	}
}

func (h *earlyDataHarness) observedFailure() error {
	h.mutex.Lock()
	defer h.mutex.Unlock()
	return h.failure
}

func (h *earlyDataHarness) observation(t *testing.T, stream string) earlyStreamObservation {
	t.Helper()
	h.mutex.Lock()
	defer h.mutex.Unlock()
	observation, loaded := h.observed[stream]
	require.Truef(t, loaded, "stream %s never completed on the server", stream)
	return observation
}

// TestEarlyWebsocketFirstPacketAndFrameBoundary is the case the debt row asked for: two concurrent
// streams whose first Write straddles max_early_data, asserting the split point and the frame
// counts on the server side, and that each stream gets its own bytes back.
func TestEarlyWebsocketFirstPacketAndFrameBoundary(t *testing.T) {
	t.Parallel()
	const (
		maxEarlyData = 8
		// firstLen is deliberately larger than maxEarlyData and not a multiple of it, so a split
		// that used "whole frames" or "half the payload" instead of maxEarlyData cannot pass.
		firstLen = 8 + 37
		second   = 6
	)
	plans := map[string]earlyStreamPlan{
		"alpha": {late: firstLen - maxEarlyData, second: second},
		"beta":  {late: firstLen - maxEarlyData, second: second},
	}
	harness := newEarlyDataHarness("/e", plans)
	server := httptest.NewServer(harness)
	t.Cleanup(server.Close)
	serverAddr := M.ParseSocksaddr(strings.TrimPrefix(server.URL, "http://"))

	type streamResult struct {
		echo []byte
		err  error
	}
	results := make(map[string]streamResult, len(plans))
	var resultsMutex sync.Mutex
	var wait sync.WaitGroup
	for stream := range plans {
		stream := stream
		wait.Add(1)
		go func() {
			defer wait.Done()
			client, err := NewClient(context.Background(), N.SystemDialer, serverAddr,
				option.V2RayWebsocketOptions{
					Path:         "/e/" + stream + "/",
					MaxEarlyData: maxEarlyData,
				}, nil)
			if err != nil {
				resultsMutex.Lock()
				results[stream] = streamResult{err: err}
				resultsMutex.Unlock()
				return
			}
			defer client.Close()
			conn, err := client.DialContext(context.Background())
			if err != nil {
				resultsMutex.Lock()
				results[stream] = streamResult{err: err}
				resultsMutex.Unlock()
				return
			}
			defer conn.Close()
			// Distinct byte per stream, so a cross-stream leak cannot look like a pass.
			first := make([]byte, firstLen)
			for index := range first {
				first[index] = stream[0]
			}
			written, err := conn.Write(first)
			if err == nil && written != firstLen {
				err = fmt.Errorf("first write returned %d of %d: %w", written, firstLen, io.ErrShortWrite)
			}
			if err == nil {
				written, err = conn.Write([]byte("tail-" + stream[:1]))
				if written != second && err == nil {
					err = fmt.Errorf("second write returned %d of %d: %w", written, second, io.ErrShortWrite)
				}
			}
			var echo []byte
			if err == nil {
				echo = make([]byte, firstLen+second)
				_, err = io.ReadFull(conn, echo)
			}
			resultsMutex.Lock()
			results[stream] = streamResult{echo: echo, err: err}
			resultsMutex.Unlock()
		}()
	}
	wait.Wait()

	require.NoError(t, harness.observedFailure())
	for stream, plan := range plans {
		result := results[stream]
		require.NoErrorf(t, result.err, "stream %s", stream)
		observation := harness.observation(t, stream)
		// 1. first-packet boundary: the early data is exactly the configured prefix, no more.
		require.Lenf(t, observation.early, maxEarlyData,
			"stream %s: early data length", stream)
		// 2. frame boundary: the remainder of the first Write is its own frame, the second Write is
		//    another frame, and nothing is merged or dropped.
		require.Lenf(t, observation.frames, 2, "stream %s: frames", stream)
		require.Lenf(t, observation.frames[0], plan.late,
			"stream %s: the first frame must start exactly at max_early_data", stream)
		require.Lenf(t, observation.frames[1], plan.second,
			"stream %s: the second frame must be the second Write", stream)
		// 3. no cross-stream leak: the echo is this stream's own bytes, in order.
		expected := strings.Repeat(string(stream[0]), firstLen) + "tail-" + stream[:1]
		require.Equal(t, expected, string(result.echo), "stream %s: echoed bytes", stream)
	}
}

// TestEarlyWebsocketExactMaxEarlyDataIsAllEarly pins the comparison against the boundary: a first
// Write of exactly max_early_data bytes must travel entirely as early data and produce no frame.
func TestEarlyWebsocketExactMaxEarlyDataIsAllEarly(t *testing.T) {
	t.Parallel()
	const maxEarlyData = 11
	harness := newEarlyDataHarness("/x", map[string]earlyStreamPlan{
		"solo": {late: 0, second: 4},
	})
	server := httptest.NewServer(harness)
	t.Cleanup(server.Close)
	serverAddr := M.ParseSocksaddr(strings.TrimPrefix(server.URL, "http://"))
	client, err := NewClient(context.Background(), N.SystemDialer, serverAddr,
		option.V2RayWebsocketOptions{Path: "/x/solo/", MaxEarlyData: maxEarlyData}, nil)
	require.NoError(t, err)
	defer client.Close()
	conn, err := client.DialContext(context.Background())
	require.NoError(t, err)
	defer conn.Close()
	first := []byte("eleven-byte")
	require.Len(t, first, maxEarlyData)
	written, err := conn.Write(first)
	require.NoError(t, err)
	require.Equal(t, maxEarlyData, written)
	written, err = conn.Write([]byte("last"))
	require.NoError(t, err)
	require.Equal(t, 4, written)
	echo := make([]byte, maxEarlyData+4)
	_, err = io.ReadFull(conn, echo)
	require.NoError(t, err)
	require.Equal(t, "eleven-bytelast", string(echo))
	observation := harness.observation(t, "solo")
	require.Equal(t, first, observation.early)
	require.Len(t, observation.frames, 1)
	require.Equal(t, []byte("last"), observation.frames[0])
}

// TestWebsocketFrameBoundaryWithoutEarlyData covers the max_early_data = 0 path, which never builds
// an EarlyWebsocketConn: each Write must still be exactly one binary message.
func TestWebsocketFrameBoundaryWithoutEarlyData(t *testing.T) {
	t.Parallel()
	harness := newEarlyDataHarness("/p", map[string]earlyStreamPlan{
		// The plain path sends no early data: the harness reads the two frames named below.
		"plain": {late: 9, second: 6},
	})
	server := httptest.NewServer(harness)
	t.Cleanup(server.Close)
	serverAddr := M.ParseSocksaddr(strings.TrimPrefix(server.URL, "http://"))
	client, err := NewClient(context.Background(), N.SystemDialer, serverAddr,
		option.V2RayWebsocketOptions{Path: "/p/plain/"}, nil)
	require.NoError(t, err)
	defer client.Close()
	conn, err := client.DialContext(context.Background())
	require.NoError(t, err)
	defer conn.Close()
	_, isEarly := conn.(*EarlyWebsocketConn)
	require.False(t, isEarly, "max_early_data = 0 must not build the early-data wrapper")
	written, err := conn.Write([]byte("first-one"))
	require.NoError(t, err)
	require.Equal(t, 9, written)
	_, err = conn.Write([]byte("second"))
	require.NoError(t, err)
	echo := make([]byte, 15)
	_, err = io.ReadFull(conn, echo)
	require.NoError(t, err)
	require.Equal(t, "first-onesecond", string(echo))
	observation := harness.observation(t, "plain")
	require.Empty(t, observation.early)
	require.Len(t, observation.frames, 2)
	require.Equal(t, []byte("first-one"), observation.frames[0])
	require.Equal(t, []byte("second"), observation.frames[1])
}
