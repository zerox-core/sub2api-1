package service

import (
	"context"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
)

// Owned by BillingCacheService. The SQL transition is guarded by status,
// so several replicas can safely sweep the same expired reservations.
func startModelTokenCardReconcileWorker(repo ModelTokenCardRepository) func() {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				sweep, stop := context.WithTimeout(ctx, 20*time.Second)
				count, err := repo.ExpireStaleReservations(sweep, now)
				stop()
				if err != nil && ctx.Err() == nil {
					logger.LegacyPrintf("service.reward", "expire reservations: %v", err)
				}
				if count > 0 {
					logger.LegacyPrintf("service.reward", "expired %d stale reservations", count)
				}
			}
		}
	}()
	return func() { cancel(); <-done }
}
