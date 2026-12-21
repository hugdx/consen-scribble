package main

import (
	"image"
	"strconv"

	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"consen-scribble/internal/git"
)

// searchState holds the state of a search-in-files (modeless) window.
type searchState struct {
	u        *ui
	rev      string // revision to search in
	query    string
	regex    bool
	icase    bool
	results  []git.GrepHit
	err      error
	sel      int
	list     rowList
	editor   widget.Editor
	regexChk widget.Bool
	icaseChk widget.Bool
	searchBtn widget.Clickable
}

func (u *ui) openSearchWin(rev string) {
	ss := &searchState{
		u:     u.child(),
		rev:   rev,
		icase: true,
	}
	ss.list.hover, ss.list.lastRow = -1, -1
	ss.editor.SingleLine = true

	w := &win{
		u:     ss.u,
		owner: u,
		key:   "search",
		title: func() string { return tr("Search in files") },
		w:     unit.Dp(800),
		h:     unit.Dp(500),
		modal: false,
		body:  ss.body,
	}
	u.openWin(w)
}

func (s *searchState) body(gtx layout.Context) layout.Dimensions {
	size := gtx.Constraints.Max
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()

	paint.Fill(gtx.Ops, colBg)

	layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return s.controls(gtx)
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return s.resultsView(gtx)
		}),
	)
	return layout.Dimensions{Size: size}
}

func (s *searchState) controls(gtx layout.Context) layout.Dimensions {
	return layout.UniformInset(8).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		paint.FillShape(gtx.Ops, colBg2, clip.Rect{Max: gtx.Constraints.Max}.Op())
		return layout.Flex{Axis: layout.Horizontal, Spacing: 6}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				s.query = s.editor.Text()
				return s.u.input(&s.editor, tr("Text"))(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Spacing: 8}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						s.regexChk.Value = s.regex
						return s.u.checkbox(&s.regexChk, tr("Regex"))(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						s.icaseChk.Value = s.icase
						return s.u.checkbox(&s.icaseChk, tr("Ignore case"))(gtx)
					}),
				)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if s.searchBtn.Clicked(gtx) && s.query != "" {
					s.doSearch()
				}
				if _, ok := nextKey(gtx, key.Filter{Focus: &s.editor, Name: key.NameReturn}); ok && s.query != "" {
					s.doSearch()
				}
				return s.searchBtn.Layout(gtx, s.u.button(button{id: "search.btn", label: tr("Search"), primary: true}))
			}),
		)
	})
}

func (s *searchState) doSearch() {
	s.query = s.editor.Text()
	if s.query == "" {
		return
	}
	opts := git.GrepOptions{Regex: s.regex, IgnoreCase: s.icase}
	go func() {
		res, err := s.u.m.git.GrepFiles(s.u.m.ctx, s.rev, s.query, opts)
		s.results = nil
		if err == nil {
			s.results = res.Hits
		}
		s.err = err
		s.u.invalidate()
	}()
}

func (s *searchState) resultsView(gtx layout.Context) layout.Dimensions {
	size := gtx.Constraints.Max
	rowH := gtx.Dp(unit.Dp(22))

	if s.results == nil && s.err == nil {
		layout.UniformInset(12).Layout(gtx, s.u.label(tr("Enter text and press Search"), colMuted, font.Normal))
		return layout.Dimensions{Size: size}
	}
	if s.err != nil {
		layout.UniformInset(12).Layout(gtx, s.u.label(s.err.Error(), colError, font.Normal))
		return layout.Dimensions{Size: size}
	}

	// Header.
	headerH := rowH
	defer clip.Rect{Max: image.Pt(size.X, headerH)}.Push(gtx.Ops).Pop()
	paint.FillShape(gtx.Ops, colBg2, clip.Rect{Max: image.Pt(size.X, headerH)}.Op())
	layout.Inset{Left: 4}.Layout(gtx, s.u.label(tr("Path"), colMuted, font.Normal))
	layout.Inset{Left: 320}.Layout(gtx, s.u.label(tr("Line"), colMuted, font.Normal))

	// Scrollable list.
	gtx.Constraints.Min.Y = 0
	defer op.Offset(image.Pt(0, headerH)).Push(gtx.Ops).Pop()
	defer clip.Rect{Max: image.Pt(size.X, size.Y - headerH)}.Push(gtx.Ops).Pop()

	material.List(s.u.th, &s.list.list).Layout(gtx, len(s.results), func(gtx layout.Context, i int) layout.Dimensions {
		h := s.results[i]
		sel := i == s.sel
		bg := colBg
		if sel {
			bg = colSel
		} else if s.list.hover == i {
			bg = colHover
		}
		paint.FillShape(gtx.Ops, bg, clip.Rect{Max: gtx.Constraints.Max}.Op())

		fg := colFg
		if sel {
			fg = rgb(0x90caf9)
		}

		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 4}.Layout(gtx, s.u.oneLine(h.Path, fg, font.Normal))
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 316}.Layout(gtx, s.u.label(strconv.Itoa(h.Line), fg, font.Normal))
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 380}.Layout(gtx, s.u.oneLine(h.Text, colMuted, font.Normal))
			}),
		)
	})

	// Events.
	s.list.rowPx = rowH
	for _, ev := range s.list.events(gtx, len(s.results)) {
		if ev.kind == rowClick {
			s.sel = ev.row
		}
	}

	return layout.Dimensions{Size: size}
}
