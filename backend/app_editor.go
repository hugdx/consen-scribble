package main

import (
	"errors"
	"log"
	"os"

	"consen-scribble/internal/editor"
	"consen-scribble/internal/git"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// editorUI forwards commit message prompts to the frontend as Wails events.
type editorUI struct{ a *App }

func (u editorUI) Show(p editor.MessagePrompt) {
	if u.a.askpassDown.Load() {
		return
	}
	runtime.EventsEmit(u.a.ctx, "editor:prompt", p)
}

func (u editorUI) Cancel(id string) {
	if u.a.askpassDown.Load() {
		return // window may already be gone during shutdown
	}
	runtime.EventsEmit(u.a.ctx, "editor:cancel", map[string]string{"id": id})
}

// startEditor starts the message editor server and installs the git hooks. On
// failure it logs and leaves them unset (rebases then use git's own messages).
func (a *App) startEditor() {
	if exe, err := os.Executable(); err == nil && exe != "" {
		git.HelperExe = exe
	} else {
		log.Printf("editor: cannot locate executable: %v", err)
		return
	}
	srv, err := editor.NewServer(editorUI{a})
	if err != nil {
		log.Printf("editor: server not started: %v", err)
		return
	}
	a.editor = srv
	git.MessageEditorEnv = srv.Issue
}

// closeEditor shuts the server down so no helper waits for an answer.
func (a *App) closeEditor() {
	if a.editor != nil {
		_ = a.editor.Close()
	}
}

// cancelEditorPrompts releases open prompts (repository switch): their git
// commands stop instead of waiting for a dialog about another repository.
func (a *App) cancelEditorPrompts() {
	if a.editor != nil {
		a.editor.CancelAll()
	}
}

// AnswerMessage delivers the user's message to a pending commit message prompt
// (cancelled stops the rebase at that commit).
func (a *App) AnswerMessage(id, message string, cancelled bool) error {
	if a.editor == nil {
		return errors.New("message editor unavailable")
	}
	err := a.editor.Answer(id, message, cancelled)
	if errors.Is(err, editor.ErrMessageTooLarge) {
		return errors.New("message too large (limit 1 MiB)")
	}
	return err
}
