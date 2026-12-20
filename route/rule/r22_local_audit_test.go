package rule

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"

	"github.com/stretchr/testify/require"
)

// Round 22 audit: a watcher callback that was already past fswatch's closed check can be in flight
// while LocalRuleSet.Close runs. The remote implementation's commitGeneration checks a closed flag
// and refuses a late publication; the local parallel implementation had no closed state, so the
// in-flight reload installed fresh rules after Close had set rules=nil. The closed object then
// retained a whole parsed matcher with no live owner. This is the post-Close late publication
// that the remote side already rejects ("rule-set is closed").
func TestR22LocalRuleSetDoesNotPublishAfterClose(t *testing.T) {
	path := filepath.Join(t.TempDir(), "local.srs")
	require.NoError(t, os.WriteFile(path, newRemoteRuleSetPayload(t), 0o600))
	ruleSet, err := NewLocalRuleSet(context.Background(), log.NewNOPFactory().Logger(), "r22-local-after-close", option.RuleSet{
		Type:         C.RuleSetTypeLocal,
		Format:       C.RuleSetFormatBinary,
		LocalOptions: option.LocalRuleSet{Path: path},
	})
	require.NoError(t, err)
	require.NotEmpty(t, ruleSet.currentRules())

	require.NoError(t, ruleSet.Close())
	require.Empty(t, ruleSet.currentRules())

	// This is the work an already-running watcher callback performs after Close returned.
	err = ruleSet.reloadFile(path)
	require.Error(t, err, "a closed local rule set must reject a late reload")
	require.Empty(t, ruleSet.currentRules(), "a late reload must not repopulate a closed rule set")
}

// Round 22 attack test: many readers resolving against a rule set while a local hot reload keeps
// swapping complete rule slices. Match must never observe a half-built slice or race with the
// publication; callers only ever see a whole old or whole new generation. Run under -race too.
func TestR22LocalRuleSetConcurrentReloadAndMatch(t *testing.T) {
	ruleSet := newInlineRuleSet(t, "old.example")
	rulesFor := func(domain string) []option.HeadlessRule {
		return []option.HeadlessRule{{
			Type: "default",
			DefaultOptions: option.DefaultHeadlessRule{
				Domain: []string{domain},
			},
		}}
	}
	oldRules := rulesFor("old.example")
	newRules := rulesFor("new.example")

	var waitGroup sync.WaitGroup
	for range 8 {
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			for range 1000 {
				ruleSet.Match(&adapter.InboundContext{Domain: "old.example"})
				ruleSet.Match(&adapter.InboundContext{Domain: "new.example"})
			}
		}()
	}
	for index := range 1001 {
		if index%2 == 0 {
			require.NoError(t, ruleSet.reloadRules(newRules))
		} else {
			require.NoError(t, ruleSet.reloadRules(oldRules))
		}
	}
	waitGroup.Wait()
	require.True(t, ruleSet.Match(&adapter.InboundContext{Domain: "new.example"}))
	require.False(t, ruleSet.Match(&adapter.InboundContext{Domain: "old.example"}))
}
