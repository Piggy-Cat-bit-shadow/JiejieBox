package group

import (
	"context"
	"errors"
	"os"

	"github.com/sagernet/sing-box/adapter"
)

// endpointNotReadyForProbe reports whether a refused probe belongs to a tunnel member (or
// a dependency on its path) whose endpoint is immediately refusing dials while its tunnel
// comes up. A timeout is silence, not that typed state. Groups stop the walk: their own
// child probes classify their own leaves.
func endpointNotReadyForProbe(manager adapter.OutboundManager, detour adapter.Outbound, err error) bool {
	if detour == nil || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, os.ErrDeadlineExceeded) {
		return false
	}
	visited := make(map[string]bool)
	var visit func(tag string, node adapter.Outbound) bool
	visit = func(tag string, node adapter.Outbound) bool {
		if tag != "" {
			if visited[tag] {
				return false
			}
			visited[tag] = true
		}
		if node == nil && manager != nil && tag != "" {
			node, _ = manager.Outbound(tag)
		}
		if node == nil {
			return false
		}
		if _, isGroup := node.(adapter.OutboundGroup); isGroup {
			return false
		}
		if reporter, ok := node.(adapter.EndpointNotReadyReporter); ok && reporter.EndpointNotReady() {
			return true
		}
		for _, dependency := range probeOutboundDependencies(node) {
			if visit(dependency, nil) {
				return true
			}
		}
		return false
	}
	return visit(detour.Tag(), detour)
}

// probeOutboundDependencies reads the dependencies of a member without turning a wrapper
// that embeds a nil adapter.Outbound (a test double, or a partial decorator) into a nil
// dereference inside a health round. Such a wrapper has no dependency path to report.
func probeOutboundDependencies(node adapter.Outbound) (dependencies []string) {
	defer func() {
		_ = recover()
	}()
	return node.Dependencies()
}
