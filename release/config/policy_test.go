package config

import (
	"os"
	"strings"
	"testing"
)

// This fork deliberately keeps the packaged service unprivileged. Root is not required for TUN,
// routing or split DNS: CAP_NET_ADMIN/CAP_NET_RAW cover the device and routes, the sysusers
// account owns state, and the polkit rule grants only the resolved methods. Upstream's root
// switch would widen every deployment to fix a permission problem the unit already scopes.
func TestPackagedServiceKeepsLeastPrivilege(t *testing.T) {
	service, err := os.ReadFile("sing-box.service")
	if err != nil {
		t.Fatal(err)
	}
	text := string(service)
	for _, required := range []string{
		"User=sing-box",
		"CapabilityBoundingSet=CAP_NET_ADMIN CAP_NET_RAW CAP_NET_BIND_SERVICE CAP_SYS_PTRACE CAP_DAC_READ_SEARCH",
		"AmbientCapabilities=CAP_NET_ADMIN CAP_NET_RAW CAP_NET_BIND_SERVICE CAP_SYS_PTRACE CAP_DAC_READ_SEARCH",
	} {
		if !strings.Contains(text, required) {
			t.Fatalf("sing-box.service lost %q; the root switch must not remove the service sandbox", required)
		}
	}

	template, err := os.ReadFile("sing-box@.service")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(template), "User=sing-box") {
		t.Fatal("sing-box@.service lost User=sing-box")
	}

	sysusers, err := os.ReadFile("sing-box.sysusers")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(sysusers), "u sing-box") {
		t.Fatal("the sysusers entry no longer creates the service account")
	}

	// The system-bus policy is the other half of running as the service account: polkit covers
	// the resolved METHODS, while this file lets a process owned by sing-box take the
	// org.freedesktop.resolve1 name and talk to it at all. The 90-commit upstream merge took
	// upstream's copy of this file, which grants only root, and the package would then install a
	// bus policy that denies the account the unit runs as.
	//
	// The assertion DECODES the policy instead of searching the file. A substring search cannot
	// tell the service account's stanza apart from the root stanza: both contain the same three
	// `<allow .../>` strings, so removing one grant from the `sing-box` policy - or commenting the
	// whole stanza out - left the search satisfied. What has to hold is per element and per user.
	bus, err := os.ReadFile("sing-box-split-dns.xml")
	if err != nil {
		t.Fatal(err)
	}
	policies := decodeBusPolicies(t, bus)
	serviceGrants := policies["sing-box"]
	if serviceGrants == nil {
		t.Fatal("sing-box-split-dns.xml lost the active policy element for the service account")
	}
	for _, grant := range []busAllow{
		{Own: "org.freedesktop.resolve1"},
		{SendDestination: "org.freedesktop.resolve1"},
		{ReceiveSender: "org.freedesktop.resolve1"},
	} {
		if !serviceGrants[grant] {
			t.Fatalf("the sing-box bus policy lost %+v; the unprivileged unit cannot use split DNS without it", grant)
		}
	}
	if policies["root"] == nil {
		t.Fatal("sing-box-split-dns.xml lost the active policy element for root")
	}

	rules, err := os.ReadFile("sing-box.rules")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(rules), "org.freedesktop.resolve1.set-dns-servers") {
		t.Fatal("the polkit rule no longer scopes resolved control to sing-box")
	}
}

// TestPackagingInstallsTheFilesThePolicyDependsOn pins the other half of the least-privilege
// decision: keeping the unit unprivileged is only correct if the package actually installs the
// sysusers entry and the polkit rule. Both manifests lost these two mappings in a half-merge
// (2026-11-11, 303fbb47d took upstream's deletion of the installation lines while keeping our
// unprivileged unit), and no test noticed, because the files still exist in the source tree.
//
// Consequence of the loss, measured on the pre-image: postinst runs
// `systemd-sysusers sing-box.conf` under `set -e` with no such file installed, so the service
// account is never created and the resolved delegation the polkit rule grants never exists.
// A source-tree-only check cannot see this, which is why the assertion reads the manifests.
func TestPackagingInstallsTheFilesThePolicyDependsOn(t *testing.T) {
	for _, manifest := range []string{"../../.fpm_systemd", "../../.fpm_pacman"} {
		content, err := os.ReadFile(manifest)
		if err != nil {
			t.Fatal(err)
		}
		text := string(content)
		for _, required := range []string{
			"release/config/sing-box.sysusers=/usr/lib/sysusers.d/sing-box.conf",
			"release/config/sing-box.rules=usr/share/polkit-1/rules.d/sing-box.rules",
		} {
			if !strings.Contains(text, required) {
				t.Fatalf("%s does not install %q; the unprivileged unit needs both the account and the polkit rule to exist on the installed system", manifest, required)
			}
		}
	}
}
