//go:build windows

package main

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// The Windows daemon authenticates its peers in peer_windows.go (the named-pipe owner of the
// connection), and its take-over path is therefore reached only by a peer the pipe ACL admitted.
// This file is the Windows spelling of that decision; hosts that are neither Windows nor Linux get
// the fail-closed spelling in authorize_unsupported.go instead of this one.
func authorizeTakeOver(ctx context.Context, identity peerIdentity) error {
	return nil
}

func authorizeSetInsecureMode(ctx context.Context, identity peerIdentity, enabled bool) error {
	if enabled {
		return status.Error(codes.PermissionDenied, "enabling insecure mode requires an elevated service command")
	}
	return nil
}
