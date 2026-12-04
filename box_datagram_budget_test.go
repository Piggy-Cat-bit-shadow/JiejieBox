package box

// M06 at the assembly: the Box installs ONE DATAGRAM upload budget, and the same ledger is what
// every consumer of this Box's construction context reads.

import (
	"context"
	"testing"

	"github.com/sagernet/sing-box/common/uploadbudget"

	"github.com/stretchr/testify/require"
)

func TestTheBoxInstallsOneDatagramUploadBudget(t *testing.T) {
	holder := newBoxUploadBudget()
	ctx := withBoxUploadBudgets(context.Background(), holder)

	budget := uploadbudget.FromContext(ctx)
	require.NotNil(t, budget,
		"the Box assembly must install the datagram budget, or the MASQUE data plane keeps its "+
			"previous per-stream-only behaviour")
	require.Same(t, holder.datagramBudget(), budget,
		"the context must carry the holder's own budget, not a copy: two endpoints of one Box have "+
			"to charge the same ledger")
	require.Equal(t, uploadBudgetDatagramCapacity, budget.Capacity())

	// And a second installation of the same holder hands out the same ledger, which is what makes
	// it per-Box rather than per-outbound.
	second := uploadbudget.FromContext(withBoxUploadBudgets(context.Background(), holder))
	require.Same(t, budget, second)

	// A second Box gets its own budget.
	other := uploadbudget.FromContext(withBoxUploadBudgets(context.Background(), newBoxUploadBudget()))
	require.NotNil(t, other)
	require.NotSame(t, budget, other, "two Boxes must not share one upload budget")
}
