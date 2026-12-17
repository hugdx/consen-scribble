package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// repoMu serializes repository file access (moveAside must not race).
var repoMu sync.Mutex

// RepoFileName is the per-repository settings file in the common git dir.
const RepoFileName = "consen.json"

// RepoLoad is the per-repository override file as read.
type RepoLoad struct {
	Values   map[string]json.RawMessage
	ReadOnly bool
	Warning  string
}

type repoFile struct {
	Version int                        `json:"version"`
	Values  map[string]json.RawMessage `json:"values"`
	// Integrations is nil when nothing is configured (the key is omitted).
	Integrations *RepoIntegrations `json:"integrations,omitempty"`
}

// readRepo parses the file; corrupt reports invalid JSON.
func readRepo(path string) (f repoFile, exists, corrupt bool, err error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return repoFile{Version: Version, Values: map[string]json.RawMessage{}}, false, false, nil
	}
	if err != nil {
		return f, false, false, err
	}
	var head struct {
		Version int `json:"version"`
	}
	if json.Unmarshal(data, &head) != nil {
		return repoFile{Version: Version, Values: map[string]json.RawMessage{}}, true, true, nil
	}
	if head.Version > Version {
		f = repoFile{Version: head.Version, Values: map[string]json.RawMessage{}}
		var body struct {
			Values map[string]json.RawMessage `json:"values"`
		}
		if json.Unmarshal(data, &body) == nil && body.Values != nil {
			f.Values = body.Values
		}
		// The integrations are kept when they parse, ignored when they do not.
		var ib struct {
			Integrations *RepoIntegrations `json:"integrations"`
		}
		if json.Unmarshal(data, &ib) == nil {
			f.Integrations = ib.Integrations
		}
		return f, true, false, nil
	}
	if json.Unmarshal(data, &f) != nil {
		return repoFile{Version: Version, Values: map[string]json.RawMessage{}}, true, true, nil
	}
	if f.Version == 0 {
		f.Version = 1
	}
	if f.Values == nil {
		f.Values = map[string]json.RawMessage{}
	}
	return f, true, false, nil
}

// LoadRepo reads <commonDir>/consen.json. A damaged file is moved aside with
// a warning; a newer one is read-only.
func LoadRepo(commonDir string) (RepoLoad, error) {
	repoMu.Lock()
	defer repoMu.Unlock()
	path := filepath.Join(commonDir, RepoFileName)
	f, _, corrupt, err := readRepo(path)
	if err != nil {
		return RepoLoad{}, err
	}
	if corrupt {
		dest, merr := moveAside(path)
		if merr != nil {
			return RepoLoad{}, fmt.Errorf("%s is damaged and could not be moved aside: %w", path, merr)
		}
		return RepoLoad{Values: map[string]json.RawMessage{}, Warning: "The repository settings file could not be read and was moved to " + dest + "; defaults are used."}, nil
	}
	res := RepoLoad{Values: f.Values, ReadOnly: f.Version > Version}
	if res.ReadOnly {
		res.Warning = ErrNewerVersion.Error()
	}
	return res, nil
}

// LoadRepoIntegrations reads the integrations section of <commonDir>/consen.json.
// A damaged file is moved aside with a warning; a newer one is read-only.
func LoadRepoIntegrations(commonDir string) (RepoIntegrationsLoad, error) {
	repoMu.Lock()
	defer repoMu.Unlock()
	path := filepath.Join(commonDir, RepoFileName)
	f, _, corrupt, err := readRepo(path)
	if err != nil {
		return RepoIntegrationsLoad{}, err
	}
	res := RepoIntegrationsLoad{}
	if corrupt {
		dest, merr := moveAside(path)
		if merr != nil {
			return RepoIntegrationsLoad{}, fmt.Errorf("%s is damaged and could not be moved aside: %w", path, merr)
		}
		res.Warning = "The repository settings file could not be read and was moved to " + dest + "; defaults are used."
	} else if f.Integrations != nil {
		res.Integrations = *f.Integrations
	}
	normalizeRepoIntegrations(&res.Integrations)
	if !corrupt && f.Version > Version {
		res.ReadOnly = true
		res.Warning = ErrNewerVersion.Error()
	}
	return res, nil
}

// SaveRepo writes the value overrides and keeps the stored integrations. The
// file is removed only when the values and the integrations are both empty.
func SaveRepo(commonDir string, v map[string]json.RawMessage) error {
	return writeRepo(commonDir, func(f *repoFile) { f.Values = v })
}

// SaveRepoIntegrations writes the integrations section and keeps the stored
// values. Validation is the caller's job.
func SaveRepoIntegrations(commonDir string, ri RepoIntegrations) error {
	return writeRepo(commonDir, func(f *repoFile) {
		if ri.isEmpty() {
			f.Integrations = nil
			return
		}
		normalizeRepoIntegrations(&ri)
		f.Integrations = &ri
	})
}

// writeRepo re-reads the file under the lock, lets change edit one section and
// writes it back.
func writeRepo(commonDir string, change func(*repoFile)) error {
	repoMu.Lock()
	defer repoMu.Unlock()
	path := filepath.Join(commonDir, RepoFileName)
	f, _, corrupt, err := readRepo(path)
	if err != nil {
		return err
	}
	if !corrupt && f.Version > Version {
		return ErrNewerVersion
	}
	if corrupt {
		if _, merr := moveAside(path); merr != nil {
			return fmt.Errorf("%s is damaged and could not be moved aside: %w", path, merr)
		}
	}
	change(&f)
	if f.Integrations != nil && f.Integrations.isEmpty() {
		f.Integrations = nil
	}
	if len(f.Values) == 0 && f.Integrations == nil {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	if f.Values == nil {
		f.Values = map[string]json.RawMessage{}
	}
	f.Version = Version
	data, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	return WriteAtomic(path, append(data, '\n'), 0o644)
}

// PeekRepoIntegrations reads the integrations section like
// LoadRepoIntegrations but never touches the file: a damaged file gives the
// defaults and leaves it where it is. Reads that only display or match use it.
func PeekRepoIntegrations(commonDir string) RepoIntegrations {
	repoMu.Lock()
	defer repoMu.Unlock()
	var ri RepoIntegrations
	f, _, corrupt, err := readRepo(filepath.Join(commonDir, RepoFileName))
	if err == nil && !corrupt && f.Integrations != nil {
		ri = *f.Integrations
	}
	normalizeRepoIntegrations(&ri)
	return ri
}
