package main

import (
	"image"
	"io"
	"strconv"
	"strings"

	"gioui.org/font"
	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"consen-scribble/internal/git"
)

// diffPane shows a diff: vertical and horizontal scrolling, selection of
// whole lines with the mouse, copy.
type diffPane struct {
	list     widget.List
	doc      *diffDoc
	x        int // horizontal scroll, px
	from, to int // selected rows, from = where the selection started; -1 = none
	rowPx    int
	height   int
	extra    func() []menuItem // more entries for the context menu
}

func (p *diffPane) setDoc(d *diffDoc) {
	if d == p.doc {
		return
	}
	// The same file again (after staging): keep the position.
	if d == nil || p.doc == nil || d.path != p.doc.path {
		p.list.Position, p.x = layout.Position{}, 0
	}
	p.doc, p.from, p.to = d, -1, -1
}

// picked are the selected lines; a selected hunk header stands for its hunk.
// wholeHunks widens the selection to the hunks it touches.
func (p *diffPane) picked(wholeHunks bool) map[lineRef]bool {
	out := map[lineRef]bool{}
	if p.doc == nil || p.from < 0 || p.doc.plain {
		return out
	}
	hunks := map[int]bool{}
	for i := min(p.from, p.to); i <= max(p.from, p.to) && i < len(p.doc.refs); i++ {
		r := p.doc.refs[i]
		out[r] = true
		if wholeHunks || r.line < 0 {
			hunks[r.hunk] = true
		}
	}
	for _, r := range p.doc.refs {
		if hunks[r.hunk] {
			out[r] = true
		}
	}
	return out
}

func (p *diffPane) selected(i int) bool {
	return p.from >= 0 && i >= min(p.from, p.to) && i <= max(p.from, p.to)
}

// selection is the text of the selected rows, without the +/- column.
func (p *diffPane) selection() string {
	if p.doc == nil || p.from < 0 {
		return ""
	}
	var b strings.Builder
	for i := min(p.from, p.to); i <= max(p.from, p.to) && i < len(p.doc.rows); i++ {
		if r := p.doc.rows[i]; r.line != nil {
			b.WriteString(r.line.Text)
		} else {
			b.WriteString(r.header)
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func (u *ui) copyText(gtx layout.Context, s string) {
	if s != "" {
		gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(s))})
	}
}

func (u *ui) diffEvents(gtx layout.Context, p *diffPane) {
	n := len(p.doc.rows)
	rowAt := func(y float32) int {
		if p.rowPx == 0 {
			return 0
		}
		return min(max(p.list.Position.First+int(y+float32(p.list.Position.Offset))/p.rowPx, 0), n-1)
	}
	scrollBy := func(px int) {
		p.list.Position.Offset += px
		p.list.Position.BeforeEnd = true
	}
	all := func() { p.from, p.to = 0, n-1 }
	for {
		ev, ok := gtx.Event(
			pointer.Filter{Target: p, Kinds: pointer.Press | pointer.Drag | pointer.Scroll, ScrollX: pointer.ScrollRange{Min: -1e6, Max: 1e6}},
			key.FocusFilter{Target: p},
			key.Filter{Focus: p, Required: key.ModShortcut, Name: "C"}, key.Filter{Focus: p, Required: key.ModShortcut, Name: "A"},
			key.Filter{Focus: p, Name: key.NameUpArrow}, key.Filter{Focus: p, Name: key.NameDownArrow},
			key.Filter{Focus: p, Name: key.NameLeftArrow}, key.Filter{Focus: p, Name: key.NameRightArrow},
			key.Filter{Focus: p, Name: key.NamePageUp}, key.Filter{Focus: p, Name: key.NamePageDown},
			key.Filter{Focus: p, Name: key.NameHome}, key.Filter{Focus: p, Name: key.NameEnd},
		)
		if !ok {
			return
		}
		switch e := ev.(type) {
		case pointer.Event:
			switch {
			case e.Kind == pointer.Scroll:
				p.x += int(e.Scroll.X)
			case e.Kind == pointer.Press && e.Buttons.Contain(pointer.ButtonSecondary):
				gtx.Execute(key.FocusCmd{Tag: p})
				if i := rowAt(e.Position.Y); !p.selected(i) {
					p.from, p.to = i, i
				}
				var items []menuItem
				if p.extra != nil {
					items = append(p.extra(), menuSep)
				}
				u.openMenu(append(items,
					menuItem{label: tr("Copy"), do: func() { u.clip = p.selection() }},
					menuItem{label: tr("Select all"), do: all})...)
			case e.Kind == pointer.Press:
				gtx.Execute(key.FocusCmd{Tag: p})
				p.to = rowAt(e.Position.Y)
				if !e.Modifiers.Contain(key.ModShift) || p.from < 0 {
					p.from = p.to
				}
			case e.Kind == pointer.Drag && e.Buttons.Contain(pointer.ButtonPrimary) && p.from >= 0:
				p.to = rowAt(e.Position.Y)
				if e.Position.Y < 0 {
					scrollBy(-p.rowPx)
				} else if int(e.Position.Y) > p.height {
					scrollBy(p.rowPx)
				}
			}
		case key.Event:
			if e.State != key.Press {
				continue
			}
			switch e.Name {
			case "C":
				u.copyText(gtx, p.selection())
			case "A":
				all()
			case key.NameUpArrow:
				scrollBy(-p.rowPx)
			case key.NameDownArrow:
				scrollBy(p.rowPx)
			case key.NamePageUp:
				scrollBy(-p.height + p.rowPx)
			case key.NamePageDown:
				scrollBy(p.height - p.rowPx)
			case key.NameLeftArrow:
				p.x -= 3 * p.rowPx
			case key.NameRightArrow:
				p.x += 3 * p.rowPx
			case key.NameHome:
				p.list.Position = layout.Position{BeforeEnd: true}
			case key.NameEnd:
				p.list.Position = layout.Position{BeforeEnd: true, First: n}
			}
		}
	}
}

func (u *ui) diffView(gtx layout.Context, p *diffPane, d *diffDoc, err error, loading bool) layout.Dimensions {
	p.setDoc(d)
	msg, fg := "", colMuted
	switch {
	case err != nil:
		msg, fg = err.Error(), colError
	case d == nil && loading:
		msg = tr("Loading…")
	case d == nil:
		msg = tr("No file selected")
	case d.binary:
		msg = trf("Binary file: %s", d.path)
	case len(d.rows) == 0:
		msg = tr("No changes")
	}
	size := gtx.Constraints.Max
	gtx.Constraints = layout.Exact(size)
	if msg != "" {
		layout.UniformInset(12).Layout(gtx, u.label(msg, fg, font.Normal))
		return layout.Dimensions{Size: size}
	}
	p.list.Axis = layout.Vertical
	p.rowPx, p.height = gtx.Dp(codeHeight()), size.Y
	u.diffEvents(gtx, p)
	charW := u.charWidth(gtx)
	gutter := gtx.Dp(4) + int(float32(d.gutter())*charW)
	p.x = max(0, min(p.x, int(float32(d.cols+2)*charW)+gutter+gtx.Dp(scrollbarW)-size.X))

	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	st := clip.Rect{Max: image.Pt(max(0, size.X-gtx.Dp(scrollbarW)), size.Y)}.Push(gtx.Ops)
	event.Op(gtx.Ops, p)
	st.Pop()
	defer pointer.PassOp{}.Push(gtx.Ops).Pop()
	material.List(u.th, &p.list).Layout(gtx, len(d.rows), func(gtx layout.Context, i int) layout.Dimensions {
		return u.diffRow(gtx, p, i, charW, gutter)
	})
	return layout.Dimensions{Size: size}
}

// step moves to the next (1) or previous (-1) change.
func (p *diffPane) step(d int) {
	if p.doc == nil {
		return
	}
	changed := func(i int) bool {
		l := p.doc.rows[i].line
		return l != nil && (l.Kind == git.LineAdd || l.Kind == git.LineDelete)
	}
	at := p.to
	if at < 0 {
		at = p.list.Position.First
	}
	for i := at + d; i >= 0 && i < len(p.doc.rows); i += d {
		if changed(i) && (i == 0 || !changed(i-1)) {
			p.from, p.to = i, i
			p.list.Position = layout.Position{First: max(0, i-4), BeforeEnd: true}
			return
		}
	}
}

func (u *ui) diffRow(gtx layout.Context, p *diffPane, i int, charW float32, gutter int) layout.Dimensions {
	d := p.doc
	size := image.Pt(gtx.Constraints.Max.X, p.rowPx)
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	r, sel := d.rows[i], p.selected(i)
	at := func(col int) int { return gtx.Dp(4) + int(float32(col)*charW) }
	// The numbers are on a gray strip; the colour of a change is only behind
	// its text.
	strip := at(d.numbers())
	if r.file || r.line != nil && d.numbers() == 0 {
		strip = 0
	}
	if r.line == nil {
		paint.FillShape(gtx.Ops, rgb(colours.gutter), clip.Rect{Max: image.Pt(strip, size.Y)}.Op())
		if sel {
			paint.FillShape(gtx.Ops, colSelText, clip.Rect{Min: image.Pt(strip, 0), Max: size}.Op())
		}
		fg := rgb(colours.hunk)
		if r.file {
			fg = colFg
		}
		defer clip.Rect{Min: image.Pt(at(d.numbers()), 0), Max: size}.Push(gtx.Ops).Pop()
		u.code(gtx, r.header, at(d.numbers())-p.x, fg)
		return layout.Dimensions{Size: size}
	}
	bg, change := colBg, true
	switch r.line.Kind {
	case git.LineAdd:
		bg = colAdd
	case git.LineDelete:
		bg = colDel
	default:
		change = false
	}
	if sel {
		fill(gtx, colSelText, size)
	} else if change {
		_, end := expand(r.line.Text, 0)
		w := gutter + int(float32(end)*charW) - p.x
		paint.FillShape(gtx.Ops, bg, clip.Rect{Max: image.Pt(min(max(w, gutter), size.X), size.Y)}.Op())
	}
	num := func(n, col int) {
		if n > 0 {
			s := strconv.Itoa(n)
			u.code(gtx, s, at(col+d.digits-len(s)), colMuted)
		}
	}
	if d.plain {
		num(r.line.NewLine, 0)
	} else {
		num(r.line.OldLine, 0)
		num(r.line.NewLine, d.digits+1)
	}
	sign := r.line.Prefix
	if sign == "" && r.line.Kind == git.LineAdd {
		sign = "+"
	} else if sign == "" && r.line.Kind == git.LineDelete {
		sign = "-"
	}
	if sign != "" {
		u.code(gtx, sign, at(d.numbers()), colFg)
	}
	defer clip.Rect{Min: image.Pt(gutter, 0), Max: size}.Push(gtx.Ops).Pop()
	if r.line.Kind == git.LineNoEOL {
		u.code(gtx, r.line.Text, gutter-p.x, colMuted)
		return layout.Dimensions{Size: size}
	}
	for _, s := range d.spans(i) {
		x := gutter + int(float32(s.col)*charW) - p.x
		if x > size.X {
			break
		}
		if float32(x)+float32(len(s.text))*charW < float32(gutter) {
			continue
		}
		u.code(gtx, s.text, x, s.fg)
	}
	return layout.Dimensions{Size: size}
}
