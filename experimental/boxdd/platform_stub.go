//go:build !windows && !(linux && !android)

package main

import (
	E "github.com/sagernet/sing/common/exceptions"
)

// A host with no platform layer cannot run a privileged service: there is no TUN, no system proxy and
// no owner preparation. This used to answer `nil, nil`, which produced a daemon that started, served
// clients and then silently failed every platform operation. Refusing here is the fail-closed
// spelling of the same missing implementation.
func newPlatformInterface(daemon *Daemon) (daemonPlatform, error) {
	return nil, E.New("the boxdd daemon has no platform implementation on this host")
}
