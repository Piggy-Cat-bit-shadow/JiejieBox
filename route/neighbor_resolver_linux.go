//go:build linux

package route

import (
	"errors"
	"net"
	"net/netip"
	"os"
	"sync"
	"time"

	"github.com/sagernet/fswatch"
	"github.com/sagernet/sing-box/adapter"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"

	"github.com/mdlayher/netlink"
	"golang.org/x/sys/unix"
)

var defaultLeaseFiles = []string{
	"/tmp/dhcp.leases",
	"/var/lib/dhcp/dhcpd.leases",
	"/var/lib/dhcpd/dhcpd.leases",
	"/var/lib/kea/kea-leases4.csv",
	"/var/lib/kea/kea-leases6.csv",
}

// defaultNeighborTableOverrunReloadInterval is the debounce on the full neighbor-table read that
// repairs a netlink receive overrun.
//
// # Why a full read is needed at all
//
// The subscription socket receives every RTM_NEWNEIGH/RTM_DELNEIGH in the neighbor group. When the
// kernel cannot enqueue one for this socket - its receive buffer is full, which is the ordinary
// consequence of the process being descheduled while the neighborhood churns - the socket reports
// ENOBUFS and the dropped messages are GONE. There is no per-message recovery: the increments and
// the deletes that were dropped are indistinguishable from changes that never happened, and the
// cached table stays wrong until a full dump replaces it. Upstream fixed the same defect in
// 6db3f11263 by re-reading on the error branch.
//
// # Why the debounce
//
// A burst of churn can produce ENOBUFS on every read for as long as it lasts. Each recovery is a
// netlink dump of the whole neighbor table, and an undebounced implementation turns an overrun storm
// into a dump storm against the same kernel that is already dropping messages. One dump per interval
// is enough: the subscription keeps delivering the updates that DO arrive, so the table is never
// more than one interval behind a dropped one.
const defaultNeighborTableOverrunReloadInterval = 2 * time.Second

// neighborUpdateConnection is the subscription socket the resolver reads.
//
// *netlink.Conn is the production implementation. The interface exists so the overrun recovery can be
// driven by a scripted connection: the failure mode is a kernel drop, which a test cannot provoke
// deterministically against the real socket.
type neighborUpdateConnection interface {
	SetReadDeadline(time.Time) error
	Receive() ([]netlink.Message, error)
	Close() error
}

type neighborResolver struct {
	logger          logger.ContextLogger
	leaseFiles      []string
	access          sync.RWMutex
	neighborIPToMAC map[netip.Addr]net.HardwareAddr
	leaseIPToMAC    map[netip.Addr]net.HardwareAddr
	ipToHostname    map[netip.Addr]string
	macToHostname   map[string]string
	watcher         *fswatch.Watcher
	done            chan struct{}
	// listNeighborTable, when set, replaces the full neighbor-table read. Nil in production, where
	// the read is ReadNeighborEntries. A test sets it to prove that an overrun causes the read
	// rather than only a log line.
	listNeighborTable func() (map[netip.Addr]net.HardwareAddr, error)
	// dialNeighborUpdates, when set, replaces the NETLINK_ROUTE subscription dial. Nil in production.
	dialNeighborUpdates func() (neighborUpdateConnection, error)
	// overrunReloadInterval is the debounce for the overrun recovery. Zero means the production
	// default; a test sets it to prove both halves of the debounce.
	overrunReloadInterval time.Duration
}

func newNeighborResolver(resolverLogger logger.ContextLogger, leaseFiles []string) (adapter.NeighborResolver, error) {
	if len(leaseFiles) == 0 {
		for _, path := range defaultLeaseFiles {
			info, err := os.Stat(path)
			if err == nil && info.Size() > 0 {
				leaseFiles = append(leaseFiles, path)
			}
		}
	}
	return &neighborResolver{
		logger:          resolverLogger,
		leaseFiles:      leaseFiles,
		neighborIPToMAC: make(map[netip.Addr]net.HardwareAddr),
		leaseIPToMAC:    make(map[netip.Addr]net.HardwareAddr),
		ipToHostname:    make(map[netip.Addr]string),
		macToHostname:   make(map[string]string),
		done:            make(chan struct{}),
	}, nil
}

func (r *neighborResolver) Start() error {
	_, err := r.reloadNeighborTable()
	if err != nil {
		r.logger.Warn(E.Cause(err, "load neighbor table"))
	}
	r.doReloadLeaseFiles()
	go r.subscribeNeighborUpdates()
	if len(r.leaseFiles) > 0 {
		watcher, err := fswatch.NewWatcher(fswatch.Options{
			Path:   r.leaseFiles,
			Logger: r.logger,
			Callback: func(_ string) {
				r.doReloadLeaseFiles()
			},
		})
		if err != nil {
			r.logger.Warn(E.Cause(err, "create lease file watcher"))
		} else {
			r.watcher = watcher
			err = watcher.Start()
			if err != nil {
				r.logger.Warn(E.Cause(err, "start lease file watcher"))
			}
		}
	}
	return nil
}

func (r *neighborResolver) Close() error {
	close(r.done)
	if r.watcher != nil {
		return r.watcher.Close()
	}
	return nil
}

func (r *neighborResolver) LookupMAC(address netip.Addr) (net.HardwareAddr, bool) {
	r.access.RLock()
	defer r.access.RUnlock()
	mac, found := r.neighborIPToMAC[address]
	if found {
		return mac, true
	}
	mac, found = r.leaseIPToMAC[address]
	if found {
		return mac, true
	}
	mac, found = extractMACFromEUI64(address)
	if found {
		return mac, true
	}
	return nil, false
}

func (r *neighborResolver) LookupAddresses(hostname string) []netip.Addr {
	r.access.RLock()
	defer r.access.RUnlock()
	return lookupAddressesByHostname(hostname, r.ipToHostname, r.macToHostname, r.neighborIPToMAC, r.leaseIPToMAC)
}

func (r *neighborResolver) LookupHostname(address netip.Addr) (string, bool) {
	r.access.RLock()
	defer r.access.RUnlock()
	hostname, found := r.ipToHostname[address]
	if found {
		return hostname, true
	}
	mac, macFound := r.neighborIPToMAC[address]
	if !macFound {
		mac, macFound = r.leaseIPToMAC[address]
	}
	if !macFound {
		mac, macFound = extractMACFromEUI64(address)
	}
	if macFound {
		hostname, found = r.macToHostname[mac.String()]
		if found {
			return hostname, true
		}
	}
	return "", false
}

// readNeighborTable is the full neighbor-table read, as one value.
//
// It replaces the cached map rather than merging into it: an overrun recovery must REMOVE the entries
// that were deleted while messages were being dropped, and a merge would keep them forever. The same
// replacement is what Start does, where the map is empty anyway.
func (r *neighborResolver) readNeighborTable() (map[netip.Addr]net.HardwareAddr, error) {
	if r.listNeighborTable != nil {
		return r.listNeighborTable()
	}
	entries, err := ReadNeighborEntries()
	if err != nil {
		return nil, err
	}
	table := make(map[netip.Addr]net.HardwareAddr, len(entries))
	for _, entry := range entries {
		table[entry.Address] = entry.MACAddress
	}
	return table, nil
}

// reloadNeighborTable reads the whole table and publishes it as the cached view. It returns the
// number of entries for the recovery log.
func (r *neighborResolver) reloadNeighborTable() (int, error) {
	table, err := r.readNeighborTable()
	if err != nil {
		return 0, err
	}
	r.access.Lock()
	r.neighborIPToMAC = table
	r.access.Unlock()
	return len(table), nil
}

// neighborOverrunReloadInterval is the debounce in force, defaulted for a resolver built by hand.
func (r *neighborResolver) neighborOverrunReloadInterval() time.Duration {
	if r.overrunReloadInterval > 0 {
		return r.overrunReloadInterval
	}
	return defaultNeighborTableOverrunReloadInterval
}

// isNeighborOverrun reports whether err is the kernel telling this socket that queued neighbor
// updates were lost.
//
// ENOBUFS is the documented answer when the socket's receive buffer cannot hold a message. ENOMEM is
// the same loss from the kernel's allocation side - the message is not queued - and is treated the
// same way; the repair is identical and the debounce bounds the cost of both. Every other error keeps
// the previous behaviour: log it and keep reading, because a read error that is not a drop does not
// make the cached table stale by itself, and re-reading on it would hide the real fault behind a
// successful dump.
func isNeighborOverrun(err error) bool {
	return errors.Is(err, unix.ENOBUFS) || errors.Is(err, unix.ENOMEM)
}

// openNeighborUpdateConnection opens the subscription the receive loop reads.
func (r *neighborResolver) openNeighborUpdateConnection() (neighborUpdateConnection, error) {
	if r.dialNeighborUpdates != nil {
		return r.dialNeighborUpdates()
	}
	connection, err := netlink.Dial(unix.NETLINK_ROUTE, &netlink.Config{
		Groups: 1 << (unix.RTNLGRP_NEIGH - 1),
	})
	if err != nil {
		return nil, err
	}
	return connection, nil
}

func (r *neighborResolver) subscribeNeighborUpdates() {
	connection, err := r.openNeighborUpdateConnection()
	if err != nil {
		r.logger.Warn(E.Cause(err, "subscribe neighbor updates"))
		return
	}
	defer connection.Close()
	r.receiveNeighborUpdates(connection)
}

// receiveNeighborUpdates applies the subscription's messages to the cached table.
//
// An overrun is repaired with a full read, debounced by
// defaultNeighborTableOverrunReloadInterval; everything else is logged and the loop keeps reading, as
// before.
func (r *neighborResolver) receiveNeighborUpdates(connection neighborUpdateConnection) {
	var lastOverrunReload time.Time
	for {
		select {
		case <-r.done:
			return
		default:
		}
		err := connection.SetReadDeadline(time.Now().Add(3 * time.Second))
		if err != nil {
			r.logger.Warn(E.Cause(err, "set netlink read deadline"))
			return
		}
		messages, err := connection.Receive()
		if err != nil {
			if nerr, ok := err.(net.Error); ok && nerr.Timeout() {
				continue
			}
			select {
			case <-r.done:
				return
			default:
			}
			if isNeighborOverrun(err) {
				// The kernel dropped updates for this socket: the cached table is missing
				// whatever was in them, and nothing else will ever deliver those changes.
				if !lastOverrunReload.IsZero() && time.Since(lastOverrunReload) < r.neighborOverrunReloadInterval() {
					r.logger.Debug("neighbor updates overran again within ",
						r.neighborOverrunReloadInterval(), ", keeping the last reload")
					continue
				}
				lastOverrunReload = time.Now()
				reloaded, reloadErr := r.reloadNeighborTable()
				if reloadErr != nil {
					r.logger.Warn(E.Cause(reloadErr, "reload neighbor table after netlink overrun"))
					continue
				}
				r.logger.Warn("neighbor updates overran; reloaded ", reloaded, " neighbor table entries")
				continue
			}
			r.logger.Warn(E.Cause(err, "receive neighbor update"))
			continue
		}
		for _, message := range messages {
			address, mac, isDelete, ok := ParseNeighborMessage(message)
			if !ok {
				continue
			}
			r.access.Lock()
			if isDelete {
				delete(r.neighborIPToMAC, address)
			} else {
				r.neighborIPToMAC[address] = mac
			}
			r.access.Unlock()
		}
	}
}

func (r *neighborResolver) doReloadLeaseFiles() {
	leaseIPToMAC, ipToHostname, macToHostname := ReloadLeaseFiles(r.leaseFiles)
	r.access.Lock()
	r.leaseIPToMAC = leaseIPToMAC
	r.ipToHostname = ipToHostname
	r.macToHostname = macToHostname
	r.access.Unlock()
}
