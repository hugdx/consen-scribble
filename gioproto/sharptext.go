package main

import (
	"image/color"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

// Gio blends the anti-aliased edges of glyphs in linear light. Dark text on a
// light background then looks thin and grey next to the system's text, which
// FreeType blends in sRGB: at 12px the letters read as blurred. A text
// material that paints once itself, before the paint the label adds, covers
// every glyph twice, which brings the edges close to the system's look (the
// glyph shapes and the layout stay the same). Light text on a dark background
// already looks heavy when blended in linear light and is painted once.

// textMaterial is the paint material for text in colour c.
func textMaterial(gtx layout.Context, c color.NRGBA) op.CallOp {
	m := op.Record(gtx.Ops)
	paint.ColorOp{Color: c}.Add(gtx.Ops)
	if darkText(c) {
		paint.PaintOp{}.Add(gtx.Ops)
	}
	return m.Stop()
}

// darkText reports whether c is darker than middle grey.
func darkText(c color.NRGBA) bool {
	return 299*int(c.R)+587*int(c.G)+114*int(c.B) < 128*1000
}

func colorMaterial(gtx layout.Context, c color.NRGBA) op.CallOp {
	m := op.Record(gtx.Ops)
	paint.ColorOp{Color: c}.Add(gtx.Ops)
	return m.Stop()
}

// layoutLabel is material.LabelStyle.Layout with textMaterial.
func layoutLabel(gtx layout.Context, l material.LabelStyle) layout.Dimensions {
	textColor := textMaterial(gtx, l.Color)
	selectColor := colorMaterial(gtx, l.SelectionColor)
	if l.State != nil {
		if l.State.Text() != l.Text {
			l.State.SetText(l.Text)
		}
		l.State.Alignment = l.Alignment
		l.State.MaxLines = l.MaxLines
		l.State.Truncator = l.Truncator
		l.State.WrapPolicy = l.WrapPolicy
		l.State.LineHeight = l.LineHeight
		l.State.LineHeightScale = l.LineHeightScale
		return l.State.Layout(gtx, l.Shaper, l.Font, l.TextSize, textColor, selectColor)
	}
	tl := widget.Label{
		Alignment:       l.Alignment,
		MaxLines:        l.MaxLines,
		Truncator:       l.Truncator,
		WrapPolicy:      l.WrapPolicy,
		LineHeight:      l.LineHeight,
		LineHeightScale: l.LineHeightScale,
	}
	return tl.Layout(gtx, l.Shaper, l.Font, l.TextSize, l.Text, textColor)
}

// layoutEditor is material.EditorStyle.Layout with textMaterial; sh is the
// shaper of the theme the style was made with.
func layoutEditor(gtx layout.Context, sh *text.Shaper, e material.EditorStyle) layout.Dimensions {
	textColor := textMaterial(gtx, e.Color)
	hintColor := textMaterial(gtx, e.HintColor)
	sel := e.SelectionColor
	if !gtx.Enabled() {
		sel = disabledColor(sel)
	}
	selectionColor := colorMaterial(gtx, sel)

	var maxlines int
	if e.Editor.SingleLine {
		maxlines = 1
	}
	macro := op.Record(gtx.Ops)
	tl := widget.Label{
		Alignment:       e.Editor.Alignment,
		MaxLines:        maxlines,
		LineHeight:      e.LineHeight,
		LineHeightScale: e.LineHeightScale,
	}
	dims := tl.Layout(gtx, sh, e.Font, e.TextSize, e.Hint, hintColor)
	call := macro.Stop()
	if w := dims.Size.X; gtx.Constraints.Min.X < w {
		gtx.Constraints.Min.X = w
	}
	if h := dims.Size.Y; gtx.Constraints.Min.Y < h {
		gtx.Constraints.Min.Y = h
	}
	e.Editor.LineHeight = e.LineHeight
	e.Editor.LineHeightScale = e.LineHeightScale
	dims = e.Editor.Layout(gtx, sh, e.Font, e.TextSize, textColor, selectionColor)
	if e.Editor.Len() == 0 {
		call.Add(gtx.Ops)
	}
	return dims
}

// disabledColor is Gio's f32color.Disabled (internal there): c blended
// towards its luminance, with less alpha.
func disabledColor(c color.NRGBA) color.NRGBA {
	lum := byte((13933*int(c.R) + 46871*int(c.G) + 4732*int(c.B)) / (13933 + 46871 + 4732))
	const a = 80
	mix := func(x, y byte) byte { return byte((int(x)*a + int(y)*(256-a)) / 256) }
	d := color.NRGBA{R: mix(c.R, lum), G: mix(c.G, lum), B: mix(c.B, lum), A: c.A}
	d.A = uint8(uint32(d.A) * (128 + 32) / 0xFF)
	return d
}
