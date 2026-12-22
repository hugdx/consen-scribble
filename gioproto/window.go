package main

import (
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

const (
	titleH = unit.Dp(30)
	// processDelay is how long an operation runs before its output is shown.
	processDelay = 400 * time.Millisecond
)

func shade(a uint8) color.NRGBA { return color.NRGBA{A: a} }

// windowSpec describes a window drawn inside the window of the app.
type windowSpec struct {
	title string
	w, h  unit.Dp // h 0 = as high as the content
	close func()  // nil = no close button
}

// window draws a centred window over the rest.
func (u *ui) window(gtx layout.Context, s windowSpec, body layout.Widget) {
	win := gtx.Constraints.Max
	fill(gtx, shade(60), win)
	w := min(gtx.Dp(s.w), win.X)
	gtx.Constraints = layout.Constraints{Min: image.Pt(w, 0), Max: image.Pt(w, win.Y*95/100)}
	if s.h > 0 {
		h := min(gtx.Dp(s.h), win.Y)
		gtx.Constraints = layout.Exact(image.Pt(w, h))
	}
	rec := op.Record(gtx.Ops)
	d := layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.titleBar(gtx, s.title, s.close) }),
		layout.Flexed(1, body))
	call := rec.Stop()
	defer op.Offset(image.Pt((win.X-d.Size.X)/2, (win.Y-d.Size.Y)/2)).Push(gtx.Ops).Pop()
	o := gtx.Dp(6)
	paint.FillShape(gtx.Ops, shade(50), clip.UniformRRect(image.Rectangle{Min: image.Pt(o/2, o), Max: d.Size.Add(image.Pt(o/2, o))}, o).Op(gtx.Ops))
	fill(gtx, colBg, d.Size)
	call.Add(gtx.Ops)
	paint.FillShape(gtx.Ops, colMuted, clip.Stroke{Path: clip.Rect{Max: d.Size}.Path(), Width: 1}.Op())
}

func (u *ui) titleBar(gtx layout.Context, title string, close func()) layout.Dimensions {
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(titleH))
	fill(gtx, rgb(colours.title), size)
	gtx.Constraints = layout.Exact(size)
	u.icon(gtx, "app", gtx.Dp(8), (size.Y-gtx.Dp(16))/2)
	bw := gtx.Dp(44)
	u.cell(gtx, title, gtx.Dp(30), size.X-bw-gtx.Dp(36), colFg)
	if close != nil {
		c := u.click("window.close." + title)
		for c.Clicked(gtx) {
			close()
		}
		defer op.Offset(image.Pt(size.X-bw, 0)).Push(gtx.Ops).Pop()
		gtx.Constraints = layout.Exact(image.Pt(bw, size.Y))
		c.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			semantic.LabelOp(tr("Close")).Add(gtx.Ops)
			fg := colFg
			if c.Hovered() {
				fill(gtx, rgb(0xc42b1c), gtx.Constraints.Max)
				fg = rgb(0xffffff)
			}
			u.cross(gtx, gtx.Constraints.Max.Div(2), 5, fg)
			return layout.Dimensions{Size: gtx.Constraints.Max}
		})
	}
	return layout.Dimensions{Size: size}
}

func (u *ui) cross(gtx layout.Context, at image.Point, r unit.Dp, fg color.NRGBA) {
	c, d := layout.FPt(at), layout.FPt(image.Pt(gtx.Dp(r), gtx.Dp(r)))
	e := d
	e.Y = -e.Y
	for _, v := range []f32.Point{d, e} {
		paint.FillShape(gtx.Ops, fg, clip.Stroke{Path: shapePath(gtx, false, c.Sub(v), c.Add(v)), Width: gtx.Metric.PxPerDp}.Op())
	}
}

// footer is the gray strip with buttons at the bottom of a window.
func (u *ui) footer(gtx layout.Context, list ...button) layout.Dimensions {
	return background(gtx, colBg2, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, 0)
		return layout.UniformInset(9).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.E.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.buttons(gtx, list...) })
		})
	})
}

// radio is one option of several.
func (u *ui) radio(id, label string, on, disabled bool, do func()) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		c, fg := u.click(id), colFg
		if disabled {
			gtx, fg = gtx.Disabled(), colMuted
		}
		for c.Clicked(gtx) {
			do()
		}
		return c.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = image.Point{}
			h := gtx.Dp(20)
			rec := op.Record(gtx.Ops)
			g := gtx
			g.Constraints.Max.Y = h
			w := u.cell(g, label, gtx.Dp(20), gtx.Constraints.Max.X, fg)
			call := rec.Stop()
			s, top := gtx.Dp(13), (h-gtx.Dp(13))/2
			box := image.Rect(1, top, 1+s, top+s)
			ring, width := colMuted, float32(1)
			if on {
				ring, width = colPrimary, float32(gtx.Dp(4))
				box = box.Inset(gtx.Dp(2))
			}
			if disabled {
				ring = colBorder
			}
			paint.FillShape(gtx.Ops, ring, clip.Stroke{Path: clip.Ellipse(box).Path(gtx.Ops), Width: width}.Op())
			call.Add(gtx.Ops)
			return layout.Dimensions{Size: image.Pt(gtx.Dp(20)+w, h)}
		})
	}
}

func (u *ui) checkbox(v *widget.Bool, label string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		fg := colFg
		if !gtx.Enabled() {
			fg = colMuted
		}
		return v.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			semantic.CheckBox.Add(gtx.Ops)
			gtx.Constraints.Min = image.Point{}
			h := gtx.Dp(20)
			rec := op.Record(gtx.Ops)
			g := gtx
			g.Constraints.Max.Y = h
			w := u.cell(g, label, gtx.Dp(20), gtx.Constraints.Max.X, fg)
			call := rec.Stop()
			s, top := gtx.Dp(14), (h-gtx.Dp(14))/2
			box := clip.UniformRRect(image.Rect(1, top, 1+s, top+s), gtx.Dp(3))
			if v.Value {
				paint.FillShape(gtx.Ops, colPrimary, box.Op(gtx.Ops))
				u.tickIn(gtx, 2, top, rgb(0xffffff))
			} else {
				paint.FillShape(gtx.Ops, colMuted, clip.Stroke{Path: box.Path(gtx.Ops), Width: 1}.Op())
			}
			call.Add(gtx.Ops)
			return layout.Dimensions{Size: image.Pt(gtx.Dp(20)+w, h)}
		})
	}
}

// plainInput is a one-line box like those of Windows.
func (u *ui) plainInput(gtx layout.Context, e *widget.Editor, hint string) layout.Dimensions {
	size := gtx.Constraints.Max
	bg, fg := colBg, colFg
	if !gtx.Enabled() {
		bg, fg = colBg2, colMuted
	}
	fill(gtx, bg, size)
	frame(gtx, size)
	if gtx.Focused(e) {
		paint.FillShape(gtx.Ops, colPrimary, clip.Rect{Min: image.Pt(0, size.Y-gtx.Dp(1)), Max: size}.Op())
	}
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	x := gtx.Dp(4)
	gtx.Constraints = layout.Constraints{Min: image.Pt(size.X-2*x, 0), Max: image.Pt(size.X-2*x, size.Y)}
	st := material.Editor(u.th, e, hint)
	st.TextSize, st.Color, st.HintColor, st.SelectionColor = uiSize, fg, colMuted, colSelText
	rec := op.Record(gtx.Ops)
	d := layoutEditor(gtx, u.th.Shaper, st)
	call := rec.Stop()
	defer op.Offset(image.Pt(x, middle(gtx, size.Y, d))).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
	return layout.Dimensions{Size: size}
}

// middle is the offset that puts a line of text in the middle of h: the
// heights of fonts differ, the place of the baseline does not.
func middle(gtx layout.Context, h int, d layout.Dimensions) int {
	return h/2 + int(float32(gtx.Sp(uiSize))*0.36) - (d.Size.Y - d.Baseline)
}

// combo is a box with a button that lists the options. Without e only the
// combo draws a selection box as Git Extensions draws one: a closed field
// with a chevron, and while it is open the option list hangs directly below
// the field at the same width. The current value is highlighted in solid
// blue; a press outside the list closes it again.
func (u *ui) combo(gtx layout.Context, id string, e *widget.Editor, show string, options func() []menuItem) layout.Dimensions {
	w := gtx.Constraints.Max.X
	h := gtx.Dp(24)
	bw := gtx.Dp(22)
	items := options()
	seq, open := u.drops[id]

	// A press made while the list is open is judged after the rows have seen
	// it, at the end of the frame: one that landed outside closes the list.
	if open && pressSeq > seq {
		u.drops[id] = pressSeq
		u.dropPend[id] = true
	}

	// The closed field: the value (or the editor) with the chevron at the right.
	box := image.Pt(w, h)
	if e != nil {
		u.plainInput(gtx, e, "")
	} else {
		bg := colBg
		if open {
			bg = colSel
		}
		fill(gtx, bg, box)
		frame(gtx, box)
		u.cell(gtx, show, gtx.Dp(5), w-bw-gtx.Dp(8), colFg)
	}
	arrow := box // without an editor the whole field opens the list
	if e != nil {
		arrow = image.Pt(bw, h)
	}
	c := u.click(id)
	for c.Clicked(gtx) {
		if open {
			delete(u.drops, id)
			delete(u.dropPend, id)
			open = false
		} else if u.dropClosed[id] != pressSeq { // the press that just closed it
			if u.drops == nil {
				u.drops, u.dropPend, u.dropClosed = map[string]int{}, map[string]bool{}, map[string]int{}
			}
			u.drops[id] = pressSeq
			open = true
		}
	}
	defer op.Offset(image.Pt(box.X-arrow.X, 0)).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(arrow)
	c.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.LabelOp(id).Add(gtx.Ops)
		if c.Hovered() {
			paint.FillShape(gtx.Ops, colPrimary, clip.Stroke{Path: clip.Rect{Max: arrow}.Path(), Width: 1}.Op())
		}
		u.chevron(gtx, arrow.X-bw/2, arrow.Y/2, true, colFg)
		return layout.Dimensions{Size: arrow}
	})
	if !open {
		return layout.Dimensions{Size: image.Pt(w, h)}
	}

	// The open list: one row per option, at the width of the field, hanging
	// directly below it.
	picked := -1
	list := op.Offset(image.Pt(0, h)).Push(gtx.Ops) // the list starts below the field
	for i := range items {
		it := &items[i]
		rc := u.click("drop." + id + "." + strconv.Itoa(i))
		// Clicked must be asked before Layout: Layout updates the widget and
		// throws the click away, so a Clicked inside its content never sees
		// one. The field above and the menu rows do the same.
		if rc.Clicked(gtx) {
			picked = i
		}
		row := op.Offset(image.Pt(0, i*h)).Push(gtx.Ops)
		rgtx := gtx
		size := image.Pt(w, h)
		rgtx.Constraints = layout.Exact(size)
		rc.Layout(rgtx, func(gtx layout.Context) layout.Dimensions {
			bg, fg := colBg, colFg
			switch {
			case it.label == show:
				bg, fg = colPrimary, rgb(0xffffff)
			case rc.Hovered():
				bg = colSel
			}
			fill(gtx, bg, size)
			u.cell(gtx, it.label, gtx.Dp(6), w-gtx.Dp(12), fg)
			return layout.Dimensions{Size: size}
		})
		row.Pop()
	}
	list.Pop()
	frame(gtx, image.Pt(w, len(items)*h))
	// A press that landed while the list was open is judged here, after the
	// rows have seen it: one that missed every row closes the list. No filter
	// is registered over the list for this: a hit node registered after the
	// rows makes the hit test skip them, and no row would ever be pressed.
	if u.dropPend[id] {
		u.dropPend[id] = false
		inside := false
		for i := range items {
			if rc := u.clicks["drop."+id+"."+strconv.Itoa(i)]; rc != nil && rc.Pressed() {
				inside = true
				break
			}
		}
		if !inside {
			delete(u.drops, id)
			u.dropClosed[id] = pressSeq
		}
	}
	if picked >= 0 {
		delete(u.drops, id)
		delete(u.dropPend, id)
		items[picked].do()
	}
	return layout.Dimensions{Size: image.Pt(w, h+len(items)*h)}
}

// group draws a titled box around w.
func (u *ui) group(title string, w layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		half := gtx.Dp(8)
		rec := op.Record(gtx.Ops)
		d := layout.Inset{Top: 20, Bottom: 8, Left: 10, Right: 10}.Layout(gtx, w)
		call := rec.Stop()
		d.Size.X = gtx.Constraints.Max.X
		box := clip.UniformRRect(image.Rectangle{Min: image.Pt(0, half), Max: d.Size}, gtx.Dp(2))
		paint.FillShape(gtx.Ops, colBorder, clip.Stroke{Path: box.Path(gtx.Ops), Width: 1}.Op())
		g := gtx
		g.Constraints.Max.Y = 2 * half
		rec = op.Record(gtx.Ops)
		tw := u.cell(g, title, gtx.Dp(12), gtx.Constraints.Max.X, colFg)
		text := rec.Stop()
		paint.FillShape(gtx.Ops, colBg, clip.Rect{Min: image.Pt(gtx.Dp(9), 0), Max: image.Pt(gtx.Dp(15)+tw, 2*half)}.Op())
		text.Add(gtx.Ops)
		call.Add(gtx.Ops)
		return d
	}
}

// link is blue text that can be clicked.
func (u *ui) link(gtx layout.Context, id, s string, do func()) layout.Dimensions {
	c := u.click(id)
	for c.Clicked(gtx) {
		do()
	}
	return c.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		pointer.CursorPointer.Add(gtx.Ops)
		d := u.oneLine(s, colAccent, font.Normal)(gtx)
		y := d.Size.Y - gtx.Dp(2)
		paint.FillShape(gtx.Ops, colAccent, clip.Rect{Min: image.Pt(0, y), Max: image.Pt(d.Size.X, y+1)}.Op())
		return d
	})
}

// submitted reports whether Enter was pressed in e.
func submitted(gtx layout.Context, e *widget.Editor) (enter bool) {
	for {
		ev, ok := e.Update(gtx)
		if !ok {
			return enter
		}
		if _, ok := ev.(widget.SubmitEvent); ok {
			redraw(gtx)
			enter = true
		}
	}
}

// tildePath shortens the home folder to ~.
func tildePath(p string) string {
	p = filepath.FromSlash(p)
	if home, err := os.UserHomeDir(); err == nil && home != "" && len(p) > len(home) && strings.EqualFold(p[:len(home)], home) && os.IsPathSeparator(p[len(home)]) {
		return "~" + p[len(home):]
	}
	return p
}

type keyFilter = key.Filter

// nextKey returns the next press of one of the keys.
func nextKey(gtx layout.Context, filters ...keyFilter) (key.Event, bool) {
	list := make([]event.Filter, len(filters))
	for i, f := range filters {
		list[i] = f
	}
	for {
		ev, ok := gtx.Event(list...)
		if !ok {
			return key.Event{}, false
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			redraw(gtx)
			return e, true
		}
	}
}

func clipRect(gtx layout.Context, size image.Point) clip.Stack {
	return clip.Rect{Max: size}.Push(gtx.Ops)
}
