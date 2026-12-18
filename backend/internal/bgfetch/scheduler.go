// Package bgfetch schedules periodic background fetches. It knows nothing
// about git: the caller supplies the fetch and the "is the app busy" check.
package bgfetch

import (
	"context"
	"sync"
	"time"
)

// Config configures a Scheduler.
type Config struct {
	Fetch   func(ctx context.Context) // one background fetch; reports its own result
	Busy    func() bool               // true = skip this tick; nil = never busy
	Timeout time.Duration             // per fetch; 0 = 2 minutes
}

const defaultTimeout = 2 * time.Minute

// Scheduler runs Fetch on a ticker, never concurrently with itself, with a
// user operation (Hold) or after Stop.
type Scheduler struct {
	cfg Config

	mu      sync.Mutex
	stopped bool
	holds   int
	running bool
	idle    chan struct{} // closed when the running fetch ends; nil when idle
	cancel  context.CancelFunc
	tick    chan struct{} // closed to stop the current ticker goroutine
	wg      sync.WaitGroup
}

// New returns a stopped-ticker Scheduler; call SetInterval to enable it.
func New(cfg Config) *Scheduler {
	if cfg.Timeout <= 0 {
		cfg.Timeout = defaultTimeout
	}
	return &Scheduler{cfg: cfg}
}

// SetInterval (re)starts the ticker with period d; d <= 0 disables it.
func (s *Scheduler) SetInterval(d time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stopTickLocked()
	if d <= 0 || s.stopped {
		return
	}
	stop := make(chan struct{})
	s.tick = stop
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		t := time.NewTicker(d)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				s.RunOnce()
			}
		}
	}()
}

func (s *Scheduler) stopTickLocked() {
	if s.tick != nil {
		close(s.tick)
		s.tick = nil
	}
}

// RunOnce runs one fetch synchronously. It returns false, doing nothing, when
// the scheduler is stopped, held, busy or a fetch is already running.
func (s *Scheduler) RunOnce() bool {
	// Busy may take the app's own locks; evaluate it outside s.mu. A user op
	// that starts right after still wins: it holds before it does anything.
	if s.cfg.Busy != nil && s.cfg.Busy() {
		return false
	}
	s.mu.Lock()
	if s.stopped || s.holds > 0 || s.running {
		s.mu.Unlock()
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), s.cfg.Timeout)
	idle := make(chan struct{})
	s.running, s.idle, s.cancel = true, idle, cancel
	s.mu.Unlock()

	defer func() {
		cancel()
		s.mu.Lock()
		s.running, s.idle, s.cancel = false, nil, nil
		s.mu.Unlock()
		close(idle)
	}()
	s.cfg.Fetch(ctx)
	return true
}

// Running reports whether a fetch is in progress.
func (s *Scheduler) Running() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running
}

// CancelRunning cancels the fetch in progress (if any) without waiting.
func (s *Scheduler) CancelRunning() {
	s.mu.Lock()
	cancel := s.cancel
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// Hold blocks new fetches, waits for a running one to finish and returns a
// release func (idempotent). Holds nest. If ctx ends while waiting, the hold is
// dropped and ctx's error is returned; release is then a no-op.
func (s *Scheduler) Hold(ctx context.Context) (release func(), err error) {
	s.mu.Lock()
	s.holds++
	idle := s.idle
	s.mu.Unlock()

	var once sync.Once
	release = func() {
		once.Do(func() {
			s.mu.Lock()
			s.holds--
			s.mu.Unlock()
		})
	}
	if idle != nil {
		select {
		case <-idle:
		case <-ctx.Done():
			release()
			return func() {}, ctx.Err()
		}
	}
	return release, nil
}

// Block stops new fetches from starting right away and does not wait for a
// running one (pair it with CancelRunning and Hold to wait). The returned
// release func is idempotent. Holds and blocks nest.
func (s *Scheduler) Block() (release func()) {
	s.mu.Lock()
	s.holds++
	s.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			s.mu.Lock()
			s.holds--
			s.mu.Unlock()
		})
	}
}

// Stop disables the ticker, cancels a running fetch and waits for it to end.
// Later RunOnce calls return false.
func (s *Scheduler) Stop() {
	s.mu.Lock()
	s.stopped = true
	s.stopTickLocked()
	cancel, idle := s.cancel, s.idle
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if idle != nil {
		<-idle
	}
	s.wg.Wait()
}
