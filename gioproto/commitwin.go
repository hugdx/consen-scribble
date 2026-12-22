package main

import (
	"context"
	"image"
	"slices"
	"strings"

	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"consen-scribble/internal/git"
)

// changeList is one side of the commit window (unstaged or staged files) with
// a multiple selection: click, Ctrl+click, Shift+click.
type changeList struct {
	fileTree
	sel    map[string]bool // selected paths
	anchor int             // rows
	cursor int
}

func (l *changeList) reset() { l.sel, l.anchor, l.cursor = map[string]bool{}, 0, 0 }

// pick selects a row; a folder stands for its files.
func (l *changeList) pick(row int, mods key.Modifiers) {
	add := func(r int, on bool) {
		for _, i := range l.under(r) {
			if on {
				l.sel[l.paths[i]] = true
			} else {
				delete(l.sel, l.paths[i])
			}
		}
	}
	switch {
	case mods.Contain(key.ModShift):
		l.sel = map[string]bool{}
		for k := min(l.anchor, row); k <= max(l.anchor, row) && k < len(l.rows); k++ {
			if l.rows[k].file >= 0 {
				add(k, true)
			}
		}
	case mods.Contain(key.ModShortcut):
		add(row, !l.on(row))
		l.anchor = row
	default:
		l.sel = map[string]bool{}
		add(row, true)
		l.anchor = row
	}
	l.cursor = row
}

// on reports whether a row is drawn as selected.
func (l *changeList) on(row int) bool {
	r := l.rows[row]
	if r.file >= 0 {
		return l.sel[l.paths[r.file]]
	}
	files := l.under(row)
	return row == l.cursor && len(files) > 0 && !slices.ContainsFunc(files, func(i int) bool { return !l.sel[l.paths[i]] })
}

// picked are the selected paths that are still in the list.
func (l *changeList) picked(files []git.FileChange) []string {
	var out []string
	for _, f := range files {
		if l.sel[f.Path] {
			out = append(out, f.Path)
		}
	}
	return out
}

// commitPage is the commit view. It is shown in a window of its own.
type commitPage struct {
	u     *ui
	caret bool // the message box gets the caret once, when the window opens
}

func (p *commitPage) title() string {
	m := p.u.m
	to := m.status.Branch
	if to == "" {
		to = tr("no branch")
	}
	return trf("Commit to %s (%s)", to, tildePath(m.root))
}

// winKey keeps the commit view to a single window, whatever the branch is.
func (p *commitPage) winKey() string { return "commit" }

func (p *commitPage) actions() []button { return nil }
func (p *commitPage) reload()           {}
func (p *commitPage) mayClose() bool    { return true }

func (p *commitPage) layout(gtx layout.Context) layout.Dimensions {
	u := p.u
	if !p.caret { // the caret starts in the message box
		p.caret = true
		gtx.Execute(key.FocusCmd{Tag: u.message})
	}
	pane := func(staged bool) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions { return u.changesView(gtx, staged) }
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(u.operationBar),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			fill(gtx, colBg, gtx.Constraints.Max)
			return layout.UniformInset(6).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.splitWork.layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.splitFiles.layout(gtx, pane(false), pane(true))
				}, func(gtx layout.Context) layout.Dimensions {
					return u.splitMsg.layout(gtx, u.workDiff, u.commitPane)
				})
			})
		}),
		layout.Rigid(u.commitStatus))
}

// showCommitTab shows the commit view in a window of its own.
func (u *ui) showCommitTab() {
	u.openPageWin(pageWinWideW, pageWinWideH, func(u *ui) page { return &commitPage{u: u} })
}

// closeCommitTab closes the window of the commit view, if it is open.
func (u *ui) closeCommitTab() {
	if u.win != nil {
		u.next = func() { u.win.close() }
	}
}

func (u *ui) workDiff(gtx layout.Context) layout.Dimensions {
	m := u.m
	u.work.extra = u.lineItems
	if m.work == nil || !canSplit(m.work.src) || prefs.DiffWhitespace != "" { // such a diff is no patch of the file
		u.work.extra = nil
	}
	return u.viewer(gtx, &u.work, m.work, m.workErr, m.workPath != "", func() {
		if m.workPath != "" {
			m.openWork(m.workPath, m.workSide)
		}
	})
}

// bar draws tools on the left and on the right of a gray strip.
func (u *ui) bar(gtx layout.Context, h unit.Dp, left, right func(r *toolRow)) layout.Dimensions {
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(h))
	fill(gtx, colBg2, size)
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	if left != nil {
		left(&toolRow{u: u, gtx: gtx, x: gtx.Dp(2), h: size.Y})
	}
	if right != nil {
		rec := op.Record(gtx.Ops)
		r := &toolRow{u: u, gtx: gtx, h: size.Y}
		right(r)
		call := rec.Stop()
		st := op.Offset(image.Pt(size.X-r.x-gtx.Dp(2), 0)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		st.Pop()
	}
	return layout.Dimensions{Size: size}
}

func (u *ui) changesView(gtx layout.Context, staged bool) layout.Dimensions {
	m, busy := u.m, u.m.op != nil
	files := m.changes(staged)
	l, other, id := &u.sides[0], &u.sides[1], "unstaged"
	move := u.stage
	if staged {
		l, other, id = other, l, "staged"
		move = u.unstage
	}
	l.setFiles(files)
	for _, e := range l.events(gtx, len(l.rows)) {
		row := e.row
		if e.kind == rowMove && len(l.rows) > 0 {
			row = min(max(l.cursor+e.row, 0), len(l.rows)-1)
			l.show(row)
		}
		switch {
		case e.kind == rowEnter:
			move(l.picked(files))
			continue
		case row < 0 || row >= len(l.rows):
			continue
		case l.rows[row].file < 0 && (e.kind == rowDouble || e.kind == rowClick && l.onArrow(gtx, e)):
			l.flip(row)
			continue
		case e.kind == rowDouble:
			if f := files[l.rows[row].file]; f.State == git.StateConflicted {
				u.openMerge(f.Path)
			} else {
				move([]string{f.Path})
			}
			continue
		case e.kind != rowContext || !l.on(row): // a right click keeps the selection it is on
			l.pick(row, e.mods)
		}
		other.sel = map[string]bool{}
		if f := l.rows[row].file; f >= 0 {
			m.openWork(files[f].Path, staged)
		}
		if e.kind == rowContext {
			u.changesMenu(l.picked(files), staged)
		}
	}
	tools := func(gtx layout.Context) layout.Dimensions {
		return u.bar(gtx, 22, func(r *toolRow) {
			if !staged {
				r.add(tool{id: "commit.refresh", icon: "refresh", name: tr("Refresh"), do: m.refresh})
				r.sep()
			}
			u.treeTools(r, id, &l.fileTree)
			r.sep()
			r.add(tool{id: id + ".gear", icon: "gear", name: tr("Working directory"), menu: func() []menuItem {
				return []menuItem{
					{label: tr("Edit ignored files"), icon: "edit", do: func() { u.editRepoFile("gitignore", ".gitignore") }},
					{label: tr("Files hidden from git status"), icon: "file", do: u.openFlagged},
					menuSep,
					{label: tr("Clean working directory…"), icon: "del", disabled: busy, do: u.askClean},
				}
			}})
		}, nil)
	}
	kids := []layout.FlexChild{}
	if staged {
		kids = append(kids, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			work, index := m.changes(false), m.status.Staged
			from, to := u.sides[1].picked(index), u.sides[0].picked(work)
			return u.bar(gtx, 27, func(r *toolRow) {
				r.add(tool{id: "unstage.all", icon: "unstageall", name: tr("Unstage all"), disabled: busy || len(index) == 0, do: func() { u.moveAll(true) }})
				r.sep()
				r.add(tool{id: "unstage.one", icon: "unstage", name: "Unstage", text: "Unstage", disabled: busy || len(from) == 0, do: func() { u.unstage(from) }})
			}, func(r *toolRow) {
				r.add(tool{id: "stage.one", icon: "stage", name: "Stage", text: "Stage", disabled: busy || len(to) == 0, do: func() { u.stage(to) }})
				r.sep()
				r.add(tool{id: "stage.all", icon: "stageall", name: tr("Stage all"), disabled: busy || len(work) == 0, do: func() { u.moveAll(false) }})
			})
		}))
	}
	kids = append(kids, layout.Rigid(tools), layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.filterBox(gtx, &l.fileTree) }),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if len(files) == 0 {
				size := gtx.Constraints.Max
				msg := tr("There are no unstaged changes")
				if staged {
					msg = tr("There are no staged changes")
				}
				gtx.Constraints.Max.Y = gtx.Dp(treeH)
				u.cell(gtx, msg, gtx.Dp(6), size.X, colMuted)
				return layout.Dimensions{Size: size}
			}
			return u.drawTree(gtx, &l.fileTree, func(f int) string { return stateIcon(files[f].State) }, l.on)
		}))
	size := gtx.Constraints.Max
	layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
	frame(gtx, size)
	return layout.Dimensions{Size: size}
}

func (u *ui) changesMenu(paths []string, staged bool) {
	m, busy := u.m, u.m.op != nil
	if len(paths) == 0 {
		return
	}
	var items []menuItem
	if staged {
		items = []menuItem{{label: tr("Unstage selected"), icon: "unstage", disabled: busy, do: func() { u.unstage(paths) }}}
	} else {
		if c := m.conflicted(paths); len(c) > 0 {
			items = u.conflictMenu(c)
		}
		items = append(items, menuItem{label: tr("Stage selected"), icon: "stage", disabled: busy, do: func() { u.stage(paths) }},
			menuItem{label: tr("Reset file changes…"), icon: "undo", danger: true, disabled: busy, do: func() { u.askDiscard(paths) }})
	}
	items = append(append(items, menuSep), u.workFileMenu(paths)...)
	u.openMenu(append(items, menuSep, menuItem{label: tr("Copy path"), do: func() { u.clip = strings.Join(paths, "\n") }})...)
}

// commitPane has the buttons and the message.
func (u *ui) commitPane(gtx layout.Context) layout.Dimensions {
	m := u.m
	for {
		if _, ok := nextKey(gtx, keyFilter{Focus: u.message, Required: key.ModShortcut, Name: key.NameReturn}); !ok {
			break
		}
		u.commit(false)
	}
	if u.amend.Update(gtx) && u.amend.Value && strings.TrimSpace(u.message.Text()) == "" {
		u.loadLastMessage()
	}
	busy, st, size := m.op != nil, &m.status, gtx.Constraints.Max
	fill(gtx, colBg2, size)
	const w = unit.Dp(170)
	column := []layout.Widget{
		u.button(button{id: "commit.do", icon: "ok", label: "Commit", primary: true, width: w, disabled: busy, do: func() { u.commit(false) }}),
		u.button(button{id: "commit.push", icon: "push", label: "Commit & push", width: w, disabled: busy, do: func() { u.commit(true) }}),
		u.checkbox(u.amend, tr("Amend commit")),
		u.button(button{id: "commit.stash", icon: "stash", label: tr("Stash staged changes"), width: w, disabled: busy || len(st.Staged) == 0, do: func() { u.stashNow(git.StashOptions{Staged: true}) }}),
		u.button(button{id: "commit.reset", icon: "undo", label: tr("Reset all changes"), width: w, disabled: busy || m.changed() == 0, do: u.askResetAll}),
		u.button(button{id: "commit.resetwork", icon: "undo", label: tr("Reset unstaged changes"), width: w, disabled: busy || len(st.Unstaged) == 0, do: u.askResetUnstaged}),
	}
	gtx.Constraints = layout.Exact(size)
	layout.Flex{}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(w+14), size.Y))
			defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
			y := gtx.Dp(7)
			for _, c := range column {
				g := gtx
				g.Constraints = layout.Constraints{Max: image.Pt(gtx.Dp(w), 1e5)}
				off := op.Offset(image.Pt(gtx.Dp(7), y)).Push(gtx.Ops)
				y += c(g).Size.Y + gtx.Dp(6)
				off.Pop()
			}
			return layout.Dimensions{Size: gtx.Constraints.Max}
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.bar(gtx, 27, func(r *toolRow) {
						r.add(tool{id: "commit.messages", icon: "message", name: tr("Earlier messages"), text: tr("Commit message"), menu: u.messageItems})
					}, func(r *toolRow) {
						r.add(tool{id: "commit.options", name: tr("Commit options"), text: tr("Options"), menu: u.commitOptions})
					})
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					fill(gtx, colBg, gtx.Constraints.Max)
					return layout.UniformInset(4).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min = gtx.Constraints.Max
						ed := material.Editor(u.th, u.message, tr("Enter commit message"))
						ed.TextSize, ed.HintColor, ed.SelectionColor = uiSize, colMuted, colSelText
						return layoutEditor(gtx, u.th.Shaper, ed)
					})
				}))
		}))
	frame(gtx, size)
	return layout.Dimensions{Size: size}
}

// messageItems offers the messages of the latest commits.
func (u *ui) messageItems() []menuItem {
	m := u.m
	var items []menuItem
	for i := max(m.grid().head, 0); i < len(m.rows) && len(items) < prefs.Messages; i++ {
		c := &m.rows[i].Commit
		items = append(items, menuItem{label: c.Subject, do: func() {
			hash := c.Hash
			m.async(func(ctx context.Context) func() {
				d, err := m.git.CommitDetail(ctx, hash)
				return func() {
					if err != nil {
						u.showError(tr("Commit message"), err)
					} else if u.m == m {
						u.message.SetText(strings.TrimSpace(d.Commit.Subject + "\n\n" + d.Commit.Body))
					}
				}
			})
		}})
	}
	return items
}

func (u *ui) commitOptions() []menuItem {
	o := u.commitOpts
	flip := func(label string, v *bool) menuItem {
		return menuItem{label: label, check: checkOf(*v), do: func() { *v = !*v }}
	}
	author := tr("Author…")
	if o.Author != "" {
		author = trf("Author: %s", o.Author)
	}
	return []menuItem{
		flip(tr("Add Signed-off-by"), &o.SignOff),
		flip(tr("Skip the hooks (--no-verify)"), &o.NoVerify),
		{label: tr("Sign with GPG"), check: checkOf(o.GPGSign != ""), do: func() {
			if o.GPGSign == "" {
				o.GPGSign = "default"
			} else {
				o.GPGSign = ""
			}
		}},
		{label: author, do: func() {
			f := newField(tr("Author"), o.Author)
			u.openDialog(&dialog{title: tr("Author…"), text: tr("Name <email>. Empty: you."), ok: "OK", fields: []*dialogField{f},
				do: func(*dialog) bool { o.Author = strings.TrimSpace(f.text()); return true }})
		}},
		menuSep,
		u.flip(tr("Close the window after a commit"), "", &prefs.CloseCommit, false),
	}
}

// commitStatus is the status bar of the commit window.
func (u *ui) commitStatus(gtx layout.Context) layout.Dimensions {
	m, size := u.m, image.Pt(gtx.Constraints.Max.X, gtx.Dp(22))
	fill(gtx, colBg2, size)
	gtx.Constraints = layout.Exact(size)
	line, col := u.message.CaretPos()
	right := trf("Staged %d/%d", len(m.status.Staged), m.changed()) + trf("   Ln %d   Col %d", line+1, col+1)
	x := size.X - u.measure(gtx, right) - gtx.Dp(14)
	u.cell(gtx, right, x, size.X, colFg)
	if b := m.status.Branch; b != "" {
		up := m.status.Upstream
		if up == "" {
			up = "(" + tr("no upstream") + ")"
		}
		x -= u.measure(gtx, up) + gtx.Dp(24)
		u.cell(gtx, up, x, size.X, colAccent)
		x -= u.measure(gtx, b+" →") + gtx.Dp(6)
		u.cell(gtx, b+" →", x, size.X, colFg)
		x -= gtx.Dp(20)
		u.icon(gtx, "glyph", x, (size.Y-gtx.Dp(16))/2)
	}
	note := "Committer " + m.committer
	fg := colAccent
	if m.note != "" {
		note, fg = firstLine(m.note), colMuted
	}
	u.cellW(gtx, note, gtx.Dp(6), x-gtx.Dp(12), fg, font.Normal)
	return layout.Dimensions{Size: size}
}
