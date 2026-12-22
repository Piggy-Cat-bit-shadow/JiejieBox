package oomkiller

import (
	"context"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/sagernet/sing-box/log"
	"github.com/stretchr/testify/require"
)

// The pressure atom is written by poll, but Guard.Level is the read-only applied snapshot.
// Before MEM-02, a high sample could leave GrowthBudget/buildgate/deferred reading the
// previous level until some unrelated expensive Acquire called Advance. startTimer now
// refreshes the guard on the poll that publishes the atom. This is the same Service path
// (real guard, real timer, real poll), only the host footprint source is controlled.
func TestPollPublishesGuardLevelForSameGenerationConsumers(t *testing.T) {
	service := &Service{
		ctx:    context.Background(),
		logger: log.NewNOPFactory().Logger(),
		timerConfig: timerConfig{
			policyMode:      policyModeNetworkExtension,
			memoryLimit:     50 * 1024 * 1024,
			minInterval:     time.Hour,
			maxInterval:     2 * time.Hour,
			safetyMargin:    5 * 1024 * 1024,
			hasSafetyMargin: true,
		},
		reclaim: newReclaimObserver(),
	}
	service.guard = resourceguard.NewGuard(resourceguard.DefaultNetworkExtensionConfig(), service.guardLevel)
	require.NoError(t, service.startTimer())
	t.Cleanup(service.stopTimer)
	timer := service.adaptiveTimer.Load()
	require.NotNil(t, timer)
	require.Equal(t, resourceguard.LevelNormal, service.guard.Level(), "the first real sample is low")

	timer.sampleFunc = func() memorySample { return idleSample(45) }
	timer.poll()
	require.Equal(t, resourceguard.LevelCritical, service.guard.Level(),
		"the same poll that published MemoryPressureCritical must also publish the Guard level consumers read")
	require.Equal(t, uint64(1), service.guard.Stats().Transitions,
		"the normal->critical transition must be applied on the poll, not deferred to an Acquire")
	require.Eventually(t, timer.executorIdle, 3*time.Second, time.Millisecond)
}
