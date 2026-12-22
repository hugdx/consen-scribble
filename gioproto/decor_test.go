package main

import (
	"fmt"
	"testing"

	"gioui.org/io/system"
)

// The title bar follows the app's light or dark look, with readable text, and
// dims its title when the window is in the background.
func TestBarColors(t *testing.T) {
	for _, dark := range []bool{false, true} {
		c := barColors(dark, true)
		if darkText(c.bg) != dark || darkText(c.fg) == dark {
			t.Errorf("dark=%v: bg %v fg %v", dark, c.bg, c.fg)
		}
		if b := barColors(dark, false); b.fg.A >= c.fg.A {
			t.Errorf("dark=%v: backdrop title not dimmed: %v", dark, b.fg)
		}
	}
}

func TestParseButtonLayout(t *testing.T) {
	const (
		mi = system.ActionMinimize
		ma = system.ActionMaximize
		cl = system.ActionClose
	)
	for _, c := range []struct {
		in          string
		left, right []system.Action
	}{
		{"'icon,menu:minimize,maximize,close'\n", nil, []system.Action{mi, ma, cl}},
		{"'appmenu:close'", nil, []system.Action{cl}},
		{"'close,minimize,maximize:'", []system.Action{cl, mi, ma}, nil},
		{"", nil, []system.Action{mi, ma, cl}},
	} {
		l, r := parseButtonLayout(c.in)
		if fmt.Sprint(l) != fmt.Sprint(c.left) || fmt.Sprint(r) != fmt.Sprint(c.right) {
			t.Errorf("%q: %v %v", c.in, l, r)
		}
	}
}
