package masque

import (
	"context"
	"testing"
	"time"
)

func TestWaitReadyDoesNotRaceSafeSuspendRetiring(t *testing.T) {
	for i := 0; i < 1000; i++ {
		client, session := newSafeSuspendTestClient()
		session.lastActivity.Store(time.Now().Add(-2 * time.Minute).UnixNano())
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		start, done := make(chan struct{}), make(chan struct{})
		go func() {
			<-start
			client.TrySuspendOnDemandIdle(session, time.Minute, func() bool { return true })
			close(done)
		}()
		close(start)
		_ = client.WaitReady(ctx)
		<-done
	}
}
