package main

import (
	"image"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"consen-scribble/internal/git"
)

// cmpState holds the state of a compare (modeless diff) window.
type cmpState struct {
	u       *ui
	base    string
	target  string
	files   []git.FileChange
	fileErr error
	sel     int    // selected file index
	list    rowList
	pane    diffPane
	doc     *diffDoc
	docErr  error
	fileCh  chan struct {
		files []git.FileChange
		err   error
	}
	diffCh chan struct {
		doc *diffDoc
		err error
	}
}

func (u *ui) openCompareWin(base, target string) {
	m := u.m
	to := short(target)
	if to == "" {
		to = tr("working directory")
	}
	c := &cmpState{
		u:      u.child(),
		base:   base,
		target: target,
		sel:    -1,
		fileCh: make(chan struct{ files []git.FileChange; err error }, 1),
		diffCh: make(chan struct{ doc *diffDoc; err error }, 1),
	}
	c.list.hover, c.list.lastRow = -1, -1

	// Load file list in background.
	go func() {
		files, err := m.git.CompareFiles(m.ctx, base, target)
		select {
		case c.fileCh <- struct{ files []git.FileChange; err error }{files, err}:
		default:
		}
	}()

	w := &win{
		u:     c.u,
		owner: u,
		key:   "compare:" + base + ":" + target,
		title: func() string { return trf("%s compared with %s", to, short(base)) },
		w:     unit.Dp(960),
		h:     unit.Dp(600),
		modal: false,
		body:  c.body,
	}
	u.openWin(w)
}

func (c *cmpState) body(gtx layout.Context) layout.Dimensions {
	size := gtx.Constraints.Max
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()

	// Check for new data.
	select {
	case res := <-c.fileCh:
		c.files, c.fileErr = res.files, res.err
		redraw(gtx)
	default:
	}
	select {
	case res := <-c.diffCh:
		c.doc, c.docErr = res.doc, res.err
		redraw(gtx)
	default:
	}

	// Loading or error.
	paint.Fill(gtx.Ops, colBg)
	if c.files == nil && c.fileErr == nil {
		layout.UniformInset(12).Layout(gtx, c.u.label(tr("Loading…"), colMuted, font.Normal))
		return layout.Dimensions{Size: size}
	}
	if c.fileErr != nil {
		layout.UniformInset(12).Layout(gtx, c.u.label(c.fileErr.Error(), colError, font.Normal))
		return layout.Dimensions{Size: size}
	}

	// Split: file list on the left, diff on the right.
	layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = int(float32(gtx.Constraints.Max.X) * 0.33)
			return c.fileList(gtx)
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return c.u.diffView(gtx, &c.pane, c.doc, c.docErr, false)
		}),
	)
	return layout.Dimensions{Size: size}
}

func (c *cmpState) fileList(gtx layout.Context) layout.Dimensions {
	size := gtx.Constraints.Max
	rowH := gtx.Dp(unit.Dp(22))

	// Header.
	headerH := rowH
	defer clip.Rect{Max: image.Pt(size.X, headerH)}.Push(gtx.Ops).Pop()
	paint.FillShape(gtx.Ops, colBg2, clip.Rect{Max: image.Pt(size.X, headerH)}.Op())
	layout.Inset{Left: 4}.Layout(gtx, c.u.label(tr("State"), colMuted, font.Normal))
	layout.Inset{Left: 40}.Layout(gtx, c.u.label(tr("Path"), colMuted, font.Normal))

	// Scrollable list.
	gtx.Constraints.Min.Y = 0
	defer op.Offset(image.Pt(0, headerH)).Push(gtx.Ops).Pop()
	defer clip.Rect{Max: image.Pt(size.X, size.Y - headerH)}.Push(gtx.Ops).Pop()

	material.List(c.u.th, &c.list.list).Layout(gtx, len(c.files), func(gtx layout.Context, i int) layout.Dimensions {
		f := c.files[i]
		sel := i == c.sel
		bg := colBg
		if sel {
			bg = colSel
		} else if c.list.hover == i {
			bg = colHover
		}
		paint.FillShape(gtx.Ops, bg, clip.Rect{Max: gtx.Constraints.Max}.Op())

		state := stateLetter(f.State)
		lines := trf("+%d -%d", max(f.Added, 0), max(f.Deleted, 0))
		fg := colFg
		if sel {
			fg = rgb(0x90caf9)
		}

		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 4}.Layout(gtx, c.u.label(state, fg, font.Normal))
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 36}.Layout(gtx, c.u.oneLine(f.Path, fg, font.Normal))
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return c.u.oneLine(lines, colMuted, font.Normal)(gtx)
			}),
		)
	})

	// Events.
	c.list.rowPx = rowH
	for _, ev := range c.list.events(gtx, len(c.files)) {
		if ev.kind == rowClick {
			c.sel = ev.row
			c.loadDiff(ev.row)
		}
	}

	return layout.Dimensions{Size: size}
}

func (c *cmpState) loadDiff(idx int) {
	if idx < 0 || idx >= len(c.files) {
		c.doc, c.docErr = nil, nil
		return
	}
	f := c.files[idx]
	c.docErr = nil
	go func() {
		d, err := c.u.m.git.CompareFileDiff(c.u.m.ctx, c.base, c.target, f.Path, f.OldPath, git.DiffOptions{})
		res := struct{ doc *diffDoc; err error }{err: err}
		if err == nil {
			res.doc = newDiffDoc(d)
		}
		select {
		case c.diffCh <- res:
		default:
		}
	}()
}
