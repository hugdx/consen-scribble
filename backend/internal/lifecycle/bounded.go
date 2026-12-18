// Package lifecycle holds small helpers for app startup and shutdown.
package lifecycle

import (
	"log"
	"time"
)

// RunBounded runs fn on a new goroutine and reports whether it returned within
// limit. On false fn keeps running. A panic in fn is logged and counts as
// returned.
func RunBounded(fn func(), limit time.Duration) (finished bool) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer func() {
			if r := recover(); r != nil {
				log.Printf("lifecycle: panic in bounded step: %v", r)
			}
		}()
		fn()
	}()
	t := time.NewTimer(limit)
	defer t.Stop()
	select {
	case <-done:
		return true
	case <-t.C:
		return false
	}
}
