package main

import (
	"errors"
	"fmt"
	"os"
	"runtime"

	"consen-scribble/internal/git"
	"consen-scribble/internal/settings"
	"consen-scribble/internal/terminal"

	wr "github.com/wailsapp/wails/v2/pkg/runtime"
)

// TerminalOpen is what TerminalStart returns.
type TerminalOpen struct {
	ID    string `json:"id"`
	Shell string `json:"shell"`
}

// newTerminals makes the session manager; its events stop once shutdown began.
func (a *App) newTerminals() *terminal.Manager {
	em := terminal.NewEventEmitter(func(name string, payload any) {
		wr.EventsEmit(a.ctx, name, payload)
	}, a.askpassDown.Load)
	return terminal.NewManager(em, terminal.Start)
}

// TerminalStart opens a shell in the open repository. root must be the open
// repository: the frontend asks for the one it shows, and a mismatch means the
// repository changed meanwhile. Output events may arrive before this returns.
func (a *App) TerminalStart(root string, cols, rows int) (TerminalOpen, error) {
	a.mu.RLock()
	cur := a.root
	a.mu.RUnlock()
	if cur == "" {
		return TerminalOpen{}, errNoRepo
	}
	if !git.SamePath(root, cur) {
		return TerminalOpen{}, errors.New("the repository changed; the terminal was not started")
	}
	f, _ := a.settings.Peek() // a damaged file gives the defaults
	prefs, err := settings.ValidateTerminal(f.Terminal)
	if err != nil {
		return TerminalOpen{}, fmt.Errorf("terminal settings are invalid: %w", err)
	}
	shell, args, err := terminal.ResolveShell(prefs.Shell, prefs.Args, runtime.GOOS, terminal.OSLookup())
	if err != nil {
		return TerminalOpen{}, err
	}
	id, err := a.terms.Open(terminal.Spec{
		Shell: shell, Args: args, Dir: cur,
		Env:  terminal.Environ(os.Environ(), runtime.GOOS, version, git.EnrichedPath),
		Size: terminal.Size{Cols: cols, Rows: rows},
	})
	if err != nil {
		return TerminalOpen{}, err
	}
	return TerminalOpen{ID: id, Shell: shell}, nil
}

// TerminalInput sends base64 encoded keystrokes to a terminal.
func (a *App) TerminalInput(id, dataB64 string) error {
	b, err := terminal.DecodeInput(dataB64)
	if err != nil {
		return err
	}
	return a.terms.Input(id, b)
}

// TerminalResize changes a terminal's size.
func (a *App) TerminalResize(id string, cols, rows int) error {
	return a.terms.Resize(id, terminal.Size{Cols: cols, Rows: rows})
}

// TerminalAck reports that the UI handled n bytes of output. Nonsense sizes
// and unknown ids are ignored.
func (a *App) TerminalAck(id string, n int) {
	if terminal.SaneAck(n) {
		a.terms.Ack(id, n)
	}
}

// TerminalClose ends one terminal.
func (a *App) TerminalClose(id string) error { return a.terms.Close(id) }

// TerminalCloseAll ends every terminal.
func (a *App) TerminalCloseAll() { a.terms.CloseAll() }

// TerminalDefaultShell is the shell the Console uses when none is chosen.
func (a *App) TerminalDefaultShell() string {
	s, _ := terminal.DefaultShell(runtime.GOOS, terminal.OSLookup())
	return s
}
