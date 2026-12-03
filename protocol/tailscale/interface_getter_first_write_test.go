//go:build with_tailscale

package tailscale

// The FIRST publication of the interface getter is the one that cannot be fixed with a
// lock, and these tests pin it.
//
// # Why a subprocess
//
// The defect is a property of PROCESS STARTUP: tailscale's netmon reads its global getter
// (`net/netmon/state.go: altNetInterfaces`) with no lock, so a first write is only safe if it
// happens before any netmon reader can exist. Once a process has a Box with a plain tailscale
// or tailcat node, a netmon monitor is running; a LATER first registration (an endpoint whose
// platform owns the interfaces) used to publish the getter from that Start stage, which is a
// data race with the monitor's polling goroutine.
//
// A test inside the normal package can never observe that: the package's own tests have
// already run other registrations, so the "first write" state is gone. The helper below is
// therefore executed as a fresh process (the test binary re-executing itself), where the
// registration under test really is the first one of that process.
//
// # What the helper proves
//
// In the fresh process it first creates a REAL netmon monitor and starts it (the state a
// running Box has), then races the first registration against netmon readers. With the
// install-at-init fix there is no dependency write left for a reader to race: the getter was
// published during package initialization, before this test (or any monitor) could exist.
// With the old install-on-first-registration code the write is unsynchronized with both the
// monitor's poll goroutine and the explicit readers, and -race reports it.

import (
	"net"
	"os"
	"os/exec"
	"sync"
	"testing"

	"github.com/sagernet/tailscale/net/netmon"
	"github.com/sagernet/tailscale/util/eventbus"

	"github.com/stretchr/testify/require"
)

// firstWriteHelperEnv marks the child process. Without it the helper test is a no-op, so the
// normal package run does not create a monitor.
const firstWriteHelperEnv = "SING_BOX_TAILSCALE_NETMON_FIRST_WRITE_HELPER"

// TestTheFirstInterfaceGetterWriteIsOrderedBeforeAnyReader re-executes this test binary and
// requires the fresh process to finish the race check without a data race.
func TestTheFirstInterfaceGetterWriteIsOrderedBeforeAnyReader(t *testing.T) {
	executable, err := os.Executable()
	require.NoError(t, err, "the race check needs this test binary to re-execute itself")

	command := exec.Command(executable,
		"-test.run=^TestTheFirstInterfaceGetterWriteHelperProcess$",
		"-test.count=1",
		"-test.timeout=2m",
	)
	command.Env = append(os.Environ(), firstWriteHelperEnv+"=1")
	output, err := command.CombinedOutput()
	require.NoError(t, err,
		"the first registration in a fresh process must not race netmon's readers; "+
			"exited with %v:\n%s", err, output)
	require.NotContains(t, string(output), "DATA RACE",
		"the dependency's getter was published while a reader could exist:\n%s", output)
}

// TestTheFirstInterfaceGetterWriteHelperProcess is the fresh-process body. It only runs in the
// child, where no binding has ever been registered and no netmon monitor existed at init.
func TestTheFirstInterfaceGetterWriteHelperProcess(t *testing.T) {
	if os.Getenv(firstWriteHelperEnv) != "1" {
		t.Skip("helper process only")
	}

	// A real monitor is what a running non-platform Box has: it was created before the
	// platform endpoint starts, and its poll goroutine reads netmon's interface list while
	// the endpoint registers. netmon.New also reads the list synchronously, so the monitor
	// has certainly read before the registration below.
	monitor, monitorErr := netmon.New(eventbus.New(), t.Logf, netmon.Hooks{})
	if monitorErr != nil {
		// Keep the explicit readers below as the race partner; the monitor is the closer
		// analogue of production, not the only reader.
		t.Logf("netmon monitor unavailable in this environment: %v", monitorErr)
	} else {
		monitor.Start()
		defer monitor.Close()
	}

	// Two goroutines start together. The reader is the monitor-shaped side: it only reads
	// through the dependency's public accessor, which is the unsynchronized path the defect
	// is about. The writer registers the first binding of this process.
	start := make(chan struct{})
	var waitGroup sync.WaitGroup
	waitGroup.Add(2)
	go func() {
		defer waitGroup.Done()
		<-start
		for index := 0; index < 1000; index++ {
			_, _ = netmon.GetInterfaceList()
		}
	}()
	var binding *interfaceBinding
	go func() {
		defer waitGroup.Done()
		<-start
		binding = registerPlatformInterfaceGetter(func() ([]netmon.Interface, error) {
			return []netmon.Interface{{
				Interface: &net.Interface{Name: "sing-box-netmon-first-write", Index: 4901},
			}}, nil
		})
	}()
	close(start)
	waitGroup.Wait()

	require.NotNil(t, binding)
	require.NoError(t, binding.unregister())

	// And the process still answers from the system list after the only binding leaves.
	list, err := netmon.GetInterfaceList()
	require.NoError(t, err)
	for _, iface := range list {
		if iface.Interface == nil {
			continue
		}
		require.NotEqual(t, "sing-box-netmon-first-write", iface.Interface.Name,
			"after the last binding unregisters netmon must enumerate the system")
	}
}
