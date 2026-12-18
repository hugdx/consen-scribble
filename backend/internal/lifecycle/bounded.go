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

// Step is one named shutdown step.
type Step struct {
	Name string
	Fn   func()
}

// RunSteps runs steps in order, each under RunBounded with perStep or what is
// left of the total budget, whichever is smaller. A step that hangs is logged and abandoned; later steps still
// run while budget remains. Once the budget is spent the rest are skipped and
// logged. It returns the names of the steps that gave up or were skipped.
func RunSteps(steps []Step, perStep, total time.Duration) (failed []string) {
	deadline := time.Now().Add(total)
	for _, st := range steps {
		left := time.Until(deadline)
		if left <= 0 {
			log.Printf("shutdown: skipped %s, budget of %s spent", st.Name, total)
			failed = append(failed, st.Name)
			continue
		}
		limit := min(left, perStep)
		if !RunBounded(st.Fn, limit) {
			log.Printf("shutdown: gave up after %s in %s", limit, st.Name)
			failed = append(failed, st.Name)
		}
	}
	return failed
}
