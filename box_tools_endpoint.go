package box

import (
	"context"
	"time"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	E "github.com/sagernet/sing/common/exceptions"
)

// StartToolsEndpoint brings the tunnel endpoint named by tag up after PreStart.
//
// The `tools` commands stop after the pre-start: every component is initialized, and outbounds,
// DNS and the router go through the start stage. A tunnel endpoint is not ready then: it brings
// its device up at post-start, which the tools commands never reach, so `tools ... -o <endpoint>`
// is refused as "not ready yet". This runs the stages after the start stage (post-start, then
// finish-start) for the endpoint of tag and the endpoints it reaches through `detour` (directly or
// through outbounds), dependencies first, each in the same Scope Start uses. No other endpoint of
// the configuration is touched. Then every one of them that can tell when its tunnel is up
// (adapter.EndpointReadyWaiter) is waited for, no longer than C.TCPTimeout.
//
// tag may name an outbound whose `detour` leads to an endpoint. A tag with no endpoint behind it, a
// group (its members are not started for a one-shot tool) and an empty tag are a no-op. On an
// error the box is closed, as PreStart does.
func (s *Box) StartToolsEndpoint(tag string) error {
	err := s.startToolsEndpoint(tag)
	if err != nil {
		s.Close()
		return err
	}
	return nil
}

func (s *Box) startToolsEndpoint(tag string) error {
	if tag == "" {
		return nil
	}
	endpoints := s.toolsEndpointChain(tag)
	err := startToolsEndpointStages(s.endpoint, endpoints)
	if err != nil {
		return err
	}
	return waitToolsEndpointReady(s.scope.Context(), C.TCPTimeout, endpoints)
}

// toolsEndpointStageRunner is the endpoint manager's single-stage entry (StartEndpointStage). The
// stage must run through the manager's own per-endpoint Scope, never directly through the Box
// root Scope: only the manager's Scope is the one Initialize and StartEndpoint gave the endpoint.
type toolsEndpointStageRunner interface {
	StartEndpointStage(endpoint adapter.Endpoint, stage adapter.StartStage) error
}

// startToolsEndpointStages runs the stages a full Start would run after the start stage for the
// given endpoints, dependencies first, each in the same manager-owned endpoint Scope its
// Initialize and Start stages used (so Close cancels every stage and runs the cleanups in the
// correct reverse order, exactly once).
func startToolsEndpointStages(runner toolsEndpointStageRunner, endpoints []adapter.Endpoint) error {
	for _, stage := range []adapter.StartStage{adapter.StartStatePostStart, adapter.StartStateStarted} {
		for _, endpoint := range endpoints {
			err := runner.StartEndpointStage(endpoint, stage)
			if err != nil {
				return err
			}
		}
	}
	return nil
}

// waitToolsEndpointReady waits for the endpoints whose tunnel comes up in the background, each
// with its own deadline onto the caller's context.
func waitToolsEndpointReady(ctx context.Context, timeout time.Duration, endpoints []adapter.Endpoint) error {
	for _, endpoint := range endpoints {
		waiter, isWaiter := endpoint.(adapter.EndpointReadyWaiter)
		if !isWaiter {
			continue
		}
		waitCtx, cancel := context.WithTimeout(ctx, timeout)
		err := waiter.WaitEndpointReady(waitCtx)
		cancel()
		if err != nil {
			return E.Cause(err, "wait for endpoint/", endpoint.Type(), "[", endpoint.Tag(), "]")
		}
	}
	return nil
}

// toolsEndpointChain returns the endpoints tag leads to through detour, its own one included,
// dependencies first. The walk goes through outbounds, which PreStart has started already, and
// stops at a group: its members are not brought up for a command. The outbound manager rejects an
// endpoint dependency cycle at start; the visited set only guards the walk.
func (s *Box) toolsEndpointChain(tag string) []adapter.Endpoint {
	var (
		chain   []adapter.Endpoint
		visited = make(map[string]bool)
		visit   func(tag string)
	)
	visit = func(tag string) {
		if visited[tag] {
			return
		}
		visited[tag] = true
		outbound, loaded := s.outbound.Outbound(tag) // endpoints included
		if !loaded {
			return
		}
		if _, isGroup := outbound.(adapter.OutboundGroup); isGroup {
			return
		}
		for _, dependency := range outbound.Dependencies() {
			visit(dependency)
		}
		if endpoint, isEndpoint := s.endpoint.Get(tag); isEndpoint {
			chain = append(chain, endpoint)
		}
	}
	visit(tag)
	return chain
}
