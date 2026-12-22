package main

import (
	"bytes"
	_ "embed"
	"image"
	_ "image/png" // registers the PNG decoder for image.Decode

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"
)

// appicon.png is a downscaled copy of build/appicon.png (the same artwork as
// build/windows/icon.ico), embedded so the icon shows in the title bar and the
// About window without shipping the full-size image. Regenerate it after any
// artwork change with: go run ./iconresize
//
//go:embed appicon.png
var appIconPNG []byte

var (
	appIconImg   paint.ImageOp // decoded once, on first use
	appIconTried bool
)

// appIcon draws the program icon at (x, y), scaled to size. The exe icon for
// the taskbar and Explorer comes from the .syso resource instead.
func appIcon(gtx layout.Context, x, y int, size unit.Dp) {
	if !appIconTried {
		appIconTried = true
		img, _, err := image.Decode(bytes.NewReader(appIconPNG))
		if err == nil {
			appIconImg = paint.NewImageOp(img)
		} // on error leave the zero ImageOp: draws nothing
	}
	if appIconImg.Size().X == 0 {
		return
	}
	s := float32(gtx.Dp(size)) / float32(appIconImg.Size().X)
	defer op.Affine(f32.NewAffine2D(s, 0, float32(x), 0, s, float32(y))).Push(gtx.Ops).Pop()
	appIconImg.Add(gtx.Ops)
	// ImageOp only selects the material; the PaintOp triggers the draw.
	paint.PaintOp{}.Add(gtx.Ops)
}
