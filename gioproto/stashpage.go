package main

import (
	"context"
	"image"
	"strings"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"consen-scribble/internal/git"
)

// stashPage is the Stash window: the working directory or one stash with its
// files, and the buttons to stash, apply and drop.
type stashPage struct {
	u         *ui
	cur       string // hash of the stash, "" = working directory
	files     []git.FileChange
	list      changeList
	file      string // shown on the right
	staged    bool
	doc       *diffDoc
	err       error
	gen       int
	pane      diffPane
	keep      widget.Bool
	untracked widget.Bool
	message   widget.Editor
	split     split
}

func (u *ui) openStashes() {
	u.openPageWin(pageWinW, pageWinH, func(u *ui) page { // openWin raises the one already open
		p := &stashPage{u: u, split: split{axis: layout.Horizontal, ratio: 0.36}}
		p.list.hover, p.list.lastRow = -1, -1
		p.list.reset()
		p.list.filter.SingleLine = true
		if len(u.m.refs.stashes) > 0 && u.m.changed() == 0 {
			p.cur = u.m.refs.stashes[0].Hash
		}
		return p
	})
}

func (p *stashPage) title() string     { return "Stash" }
func (p *stashPage) actions() []button { return nil }
func (p *stashPage) mayClose() bool    { return true }

// stash is the one on screen.
func (p *stashPage) stash() (git.Stash, bool) {
	for _, s := range p.u.m.refs.stashes {
		if s.Hash == p.cur {
			return s, true
		}
	}
	return git.Stash{}, false
}

func (p *stashPage) reload() { p.show(p.cur) }

func (p *stashPage) show(hash string) {
	m := p.u.m
	if hash != p.cur {
		p.files, p.doc, p.file = nil, nil, ""
	}
	p.cur = hash
	p.gen++
	gen := p.gen
	m.async(func(ctx context.Context) func() {
		var files []git.FileChange
		var err error
		if hash == "" {
			var st git.Status
			st, err = m.git.Status(ctx)
			seen := map[string]bool{}
			for _, list := range [][]git.FileChange{st.Conflicts, st.Unstaged, st.Staged} {
				for _, f := range list {
					if !seen[f.Path] {
						seen[f.Path] = true
						files = append(files, f)
					}
				}
			}
		} else {
			files, err = m.git.CompareFiles(ctx, hash+"^1", hash)
		}
		return func() {
			if gen != p.gen {
				return
			}
			p.files, p.err = files, err
			if len(files) == 0 {
				p.doc, p.file = nil, ""
				return
			}
			file := files[0]
			for _, f := range files {
				if f.Path == p.file {
					file = f
				}
			}
			p.open(file)
		}
	})
}

func (p *stashPage) open(f git.FileChange) {
	m, hash := p.u.m, p.cur
	if f.Path != p.file {
		p.doc = nil
	}
	p.file = f.Path
	p.gen++
	gen := p.gen
	m.async(func(ctx context.Context) func() {
		var d git.FileDiff
		var err error
		switch {
		case hash != "":
			d, err = m.git.CompareFileDiff(ctx, hash+"^1", hash, f.Path, f.OldPath, diffOptions())
		case f.State == git.StateUntracked:
			d, err = m.git.WorkingDiffWith(ctx, f.Path, false, diffOptions())
		default:
			d, err = m.git.CompareFileDiff(ctx, "HEAD", "", f.Path, f.OldPath, diffOptions())
		}
		doc := newDiffDoc(d)
		return func() {
			if gen == p.gen {
				p.doc, p.err = doc, err
			}
		}
	})
}

func (p *stashPage) layout(gtx layout.Context) layout.Dimensions {
	u := p.u
	if _, ok := p.stash(); p.cur != "" && !ok { // dropped
		p.show("")
	}
	return p.split.layout(gtx, p.left, func(gtx layout.Context) layout.Dimensions {
		return u.viewer(gtx, &p.pane, p.doc, p.err, p.file != "", func() {
			for _, f := range p.files {
				if f.Path == p.file {
					p.open(f)
				}
			}
		})
	})
}

func (p *stashPage) left(gtx layout.Context) layout.Dimensions {
	u, m, l := p.u, p.u.m, &p.list
	busy := m.op != nil
	s, isStash := p.stash()
	l.setFiles(p.files)
	for _, e := range l.events(gtx, len(l.rows)) {
		row := e.row
		if e.kind == rowMove && len(l.rows) > 0 {
			row = min(max(l.cursor+e.row, 0), len(l.rows)-1)
			l.show(row)
		}
		if row < 0 || row >= len(l.rows) || e.kind == rowEnter {
			continue
		}
		if l.rows[row].file < 0 && (e.kind == rowDouble || e.kind == rowClick && l.onArrow(gtx, e)) {
			l.flip(row)
			continue
		}
		l.pick(row, e.mods)
		if f := l.rows[row].file; f >= 0 {
			p.open(p.files[f])
		}
	}
	name := tr("Current working directory changes")
	if isStash {
		name = s.Ref + ": " + s.Message
	}
	options := func() []menuItem {
		items := []menuItem{{label: tr("Current working directory changes"), do: func() { p.show("") }}}
		for _, x := range m.refs.stashes {
			items = append(items, menuItem{label: x.Ref + ": " + x.Message, do: func() { p.show(x.Hash) }})
		}
		return items
	}
	paths := l.picked(p.files)
	save := func(only []string) func() {
		return func() {
			u.stashNow(git.StashOptions{Message: strings.TrimSpace(p.message.Text()), KeepIndex: p.keep.Value, IncludeUntracked: p.untracked.Value, Paths: only})
			p.message.SetText("")
		}
	}
	wide := func(b button) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			b.width = unit.Dp(float32(gtx.Constraints.Max.X) / gtx.Metric.PxPerDp)
			return u.button(b)(gtx)
		}
	}
	gap := layout.Rigid(layout.Spacer{Height: 6}.Layout)
	size := gtx.Constraints.Max
	fill(gtx, colBg2, size)
	layout.UniformInset(5).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx, layout.Rigid(u.label(tr("Show:")+"  ", colFg, font.Normal)),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return u.combo(gtx, "stash.show", nil, name, options) }))
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.bar(gtx, 24, func(r *toolRow) {
					r.add(tool{id: "stash.refresh", icon: "refresh", name: tr("Refresh"), do: m.refresh})
					r.sep()
					u.treeTools(r, "stash", &l.fileTree)
				}, nil)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.filterBox(gtx, &l.fileTree) }),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return u.drawTree(gtx, &l.fileTree, func(f int) string { return stateIcon(p.files[f].State) }, func(row int) bool {
					return l.on(row) || l.rows[row].file >= 0 && p.files[l.rows[row].file].Path == p.file
				})
			}),
			gap,
			layout.Rigid(u.label(tr("Message:"), colFg, font.Normal)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				box := image.Pt(gtx.Constraints.Max.X, gtx.Dp(62))
				gtx.Constraints = layout.Exact(box)
				fill(gtx, rgb(colours.banner), box)
				defer clip.Rect{Max: box}.Push(gtx.Ops).Pop()
				layout.UniformInset(3).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					if isStash {
						return u.label(s.Message, colFg, font.Normal)(gtx)
					}
					e := material.Editor(u.th, &p.message, "")
					e.TextSize, e.SelectionColor = uiSize, colSelText
					return layoutEditor(gtx, p.u.th.Shaper, e)
				})
				return layout.Dimensions{Size: box}
			}),
			gap,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{}.Layout(gtx, layout.Rigid(u.checkbox(&p.keep, tr("Keep index"))), layout.Rigid(layout.Spacer{Width: 16}.Layout), layout.Flexed(1, u.checkbox(&p.untracked, tr("Include untracked"))))
			}),
			gap, layout.Rigid(wide(button{id: "stash.all", label: tr("Stash all changes"), disabled: busy || m.changed() == 0, do: save(nil)})),
			gap, layout.Rigid(wide(button{id: "stash.some", label: tr("Stash selected changes"), disabled: busy || isStash || len(paths) == 0, do: save(paths)})),
			gap, layout.Rigid(wide(button{id: "stash.drop", label: tr("Drop Selected Stash"), disabled: busy || !isStash, do: func() { u.askDrop(s) }})),
			gap, layout.Rigid(wide(button{id: "stash.apply", label: tr("Apply Selected Stash"), disabled: busy || !isStash, do: func() { u.stashApply(s, false) }})))
	})
	return layout.Dimensions{Size: size}
}
