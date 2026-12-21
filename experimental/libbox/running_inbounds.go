package libbox

import "encoding/json"

// RunningInboundsSnapshot returns the HTTP/Mixed inbounds of the currently started
// service as a JSON document (additive API; an older kernel simply has no method).
//
// It includes the real bound endpoint of each started inbound (also when
// listen_port is 0, so a dynamic port is reported as actually bound) and the
// inbound users needed for local Proxy-Authorization. The result is an in-process
// value only: it must not be logged, persisted, displayed, or forwarded over gRPC.
//
// The document is:
//
//	{"supported":true,"apiVersion":1,"instanceId":"...","activeRevision":"...",
//	 "inbounds":[{"tag":"...","type":"mixed","listen":"127.0.0.1",
//	              "addresses":["127.0.0.1"],"port":2080,"network":["tcp"],
//	              "tls":false,"users":[{"username":"u","password":"p"}]}]}
//
// When no instance is started the document has empty instanceId/activeRevision and
// an empty inbounds array.
func (s *CommandServer) RunningInboundsSnapshot() string {
	if s == nil || s.StartedService == nil {
		return `{"supported":false,"apiVersion":1,"instanceId":"","activeRevision":"","inbounds":[]}`
	}
	content, err := json.Marshal(s.StartedService.RunningInboundsState())
	if err != nil {
		return `{"supported":false,"apiVersion":1,"instanceId":"","activeRevision":"","inbounds":[]}`
	}
	return string(content)
}
