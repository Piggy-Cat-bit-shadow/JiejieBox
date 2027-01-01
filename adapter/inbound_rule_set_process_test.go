package adapter

import "testing"

func TestObservedRuleSetProcessMetadataIsStickyPerFlow(t *testing.T) {
	var metadata InboundContext
	path, owner := metadata.ObservedRuleSetProcessMetadata()
	if path || owner {
		t.Fatal("a new flow has no observed rule-set process need")
	}
	metadata.ObserveRuleSetProcessMetadata(RuleSetMetadata{
		ContainsProcessPathRule:  true,
		ContainsProcessOwnerRule: true,
	})
	// Per-rule cache resets must not forget the snapshot facts this flow already observed. A later
	// rule-set update removing the condition cannot retroactively prove the old decision.
	metadata.ResetRuleCache()
	metadata.ResetRuleMatchCache()
	path, owner = metadata.ObservedRuleSetProcessMetadata()
	if !path || !owner {
		t.Fatalf("observed rule-set process facts were cleared by rule cache reset: path=%v owner=%v", path, owner)
	}
}
