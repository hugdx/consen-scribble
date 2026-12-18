package lifecycle_test

import (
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
	if !RunBounded(func() { panic("boom") }, time.Second) {
		t.Fatal("want true after contained panic")
	}
}

func TestRunBoundedStepsRunInOrder(t *testing.T) {
	var mu sync.Mutex
	var got []int
	RunBounded(func() {
		for i := 0; i < 4; i++ {
			mu.Lock()
			got = append(got, i)
			mu.Unlock()
		}
	}, time.Second)
	mu.Lock()
	defer mu.Unlock()
	for i, v := range got {
		if v != i {
			t.Fatalf("order %v", got)
		}
	}
	if len(got) != 4 {
		t.Fatalf("got %v", got)
	}
}
