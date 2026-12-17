package buildserver

import (
	"context"
	"sync"
	"time"
)

const maxKeys = 8

// StatusPage is what the UI gets for the visible commits.
type StatusPage struct {
	Statuses map[string]Status `json:"statuses"`
	Running  bool              `json:"running"` // some returned status is running or pending
	Fetched  int64             `json:"fetched"` // Unix seconds of the list the page comes from
}

// Service caches each key's Recent list for TTL. A forced refresh is honoured
// only when the cached list is at least MinRefresh old. Errors are cached for
// the TTL too, so a broken server is not asked again on every scroll.
type Service struct {
	TTL, MinRefresh time.Duration
	Now             func() time.Time

	mu       sync.Mutex
	entries  map[string]*entry
	order    []string // keys, oldest first
	inflight map[string]*call
	gen      int // bumped by Reset
}

type entry struct {
	builds    []Build
	err       error
	fetchedAt time.Time
}

type call struct {
	done chan struct{}
}

// NewService returns a Service with a 60 s cache and a 10 s refresh floor.
func NewService() *Service {
	return &Service{TTL: 60 * time.Second, MinRefresh: 10 * time.Second, Now: time.Now}
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// Statuses returns the status of each requested hash that has builds.
func (s *Service) Statuses(ctx context.Context, key string, p Provider, hashes []string, force bool) (StatusPage, error) {
	e, err := s.entryFor(ctx, key, p, force)
	if err != nil {
		return StatusPage{Statuses: map[string]Status{}}, err
	}
	page := StatusPage{Statuses: StatusesFrom(e.builds, hashes), Fetched: e.fetchedAt.Unix()}
	for _, st := range page.Statuses {
		if st.State == Running || st.State == Pending {
			page.Running = true
		}
	}
	return page, nil
}

func (s *Service) entryFor(ctx context.Context, key string, p Provider, force bool) (entry, error) {
	for {
		s.mu.Lock()
		if s.entries == nil {
			s.entries, s.inflight = map[string]*entry{}, map[string]*call{}
		}
		if e, ok := s.entries[key]; ok {
			age := s.now().Sub(e.fetchedAt)
			if age < s.TTL && !(force && age >= s.MinRefresh) {
				cp := *e
				s.mu.Unlock()
				return cp, cp.err
			}
		}
		if c, ok := s.inflight[key]; ok {
			s.mu.Unlock()
			select {
			case <-c.done:
				continue // read the stored entry, or fetch again if the fetcher was cancelled
			case <-ctx.Done():
				return entry{}, ctx.Err()
			}
		}
		c := &call{done: make(chan struct{})}
		s.inflight[key] = c
		gen := s.gen
		s.mu.Unlock()

		builds, err := p.Recent(ctx)
		if len(builds) > RecentLimit {
			builds = builds[:RecentLimit]
		}

		s.mu.Lock()
		delete(s.inflight, key)
		if err != nil && ctx.Err() != nil {
			// A cancelled lookup says nothing about the server; do not cache it.
			s.mu.Unlock()
			close(c.done)
			return entry{}, err
		}
		e := &entry{builds: builds, err: err, fetchedAt: s.now()}
		if gen == s.gen {
			s.store(key, e)
		}
		cp := *e
		s.mu.Unlock()
		close(c.done)
		if err != nil {
			return entry{}, err
		}
		return cp, nil
	}
}

// store keeps at most maxKeys entries, dropping the oldest key. s.mu is held.
func (s *Service) store(key string, e *entry) {
	if _, ok := s.entries[key]; !ok {
		s.order = append(s.order, key)
		for len(s.order) > maxKeys {
			delete(s.entries, s.order[0])
			s.order = s.order[1:]
		}
	}
	s.entries[key] = e
}

// Gate runs the status lookup only when enabled. resolve and build are not
// called at all when enabled is false.
func Gate(ctx context.Context, s *Service, enabled bool,
	resolve func() (Spec, error), build func(Spec) (Provider, error),
	hashes []string, force bool) (StatusPage, error) {
	empty := StatusPage{Statuses: map[string]Status{}}
	if !enabled {
		return empty, nil
	}
	spec, err := resolve()
	if err != nil {
		return empty, err
	}
	if spec.Type == "none" || spec.Type == "" {
		return empty, nil
	}
	p, err := build(spec)
	if err != nil {
		return empty, err
	}
	return s.Statuses(ctx, spec.Key(), p, hashes, force)
}

// Reset drops every cached list, for example after a token changed. A lookup
// already running does not store its (older) answer.
func (s *Service) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.entries, s.order = map[string]*entry{}, nil
	if s.inflight == nil {
		s.inflight = map[string]*call{}
	}
	s.gen++
}
