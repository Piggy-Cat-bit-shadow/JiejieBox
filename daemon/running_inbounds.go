package daemon

import (
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing/common/auth"
	N "github.com/sagernet/sing/common/network"
)

// RunningInboundsAPIVersion is the schema version of RunningInboundsState.
const RunningInboundsAPIVersion = 1

// RunningInboundUser is one credential of an actually running HTTP/Mixed inbound.
//
// The password is returned only through the in-process runtime snapshot used by the
// client's local HttpProxy transport. It must never be logged, shown in the UI, or
// sent over the command socket / gRPC / a remote destination.
type RunningInboundUser struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// RunningInbound is one actually started HTTP or Mixed inbound with its real bound
// endpoint (including a dynamic port) and, for local proxy authentication, its users.
type RunningInbound struct {
	Tag          string               `json:"tag"`
	Type         string               `json:"type"`
	Listen       string               `json:"listen"`
	Addresses    []string             `json:"addresses"`
	Port         uint16               `json:"port"`
	Network      []string             `json:"network"`
	TLS          bool                 `json:"tls"`
	HTTPVersions []int                `json:"httpVersions"`
	Users        []RunningInboundUser `json:"users"`
}

// RunningInboundsState is the runtime inbounds snapshot of the active instance.
//
// InstanceID and ActiveRevision are read under the same serviceAccess read lock as
// the inbound list, so a caller can tell whether a snapshot belongs to the instance
// and profile revision it observed earlier (a reload publishes a new identity).
type RunningInboundsState struct {
	Supported      bool             `json:"supported"`
	APIVersion     int              `json:"apiVersion"`
	InstanceID     string           `json:"instanceId"`
	ActiveRevision string           `json:"activeRevision"`
	Inbounds       []RunningInbound `json:"inbounds"`
}

// runningInboundRuntimeInfo is implemented by the HTTP and Mixed inbounds. It is
// deliberately optional and local: the snapshot only involves inbounds that can
// describe a started TCP endpoint.
type runningInboundRuntimeInfo interface {
	RunningListenSnapshot() (listen string, addresses []string, port uint16, ok bool)
	RunningUsersSnapshot() []auth.User
	RunningTLSEnabled() bool
	RunningHTTPVersionsSnapshot() []int
}

// RunningInboundsState returns the HTTP/Mixed inbounds of the currently STARTED
// instance. It reports only endpoints whose TCP listener actually started: a
// not-started, failed, or stopped service returns an empty inbounds list.
//
// The list keeps the configuration order of the running Inbound manager, which is
// the same order the receipt-backed client snapshot parses from its document. It is
// assembled while holding serviceAccess for reading; no credential is logged here.
func (s *StartedService) RunningInboundsState() RunningInboundsState {
	state := RunningInboundsState{
		Supported:  true,
		APIVersion: RunningInboundsAPIVersion,
		Inbounds:   make([]RunningInbound, 0),
	}
	if s == nil {
		return state
	}
	s.serviceAccess.RLock()
	defer s.serviceAccess.RUnlock()
	if s.instance == nil || s.serviceStatus == nil || s.serviceStatus.Status != ServiceStatus_STARTED {
		return state
	}
	box := s.instance.instance
	if box == nil {
		return state
	}
	state.InstanceID = s.instanceID
	state.ActiveRevision = s.instance.revision
	for _, inbound := range box.Inbound().Inbounds() {
		if inbound == nil {
			continue
		}
		inboundType := inbound.Type()
		if inboundType != C.TypeHTTP && inboundType != C.TypeMixed {
			continue
		}
		info, hasInfo := inbound.(runningInboundRuntimeInfo)
		if !hasInfo {
			continue
		}
		listen, addresses, port, ok := info.RunningListenSnapshot()
		if !ok || port == 0 || len(addresses) == 0 {
			continue
		}
		users := make([]RunningInboundUser, 0, len(info.RunningUsersSnapshot()))
		for _, user := range info.RunningUsersSnapshot() {
			users = append(users, RunningInboundUser{
				Username: user.Username,
				Password: user.Password,
			})
		}
		state.Inbounds = append(state.Inbounds, RunningInbound{
			Tag:          inbound.Tag(),
			Type:         inboundType,
			Listen:       listen,
			Addresses:    addresses,
			Port:         port,
			Network:      []string{N.NetworkTCP},
			TLS:          info.RunningTLSEnabled(),
			HTTPVersions: append([]int(nil), info.RunningHTTPVersionsSnapshot()...),
			Users:        users,
		})
	}
	return state
}
