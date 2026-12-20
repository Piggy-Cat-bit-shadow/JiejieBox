//go:build unix

package rule

import "testing"

// Round 22 audit: the same late legacy-cache tail is reachable when the derived rule-set cache
// is active (the Unix/iOS build path). Enable that platform here and rerun the production
// fetch/SaveRuleSet interleaving, so the fix is exercised with writeRuleSetMmapFile/derivedCache
// present instead of only on the plain Windows heap path.
func TestR22DerivedLateLegacyCacheSaveCannotOverwriteANewerRefresh(t *testing.T) {
	enableDerivedRuleSetPlatform(t)
	runR22LateLegacyCacheSave(t)
}
