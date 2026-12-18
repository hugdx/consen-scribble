package main

import (
	"errors"
	"log"
	"os"
	"time"

	"consen-scribble/internal/askpass"
	"consen-scribble/internal/git"
	"consen-scribble/internal/lifecycle"
)

// askpassUI forwards passphrase prompts to the frontend as Wails events.
type askpassUI struct{ a *App }

func (u askpassUI) Show(p askpass.Prompt) {
	if u.a.askpassDown.Load() {
		return
	}
	u.a.emit("askpass:prompt", p)
}
func (u askpassUI) Cancel(id string) {
	if u.a.askpassDown.Load() {
		return // window may already be gone during shutdown
	}
	u.a.emit("askpass:cancel", map[string]string{"id": id})
}

// startAskpass starts the askpass server and installs the git hook. On
// failure it logs and leaves the hook nil (git behaves as before).
func (a *App) startAskpass() {
	a.passCache = &askpass.SessionCache{}
	exe, err := os.Executable()
	if err != nil || exe == "" {
		log.Printf("askpass: cannot locate executable, server not started: %v", err)
		return
	}
	srv, err := askpass.NewServer(askpass.Config{
		Executable: exe,
		Cache:      a.passCache,
		UI:         askpassUI{a},
		CancelOp:   a.CancelOperation,
	})
	if err != nil {
		log.Printf("askpass: server not started: %v", err)
		return
	}
	a.askpass.Store(srv)
	git.AskpassEnv = srv.Issue
	git.AskpassQuietEnv = srv.IssueQuiet
}

// shutdownLimit bounds the blocking steps of shutdown. Wails v3 runs OnShutdown
// on the UI thread, so a hang here freezes quit.
const shutdownLimit = 10 * time.Second

// shutdownStepLimit caps one step so a hang does not starve the later ones.
const shutdownStepLimit = 4 * time.Second

func (a *App) shutdown() {
	a.scriptsCancel() // first: scripts must not emit events while the window closes
	a.askpassDown.Store(true)
	lifecycle.RunSteps([]lifecycle.Step{
		{Name: "terminals", Fn: a.terms.Shutdown}, // after the gate so no Exit event reaches the closing window; before askpass closes
		{Name: "bgfetch", Fn: func() {
			if bg := a.bg.Load(); bg != nil {
				bg.Stop() // cancels and awaits a running fetch while askpass is still up
			}
		}},
		{Name: "askpass", Fn: func() {
			if srv := a.askpass.Load(); srv != nil {
				_ = srv.Close()
			}
		}},
		{Name: "editor", Fn: a.closeEditor},
		{Name: "open copies", Fn: a.openTemp.RemoveAll},
	}, shutdownStepLimit, shutdownLimit)
}

// AnswerPrompt delivers the user's answer to a pending passphrase prompt.
func (a *App) AnswerPrompt(id, answer string, remember, cancelled bool) error {
	srv := a.askpass.Load()
	if srv == nil {
		return errors.New("askpass unavailable")
	}
	err := srv.Answer(id, answer, remember, cancelled)
	if errors.Is(err, askpass.ErrWrongPassphrase) {
		return errors.New("wrong passphrase")
	}
	return err
}

// ListSavedPassphrases returns key paths whose passphrase is remembered.
func (a *App) ListSavedPassphrases() []string {
	if a.passCache == nil {
		return []string{}
	}
	return a.passCache.List()
}

// ForgetPassphrase forgets the remembered passphrase for keyPath.
func (a *App) ForgetPassphrase(keyPath string) {
	if a.passCache != nil {
		a.passCache.Delete(keyPath)
	}
}

// ForgetAllPassphrases forgets every remembered passphrase.
func (a *App) ForgetAllPassphrases() {
	if a.passCache != nil {
		a.passCache.Clear()
	}
}
