package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"consen-scribble/internal/askpass"
	"consen-scribble/internal/git"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// App is bound to the frontend. Repository-level bindings live here; feature
// bindings live in app_history.go, app_worktree.go, app_branches.go, app_remote.go.
type App struct {
	ctx context.Context

	mu   sync.RWMutex
	root string // absolute path of the open repository, "" if none

	askpass     *askpass.Server       // nil if the server failed to start
	passCache   *askpass.SessionCache // remembered SSH passphrases (memory only)
	askpassDown atomic.Bool           // set once shutdown starts; silences askpass UI events
}

var errNoRepo = errors.New("no repository is open")

func NewApp() *App { return &App{} }

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	a.startAskpass()
}

// repo returns a Runner bound to the open repository.
func (a *App) repo() (*git.Runner, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.root == "" {
		return nil, errNoRepo
	}
	return &git.Runner{Dir: a.root}, nil
}

// GitVersion returns `git --version`, or an error if git is not installed.
func (a *App) GitVersion() (string, error) {
	return (&git.Runner{}).Version(a.ctx)
}

// OpenRepository opens the repository containing path and returns its root.
func (a *App) OpenRepository(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	// Without this check git fails with a confusing
	// "fork/exec /usr/bin/git: no such file or directory".
	if st, err := os.Stat(abs); err != nil || !st.IsDir() {
		return "", fmt.Errorf("folder not found: %s", abs)
	}
	root, err := (&git.Runner{Dir: abs}).TopLevel(a.ctx)
	if err != nil {
		return "", err
	}
	root = filepath.Clean(root) // git prints '/' separators on Windows
	a.mu.Lock()
	a.root = root
	a.mu.Unlock()
	addRecent(root)
	runtime.WindowSetTitle(a.ctx, filepath.Base(root)+" — "+appName)
	return root, nil
}

// InitRepository runs `git init` in path and opens it.
func (a *App) InitRepository(path string) (string, error) {
	if err := os.MkdirAll(path, 0o755); err != nil {
		return "", err
	}
	if _, err := (&git.Runner{Dir: path}).Run(a.ctx, nil, "init"); err != nil {
		return "", err
	}
	return a.OpenRepository(path)
}

// CurrentRepository returns the open repository root ("" if none).
func (a *App) CurrentRepository() string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.root
}

// CloseRepository forgets the open repository.
func (a *App) CloseRepository() {
	a.mu.Lock()
	a.root = ""
	a.mu.Unlock()
	runtime.WindowSetTitle(a.ctx, appName)
}

// PickDirectory shows the native folder chooser. Returns "" if cancelled.
func (a *App) PickDirectory(title string) (string, error) {
	return runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{Title: title})
}

// RecentRepositories returns recently opened repositories, newest first.
func (a *App) RecentRepositories() []string { return loadRecent() }

// RemoveRecentRepository drops path from the recent list.
func (a *App) RemoveRecentRepository(path string) { removeRecent(path) }

// PickFile shows the native file chooser starting in dir ("" for the default).
// Returns "" if cancelled.
func (a *App) PickFile(title, dir string) (string, error) {
	if dir != "" {
		if st, err := os.Stat(dir); err != nil || !st.IsDir() {
			dir = ""
		}
	}
	return runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{Title: title, DefaultDirectory: dir, ShowHiddenFiles: true})
}

// HomeDir returns the user's home directory ("" if unknown).
func (a *App) HomeDir() string {
	h, _ := os.UserHomeDir()
	return h
}

// RecentRepoInfo is a recent repository with its checked-out branch.
type RecentRepoInfo struct {
	Path    string `json:"path"`
	Branch  string `json:"branch"`  // branch name, short hash when detached, "" if unknown
	Missing bool   `json:"missing"` // the folder no longer exists
}

// RecentRepositoryInfos returns the recent repositories with their current
// branch, for the repository switcher. Branches are read in parallel.
func (a *App) RecentRepositoryInfos() []RecentRepoInfo {
	paths := loadRecent()
	out := make([]RecentRepoInfo, len(paths))
	ctx, cancel := context.WithTimeout(a.ctx, 3*time.Second)
	defer cancel()
	var wg sync.WaitGroup
	for i, p := range paths {
		out[i].Path = p
		if st, err := os.Stat(p); err != nil || !st.IsDir() {
			out[i].Missing = true
			continue
		}
		wg.Add(1)
		go func(i int, p string) {
			defer wg.Done()
			r := &git.Runner{Dir: p}
			if b, err := r.RunString(ctx, "symbolic-ref", "--short", "-q", "HEAD"); err == nil && b != "" {
				out[i].Branch = b
			} else if h, err := r.RunString(ctx, "rev-parse", "--short", "HEAD"); err == nil {
				out[i].Branch = h
			}
		}(i, p)
	}
	wg.Wait()
	return out
}

// ---- recent list persisted in the OS config dir (cross-platform) ----

const maxRecent = 15

// configDirName is the app's folder in the OS config dir; legacyConfigDirName
// is where builds before the Consen - Scribble rename kept their data.
const (
	configDirName       = "consen-scribble"
	legacyConfigDirName = "gitext"
)

// configFile returns <OS config dir>/<dirName>/<name>, or "" if the OS has none.
func configFile(dirName, name string) string {
	dir, err := os.UserConfigDir() // %AppData%, ~/Library/Application Support, ~/.config
	if err != nil {
		return ""
	}
	return filepath.Join(dir, dirName, name)
}

func recentFile() string { return configFile(configDirName, "recent.json") }

// loadRecent reads the recent list. Until the first write in the new folder it
// falls back to the legacy one, so the list survives the rename (addRecent
// then saves it in the new folder).
func loadRecent() []string {
	f := recentFile()
	if f == "" {
		return nil
	}
	data, err := os.ReadFile(f)
	if errors.Is(err, os.ErrNotExist) {
		data, err = os.ReadFile(configFile(legacyConfigDirName, "recent.json"))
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

func addRecent(root string) {
	list := []string{root}
	for _, p := range loadRecent() {
		if p != root && len(list) < maxRecent {
			list = append(list, p)
		}
	}
	saveRecent(list)
}

func removeRecent(root string) {
	list := []string{}
	for _, p := range loadRecent() {
		if p != root {
			list = append(list, p)
		}
	}
	saveRecent(list)
}

func saveRecent(list []string) {
	f := recentFile()
	if f == "" {
		return
	}
	_ = os.MkdirAll(filepath.Dir(f), 0o755)
	data, _ := json.MarshalIndent(list, "", "  ")
	_ = os.WriteFile(f, data, 0o644)
}
