package terminaltests

import (
	"bytes"
	"io"
	"sync"
	"testing"
	"time"

	. "consen-scribble/internal/terminal"
)

type sink struct {
	mu     sync.Mutex
	buf    bytes.Buffer
	emits  int
	doneCh chan error
}

func newSink() *sink { return &sink{doneCh: make(chan error, 4)} }

func (s *sink) emit(b []byte) {
	s.mu.Lock()
	s.buf.Write(b)
	s.emits++
	s.mu.Unlock()
}
func (s *sink) done(err error) { s.doneCh <- err }
func (s *sink) total() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.Len()
}
func (s *sink) bytes() []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]byte(nil), s.buf.Bytes()...)
}
func (s *sink) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.emits
}
func (s *sink) waitDone(t *testing.T, d time.Duration) error {
	t.Helper()
	select {
	case err := <-s.doneCh:
		return err
	case <-time.After(d):
		t.Fatalf("done not called within %v", d)
		return nil
	}
}

func TestPumpBatches(t *testing.T) {
	pr, pw := io.Pipe()
	s := newSink()
	NewPump(pr, s.emit, s.done)
	var want []byte
	begin := time.Now()
	for i := 0; i < 50; i++ {
		chunk := bytes.Repeat([]byte{byte('a' + i%26)}, 10)
		want = append(want, chunk...)
		pw.Write(chunk)
	}
	elapsed := time.Since(begin)
	pw.Close()
	if err := s.waitDone(t, 2*time.Second); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(s.bytes(), want) {
		t.Fatalf("output differs")
	}
	// One emit per FlushInterval of writing, plus the final flush and one
	// for a window boundary: the margin follows the real duration of the
	// writes, so a slow machine cannot fail it.
	if n, limit := s.count(), int(elapsed/FlushInterval)+3; n > limit {
		t.Fatalf("%d emits for 50 writes over %v, want at most %d", n, elapsed, limit)
	}
}

func TestPumpPreservesSplitUTF8(t *testing.T) {
	pr, pw := io.Pipe()
	s := newSink()
	NewPump(pr, s.emit, s.done)
	in := []byte("ố")
	for i := range in {
		pw.Write(in[i : i+1])
		time.Sleep(time.Millisecond)
	}
	pw.Close()
	s.waitDone(t, 2*time.Second)
	if !bytes.Equal(s.bytes(), in) {
		t.Fatalf("got % x, want % x", s.bytes(), in)
	}
}

type endless struct{}

func (endless) Read(p []byte) (int, error) {
	n := len(p)
	if n > 32<<10 {
		n = 32 << 10
	}
	for i := 0; i < n; i++ {
		p[i] = 'y'
	}
	return n, nil
}

// waitTotal polls until the sink holds at least n bytes.
func waitTotal(t *testing.T, s *sink, n int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for s.total() < n {
		if time.Now().After(deadline) {
			t.Fatalf("only %d of %d bytes arrived", s.total(), n)
		}
		time.Sleep(time.Millisecond)
	}
}

// stable reports whether the sink got no more bytes during window.
func stable(s *sink, window time.Duration) bool {
	before := s.total()
	time.Sleep(window)
	return s.total() == before
}

func TestPumpStopsAtHighWater(t *testing.T) {
	s := newSink()
	p := NewPump(endless{}, s.emit, s.done)
	defer p.Stop()
	waitTotal(t, s, HighWater)
	if !stable(s, 100*time.Millisecond) {
		t.Fatal("the pump kept emitting at the high water")
	}
	total := s.total()
	if total > HighWater+MaxChunk {
		t.Fatalf("emitted %d without acks, limit %d", total, HighWater+MaxChunk)
	}
	p.Ack(total)
	// The deadline only bounds a failure; the poll returns as soon as data arrives.
	deadline := time.Now().Add(2 * time.Second)
	for s.total() == total {
		if time.Now().After(deadline) {
			t.Fatal("no data after Ack")
		}
		time.Sleep(time.Millisecond)
	}
}

func TestPumpIgnoresNonPositiveAck(t *testing.T) {
	s := newSink()
	p := NewPump(endless{}, s.emit, s.done)
	defer p.Stop()
	waitTotal(t, s, HighWater)
	total := s.total()
	p.Ack(0)
	p.Ack(-HighWater)
	if !stable(s, 100*time.Millisecond) {
		t.Fatal("a non-positive Ack released the pump")
	}
	// A negative ack must not have inflated the count: the real ack still releases the pump.
	p.Ack(total)
	deadline := time.Now().Add(2 * time.Second)
	for s.total() == total {
		if time.Now().After(deadline) {
			t.Fatal("no data after the real Ack: the negative Ack was counted")
		}
		time.Sleep(time.Millisecond)
	}
}

func TestPumpStopUnblocks(t *testing.T) {
	s := newSink()
	p := NewPump(endless{}, s.emit, s.done)
	waitTotal(t, s, HighWater)
	p.Stop()
	s.waitDone(t, 100*time.Millisecond)
	p.Stop()
	select {
	case <-s.doneCh:
		t.Fatal("done called twice")
	case <-time.After(50 * time.Millisecond):
	}
}

func TestPumpStopWhileReadBlocks(t *testing.T) {
	pr, pw := io.Pipe()
	defer pw.Close()
	s := newSink()
	p := NewPump(pr, s.emit, s.done)
	p.Stop()
	s.waitDone(t, 100*time.Millisecond)
}

func TestPumpDoneOnEOF(t *testing.T) {
	pr, pw := io.Pipe()
	s := newSink()
	NewPump(pr, s.emit, s.done)
	pw.Write([]byte("tail"))
	pw.Close()
	if err := s.waitDone(t, 2*time.Second); err != nil {
		t.Fatalf("done(%v), want nil", err)
	}
	if string(s.bytes()) != "tail" {
		t.Fatalf("got %q before done", s.bytes())
	}
}
