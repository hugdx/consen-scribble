package terminal

import (
	"errors"
	"io"
	"sync"
	"time"
)

const (
	// FlushInterval is how long output is gathered before it is emitted.
	FlushInterval = 16 * time.Millisecond
	// MaxChunk is the most bytes in one emit; pending output beyond it is emitted at once.
	MaxChunk = 64 << 10
	// ReadSize is the size of one read from the terminal.
	ReadSize = 32 << 10
	// HighWater is the unacknowledged byte count at which reading pauses.
	HighWater = 1 << 20
	// LowWater is the unacknowledged byte count at which reading resumes.
	LowWater = 256 << 10
)

// ErrPumpStopped is passed to done when Stop ended the pump before the reader did.
var ErrPumpStopped = errors.New("terminal pump stopped")

// Pump copies a reader to emit in batches and pauses the reader while too many
// emitted bytes are unacknowledged.
type Pump struct {
	r    io.Reader
	emit func([]byte)
	done func(error)

	mu      sync.Mutex
	cond    *sync.Cond // reader waits here while paused
	pending []byte
	first   time.Time // when the first pending byte arrived
	unacked int
	paused  bool
	stopped bool
	ended   bool
	readErr error

	wake     chan struct{}
	quit     chan struct{}
	doneOnce sync.Once
}

// NewPump starts reading r at once. emit receives batches in order, each in a
// fresh slice. done is called once, after the final batch when r ended, or at
// once after Stop with ErrPumpStopped.
func NewPump(r io.Reader, emit func([]byte), done func(err error)) *Pump {
	p := &Pump{r: r, emit: emit, done: done, wake: make(chan struct{}, 1), quit: make(chan struct{})}
	p.cond = sync.NewCond(&p.mu)
	go p.readLoop()
	go p.flushLoop()
	return p
}

// Ack tells the pump that the consumer has handled n emitted bytes.
func (p *Pump) Ack(n int) {
	if n <= 0 {
		return
	}
	p.mu.Lock()
	p.unacked = max(p.unacked-n, 0)
	if p.paused && p.unacked+len(p.pending) <= LowWater {
		p.paused = false
		p.cond.Broadcast()
	}
	p.mu.Unlock()
}

// Stop ends the pump. A reader waiting for acknowledgements is released; a
// reader blocked inside Read ends when the source is closed.
func (p *Pump) Stop() {
	p.mu.Lock()
	if !p.stopped {
		p.stopped = true
		close(p.quit)
		p.cond.Broadcast()
	}
	p.mu.Unlock()
}

func (p *Pump) signal() {
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

func (p *Pump) readLoop() {
	buf := make([]byte, ReadSize)
	for {
		p.mu.Lock()
		for !p.stopped && (p.paused || p.unacked+len(p.pending) >= HighWater) {
			p.paused = true
			p.cond.Wait()
		}
		stopped := p.stopped
		p.mu.Unlock()
		if stopped {
			return
		}

		n, err := p.r.Read(buf)

		p.mu.Lock()
		if n > 0 && !p.stopped {
			if len(p.pending) == 0 {
				p.first = time.Now()
			}
			p.pending = append(p.pending, buf[:n]...)
		}
		if err != nil {
			p.ended = true
			p.readErr = err
			if err == io.EOF {
				p.readErr = nil
			}
		}
		p.mu.Unlock()
		p.signal()
		if err != nil {
			return
		}
	}
}

func (p *Pump) flushLoop() {
	for {
		p.mu.Lock()
		if p.stopped {
			p.mu.Unlock()
			p.finish(ErrPumpStopped)
			return
		}
		n := len(p.pending)
		var wait time.Duration
		switch {
		case n == 0 && p.ended:
			err := p.readErr
			p.mu.Unlock()
			p.finish(err)
			return
		case n == 0:
			p.mu.Unlock()
			select {
			case <-p.wake:
			case <-p.quit:
			}
			continue
		case n >= MaxChunk || p.ended:
			// emit now
		default:
			wait = FlushInterval - time.Since(p.first)
		}
		if wait > 0 {
			p.mu.Unlock()
			t := time.NewTimer(wait)
			select {
			case <-t.C:
			case <-p.wake:
				// more bytes may make a full chunk; re-evaluate
			case <-p.quit:
			}
			t.Stop()
			continue
		}
		take := min(n, MaxChunk)
		chunk := make([]byte, take)
		copy(chunk, p.pending)
		p.pending = p.pending[take:]
		if len(p.pending) == 0 {
			p.pending = nil
		} else {
			p.first = time.Now()
		}
		p.unacked += take
		p.mu.Unlock()
		p.emit(chunk)
	}
}

func (p *Pump) finish(err error) { p.doneOnce.Do(func() { p.done(err) }) }
