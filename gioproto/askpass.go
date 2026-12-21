package main

import (
	"errors"
	"log"
	"os"

	"consen-scribble/internal/askpass"
	"consen-scribble/internal/git"
)

// prompts shows the questions of git and ssh (passwords, passphrases, host
// keys) as dialogs. The server calls it from its own goroutines.
type prompts struct {
	u    *ui
	srv  *askpass.Server
	post func(func()) // runs on the UI goroutine
}

// startAskpass lets git child processes ask through the window. Without it git
// behaves as when no terminal is attached: the command fails.
func startAskpass(u *ui, post func(func())) (stop func()) {
	exe, err := os.Executable()
	if err != nil {
		log.Printf("askpass: cannot locate the executable: %v", err)
		return func() {}
	}
	p := &prompts{u: u, post: post}
	srv, err := askpass.NewServer(askpass.Config{Executable: exe, Cache: &askpass.SessionCache{}, UI: p,
		CancelOp: func(id string) {
			post(func() {
				if m := u.m; m != nil && m.op != nil && m.op.id == id {
					m.op.cancel()
				}
			})
		}})
	if err != nil {
		log.Printf("askpass: server not started: %v", err)
		return func() {}
	}
	p.srv = srv
	git.AskpassEnv, git.AskpassQuietEnv = srv.Issue, srv.IssueQuiet
	return func() { _ = srv.Close() }
}

func (p *prompts) Show(q askpass.Prompt) {
	p.post(func() {
		f := newField(q.Text, "")
		f.editor.Mask = '•'
		d := &dialog{title: tr("Git asks for credentials"), ok: "OK", fields: []*dialogField{f}, prompt: q.ID}
		if q.CanRemember {
			d.checks = []*dialogCheck{newCheck(tr("Remember until the app closes"), false)}
		}
		d.cancel = func() { go func() { _ = p.srv.Answer(q.ID, "", false, true) }() }
		d.do = func(d *dialog) bool {
			answer, remember := d.value(0), len(d.checks) > 0 && d.on(0)
			go func() {
				err := p.srv.Answer(q.ID, answer, remember, false)
				p.post(func() {
					if errors.Is(err, askpass.ErrWrongPassphrase) {
						d.err = tr("Wrong passphrase.")
						f.editor.SetText("")
						return
					}
					p.u.closeDialog(d)
				})
			}()
			return false // closed by the answer above
		}
		p.u.openDialog(d)
	})
}

func (p *prompts) Cancel(id string) {
	p.post(func() {
		p.u.closePrompt(id)
	})
}
