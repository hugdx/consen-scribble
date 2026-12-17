package bgfetchtests

import (
	. "consen-scribble/internal/bgfetch"

	"context"
	"sync/atomic"
	"testing"
	"time"
)

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(time.Millisecond)
	}
}

func TestSchedulerRunOnce(t *testing.T) {
	var n atomic.Int32
	s := New(Config{Fetch: func(ctx context.Context) { n.Add(1) }})
	defer s.Stop()
	if !s.RunOnce() || n.Load() != 1 {
		t.Fatalf("RunOnce / count = %d", n.Load())
	}
}

func TestSchedulerSkipsWhenBusy(t *testing.T) {
	var n atomic.Int32
	s := New(Config{Fetch: func(ctx context.Context) { n.Add(1) }, Busy: func() bool { return true }})
	defer s.Stop()
	if s.RunOnce() || n.Load() != 0 {
		t.Fatalf("busy: RunOnce ran (count %d)", n.Load())
	}
}

func TestSchedulerHold(t *testing.T) {
	gate := make(chan struct{})
	s := New(Config{Fetch: func(ctx context.Context) { <-gate }})
	defer s.Stop()
	go s.RunOnce()
	waitFor(t, "running", s.Running)

	held := make(chan func(), 1)
	go func() {
		rel, err := s.Hold(context.Background())
		if err != nil {
			t.Error(err)
		}
		held <- rel
	}()
	select {
	case <-held:
		t.Fatal("Hold returned while a fetch was running")
	case <-time.After(50 * time.Millisecond):
	}
	close(gate)
	var rel func()
	select {
	case rel = <-held:
	case <-time.After(2 * time.Second):
		t.Fatal("Hold did not return after the fetch finished")
	}
	if s.RunOnce() {
		t.Fatal("RunOnce ran while held")
	}
	rel()
	rel() // idempotent
	if !s.RunOnce() {
		t.Fatal("RunOnce refused after release")
	}
}

func TestSchedulerHoldNests(t *testing.T) {
	s := New(Config{Fetch: func(ctx context.Context) {}})
	defer s.Stop()
	r1, _ := s.Hold(context.Background())
	r2, _ := s.Hold(context.Background())
	r1()
	if s.RunOnce() {
		t.Fatal("RunOnce ran with one hold left")
	}
	r2()
	if !s.RunOnce() {
		t.Fatal("RunOnce refused after all holds released")
	}
}

// A user op cancelled while it waits for a fetch must not wait for that fetch
// and must not leave the scheduler held.
func TestSchedulerHoldCancelled(t *testing.T) {
	gate := make(chan struct{})
	s := New(Config{Fetch: func(ctx context.Context) { <-gate }})
	defer s.Stop()
	go s.RunOnce()
	waitFor(t, "running", s.Running)

	ctx, cancel := context.WithCancel(context.Background())
	res := make(chan error, 1)
	go func() { _, err := s.Hold(ctx); res <- err }()
	time.Sleep(20 * time.Millisecond)
	cancel()
	select {
	case err := <-res:
		if err == nil {
			t.Fatal("Hold on a cancelled ctx returned nil error")
		}
	case <-time.After(time.Second):
		t.Fatal("cancelled Hold did not return promptly")
	}
	close(gate)
	waitFor(t, "idle", func() bool { return !s.Running() })
	if !s.RunOnce() {
		t.Fatal("cancelled Hold left the scheduler held")
	}
}

func TestSchedulerInterval(t *testing.T) {
	var n atomic.Int32
	s := New(Config{Fetch: func(ctx context.Context) { n.Add(1) }})
	defer s.Stop()
	s.SetInterval(10 * time.Millisecond)
	waitFor(t, "two ticks", func() bool { return n.Load() >= 2 })
	s.SetInterval(0)
	time.Sleep(30 * time.Millisecond) // a tick already in flight may finish
	c := n.Load()
	time.Sleep(100 * time.Millisecond)
	if n.Load() != c {
		t.Fatalf("fetches continued after SetInterval(0): %d -> %d", c, n.Load())
	}
}

func TestSchedulerStopWaits(t *testing.T) {
	gate := make(chan struct{})
	s := New(Config{Fetch: func(ctx context.Context) { <-gate }})
	go s.RunOnce()
	waitFor(t, "running", s.Running)

	stopped := make(chan struct{})
	go func() { s.Stop(); close(stopped) }()
	select {
	case <-stopped:
		t.Fatal("Stop returned while a fetch was running")
	case <-time.After(50 * time.Millisecond):
	}
	close(gate)
	select {
	case <-stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("Stop did not return after the fetch finished")
	}
	if s.RunOnce() {
		t.Fatal("RunOnce ran after Stop")
	}
}

// Stop cancels the context of the running fetch, so shutdown is not held up
// by a slow remote.
func TestSchedulerStopCancelsRunning(t *testing.T) {
	s := New(Config{Fetch: func(ctx context.Context) { <-ctx.Done() }})
	go s.RunOnce()
	waitFor(t, "running", s.Running)
	done := make(chan struct{})
	go func() { s.Stop(); close(done) }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Stop did not cancel the running fetch")
	}
}

func TestSchedulerCancelRunning(t *testing.T) {
	var n atomic.Int32
	s := New(Config{Fetch: func(ctx context.Context) { n.Add(1); <-ctx.Done() }})
	defer s.Stop()
	go s.RunOnce()
	waitFor(t, "running", s.Running)
	s.CancelRunning()
	waitFor(t, "idle", func() bool { return !s.Running() })
	go s.RunOnce() // still usable
	waitFor(t, "second run", func() bool { return n.Load() == 2 })
	s.CancelRunning()
}

func TestSchedulerTimeout(t *testing.T) {
	s := New(Config{Timeout: 20 * time.Millisecond, Fetch: func(ctx context.Context) { <-ctx.Done() }})
	defer s.Stop()
	done := make(chan struct{})
	go func() { s.RunOnce(); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("RunOnce ignored the timeout")
	}
}

// Item 4 (R9): Block keeps a new fetch from starting even while a running one
// is still ending, and does not wait; Hold(ctx) timing out must not undo it.
func TestSchedulerBlock(t *testing.T) {
	var n atomic.Int32
	s := New(Config{Fetch: func(ctx context.Context) { n.Add(1) }})
	defer s.Stop()
	release := s.Block()
	if s.RunOnce() || n.Load() != 0 {
		t.Fatalf("RunOnce ran while blocked (count %d)", n.Load())
	}
	// A Hold that gives up (timeout) leaves the block in place.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if rel, err := s.Hold(ctx); err == nil {
		rel()
	}
	if s.RunOnce() {
		t.Fatal("RunOnce ran after a Hold gave up")
	}
	release()
	release() // idempotent
	if !s.RunOnce() || n.Load() != 1 {
		t.Fatalf("RunOnce after release: count %d", n.Load())
	}
}

func TestSchedulerBlockDoesNotWait(t *testing.T) {
	started, finish := make(chan struct{}), make(chan struct{})
	s := New(Config{Fetch: func(ctx context.Context) { close(started); <-finish }})
	defer s.Stop()
	go s.RunOnce()
	<-started
	done := make(chan func())
	go func() { done <- s.Block() }()
	select {
	case rel := <-done:
		defer rel()
	case <-time.After(time.Second):
		t.Fatal("Block waited for the running fetch")
	}
	close(finish)
}
