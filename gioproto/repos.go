package main

import (
	"context"
	"image"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"gioui.org/layout"

	"consen-scribble/internal/git"
	"consen-scribble/internal/recent"
)

// repoTab is an open repository. While another one is shown its UI state waits
// here and results of its git commands wait in its model.
type repoTab struct {
	m       *model
	message string
	search  string
	amend   bool
	history layout.Position
	sidebar layout.Position
}

// open shows the repository containing dir, in a tab of its own.
func (u *ui) open(dir string) error {
	root, err := (&git.Runner{Dir: dir}).TopLevel(u.ctx)
	if err != nil {
		return git.ExplainTopLevelError(err, dir)
	}
	for _, t := range u.repos {
		if git.SamePath(t.m.root, root) {
			u.show(t)
			return nil
		}
	}
	m := newModel(u.ctx, root, u.invalidate)
	m.onError = func(title string, err error) { u.front().showError(title, err) }
	m.onDone = func(op *operation) {
		if op.shown && !prefs.CloseProcess {
			u.openDialog(&dialog{title: op.title, wide: true, text: strings.Join(append(slices.Clone(op.lines[max(0, len(op.lines)-40):]), tr("Done")), "\n")})
		}
	}
	t := &repoTab{m: m}
	m.onRefresh = func() {
		for _, p := range u.pages {
			p.reload()
		}
		// Also the screens in the windows besides the main one.
		for _, w := range u.wins {
			if s := w.settings; s != nil {
				for _, x := range s.panes {
					if x.table != nil {
						x.table.reload()
					}
				}
				continue
			}
			for _, p := range w.u.pages {
				p.reload()
			}
		}
	}
	u.repos = append(u.repos, t)
	u.show(t)
	return nil
}

// current is the tab on screen; nil on the start screen.
func (u *ui) current() *repoTab {
	for _, t := range u.repos {
		if t.m == u.m {
			return t
		}
	}
	return nil
}

// show switches to t; nil shows the start screen.
func (u *ui) show(t *repoTab) {
	if c := u.current(); c != nil {
		if c == t {
			return
		}
		c.message, c.search, c.amend = u.message.Text(), u.search.Text(), u.amend.Value
		c.history, c.sidebar = u.history.list.Position, u.sidebar.list.Position
	}
	u.menu, u.sideRow = nil, ""
	u.sides[0].reset()
	u.sides[1].reset()
	u.closePageWins() // the windows that show a screen belong to the repository
	if t == nil {
		u.m = nil
		u.setTitle("Consen - Scribble (Gio)")
		return
	}
	u.m = t.m
	u.message.SetText(t.message)
	u.search.SetText(t.search)
	u.amend.Value = t.amend
	u.history.list.Position, u.sidebar.list.Position = t.history, t.sidebar
	u.titleFor = ""
	t.m.refresh()
}

// closeRepo closes a tab. A running operation or a page with unsaved work asks
// first.
func (u *ui) closeRepo(t *repoTab) {
	do := func() {
		i := 0
		for k, x := range u.repos {
			if x == t {
				i = k
			}
		}
		if u.m == t.m {
			var next *repoTab
			if i+1 < len(u.repos) {
				next = u.repos[i+1]
			} else if i > 0 {
				next = u.repos[i-1]
			}
			u.show(next)
		}
		t.m.stop()
		if t.m.term != nil {
			t.m.term.close()
		}
		u.repos = append(u.repos[:i:i], u.repos[i+1:]...)
	}
	if t.m.op != nil {
		u.confirm(tr("Close repository"), trf("%s is still running. Closing cancels it.", t.m.op.title), tr("Close repository"), do)
		return
	}
	if u.m == t.m && u.hasPages() {
		u.leavePages(do)
		return
	}
	do()
}

func (u *ui) repoTabs(gtx layout.Context) layout.Dimensions {
	if len(u.repos) < 2 && u.m != nil || len(u.repos) == 0 {
		return layout.Dimensions{}
	}
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(24))
	fill(gtx, colBg2, size)
	r := &toolRow{u: u, gtx: gtx, x: gtx.Dp(6), h: size.Y}
	for _, t := range u.repos {
		on := t.m == u.m
		name := filepath.Base(t.m.root)
		r.add(tool{id: "repo." + t.m.root, icon: "repo", name: name, text: name, on: on, do: func() { u.next = func() { u.show(t) } }})
		if on {
			r.add(tool{id: "repo.close", icon: "close", name: "×", do: func() { u.next = func() { u.closeRepo(t) } }})
		}
	}
	r.add(tool{id: "repo.new", icon: "add", name: "+", do: func() { u.next = func() { u.show(nil) } }})
	return layout.Dimensions{Size: size}
}

// shutdown ends the shells.
func (u *ui) shutdown() {
	for _, t := range u.repos {
		if t.m.term != nil {
			t.m.term.close()
		}
	}
}

// remember puts the open repository first in the recent list, which is shared
// with the main app.
func (u *ui) remember() {
	if u.m != nil {
		recent.Add(u.m.root)
		u.recent = recent.Load()
	}
}

// ---------- clone and init ----------

// browse lets the user pick a folder with the system dialog for a field.
func (u *ui) browse(f *dialogField) func() {
	return func() {
		go func() {
			dir, err := pickFolder(f.editor.Text())
			u.post(func() {
				if err != nil {
					u.showError(tr("Choose a folder"), err)
				} else if dir != "" {
					f.editor.SetText(dir)
				}
			})
		}()
	}
}

// runClone clones behind a progress dialog.
func (u *ui) runClone(o git.CloneOptions) {
	ctx, cancel := context.WithCancel(u.ctx)
	d := &dialog{title: tr("Clone"), text: trf("Cloning into %s", o.Directory)}
	d.cancel = cancel
	u.openDialog(d)
	go func() {
		var last time.Time
		err := (&git.Runner{}).Clone(git.WithOpID(ctx, "gio-clone"), o, func(line string) {
			if time.Since(last) > 100*time.Millisecond {
				last = time.Now()
				u.post(func() { d.err = ""; d.text = trf("Cloning into %s", o.Directory) + "\n\n" + line })
			}
		})
		stopped := ctx.Err() != nil
		cancel()
		u.post(func() {
			if stopped {
				return
			}
			u.closeDialog(d)
			if err != nil {
				u.showError(tr("Clone"), git.AuthHint(err))
				return
			}
			if o.Bare { // there is nothing to show
				u.openDialog(&dialog{title: tr("Clone"), text: trf("%s was created.", o.Directory)})
				return
			}
			u.openOrExplain(o.Directory)
		})
	}()
}
