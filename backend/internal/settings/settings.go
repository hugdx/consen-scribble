// Package settings persists the user's settings as one JSON file in the OS
// config dir, next to recent.json. The file has a schema version, is written
// atomically, never silently destroyed (a damaged file is moved aside) and is
// read-only when a newer version of the app wrote it.
package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync"

	"consen-scribble/internal/recent"
)

// Version is the schema version this build reads and writes.
const Version = 1

var (
	ErrNewerVersion = errors.New("settings were written by a newer version of Consen - Scribble; changes are not saved")
	ErrNoConfigDir  = errors.New("no user config directory; settings are not saved")
)

// Script is a user-defined script (see the scripts package).
type Script struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Enabled   bool   `json:"enabled"`
	Command   string `json:"command"`
	Arguments string `json:"arguments"`
	Shell     bool   `json:"shell"`
	Mode      string `json:"mode"`
	Event     string `json:"event"`
	InMenu    bool   `json:"inMenu"`
	InGrid    bool   `json:"inGrid"`
	Hotkey    string `json:"hotkey"`
	Confirm   bool   `json:"confirm"`
}

// File is the on-disk document. Values is opaque to Go.
type File struct {
	Version      int                        `json:"version"`
	Values       map[string]json.RawMessage `json:"values"`
	Scripts      []Script                   `json:"scripts"`
	Dashboard    Dashboard                  `json:"dashboard"`
	Integrations Integrations               `json:"integrations"`
	Terminal     TerminalPrefs              `json:"terminal"`
	Updates      UpdatePrefs                `json:"updates"`
}

// LoadResult is what Load reports.
type LoadResult struct {
	File     File
	Exists   bool
	ReadOnly bool
	Warning  string
}

// Store reads and writes one settings file. All methods are safe for
// concurrent use.
type Store struct {
	path string
	mu   sync.Mutex
}

// DefaultPath is <OS config dir>/consen-scribble/settings.json, or "".
func DefaultPath() string { return recent.ConfigFile(recent.ConfigDirName, "settings.json") }

func NewStore(path string) *Store { return &Store{path: path} }

func (s *Store) Path() string { return s.path }

func defaults() File {
	return File{
		Version:      Version,
		Values:       map[string]json.RawMessage{},
		Scripts:      []Script{},
		Dashboard:    Dashboard{Categories: []Category{}, Pinned: []string{}},
		Integrations: Integrations{Avatars: Avatars{Provider: "off"}, Servers: []HostServer{}, Accounts: []HostAccount{}, RevisionLinks: []LinkRule{}},
		Terminal:     TerminalPrefs{Args: []string{}},
		Updates:      UpdatePrefs{Mode: "ask"},
	}
}

// normalize fills nil maps and slices and applies the migration hook.
func normalize(f *File) {
	if f.Version == 0 {
		f.Version = 1
	}
	migrate(f)
	if f.Values == nil {
		f.Values = map[string]json.RawMessage{}
	}
	if f.Scripts == nil {
		f.Scripts = []Script{}
	}
	if f.Dashboard.Categories == nil {
		f.Dashboard.Categories = []Category{}
	}
	if f.Dashboard.Pinned == nil {
		f.Dashboard.Pinned = []string{}
	}
	normalizeIntegrations(&f.Integrations)
	normalizeTerminal(&f.Terminal)
	normalizeUpdates(&f.Updates)
	for i := range f.Dashboard.Categories {
		if f.Dashboard.Categories[i].Repos == nil {
			f.Dashboard.Categories[i].Repos = []string{}
		}
	}
}

// migrate upgrades an older schema in place. There are no steps yet.
func migrate(f *File) {}

type readState int

const (
	stateMissing readState = iota
	stateOK
	stateCorrupt
)

// read parses the file without side effects.
func (s *Store) read() (File, readState, error) {
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return defaults(), stateMissing, nil
	}
	if err != nil {
		return defaults(), stateMissing, err
	}
	var head struct {
		Version int `json:"version"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return defaults(), stateCorrupt, err
	}
	if head.Version > Version {
		// Written by a newer version: never damaged, never rewritten.
		var full File
		if json.Unmarshal(data, &full) == nil {
			normalize(&full)
			full.Version = head.Version
			return full, stateOK, nil
		}
		f := defaults()
		f.Version = head.Version
		var body struct {
			Values map[string]json.RawMessage `json:"values"`
		}
		if json.Unmarshal(data, &body) == nil && body.Values != nil {
			f.Values = body.Values
		}
		return f, stateOK, nil
	}
	var f File
	if err := json.Unmarshal(data, &f); err != nil {
		return defaults(), stateCorrupt, err
	}
	normalize(&f)
	return f, stateOK, nil
}

// Peek parses the file without ever renaming or writing it. A missing file or
// an empty path gives the defaults; a damaged file gives the defaults and an
// error; a newer file gives its content.
func (s *Store) Peek() (File, error) {
	if s.path == "" {
		return defaults(), nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	f, st, err := s.read()
	if st == stateCorrupt {
		return defaults(), fmt.Errorf("settings file %s is damaged: %w", s.path, err)
	}
	if err != nil {
		return defaults(), err
	}
	return f, nil
}

// Load reads the file. A damaged file is moved aside and the defaults are
// returned with a warning. Only the app's LoadSettings should call this.
func (s *Store) Load() (LoadResult, error) {
	if s.path == "" {
		return LoadResult{File: defaults()}, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	f, st, err := s.read()
	switch {
	case st == stateCorrupt:
		dest, merr := moveAside(s.path)
		if merr != nil {
			return LoadResult{}, fmt.Errorf("settings file %s is damaged and could not be moved aside: %w", s.path, merr)
		}
		return LoadResult{File: defaults(), Warning: damagedWarning(dest)}, nil
	case err != nil:
		return LoadResult{}, err
	case st == stateMissing:
		return LoadResult{File: f}, nil
	}
	res := LoadResult{File: f, Exists: true, ReadOnly: f.Version > Version}
	if res.ReadOnly {
		res.Warning = ErrNewerVersion.Error()
	}
	return res, nil
}

// update re-reads the file under the lock, lets fn change one section, and
// writes it back.
func (s *Store) update(fn func(*File) error) error {
	if s.path == "" {
		return ErrNoConfigDir
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	f, st, err := s.read()
	switch {
	case st == stateCorrupt:
		if _, merr := moveAside(s.path); merr != nil {
			return fmt.Errorf("settings file %s is damaged and could not be moved aside: %w", s.path, merr)
		}
	case err != nil:
		return err
	case f.Version > Version:
		return ErrNewerVersion
	}
	if err := fn(&f); err != nil {
		return err
	}
	f.Version = Version
	data, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	return WriteAtomic(s.path, append(data, '\n'), 0o600)
}

// SaveValues replaces the values section.
func (s *Store) SaveValues(v map[string]json.RawMessage) error {
	return s.update(func(f *File) error {
		if v == nil {
			v = map[string]json.RawMessage{}
		}
		f.Values = v
		return nil
	})
}

// SaveScripts replaces the scripts section. Validation happens in the App.
func (s *Store) SaveScripts(list []Script) error {
	return s.update(func(f *File) error {
		if list == nil {
			list = []Script{}
		}
		f.Scripts = list
		return nil
	})
}

// SaveDashboard validates and replaces the dashboard section.
func (s *Store) SaveDashboard(d Dashboard) error {
	clean, err := ValidateDashboard(d)
	if err != nil {
		return err
	}
	return s.update(func(f *File) error {
		f.Dashboard = clean
		return nil
	})
}
