package main

import (
	"image"
	"image/color"
	"os"
	"os/exec"
	"strings"
	"sync"

	"gioui.org/app"
	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/gesture"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

// winDecor draws the title bar of a window on Wayland desktops that leave it
// to the program (GNOME). Gio would draw one there itself, but always with the
// Go fonts, which lack Vietnamese letters such as "ặ" and "ấ"; this one uses
// the fonts and colours of the app. Elsewhere (X11, Windows, macOS, Wayland
// compositors that decorate windows) it does nothing.
type winDecor struct {
	on      bool
	cfg     app.Config
	buttons map[system.Action]*widget.Clickable

	// Gio moves a window only while it is neither maximized nor fullscreen,
	// so a maximized window is restored by dragging its title bar (then it
	// moves with the next drag), and a double click toggles maximized.
	click   gesture.Click
	drag    gesture.Drag
	pressAt f32.Point
}

// event watches the events of w. Once w turns out to be a Wayland window,
// Gio's own title bar is switched off: on Wayland that option only decides
// whether Gio draws one, the compositor's choice is not changed.
func (d *winDecor) event(w *app.Window, e event.Event) {
	switch e := e.(type) {
	case app.ConfigEvent:
		d.cfg = e.Config
	default:
		if !d.on && waylandView(e) {
			d.on = true
			w.Option(app.Decorated(false))
		}
	}
}

// layout draws the title bar when the window needs one and body below it.
func (d *winDecor) layout(gtx layout.Context, th *material.Theme, w *app.Window, body func(gtx layout.Context)) {
	if !d.on || d.cfg.Decorated || d.cfg.Mode == app.Fullscreen {
		body(gtx)
		return
	}
	maximized := d.cfg.Mode == app.Maximized
	for a, clk := range d.buttons {
		if clk.Clicked(gtx) {
			if a == system.ActionMaximize && maximized {
				a = system.ActionUnmaximize
			}
			w.Perform(a)
		}
	}
	toggle := func() {
		if maximized {
			w.Perform(system.ActionUnmaximize)
		} else {
			w.Perform(system.ActionMaximize)
		}
		maximized = !maximized
	}
	for {
		e, ok := d.click.Update(gtx.Source)
		if !ok {
			break
		}
		if e.Kind == gesture.KindClick && e.NumClicks == 2 {
			toggle()
		}
	}
	for {
		e, ok := d.drag.Update(gtx.Metric, gtx.Source, gesture.Both)
		if !ok {
			break
		}
		switch e.Kind {
		case pointer.Press:
			d.pressAt = e.Position
		case pointer.Drag:
			if v := e.Position.Sub(d.pressAt); maximized && v.X*v.X+v.Y*v.Y > float32(gtx.Dp(8)*gtx.Dp(8)) {
				toggle()
			}
		}
	}
	c := barColors(!darkText(th.Palette.Fg), d.cfg.Focused)
	layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return d.bar(gtx, th, c, maximized)
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			body(gtx)
			return layout.Dimensions{Size: gtx.Constraints.Max}
		}))
	if !maximized {
		// GNOME parts windows by a shadow outside them, which a Gio window
		// cannot draw (it is opaque to its edges); a firmer outline than
		// libadwaita's 5% ring stands in for it, and in the dark look its
		// faint inner highlight too.
		size := gtx.Constraints.Max
		outlineRect(gtx, image.Rectangle{Max: size}, c.outline)
		if c.highlight.A > 0 {
			outlineRect(gtx, image.Rectangle{Max: size}.Inset(gtx.Dp(1)), c.highlight)
		}
	}
}

// outlineRect draws a one pixel line along the inside of r.
func outlineRect(gtx layout.Context, r image.Rectangle, c color.NRGBA) {
	w := gtx.Dp(1)
	for _, e := range []image.Rectangle{
		{Min: r.Min, Max: image.Pt(r.Max.X, r.Min.Y+w)},
		{Min: image.Pt(r.Min.X, r.Max.Y-w), Max: r.Max},
		{Min: image.Pt(r.Min.X, r.Min.Y+w), Max: image.Pt(r.Min.X+w, r.Max.Y-w)},
		{Min: image.Pt(r.Max.X-w, r.Min.Y+w), Max: image.Pt(r.Max.X, r.Max.Y-w)},
	} {
		paint.FillShape(gtx.Ops, c, clip.Rect(e).Op())
	}
}

// titleBar are the colours of a title bar.
type titleBar struct{ bg, fg, shade, outline, highlight color.NRGBA }

// barColors are the header bar colours of the GNOME style in use: Ubuntu's
// Yaru or upstream Adwaita (libadwaita 1.9), light or dark, for a focused or
// a backdrop window.
func barColors(dark, focused bool) titleBar {
	var c titleBar
	switch {
	case yaru() && dark:
		c = titleBar{bg: rgb(0x393939), fg: rgb(0xf7f7f7), shade: color.NRGBA{0, 0, 6, 92}}
		if !focused {
			c.bg = rgb(0x2c2c2c)
		}
	case yaru():
		c = titleBar{bg: rgb(0xfafafa), fg: rgb(0x3d3d3d), shade: color.NRGBA{0, 0, 6, 31}}
	case dark:
		c = titleBar{bg: rgb(0x2e2e32), fg: rgb(0xffffff), shade: color.NRGBA{0, 0, 6, 92}}
		if !focused {
			c.bg = rgb(0x222226)
		}
	default:
		c = titleBar{bg: rgb(0xffffff), fg: color.NRGBA{0, 0, 6, 204}, shade: color.NRGBA{0, 0, 6, 31}}
		if !focused {
			c.bg = rgb(0xfafafb)
		}
	}
	if dark {
		c.outline, c.highlight = color.NRGBA{0, 0, 0, 191}, color.NRGBA{255, 255, 255, 18}
	} else {
		c.outline = color.NRGBA{0, 0, 6, 77}
	}
	if !focused {
		c.fg.A = uint8(int(c.fg.A) * 55 / 100) // libadwaita's dim opacity
		c.outline.A = c.outline.A * 3 / 4
	}
	return c
}

// yaru reports whether the system is Ubuntu (or based on it), whose
// libadwaita carries the Yaru colours.
var yaru = sync.OnceValue(func() bool {
	b, _ := os.ReadFile("/etc/os-release")
	for _, l := range strings.Split(string(b), "\n") {
		if k, v, ok := strings.Cut(l, "="); ok && (k == "ID" || k == "ID_LIKE") && strings.Contains(strings.Trim(v, `"`), "ubuntu") {
			return true
		}
	}
	return false
})

// bar draws the title bar like a GTK window with the default decoration of
// libadwaita: 37px high, the title bold and centred, round buttons in the
// order of the desktop's button-layout, a shade line at the bottom.
func (d *winDecor) bar(gtx layout.Context, th *material.Theme, c titleBar, maximized bool) layout.Dimensions {
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(37))
	paint.FillShape(gtx.Ops, c.bg, clip.Rect{Max: size}.Op())
	// Moving, and the gestures, lie under the title and the buttons.
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	system.ActionInputOp(system.ActionMove).Add(gtx.Ops)
	d.click.Add(gtx.Ops)
	d.drag.Add(gtx.Ops)
	area.Pop()

	left, right := barButtons()
	bw, gap, edge := gtx.Dp(30), gtx.Dp(3), gtx.Dp(4)
	width := func(n int) int {
		if n == 0 {
			return 0
		}
		return edge + n*bw + (n-1)*gap
	}
	y := (size.Y - bw) / 2
	for i, a := range left {
		d.button(gtx, a, maximized, image.Pt(edge+i*(bw+gap), y), c)
	}
	for i, a := range right {
		d.button(gtx, a, maximized, image.Pt(size.X-edge-bw-(len(right)-1-i)*(bw+gap), y), c)
	}

	side := max(width(len(left)), width(len(right))) + gtx.Dp(12)
	if tw := size.X - 2*side; tw > 0 {
		l := material.Label(th, th.TextSize, d.cfg.Title)
		l.Color, l.Font.Weight, l.MaxLines, l.Alignment = c.fg, font.Bold, 1, text.Middle
		tg := gtx
		tg.Constraints = layout.Exact(image.Pt(tw, size.Y))
		tg.Constraints.Min.Y = 0
		m := op.Record(gtx.Ops)
		dims := layoutLabel(tg, l)
		call := m.Stop()
		t := op.Offset(image.Pt(side, (size.Y-dims.Size.Y)/2)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		t.Pop()
	}
	paint.FillShape(gtx.Ops, c.shade, clip.Rect{Min: image.Pt(0, size.Y-gtx.Dp(1)), Max: size}.Op())
	return layout.Dimensions{Size: size}
}

// button draws one window button at p: a round 22px backdrop in the title
// colour (10%, 15% hovered, 30% pressed) around a 16px symbolic icon.
func (d *winDecor) button(gtx layout.Context, a system.Action, maximized bool, p image.Point, c titleBar) {
	if d.buttons == nil {
		d.buttons = map[system.Action]*widget.Clickable{}
	}
	clk := d.buttons[a]
	if clk == nil {
		clk = new(widget.Clickable)
		d.buttons[a] = clk
	}
	defer op.Offset(p).Push(gtx.Ops).Pop()
	sz := gtx.Dp(30)
	gtx.Constraints = layout.Exact(image.Pt(sz, sz))
	clk.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		alpha := 26
		switch {
		case clk.Pressed():
			alpha = 77
		case clk.Hovered():
			alpha = 38
		}
		bg := c.fg
		bg.A = uint8(int(bg.A) * alpha / 255)
		r := gtx.Dp(11)
		mid := image.Pt(sz/2, sz/2)
		paint.FillShape(gtx.Ops, bg, clip.Ellipse{Min: mid.Sub(image.Pt(r, r)), Max: mid.Add(image.Pt(r, r))}.Op(gtx.Ops))
		if a == system.ActionMaximize && maximized {
			a = system.ActionUnmaximize
		}
		o := (sz - gtx.Dp(16)) / 2
		windowIcon(gtx, a, f32.Pt(float32(o), float32(o)), float32(gtx.Dp(16))/16, c.fg)
		return layout.Dimensions{Size: gtx.Constraints.Min}
	})
}

// windowIcon draws the symbolic icon of a on a 16 unit grid at o: the shapes
// of window-*-symbolic in Yaru (1px lines) or in Adwaita (2px).
func windowIcon(gtx layout.Context, a system.Action, o f32.Point, s float32, fg color.NRGBA) {
	pt := func(x, y float32) f32.Point { return o.Add(f32.Pt(x*s, y*s)) }
	rect := func(col color.NRGBA, x0, y0, x1, y1 float32) {
		var p clip.Path
		p.Begin(gtx.Ops)
		p.MoveTo(pt(x0, y0))
		p.LineTo(pt(x1, y0))
		p.LineTo(pt(x1, y1))
		p.LineTo(pt(x0, y1))
		p.Close()
		paint.FillShape(gtx.Ops, col, clip.Outline{Path: p.End()}.Op())
	}
	box := func(x0, y0, x1, y1, w float32) {
		rect(fg, x0, y0, x1, y0+w)
		rect(fg, x0, y1-w, x1, y1)
		rect(fg, x0, y0+w, x0+w, y1-w)
		rect(fg, x1-w, y0+w, x1, y1-w)
	}
	cross := func(a, b, w float32) {
		var p clip.Path
		p.Begin(gtx.Ops)
		p.MoveTo(pt(a, a))
		p.LineTo(pt(b, b))
		p.MoveTo(pt(b, a))
		p.LineTo(pt(a, b))
		paint.FillShape(gtx.Ops, fg, clip.Stroke{Path: p.End(), Width: w * s}.Op())
	}
	thin := yaru()
	switch a {
	case system.ActionMinimize:
		if thin {
			rect(fg, 4, 10, 12, 11)
		} else {
			rect(fg, 4, 10, 12, 12)
		}
	case system.ActionMaximize:
		if thin {
			box(4, 4, 12, 12, 1)
		} else {
			box(4, 4, 12, 12, 2)
		}
	case system.ActionUnmaximize:
		if thin {
			box(4, 6, 10, 12, 1)
			back := fg
			back.A /= 2
			rect(back, 6, 4, 12, 5)
			rect(back, 11, 5, 12, 10)
		} else {
			box(5, 5, 11, 11, 2)
		}
	case system.ActionClose:
		if thin {
			cross(4.5, 11.5, 1.25)
		} else {
			cross(4.7, 11.3, 1.6)
		}
	}
}

// barButtons are the window buttons on the left and on the right, from the
// desktop's button-layout setting.
var barButtons = sync.OnceValues(func() (left, right []system.Action) {
	out, err := exec.Command("gsettings", "get", "org.gnome.desktop.wm.preferences", "button-layout").Output()
	if err != nil {
		out = nil
	}
	return parseButtonLayout(string(out))
})

// parseButtonLayout reads a button-layout such as
// 'icon,menu:minimize,maximize,close'; names other than minimize, maximize
// and close are left out. Without a usable value the buttons are on the
// right, as on Ubuntu.
func parseButtonLayout(s string) (left, right []system.Action) {
	s = strings.Trim(strings.TrimSpace(s), "'")
	l, r, ok := strings.Cut(s, ":")
	if !ok {
		return nil, []system.Action{system.ActionMinimize, system.ActionMaximize, system.ActionClose}
	}
	names := map[string]system.Action{"minimize": system.ActionMinimize, "maximize": system.ActionMaximize, "close": system.ActionClose}
	pick := func(s string) (out []system.Action) {
		for _, n := range strings.Split(s, ",") {
			if a, ok := names[strings.TrimSpace(n)]; ok {
				out = append(out, a)
			}
		}
		return out
	}
	return pick(l), pick(r)
}
