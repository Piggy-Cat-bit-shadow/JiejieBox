package libbox

import (
	"cmp"
	"slices"
	"strings"
)

const (
	ConnectionSortByDate = iota
	ConnectionSortByTraffic
	ConnectionSortByTrafficTotal
)

func (c *Connections) Get(id string) Connection {
	c.access.Lock()
	defer c.access.Unlock()
	if conn := c.connectionMap[id]; conn != nil {
		return *conn
	}
	return Connection{}
}

type ConnectionPage struct {
	Items     []Connection
	Total     int32
	HasActive bool
}

func (c *Connections) Query(state, order int32, search string, limit int32) ConnectionPage {
	c.access.Lock()
	defer c.access.Unlock()
	compare := compareDate
	switch order {
	case ConnectionSortByTraffic:
		compare = compareTraffic
	case ConnectionSortByTrafficTotal:
		compare = compareTrafficTotal
	}
	terms := strings.Fields(strings.ToLower(search))
	var page ConnectionPage
	var matched []*Connection
	for _, conn := range c.connectionMap {
		if conn.OutboundType == "dns" {
			continue
		}
		active := conn.ClosedAt == 0
		if active {
			page.HasActive = true
		}
		if state == ConnectionStateActive && !active || state == ConnectionStateClosed && active {
			continue
		}
		if conn.matches(terms) {
			matched = append(matched, conn)
		}
	}
	slices.SortFunc(matched, compare)
	page.Total = int32(len(matched))
	if limit > 0 && page.Total > limit {
		matched = matched[:limit]
	}
	page.Items = make([]Connection, len(matched))
	for i, conn := range matched {
		page.Items[i] = *conn
	}
	return page
}

func compareDate(a, b *Connection) int {
	if a.CreatedAt != b.CreatedAt {
		return cmp.Compare(b.CreatedAt, a.CreatedAt)
	}
	return strings.Compare(b.ID, a.ID)
}

func compareTraffic(a, b *Connection) int {
	x, y := a.Uplink+a.Downlink, b.Uplink+b.Downlink
	if x != y {
		return cmp.Compare(y, x)
	}
	return strings.Compare(b.ID, a.ID)
}

func compareTrafficTotal(a, b *Connection) int {
	x, y := a.UplinkTotal+a.DownlinkTotal, b.UplinkTotal+b.DownlinkTotal
	if x != y {
		return cmp.Compare(y, x)
	}
	return strings.Compare(b.ID, a.ID)
}

func (c *Connection) matches(terms []string) bool {
	for _, term := range terms {
		if !c.matchesTerm(term) {
			return false
		}
	}
	return true
}

func (c *Connection) matchesTerm(term string) bool {
	if field, value, ok := strings.Cut(term, ":"); ok {
		switch field {
		case "network":
			return strings.EqualFold(c.Network, value)
		case "protocol":
			return strings.EqualFold(c.Protocol, value)
		case "inbound":
			return containsFold(c.Inbound, value)
		case "inbound.type":
			return strings.EqualFold(c.InboundType, value)
		case "source":
			return containsFold(c.Source, value)
		case "destination":
			return containsFold(c.Destination, value)
		case "domain":
			return containsFold(c.Domain, value)
		case "user":
			return containsFold(c.User, value)
		case "rule":
			return containsFold(c.Rule, value)
		case "outbound":
			return containsFold(c.Outbound, value)
		case "outbound.type":
			return strings.EqualFold(c.OutboundType, value)
		case "chain":
			return anyContainsFold(c.Chain, value)
		case "process":
			return containsFold(c.ProcessInfo.ProcessPath, value)
		case "package":
			return anyContainsFold(c.ProcessInfo.PackageNames, value)
		}
	}
	return containsFold(c.Destination, term) || containsFold(c.DisplayDestination, term) ||
		containsFold(c.Domain, term) || containsFold(c.Source, term) ||
		containsFold(c.Outbound, term) || containsFold(c.Rule, term) ||
		containsFold(c.ProcessInfo.ProcessPath, term) || anyContainsFold(c.ProcessInfo.PackageNames, term)
}

func containsFold(text, lower string) bool {
	return strings.Contains(strings.ToLower(text), lower)
}

func anyContainsFold(texts []string, lower string) bool {
	for _, text := range texts {
		if containsFold(text, lower) {
			return true
		}
	}
	return false
}
