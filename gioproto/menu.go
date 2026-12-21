package main

import (
	"image"
	"image/color"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
)

const (
	menuRowH = unit.Dp(22)
	menuSepH = unit.Dp(7)
)

// Values of menuItem.check; 0 = the item is no check box.
const (
	checkOff = 1
	checkOn  = 2
)

type menuItem struct {
	label    string
	do       func()
	danger   bool
	disabled bool
	sep      bool
	head     bool // title of a group
	icon     string
	keys     string // shortcut, only shown
	check    int
	sub      func() []menuItem // submenu
}

var menuSep = menuItem{sep: true}

type menu struct {
	at    image.Point
	items []menuItem
	state []widget.Clickable
	list  layout.List
	bar   int   // 1 + index in the menu bar; 0 = a context menu
	sub   *menu // open submenu
	subOf int   // its item
	cur   int   // item chosen with the keyboard, -1 = none
}

func newMenu(at image.Point, items []menuItem) *menu {
	return &menu{at: at, items: items, state: make([]widget.Clickable, len(items)), cur: -1}
}

// openMenu opens a menu at the pointer.
func (u *ui) openMenu(items ...menuItem) {
	if len(items) > 0 {
		u.menu = newMenu(u.mouse, items)
	}
}

// blocker covers the window under a menu or dialog, so that nothing behind it
// gets pointer input. It reports a press on it.
func blocker(gtx layout.Context, tag event.Tag) (pressed bool) {
	all := pointer.ScrollRange{Min: -1e6, Max: 1e6}
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: tag, Kinds: pointer.Press | pointer.Move | pointer.Scroll, ScrollX: all, ScrollY: all})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok && e.Kind == pointer.Press {
			pressed = true
		}
	}
	st := clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops)
	event.Op(gtx.Ops, tag)
	st.Pop()
	return pressed
}

// last is the innermost open submenu.
func (m *menu) last() *menu {
	for m.sub != nil {
		m = m.sub
	}
	return m
}

func (u *ui) choose(it *menuItem) {
	u.menu = nil
	if it.do != nil {
		it.do()
	}
}

func (u *ui) menuKeys(gtx layout.Context, m *menu) {
	for u.menu == m {
		e, ok := nextKey(gtx, keyFilter{Name: key.NameEscape}, keyFilter{Name: key.NameUpArrow}, keyFilter{Name: key.NameDownArrow},
			keyFilter{Name: key.NameLeftArrow}, keyFilter{Name: key.NameRightArrow}, keyFilter{Name: key.NameReturn})
		if !ok {
			return
		}
		l := m.last()
		switch e.Name {
		case key.NameEscape:
			u.menu = nil
		case key.NameUpArrow, key.NameDownArrow:
			d, n := 1, len(l.items)
			if e.Name == key.NameUpArrow {
				d = n - 1
				l.cur = max(l.cur, 0)
			}
			for range n {
				l.cur = (l.cur + d) % n
				if it := &l.items[l.cur]; !it.sep && !it.head && !it.disabled {
					break
				}
			}
		case key.NameLeftArrow:
			for p := m; p.sub != nil; p = p.sub {
				if p.sub == l {
					p.sub = nil
					break
				}
			}
		default:
			if l.cur < 0 {
				continue
			}
			if it := &l.items[l.cur]; it.sub != nil {
				l.sub, l.subOf = newMenu(image.Point{}, it.sub()), l.cur
				l.sub.cur = 0
			} else if e.Name == key.NameReturn && !it.disabled {
				u.choose(it)
			}
		}
	}
}

func (u *ui) menuLayer(gtx layout.Context) {
	m := u.menu
	if m == nil {
		return
	}
	for l := m; l != nil; l = l.sub {
		for i := range l.items {
			it := &l.items[i]
			if l.state[i].Clicked(gtx) && it.sub == nil {
				u.choose(it)
				return
			}
		}
	}
	u.menuKeys(gtx, m)
	if blocker(gtx, m) {
		u.menu = nil
	}
	if u.menu != m {
		return
	}
	at := m.at
	left := 0 // where a submenu opens when there is no room on the right
	for l := m; l != nil; l = l.sub {
		at, left = u.drawMenu(gtx, l, at, left)
	}
}

func (it *menuItem) height(gtx layout.Context) int {
	if it.sep {
		return gtx.Dp(menuSepH)
	}
	return gtx.Dp(menuRowH)
}

// drawMenu returns where its submenu goes.
func (u *ui) drawMenu(gtx layout.Context, m *menu, at image.Point, left int) (image.Point, int) {
	win, pad := gtx.Constraints.Max, gtx.Dp(3)
	labelX := gtx.Dp(32)
	measure := func(s string) int {
		g := gtx
		g.Constraints.Max = image.Pt(1e5, gtx.Dp(menuRowH))
		rec := op.Record(gtx.Ops)
		defer rec.Stop()
		return u.cell(g, s, 0, 1e5, colFg)
	}
	w, keysW, h := 0, 0, 2*pad
	for i := range m.items {
		it := &m.items[i]
		it.keys = keyOf(prefs.Hotkeys, it.keys)
		w, keysW = max(w, measure(it.label)), max(keysW, measure(it.keys))
		h += it.height(gtx)
	}
	w = min(labelX+w+gtx.Dp(24)+keysW+gtx.Dp(20), gtx.Dp(640), win.X)
	h = min(h, win.Y)
	x, y := at.X, at.Y
	if x+w > win.X {
		x = win.X - w
		if left > 0 {
			x = left - w
		}
	}
	x, y = max(0, x), max(0, min(y, win.Y-h))

	// Moving over an item opens its submenu and closes the others.
	for i := range m.items {
		it := &m.items[i]
		if !m.state[i].Hovered() || it.disabled {
			continue
		}
		m.cur = i
		if it.sub == nil {
			m.sub = nil
		} else if m.sub == nil || m.subOf != i {
			m.sub, m.subOf = newMenu(image.Point{}, it.sub()), i
		}
	}

	size := image.Pt(w, h)
	defer op.Offset(image.Pt(x, y)).Push(gtx.Ops).Pop()
	shadow := clip.Rect{Min: image.Pt(gtx.Dp(3), gtx.Dp(3)), Max: size.Add(image.Pt(gtx.Dp(3), gtx.Dp(3)))}
	paint.FillShape(gtx.Ops, shade(40), shadow.Op())
	fill(gtx, colBg, size)
	frame(gtx, size)
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	defer op.Offset(image.Pt(pad, pad)).Push(gtx.Ops).Pop()
	m.list.Axis = layout.Vertical
	gtx.Constraints = layout.Exact(image.Pt(w-2*pad, h-2*pad))
	m.list.Layout(gtx, len(m.items), func(gtx layout.Context, i int) layout.Dimensions {
		it := &m.items[i]
		size := image.Pt(w-2*pad, it.height(gtx))
		gtx.Constraints = layout.Exact(size)
		if it.sep {
			paint.FillShape(gtx.Ops, colBorder, clip.Rect{Min: image.Pt(labelX-pad, size.Y/2), Max: image.Pt(size.X, size.Y/2+1)}.Op())
			return layout.Dimensions{Size: size}
		}
		if it.head {
			u.cellW(gtx, it.label, gtx.Dp(8), size.X, colFg, font.Bold)
			return layout.Dimensions{Size: size}
		}
		fg := colFg
		if it.danger {
			fg = colError
		}
		if it.disabled {
			gtx, fg = gtx.Disabled(), colMuted
		}
		return m.state[i].Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			if (m.state[i].Hovered() || m.cur == i || m.sub != nil && m.subOf == i) && !it.disabled {
				fill(gtx, colSel, size)
			}
			iy := (size.Y - gtx.Dp(16)) / 2
			if it.check == checkOn {
				u.tick(gtx, gtx.Dp(7), iy)
			} else if it.icon != "" {
				u.iconSized(gtx, it.icon, gtx.Dp(5), iy, 16, it.disabled)
			}
			u.cell(gtx, it.label, labelX-pad, size.X-labelX, fg)
			if it.keys != "" {
				u.cell(gtx, it.keys, size.X-keysW-gtx.Dp(16), keysW+1, fg)
			}
			if it.sub != nil {
				a, cx, cy := float32(gtx.Dp(4)), float32(size.X-gtx.Dp(10)), float32(size.Y)/2
				p := shapePath(gtx, true, f32.Pt(cx, cy-a), f32.Pt(cx+a, cy), f32.Pt(cx, cy+a))
				paint.FillShape(gtx.Ops, fg, clip.Outline{Path: p}.Op())
			}
			return layout.Dimensions{Size: size}
		})
	})
	if m.sub == nil {
		return image.Point{}, 0
	}
	sy := y - m.list.Position.Offset
	for i := m.list.Position.First; i < m.subOf; i++ {
		sy += m.items[i].height(gtx)
	}
	return image.Pt(x+w-pad, sy), x + pad
}

// tick is the mark of a checked menu item or check box.
func (u *ui) tick(gtx layout.Context, x, y int) { u.tickIn(gtx, x, y, colFg) }

func (u *ui) tickIn(gtx layout.Context, x, y int, fg color.NRGBA) {
	at := func(dx, dy float32) f32.Point {
		k := gtx.Metric.PxPerDp
		return f32.Pt(float32(x)+dx*k, float32(y)+dy*k)
	}
	p := shapePath(gtx, false, at(2, 8.5), at(5, 11.5), at(11, 4.5))
	paint.FillShape(gtx.Ops, fg, clip.Stroke{Path: p, Width: 1.6 * gtx.Metric.PxPerDp}.Op())
}
