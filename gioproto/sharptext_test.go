package main

import (
	"image/color"
	"testing"
)

// Only dark text is painted twice: light text on a dark background is already
// heavy when blended in linear light.
func TestDarkText(t *testing.T) {
	for _, c := range []struct {
		c    color.NRGBA
		want bool
	}{
		{color.NRGBA{0x1e, 0x1e, 0x1e, 0xff}, true},
		{color.NRGBA{0x60, 0x60, 0x60, 0xff}, true},
		{color.NRGBA{0x3f, 0x51, 0xb5, 0xff}, true},
		{color.NRGBA{0xdc, 0xdc, 0xdc, 0xff}, false},
		{color.NRGBA{0xff, 0xff, 0xff, 0xff}, false},
	} {
		if got := darkText(c.c); got != c.want {
			t.Errorf("darkText(%v) = %v", c.c, got)
		}
	}
}
