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
	found       state = iota // secret holds the token
	missing                  // the keyring has none
	unavailable              // the keyring could not be read
)

type entry struct {
	st     state
	secret string
	where  string
	note   string
}

// Store is the token store. All methods are safe for concurrent use. Backend
// calls run outside the mutex and under Timeout, so a stuck keyring never
// blocks lookups of other accounts.
type Store struct {
	// Timeout bounds one backend call (DefaultTimeout); tests shorten it.
	Timeout time.Duration

	b   Backend
	mu  sync.Mutex
	mem map[string]entry
	gen map[string]int // bumped by Set and Delete, so a slow read never overwrites them
}

// NewStore returns a store over b.
func NewStore(b Backend) *Store {
	return &Store{Timeout: DefaultTimeout, b: b, mem: map[string]entry{}, gen: map[string]int{}}
}

// Key is the keyring account name of a token.
func Key(kind, origin string) string { return kind + " " + origin }

type timedOut struct{}

func (timedOut) Error() string { return "the keyring did not answer" }

// call runs f in a goroutine and gives up after Timeout. A call that is still
// running when the timeout expires is abandoned (its result is dropped).
func (s *Store) call(f func() error) error {
	done := make(chan error, 1)
	go func() { done <- f() }()
	timer := time.NewTimer(s.Timeout)
	defer timer.Stop()
	select {
	case err := <-done:
		return err
	case <-timer.C:
		return timedOut{}
	}
}

// note words a keyring failure for the UI. The text of err is redacted with
// the secrets involved and cut to one short line.
func note(err error, consequence string, secrets ...string) string {
	if errors.As(err, new(timedOut)) {
		return "The system keyring did not answer; " + consequence
	}
	msg := strings.Join(strings.Fields(netclient.Redact(err.Error(), secrets...)), " ")
	if r := []rune(msg); len(r) > 200 {
		msg = string(r[:200]) + "…"
	}
	return "The system keyring is not available (" + msg + "); " + consequence
}

// Set stores a token: in the keyring, or in memory for the session when the
// keyring fails. The returned Storage says which.
func (s *Store) Set(kind, origin, secret string) (Storage, error) {
	key := Key(kind, origin)
	s.mu.Lock()
	s.gen[key]++
	s.mu.Unlock()

	err := s.call(func() error { return s.b.Set(Service, key, secret) })
	e := entry{st: found, secret: secret, where: whereKeyring}
	if err != nil {
		e.where = whereSession
		e.note = note(err, "the token is kept until the app closes.", secret)
	}
	s.mu.Lock()
	s.mem[key] = e
	s.mu.Unlock()
	return Storage{Where: e.where, Note: e.note}, nil
}

// Get returns the token. The first answer of the keyring for an account (a
// token, none, or a failure) is kept for the session, so an unlock prompt
// appears at most once; Set, Delete and (for failures) Retry forget it.
// ErrNotFound means there is no token; ErrUnavailable that the keyring could
// not be read (Storage.Note says why).
func (s *Store) Get(kind, origin string) (string, Storage, error) {
	key := Key(kind, origin)
	s.mu.Lock()
	if e, ok := s.mem[key]; ok {
		s.mu.Unlock()
		return result(e)
	}
	gen := s.gen[key]
	s.mu.Unlock()

	var secret string
	err := s.call(func() (err error) { secret, err = s.b.Get(Service, key); return })
	var e entry
	switch {
	case err == nil:
		e = entry{st: found, secret: secret, where: whereKeyring}
	case errors.Is(err, ErrNotFound):
		e = entry{st: missing}
	default:
		e = entry{st: unavailable, where: whereSession, note: note(err, "saved tokens cannot be read.")}
	}
	s.mu.Lock()
	if s.gen[key] == gen {
		s.mem[key] = e
	}
	s.mu.Unlock()
	return result(e)
}

func result(e entry) (string, Storage, error) {
	switch e.st {
	case found:
		return e.secret, Storage{Where: e.where, Note: e.note}, nil
	case missing:
		return "", Storage{}, ErrNotFound
	}
	return "", Storage{Where: e.where, Note: e.note}, ErrUnavailable
}

// Delete removes a token from memory and from the keyring. A token that never
// left memory is removed even when the keyring is unavailable.
func (s *Store) Delete(kind, origin string) error {
	key := Key(kind, origin)
	s.mu.Lock()
	s.gen[key]++
	old, had := s.mem[key]
	delete(s.mem, key)
	s.mu.Unlock()

	err := s.call(func() error { return s.b.Delete(Service, key) })
	if err == nil || errors.Is(err, ErrNotFound) || (had && old.st == found && old.where == whereSession) {
		return nil
	}
	return errors.New(note(err, "the token could not be removed from it."))
}

// Retry forgets cached keyring failures, so the next Get asks again. Tokens
// kept in memory stay.
func (s *Store) Retry() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, e := range s.mem {
		if e.st == unavailable {
			delete(s.mem, k)
		}
	}
}
