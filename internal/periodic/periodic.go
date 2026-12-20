// Package periodic runs stoppable maintenance tasks.
package periodic

import (
	"sync"
	"time"
)

// Start returns an idempotent stop function that waits for an in-flight tick.
func Start(interval time.Duration, tick func()) func() {
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				tick()
			}
		}
	}()
	return sync.OnceFunc(func() {
		close(stop)
		<-done
	})
}
