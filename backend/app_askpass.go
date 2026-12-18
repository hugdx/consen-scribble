package main

import (
	"context"
	"errors"
	"log"
	"os"

	"consen-scribble/internal/askpass"
	"consen-scribble/internal/git"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// askpassUI forwards passphrase prompts to the frontend as Wails events.
type askpassUI struct{ a *App }

func (u askpassUI) Show(p askpass.Prompt) {
	if u.a.askpassDown.Load() {
		return
	}
	runtime.EventsEmit(u.a.ctx, "askpass:prompt", p)
}
func (u askpassUI) Cancel(id string) {
	if u.a.askpassDown.Load() {
		return // window may already be gone during shutdown
	}
	runtime.EventsEmit(u.a.ctx, "askpass:cancel", map[string]string{"id": id})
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
	a.askpass = srv
	git.AskpassEnv = srv.Issue
	git.AskpassQuietEnv = srv.IssueQuiet
}

func (a *App) shutdown(ctx context.Context) {
	a.scriptsCancel() // first: scripts must not emit events while the window closes
	a.askpassDown.Store(true)
	a.terms.CloseAll() // after the gate so no Exit event reaches the closing window; before askpass closes
	if a.bg != nil {
		a.bg.Stop() // cancels and awaits a running fetch while askpass is still up
	}
	if a.askpass != nil {
		_ = a.askpass.Close()
	}
	a.closeEditor()
}

// AnswerPrompt delivers the user's answer to a pending passphrase prompt.
func (a *App) AnswerPrompt(id, answer string, remember, cancelled bool) error {
	if a.askpass == nil {
		return errors.New("askpass unavailable")
	}
	err := a.askpass.Answer(id, answer, remember, cancelled)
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
