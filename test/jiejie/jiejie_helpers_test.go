// Package jiejie_test holds the Jiejie Server Edition production integration
// tests in their own package so they depend only on local Go loopback fixtures.
//
// The upstream `test` package imports the whole upstream integration suite, which
// pulls Docker images for shadowsocks-rust, v2ray, trojan, naive, hysteria, tuic,
// xray and others. Running a Jiejie test there still contacted the Docker daemon
// and downloaded unrelated protocol images, which the server tests do not need.
//
// Everything here is loopback: no Docker, no network beyond localhost, no
// registry access.
package jiejie_test

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"net"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/include"
	"github.com/sagernet/sing-box/option"
	"github.com/stretchr/testify/require"
)

// globalCtx carries the registry the box needs to resolve protocol types. It is
// built from the compiled-in registries, so this package links exactly the build
// it is compiled with (minimal or default).
var globalCtx = include.Context(context.Background())

var _ = adapter.Router(nil)

// startInstance starts a box in-process and returns it.
//
// Unlike the upstream helper this one does NOT overwrite options.Log when the
// caller already supplied an output, so tests can capture real log output.
func startInstance(t *testing.T, options option.Options) *box.Box {
	t.Helper()
	ctx, cancel := context.WithCancel(globalCtx)
	var (
		instance *box.Box
		err      error
	)
	for retry := 0; retry < 3; retry++ {
		instance, err = box.New(box.Options{
			Context: ctx,
			Options: options,
		})
		require.NoError(t, err)
		err = instance.Start()
		if err != nil {
			time.Sleep(time.Second)
			continue
		}
		break
	}
	require.NoError(t, err)
	t.Cleanup(func() {
		instance.Close()
		cancel()
	})
	return instance
}

// reserveTCPPort asks for a free loopback port.
//
// It deliberately verifies BOTH transports: a number the kernel lifts from the
// TCP ephemeral range says nothing about UDP, because Windows keeps separate
// reserved and excluded port ranges per transport. Fixtures here reserve one
// number and then have sing-box bind it for a TCP listener AND for a UDP
// listener (Shadowsocks and MASQUE default to tcp+udp, native Naive binds QUIC
// for its http3 listener), so a TCP-only reservation could later be refused for
// UDP with WSAEACCES. See reserveDualTransportPort for the probe.
func reserveTCPPort(t *testing.T) uint16 {
	t.Helper()
	return reserveDualTransportPort(t)
}

// reserveUDPPort asks the kernel for a free loopback UDP port.
func reserveUDPPort(t *testing.T) uint16 {
	t.Helper()
	listener, err := net.ListenPacket("udp", "127.0.0.1:0")
	require.NoError(t, err)
	defer listener.Close()
	return uint16(listener.LocalAddr().(*net.UDPAddr).Port)
}

// jsonStringValue renders value as a JSON string literal, quotes included, so a
// value such as a Windows certificate path can be spliced into a hand-built JSON
// config without its backslashes being read as JSON escape sequences.
func jsonStringValue(value string) string {
	return strconv.Quote(value)
}

// dualTransportPort* mirror the fixed candidate range of internal/testport: it
// sits below both the Windows (49152+) and the Linux (32768+) ephemeral floors,
// so the kernel's own allocator does not walk the same numbers.
const (
	dualTransportPortFirst = 20000
	dualTransportPortSpan  = 12000
	dualTransportPortTries = 256
)

var dualTransportPortCursor atomic.Uint32

func nextDualTransportPortStart() int {
	return int((uint64(time.Now().UnixNano()) + uint64(dualTransportPortCursor.Add(1))*7919) % uint64(dualTransportPortSpan))
}

// reserveDualTransportPort returns a loopback port number that BOTH a TCP
// listener and a UDP socket can bind.
//
// A number that is free for TCP says nothing about UDP: Windows keeps separate
// reserved and excluded port ranges per transport, so a number obtained from a
// TCP ephemeral bind can be refused for UDP with WSAEACCES. That surfaced as
// "naive http3 disabled: listen udp 127.0.0.1:xxxxx: bind: ... access
// permissions" and made every tcp+udp fixture fail for a non-protocol reason.
// Each candidate is verified by holding the TCP half while the UDP half binds,
// and only a number both halves accepted is returned. The scan is bounded and
// reports the last bind error, so a host-wide port problem fails loudly instead
// of being misread as a protocol defect.
//
// The verification sockets are released before returning because the subject
// binds the number itself, so the release/re-bind window is real - the same
// trade-off as internal/testport.ProbePort, which this module cannot import.
func reserveDualTransportPort(t *testing.T) uint16 {
	t.Helper()
	port, err := probeDualTransportPort()
	require.NoError(t, err)
	return port
}

func probeDualTransportPort() (uint16, error) {
	start := nextDualTransportPortStart()
	var lastErr error
	for attempt := 0; attempt < dualTransportPortTries; attempt++ {
		port := dualTransportPortFirst + (start+attempt)%dualTransportPortSpan
		tcpListener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port})
		if err != nil {
			lastErr = fmt.Errorf("bind tcp half on %d: %w", port, err)
			continue
		}
		udpConn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port})
		if err != nil {
			lastErr = fmt.Errorf("bind udp half on %d: %w", port, err)
			_ = tcpListener.Close()
			continue
		}
		_ = udpConn.Close()
		_ = tcpListener.Close()
		return uint16(port), nil
	}
	return 0, fmt.Errorf("no port number in %d-%d could be bound by both TCP and UDP after %d candidates (last error: %w)",
		dualTransportPortFirst, dualTransportPortFirst+dualTransportPortSpan-1, dualTransportPortTries, lastErr)
}

// mkBase64 returns a base64 random key of the given length, used for SS2022.
func mkBase64(t *testing.T, length int) string {
	t.Helper()
	psk := make([]byte, length)
	_, err := rand.Read(psk)
	require.NoError(t, err)
	return base64.StdEncoding.EncodeToString(psk)
}
