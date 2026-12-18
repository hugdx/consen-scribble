package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"consen-scribble/internal/askpass"
	"consen-scribble/internal/avatar"
	"consen-scribble/internal/bgfetch"
	"consen-scribble/internal/buildserver"
	"consen-scribble/internal/cli"
	"consen-scribble/internal/clireq"
	"consen-scribble/internal/editor"
	"consen-scribble/internal/git"
	"consen-scribble/internal/recent"
	"consen-scribble/internal/settings"
	"consen-scribble/internal/terminal"
	"consen-scribble/internal/tokens"
	"consen-scribble/internal/updates"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// App is bound to the frontend. Repository-level bindings live here; feature
// bindings live in app_history.go, app_worktree.go, app_branches.go, app_remote.go.
type App struct {
	ctx        context.Context
	updateGate updates.Gate // single-flight for CheckForUpdates

	mu   sync.RWMutex
	root string // absolute path of the open repository, "" if none

	askpass     atomic.Pointer[askpass.Server] // nil if the server failed to start (written at start, read by bindings)
	passCache   *askpass.SessionCache          // remembered SSH passphrases (memory only)
	editor      atomic.Pointer[editor.Server]  // nil if the server failed to start
	askpassDown atomic.Bool                    // set once shutdown starts; silences askpass UI events

	bg      atomic.Pointer[bgfetch.Scheduler] // background fetch; nil before startup
	bgEvery atomic.Int64                      // requested background fetch interval (ns), applied by begin1 if it arrives first
	bgPrune atomic.Bool                       // --prune for background fetches

	settings *settings.Store // user settings file; never nil

	net netState // shared HTTP client and its cached proxy setting (app_net.go)

	builds *buildserver.Service // build status cache (app_buildserver.go); never nil

	tokens *tokens.Store // hosting tokens: OS keyring, else memory (app_tokens.go); never nil

	avatars     atomic.Pointer[settings.Avatars] // provider choice read by the avatar handler (app_avatar.go)
	avatarCache *avatar.Cache                    // never nil; no folder means it answers nothing

	terms *terminal.Manager // Console sessions (app_terminal.go); never nil

	// scriptsCtx bounds background and after-event scripts; shutdown cancels it.
	scriptsCtx    context.Context
	scriptsCancel context.CancelFunc

	// Command line (app_cli.go). startInv is the parsed command line of this
	// process; cliQueue holds requests until the frontend takes them. With
	// deferStart (another instance owns the lock, Linux) startup only stores
	// the context and the real start-up work waits for domReady, which never
	// fires when Wails exits after forwarding. started closes when it is done.
	startInv   cli.Invocation
	cliQueue   *clireq.Queue
	deferStart bool
	winCtx     atomic.Pointer[context.Context] // a.ctx for the single-instance goroutine
	startOnce  sync.Once
	started    chan struct{}
}

var errNoRepo = errors.New("no repository is open")

func NewApp() *App {
	ctx, cancel := context.WithCancel(context.Background())
	a := &App{settings: settings.NewStore(settings.DefaultPath()), tokens: tokens.NewStore(tokens.Keyring()), builds: buildserver.NewService(), scriptsCtx: ctx, scriptsCancel: cancel, cliQueue: clireq.NewQueue(), started: make(chan struct{})}
	a.avatarCache = avatar.NewCache(avatar.DefaultDir(), a.fetchAvatar)
	a.terms = a.newTerminals()
	return a
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	a.winCtx.Store(&ctx)
	if !a.deferStart {
		a.begin()
	}
}

// domReady runs the deferred start-up work (see deferStart).
func (a *App) domReady(context.Context) {
	if a.deferStart {
		a.begin()
	}
}

// begin does the start-up work once: scripts, background fetch, the askpass
// and editor servers, avatar preferences and the command line of this process.
func (a *App) begin() {
	a.startOnce.Do(a.begin1)
}

func (a *App) begin1() {
	defer close(a.started)
	ctx := a.ctx
	a.scriptsCancel()
	a.scriptsCtx, a.scriptsCancel = context.WithCancel(ctx)
	sch := bgfetch.New(bgfetch.Config{Fetch: a.backgroundFetch, Busy: a.bgBusy})
	a.bg.Store(sch)
	// SetBackgroundFetch may have arrived before the scheduler existed (deferred start).
	if d := time.Duration(a.bgEvery.Load()); d > 0 {
		sch.SetInterval(d)
	}
	a.startAskpass()
	a.startEditor()
	a.refreshAvatarPrefs()
	if a.startInv.Command != "" {
		a.cliQueue.Push(a.resolveCLI(a.startInv))
	}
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

// GitFeatures reports which git features the installed version supports. It
// works without an open repository (everything false when git is missing).
func (a *App) GitFeatures() git.Features {
	return (&git.Runner{}).Features(a.ctx)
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
	a.cancelEditorPrompts()
	recent.Add(root)
	runtime.WindowSetTitle(a.ctx, filepath.Base(root)+" — "+appName)
	return root, nil
}

// InitRepository runs `git init` (or `git init --bare`) in path. A personal
// repository's absolute path is returned WITHOUT opening it (the frontend tabs
// queue is the only thing that changes the open root, via OpenRepository); a
// bare one returns "".
func (a *App) InitRepository(path string, bare bool) (string, error) {
	if err := (&git.Runner{}).Init(a.ctx, path, bare); err != nil {
		return "", err
	}
	if bare {
		return "", nil
	}
	return filepath.Abs(path)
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
	a.cancelEditorPrompts()
	runtime.WindowSetTitle(a.ctx, appName)
}

// PickDirectory shows the native folder chooser. Returns "" if cancelled.
func (a *App) PickDirectory(title string) (string, error) {
	return runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{Title: title})
}

// RecentRepositories returns recently opened repositories, newest first.
func (a *App) RecentRepositories() []string { return recent.Load() }

// RemoveRecentRepository drops path from the recent list.
func (a *App) RemoveRecentRepository(path string) { recent.Remove(path) }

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
func (a *App) RecentRepositoryInfos() []RecentRepoInfo { return a.repoInfos(recent.Load()) }

// repoInfos returns paths with their current branch; never nil. Branches are read in parallel.
func (a *App) repoInfos(paths []string) []RecentRepoInfo {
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
