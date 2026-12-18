// Package tokens keeps hosting tokens in the operating system's keyring. When
// the keyring cannot be used, a token lives in memory until the app closes.
// A token is never written to a file of ours, never put in an error and never
// returned to the UI (AccountView has no secret field).
package tokens

import (
	"errors"
	"strings"
	"sync"
	"time"

	"consen-scribble/internal/netclient"

	keyring "github.com/zalando/go-keyring"
)

// Service is the keyring service name; the account name is Key(kind, origin).
const Service = "consen-scribble"

var (
	// ErrNotFound means no token is stored for the account.
	ErrNotFound = errors.New("no token is stored")
	// ErrUnavailable means the keyring could not be read (it is missing,
	// locked or did not answer); Storage.Note says why.
	ErrUnavailable = errors.New("the system keyring is not available")
)

// DefaultTimeout bounds one keyring call: go-keyring takes no context, and an
// unlock prompt that nobody answers would block the caller for ever.
const DefaultTimeout = 60 * time.Second

// Backend is a keyring. Get and Delete return ErrNotFound for a missing item.
type Backend interface {
	Get(service, user string) (string, error)
	Set(service, user, secret string) error
	Delete(service, user string) error
}

type osKeyring struct{}

func notFound(err error) error {
	if errors.Is(err, keyring.ErrNotFound) {
		return ErrNotFound
	}
	return err
}

func (osKeyring) Get(service, user string) (string, error) {
	v, err := keyring.Get(service, user)
	return v, notFound(err)
}
func (osKeyring) Set(service, user, secret string) error { return keyring.Set(service, user, secret) }
func (osKeyring) Delete(service, user string) error      { return notFound(keyring.Delete(service, user)) }

// Keyring is the operating system's keyring (go-keyring).
func Keyring() Backend { return osKeyring{} }

// Storage says where a token is kept: Where is "keyring" or "session" ("" when
// there is no token). Note explains a session fallback or an unreadable keyring.
type Storage struct {
	Where string `json:"where"`
	Note  string `json:"note"`
}

// AccountView is what the UI may see of a saved account. It never holds the secret.
type AccountView struct {
	Kind     string  `json:"kind"`
	Origin   string  `json:"origin"`
	User     string  `json:"user"`
	Login    string  `json:"login"`
	HasToken bool    `json:"hasToken"`
	Storage  Storage `json:"storage"`
}

const (
	whereKeyring = "keyring"
	whereSession = "session"
)

type state int

const (
	found   state = iota // secret holds the token
	missing              // the keyring has none
)

type entry struct {
	st     state
	secret string
	where  string
	note   string
}

// reason is why the keyring could not be used, already redacted.
type reason struct {
	timeout bool
	msg     string
}

func reasonOf(err error, secrets ...string) reason {
	if errors.As(err, new(timedOut)) {
		return reason{timeout: true}
	}
	msg := strings.Join(strings.Fields(netclient.Redact(err.Error(), secrets...)), " ")
	if r := []rune(msg); len(r) > 200 {
		msg = string(r[:200]) + "…"
	}
	return reason{msg: msg}
}

// note words the failure for the UI.
func (r reason) note(consequence string) string {
	if r.timeout {
		return "The system keyring did not answer; " + consequence
	}
	return "The system keyring is not available (" + r.msg + "); " + consequence
}

// unavailableError is a keyring failure that Is ErrUnavailable; its text is
// the note (already redacted).
type unavailableError struct{ note string }

func (e *unavailableError) Error() string        { return e.note }
func (e *unavailableError) Is(target error) bool { return target == ErrUnavailable }

type job struct {
	f        func() error
	done     chan error
	finished bool
}

// Store is the token store; its methods are safe for concurrent use.
//
// Every backend call goes through one worker goroutine, in the order the
// calls were made, so a slow Set can never land after a later Delete. A call
// that does not return within Timeout is abandoned: the store is "stuck"
// until that call returns, and meanwhile reads fail fast (writes are still
// queued, in order, without waiting). A keyring that failed outright is
// remembered ("down") until Retry, so a locked or missing keyring is asked
// once, not on every poll.
type Store struct {
	// Timeout bounds the wait for one backend call (DefaultTimeout); tests
	// shorten it. Set it before the store is used.
	Timeout time.Duration

	b       Backend
	mu      sync.Mutex
	mem     map[string]entry
	gen     map[string]int // bumped by Set and Delete, so a slow read never overwrites them
	down    *reason        // the keyring failed; nil when it works or is unknown
	stuck   bool           // a call timed out and has not returned
	queue   []*job
	running bool // the worker goroutine exists
}

// NewStore returns a store over b.
func NewStore(b Backend) *Store {
	return &Store{Timeout: DefaultTimeout, b: b, mem: map[string]entry{}, gen: map[string]int{}}
}

// Key is the keyring account name of a token.
func Key(kind, origin string) string { return kind + " " + origin }

type timedOut struct{}

func (timedOut) Error() string { return "the keyring did not answer" }

// work runs the queued calls one at a time and exits when the queue is empty.
func (s *Store) work() {
	for {
		s.mu.Lock()
		if len(s.queue) == 0 {
			s.running = false
			s.mu.Unlock()
			return
		}
		j := s.queue[0]
		s.queue = s.queue[1:]
		s.mu.Unlock()

		err := j.f()

		s.mu.Lock()
		j.finished = true
		s.stuck = false // the call that blocked has returned
		s.mu.Unlock()
		j.done <- err
	}
}

// enqueue adds f to the queue. Callers hold no lock.
func (s *Store) enqueue(f func() error) *job {
	j := &job{f: f, done: make(chan error, 1)}
	s.mu.Lock()
	s.queue = append(s.queue, j)
	if !s.running {
		s.running = true
		go s.work()
	}
	s.mu.Unlock()
	return j
}

// call queues f and waits up to Timeout. While the store is stuck it fails
// at once without queueing.
func (s *Store) call(f func() error) error {
	s.mu.Lock()
	if s.stuck {
		s.mu.Unlock()
		return timedOut{}
	}
	s.mu.Unlock()
	j := s.enqueue(f)
	timer := time.NewTimer(s.Timeout)
	defer timer.Stop()
	select {
	case err := <-j.done:
		return err
	case <-timer.C:
		s.mu.Lock()
		if !j.finished {
			s.stuck = true
		}
		s.mu.Unlock()
		return timedOut{}
	}
}

// later queues f behind the pending calls without waiting for it.
func (s *Store) later(f func() error) { s.enqueue(f) }

func (s *Store) state() (down *reason, stuck bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.down, s.stuck
}

// fail remembers that the keyring is down, unless err is about one token only
// (too big for the keyring) or the keyring merely did not answer in time.
func (s *Store) fail(err error, secrets ...string) reason {
	r := reasonOf(err, secrets...)
	if !r.timeout && !errors.Is(err, keyring.ErrSetDataTooBig) {
		s.mu.Lock()
		s.down = &r
		s.mu.Unlock()
	}
	return r
}

// Set stores a token: in the keyring, or in memory for the session when the
// keyring fails, is known to be down or does not answer. The returned Storage
// says which. Set never fails. When it falls back, an older keyring entry of
// the same account is removed in the background, so a stale token cannot
// come back after a restart.
func (s *Store) Set(kind, origin, secret string) (Storage, error) {
	key := Key(kind, origin)
	s.mu.Lock()
	s.gen[key]++
	s.mu.Unlock()
	dropOld := func() { s.later(func() error { return s.b.Delete(Service, key) }) }

	e := entry{st: found, secret: secret, where: whereSession}
	down, stuck := s.state()
	switch {
	case down != nil:
		e.note = down.note("the token is kept until the app closes.")
	case stuck:
		e.note = reason{timeout: true}.note("the token is kept until the app closes.")
		dropOld()
	default:
		err := s.call(func() error { return s.b.Set(Service, key, secret) })
		if err == nil {
			e.where = whereKeyring
			break
		}
		r := s.fail(err, secret)
		e.note = r.note("the token is kept until the app closes.")
		if r.timeout {
			dropOld() // queued behind the abandoned Set
		}
	}
	s.mu.Lock()
	s.mem[key] = e
	s.mu.Unlock()
	return Storage{Where: e.where, Note: e.note}, nil
}

// cached answers from memory or from the remembered failure; ok is false when
// the keyring has to be asked.
func (s *Store) cached(key string) (string, Storage, error, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if e, ok := s.mem[key]; ok {
		if e.st == found {
			return e.secret, Storage{Where: e.where, Note: e.note}, nil, true
		}
		return "", Storage{}, ErrNotFound, true
	}
	if s.down != nil {
		return "", Storage{Where: whereSession, Note: s.down.note("saved tokens cannot be read.")}, ErrUnavailable, true
	}
	return "", Storage{}, nil, false
}

// Get returns the token. The first answer of the keyring for an account (a
// token or none) is kept for the session, and a failure is remembered until
// Retry, so an unlock prompt appears at most once. ErrNotFound means there is
// no token; ErrUnavailable that the keyring could not be read (Storage.Note
// says why).
func (s *Store) Get(kind, origin string) (string, Storage, error) {
	key := Key(kind, origin)
	if v, st, err, ok := s.cached(key); ok {
		return v, st, err
	}
	s.mu.Lock()
	gen := s.gen[key]
	stuck := s.stuck
	s.mu.Unlock()
	if stuck {
		return "", Storage{Where: whereSession, Note: reason{timeout: true}.note("saved tokens cannot be read.")}, ErrUnavailable
	}

	var e entry
	asked := false
	err := s.call(func() error {
		// An earlier queued call may have answered for this key already.
		if _, _, _, ok := s.cached(key); ok {
			return nil
		}
		asked = true
		secret, err := s.b.Get(Service, key)
		switch {
		case err == nil:
			e = entry{st: found, secret: secret, where: whereKeyring}
		case errors.Is(err, ErrNotFound):
			e = entry{st: missing}
		default:
			// Remembered here too: when the call was abandoned (stuck) and
			// fails later, the caller has gone and would never see it.
			s.fail(err)
			return err
		}
		// Stored here, in queue order, so the next queued Get of the key finds it.
		s.mu.Lock()
		if s.gen[key] == gen {
			s.mem[key] = e
		}
		s.mu.Unlock()
		return nil
	})
	if err != nil {
		r := s.fail(err)
		return "", Storage{Where: whereSession, Note: r.note("saved tokens cannot be read.")}, ErrUnavailable
	}
	if !asked {
		if v, st, err, ok := s.cached(key); ok {
			return v, st, err
		}
		return "", Storage{}, ErrNotFound // cleared by a Delete meanwhile
	}
	if e.st == found {
		return e.secret, Storage{Where: e.where}, nil
	}
	return "", Storage{}, ErrNotFound
}

// Delete removes a token from memory and from the keyring. It returns nil
// when the token is gone, and an error that Is ErrUnavailable (its text is the
// note) when the keyring could not be asked or did not confirm: the
// memory copy is gone anyway, and a removal that could not be sent in time is
// queued behind the calls already waiting.
func (s *Store) Delete(kind, origin string) error {
	key := Key(kind, origin)
	s.mu.Lock()
	s.gen[key]++
	old, had := s.mem[key]
	delete(s.mem, key)
	s.mu.Unlock()
	sessionOnly := had && old.st == found && old.where == whereSession
	drop := func() error { return s.b.Delete(Service, key) }

	down, stuck := s.state()
	switch {
	case down != nil:
		if sessionOnly {
			return nil
		}
		return &unavailableError{down.note("the saved token could not be removed from it.")}
	case stuck:
		s.later(drop)
		if sessionOnly {
			return nil
		}
		return &unavailableError{reason{timeout: true}.note("the saved token could not be removed from it.")}
	}
	err := s.call(drop)
	if err == nil || errors.Is(err, ErrNotFound) {
		s.mu.Lock()
		s.mem[key] = entry{st: missing}
		s.mu.Unlock()
		return nil
	}
	r := s.fail(err) // a timed-out drop stays queued and still runs
	if sessionOnly {
		return nil
	}
	return &unavailableError{r.note("the saved token could not be removed from it.")}
}

// Retry forgets a remembered keyring failure, so the next call asks again.
// Tokens kept in memory stay.
func (s *Store) Retry() {
	s.mu.Lock()
	s.down = nil
	s.mu.Unlock()
}
