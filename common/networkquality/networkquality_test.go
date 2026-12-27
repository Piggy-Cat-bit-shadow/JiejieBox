package networkquality

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	N "github.com/sagernet/sing/common/network"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}

func testOKResponse(request *http.Request, body io.ReadCloser) *http.Response {
	if body == nil {
		body = io.NopCloser(strings.NewReader("ok"))
	}
	return &http.Response{
		StatusCode:    http.StatusOK,
		Status:        "200 OK",
		Header:        make(http.Header),
		Body:          body,
		ContentLength: -1,
		Request:       request,
	}
}

func requireProbeMeasurement(t *testing.T, measurement probeMeasurement, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("runProbe returned an error: %v", err)
	}
	if measurement.bytes != 2 {
		t.Fatalf("runProbe read %d bytes, want 2", measurement.bytes)
	}
	if measurement.total < 0 || measurement.tcp < 0 || measurement.tls < 0 || measurement.httpFirst < 0 || measurement.httpLoaded < 0 {
		t.Fatalf("runProbe returned a negative duration: %+v", measurement)
	}
}

func runProbeWithTrace(t *testing.T, expectReuse bool, invoke func(*httptrace.ClientTrace)) probeMeasurement {
	t.Helper()
	client := &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		trace := httptrace.ContextClientTrace(request.Context())
		if trace == nil {
			return nil, errors.New("request is missing its client trace")
		}
		invoke(trace)
		return testOKResponse(request, nil), nil
	})}
	measurement, err := runProbe(context.Background(), client, "https://probe.invalid/small", expectReuse)
	requireProbeMeasurement(t, measurement, err)
	return measurement
}

func TestRunProbeConcurrentTrace(t *testing.T) {
	t.Run("concurrent_callbacks", func(t *testing.T) {
		client := &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
			trace := httptrace.ContextClientTrace(request.Context())
			if trace == nil ||
				trace.ConnectStart == nil ||
				trace.ConnectDone == nil ||
				trace.TLSHandshakeStart == nil ||
				trace.TLSHandshakeDone == nil ||
				trace.GotConn == nil ||
				trace.WroteRequest == nil ||
				trace.GotFirstResponseByte == nil {
				return nil, errors.New("request is missing a complete client trace")
			}
			const callbackGoroutines = 4
			var ready sync.WaitGroup
			ready.Add(callbackGoroutines)
			start := make(chan struct{})
			var callbacks sync.WaitGroup
			callbacks.Add(callbackGoroutines)
			for i := 0; i < callbackGoroutines; i++ {
				go func(i int) {
					defer callbacks.Done()
					ready.Done()
					<-start
					trace.ConnectStart("tcp", "probe.invalid:443")
					trace.ConnectDone("tcp", "probe.invalid:443", nil)
					trace.TLSHandshakeStart()
					trace.TLSHandshakeDone(tls.ConnectionState{Version: tls.VersionTLS12}, nil)
					trace.GotConn(httptrace.GotConnInfo{Reused: i%2 == 0})
					trace.WroteRequest(httptrace.WroteRequestInfo{})
					trace.GotFirstResponseByte()
				}(i)
			}
			ready.Wait()
			close(start)
			callbacks.Wait()
			return testOKResponse(request, nil), nil
		})}
		measurement, err := runProbe(context.Background(), client, "https://probe.invalid/small", false)
		requireProbeMeasurement(t, measurement, err)
	})

	t.Run("late_callbacks_after_round_trip", func(t *testing.T) {
		traceScheduled := make(chan struct{})
		writerStarted := make(chan struct{})
		stopWriter := make(chan struct{})
		var writers sync.WaitGroup
		var startTraceWriter sync.Once
		defer func() {
			close(stopWriter)
			writers.Wait()
		}()

		client := &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
			trace := httptrace.ContextClientTrace(request.Context())
			if trace == nil {
				return nil, errors.New("request is missing its client trace")
			}
			writers.Add(1)
			go func() {
				defer writers.Done()
				<-traceScheduled
				close(writerStarted)
				for {
					select {
					case <-stopWriter:
						return
					default:
					}
					trace.ConnectStart("tcp", "probe.invalid:443")
					trace.ConnectDone("tcp", "probe.invalid:443", nil)
					trace.TLSHandshakeStart()
					trace.TLSHandshakeDone(tls.ConnectionState{Version: tls.VersionTLS12}, nil)
					trace.GotConn(httptrace.GotConnInfo{Reused: true})
					trace.WroteRequest(httptrace.WroteRequestInfo{})
					trace.GotFirstResponseByte()
					runtime.Gosched()
				}
			}()
			body := &triggerReader{
				Reader: strings.NewReader("ok"),
				trigger: func() {
					startTraceWriter.Do(func() {
						close(traceScheduled)
						<-writerStarted
					})
				},
			}
			return testOKResponse(request, io.NopCloser(body)), nil
		})}
		measurement, err := runProbe(context.Background(), client, "https://probe.invalid/small", false)
		requireProbeMeasurement(t, measurement, err)
	})
}

type triggerReader struct {
	io.Reader
	trigger func()
	once    sync.Once
}

func (r *triggerReader) Read(buffer []byte) (int, error) {
	r.once.Do(r.trigger)
	return r.Reader.Read(buffer)
}

func TestRunProbeTraceFirstTimestampsWin(t *testing.T) {
	t.Run("connect", func(t *testing.T) {
		var startLower, startUpper, doneUpper time.Time
		measurement := runProbeWithTrace(t, false, func(trace *httptrace.ClientTrace) {
			startLower = time.Now()
			trace.ConnectStart("tcp", "probe.invalid:443")
			startUpper = time.Now()
			time.Sleep(5 * time.Millisecond)
			trace.ConnectDone("tcp", "probe.invalid:443", nil)
			doneUpper = time.Now()
			time.Sleep(startUpper.Sub(startLower) + 10*time.Millisecond)
			trace.ConnectDone("tcp", "probe.invalid:443", nil)
			trace.ConnectStart("tcp", "probe.invalid:443")
		})
		if measurement.tcp <= 0 {
			t.Fatalf("later ConnectStart overwrote the first timestamp: tcp=%v", measurement.tcp)
		}
		if measurement.tcp > doneUpper.Sub(startLower) {
			t.Fatalf("later ConnectDone overwrote the first timestamp: tcp=%v, first interval ended by %v", measurement.tcp, doneUpper.Sub(startLower))
		}
	})

	t.Run("tls", func(t *testing.T) {
		var startLower, doneUpper time.Time
		measurement := runProbeWithTrace(t, false, func(trace *httptrace.ClientTrace) {
			startLower = time.Now()
			trace.TLSHandshakeStart()
			time.Sleep(5 * time.Millisecond)
			trace.TLSHandshakeDone(tls.ConnectionState{Version: tls.VersionTLS12}, nil)
			doneUpper = time.Now()
			time.Sleep(doneUpper.Sub(startLower) + 10*time.Millisecond)
			trace.TLSHandshakeDone(tls.ConnectionState{Version: tls.VersionTLS13}, nil)
			trace.TLSHandshakeStart()
		})
		firstIntervalUpper := doneUpper.Sub(startLower)
		if measurement.tls <= 0 {
			t.Fatalf("later TLSHandshakeStart overwrote the first timestamp: tls=%v", measurement.tls)
		}
		if measurement.tls > firstIntervalUpper/2 {
			t.Fatalf("later TLSHandshakeDone overwrote the first timestamp or TLS version: tls=%v, first interval ended by %v", measurement.tls, firstIntervalUpper)
		}
	})
}

var (
	errTestUpload          = errors.New("networkquality test: upload failed")
	errTestDirectionRunner = errors.New("networkquality test: direction runner failed")
)

func testResolvedConfig(t *testing.T) *resolvedConfig {
	t.Helper()
	parse := func(rawURL string) *url.URL {
		parsed, err := url.Parse(rawURL)
		if err != nil {
			t.Fatalf("parse test URL: %v", err)
		}
		return parsed
	}
	return &resolvedConfig{
		smallURL:  parse("https://probe.invalid/small"),
		largeURL:  parse("https://probe.invalid/large"),
		uploadURL: parse("https://probe.invalid/upload"),
	}
}

func TestMeasureParallelReportsUploadError(t *testing.T) {
	downloadStarted := make(chan struct{})
	var startDownload sync.Once
	factory := MeasurementClientFactory(func(
		connectEndpoint string,
		singleConnection bool,
		disableKeepAlives bool,
		readCounters []N.CountFunc,
		writeCounters []N.CountFunc,
	) (*http.Client, error) {
		switch {
		case len(writeCounters) > 0:
			return &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
				<-downloadStarted
				return nil, errTestUpload
			})}, nil
		case len(readCounters) > 0:
			return &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
				startDownload.Do(func() { close(downloadStarted) })
				<-request.Context().Done()
				return nil, request.Context().Err()
			})}, nil
		default:
			return &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
				<-request.Context().Done()
				return nil, request.Context().Err()
			})}, nil
		}
	})

	// The fallback cancellation keeps the unfixed download-first path bounded so
	// the test can observe which error is reported; a fixed implementation must
	// already have returned the immediate upload error before this fires.
	const (
		maxRuntime      = 15 * time.Second
		fallbackCancel  = 2 * time.Second
		promptErrorTime = 1500 * time.Millisecond
	)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	fallbackTimer := time.AfterFunc(fallbackCancel, cancel)
	defer fallbackTimer.Stop()
	started := time.Now()
	download, upload, err := measureParallel(ctx, factory, testResolvedConfig(t), 1, 128, maxRuntime, func(Progress) {})
	elapsed := time.Since(started)
	select {
	case <-downloadStarted:
	default:
		t.Fatal("the download request never started")
	}
	if err == nil {
		t.Fatal("measureParallel returned no error")
	}
	if !errors.Is(err, errTestUpload) {
		t.Fatalf("measureParallel hid the upload root error: got %v", err)
	}
	if errors.Is(err, context.Canceled) || strings.Contains(err.Error(), "measure download") {
		t.Fatalf("measureParallel reported the canceled download instead of the upload error: %v", err)
	}
	if download != nil || upload != nil {
		t.Fatalf("measureParallel returned partial measurements with an error: download=%+v upload=%+v", download, upload)
	}
	if elapsed >= promptErrorTime {
		t.Fatalf("measureParallel took %v to return an immediate upload error (max runtime %v)", elapsed, maxRuntime)
	}
}

func TestMeasureDirectionCancelsWorkersBeforeWait(t *testing.T) {
	factory := MeasurementClientFactory(func(
		connectEndpoint string,
		singleConnection bool,
		disableKeepAlives bool,
		readCounters []N.CountFunc,
		writeCounters []N.CountFunc,
	) (*http.Client, error) {
		return &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
			return nil, errTestDirectionRunner
		})}, nil
	})
	config := testResolvedConfig(t)
	plan := directionPlan{
		dataURL:         config.largeURL,
		probeURL:        config.smallURL,
		connectEndpoint: config.connectEndpoint,
	}
	const maxRuntime = 6 * time.Second
	started := time.Now()
	measurement, err := measureDirection(context.Background(), factory, plan, 128, maxRuntime, func(int64, int32) {})
	elapsed := time.Since(started)
	if measurement != nil {
		t.Fatalf("measureDirection returned a measurement with an error: %+v", measurement)
	}
	if !errors.Is(err, errTestDirectionRunner) {
		t.Fatalf("measureDirection returned the wrong error: %v", err)
	}
	if errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("measureDirection reported the max runtime instead of the runner error: %v", err)
	}
	if elapsed >= 2*time.Second {
		t.Fatalf("measureDirection waited %v for workers after an immediate error (max runtime %v)", elapsed, maxRuntime)
	}
}
