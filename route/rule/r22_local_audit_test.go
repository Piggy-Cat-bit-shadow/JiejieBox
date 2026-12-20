package rule

import (
	"context"
	"os"
	"path/filepath"
	"testing"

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
