package periodic

import (
	"testing"
	"testing/synctest"
	"time"
)

func TestStopWaitsForCallbackAndPreventsFurtherTicks(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})
		calls := 0
		stop := Start(time.Minute, func() {
			calls++
			<-release
		})
		synctest.Wait()
		time.Sleep(time.Minute)
		synctest.Wait()
		stopped := false
		go func() {
			stop()
			stopped = true
		}()
		synctest.Wait()
		if stopped {
			t.Error("Stop returned before the callback finished")
		}
		close(release)
		stop()
		time.Sleep(2 * time.Minute)
		synctest.Wait()
		if !stopped || calls != 1 {
			t.Fatalf("stopped=%t, calls=%d", stopped, calls)
		}
	})
}
