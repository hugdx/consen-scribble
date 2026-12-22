package main

import (
	"testing"

	"gioui.org/op"
)

func TestIconsParse(t *testing.T) {
	for _, list := range icons {
		drawIcon(new(op.Ops), list, 1, false)
	}
}
