package config

// The D-Bus policy decoder used by TestPackagedServiceKeepsLeastPrivilege.
//
// A substring search over the file cannot prove anything about a per-user policy: the root
// element and the service-account element carry the same three <allow .../> strings, so a search
// stays satisfied when the service account loses a grant or loses its element entirely - the root
// element supplies the text. Decoding turns "the string exists somewhere" into "this user's active
// element grants this".

import (
	"encoding/xml"
	"testing"
)

// busAllow is one <allow .../> attribute triple, comparable so the test can ask for exact grants.
type busAllow struct {
	Own             string `xml:"own,attr"`
	SendDestination string `xml:"send_destination,attr"`
	ReceiveSender   string `xml:"receive_sender,attr"`
}

type busPolicy struct {
	User   string     `xml:"user,attr"`
	Allows []busAllow `xml:"allow"`
}

type busConfig struct {
	XMLName  xml.Name    `xml:"busconfig"`
	Policies []busPolicy `xml:"policy"`
}

// decodeBusPolicies maps each active user policy to the set of grants it carries. A user that
// appears only inside a comment has no element, so it has no entry in the map.
func decodeBusPolicies(t *testing.T, raw []byte) map[string]map[busAllow]bool {
	t.Helper()
	var config busConfig
	if err := xml.Unmarshal(raw, &config); err != nil {
		t.Fatalf("sing-box-split-dns.xml is not valid XML: %v", err)
	}
	policies := make(map[string]map[busAllow]bool, len(config.Policies))
	for _, policy := range config.Policies {
		grants := make(map[busAllow]bool, len(policy.Allows))
		for _, allow := range policy.Allows {
			grants[allow] = true
		}
		policies[policy.User] = grants
	}
	return policies
}
