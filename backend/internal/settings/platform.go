package settings

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

// TerminalPrefs chooses the shell the Console runs. An empty Shell means the
// OS default; Args are passed to it one by one, never through a shell string.
type TerminalPrefs struct {
	Shell string   `json:"shell"`
	Args  []string `json:"args"`
}

// UpdatePrefs holds the update check state. Mode is ask, on or off; LastCheck
// is the unix time of the last successful check (0 = never); Skipped is the
// version the user chose to skip.
type UpdatePrefs struct {
	Mode      string `json:"mode"`
	LastCheck int64  `json:"lastCheck"`
	Skipped   string `json:"skipped"`
}

const (
	maxShellPath    = 1024
	maxShellArgs    = 16
	maxShellArg     = 512
	maxSkippedRunes = 64
)

func normalizeTerminal(t *TerminalPrefs) {
	if t.Args == nil {
		t.Args = []string{}
	}
}

// normalizeUpdates is for reads: an unknown mode (a hand-edited file) becomes
// ask, so later saves are not blocked by it.
func normalizeUpdates(u *UpdatePrefs) {
	switch u.Mode {
	case "ask", "on", "off":
	default:
		u.Mode = "ask"
	}
}

// ValidateTerminal returns the cleaned value or the first error.
func ValidateTerminal(t TerminalPrefs) (TerminalPrefs, error) {
	shell := strings.TrimSpace(t.Shell)
	if shell != "" {
		if len(shell) > maxShellPath {
			return TerminalPrefs{}, errors.New("terminal shell path is too long")
		}
		if strings.IndexFunc(shell, unicode.IsControl) >= 0 {
			return TerminalPrefs{}, errors.New("terminal shell contains a control character")
		}
		if !filepath.IsAbs(shell) {
			return TerminalPrefs{}, errors.New("terminal shell must be an absolute path")
		}
	}
	if len(t.Args) > maxShellArgs {
		return TerminalPrefs{}, fmt.Errorf("at most %d shell arguments", maxShellArgs)
	}
	args := make([]string, 0, len(t.Args))
	for i, a := range t.Args {
		if len(a) > maxShellArg || strings.IndexFunc(a, unicode.IsControl) >= 0 || !utf8.ValidString(a) {
			return TerminalPrefs{}, fmt.Errorf("shell argument %d is invalid", i+1)
		}
		args = append(args, a)
	}
	return TerminalPrefs{Shell: shell, Args: args}, nil
}

func validateUpdates(u UpdatePrefs) error {
	switch u.Mode {
	case "ask", "on", "off":
	default:
		return errors.New("update mode must be ask, on or off")
	}
	if utf8.RuneCountInString(u.Skipped) > maxSkippedRunes {
		return errors.New("skipped version is too long")
	}
	if strings.IndexFunc(u.Skipped, unicode.IsControl) >= 0 {
		return errors.New("skipped version contains a control character")
	}
	return nil
}

// SaveTerminal validates and replaces the terminal section.
func (s *Store) SaveTerminal(t TerminalPrefs) error {
	clean, err := ValidateTerminal(t)
	if err != nil {
		return err
	}
	return s.update(func(f *File) error {
		f.Terminal = clean
		return nil
	})
}

// SaveUpdates lets fn change the updates section under the store's lock. The
// result is normalised and validated; on an error nothing is written.
func (s *Store) SaveUpdates(fn func(*UpdatePrefs) error) error {
	return s.update(func(f *File) error {
		u := f.Updates
		if err := fn(&u); err != nil {
			return err
		}
		if u.Mode == "" {
			u.Mode = "ask"
		}
		if err := validateUpdates(u); err != nil {
			return err
		}
		f.Updates = u
		return nil
	})
}
