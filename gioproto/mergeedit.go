package main

import (
	"context"
	"errors"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"consen-scribble/internal/git"
)

// side is how a conflict was resolved.
type side int

const (
	sideNone side = iota
	sideLocal
	sideRemote
	sideLocalRemote
	sideRemoteLocal
	sideBase
	sideEdited
)

// mergePage resolves the conflicts of one file.
type mergePage struct {
	u        *ui
	path     string
	doc      *git.MergeDocument
	err      error
	choice   []side // by chunk
	edited   []string
	rows     []mergeRow
	heads    []int // rows of the conflict headers
	list     widget.List
	dirty    bool
	stale    bool // rows must be rebuilt; not while they are being drawn
	external bool // the working file was already edited elsewhere
}

// mergeRow is one display line.
type mergeRow struct {
	chunk  int
	header bool
	mark   string
	text   string
	bg     *color.NRGBA
}

func (u *ui) openMerge(path string) {
	u.openPageWin(pageWinWideW, pageWinWideH, func(u *ui) page { return &mergePage{u: u, path: path} })
}

func (p *mergePage) title() string { return trf("Merge: %s", p.path) }

func (p *mergePage) reload() {
	if p.doc != nil { // choices made so far must survive a refresh
		return
	}
	m := p.u.m
	m.async(func(ctx context.Context) func() {
		d, err := m.git.MergeDocument(ctx, p.path)
		text, rerr := os.ReadFile(filepath.Join(m.root, filepath.FromSlash(p.path)))
		return func() {
			if p.err = err; err != nil || p.doc != nil {
				return
			}
			p.doc, p.choice, p.edited = &d, make([]side, len(d.Chunks)), make([]string, len(d.Chunks))
			p.external = rerr == nil && d.Supported && !strings.Contains("\n"+string(text), "\n<<<<<<<")
			p.build()
		}
	})
}

func (p *mergePage) mayClose() bool {
	if p.dirty {
		p.u.confirm(tr("Close"), tr("The choices made here have not been saved."), tr("Close without saving"), func() { p.u.closePage(p) })
		return false
	}
	return true
}

// result is the text of conflict i with the choice made.
func (p *mergePage) result(i int) string {
	c := &p.doc.Chunks[i]
	switch p.choice[i] {
	case sideLocal:
		return c.Local
	case sideRemote:
		return c.Remote
	case sideLocalRemote:
		return joinLines(c.Local, c.Remote)
	case sideRemoteLocal:
		return joinLines(c.Remote, c.Local)
	case sideBase:
		return c.Base
	case sideEdited:
		return p.edited[i]
	}
	return ""
}

// joinLines puts b after a, on a line of its own.
func joinLines(a, b string) string {
	if a != "" && b != "" && !strings.HasSuffix(a, "\n") {
		a += "\n"
	}
	return a + b
}

func (p *mergePage) open() (n int) {
	for i, c := range p.doc.Chunks {
		if c.Conflict && p.choice[i] == sideNone {
			n++
		}
	}
	return n
}

func (p *mergePage) text() string {
	var b strings.Builder
	for i, c := range p.doc.Chunks {
		if c.Conflict {
			b.WriteString(p.result(i))
		} else {
			b.WriteString(c.Text)
		}
	}
	return b.String()
}

func (p *mergePage) build() {
	p.rows, p.heads, p.stale = nil, nil, false
	add := func(chunk int, mark, text string, bg *color.NRGBA) {
		if text == "" {
			return
		}
		for _, l := range strings.Split(strings.TrimSuffix(text, "\n"), "\n") {
			l, _ = expand(strings.TrimSuffix(l, "\r"), 0)
			if len(l) > 4*maxCols {
				l = strings.ToValidUTF8(l[:4*maxCols], "")
			}
			p.rows = append(p.rows, mergeRow{chunk: chunk, mark: mark, text: l, bg: bg})
		}
	}
	for i, c := range p.doc.Chunks {
		if !c.Conflict {
			add(i, " ", c.Text, nil)
			continue
		}
		p.heads = append(p.heads, len(p.rows))
		p.rows = append(p.rows, mergeRow{chunk: i, header: true})
		if p.choice[i] != sideNone {
			add(i, "=", p.result(i), &colSel)
			continue
		}
		add(i, "<", c.Local, &colAdd)
		add(i, "|", c.Base, &colBg3)
		add(i, ">", c.Remote, &colTheirs)
	}
}

func (p *mergePage) choose(i int, s side) {
	p.choice[i], p.dirty, p.stale = s, true, true
	p.u.invalidate()
}

func (p *mergePage) edit(i int) {
	c := &p.doc.Chunks[i]
	text := p.result(i)
	if p.choice[i] == sideNone {
		text = joinLines(c.Local, c.Remote)
	}
	crlf := strings.Contains(c.Local+c.Remote, "\r\n")
	f := newText(tr("Text"), strings.ReplaceAll(text, "\r\n", "\n"))
	p.u.openDialog(&dialog{title: tr("Edit the result"), ok: tr("Use this text"), wide: true, fields: []*dialogField{f},
		do: func(d *dialog) bool {
			s := d.value(0)
			if s != "" && !strings.HasSuffix(s, "\n") && strings.HasSuffix(joinLines(c.Local, c.Remote), "\n") {
				s += "\n"
			}
			if crlf {
				s = strings.ReplaceAll(s, "\n", "\r\n")
			}
			p.edited[i] = s
			p.choose(i, sideEdited)
			return true
		}})
}

// step scrolls to the next (or previous) conflict, unresolved ones first.
func (p *mergePage) step(dir int) {
	cur := p.list.Position.First
	best := -1
	for pass := 0; pass < 2 && best < 0; pass++ {
		for _, h := range p.heads {
			if pass == 0 && p.choice[p.rows[h].chunk] != sideNone {
				continue
			}
			if dir > 0 && h > cur && best < 0 || dir < 0 && h < cur {
				best = h
			}
		}
	}
	if best >= 0 {
		p.list.Position = layout.Position{First: best, BeforeEnd: true}
	}
}

func (p *mergePage) actions() []button {
	if p.doc == nil || !p.doc.Supported {
		return nil
	}
	all := func(s side) func() {
		return func() {
			for i, c := range p.doc.Chunks {
				if c.Conflict && p.choice[i] == sideNone {
					p.choice[i], p.dirty = s, true
				}
			}
			p.stale = true
		}
	}
	open := p.open()
	return []button{
		{id: "merge.prev", label: "▲", do: func() { p.step(-1) }},
		{id: "merge.next", label: "▼", do: func() { p.step(1) }},
		{id: "merge.alllocal", label: tr("All current"), disabled: open == 0, do: all(sideLocal)},
		{id: "merge.allremote", label: tr("All incoming"), disabled: open == 0, do: all(sideRemote)},
		{id: "merge.save", label: tr("Save and mark resolved"), primary: true, disabled: open > 0 || p.u.m.op != nil, do: p.save},
	}
}

func (p *mergePage) save() {
	m, text := p.u.m, p.text()
	write := func() {
		m.run(tr("Save merge"), simple(func(ctx context.Context) error { return m.git.SaveMergeResult(ctx, p.path, text, true) }), func() {
			p.dirty = false
			p.u.closePage(p)
		})
	}
	if p.external {
		p.u.confirm(tr("Save merge"), tr("The file on disk has no conflict markers: it was edited elsewhere. Saving here overwrites that version."), tr("Overwrite"), write)
		return
	}
	write()
}

func (p *mergePage) layout(gtx layout.Context) layout.Dimensions {
	u, size := p.u, gtx.Constraints.Max
	msg, fg := "", colMuted
	switch {
	case p.err != nil:
		msg, fg = p.err.Error(), colError
	case p.doc == nil:
		msg = tr("Loading…")
	case !p.doc.Supported:
		msg = p.doc.Reason + " " + tr("Choose one side from the menu of the file instead.")
	}
	if msg != "" {
		layout.UniformInset(12).Layout(gtx, u.label(msg, fg, font.Normal))
		return layout.Dimensions{Size: size}
	}
	if p.stale {
		p.build()
	}
	p.list.Axis = layout.Vertical
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			s := trf("%d conflicts, %d left", p.doc.Conflicts, p.open()) + "    <  " + tr("current version (HEAD)") + "    |  " + tr("common ancestor") + "    >  " + tr("incoming version")
			return layout.UniformInset(8).Layout(gtx, u.label(s, colMuted, font.Normal))
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = gtx.Constraints.Max
			return material.List(u.th, &p.list).Layout(gtx, len(p.rows), p.row)
		}))
}

func (p *mergePage) row(gtx layout.Context, i int) layout.Dimensions {
	r := &p.rows[i]
	if r.header {
		return p.header(gtx, r.chunk)
	}
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(codeHeight()))
	defer clipRect(gtx, size).Pop()
	if r.bg != nil {
		fill(gtx, *r.bg, size)
	}
	p.u.code(gtx, r.mark, gtx.Dp(8), colMuted)
	p.u.code(gtx, r.text, gtx.Dp(28), colFg)
	return layout.Dimensions{Size: size}
}

func (p *mergePage) header(gtx layout.Context, i int) layout.Dimensions {
	id := func(s string) string { return trf("merge.%d.", i) + s }
	pick := func(name, label string, s side) button {
		return button{id: id(name), label: label, primary: p.choice[i] == s, do: func() { p.choose(i, s) }}
	}
	list := []button{
		pick("local", tr("Current"), sideLocal), pick("remote", tr("Incoming"), sideRemote),
		pick("lr", tr("Current + incoming"), sideLocalRemote), pick("rl", tr("Incoming + current"), sideRemoteLocal),
		pick("base", tr("Ancestor"), sideBase),
		{id: id("edit"), label: tr("Edit…"), primary: p.choice[i] == sideEdited, do: func() { p.edit(i) }},
	}
	if p.choice[i] != sideNone {
		list = append(list, pick("undo", tr("Undo"), sideNone))
		list[len(list)-1].primary = false
	}
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(unit.Dp(38)))
	fill(gtx, colBg2, size)
	defer clipRect(gtx, size).Pop()
	defer op.Offset(image.Pt(gtx.Dp(6), gtx.Dp(4))).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Constraints{Max: image.Pt(size.X, size.Y)}
	p.u.buttons(gtx, list...)
	return layout.Dimensions{Size: size}
}

// ---------- conflicted files in the Commit tab ----------

// conflicted lists the paths among paths that are in conflict.
func (m *model) conflicted(paths []string) []string {
	var out []string
	for _, f := range m.status.Conflicts {
		for _, p := range paths {
			if p == f.Path {
				out = append(out, p)
			}
		}
	}
	return out
}

func (u *ui) conflictMenu(paths []string) []menuItem {
	m, busy := u.m, u.m.op != nil
	take := func(s, name string) func() {
		return func() {
			u.confirm(tr("Resolve conflict"), trf("Use the %s version of these files? Other changes in them are lost.", name)+"\n\n"+strings.Join(paths, "\n"), tr("Resolve"), func() {
				m.run(tr("Resolve conflict"), simple(func(ctx context.Context) error { return m.git.ResolveConflictsWith(ctx, paths, s) }), nil)
			})
		}
	}
	return []menuItem{
		{label: tr("Open merge editor"), disabled: busy || len(paths) != 1, do: func() { u.openMerge(paths[0]) }},
		{label: tr("Open external merge tool"), disabled: busy, do: func() {
			m.run("Mergetool", simple(func(ctx context.Context) error { return m.git.RunMergeTool(ctx, paths) }), nil)
		}},
		{label: tr("Use the current version…"), disabled: busy, do: take("local", tr("current"))},
		{label: tr("Use the incoming version…"), disabled: busy, do: take("remote", tr("incoming"))},
		{label: tr("Mark as resolved…"), disabled: busy, do: func() { u.askResolved(paths) }},
		menuSep,
	}
}

// askResolved stages conflicted files. Files that still hold conflict markers
// are the usual mistake, so they are named.
func (u *ui) askResolved(paths []string) {
	m := u.m
	var marked []string
	for _, p := range paths {
		if b, err := os.ReadFile(filepath.Join(m.root, filepath.FromSlash(p))); err == nil && strings.Contains("\n"+string(b), "\n<<<<<<<") {
			marked = append(marked, p)
		}
	}
	do := func() {
		m.run(tr("Mark as resolved"), simple(func(ctx context.Context) error {
			if len(paths) == 0 {
				return errors.New(tr("No file selected"))
			}
			return m.git.MarkResolved(ctx, paths)
		}), nil)
	}
	if len(marked) == 0 {
		do()
		return
	}
	u.confirm(tr("Mark as resolved"), tr("These files still contain conflict markers:")+"\n\n"+strings.Join(marked, "\n"), tr("Mark as resolved"), do)
}
