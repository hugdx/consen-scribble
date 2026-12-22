package main

import (
	"image"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

type rowKind int

const (
	rowClick   rowKind = iota // primary press
	rowDouble                 // second press on the same row
	rowContext                // secondary press
	rowMove                   // arrow keys; row is relative (+1, -1, ±page)
	rowEnter                  // Enter or Space
)

type rowEvent struct {
	kind rowKind
	row  int // -1: below the last row
	mods key.Modifiers
	x    int // of the pointer, in the list
}

const (
	doubleClick = 400 * time.Millisecond
	scrollbarW  = unit.Dp(12)
)

// rowList is a virtualized list of fixed-height rows. One input area covers
// the whole list and the row is computed from the pointer position, so rows
// need no state of their own.
type rowList struct {
	list    widget.List
	hover   int
	lastRow int
	lastAt  time.Duration
	rowPx   int
	glow    bool // the row under the pointer is lighter
}

func (l *rowList) rowAt(y float32, n int) int {
	if l.rowPx == 0 {
		return -1
	}
	i := l.list.Position.First + (int(y)+l.list.Position.Offset)/l.rowPx
	if i < 0 || i >= n {
		return -1
	}
	return i
}

// events returns the input since the last frame for a list of n rows.
func (l *rowList) events(gtx layout.Context, n int) []rowEvent {
	var out []rowEvent
	page := max(1, l.list.Position.Count-2)
	for {
		ev, ok := gtx.Event(
			pointer.Filter{Target: l, Kinds: pointer.Press | pointer.Move | pointer.Leave},
			key.FocusFilter{Target: l},
			key.Filter{Focus: l, Name: key.NameUpArrow, Optional: key.ModShift},
			key.Filter{Focus: l, Name: key.NameDownArrow, Optional: key.ModShift},
			key.Filter{Focus: l, Name: key.NamePageUp}, key.Filter{Focus: l, Name: key.NamePageDown},
			key.Filter{Focus: l, Name: key.NameHome}, key.Filter{Focus: l, Name: key.NameEnd},
			key.Filter{Focus: l, Name: key.NameReturn}, key.Filter{Focus: l, Name: key.NameSpace},
		)
		if !ok {
			if len(out) > 0 {
				redraw(gtx) // what is drawn before the list may depend on it
			}
			return out
		}
		switch e := ev.(type) {
		case key.Event:
			if e.State != key.Press {
				continue
			}
			switch e.Name {
			case key.NameReturn, key.NameSpace:
				out = append(out, rowEvent{kind: rowEnter, mods: e.Modifiers})
			default:
				d := map[key.Name]int{key.NameUpArrow: -1, key.NameDownArrow: 1, key.NamePageUp: -page, key.NamePageDown: page,
					key.NameHome: -n, key.NameEnd: n}[e.Name]
				out = append(out, rowEvent{kind: rowMove, row: d, mods: e.Modifiers})
			}
		case pointer.Event:
			switch e.Kind {
			case pointer.Leave:
				l.hover = -1
			case pointer.Move:
				l.hover = l.rowAt(e.Position.Y, n)
			case pointer.Press:
				row, x := l.rowAt(e.Position.Y, n), int(e.Position.X)
				gtx.Execute(key.FocusCmd{Tag: l})
				if e.Buttons.Contain(pointer.ButtonSecondary) {
					out = append(out, rowEvent{rowContext, row, e.Modifiers, x})
					continue
				}
				if !e.Buttons.Contain(pointer.ButtonPrimary) {
					continue
				}
				if row >= 0 && row == l.lastRow && e.Time-l.lastAt < doubleClick && e.Modifiers == 0 {
					l.lastRow = -1 // a third press starts over
					out = append(out, rowEvent{rowDouble, row, e.Modifiers, x})
					continue
				}
				l.lastRow, l.lastAt = row, e.Time
				out = append(out, rowEvent{rowClick, row, e.Modifiers, x})
			}
		}
	}
}

// show scrolls the least needed to bring row i into view.
func (l *rowList) show(i int) {
	p := &l.list.Position
	if i <= p.First {
		p.First, p.Offset, p.BeforeEnd = max(i, 0), 0, true
	} else if p.Count > 0 && i >= p.First+p.Count-1 {
		p.First, p.Offset, p.BeforeEnd = max(0, i-p.Count+2), 0, true
	}
}

func (l *rowList) layout(gtx layout.Context, th *material.Theme, n int, h unit.Dp, row func(gtx layout.Context, i int)) layout.Dimensions {
	l.list.Axis = layout.Vertical
	l.rowPx = gtx.Dp(h)
	size := gtx.Constraints.Max
	gtx.Constraints = layout.Exact(size)
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	// The scrollbar is outside the input area: dragging it is not a click.
	st := clip.Rect{Max: image.Pt(max(0, size.X-gtx.Dp(scrollbarW)), size.Y)}.Push(gtx.Ops)
	event.Op(gtx.Ops, l)
	st.Pop()
	// The list handles only scrolling; everything else falls through to the area above.
	defer pointer.PassOp{}.Push(gtx.Ops).Pop()
	material.List(th, &l.list).Layout(gtx, n, func(gtx layout.Context, i int) layout.Dimensions {
		rs := image.Pt(gtx.Constraints.Max.X, l.rowPx)
		gtx.Constraints = layout.Exact(rs)
		c := clip.Rect{Max: rs}.Push(gtx.Ops)
		if i == l.hover && l.glow {
			fill(gtx, colHover, rs)
		}
		row(gtx, i)
		c.Pop()
		return layout.Dimensions{Size: rs}
	})
	return layout.Dimensions{Size: size}
}
