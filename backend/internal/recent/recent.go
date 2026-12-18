// Package recent persists the list of recently opened repositories (and the
// app's config folder name) in the OS config dir, cross-platform.
package recent

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

const maxRecent = 15

// ConfigDirName is the app's folder in the OS config dir; legacyConfigDirName
// is where builds before the Consen - Scribble rename kept their data.
const (
	ConfigDirName       = "consen-scribble"
	legacyConfigDirName = "gitext"
)

// ConfigFile returns <OS config dir>/<dirName>/<name>, or "" if the OS has none.
func ConfigFile(dirName, name string) string {
	dir, err := os.UserConfigDir() // %AppData%, ~/Library/Application Support, ~/.config
	if err != nil {
		return ""
	}
	return filepath.Join(dir, dirName, name)
}

func recentFile() string { return ConfigFile(ConfigDirName, "recent.json") }

// Load reads the recent list. Until the first write in the new folder it
// falls back to the legacy one, so the list survives the rename (Add
// then saves it in the new folder).
func Load() []string {
	f := recentFile()
	if f == "" {
		return nil
	}
	data, err := os.ReadFile(f)
	if errors.Is(err, os.ErrNotExist) {
		data, err = os.ReadFile(ConfigFile(legacyConfigDirName, "recent.json"))
	}
	if err != nil {
		return []string{}
	}
	var list []string
	if json.Unmarshal(data, &list) != nil {
		return []string{}
	}
	return list
}

// Add moves root to the front of the recent list (capped at maxRecent).
func Add(root string) {
	list := []string{root}
	for _, p := range Load() {
		if p != root && len(list) < maxRecent {
			list = append(list, p)
		}
	}
	save(list)
}

// Remove drops root from the recent list.
func Remove(root string) {
	list := []string{}
	for _, p := range Load() {
		if p != root {
			list = append(list, p)
		}
	}
	save(list)
}

func save(list []string) {
	f := recentFile()
	if f == "" {
		return
	}
	_ = os.MkdirAll(filepath.Dir(f), 0o755)
	data, _ := json.MarshalIndent(list, "", "  ")
	_ = os.WriteFile(f, data, 0o644)
}
