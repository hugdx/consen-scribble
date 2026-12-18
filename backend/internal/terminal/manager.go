package terminal

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"
)

const (
	// MaxSessions is the most terminals open at once.
	MaxSessions = 8

	closeWait = 3 * time.Second
	// drainWait is how long output may still arrive after the shell exited.
	drainWait = 250 * time.Millisecond
)

// Emitter receives what the sessions produce.
type Emitter interface {
	Data(id string, b []byte)
	Exit(id string, code int)
}

type session struct {
	id       string
	proc     Process
	pump     *Pump
	pumpDone chan struct{} // closed when the pump delivered everything or stopped

	mu     sync.Mutex
	waited bool // Wait returned
	killed bool // Kill was requested before Wait returned

	exitOnce sync.Once
	finished chan struct{} // closed after Exit was emitted
}

var errClosed = errors.New("terminals are closed")

// Manager owns the terminal sessions.
type Manager struct {
	em    Emitter
	start func(Spec) (Process, error)

	mu       sync.Mutex
	sessions map[string]*session
	starting map[string]struct{} // reserved ids whose process is being started
	closed   bool                // CloseAll ran: no session may be opened or finish starting
}

// NewManager makes a manager that starts shells with start.
func NewManager(e Emitter, start func(Spec) (Process, error)) *Manager {
	return &Manager{em: e, start: start, sessions: map[string]*session{}, starting: map[string]struct{}{}}
}

// Open starts a shell and returns the session id. The session stays listed
// until Close, also after the shell exited.
func (m *Manager) Open(spec Spec) (string, error) {
	var raw [8]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	id := hex.EncodeToString(raw[:])

	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return "", errClosed
	}
	if len(m.sessions)+len(m.starting) >= MaxSessions {
		m.mu.Unlock()
		return "", fmt.Errorf("too many terminals are open (%d)", MaxSessions)
	}
	m.starting[id] = struct{}{}
	m.mu.Unlock()

	spec.Size = ClampSize(spec.Size)
	proc, err := m.start(spec)
	if err != nil {
		m.mu.Lock()
		delete(m.starting, id)
		m.mu.Unlock()
		return "", err
	}
	m.mu.Lock()
	if m.closed { // CloseAll ran while the shell was starting
		delete(m.starting, id)
		m.mu.Unlock()
		_ = proc.Kill()
		_, _ = proc.Wait() // reap it
		return "", errClosed
	}
	m.mu.Unlock()
	pumpDone := make(chan struct{})
	s := &session{id: id, proc: proc, pumpDone: pumpDone, finished: make(chan struct{})}
	s.pump = NewPump(proc, func(b []byte) { m.em.Data(id, b) }, func(error) { close(pumpDone) })
	m.mu.Lock()
	delete(m.starting, id)
	if m.closed { // closed between the check above and now
		m.mu.Unlock()
		_ = proc.Kill()
		s.pump.Stop()
		_, _ = proc.Wait()
		return "", errClosed
	}
	m.sessions[id] = s
	m.mu.Unlock()
	go m.watch(s, pumpDone)
	return id, nil
}

// emitExit reports the exit once.
func (s *session) emitExit(m *Manager, code int) {
	s.exitOnce.Do(func() {
		m.em.Exit(s.id, code)
		close(s.finished)
	})
}

// watch reports the exit of s once. The exit comes from Wait, not from the
// output ending: a background job can keep the terminal open after the shell
// has gone.
func (m *Manager) watch(s *session, pumpDone <-chan struct{}) {
	code, _ := s.proc.Wait()
	s.mu.Lock()
	s.waited = true
	if s.killed {
		code = -1
	}
	s.mu.Unlock()

	select {
	case <-pumpDone:
	case <-time.After(drainWait):
		s.pump.Stop()
		<-pumpDone
	}
	s.emitExit(m, code)
}

func (m *Manager) get(id string) (*session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[id]
	if !ok {
		return nil, fmt.Errorf("no terminal %s", id)
	}
	return s, nil
}

// Input writes b to the session's terminal.
func (m *Manager) Input(id string, b []byte) error {
	s, err := m.get(id)
	if err != nil {
		return err
	}
	_, err = s.proc.Write(b)
	return err
}

// Resize changes the terminal size.
func (m *Manager) Resize(id string, size Size) error {
	s, err := m.get(id)
	if err != nil {
		return err
	}
	return s.proc.Resize(ClampSize(size))
}

// Ack reports that the UI has handled n bytes of output. Unknown ids are ignored.
func (m *Manager) Ack(id string, n int) {
	if s, err := m.get(id); err == nil {
		s.pump.Ack(n)
	}
}

// Close kills the session's process tree and forgets it. It waits up to 3 s
// in total for the kill and the exit report; if Wait never returns, the exit
// is reported as -1. An unknown id is ignored.
func (m *Manager) Close(id string) error {
	m.mu.Lock()
	s, ok := m.sessions[id]
	delete(m.sessions, id)
	m.mu.Unlock()
	if !ok {
		return nil
	}
	timer := time.NewTimer(closeWait)
	defer timer.Stop()
	s.mu.Lock()
	if !s.waited {
		s.killed = true
	}
	s.mu.Unlock()
	killed := make(chan error, 1)
	go func() { killed <- s.proc.Kill() }()
	var err error
	select {
	case <-s.finished:
		select {
		case err = <-killed:
		case <-timer.C:
		}
	case <-timer.C:
		s.pump.Stop()
		select { // no Data may follow Exit
		case <-s.pumpDone:
		case <-time.After(200 * time.Millisecond):
		}
		s.emitExit(m, -1)
	}
	return err
}

// Shutdown marks the manager closed and closes every session: an Open that is
// still starting its shell kills it and fails, and later Opens fail. Only the
// application shutdown calls it.
func (m *Manager) Shutdown() {
	m.mu.Lock()
	m.closed = true
	m.mu.Unlock()
	m.CloseAll()
}

// CloseAll closes every current session; new ones can still be opened.
func (m *Manager) CloseAll() {
	var wg sync.WaitGroup
	for _, id := range m.IDs() {
		wg.Add(1)
		go func() {
			defer wg.Done()
			m.Close(id)
		}()
	}
	wg.Wait()
}

// IDs lists the open sessions, sorted.
func (m *Manager) IDs() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	ids := make([]string, 0, len(m.sessions))
	for id := range m.sessions {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}
