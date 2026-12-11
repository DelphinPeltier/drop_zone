package worker

import (
	"context"
	"dropzone/internal/repository"
	"log"
	"time"
)

func StartExpirationWorker(ctx context.Context, repo repository.OrderRepository, ttl time.Duration, interval time.Duration) {
	ticker := time.NewTicker(interval)
	go func() {
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				olderThan := time.Now().Add(-ttl)
				expCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				count, err := repo.ExpireOldReservations(expCtx, olderThan)
				cancel()
				if err != nil || count > 0 {
					log.Printf("Expired %d reservations (older than %v)\n", count, ttl)
				}
			}
		}
	}()
}