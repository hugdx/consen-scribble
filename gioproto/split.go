package main

import (
	"image"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
)

// splitMin is the least size of a pane: the tab strip stays in reach.
const splitMin = unit.Dp(30)

// split lays two widgets out next to each other with a line between them that
// can be dragged.
type split struct {
	axis  layout.Axis
	ratio float32 // share of the first widget
	fixed bool    // the first widget keeps its size when the window grows
	grab  float32 // distance from the line to the pointer when the drag started
	total int     // size in the last frame
	first float32 // size of the first widget in the last frame, for fixed
}

func (s *split) layout(gtx layout.Context, a, b layout.Widget) layout.Dimensions {
	size := gtx.Constraints.Max
	total := max(s.axis.Convert(size).X-1, 1)
	if s.fixed && s.total > 0 && total != s.total {
		s.ratio = s.first / float32(total)
	}
	least := min(gtx.Dp(splitMin), total/2)
	place := func(want float32) int { return min(max(int(want+0.5), least), total-least) }
	first := place(float32(total) * s.ratio)
	if s.total == 0 {
		s.first = float32(first)
	}
	s.total = total
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: s, Kinds: pointer.Press | pointer.Drag})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		pos := e.Position.X
		if s.axis == layout.Vertical {
			pos = e.Position.Y
		}
		if e.Kind == pointer.Press {
			s.grab = pos - float32(first)
			continue
		}
		first = place(pos - s.grab)
		s.first = float32(first)
		s.ratio = s.first / float32(total)
	}
	part := func(off, length int, w layout.Widget) {
		gtx := gtx
		sz := s.axis.Convert(image.Pt(max(length, 0), s.axis.Convert(size).Y))
		gtx.Constraints = layout.Exact(sz)
		defer op.Offset(s.axis.Convert(image.Pt(off, 0))).Push(gtx.Ops).Pop()
		defer clip.Rect{Max: sz}.Push(gtx.Ops).Pop()
		w(gtx)
	}
	part(0, first, a)
	part(first, 1, func(gtx layout.Context) layout.Dimensions {
		fill(gtx, colBorder, gtx.Constraints.Max)
		return layout.Dimensions{Size: gtx.Constraints.Max}
	})
	part(first+1, total-first, b)

	grip := gtx.Dp(4) // on each side of the line
	area := clip.Rect{Min: s.axis.Convert(image.Pt(first-grip, 0)), Max: s.axis.Convert(image.Pt(first+grip+1, s.axis.Convert(size).Y))}.Push(gtx.Ops)
	event.Op(gtx.Ops, s)
	if s.axis == layout.Horizontal {
		pointer.CursorColResize.Add(gtx.Ops)
	} else {
		pointer.CursorRowResize.Add(gtx.Ops)
	}
	area.Pop()
	return layout.Dimensions{Size: size}
}
