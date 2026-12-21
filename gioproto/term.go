package main

import (
	"image"
	"image/color"
	"io"
	"os"
	"runtime"
	"strings"
	"sync"

	"gioui.org/font"
	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/transfer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/vt"

	"consen-scribble/internal/git"
	"consen-scribble/internal/settings"
	"consen-scribble/internal/terminal"
)

const termHistory = 500 // lines; a line of 120 cells takes about 15 KB

// term is the shell of one repository.
type term struct {
	mu    sync.Mutex // guards emu, which the reader goroutine writes to
	emu   *vt.Emulator
	proc  terminal.Process
	in    chan []byte
	ended chan struct{} // closed when the shell has exited
	code  int

	size     terminal.Size
	back     int // lines scrolled back
	scroll   float32
	selA     image.Point // selection, column and line counted from the oldest line
	selB     image.Point
	selected bool
	charW    float32
	rowH     int
	paste    string
}

// startTerm starts the shell chosen in the settings.
func startTerm(dir string, changed func()) (*term, error) {
	f, _ := store().Peek() // a damaged file gives the defaults
	p, err := settings.ValidateTerminal(f.Terminal)
	if err != nil {
		return nil, err
	}
	shell, args, err := terminal.ResolveShell(p.Shell, p.Args, runtime.GOOS, terminal.OSLookup())
	if err != nil {
		return nil, err
	}
	size := terminal.Size{Cols: 80, Rows: 24}
	proc, err := terminal.Start(terminal.Spec{Shell: shell, Args: args, Dir: dir, Size: size,
		Env: terminal.Environ(os.Environ(), runtime.GOOS, version, git.EnrichedPath)})
	if err != nil {
		return nil, err
	}
	t := &term{emu: vt.NewEmulator(size.Cols, size.Rows), proc: proc, size: size, in: make(chan []byte, 1024), ended: make(chan struct{})}
	t.emu.SetScrollbackSize(termHistory)
	go func() { // output of the shell
		buf := make([]byte, 32<<10)
		for {
			n, err := proc.Read(buf)
			if n > 0 {
				t.mu.Lock()
				_, _ = t.emu.Write(buf[:n])
				t.mu.Unlock()
				changed()
			}
			if err != nil {
				return
			}
		}
	}()
	go func() { // keys, and the emulator's answers to queries of the shell
		buf := make([]byte, 4096)
		for {
			n, err := t.emu.Read(buf)
			if n > 0 {
				t.send(string(buf[:n]))
			}
			if err != nil {
				return
			}
		}
	}()
	go func() {
		for {
			select {
			case b := <-t.in:
				if _, err := proc.Write(b); err != nil {
					return
				}
			case <-t.ended:
				return
			}
		}
	}()
	go func() {
		t.code, _ = proc.Wait()
		close(t.ended)
		changed()
	}()
	return t, nil
}

// send queues input for the shell without waiting for it.
func (t *term) send(s string) {
	select {
	case t.in <- []byte(s):
	case <-t.ended:
	}
}

func (t *term) close() { _ = t.proc.Kill() }

// cell is the cell at a line counted from the oldest kept line.
func (t *term) cell(x, line int) *uv.Cell {
	if h := t.emu.ScrollbackLen(); line >= h {
		return t.emu.CellAt(x, line-h)
	}
	return t.emu.ScrollbackCellAt(x, line)
}

func (t *term) lineText(line, from, to int) string {
	var b strings.Builder
	for x := from; x < to; x++ {
		c := t.cell(x, line)
		switch {
		case c == nil || c.Content == "" && c.Width != 0:
			b.WriteByte(' ')
		default:
			b.WriteString(c.Content) // "" for the second half of a wide one
		}
	}
	return strings.TrimRight(b.String(), " ")
}

// span is the selection in reading order.
func (t *term) span() (a, b image.Point) {
	a, b = t.selA, t.selB
	if b.Y < a.Y || b.Y == a.Y && b.X < a.X {
		a, b = b, a
	}
	return a, b
}

func (t *term) selection() string {
	if !t.selected {
		return ""
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	a, b := t.span()
	var lines []string
	for y := a.Y; y <= b.Y && y < t.emu.ScrollbackLen()+t.emu.Height(); y++ {
		from, to := 0, t.emu.Width()
		if y == a.Y {
			from = a.X
		}
		if y == b.Y {
			to = min(b.X+1, to)
		}
		lines = append(lines, t.lineText(y, from, to))
	}
	return strings.Join(lines, "\n")
}

var termKeys = map[key.Name]rune{
	key.NameUpArrow: uv.KeyUp, key.NameDownArrow: uv.KeyDown, key.NameLeftArrow: uv.KeyLeft, key.NameRightArrow: uv.KeyRight,
	key.NameHome: uv.KeyHome, key.NameEnd: uv.KeyEnd, key.NamePageUp: uv.KeyPgUp, key.NamePageDown: uv.KeyPgDown,
	key.NameDeleteForward: uv.KeyDelete, key.NameDeleteBackward: uv.KeyBackspace, key.NameTab: uv.KeyTab, key.NameReturn: uv.KeyEnter,
	key.NameEnter: uv.KeyEnter, key.NameEscape: uv.KeyEscape,
	key.NameF1: uv.KeyF1, key.NameF2: uv.KeyF2, key.NameF3: uv.KeyF3, key.NameF4: uv.KeyF4, key.NameF5: uv.KeyF5, key.NameF6: uv.KeyF6,
	key.NameF7: uv.KeyF7, key.NameF8: uv.KeyF8, key.NameF9: uv.KeyF9, key.NameF10: uv.KeyF10, key.NameF11: uv.KeyF11, key.NameF12: uv.KeyF12,
}

func (u *ui) showTerm() {
	u.tab, u.bottom, u.hideBottom = tabHistory, bottomConsole, false
	if m := u.m; m.term == nil {
		t, err := startTerm(m.root, u.invalidate)
		if err != nil {
			u.showError("Terminal", err)
			return
		}
		m.term = t
		u.focusTerm = true
	}
}

func (u *ui) termKey(gtx layout.Context, t *term, e key.Event) {
	ctrl, alt, shift := e.Modifiers.Contain(key.ModCtrl), e.Modifiers.Contain(key.ModAlt), e.Modifiers.Contain(key.ModShift)
	paste := func() { gtx.Execute(clipboard.ReadCmd{Tag: t}) }
	var mod uv.KeyMod
	for _, x := range []struct {
		on bool
		m  uv.KeyMod
	}{{ctrl, uv.ModCtrl}, {alt, uv.ModAlt}, {shift, uv.ModShift}} {
		if x.on {
			mod |= x.m
		}
	}
	code, special := termKeys[e.Name]
	switch {
	case special:
	case ctrl && alt: // AltGr: the character comes as text
		return
	case ctrl && e.Name == "C" && (shift || t.selected):
		u.clip = t.selection()
		t.selected = false
		return
	case ctrl && e.Name == "V":
		paste()
		return
	case e.Modifiers.Contain(key.ModCommand) && e.Name == "C":
		u.clip = t.selection()
		return
	case e.Modifiers.Contain(key.ModCommand) && e.Name == "V":
		paste()
		return
	case (ctrl || alt) && len(e.Name) == 1:
		code = rune(strings.ToLower(string(e.Name))[0])
	case ctrl && e.Name == key.NameSpace:
		code = ' '
	default:
		return // printable keys come as text
	}
	t.back, t.selected = 0, false
	t.emu.SendKey(uv.KeyPressEvent{Code: code, Mod: mod})
}

func (u *ui) termEvents(gtx layout.Context, t *term) {
	at := func(p pointer.Event) image.Point {
		t.mu.Lock()
		defer t.mu.Unlock()
		x := min(max(int(p.Position.X/t.charW), 0), t.emu.Width()-1)
		y := min(max(int(p.Position.Y)/t.rowH, 0), t.emu.Height()-1)
		return image.Pt(x, max(0, t.emu.ScrollbackLen()-t.back+y))
	}
	any := key.ModCtrl | key.ModAlt | key.ModShift | key.ModCommand
	for {
		ev, ok := gtx.Event(
			key.FocusFilter{Target: t},
			key.Filter{Focus: t, Optional: any},
			key.Filter{Focus: t, Name: key.NameTab, Optional: any}, // else Tab moves the focus
			transfer.TargetFilter{Target: t, Type: "application/text"},
			pointer.Filter{Target: t, Kinds: pointer.Press | pointer.Drag | pointer.Scroll, ScrollY: pointer.ScrollRange{Min: -1e6, Max: 1e6}},
		)
		if !ok {
			return
		}
		switch e := ev.(type) {
		case key.EditEvent:
			t.back, t.selected = 0, false
			t.emu.SendText(e.Text)
		case key.Event:
			if e.State == key.Press {
				u.termKey(gtx, t, e)
			}
		case transfer.DataEvent:
			r := e.Open()
			b, err := io.ReadAll(io.LimitReader(r, 1<<20))
			r.Close()
			if err == nil {
				t.paste = strings.ReplaceAll(string(b), "\r\n", "\n")
			}
			if s := t.paste; strings.Contains(strings.TrimSuffix(s, "\n"), "\n") {
				// Without this a shell runs every line at once.
				u.confirm(tr("Paste several lines"), tr("The shell may run each line at once:")+"\n\n"+s, tr("Paste"), func() { t.emu.Paste(s); u.focusTerm = true })
			} else if s != "" {
				t.emu.Paste(s)
			}
		case pointer.Event:
			switch {
			case e.Kind == pointer.Scroll:
				t.scroll += e.Scroll.Y / float32(t.rowH)
				n := int(t.scroll)
				t.scroll -= float32(n)
				t.mu.Lock()
				t.back = min(max(t.back-n, 0), t.emu.ScrollbackLen())
				t.mu.Unlock()
			case e.Kind == pointer.Press && e.Buttons.Contain(pointer.ButtonSecondary):
				gtx.Execute(key.FocusCmd{Tag: t})
				u.openMenu(menuItem{label: tr("Copy"), disabled: !t.selected, do: func() { u.clip = t.selection() }},
					menuItem{label: tr("Paste"), do: func() { u.pasteTerm = true }})
			case e.Kind == pointer.Press:
				gtx.Execute(key.FocusCmd{Tag: t})
				t.selA = at(e)
				t.selB, t.selected = t.selA, false
			case e.Kind == pointer.Drag && e.Buttons.Contain(pointer.ButtonPrimary):
				if p := at(e); p != t.selA || t.selected {
					t.selB, t.selected = p, true
				}
			}
		}
	}
}

func (u *ui) termTab(gtx layout.Context) layout.Dimensions {
	size, t := gtx.Constraints.Max, u.m.term
	if t == nil {
		return layout.Dimensions{Size: size}
	}
	select {
	case <-t.ended:
		return layout.UniformInset(12).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(u.label(trf("The shell has ended (exit code %d).", t.code), colMuted, font.Normal)),
				layout.Rigid(layout.Spacer{Height: 8}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = 0
					return u.buttons(gtx, button{id: "term.again", label: tr("Start again"), primary: true, do: func() { u.next = func() { u.m.term = nil; u.showTerm() } }})
				}))
		})
	default:
	}
	fill(gtx, colBg3, size)
	t.charW, t.rowH = u.charWidth(gtx), gtx.Dp(codeHeight())
	pad := gtx.Dp(4)
	want := terminal.ClampSize(terminal.Size{Cols: max(2, int(float32(size.X-2*pad)/t.charW)), Rows: max(1, (size.Y-2*pad)/t.rowH)})
	if want != t.size {
		t.size = want
		t.mu.Lock()
		t.emu.Resize(want.Cols, want.Rows)
		t.mu.Unlock()
		go func() { _ = t.proc.Resize(want) }()
	}
	if u.focusTerm && len(u.dialogs) == 0 {
		u.focusTerm = false
		gtx.Execute(key.FocusCmd{Tag: t})
	}
	if u.pasteTerm {
		u.pasteTerm = false
		gtx.Execute(clipboard.ReadCmd{Tag: t})
	}
	defer op.Offset(image.Pt(pad, pad)).Push(gtx.Ops).Pop()
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, t)
	key.InputHintOp{Tag: t, Hint: key.HintText}.Add(gtx.Ops)
	u.termEvents(gtx, t)
	u.drawTerm(gtx, t)
	return layout.Dimensions{Size: size}
}

func (u *ui) drawTerm(gtx layout.Context, t *term) {
	t.mu.Lock()
	defer t.mu.Unlock()
	cols, rows, hist := t.emu.Width(), t.emu.Height(), t.emu.ScrollbackLen()
	t.back = min(t.back, hist)
	top := hist - t.back
	selFrom, selTo := t.span()
	px := func(col int) int { return int(float32(col) * t.charW) }
	for y := range rows {
		line := top + y
		st := op.Offset(image.Pt(0, y*t.rowH)).Push(gtx.Ops)
		for x := 0; x < cols; {
			c := t.cell(x, line)
			fg, bg := cellColors(c)
			sel := func(x int) bool {
				return t.selected && (line > selFrom.Y || line == selFrom.Y && x >= selFrom.X) && (line < selTo.Y || line == selTo.Y && x <= selTo.X)
			}
			on := sel(x)
			// A run is a stretch of plain cells that look the same.
			var b strings.Builder
			end := x
			for end < cols {
				n := t.cell(end, line)
				nf, nb := cellColors(n)
				plain := n == nil || n.Width <= 1 && (n.Content == "" || n.Content[0] < 0xe2)
				if end > x && (nf != fg || nb != bg || sel(end) != on || !plain) {
					break
				}
				if n == nil || n.Content == "" {
					b.WriteByte(' ')
				} else {
					b.WriteString(n.Content)
				}
				end++
				if !plain {
					end = x + max(1, n.Width)
					break
				}
			}
			if on {
				bg = colSelText
			}
			if bg.A > 0 {
				paint.FillShape(gtx.Ops, bg, clip.Rect{Min: image.Pt(px(x), 0), Max: image.Pt(px(end), t.rowH)}.Op())
			}
			if s := b.String(); strings.TrimSpace(s) != "" {
				u.code(gtx, s, px(x), fg)
			}
			x = end
		}
		st.Pop()
	}
	if cur := t.emu.CursorPosition(); t.back == 0 && !t.emu.CursorHidden() {
		box := clip.Rect{Min: image.Pt(px(cur.X), cur.Y*t.rowH), Max: image.Pt(px(cur.X+1), (cur.Y+1)*t.rowH)}
		if gtx.Focused(t) {
			c := colFg
			c.A = 140
			paint.FillShape(gtx.Ops, c, box.Op())
		} else {
			paint.FillShape(gtx.Ops, colMuted, clip.Stroke{Path: box.Path(), Width: 1}.Op())
		}
	}
}

// cellColors are the colours of a cell; a transparent background is the
// default one.
func cellColors(c *uv.Cell) (fg, bg color.NRGBA) {
	fg = colFg
	if c == nil {
		return fg, bg
	}
	if c.Style.Fg != nil {
		fg = color.NRGBAModel.Convert(c.Style.Fg).(color.NRGBA)
	}
	if c.Style.Bg != nil {
		bg = color.NRGBAModel.Convert(c.Style.Bg).(color.NRGBA)
	}
	if c.Style.Attrs&uv.AttrReverse != 0 {
		if bg.A == 0 {
			bg = colBg3
		}
		fg, bg = bg, fg
	}
	return fg, bg
}
