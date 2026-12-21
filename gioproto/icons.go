package main

import (
	"image"
	"image/color"
	"strconv"
	"strings"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
)

// shape is a filled path on a 16x16 grid. The path uses the SVG commands M, L,
// C and Z with absolute coordinates, and O cx cy r for a circle. A width makes
// it an outline.
type shape struct {
	col   uint32
	path  string
	width float32
}

const folderPath = "M1 3 L6 3 L7.5 5 L15 5 L15 13.5 L1 13.5 Z"

// icons are drawn for this program, in the colours users know from other
// Windows git clients.
var icons = map[string][]shape{
	// gitext is the Git Extensions crossed-arrows mark; it is shown only in the
	// About window's acknowledgements, never as the program's own icon.
	"gitext":     {{0x2f9e44, "M3 13 L13 3", 2.4}, {0xd9480f, "M3 3 L13 13", 2.4}, {0x2f9e44, "M9.5 1.5 L14.5 1.5 L14.5 6.5 Z", 0}},
	"refresh":    {{0x37a24a, "M3 8 C3 3.5 8.5 1.5 11.5 4.5", 2.2}, {0x37a24a, "M9 6.5 L14 7 L13.5 1.8 Z", 0}, {0x7cc68a, "M13 8.5 C13 12.8 7.5 14.6 4.5 11.5", 2.2}, {0x7cc68a, "M7 9.5 L2 9 L2.5 14.2 Z", 0}},
	"left":       {{0x8795a8, "M1 2 L15 2 L15 14 L1 14 Z", 0}, {0xffffff, "M6.5 4.5 L14 4.5 L14 13 L6.5 13 Z", 0}, {0xcfe3f7, "M2 4.5 L5.5 4.5 L5.5 13 L2 13 Z", 0}},
	"bottom":     {{0x8795a8, "M1 2 L15 2 L15 14 L1 14 Z", 0}, {0xffffff, "M2 4.5 L14 4.5 L14 8 L2 8 Z", 0}, {0xcfe3f7, "M2 9 L14 9 L14 13 L2 13 Z", 0}},
	"layout":     {{0x8795a8, "M1 2 L15 2 L15 14 L1 14 Z", 0}, {0xffffff, "M2 7 L14 7 L14 13 L2 13 Z", 0}, {0xcfe3f7, "M2 4 L6 4 L6 6 L2 6 Z", 0}},
	"sub":        {{0xe0a800, "M1 9 C1 6 4 5.5 8 5.5 C12.5 5.5 15 7 15 9 C15 11.5 12 12.5 8 12.5 C4 12.5 1 12 1 9 Z", 0}, {0xe0a800, "M7 2.5 L10.5 2.5 L10.5 6 L7 6 Z", 0}, {0xffffff, "O 5 9 1.1", 0}, {0xffffff, "O 8.5 9 1.1", 0}},
	"subdir":     {{0x2f6fb5, folderPath, 0}, {0xf2c230, "M3 10 C3 8 5 7.5 8 7.5 C11.5 7.5 13 8.5 13 10 C13 11.5 11 12.3 8 12.3 C5 12.3 3 11.5 3 10 Z", 0}},
	"repo":       {{0xe9b949, folderPath, 0}, {0xf7d98a, "M1 6.5 L15 6.5 L15 13.5 L1 13.5 Z", 0}, {0xffffff, "M6.5 8 L15 8 L15 15 L6.5 15 Z", 0}, {0xc99a2e, "M7.5 9.5 L14 9.5 M7.5 11.5 L14 11.5 M7.5 13.5 L14 13.5", 1}},
	"folder":     {{0xd9a441, folderPath, 0}, {0xf6d58a, "M1 6.2 L15 6.2 L15 13.5 L1 13.5 Z", 0}},
	"brdir":      {{0xd9a441, folderPath, 0}, {0xf6d58a, "M1 6.2 L15 6.2 L15 13.5 L1 13.5 Z", 0}, {0x3b3b3b, "M6 7 L6 13 M6 11 C9 11 10 10 10 8", 1.2}},
	"branch":     {{0xe9e9e9, "M1.5 1.5 L14.5 1.5 L14.5 14.5 L1.5 14.5 Z", 0}, {0x3b3b3b, "M5.5 4 L5.5 12 M5.5 10 C9.5 10 10.5 8.5 10.5 6", 1.3}, {0x3b3b3b, "O 5.5 4 1.6", 0}, {0x3b3b3b, "O 5.5 12 1.6", 0}, {0x3b3b3b, "O 10.5 5.5 1.6", 0}},
	"glyph":      {{0x3b3b3b, "M5 3.5 L5 12.5 M5 10 C9.5 10 11 8.5 11 6", 1.4}, {0x3b3b3b, "O 5 3.5 1.8", 0}, {0x3b3b3b, "O 5 12.5 1.8", 0}, {0x3b3b3b, "O 11 5 1.8", 0}},
	"pull":       {{0x3f9be0, "M3 1 L7 1 L7 8 L9.5 8 L5 13.5 L0.5 8 L3 8 Z", 0}, {0xf0a030, "M9.5 15 L13 15 L13 7 L15.5 7 L11.5 2 L9 5.5 L9.5 7 Z", 0}},
	"down":       {{0x3f9be0, "M5.5 1.5 L10.5 1.5 L10.5 8 L14 8 L8 14.5 L2 8 L5.5 8 Z", 0}},
	"push":       {{0x3f9be0, "M5.5 14.5 L10.5 14.5 L10.5 8 L14 8 L8 1.5 L2 8 L5.5 8 Z", 0}},
	"commit":     {{0xe8a317, "O 8 8 7", 0}, {0xf9d77e, "O 8 8 5.6", 0}, {0xb36b00, "M4.8 8.2 L7.2 10.6 L11.4 5.6", 1.7}},
	"ok":         {{0x2f9e44, "O 8 8 7", 0}, {0xffffff, "M4.6 8.2 L7.1 10.8 L11.6 5.4", 1.9}},
	"stash":      {{0xd9a441, "M1 4 L9 4 L9 12 L1 12 Z", 0}, {0xf6d58a, "M4 6 L12 6 L12 14.5 L4 14.5 Z", 0}, {0xd94a38, "M8 2.5 L12.5 2.5 L12.5 5", 1.6}, {0xd94a38, "M10 4.5 L15 4.5 L12.5 8 Z", 0}},
	"bash":       {{0xe9573f, "M8 0.5 L11.7 4.2 L8 7.9 L4.3 4.2 Z", 0}, {0x8cc152, "M11.9 4.4 L15.5 8 L11.9 11.6 L8.2 8 Z", 0}, {0x4a89dc, "M8 8.2 L11.7 11.9 L8 15.5 L4.3 11.9 Z", 0}, {0xf6bb42, "M4.1 4.4 L7.8 8 L4.1 11.6 L0.5 8 Z", 0}},
	"gear":       {{0x9a9a9a, "M8 1 L8 15 M1 8 L15 8 M3 3 L13 13 M13 3 L3 13", 2.4}, {0xb4b4b4, "O 8 8 5", 0}, {0xffffff, "O 8 8 2", 0}},
	"funnel":     {{0x8c8c8c, "M1.5 2 L14.5 2 L9.5 8 L9.5 14 L6.5 12 L6.5 8 Z", 0}},
	"book":       {{0x4f87c4, "M1 3 C4 2 6 2.5 8 4 C10 2.5 12 2 15 3 L15 13 C12 12 10 12.5 8 14 C6 12.5 4 12 1 13 Z", 0}, {0xffffff, "M2 4 C4.5 3.3 6 3.8 7.5 5 L7.5 12.3 C6 11.3 4.5 11 2 11.7 Z M14 4 C11.5 3.3 10 3.8 8.5 5 L8.5 12.3 C10 11.3 11.5 11 14 11.7 Z", 0}},
	"monitor":    {{0x7f8fa3, "M0.5 1.5 L15.5 1.5 L15.5 11.5 L0.5 11.5 Z", 0}, {0x4fa3e3, "M1.8 2.8 L14.2 2.8 L14.2 10.2 L1.8 10.2 Z", 0}, {0x9fd0f5, "M1.8 2.8 L14.2 2.8 L1.8 8 Z", 0}, {0x7f8fa3, "M6.5 11.5 L9.5 11.5 L11 14.5 L5 14.5 Z", 0}},
	"cloud":      {{0xb9c3d0, "M4 10.5 C1 10.5 0.8 7 3.5 6.6 C3.5 3 8.5 2 9.8 5 C12.8 4.2 15.2 6 14.8 8.2 C14.6 10 13.5 10.5 12 10.5 Z", 0}, {0x4c9a52, "M8 10.5 L8 14 M3 14 L13 14", 1.4}},
	"tree":       {{0x8a5a2b, "M7 9 L9 9 L9.5 15 L6.5 15 Z", 0}, {0x3f9142, "O 5 7 3.6", 0}, {0x3f9142, "O 11 7 3.6", 0}, {0x57ad57, "O 8 4.6 3.9", 0}},
	"tag":        {{0x9fb2c4, "M5 3 L15 3 L15 13 L5 13 L1 8 Z", 0}, {0xe9f1f8, "M5.5 4 L14 4 L14 12 L5.5 12 L2.3 8 Z", 0}, {0x7d8fa1, "O 5.2 8 1.1", 0}},
	"search":     {{0x9a9a9a, "M6.5 9.5 L2 14", 2.4}, {0x8fa7bd, "O 9.8 6 4.8", 0}, {0xdcebf7, "O 9.8 6 3.4", 0}},
	"collapse":   {{0x555555, "M4.5 4.5 L4.5 1.5 L14.5 1.5 L14.5 11.5 L11.5 11.5 M1.5 4.5 L11.5 4.5 L11.5 14.5 L1.5 14.5 Z M4 9.5 L9 9.5", 1}},
	"wax":        {{0xd6453d, "O 8 8 7", 0}, {0xe9817a, "O 8 8 4.4", 0}, {0xc23a33, "O 8 8 2.4", 0}},
	"diff":       {{0x4a6fc4, "M1 1 L8 1 L8 7 L1 7 Z M8 9 L15 9 L15 15 L8 15 Z", 0}, {0xdfe7fa, "M2 3 L7 3 L7 4 L2 4 Z M2 5 L7 5 L7 6 L2 6 Z M9 11 L14 11 L14 12 L9 12 Z M9 13 L14 13 L14 14 L9 14 Z", 0}, {0x4a6fc4, "M10 4 L13 4 L13 7.5 M6 12 L3 12 L3 8.5", 1.3}},
	"files":      {{0xe9b949, "M1 1.5 L4 1.5 L5 2.5 L8 2.5 L8 6 L1 6 Z M8 6.5 L11 6.5 L12 7.5 L15 7.5 L15 11 L8 11 Z M8 11.5 L11 11.5 L12 12.3 L15 12.3 L15 15.5 L8 15.5 Z", 0}, {0x777777, "M3.5 6 L3.5 13.5 L8 13.5 M3.5 9 L8 9", 1}},
	"key":        {{0xe9a820, "O 11 5 4.2", 0}, {0xffffff, "O 12 4 1.4", 0}, {0xe9a820, "M8.5 7.5 L2 14 M3.5 12.5 L5.5 14.5 M5.5 10.5 L7 12", 2}},
	"console":    {{0x8c8c8c, "M0.5 1.5 L15.5 1.5 L15.5 14 L0.5 14 Z", 0}, {0x3a3f45, "M1.3 3.5 L14.7 3.5 L14.7 13.2 L1.3 13.2 Z", 0}, {0xffffff, "M3 5.5 L5.5 7.5 L3 9.5 M7 10 L10.5 10", 1.2}},
	"doc":        {{0x9aa5b1, "M2.5 0.8 L10 0.8 L13.5 4.3 L13.5 15.2 L2.5 15.2 Z", 0}, {0xffffff, "M3.4 1.7 L9.6 1.7 L12.6 4.7 L12.6 14.3 L3.4 14.3 Z", 0}, {0x9ec5d8, "M5 6.5 L11 6.5 M5 8.7 L11 8.7 M5 10.9 L11 10.9", 1}},
	"file":       {{0x9aa5b1, "M2.5 0.8 L10 0.8 L13.5 4.3 L13.5 15.2 L2.5 15.2 Z", 0}, {0xffffff, "M3.4 1.7 L9.6 1.7 L12.6 4.7 L12.6 14.3 L3.4 14.3 Z", 0}},
	"edit":       {{0xe3b23c, "M2 14 L3 10.5 L11.5 2 L14 4.5 L5.5 13 Z", 0}, {0xf7dc8f, "M3.8 10.8 L11.5 3.2 L12.4 4 L4.6 11.8 Z", 0}, {0x6b5a3a, "M2 14 L2.6 11.9 L4.1 13.4 Z", 0}, {0xd9705a, "M11.5 2 L12.7 0.9 L15 3.2 L14 4.5 Z", 0}},
	"add":        {{0x28a745, "M6 1.5 L10 1.5 L10 6 L14.5 6 L14.5 10 L10 10 L10 14.5 L6 14.5 L6 10 L1.5 10 L1.5 6 L6 6 Z", 0}},
	"del":        {{0xd9342b, "M1.5 6 L14.5 6 L14.5 10 L1.5 10 Z", 0}},
	"ren":        {{0x7a52c7, "M1.5 6.2 L9 6.2 L9 2.5 L14.8 8 L9 13.5 L9 9.8 L1.5 9.8 Z", 0}},
	"warn":       {{0xe03b30, "M8 1 L15.5 14.5 L0.5 14.5 Z", 0}, {0xffffff, "M8 5.5 L8 10 M8 11.5 L8 13", 1.7}},
	"stage":      {{0x8656d8, "M5.5 1.5 L10.5 1.5 L10.5 8 L14 8 L8 14.5 L2 8 L5.5 8 Z", 0}},
	"unstage":    {{0x8656d8, "M5.5 14.5 L10.5 14.5 L10.5 8 L14 8 L8 1.5 L2 8 L5.5 8 Z", 0}},
	"stageall":   {{0x8656d8, "M5.5 0.5 L10.5 0.5 L10.5 4.5 L14 4.5 L8 11 L2 4.5 L5.5 4.5 Z", 0}, {0xa885e6, "M2 8.5 L8 15 L14 8.5 L14 10 L8 16 L2 10 Z", 0}},
	"unstageall": {{0x8656d8, "M5.5 15.5 L10.5 15.5 L10.5 11.5 L14 11.5 L8 5 L2 11.5 L5.5 11.5 Z", 0}, {0xa885e6, "M2 7.5 L8 1 L14 7.5 L14 6 L8 0 L2 6 Z", 0}},
	"undo":       {{0x8c2f2a, "M5 4.5 C13 2 16 8 11.5 12.5", 2.6}, {0x8c2f2a, "M0.8 6.2 L7.2 0.8 L8 8.8 Z", 0}},
	"message":    {{0x4f9bd9, "M1 3 L13 3 L13 11 L1 11 Z", 0}, {0xe4f1fb, "M2 5.2 L12 5.2 L12 10 L2 10 Z", 0}, {0xf0b429, "M9 8 L14.5 11.5 L12 12.2 L13 14.8 L11.5 15.2 L10.5 12.8 L9 14.2 Z", 0}},
	"addbranch":  {{0x3b3b3b, "M4 3 L4 12 M4 9.5 C8 9.5 9 8.5 9 5.5", 1.4}, {0x3b3b3b, "O 4 3 1.6", 0}, {0x3b3b3b, "O 4 12 1.6", 0}, {0x3b3b3b, "O 9 4.5 1.6", 0}, {0x28a745, "M10.5 8.5 L12.5 8.5 L12.5 10.5 L14.5 10.5 L14.5 12.5 L12.5 12.5 L12.5 14.5 L10.5 14.5 L10.5 12.5 L8.5 12.5 L8.5 10.5 L10.5 10.5 Z", 0}},
	"merge":      {{0x5b8fc9, "M3 14 L3 5 C3 2 7 2 7 5 L7 12 M7 5 C7 2 11 2 11 5 L11 11 C11 14 14 14 14.5 11.5", 1.7}},
	"rebase":     {{0x5b8fc9, "M1.5 14 L14.5 14 M1.5 10.5 L6 10.5 C2.5 8 4 2.5 8 2.5 C12 2.5 13.5 8 10 10.5 L14.5 10.5", 1.7}},
	"graph":      {{0x3f9be0, "M8 0.5 L8 15.5", 1.5}, {0x3f9be0, "O 8 8 4", 0}, {0xbfe0f7, "O 8 8 2", 0}},
	"puzzle":     {{0x4f9bd9, "M1.5 5 L5.5 5 C4 1 10 1 8.8 5 L12 5 L12 8 C16 7 16 13 12 12 L12 15 L1.5 15 Z", 0}},
	"house":      {{0x4f9bd9, "M8 1 L15.5 8 L13.5 8 L13.5 15 L2.5 15 L2.5 8 L0.5 8 Z", 0}, {0xffffff, "M6.5 10 L9.5 10 L9.5 15 L6.5 15 Z", 0}},
	"palette":    {{0xd9a441, "O 8 8 7", 0}, {0xd9342b, "O 5 5.5 1.6", 0}, {0x3f9be0, "O 10 4.8 1.6", 0}, {0x2f9e44, "O 12 9 1.6", 0}, {0xffffff, "O 6.5 11.5 1.8", 0}},
	"link":       {{0x444444, "M7 9 C5 7 7 5 8 4 L10 2 C13 0 16 3 14 6 L12 8 M9 7 C11 9 9 11 8 12 L6 14 C3 16 0 13 2 10 L4 8", 1.6}},
	"sort":       {{0x3f7fd0, "M4 2 L4 13 M1.5 10.5 L4 13.5 L6.5 10.5", 1.5}, {0x666666, "M8 3 L14.5 3 M8 7.5 L12.5 7.5 M8 12 L10.5 12", 1.6}},
	"colors":     {{0xe03b30, "M8 8 L8 1 C11 1 13.5 2.5 14.2 5 Z", 0}, {0xf0a030, "M8 8 L14.2 5 C15.5 8 14.5 10.5 13 12.5 Z", 0}, {0x37a24a, "M8 8 L13 12.5 C10.5 15.5 6 15.5 3.5 13 Z", 0}, {0x3f7fd0, "M8 8 L3.5 13 C0.5 10.5 0.5 6 2 4.5 Z", 0}, {0x8656d8, "M8 8 L2 4.5 C3.5 2 5.5 1 8 1 Z", 0}},
	"font":       {{0x222222, "M1 13 L4.5 3 L8 13 M2.4 9.5 L6.6 9.5", 1.7}, {0x222222, "O 11.5 10.5 2.9", 0}, {0xffffff, "O 11.4 10.5 1.4", 0}, {0x222222, "M14.2 7.5 L14.2 13.4", 1.5}},
	"tools":      {{0x3f9be0, "M3 1 L5 1 L5 8 L3 8 Z", 0}, {0x2c6ea8, "M2.2 8 L5.8 8 L5.8 15 L2.2 15 Z", 0}, {0x9a9a9a, "M11.5 5.5 L11.5 15", 2.6}, {0x9a9a9a, "M8.8 1 L8.8 4.5 L11.5 6 L14.2 4.5 L14.2 1", 1.8}},
	"hotkey":     {{0x777777, "M1 2 L15 2 L15 14.5 L1 14.5 Z", 0}, {0xf4f4f4, "M2.5 3 L13.5 3 L13.5 12 L2.5 12 Z", 0}, {0x333333, "M6 4.5 L6 10.5 M10 4.5 L6 7.8 L10 10.5", 1.3}},
	"close":      {{0x666666, "M3.5 3.5 L12.5 12.5 M12.5 3.5 L3.5 12.5", 1.2}},
	"pilcrow":    {{0x555555, "M7 8 C2 8 2 2 7 2 L12 2 M8 2 L8 14 M11 2 L11 14", 1.2}},
	"github":     {{0x333333, "O 8 8 7.3", 0}, {0xffffff, "M4.5 11 C3 8 4 5 5 4.5 L6.5 5.5 L9.5 5.5 L11 4.5 C12 5 13 8 11.5 11 C10.5 12 5.5 12 4.5 11 Z", 0}},
	"help":       {{0x3f7fd0, "O 8 8 7", 0}, {0xffffff, "M5.8 6.2 C5.8 3 10.4 3.2 10.2 6 C10 7.8 8 7.6 8 9.8 M8 11.2 L8 12.8", 1.5}},
	"reset":      {{0x8c2f2a, "M4 8 C4 3 12 3 12 8 C12 13 5.5 13 4.5 10", 2}, {0x8c2f2a, "M0.8 8.5 L7 8.5 L4 4 Z", 0}},
}

type iconKey struct {
	name string
	px   int
	gray bool
}

type iconCache struct {
	ops  op.Ops
	done map[iconKey]op.CallOp
}

// icon draws an icon of 16dp at (x, y). The drawing is recorded once.
func (u *ui) icon(gtx layout.Context, name string, x, y int) {
	u.iconSized(gtx, name, x, y, 16, false)
}

func (u *ui) iconSized(gtx layout.Context, name string, x, y int, size unit.Dp, gray bool) {
	if name == "app" { // the program icon is the embedded PNG, not a vector shape
		appIcon(gtx, x, y, size)
		return
	}
	k := iconKey{name, gtx.Dp(size), gray}
	if u.icons.done == nil {
		u.icons.done = map[iconKey]op.CallOp{}
	}
	call, ok := u.icons.done[k]
	if !ok {
		rec := op.Record(&u.icons.ops)
		drawIcon(&u.icons.ops, icons[name], float32(k.px)/16, gray)
		call = rec.Stop()
		u.icons.done[k] = call
	}
	defer op.Offset(image.Pt(x, y)).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
}

func drawIcon(ops *op.Ops, list []shape, scale float32, gray bool) {
	for _, s := range list {
		c := rgb(s.col)
		if gray {
			l := uint8((int(c.R)*3 + int(c.G)*6 + int(c.B)) / 10)
			c = color.NRGBA{R: l, G: l, B: l, A: 110}
		}
		f := strings.Fields(s.path)
		if f[0] == "O" {
			x, y, r := num(f[1])*scale, num(f[2])*scale, num(f[3])*scale
			paint.FillShape(ops, c, circlePath(ops, f32.Pt(x, y), r).Op())
			continue
		}
		var p clip.Path
		p.Begin(ops)
		open := false
		for i := 0; i < len(f); {
			cmd := f[i][0]
			if cmd == 'Z' {
				p.Close()
				open = false
				i++
				continue
			}
			// Letters may be attached to the first number.
			arg := func(k int) float32 {
				if k == 0 {
					return num(f[i][1:]) * scale
				}
				return num(f[i+k]) * scale
			}
			switch cmd {
			case 'M':
				if open && s.width == 0 {
					p.Close()
				}
				p.MoveTo(f32.Pt(arg(0), arg(1)))
				open = true
				i += 2
			case 'L':
				p.LineTo(f32.Pt(arg(0), arg(1)))
				i += 2
			case 'C':
				p.CubeTo(f32.Pt(arg(0), arg(1)), f32.Pt(arg(2), arg(3)), f32.Pt(arg(4), arg(5)))
				i += 6
			default:
				panic("icon path " + s.path)
			}
		}
		if s.width > 0 {
			paint.FillShape(ops, c, clip.Stroke{Path: p.End(), Width: s.width * scale}.Op())
		} else {
			paint.FillShape(ops, c, clip.Outline{Path: p.End()}.Op())
		}
	}
}

func num(s string) float32 {
	v, err := strconv.ParseFloat(s, 32)
	if err != nil {
		panic("icon number " + s)
	}
	return float32(v)
}

func circlePath(ops *op.Ops, c f32.Point, r float32) clip.Outline {
	const k = 0.5523
	var p clip.Path
	p.Begin(ops)
	at := func(x, y float32) f32.Point { return f32.Pt(c.X+x*r, c.Y+y*r) }
	p.MoveTo(at(1, 0))
	p.CubeTo(at(1, k), at(k, 1), at(0, 1))
	p.CubeTo(at(-k, 1), at(-1, k), at(-1, 0))
	p.CubeTo(at(-1, -k), at(-k, -1), at(0, -1))
	p.CubeTo(at(k, -1), at(1, -k), at(1, 0))
	p.Close()
	return clip.Outline{Path: p.End()}
}
