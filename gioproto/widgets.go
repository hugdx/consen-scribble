package main

import (
	"image"
	"image/color"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

// button is a named push button. Its state lives in ui.clicks under id.
type button struct {
	id, label string
	icon      string
	primary   bool
	danger    bool
	disabled  bool
	width     unit.Dp // 0 = as wide as the text
	do        func()
}

func (u *ui) click(id string) *widget.Clickable {
	c := u.clicks[id]
	if c == nil {
		c = new(widget.Clickable)
		u.clicks[id] = c
	}
	return c
}

// measure is the width of a text.
func (u *ui) measure(gtx layout.Context, s string) int {
	gtx.Constraints = layout.Constraints{Max: image.Pt(1e5, 1e5)}
	rec := op.Record(gtx.Ops)
	defer rec.Stop()
	return u.cell(gtx, s, 0, 1e5, colFg)
}

// button draws a Windows push button.
func (u *ui) button(b button) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		c := u.click(b.id)
		fg := colFg
		if b.disabled {
			gtx, fg = gtx.Disabled(), colMuted
		}
		for c.Clicked(gtx) {
			if !b.disabled && b.do != nil {
				b.do()
			}
		}
		tw := u.measure(gtx, b.label)
		icon := 0
		if b.icon != "" {
			icon = gtx.Dp(20)
		}
		size := image.Pt(max(tw+icon+gtx.Dp(22), gtx.Dp(b.width)), gtx.Dp(25))
		if b.width == 0 && len(b.label) > 2 {
			size.X = max(size.X, gtx.Dp(75))
		}
		size.X = min(size.X, max(gtx.Constraints.Max.X, gtx.Dp(20)))
		gtx.Constraints = layout.Exact(size)
		return c.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			semantic.Button.Add(gtx.Ops)
			box := clip.UniformRRect(image.Rectangle{Max: size}, gtx.Dp(3))
			bg, line := colButton, colBorder
			if c.Hovered() && !b.disabled {
				bg, line = colSel, colPrimary
			}
			if b.primary {
				line = colPrimary
			}
			if b.danger && !b.disabled {
				fg, line = colError, colError
			}
			paint.FillShape(gtx.Ops, bg, box.Op(gtx.Ops))
			paint.FillShape(gtx.Ops, line, clip.Stroke{Path: box.Path(gtx.Ops), Width: 1}.Op())
			if b.icon != "" {
				u.iconSized(gtx, b.icon, gtx.Dp(6), (size.Y-gtx.Dp(16))/2, 16, b.disabled)
			}
			u.cell(gtx, b.label, max(icon+(size.X-icon-tw)/2, gtx.Dp(4)), size.X-icon, fg)
			return layout.Dimensions{Size: size}
		})
	}
}

// buttons lays buttons out in a row with gaps.
func (u *ui) buttons(gtx layout.Context, list ...button) layout.Dimensions {
	var kids []layout.FlexChild
	for i, b := range list {
		if i > 0 {
			kids = append(kids, layout.Rigid(layout.Spacer{Width: 6}.Layout))
		}
		kids = append(kids, layout.Rigid(u.button(b)))
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, kids...)
}

// wrapped lays buttons out in as many lines as they need.
func (u *ui) wrapped(gtx layout.Context, list []button) layout.Dimensions {
	gap, width := gtx.Dp(6), gtx.Constraints.Max.X
	gtx.Constraints.Min = image.Point{}
	x, y, line := 0, 0, 0
	for _, b := range list {
		rec := op.Record(gtx.Ops)
		d := u.button(b)(gtx)
		call := rec.Stop()
		if x > 0 && x+d.Size.X > width {
			x, y, line = 0, y+line+gap, 0
		}
		st := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		st.Pop()
		x, line = x+d.Size.X+gap, max(line, d.Size.Y)
	}
	return layout.Dimensions{Size: image.Pt(width, y+line)}
}

// input draws an editor in a box.
func (u *ui) input(e *widget.Editor, hint string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return boxed(gtx, colBg, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.UniformInset(4).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				st := material.Editor(u.th, e, hint)
				st.TextSize, st.HintColor, st.SelectionColor = uiSize, colMuted, colSelText
				return layoutEditor(gtx, u.th.Shaper, st)
			})
		})
	}
}

func boxed(gtx layout.Context, bg color.NRGBA, w layout.Widget) layout.Dimensions {
	m := op.Record(gtx.Ops)
	d := w(gtx)
	call := m.Stop()
	fill(gtx, bg, d.Size)
	call.Add(gtx.Ops)
	frame(gtx, d.Size)
	return d
}
