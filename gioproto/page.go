package main

import (
	"context"
	"image"
	"image/color"
	"strings"

	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"consen-scribble/internal/git"
)

// page is a full view over the tabs, such as the merge editor. Pages stack:
// closing one shows the one below.
type page interface {
	title() string
	actions() []button
	layout(gtx layout.Context) layout.Dimensions
	reload()        // after every operation
	mayClose() bool // false: the page asks the user itself
}

func (u *ui) openPage(p page) {
	u.pages = append(u.pages, p)
	p.reload()
}

// The usual sizes of the windows that show a screen.
const (
	pageWinW, pageWinH         = unit.Dp(960), unit.Dp(620)
	pageWinWideW, pageWinWideH = unit.Dp(1180), unit.Dp(700)
)

// keyedPage is a page whose window keeps one key, whatever its title is.
type keyedPage interface {
	page
	winKey() string
}

// openPageWin shows a screen in a window of its own instead of on top of the
// main one. build runs on the ui of that window, so its menus and dialogs open
// in the same window. Opening the same screen twice raises the window that is
// already there.
func (u *ui) openPageWin(w, h unit.Dp, build func(u *ui) page) {
	cu := u.child()
	cu.inWin = true
	cu.pages = []page{build(cu)}
	p := cu.pages[0]
	key := "page:" + p.title()
	if k, ok := p.(keyedPage); ok { // a screen that is open only once
		key = k.winKey()
	}
	if ex := u.main().findWin(func(x *win) bool { return x.key == key }); ex != nil {
		if ex.raise != nil {
			ex.raise()
		}
		return // it is already open
	}
	p.reload()
	u.openWin(&win{
		u:        cu,
		owner:    u,
		key:      key,
		title:    func() string { return cu.pages[0].title() },
		w:        w,
		h:        h,
		minW:     560,
		minH:     380,
		body:     cu.pageView,
		mayClose: p.mayClose,
	})
}

func (u *ui) closePage(p page) {
	for i, x := range u.pages {
		if x == p {
			u.pages = append(u.pages[:i:i], u.pages[i+1:]...)
			if len(u.pages) == 0 && u.win != nil {
				u.win.close() // the window had nothing left to show
			}
			return
		}
	}
}

func (u *ui) pageView(gtx layout.Context) layout.Dimensions {
	if len(u.pages) == 0 { // the window is on its way out
		return layout.Dimensions{}
	}
	p := u.pages[len(u.pages)-1]
	closeIt := func() {
		u.next = func() {
			if !p.mayClose() {
				return // the page asks the user itself
			}
			if u.win != nil { // a window of its own: closing the page closes it
				u.win.close()
				return
			}
			u.closePage(p)
		}
	}
	if len(u.dialogs) == 0 && u.menu == nil {
		if _, ok := nextKey(gtx, keyFilter{Name: key.NameEscape}); ok {
			closeIt()
		}
	}
	kids := []layout.FlexChild{}
	if !u.inWin { // the window has a title bar of its own
		kids = append(kids, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.titleBar(gtx, p.title(), closeIt) }))
	}
	kids = append(kids,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			fill(gtx, colBg, gtx.Constraints.Max)
			return layout.UniformInset(6).Layout(gtx, p.layout)
		}))
	if list := p.actions(); len(list) > 0 {
		kids = append(kids, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.footer(gtx, list...) }))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
}

// async runs work in the background and its result on the UI goroutine.
func (m *model) async(work func(ctx context.Context) func()) {
	go func() {
		if f := work(m.ctx); f != nil {
			m.post(f)
		}
	}()
}

// ---------- table page ----------

type tableCol struct {
	title string
	width unit.Dp // 0 = the rest of the width
	mono  bool
}

type tableRow struct {
	cells []string
	fg    *color.NRGBA // nil = normal
	data  any
}

// tablePage lists rows with a filter, a menu and optionally a detail pane.
type tablePage struct {
	u        *ui
	name     string
	cols     []tableCol
	load     func(ctx context.Context) ([]tableRow, error)
	buttons  func() []button
	menu     func(r tableRow) []menuItem
	open     func(r tableRow)                                        // double click
	detail   func(ctx context.Context, r tableRow) (*diffDoc, error) // pane below the table
	static   bool                                                    // the content never changes
	note     string
	all      []tableRow
	rows     []tableRow
	shown    string // filter in effect
	sel      int
	loading  bool
	err      error
	gen      int
	list     rowList
	filter   widget.Editor
	pane     diffPane
	doc      *diffDoc
	docErr   error
	docGen   int
	stopDoc  context.CancelFunc
	fraction float32 // share of the height for the table
}

func (u *ui) newTable(name string, cols []tableCol, load func(ctx context.Context) ([]tableRow, error)) *tablePage {
	p := &tablePage{u: u, name: name, cols: cols, load: load, sel: -1, fraction: 0.4}
	p.filter.SingleLine = true
	p.list.hover, p.list.lastRow = -1, -1
	return p
}

func (p *tablePage) title() string  { return p.name }
func (p *tablePage) mayClose() bool { return true }

func (p *tablePage) actions() []button {
	if p.buttons == nil {
		return nil
	}
	return p.buttons()
}

func (p *tablePage) reload() {
	if p.static && p.all != nil {
		return
	}
	p.gen++
	gen := p.gen
	p.loading = true
	p.u.async(func(ctx context.Context) func() {
		rows, err := p.load(ctx)
		return func() {
			if gen != p.gen {
				return
			}
			p.loading, p.err, p.all = false, err, rows
			p.applyFilter()
		}
	})
}

func (p *tablePage) applyFilter() {
	p.shown = p.filter.Text()
	want := strings.ToLower(strings.TrimSpace(p.shown))
	p.rows = p.all
	if want != "" {
		p.rows = nil
		for _, r := range p.all {
			if strings.Contains(strings.ToLower(strings.Join(r.cells, "\t")), want) {
				p.rows = append(p.rows, r)
			}
		}
	}
	p.sel = min(max(p.sel, 0), len(p.rows)-1)
	p.showDetail()
}

// selected is the current row.
func (p *tablePage) selected() (tableRow, bool) {
	if p.sel < 0 || p.sel >= len(p.rows) {
		return tableRow{}, false
	}
	return p.rows[p.sel], true
}

func (p *tablePage) showDetail() {
	if p.detail == nil {
		return
	}
	if p.stopDoc != nil {
		p.stopDoc()
	}
	p.docGen++
	p.doc, p.docErr = nil, nil
	r, ok := p.selected()
	if !ok {
		return
	}
	gen := p.docGen
	ctx, stop := context.WithCancel(p.u.m.ctx)
	p.stopDoc = stop
	p.u.m.async(func(context.Context) func() {
		d, err := p.detail(ctx, r)
		return func() {
			if gen == p.docGen {
				p.doc, p.docErr = d, err
			}
		}
	})
}

func (p *tablePage) choose(i int) {
	if i != p.sel && i >= 0 && i < len(p.rows) {
		p.sel = i
		p.showDetail()
	}
}

func (p *tablePage) layout(gtx layout.Context) layout.Dimensions {
	table := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(p.head), layout.Rigid(hline), layout.Flexed(1, p.body))
	}
	if p.detail == nil {
		return table(gtx)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Flexed(p.fraction, table),
		layout.Rigid(hline),
		layout.Flexed(1-p.fraction, func(gtx layout.Context) layout.Dimensions {
			return p.u.diffView(gtx, &p.pane, p.doc, p.docErr, p.sel >= 0)
		}))
}

func (p *tablePage) head(gtx layout.Context) layout.Dimensions {
	for {
		if _, ok := p.filter.Update(gtx); !ok {
			break
		}
	}
	if p.filter.Text() != p.shown {
		p.applyFilter()
	}
	count := trf("%d rows", len(p.rows))
	if p.loading {
		count = tr("Loading…")
	}
	kids := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 6, Right: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, p.u.input(&p.filter, tr("Filter"))),
				layout.Rigid(layout.Spacer{Width: 8}.Layout),
				layout.Rigid(p.u.label(count, colMuted, font.Normal)))
		})
	})}
	if p.note != "" {
		kids = append(kids, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 8, Right: 8, Bottom: 6}.Layout(gtx, p.u.label(p.note, colMuted, font.Normal))
		}))
	}
	kids = append(kids, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, gtx.Dp(rowH)))
		titles := make([]string, len(p.cols))
		for i, c := range p.cols {
			titles[i] = tr(c.title)
		}
		p.cells(gtx, titles, colMuted, false)
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
}

func (p *tablePage) cells(gtx layout.Context, cells []string, fg color.NRGBA, mono bool) {
	total, fixed := gtx.Constraints.Max.X-gtx.Dp(scrollbarW)-gtx.Dp(8), 0
	for _, c := range p.cols {
		fixed += gtx.Dp(c.width)
	}
	x := gtx.Dp(8)
	for i, c := range p.cols {
		w := gtx.Dp(c.width)
		if c.width == 0 {
			w = max(0, total-fixed)
		}
		if i < len(cells) {
			if c.mono && mono {
				st := image.Pt(x, gtx.Dp(2))
				p.u.codeClipped(gtx, cells[i], st, w, fg)
			} else {
				p.u.cell(gtx, cells[i], x, w-gtx.Dp(8), fg)
			}
		}
		x += w
	}
}

func (p *tablePage) body(gtx layout.Context) layout.Dimensions {
	for _, e := range p.list.events(gtx, len(p.rows)) {
		switch {
		case e.kind == rowMove && len(p.rows) > 0:
			i := min(max(p.sel+e.row, 0), len(p.rows)-1)
			p.choose(i)
			p.list.show(i)
		case e.kind == rowEnter:
			if r, ok := p.selected(); ok && p.open != nil {
				p.open(r)
			}
		case e.row >= 0 && e.row < len(p.rows) && e.kind != rowMove:
			p.choose(e.row)
			if e.kind == rowDouble && p.open != nil {
				p.open(p.rows[e.row])
			}
			if e.kind == rowContext && p.menu != nil {
				p.u.openMenu(p.menu(p.rows[e.row])...)
			}
		}
	}
	if p.err != nil || len(p.rows) == 0 {
		msg, fg := tr("Nothing to show"), colMuted
		if p.loading {
			msg = tr("Loading…")
		}
		if p.err != nil {
			msg, fg = p.err.Error(), colError
		}
		size := gtx.Constraints.Max
		layout.UniformInset(12).Layout(gtx, p.u.label(msg, fg, font.Normal))
		return layout.Dimensions{Size: size}
	}
	return p.list.layout(gtx, p.u.th, len(p.rows), rowH, func(gtx layout.Context, i int) {
		if i == p.sel {
			fill(gtx, colSel, gtx.Constraints.Max)
		}
		fg := colFg
		if p.rows[i].fg != nil {
			fg = *p.rows[i].fg
		}
		p.cells(gtx, p.rows[i].cells, fg, true)
	})
}

// filesPage lists changed files with the diff of the selected one.
func (u *ui) filesPage(name string, load func(ctx context.Context) ([]git.FileChange, error),
	diff func(ctx context.Context, f git.FileChange) (git.FileDiff, error)) *tablePage {
	p := u.newTable(name, []tableCol{{title: "State", width: 60}, {title: "Path"}, {title: "Lines", width: 110}},
		func(ctx context.Context) ([]tableRow, error) {
			files, err := load(ctx)
			rows := make([]tableRow, 0, len(files))
			for _, f := range files {
				letter := stateLetter(f.State)
				rows = append(rows, tableRow{cells: []string{letter, f.Path, trf("+%d -%d", max(f.Added, 0), max(f.Deleted, 0))}, data: f})
			}
			return rows, err
		})
	p.static, p.fraction = true, 0.3
	p.detail = func(ctx context.Context, r tableRow) (*diffDoc, error) {
		d, err := diff(ctx, r.data.(git.FileChange))
		return newDiffDoc(d), err
	}
	p.menu = func(r tableRow) []menuItem {
		path := r.data.(git.FileChange).Path
		return []menuItem{{label: tr("Copy path"), do: func() { u.clip = path }}}
	}
	return p
}

// codeClipped draws monospace text cut off at width w.
func (u *ui) codeClipped(gtx layout.Context, s string, at image.Point, w int, fg color.NRGBA) {
	if len(s) > 2*maxCols {
		s = strings.ToValidUTF8(s[:2*maxCols], "")
	}
	s, _ = expand(s, 0)
	defer op.Offset(at).Push(gtx.Ops).Pop()
	defer clipRect(gtx, image.Pt(w, gtx.Constraints.Max.Y)).Pop()
	u.code(gtx, s, 0, fg)
}

// newTextDoc shows plain text (a file, the output of a command) in a diff
// pane. numbers adds line numbers.
func newTextDoc(path, text string, numbers bool) *diffDoc {
	var h git.DiffHunk
	if text != "" {
		for i, l := range strings.Split(strings.TrimSuffix(text, "\n"), "\n") {
			d := git.DiffLine{Kind: git.LineContext, Text: strings.TrimSuffix(l, "\r")}
			if numbers {
				d.NewLine = i + 1
			}
			h.Lines = append(h.Lines, d)
		}
	}
	doc := newDiffDoc(git.FileDiff{Path: path, Hunks: []git.DiffHunk{h}})
	doc.rows = doc.rows[1:] // no hunk header
	doc.plain, doc.lined = true, numbers && text != ""
	return doc
}
