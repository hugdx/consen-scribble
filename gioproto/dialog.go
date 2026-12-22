package main

import (
	"image"
	"strconv"

	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

// choice is one option of a setting or dialog.
type choice struct{ value, label string }

type dialogField struct {
	label   string
	editor  widget.Editor
	tall    bool            // several lines
	browse  func()          // "…" button next to the field
	options func() []string // values offered by the arrow button
	fixed   bool            // only the options can be chosen
	disable func() bool
}

func (f *dialogField) text() string { return f.editor.Text() }

func (f *dialogField) set(s string) {
	f.editor.SetText(s)
	f.editor.SetCaret(f.editor.Len(), 0)
}

// dialogChoice is a list of exclusive options.
type dialogChoice struct {
	label   string
	options []choice
	value   string
	inline  bool // next to each other
	disable func() bool
}

type dialogCheck struct {
	label   string
	value   widget.Bool
	disable func() bool
}

// dialogItem is one part of a dialog from top to bottom; one of the fields is
// set.
type dialogItem struct {
	field   *dialogField
	check   *dialogCheck
	choice  *dialogChoice
	text    string
	dynamic func() string // yellow box with a hint
	group   string        // title of a box around items
	items   []dialogItem
	buttons []button
	hidden  func() bool
}

// dialog is a modal form. do runs on OK; returning false keeps it open.
type dialog struct {
	title, text string
	items       []dialogItem // else the fields, choices and checks below in this order
	fields      []*dialogField
	checks      []*dialogCheck
	choices     []*dialogChoice
	ok          string // "" = only a Close button
	danger      bool
	plain       bool     // no Cancel button, as in the forms of Git Extensions
	extra       []button // before OK
	err         string
	do          func(d *dialog) bool
	cancel      func()
	shown       bool
	tick        func() // before every frame
	wide        bool
	list        widget.List
	prompt      string // askpass prompt id
}

func newField(label, value string) *dialogField {
	f := &dialogField{label: label}
	f.editor.SingleLine, f.editor.Submit = true, true
	f.set(value)
	return f
}

// newCombo is a field with a list of values. fixed: nothing else is allowed.
func newCombo(label, value string, fixed bool, options func() []string) *dialogField {
	f := newField(label, value)
	f.options, f.fixed = options, fixed
	return f
}

// newText is a field for several lines.
func newText(label, value string) *dialogField {
	f := &dialogField{label: label, tall: true}
	f.editor.SetText(value)
	return f
}

func newCheck(label string, on bool) *dialogCheck {
	c := &dialogCheck{label: label}
	c.value.Value = on
	return c
}

func (d *dialog) value(i int) string { return d.fields[i].editor.Text() }
func (d *dialog) on(i int) bool      { return d.checks[i].value.Value }

// content is the form as items.
func (d *dialog) content() []dialogItem {
	if d.items != nil {
		return d.items
	}
	var out []dialogItem
	for _, f := range d.fields {
		out = append(out, dialogItem{field: f})
	}
	for _, c := range d.choices {
		out = append(out, dialogItem{choice: c})
	}
	for _, c := range d.checks {
		out = append(out, dialogItem{check: c})
	}
	return out
}

// eachField visits the fields that are shown, those in groups too.
func eachField(items []dialogItem, f func(*dialogField)) {
	for _, it := range items {
		if it.hidden != nil && it.hidden() {
			continue
		}
		if it.field != nil {
			f(it.field)
		}
		eachField(it.items, f)
	}
}

func (u *ui) openDialog(d *dialog) { u.dialogs = append(u.dialogs, d) }

// confirm asks before something that loses data.
func (u *ui) confirm(title, text, ok string, do func()) {
	u.openDialog(&dialog{title: title, text: text, ok: ok, danger: true, do: func(*dialog) bool { do(); return true }})
}

// confirmIf asks only when the settings say so.
func (u *ui) confirmIf(ask bool, title, text, ok string, do func()) {
	if ask {
		u.confirm(title, text, ok, do)
	} else {
		do()
	}
}

func (u *ui) showError(title string, err error) {
	u.openDialog(&dialog{title: title, text: err.Error()})
}

func (u *ui) closeDialog(d *dialog) {
	for i, x := range u.dialogs {
		if x == d {
			u.dialogs = append(u.dialogs[:i:i], u.dialogs[i+1:]...)
			return
		}
	}
}

// closePrompt closes the dialog of a question that git no longer asks.
func (u *ui) closePrompt(id string) {
	for _, d := range u.dialogs {
		if d.prompt == id {
			u.closeDialog(d)
			return
		}
	}
}

func (u *ui) dialogLayer(gtx layout.Context) {
	if len(u.dialogs) == 0 {
		return
	}
	d := u.dialogs[len(u.dialogs)-1]
	blocker(gtx, d)
	if d.tick != nil {
		d.tick()
	}
	items := d.content()
	if !d.shown {
		d.shown = true
		var first *dialogField
		eachField(items, func(f *dialogField) {
			if first == nil && !f.fixed && (f.disable == nil || !f.disable()) {
				first = f
			}
		})
		if first != nil {
			gtx.Execute(key.FocusCmd{Tag: &first.editor})
		} else {
			gtx.Execute(key.FocusCmd{Tag: d})
		}
	}
	accept, dismiss := false, false
	eachField(items, func(f *dialogField) { accept = submitted(gtx, &f.editor) || accept })
	for u.menu == nil {
		// Enter reaches the dialog itself only when no field has the focus.
		ev, ok := gtx.Event(key.FocusFilter{Target: d}, key.Filter{Name: key.NameEscape}, key.Filter{Focus: d, Name: key.NameReturn})
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			if e.Name == key.NameEscape {
				dismiss = true
			} else if !d.danger { // a stray Enter must not lose data
				accept = true
			}
		}
	}
	btns := append([]button(nil), d.extra...)
	if d.ok != "" {
		btns = append(btns, button{id: "dlg.ok", label: d.ok, primary: !d.danger, danger: d.danger, do: func() { accept = true }})
	}
	if d.ok == "" {
		btns = append(btns, button{id: "dlg.cancel", label: tr("Close"), primary: true, do: func() { dismiss = true }})
	} else if !d.plain {
		btns = append(btns, button{id: "dlg.cancel", label: tr("Cancel"), do: func() { dismiss = true }})
	}
	w := unit.Dp(540)
	if d.wide {
		w = 860
	}
	before := choicesOf(items)
	u.window(gtx, windowSpec{title: d.title, w: w, close: func() { dismiss = true }}, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.Y = 0
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.Y = 0
				d.list.Axis = layout.Vertical
				return material.List(u.th, &d.list).Layout(gtx, 1, func(gtx layout.Context, _ int) layout.Dimensions {
					return layout.UniformInset(14).Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.dialogBody(gtx, d, items) })
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.footer(gtx, btns...) }))
	})
	if choicesOf(items) != before { // Enter is for the dialog, not for the box that was clicked
		gtx.Execute(key.FocusCmd{Tag: d})
	}
	if dismiss || accept {
		redraw(gtx)
	}
	switch {
	case dismiss, accept && d.ok == "":
		u.closeDialog(d)
		if d.cancel != nil {
			d.cancel()
		}
	case accept:
		if d.do == nil || d.do(d) {
			u.closeDialog(d)
		}
	}
}

// choicesOf is the state of all boxes and radio buttons.
func choicesOf(items []dialogItem) string {
	s := ""
	for _, it := range items {
		if it.check != nil {
			s += strconv.FormatBool(it.check.value.Value)
		}
		if it.choice != nil {
			s += it.choice.value + ";"
		}
		s += choicesOf(it.items)
	}
	return s
}

func (u *ui) dialogBody(gtx layout.Context, d *dialog, items []dialogItem) layout.Dimensions {
	var kids []layout.FlexChild
	gap := func() {
		if len(kids) > 0 {
			kids = append(kids, layout.Rigid(layout.Spacer{Height: 10}.Layout))
		}
	}
	if d.text != "" {
		kids = append(kids, layout.Rigid(u.label(d.text, colFg, font.Normal)))
	}
	if len(items) > 0 {
		gap()
		kids = append(kids, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.dialogItems(gtx, items) }))
	}
	if d.err != "" {
		gap()
		kids = append(kids, layout.Rigid(u.label(d.err, colError, font.Normal)))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
}

// dialogItems lays the items out with the labels in a column on the left.
func (u *ui) dialogItems(gtx layout.Context, items []dialogItem) layout.Dimensions {
	labelW := 0
	for _, it := range items {
		s := ""
		if it.field != nil && !it.field.tall {
			s = it.field.label
		} else if it.choice != nil {
			s = it.choice.label
		}
		if s != "" {
			labelW = max(labelW, u.measure(gtx, s)+gtx.Dp(12))
		}
	}
	labelW = min(labelW, gtx.Constraints.Max.X*45/100)
	labelled := func(s string, w layout.Widget) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			if s == "" {
				return w(gtx)
			}
			return layout.Flex{}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X, gtx.Constraints.Max.X = labelW, labelW
					return layout.Inset{Top: 3, Right: 8}.Layout(gtx, u.label(s, colFg, font.Normal))
				}),
				layout.Flexed(1, w))
		}
	}
	var kids []layout.FlexChild
	for _, it := range items {
		if it.hidden != nil && it.hidden() {
			continue
		}
		if len(kids) > 0 {
			kids = append(kids, layout.Rigid(layout.Spacer{Height: 7}.Layout))
		}
		var w layout.Widget
		switch {
		case it.field != nil && it.field.tall:
			w = func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(u.label(it.field.label, colFg, font.Normal)),
					layout.Rigid(layout.Spacer{Height: 4}.Layout), layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.dialogField(gtx, it.field) }))
			}
		case it.field != nil:
			w = labelled(it.field.label, func(gtx layout.Context) layout.Dimensions { return u.dialogField(gtx, it.field) })
		case it.check != nil:
			w = func(gtx layout.Context) layout.Dimensions {
				if it.check.disable != nil && it.check.disable() {
					gtx = gtx.Disabled()
				}
				return u.checkbox(&it.check.value, it.check.label)(gtx)
			}
		case it.choice != nil:
			w = labelled(it.choice.label, func(gtx layout.Context) layout.Dimensions { return u.dialogChoice(gtx, it.choice) })
		case it.group != "":
			w = u.group(it.group, func(gtx layout.Context) layout.Dimensions { return u.dialogItems(gtx, it.items) })
		case it.buttons != nil:
			w = func(gtx layout.Context) layout.Dimensions { return u.wrapped(gtx, it.buttons) }
		case it.dynamic != nil:
			w = u.notice(it.dynamic())
		default:
			w = u.label(it.text, colFg, font.Normal)
		}
		kids = append(kids, layout.Rigid(w))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
}

// notice is a yellow box with a hint.
func (u *ui) notice(s string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return background(gtx, rgb(colours.banner), func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.UniformInset(7).Layout(gtx, u.label(s, colFg, font.Normal))
		})
	}
}

func (u *ui) dialogChoice(gtx layout.Context, c *dialogChoice) layout.Dimensions {
	off := c.disable != nil && c.disable()
	axis := layout.Vertical
	if c.inline {
		axis = layout.Horizontal
	}
	var kids []layout.FlexChild
	for i, o := range c.options {
		if i > 0 && c.inline {
			kids = append(kids, layout.Rigid(layout.Spacer{Width: 14}.Layout))
		}
		kids = append(kids, layout.Rigid(u.radio("dlg.choice."+c.label+"."+o.value, o.label, c.value == o.value, off, func() { c.value = o.value })))
	}
	return layout.Flex{Axis: axis}.Layout(gtx, kids...)
}

func (u *ui) dialogField(gtx layout.Context, f *dialogField) layout.Dimensions {
	if f.disable != nil && f.disable() {
		gtx = gtx.Disabled()
	}
	if f.tall {
		h := gtx.Dp(130)
		if f.editor.Len() > 600 {
			h = gtx.Dp(300)
		}
		size := image.Pt(gtx.Constraints.Max.X, h)
		gtx.Constraints = layout.Exact(size)
		fill(gtx, colBg, size)
		layout.UniformInset(5).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			st := material.Editor(u.th, &f.editor, "")
			st.TextSize, st.HintColor, st.SelectionColor = uiSize, colMuted, colSelText
			return layoutEditor(gtx, u.th.Shaper, st)
		})
		frame(gtx, size)
		if gtx.Focused(&f.editor) {
			paint.FillShape(gtx.Ops, colPrimary, clip.Rect{Min: image.Pt(0, size.Y-gtx.Dp(1)), Max: size}.Op())
		}
		return layout.Dimensions{Size: size}
	}
	box := func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, gtx.Dp(24)))
		if f.options == nil {
			u.plainInput(gtx, &f.editor, "")
			return layout.Dimensions{Size: gtx.Constraints.Max}
		}
		list := func() (out []menuItem) {
			for _, o := range f.options() {
				out = append(out, menuItem{label: o, do: func() { f.set(o) }})
			}
			return out
		}
		if f.fixed {
			return u.combo(gtx, "combo "+f.label, nil, f.text(), list)
		}
		return u.combo(gtx, "combo "+f.label, &f.editor, f.text(), list)
	}
	if f.browse == nil {
		return box(gtx)
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, layout.Flexed(1, box),
		layout.Rigid(layout.Spacer{Width: 6}.Layout), layout.Rigid(u.button(button{id: "dlg.browse." + f.label, label: tr("Browse…"), do: f.browse})))
}
