package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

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
	return RepoLoad{Values: f.Values, ReadOnly: f.Version > Version}, nil
}

// SaveRepo writes the overrides; an empty map removes the file.
func SaveRepo(commonDir string, v map[string]json.RawMessage) error {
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
	if len(v) == 0 {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	data, err := json.MarshalIndent(repoFile{Version: Version, Values: v}, "", "  ")
	if err != nil {
		return err
	}
	return WriteAtomic(path, append(data, '\n'), 0o644)
}
