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

// OnDemandSuspendDisposition is the endpoint's single current answer when ReferenceManager asks
// whether a pause may propose a suspend. A bare nil snapshot used to mean both "already
// suspended/closed" and "still connecting"; those need opposite scheduling: terminal vs retry.
type OnDemandSuspendDisposition uint8

const (
	OnDemandSuspendInactive OnDemandSuspendDisposition = iota
	OnDemandSuspendConnecting
	OnDemandSuspendReady
)

// OnDemandIdleSuspenderState is the optional stronger report. OnDemandSuspendState returns the
// disposition and, only for OnDemandSuspendReady, the exact captured session snapshot from one
// synchronized observation. Older implementations keep the two-method contract and their nil
// snapshot is treated as a still-connecting retry by ReferenceManager.
type OnDemandIdleSuspenderState interface {
	OnDemandIdleSuspender
	OnDemandSuspendState() (any, OnDemandSuspendDisposition)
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
