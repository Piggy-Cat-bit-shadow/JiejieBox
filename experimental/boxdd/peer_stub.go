//go:build !windows && !linux

package main

import (
	"context"

	E "github.com/sagernet/sing/common/exceptions"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Fail closed on hosts with no peer authentication.
//
// Both functions used to return "everything is fine": no server options, and a forged identity of
// `UserID: "local"`. Together with the unix socket being chmod 0o666 and the take-over authorization
// that used to live in authorize_stub.go answering nil on these hosts, that meant any local process
// could connect and be treated as the owner on a host where the daemon has no way to tell peers
// apart. A privilege boundary that cannot identify its caller must refuse to serve, not invent one.
func platformServerOptions(daemon *Daemon) ([]grpc.ServerOption, error) {
	return nil, E.New("the boxdd daemon has no peer authentication on this host; refusing to serve")
}

func platformFallbackPeerIdentity(ctx context.Context) (peerIdentity, error) {
	return peerIdentity{}, status.Error(codes.Unauthenticated,
		"the boxdd daemon cannot identify its peer on this host")
}
