//go:build android

package libbox

import (
	"strings"
	"testing"
)

func TestBuiltinFDroidMirrorsStaticTable(t *testing.T) {
	mirrors := GetFDroidMirrors()
	if len(mirrors) != 37 {
		t.Fatalf("builtin mirror count = %d, want 37 after the canonical removals", len(mirrors))
	}
	byURL := make(map[string]FDroidMirror, len(mirrors))
	for _, mirror := range mirrors {
		if mirror.URL == "" || mirror.Country == "" || mirror.Name == "" {
			t.Errorf("incomplete mirror entry: %+v", mirror)
		}
		if !strings.HasPrefix(mirror.URL, "https://") {
			t.Errorf("mirror %q is not an https URL", mirror.URL)
		}
		if _, duplicated := byURL[mirror.URL]; duplicated {
			t.Errorf("duplicate mirror URL %q", mirror.URL)
		}
		byURL[mirror.URL] = mirror
	}

	removed := []string{
		"https://mirror.iscas.ac.cn/fdroid/repo",
		"https://mirrors.cqupt.edu.cn/fdroid/repo",
		"https://mirrors.komogoto.com/fdroid/repo",
		"https://fdroid.rasp.sh/fdroid/repo",
	}
	for _, removedURL := range removed {
		if mirror, present := byURL[removedURL]; present {
			t.Errorf("removed mirror is still listed: %q (%s)", removedURL, mirror.Name)
		}
	}

	expected := []struct {
		name    string
		URL     string
		Country string
	}{
		{"Cyberbits EU", "https://mirror.cyberbits.eu/fdroid/repo", "France"},
		{"FreeDif", "https://mirror.freedif.org/fdroid/repo", "Singapore"},
		{"Kumi Systems", "https://mirror.kumi.systems/fdroid/repo", "Finland"},
		{"OSSPlanet EU", "https://mirror.eu.ossplanet.net/fdroid/repo", "Finland"},
		{"Cyberbits Asia", "https://mirror.cyberbits.asia/fdroid/repo", "Thailand"},
		{"Jevincanders", "https://mirrors.jevincanders.net/fdroid/repo", "US"},
		{"f-droid.org", "https://f-droid.org/repo", "Official"},
		{"Cloudflare CDN", "https://cloudflare.f-droid.org/repo", "Official"},
	}
	for _, testCase := range expected {
		t.Run(testCase.name, func(t *testing.T) {
			mirror, present := byURL[testCase.URL]
			if !present {
				t.Fatalf("expected mirror %q is missing", testCase.URL)
			}
			if mirror.Name != testCase.name || mirror.Country != testCase.Country {
				t.Fatalf("mirror %q = (%q, %q), want (%q, %q)",
					testCase.URL, mirror.Name, mirror.Country, testCase.name, testCase.Country)
			}
		})
	}

	officialCount := 0
	for _, mirror := range mirrors {
		if mirror.Country == "Official" {
			officialCount++
		}
	}
	if officialCount != 2 {
		t.Errorf("official mirror count = %d, want 2", officialCount)
	}
}
