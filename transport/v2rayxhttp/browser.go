package v2rayxhttp

// The default request headers and the User-Agent special values.
//
// # Why this file exists
//
// Xray's splithttp client does not send a bare request. `GetRequestHeader`
// (transport/internet/splithttp/config.go:56) calls
// `utils.TryDefaultHeadersWith(header, "fetch")` (common/utils/browser.go:266),
// which masquerades as a coherent Chrome fetch request by default and, when the
// operator's `headers` contain a User-Agent equal to one of chrome/firefox/
// safari/edge/curl/golang, replaces it with that browser's whole header set.
// The reference's version strings are generated from a CPU-seeded RNG with a
// GREASE-d brand list, so the emitted headers are plausible rather than a
// hardcoded snapshot.
//
// This file is a faithful port of that behaviour, restricted to what the
// transport uses: the five UA profiles, the GREASE brand list, and the `fetch`
// variant. It is applied ONCE when the client is built (NewClient): the values
// are process-wide constants in the reference too (they are package-level vars
// initialised from the RNG), so per-request generation would only add work.
//
// The profile strings are computed in a package initialiser, i.e. once and on
// one goroutine, so the shared RNG is never reached concurrently and the client
// needs no lock for what is effectively read-only data.

import (
	"hash/fnv"
	"math"
	"math/rand"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/klauspost/cpuid/v2"
)

// browserRand is the reference's CPU-seeded RNG (browser.go GetRandomizer). The
// seed spreads version strings across machines so an observer cannot fingerprint
// the client by one fixed UA across all installations.
func browserRand() *rand.Rand {
	hash := fnv.New64()
	hash.Write([]byte(strconv.Itoa(cpuid.CPU.Family) + strconv.Itoa(cpuid.CPU.Model) +
		strconv.Itoa(cpuid.CPU.PhysicalCores) + strconv.Itoa(cpuid.CPU.LogicalCores) +
		strconv.Itoa(cpuid.CPU.CacheLine) + strconv.Itoa(cpuid.CPU.ThreadsPerCore)))
	return rand.New(rand.NewSource(int64(hash.Sum64())))
}

// chromeVersion is the reference's ChromeVersion: a version that tracks the
// current release channel with the same normal-distribution deviation.
func chromeVersion(rng *rand.Rand) int {
	const startVersion = 144 // Chrome 144, released 2026-01-13
	timeStart := time.Date(2026, 1, 13, 0, 0, 0, 0, time.UTC).Unix() / 86400
	timeCurrent := time.Now().Unix() / 86400
	timeDiff := int(timeCurrent-timeStart-35) - int(math.Floor(math.Pow(rng.Float64(), 2)*105))
	return startVersion + timeDiff/35
}

// firefoxVersion is the reference's FirefoxVersion against the Firefox 128 ESR
// anchor.
func firefoxVersion(rng *rand.Rand) int {
	timeCurrent := time.Now().Unix() / 86400
	timeStart := time.Date(2024, 7, 29, 0, 0, 0, 0, time.UTC).Unix() / 86400
	timeDiff := timeCurrent - timeStart - 25 - int64(math.Floor(math.Pow(rng.Float64(), 2)*50))
	return int(timeDiff/30) + 128
}

// safariMinorMap is the reference's release-cadence table, indexed by 15-day
// periods since the September split point.
var safariMinorMap = [25]int{
	0, 0, 0, 1, 1,
	1, 2, 2, 2, 2, 3, 3, 3, 4, 4,
	4, 5, 5, 5, 5, 5, 6, 6, 6, 6,
}

// safariVersion is the reference's SafariVersion.
func safariVersion(rng *rand.Rand) string {
	anchoredTime := time.Now()
	releaseYear := anchoredTime.Year()
	splitPoint := time.Date(releaseYear, 9, 23, 0, 0, 0, 0, time.UTC)
	delayedDays := int(math.Floor(math.Pow(rng.Float64(), 3) * 75))
	splitPoint = splitPoint.AddDate(0, 0, delayedDays)
	if anchoredTime.Compare(splitPoint) < 0 {
		releaseYear--
		splitPoint = time.Date(releaseYear, 9, 23, 0, 0, 0, 0, time.UTC)
		splitPoint = splitPoint.AddDate(0, 0, delayedDays)
	}
	minorVersion := safariMinorMap[(anchoredTime.Unix()-splitPoint.Unix())/1296000]
	return strconv.Itoa(releaseYear-1999) + "." + strconv.Itoa(minorVersion)
}

// curlVersion is the reference's CurlVersion.
func curlVersion(rng *rand.Rand) string {
	timeCurrent := time.Now().Unix() / 86400
	timeStart := time.Date(2023, 3, 20, 0, 0, 0, 0, time.UTC).Unix() / 86400
	timeDiff := int(timeCurrent-timeStart-60) - int(math.Floor(math.Pow(rng.Float64(), 2)*165))
	return "8." + strconv.Itoa(timeDiff/57) + ".0"
}

// GREASE ingredients, byte-for-byte the reference's (browser.go:74-104).
var (
	clientHintGreaseNA  = []string{" ", "(", ":", "-", ".", "/", ")", ";", "=", "?", "_"}
	clientHintVersionNA = []string{"8", "99", "24"}
	clientHintShuffle3  = [][3]int{{0, 1, 2}, {0, 2, 1}, {1, 0, 2}, {1, 2, 0}, {2, 0, 1}, {2, 1, 0}}
	clientHintShuffle4  = [][4]int{
		{0, 1, 2, 3},
		{0, 1, 3, 2},
		{0, 2, 1, 3},
		{0, 2, 3, 1},
		{0, 3, 1, 2},
		{0, 3, 2, 1},
		{1, 0, 2, 3},
		{1, 0, 3, 2},
		{1, 2, 0, 3},
		{1, 2, 3, 0},
		{1, 3, 0, 2},
		{1, 3, 2, 0},
		{2, 0, 1, 3},
		{2, 0, 3, 1},
		{2, 1, 0, 3},
		{2, 1, 3, 0},
		{2, 3, 0, 1},
		{2, 3, 1, 0},
		{3, 0, 1, 2},
		{3, 0, 2, 1},
		{3, 1, 0, 2},
		{3, 1, 2, 0},
		{3, 2, 0, 1},
		{3, 2, 1, 0},
	}
)

func greasedChInvalidBrand(seed int) string {
	return `"Not` + clientHintGreaseNA[seed%len(clientHintGreaseNA)] + `A` +
		clientHintGreaseNA[(seed+1)%len(clientHintGreaseNA)] + `Brand";v="` +
		clientHintVersionNA[seed%len(clientHintVersionNA)] + `"`
}

func greasedChOrder(brandLength, seed int) []int {
	switch brandLength {
	case 1:
		return []int{0}
	case 2:
		return []int{seed % brandLength, (seed + 1) % brandLength}
	case 3:
		return clientHintShuffle3[seed%len(clientHintShuffle3)][:]
	default:
		return clientHintShuffle4[seed%len(clientHintShuffle4)][:]
	}
}

func ungreasedChUA(majorVersion int, forkName string) []string {
	brands := make([]string, 0, 4)
	brands = append(brands, greasedChInvalidBrand(majorVersion),
		`"Chromium";v="`+strconv.Itoa(majorVersion)+`"`)
	switch forkName {
	case "chrome":
		brands = append(brands, `"Google Chrome";v="`+strconv.Itoa(majorVersion)+`"`)
	case "edge":
		brands = append(brands, `"Microsoft Edge";v="`+strconv.Itoa(majorVersion)+`"`)
	}
	return brands
}

func greasedChUA(majorVersion int, forkName string) string {
	ungreased := ungreasedChUA(majorVersion, forkName)
	shuffleMap := greasedChOrder(len(ungreased), majorVersion)
	shuffled := make([]string, len(ungreased))
	for index, target := range shuffleMap {
		shuffled[target] = ungreased[index]
	}
	return strings.Join(shuffled, ", ")
}

// browserProfiles is the reference's package-level UA set (browser.go:148-160),
// built once.
type browserProfiles struct {
	chromeUA string
	chromeCH string
	edgeUA   string
	edgeCH   string
	firefox  string
	safari   string
	curl     string
}

var profiles = newBrowserProfiles()

func newBrowserProfiles() browserProfiles {
	rng := browserRand()
	chromeVersionValue := chromeVersion(rng)
	firefoxVersionValue := firefoxVersion(rng)
	chromeUA := "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/" +
		strconv.Itoa(chromeVersionValue) + ".0.0.0 Safari/537.36"
	return browserProfiles{
		chromeUA: chromeUA,
		chromeCH: greasedChUA(chromeVersionValue, "chrome"),
		edgeUA:   chromeUA + "Edg/" + strconv.Itoa(chromeVersionValue) + ".0.0.0",
		edgeCH:   greasedChUA(chromeVersionValue, "edge"),
		firefox: "Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:" + strconv.Itoa(firefoxVersionValue) +
			".0) Gecko/20100101 Firefox/" + strconv.Itoa(firefoxVersionValue) + ".0",
		safari: "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/" +
			safariVersion(rng) + " Safari/605.1.15",
		curl: "curl/" + curlVersion(rng),
	}
}

// applyMasqueradeHeaders writes one browser's header set, then the `fetch`
// variant's headers. It mirrors browser.go applyMasqueradedHeaders; the returns
// before the variant block are the reference's own for curl and golang.
func applyMasqueradeHeaders(header http.Header, browser string) {
	switch browser {
	case "chrome":
		header["Sec-CH-UA"] = []string{profiles.chromeCH}
		header["Sec-CH-UA-Mobile"] = []string{"?0"}
		header["Sec-CH-UA-Platform"] = []string{`"Windows"`}
		header["DNT"] = []string{"1"}
		header.Set("User-Agent", profiles.chromeUA)
		header.Set("Accept-Language", "en-US,en;q=0.9")
	case "edge":
		header["Sec-CH-UA"] = []string{profiles.edgeCH}
		header["Sec-CH-UA-Mobile"] = []string{"?0"}
		header["Sec-CH-UA-Platform"] = []string{`"Windows"`}
		header["DNT"] = []string{"1"}
		header.Set("User-Agent", profiles.edgeUA)
		header.Set("Accept-Language", "en-US,en;q=0.9")
	case "firefox":
		header.Set("User-Agent", profiles.firefox)
		header["DNT"] = []string{"1"}
		header.Set("Accept-Language", "en-US,en;q=0.5")
	case "safari":
		header.Set("User-Agent", profiles.safari)
		header.Set("Accept-Language", "en-US,en;q=0.9")
	case "golang":
		// Expose the default net/http header.
		header.Del("User-Agent")
		return
	case "curl":
		header.Set("User-Agent", profiles.curl)
		return
	}
	// The `fetch` variant (browser.go:240-263).
	header.Set("Sec-Fetch-Mode", "cors")
	header.Set("Sec-Fetch-Dest", "empty")
	header.Set("Sec-Fetch-Site", "same-origin")
	if header.Get("Priority") == "" {
		switch browser {
		case "chrome", "edge":
			header.Set("Priority", "u=1, i")
		case "firefox":
			header.Set("Priority", "u=4")
		case "safari":
			header.Set("Priority", "u=3, i")
		}
	}
	if header.Get("Cache-Control") == "" {
		header.Set("Cache-Control", "no-cache")
	}
	if header.Get("Pragma") == "" {
		header.Set("Pragma", "no-cache")
	}
	if header.Get("Accept") == "" {
		header.Set("Accept", "*/*")
	}
}

// applyDefaultHeaders is the reference's TryDefaultHeadersWith(header, "fetch"):
// an absent User-Agent selects Chrome, a special value selects its profile, and
// any other value is the operator's literal header and is left alone.
func applyDefaultHeaders(header http.Header) {
	if len(header.Values("User-Agent")) < 1 {
		applyMasqueradeHeaders(header, "chrome")
		return
	}
	switch header.Get("User-Agent") {
	case "chrome", "firefox", "safari", "edge", "curl", "golang":
		applyMasqueradeHeaders(header, header.Get("User-Agent"))
	}
}
