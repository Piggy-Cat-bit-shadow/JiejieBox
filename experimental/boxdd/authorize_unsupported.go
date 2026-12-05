//go:build !linux && !windows

package main

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Fail closed on hosts this daemon has no implementation for.
//
// It used to answer `nil` for every take-over, which reads as "authorized" and is how a host with no
// peer identity of its own (see peer_stub.go, which used to forge `UserID: "local"`) would let any
// local process take over a service owned by another user. The daemon is a privilege boundary: an
// unimplemented authorization is a DENIAL, not a grant.
//
// This is deliberately not a build error. `GOOS=darwin go build ./experimental/boxdd` still
// succeeds, so cross-OS build checks keep working, and the binary refuses at the first privileged
// call instead of pretending to have a policy it does not have.
func authorizeTakeOver(ctx context.Context, identity peerIdentity) error {
	return status.Error(codes.PermissionDenied,
		"take-over authorization is not implemented on this host")
}

func authorizeSetInsecureMode(ctx context.Context, identity peerIdentity, enabled bool) error {
	return status.Error(codes.PermissionDenied,
		"insecure mode is not implemented on this host")
}
