package adapter

import (
	"context"
	"time"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
)

type Endpoint interface {
	Lifecycle
	Type() string
	Tag() string
	Outbound
}

type OnDemandEndpoint interface {
	Endpoint
	OnDemand() bool
	SetKeepIdleConnections(keep bool)
}

// OnDemandIdleSuspender is the optional endpoint-owned contract for re-issuing an unchanged
// suspend wish. The endpoint captures the exact session at proposal time and commits only if
// that same session is still current, no activity arrived inside window, and the pause callback
// is still true under the endpoint's own admission lock. ReferenceManager never calls the generic
// keep=false keeper for a reassert; it lets the endpoint validate and commit atomically.
type OnDemandIdleSuspender interface {
	OnDemandEndpoint
	OnDemandSuspendSnapshot() any
	TrySuspendOnDemandIdle(snapshot any, window time.Duration, pauseStillValid func() bool) bool
}

type EndpointRegistry interface {
	option.EndpointOptionsRegistry
	Create(ctx context.Context, router Router, logger log.ContextLogger, tag string, endpointType string, options any) (Endpoint, error)
}

type EndpointManager interface {
	Lifecycle
	StartEndpoint(endpoint Endpoint) error
	Endpoints() []Endpoint
	Get(tag string) (Endpoint, bool)
	Create(ctx context.Context, router Router, logger log.ContextLogger, tag string, endpointType string, options any) error
}
