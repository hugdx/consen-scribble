package main

import (
	"context"
	"errors"
	"image/color"
	"log"
	"os"
	"slices"
	"strings"

	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/layout"

	"consen-scribble/internal/editor"
	"consen-scribble/internal/git"
)

// ---------- commit messages git asks for ----------

// messages shows the commit messages git wants edited (reword, squash) as
// dialogs.
type messages struct {
	u    *ui
	srv  *editor.Server
	post func(func())
}

func startEditor(u *ui, post func(func())) (stop func()) {
	exe, err := os.Executable()
	if err != nil {
		log.Printf("editor: cannot locate the executable: %v", err)
		return func() {}
	}
	git.HelperExe = exe
	p := &messages{u: u, post: post}
	srv, err := editor.NewServer(p)
	if err != nil {
		log.Printf("editor: server not started: %v", err)
		return func() {}
	}
	p.srv = srv
	git.MessageEditorEnv = srv.Issue
	return func() {
		git.MessageEditorEnv = nil
		_ = srv.Close()
	}
}

func (p *messages) Show(q editor.MessagePrompt) {
	p.post(func() {
		d := &dialog{title: tr("Commit message"), text: strings.TrimSpace(q.Action + " " + shortHash(q.Hash)), ok: tr("Use this message"), wide: true,
			fields: []*dialogField{newText(tr("Message"), q.Message)}, prompt: q.ID}
		d.cancel = func() { go func() { _ = p.srv.Answer(q.ID, "", true) }() }
		d.do = func(d *dialog) bool {
			if strings.TrimSpace(d.value(0)) == "" {
				d.err = tr("Enter a commit message.")
				return false
			}
			msg := d.value(0)
			go func() {
				err := p.srv.Answer(q.ID, msg, false)
				p.post(func() {
					if errors.Is(err, editor.ErrMessageTooLarge) {
						d.err = err.Error()
						return
					}
					p.u.closeDialog(d)
				})
			}()
			return false
		}
		p.u.openDialog(d)
	})
}

func (p *messages) Cancel(id string) {
	p.post(func() { p.u.closePrompt(id) })
}

// ---------- rebase ----------

// rebasePage edits the todo list of an interactive rebase.
type rebasePage struct {
	u      *ui
	opts   git.RebaseOptions
	items  []git.TodoItem
	loaded bool
	err    error
	sel    int
	list   rowList
	stash  *dialogCheck
	refs   *dialogCheck
}

// openRebaseWith edits the list of a rebase with the given options.
func (u *ui) openRebaseWith(o git.RebaseOptions) {
	u.openPageWin(pageWinWideW, pageWinWideH, func(u *ui) page {
		p := &rebasePage{u: u, opts: o, stash: newCheck(tr("Stash and restore uncommitted changes"), o.Autostash), refs: newCheck(tr("Move other branches along"), o.UpdateRefs)}
		p.list.hover, p.list.lastRow = -1, -1
		return p
	})
}

// openRebase lists the commits from c (included) to HEAD.
func (u *ui) openRebase(c git.Commit) {
	o := git.RebaseOptions{Autostash: true}
	if len(c.Parents) == 0 {
		o.Root = true
	} else {
		o.Upstream = c.Parents[0]
	}
	m := u.m
	m.async(func(ctx context.Context) func() {
		in, err := m.git.IsAncestor(ctx, c.Hash, "HEAD")
		if err == nil && !in {
			err = errors.New(tr("This commit is not part of the current branch."))
		}
		return func() {
			if err != nil {
				u.showError(tr("Interactive rebase"), err)
				return
			}
			u.openRebaseWith(o)
		}
	})
}

func (p *rebasePage) title() string { return tr("Interactive rebase") + " - " + p.u.m.status.Branch }

func (p *rebasePage) mayClose() bool { return true }

func (p *rebasePage) reload() {
	if p.loaded {
		return
	}
	m := p.u.m
	m.async(func(ctx context.Context) func() {
		items, err := m.git.RebaseTodo(ctx, p.opts)
		return func() {
			if !p.loaded {
				p.items, p.err, p.loaded = items, err, err == nil
			}
		}
	})
}

func (p *rebasePage) set(action string) {
	if p.sel >= 0 && p.sel < len(p.items) && p.items[p.sel].Hash != "" {
		p.items[p.sel].Action, p.items[p.sel].Arg = action, ""
	}
}

func (p *rebasePage) move(d int) {
	to := p.sel + d
	if p.sel < 0 || p.sel >= len(p.items) || to < 0 || to >= len(p.items) {
		return
	}
	p.items[p.sel], p.items[to] = p.items[to], p.items[p.sel]
	p.sel = to
	p.list.show(to)
}

func (p *rebasePage) actions() []button {
	ok := p.loaded && len(p.items) > 0
	list := []button{{id: "rb.up", label: "▲", disabled: !ok, do: func() { p.move(-1) }}, {id: "rb.down", label: "▼", disabled: !ok, do: func() { p.move(1) }}}
	for _, a := range []string{"pick", "reword", "edit", "squash", "fixup", "drop"} {
		list = append(list, button{id: "rb." + a, label: a, disabled: !ok, do: func() { p.set(a) }})
	}
	return append(list, button{id: "rb.start", label: tr("Start rebase"), primary: true, disabled: !ok || p.u.m.op != nil, do: p.start})
}

func (p *rebasePage) start() {
	m, items, o := p.u.m, slices.Clone(p.items), p.opts
	if _, err := git.FormatTodo(items); err != nil {
		p.u.showError(tr("Interactive rebase"), err)
		return
	}
	o.Autostash, o.UpdateRefs = p.stash.value.Value, p.refs.value.Value
	p.u.closePage(p)
	m.run("Rebase", func(ctx context.Context, _ func(string)) (git.OpResult, error) {
		return m.git.StartInteractiveRebase(ctx, o, items)
	}, nil)
}

func actionColor(a string) color.NRGBA {
	switch a {
	case "drop":
		return colError
	case "reword", "edit":
		return colWarn
	case "squash", "fixup":
		return colAccent
	}
	return colMuted
}

func (p *rebasePage) layout(gtx layout.Context) layout.Dimensions {
	u, size := p.u, gtx.Constraints.Max
	for {
		// P, R, E, S, F, D set the action, Alt+arrows move the commit.
		f := []keyFilter{{Focus: &p.list, Required: key.ModAlt, Name: key.NameUpArrow}, {Focus: &p.list, Required: key.ModAlt, Name: key.NameDownArrow}}
		for _, n := range "PRESFD" {
			f = append(f, keyFilter{Focus: &p.list, Name: key.Name(string(n))})
		}
		e, ok := nextKey(gtx, f...)
		if !ok {
			break
		}
		switch e.Name {
		case key.NameUpArrow:
			p.move(-1)
		case key.NameDownArrow:
			p.move(1)
		default:
			p.set(map[key.Name]string{"P": "pick", "R": "reword", "E": "edit", "S": "squash", "F": "fixup", "D": "drop"}[e.Name])
		}
	}
	for _, e := range p.list.events(gtx, len(p.items)) {
		if e.kind == rowMove && len(p.items) > 0 {
			p.sel = min(max(p.sel+e.row, 0), len(p.items)-1)
			p.list.show(p.sel)
		} else if e.row >= 0 && e.kind != rowEnter && e.kind != rowMove {
			p.sel = e.row
		}
	}
	if !p.loaded {
		msg, fg := tr("Loading…"), colMuted
		if p.err != nil {
			msg, fg = p.err.Error(), colError
		}
		layout.UniformInset(12).Layout(gtx, u.label(msg, fg, font.Normal))
		return layout.Dimensions{Size: size}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(8).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(u.label(tr("Oldest commit first. Keys: P R E S F D set the action, Alt+Up/Down moves the commit."), colMuted, font.Normal)),
					layout.Rigid(layout.Spacer{Height: 4}.Layout),
					layout.Rigid(u.checkbox(&p.stash.value, p.stash.label)),
					layout.Rigid(u.checkbox(&p.refs.value, p.refs.label)))
			})
		}),
		layout.Rigid(hline),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return p.list.layout(gtx, u.th, len(p.items), rowH, func(gtx layout.Context, i int) {
				if i == p.sel {
					fill(gtx, colSel, gtx.Constraints.Max)
				}
				it := &p.items[i]
				text := it.Subject
				if it.Hash == "" {
					text = it.Arg
				}
				u.cell(gtx, it.Action, gtx.Dp(8), gtx.Dp(90), actionColor(it.Action))
				u.cell(gtx, shortHash(it.Hash), gtx.Dp(100), gtx.Dp(80), colMuted)
				u.cell(gtx, text, gtx.Dp(184), gtx.Constraints.Max.X-gtx.Dp(200), colFg)
			})
		}))
}

// askReword edits the message of any commit of the current branch.
func (u *ui) askReword(hash string) {
	m := u.m
	m.async(func(ctx context.Context) func() {
		d, err := m.git.CommitDetail(ctx, hash)
		return func() {
			if err != nil {
				u.showError(tr("Reword"), err)
				return
			}
			msg := d.Commit.Subject
			if b := strings.TrimSpace(d.Commit.Body); b != "" {
				msg += "\n\n" + b
			}
			u.openDialog(&dialog{title: tr("Reword") + " " + shortHash(hash), text: tr("This commit and the ones after it are rewritten."), ok: tr("Reword"), wide: true,
				fields: []*dialogField{newText(tr("Message"), msg)},
				do: func(d *dialog) bool {
					text := d.value(0)
					if strings.TrimSpace(text) == "" {
						d.err = tr("Enter a commit message.")
						return false
					}
					m.run(tr("Reword"), func(ctx context.Context, _ func(string)) (git.OpResult, error) {
						return m.git.RewordCommit(ctx, hash, text)
					}, nil)
					return true
				}})
		}
	})
}
