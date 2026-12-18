package lifecycle_test

import (
	"io"
	"log"
	"os"
	"sync"
	"testing"
	"time"

	. "consen-scribble/internal/lifecycle"
)

func TestRunBoundedFinishes(t *testing.T) {
	var set bool
	if !RunBounded(func() { set = true }, time.Second) {
		t.Fatal("want finished")
	}
	if !set {
		t.Fatal("fn did not run")
	}
}

func TestRunBoundedGivesUp(t *testing.T) {
	block := make(chan struct{})
	defer close(block)
	start := time.Now()
	if RunBounded(func() { <-block }, 20*time.Millisecond) {
		t.Fatal("want gave up")
	}
	if d := time.Since(start); d > 500*time.Millisecond {
		t.Fatalf("took %s", d)
	}
}

func TestRunBoundedPanicIsContained(t *testing.T) {
	log.SetOutput(io.Discard)
	defer log.SetOutput(os.Stderr)
	if !RunBounded(func() { panic("boom") }, time.Second) {
		t.Fatal("want true after contained panic")
	}
}

func TestRunStepsHangDoesNotStopLaterSteps(t *testing.T) {
	block := make(chan struct{})
	defer close(block)
	var ran []string
	var mu sync.Mutex
	rec := func(n string) func() {
		return func() { mu.Lock(); ran = append(ran, n); mu.Unlock() }
	}
	failed := RunSteps([]Step{
		{Name: "a", Fn: rec("a")},
		{Name: "hang", Fn: func() { <-block }},
		{Name: "c", Fn: rec("c")},
	}, 20*time.Millisecond, 100*time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	if len(ran) != 2 || ran[0] != "a" || ran[1] != "c" {
		t.Fatalf("ran %v", ran)
	}
	if len(failed) != 1 || failed[0] != "hang" {
		t.Fatalf("failed %v", failed)
	}
}

func TestRunStepsTotalBounded(t *testing.T) {
	block := make(chan struct{})
	defer close(block)
	hang := func() { <-block }
	start := time.Now()
	failed := RunSteps([]Step{{Name: "x", Fn: hang}, {Name: "y", Fn: hang}, {Name: "z", Fn: hang}}, 30*time.Millisecond, 60*time.Millisecond)
	if d := time.Since(start); d > 500*time.Millisecond {
		t.Fatalf("took %s", d)
	}
	if len(failed) != 3 || failed[2] != "z" {
		t.Fatalf("failed %v", failed)
	}
}
