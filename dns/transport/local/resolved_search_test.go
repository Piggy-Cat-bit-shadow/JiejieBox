//go:build linux

package local

import (
	"context"
	"net/netip"
	"slices"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"

	"github.com/godbus/dbus/v5"
)

func testBuildResolvedServerSet(t *testing.T, scopeSpecifications []resolvedScopeSpecification) *resolvedServerSet {
	t.Helper()
	serverScope := adapter.NewScope(context.Background(), log.NewNOPFactory().Logger())
	t.Cleanup(func() { _ = serverScope.Close() })
	serverSet, err := buildResolvedServerSet(scopeSpecifications, serverScope, func(*adapter.Scope, resolvedScopeSpecification) (*resolvedScope, error) {
		return &resolvedScope{}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return serverSet
}

func TestResolvedServerSetExposesSearchDomains(t *testing.T) {
	first := testResolvedSpecification()
	first.searchDomains = []string{"example.com.", "corp.example.com."}
	second := testResolvedSpecification()
	second.interfaceName = "eth1"
	second.domains = []string{"corp.example.com", "branch.example.com"}
	second.searchDomains = []string{"corp.example.com.", "branch.example.com."}
	second.servers = []resolvedServerSpecification{{address: netip.MustParseAddr("198.51.100.53"), port: 53}}

	resolver := &DBusResolvedResolver{}
	resolver.savedServerSet.Store(testBuildResolvedServerSet(t, []resolvedScopeSpecification{first, second}))

	wantAddresses := []netip.Addr{netip.MustParseAddr("192.0.2.53"), netip.MustParseAddr("198.51.100.53")}
	if addresses := resolver.ServerAddresses(); !slices.Equal(addresses, wantAddresses) {
		t.Fatalf("ServerAddresses() = %v, want %v", addresses, wantAddresses)
	}
	wantSearchDomains := []string{"example.com.", "corp.example.com.", "branch.example.com."}
	if searchDomains := resolver.SearchDomains(); !slices.Equal(searchDomains, wantSearchDomains) {
		t.Fatalf("SearchDomains() = %v, want %v", searchDomains, wantSearchDomains)
	}
	firstSignature := slices.Clone(resolver.Environment())
	wantSignature := []string{
		"eth0/192.0.2.53:53",
		"eth1/198.51.100.53:53",
		"example.com.",
		"corp.example.com.",
		"branch.example.com.",
	}
	if !slices.Equal(firstSignature, wantSignature) {
		t.Fatalf("Environment() = %v, want %v", firstSignature, wantSignature)
	}

	changedSecond := second
	changedSecond.searchDomains = []string{"corp.example.com.", "new.example.com."}
	if second.equal(changedSecond) {
		t.Fatal("a changed search domain list compared equal; updateStatus would skip the rebuild")
	}
	resolver.savedServerSet.Store(testBuildResolvedServerSet(t, []resolvedScopeSpecification{first, changedSecond}))
	wantSearchDomains = []string{"example.com.", "corp.example.com.", "new.example.com."}
	if searchDomains := resolver.SearchDomains(); !slices.Equal(searchDomains, wantSearchDomains) {
		t.Fatalf("SearchDomains() after search change = %v, want %v", searchDomains, wantSearchDomains)
	}
	if signature := resolver.Environment(); slices.Equal(signature, firstSignature) {
		t.Fatalf("Environment() signature did not change with the search domains: %v", signature)
	}
}

func TestResolvedSearchDomainsExcludeRoutingOnly(t *testing.T) {
	scope := resolvedScopeSpecification{}
	for _, domain := range []resolvedManagerDomain{
		{Domain: "example.com"},
		{Domain: "route.example", RoutingOnly: true},
		{Domain: ".", RoutingOnly: false},
		{Domain: ".", RoutingOnly: true},
	} {
		scope.addDomain(domain)
	}
	wantDomains := []string{"example.com.", "route.example.", ".", "."}
	if !slices.Equal(scope.domains, wantDomains) {
		t.Fatalf("scope domains = %v, want %v", scope.domains, wantDomains)
	}
	wantSearchDomains := []string{"example.com."}
	if !slices.Equal(scope.searchDomains, wantSearchDomains) {
		t.Fatalf("scope search domains = %v, want %v", scope.searchDomains, wantSearchDomains)
	}
}

func TestResolvedSearchDomainsDeduplicatedInSignature(t *testing.T) {
	first := testResolvedSpecification()
	first.domains = []string{"example.com", "example.com"}
	first.searchDomains = []string{"example.com.", "example.com."}
	serverSet := testBuildResolvedServerSet(t, []resolvedScopeSpecification{first})
	if !slices.Equal(serverSet.searchDomains, []string{"example.com."}) {
		t.Fatalf("saved search domains = %v, want [example.com.]", serverSet.searchDomains)
	}
	if !slices.Equal(serverSet.signature, []string{"eth0/192.0.2.53:53", "example.com."}) {
		t.Fatalf("signature = %v, want server and deduplicated search entries", serverSet.signature)
	}
}

func TestShouldUpdateResolvedServerSetOnSearchDomains(t *testing.T) {
	for _, propertyName := range []string{"Domains", "FallbackDNS"} {
		changed := &dbus.Signal{Body: []any{
			"org.freedesktop.resolve1.Manager",
			map[string]dbus.Variant{propertyName: dbus.MakeVariant([]string{})},
			[]string{},
		}}
		if !shouldUpdateResolvedServerSet(changed) {
			t.Fatalf("a changed %s property did not trigger an update", propertyName)
		}
		invalidated := &dbus.Signal{Body: []any{
			"org.freedesktop.resolve1.Manager",
			map[string]dbus.Variant{},
			[]string{propertyName},
		}}
		if !shouldUpdateResolvedServerSet(invalidated) {
			t.Fatalf("an invalidated %s property did not trigger an update", propertyName)
		}
	}
	unrelated := &dbus.Signal{Body: []any{
		"org.freedesktop.resolve1.Manager",
		map[string]dbus.Variant{"LLMNR": dbus.MakeVariant(false)},
		[]string{"LLMNR"},
	}}
	if shouldUpdateResolvedServerSet(unrelated) {
		t.Fatal("an unrelated property change triggered a resolved update")
	}
}
