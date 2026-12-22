package main

import (
	"context"
	"image"
	"image/color"
	"path/filepath"
	"strings"
	"sync/atomic"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"consen-scribble/internal/bgfetch"
	"consen-scribble/internal/git"
	"consen-scribble/internal/recent"
	"consen-scribble/internal/tokens"
)

func rgb(c uint32) color.NRGBA {
	return color.NRGBA{R: uint8(c >> 16), G: uint8(c >> 8), B: uint8(c), A: 255}
}

var (
	colBg, colBg2, colBg3 = rgb(0x292929), rgb(0x1f1f1f), rgb(0x141414)
	colFg, colMuted       = rgb(0xe6e6e6), rgb(0x999999)
	colBorder, colSel     = rgb(0x525252), rgb(0x3d3d3d)
	colHover, colSelText  = rgb(0x313131), rgb(0x264f78)
	colAccent, colPrimary = rgb(0x479ef5), rgb(0x115ea3)
	colButton             = rgb(0x3a3a3a)
	colAdd, colDel        = rgb(0x303f30), rgb(0x452f2f)
	colError, colWarn     = rgb(0xf1707b), rgb(0xe8c341)
	colTheirs             = rgb(0x24384d)
	laneColors            = []color.NRGBA{rgb(0x479ef5), rgb(0xf7894a), rgb(0x6ccb5f), rgb(0xe3738b), rgb(0xb18cf2), rgb(0xe8c341), rgb(0x4ec9b0), rgb(0xd78bd0)}
)

const (
	rowH   = unit.Dp(22)
	uiSize = unit.Sp(12)
)

// ui is the whole window. m is nil while no repository is open.
// pressSeq is bumped by every pointer press anywhere; combo boxes use it to
// notice that a press happened while their list was open.
var pressSeq int


type ui struct {
	ctx        context.Context
	invalidate func()
	setTitle   func(string)
	m          *model
	th         *material.Theme
	mono       font.Typeface

	root  *ui        // the main window; nil for the main window itself
	win   *win       // the child window this ui belongs to; nil for the main window
	wins  []*win     // only in root: all open windows, oldest first
	spawn func(*win) // opens a system window; nil = drawn inside this window

	clicks map[string]*widget.Clickable
	mouse  image.Point // last pointer position in the window

	drops                map[string]int  // open combo boxes: id -> pressSeq of the last press while open
	dropPend             map[string]bool // a press landed while open; judge it next frame
	dropClosed           map[string]int  // id -> pressSeq that closed the list by pressing outside
	post                 func(func())    // runs on the UI goroutine, for results of no repository
	next                 func()          // runs before the next frame is laid out
	repos                []*repoTab
	tokens               *tokens.Store
	fetcher              *bgfetch.Scheduler
	fetchPrune           atomic.Bool
	menu                 *menu
	icons                iconCache
	bottom               bottomTab
	hideLeft, hideBottom bool
	infoPos              int // of the commit information: 0 below, 1 left, 2 right of the graph
	quit                 func()
	titleFor             string // what the window title shows
	pages                []page
	inWin                bool // this ui is a window of its own: pages have no title bar
	dialogs              []*dialog
	clip                 string // text to copy in this frame

	sidebar   rowList
	collapsed map[string]bool
	sideRow   string // selected sidebar row

	history                    rowList
	files                      fileTree
	revFiles                   fileTree // File tree tab
	revPane, signPane, outPane diffPane
	sideBox, branchBox         widget.Editor
	diff                       diffPane
	info                       widget.Selectable
	infoList                   widget.List
	search                     widget.Editor

	// The commit view is shown in a window of its own. Its widgets are shared
	// with the main window (u.child copies the pointers), because the model and
	// the other screens read and write them.
	sides      *[2]changeList // unstaged, staged
	work       diffPane
	message    *widget.Editor
	amend      *widget.Bool
	commitOpts *git.CommitOptions // from the Options menu

	splitSide, splitLog, splitDiff, splitTree, splitWork, splitFiles, splitMsg, splitButtons, splitPosL, splitPosR split

	focusTerm, pasteTerm bool // in the next frame

	startList rowList
	recent    []string
	startErr  string
}

func newUI(ctx context.Context, invalidate func(), setTitle func(string), sysFonts bool) *ui {
	th := material.NewTheme()
	faces, normal, mono := loadFonts()
	opts := []text.ShaperOption{text.WithCollection(faces)}
	if len(faces) > 0 {
		th.Face = normal
		if !sysFonts {
			opts = append(opts, text.NoSystemFonts())
		}
	}
	th.Shaper = text.NewShaper(opts...)
	th.TextSize = uiSize
	u := &ui{ctx: ctx, invalidate: invalidate, setTitle: setTitle, th: th, mono: mono,
		clicks: map[string]*widget.Clickable{}, collapsed: map[string]bool{"tags": true, "worktrees": true, "stashes": true}, recent: recent.Load()}
	u.applyPalette()
	u.post = func(func()) {}
	u.tokens = tokens.NewStore(tokens.Keyring())
	u.initView()
	return u
}

// initView gives the widgets their usual settings. It runs on the main window
// and on every window of its own.
func (u *ui) initView() {
	h, v := layout.Horizontal, layout.Vertical
	u.splitSide, u.splitLog, u.splitDiff, u.splitTree = split{axis: h, ratio: 0.2, fixed: true}, split{axis: v, ratio: 0.55}, split{axis: h, ratio: 0.28, fixed: true}, split{axis: h, ratio: 0.28, fixed: true}
	u.splitWork, u.splitFiles, u.splitMsg = split{axis: h, ratio: 0.4}, split{axis: v, ratio: 0.45}, split{axis: v, ratio: 0.68}
	u.splitPosL, u.splitPosR = split{axis: h, ratio: 0.3}, split{axis: h, ratio: 0.7}
	u.sides = new([2]changeList)
	u.message, u.amend, u.commitOpts = new(widget.Editor), new(widget.Bool), new(git.CommitOptions)
	u.revFiles.shut = true
	u.startList.glow = true
	u.quit = func() {}
	for _, e := range []*widget.Editor{&u.search, &u.branchBox, &u.sideBox} {
		e.SingleLine, e.Submit = true, true
	}
	for _, t := range []*fileTree{&u.files, &u.revFiles, &u.sides[0].fileTree, &u.sides[1].fileTree} {
		t.filter.SingleLine = true
	}
	u.infoList.Axis = layout.Vertical
	for _, l := range []*rowList{&u.sidebar, &u.history, &u.files.rowList, &u.revFiles.rowList, &u.startList, &u.sides[0].rowList, &u.sides[1].rowList} {
		l.hover, l.lastRow = -1, -1
	}
}

func (u *ui) layout(gtx layout.Context) layout.Dimensions {
	return u.screen(gtx, func(gtx layout.Context) {
		body := u.startView
		if u.m != nil {
			b := u.m.status.Branch
			if b == "" {
				b = tr("no branch")
			}
			if t := filepath.Base(u.m.root) + " (" + b + ") - Consen - Scribble"; t != u.titleFor {
				u.titleFor = t
				u.setTitle(t)
			}
		}
		switch {
		case u.m != nil && len(u.pages) > 0:
			body = u.pageView
		case u.m != nil:
			body = u.repoView
		}
		body(gtx)
		u.processLayer(gtx)
	})
}

// screen draws a window: the body, then dialogs and menus over it.
func (u *ui) screen(gtx layout.Context, body func(gtx layout.Context)) layout.Dimensions {
	if f := u.next; f != nil {
		u.next = nil
		f()
	}
	size := gtx.Constraints.Max
	gtx.Constraints = layout.Exact(size)
	fill(gtx, colBg, size)
	// The window area gets every pointer event first: menus open at u.mouse.
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: u, Kinds: pointer.Press | pointer.Release | pointer.Move | pointer.Drag}, key.Filter{Name: key.NameF5})
		if !ok {
			break
		}
		switch e := ev.(type) {
		case pointer.Event:
			u.mouse = e.Position.Round()
			if e.Kind == pointer.Press {
				pressSeq++ // combo boxes close when a press lands outside them
			}
			if e.Kind == pointer.Press || e.Kind == pointer.Release {
				// A click may change what was drawn before the button in this
				// frame. Without another frame that shows only when the pointer
				// moves again.
				redraw(gtx)
			}
		case key.Event:
			if e.State == key.Press && u.m != nil {
				u.m.refresh()
			}
		}
	}
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, u)
	body(gtx)
	u.dialogLayer(gtx)
	u.menuLayer(gtx)
	if w := u.blocked(); w != nil {
		if blocker(gtx, w) && w.raise != nil {
			w.raise()
		}
		if u.spawn == nil {
			u.window(gtx, windowSpec{title: w.title(), w: w.w, h: w.h, close: func() { u.next = func() { w.close() } }}, func(gtx layout.Context) layout.Dimensions {
				return w.body(gtx)
			})
			if f := w.u.next; f != nil {
				w.u.next = nil
				f()
			}
		}
	}
	if u.next != nil {
		redraw(gtx)
	}
	if u.clip != "" {
		u.copyText(gtx, u.clip)
		u.clip = ""
	}
	return layout.Dimensions{Size: size}
}

// redraw asks for another frame after this one.
func redraw(gtx layout.Context) { gtx.Execute(op.InvalidateCmd{}) }

// ---------- start screen ----------

func (u *ui) startView(gtx layout.Context) layout.Dimensions {
	for _, e := range u.startList.events(gtx, len(u.recent)) {
		if e.row < 0 || e.kind == rowMove || e.kind == rowEnter {
			continue
		}
		path := u.recent[e.row]
		if e.kind == rowContext {
			u.openMenu(menuItem{label: tr("Remove from list"), do: func() { recent.Remove(path); u.recent = recent.Load() }})
			continue
		}
		u.openOrExplain(path)
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(u.menuBar), layout.Rigid(u.repoTabs), layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{}.Layout(gtx, layout.Rigid(u.startActions), layout.Flexed(1, u.startRepos))
	}))
}

// startActions is the column on the left of the start page.
func (u *ui) startActions(gtx layout.Context) layout.Dimensions {
	size := image.Pt(gtx.Dp(230), gtx.Constraints.Max.Y)
	gtx.Constraints = layout.Exact(size)
	fill(gtx, rgb(colours.title), size)
	return layout.UniformInset(16).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		kids := []layout.FlexChild{layout.Rigid(u.text("Consen - Scribble", unit.Sp(18), colFg, font.Normal)), layout.Rigid(layout.Spacer{Height: 18}.Layout)}
		for _, t := range []tool{{id: "start.init", icon: "repo", text: tr("Create new repository"), do: u.askInit},
			{id: "start.open", icon: "folder", text: tr("Open repository"), do: u.askOpen}, {id: "start.clone", icon: "down", text: tr("Clone repository"), do: u.askClone}} {
			kids = append(kids, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				h := gtx.Dp(30)
				r := &toolRow{u: u, gtx: gtx, h: h}
				t.name = t.text
				r.add(t)
				return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, h)}
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
	})
}

func (u *ui) startRepos(gtx layout.Context) layout.Dimensions {
	return layout.UniformInset(16).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(u.text(tr("Recent repositories"), unit.Sp(16), colFg, font.Normal)),
			layout.Rigid(layout.Spacer{Height: 10}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if u.startErr != "" {
					return u.label(u.startErr, colError, font.Normal)(gtx)
				}
				if len(u.recent) == 0 {
					return u.label(tr("No recent repositories"), colMuted, font.Normal)(gtx)
				}
				return layout.Dimensions{}
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return u.startList.layout(gtx, u.th, len(u.recent), 44, func(gtx layout.Context, i int) {
					h := gtx.Constraints.Max.Y
					u.iconSized(gtx, "repo", gtx.Dp(6), (h-gtx.Dp(28))/2, 28, false)
					w := gtx.Constraints.Max.X - gtx.Dp(60)
					gtx.Constraints.Max.Y = h / 2
					st := op.Offset(image.Pt(0, gtx.Dp(3))).Push(gtx.Ops)
					u.cellW(gtx, filepath.Base(u.recent[i]), gtx.Dp(42), w, colFg, font.Bold)
					st.Pop()
					defer op.Offset(image.Pt(0, h/2-gtx.Dp(2))).Push(gtx.Ops).Pop()
					u.cell(gtx, tildePath(u.recent[i]), gtx.Dp(42), w, colMuted)
				})
			}))
	})
}

func (u *ui) openOrExplain(path string) {
	if err := u.open(path); err != nil {
		u.showError(tr("Open repository"), err)
		return
	}
	u.remember()
}

func (u *ui) askOpen() {
	f := newField(tr("Folder"), "")
	f.browse = u.browse(f)
	d := &dialog{title: tr("Open repository"), ok: tr("Open"), fields: []*dialogField{f}}
	d.do = func(d *dialog) bool {
		if err := u.open(strings.Trim(strings.TrimSpace(d.value(0)), `"`)); err != nil {
			d.err = err.Error()
			return false
		}
		u.remember()
		return true
	}
	u.openDialog(d)
}

// closePageWins closes the windows that show a screen: they hold the repository
// that was on screen when they opened.
func (u *ui) closePageWins() {
	var open []*win
	for _, w := range u.main().wins {
		if len(w.u.pages) > 0 {
			open = append(open, w)
		}
	}
	for _, w := range open {
		w.close()
	}
}

// hasPages is true when a page is open, on the main window or in a window of
// its own that came from u.
func (u *ui) hasPages() bool {
	if len(u.pages) > 0 {
		return true
	}
	for _, w := range u.main().wins {
		if w.owner == u && len(w.u.pages) > 0 {
			return true
		}
	}
	return false
}

// leavePages closes the open pages, then runs do; a page with unsaved work
// stays and asks.
func (u *ui) leavePages(do func()) {
	for len(u.pages) > 0 {
		p := u.pages[len(u.pages)-1]
		if !p.mayClose() {
			return
		}
		u.closePage(p)
	}
	// The windows that show a screen go as well.
	for _, w := range u.main().wins {
		if w.owner != u || len(w.u.pages) == 0 {
			continue
		}
		if !w.u.pages[len(w.u.pages)-1].mayClose() {
			return // it asks; it closes itself
		}
		w.close()
	}
	do()
}

// ---------- drawing helpers ----------

// cell draws one line of text at x, cut off at width w, centred in the row.
func (u *ui) cell(gtx layout.Context, s string, x, w int, fg color.NRGBA) int {
	if w <= 0 || s == "" {
		return 0
	}
	h := gtx.Constraints.Max.Y
	gtx.Constraints = layout.Constraints{Max: image.Pt(w, h)}
	m := op.Record(gtx.Ops)
	l := material.Label(u.th, uiSize, s)
	l.Color, l.MaxLines = fg, 1
	d := layoutLabel(gtx, l)
	call := m.Stop()
	defer op.Offset(image.Pt(x, (h-d.Size.Y)/2)).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
	return d.Size.X
}

// code draws monospace text at x in a diff row.
func (u *ui) code(gtx layout.Context, s string, x int, fg color.NRGBA) layout.Dimensions {
	gtx.Constraints = layout.Constraints{Max: image.Pt(1e6, 1e6)}
	l := material.Label(u.th, codeSize(), s)
	l.Font.Typeface, l.Color, l.MaxLines = u.mono, fg, 1
	m := op.Record(gtx.Ops)
	d := layoutLabel(gtx, l)
	call := m.Stop()
	// A glyph from a fallback font makes the text taller: align the baselines.
	defer op.Offset(image.Pt(x, gtx.Dp(codeHeight())*13/18-(d.Size.Y-d.Baseline))).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
	return d
}

func (u *ui) charWidth(gtx layout.Context) float32 {
	m := op.Record(gtx.Ops)
	d := u.code(gtx, strings.Repeat("0", 100), 0, colFg)
	m.Stop()
	return float32(d.Size.X) / 100
}

func (u *ui) text(s string, size unit.Sp, fg color.NRGBA, w font.Weight) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		l := material.Label(u.th, size, s)
		l.Color, l.Font.Weight = fg, w
		return layoutLabel(gtx, l)
	}
}

// oneLine is label cut off at the width.
func (u *ui) oneLine(s string, fg color.NRGBA, w font.Weight) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		l := material.Label(u.th, uiSize, s)
		l.Color, l.Font.Weight, l.MaxLines = fg, w, 1
		return layoutLabel(gtx, l)
	}
}

func (u *ui) label(s string, fg color.NRGBA, w font.Weight) layout.Widget {
	return u.text(s, uiSize, fg, w)
}

func fill(gtx layout.Context, c color.NRGBA, size image.Point) {
	paint.FillShape(gtx.Ops, c, clip.Rect{Max: size}.Op())
}

func background(gtx layout.Context, c color.NRGBA, w layout.Widget) layout.Dimensions {
	m := op.Record(gtx.Ops)
	d := w(gtx)
	call := m.Stop()
	fill(gtx, c, d.Size)
	call.Add(gtx.Ops)
	return d
}

func hline(gtx layout.Context) layout.Dimensions {
	size := image.Pt(gtx.Constraints.Max.X, 1)
	fill(gtx, colBorder, size)
	return layout.Dimensions{Size: size}
}
