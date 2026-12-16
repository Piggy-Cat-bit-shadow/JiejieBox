package fakeip

import (
	"bytes"
	"net/netip"
	"sync"

	"github.com/sagernet/sing-box/adapter"
)

var _ adapter.FakeIPStorage = (*MemoryStorage)(nil)

type MemoryStorage struct {
	addressAccess sync.RWMutex
	domainAccess  sync.RWMutex
	addressCache  map[netip.Addr]string
	domainCache4  map[string]netip.Addr
	domainCache6  map[string]netip.Addr

	// retiredAccess guards retired. It is kept even though this storage is discarded with the process,
	// because a Store built over it is not: an in-process reload moves the range and builds a new Store
	// over the SAME storage object, and that is the move whose evidence has to survive.
	retiredAccess sync.RWMutex
	retired       []adapter.FakeIPIssuanceInterval
}

func NewMemoryStorage() *MemoryStorage {
	return &MemoryStorage{
		addressCache: make(map[netip.Addr]string),
		domainCache4: make(map[string]netip.Addr),
		domainCache6: make(map[string]netip.Addr),
	}
}

func (s *MemoryStorage) FakeIPMetadata() *adapter.FakeIPMetadata {
	return nil
}

func (s *MemoryStorage) FakeIPSaveMetadata(metadata *adapter.FakeIPMetadata) error {
	return nil
}

func (s *MemoryStorage) FakeIPReserve(metadata *adapter.FakeIPMetadata, current netip.Addr, reservedEnd netip.Addr) error {
	s.addressAccess.Lock()
	s.domainAccess.Lock()
	defer s.addressAccess.Unlock()
	defer s.domainAccess.Unlock()
	if len(s.addressCache) == 0 {
		return nil
	}
	from := current.AsSlice()
	to := reservedEnd.AsSlice()
	wrapped := bytes.Compare(to, from) <= 0
	for address, domain := range s.addressCache {
		if address.Is4() != current.Is4() || address == current {
			continue
		}
		addrBytes := address.AsSlice()
		var inRange bool
		if wrapped {
			inRange = bytes.Compare(addrBytes, from) > 0 || bytes.Compare(addrBytes, to) <= 0
		} else {
			inRange = bytes.Compare(addrBytes, from) > 0 && bytes.Compare(addrBytes, to) <= 0
		}
		if !inRange {
			continue
		}
		delete(s.addressCache, address)
		if address.Is4() {
			if s.domainCache4[domain] == address {
				delete(s.domainCache4, domain)
			}
		} else {
			if s.domainCache6[domain] == address {
				delete(s.domainCache6, domain)
			}
		}
	}
	return nil
}

func (s *MemoryStorage) FakeIPStore(address netip.Addr, domain string) error {
	s.addressAccess.Lock()
	s.domainAccess.Lock()
	if oldDomain, loaded := s.addressCache[address]; loaded && oldDomain != domain {
		if address.Is4() {
			if s.domainCache4[oldDomain] == address {
				delete(s.domainCache4, oldDomain)
			}
		} else {
			if s.domainCache6[oldDomain] == address {
				delete(s.domainCache6, oldDomain)
			}
		}
	}
	if address.Is4() {
		if oldAddress, loaded := s.domainCache4[domain]; loaded && oldAddress != address {
			delete(s.addressCache, oldAddress)
		}
		s.domainCache4[domain] = address
	} else {
		if oldAddress, loaded := s.domainCache6[domain]; loaded && oldAddress != address {
			delete(s.addressCache, oldAddress)
		}
		s.domainCache6[domain] = address
	}
	s.addressCache[address] = domain
	s.domainAccess.Unlock()
	s.addressAccess.Unlock()
	return nil
}

func (s *MemoryStorage) FakeIPLoad(address netip.Addr) (string, bool) {
	s.addressAccess.RLock()
	defer s.addressAccess.RUnlock()
	domain, loaded := s.addressCache[address]
	return domain, loaded
}

func (s *MemoryStorage) FakeIPLoadDomain(domain string, isIPv6 bool) (netip.Addr, bool) {
	s.domainAccess.RLock()
	defer s.domainAccess.RUnlock()
	if !isIPv6 {
		address, loaded := s.domainCache4[domain]
		return address, loaded
	} else {
		address, loaded := s.domainCache6[domain]
		return address, loaded
	}
}

func (s *MemoryStorage) FakeIPReset() error {
	s.addressAccess.Lock()
	s.domainAccess.Lock()
	s.addressCache = make(map[netip.Addr]string)
	s.domainCache4 = make(map[string]netip.Addr)
	s.domainCache6 = make(map[string]netip.Addr)
	s.domainAccess.Unlock()
	s.addressAccess.Unlock()
	return nil
}

// FakeIPRetireInterval records an interval for as long as this storage lives.
//
// On this path there is no disk, so the record cannot outlive the process - which is the documented
// boundary of the in-memory configuration, not a gap. It is still recorded, because an in-process
// range move builds a NEW Store over the SAME storage object, and without this the ledger's
// `recordRetired` would be the only holder of evidence that a Store could already be asked for.
func (s *MemoryStorage) FakeIPRetireInterval(interval adapter.FakeIPIssuanceInterval) error {
	if !interval.From.IsValid() || !interval.To.IsValid() || interval.From.Compare(interval.To) > 0 {
		return nil
	}
	s.retiredAccess.Lock()
	defer s.retiredAccess.Unlock()
	for _, retired := range s.retired {
		if retired == interval {
			return nil
		}
	}
	s.retired = append(s.retired, interval)
	if len(s.retired) > adapter.FakeIPMaxRetiredRanges {
		s.retired = s.retired[len(s.retired)-adapter.FakeIPMaxRetiredRanges:]
	}
	return nil
}

func (s *MemoryStorage) FakeIPRetired() []adapter.FakeIPIssuanceInterval {
	s.retiredAccess.RLock()
	defer s.retiredAccess.RUnlock()
	return adapter.FakeIPNormalizeRetiredIntervals(append([]adapter.FakeIPIssuanceInterval(nil), s.retired...))
}
