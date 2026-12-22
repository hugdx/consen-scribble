package main

import (
	"context"
	"hash/fnv"
	"image"
	"image/color"
	"strconv"
	"strings"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"consen-scribble/internal/git"
)

const (
	gridH   = unit.Dp(27)
	laneW   = unit.Dp(16)
	maxLane = 20 // lanes drawn; the rest is clipped
)

// The two artificial rows above HEAD.
const (
	artWork  = 1 // working directory
	artIndex = 2 // staged files
)

// gridInfo is derived from the loaded rows.
type gridInfo struct {
	rows, gen int
	head      int // row of HEAD, -1 = not loaded
	rel       []bool
	gray      []uint64 // per row: bit i = edge i belongs to no ancestor of HEAD
}

func (m *model) grid() *gridInfo {
	g := &m.info
	if g.rows == len(m.rows) && g.gen == m.rowsGen {
		return g
	}
	*g = gridInfo{rows: len(m.rows), gen: m.rowsGen, head: headRow(m.rows)}
	if g.head < 0 {
		return g
	}
	need := map[string]bool{m.rows[g.head].Commit.Hash: true}
	g.rel, g.gray = make([]bool, len(m.rows)), make([]uint64, len(m.rows))
	cur := map[int]bool{}
	for i := range m.rows {
		r := &m.rows[i]
		rel := need[r.Commit.Hash]
		delete(need, r.Commit.Hash)
		if g.rel[i] = rel; rel {
			for _, p := range r.Commit.Parents {
				need[p] = true
			}
		}
		next := make(map[int]bool, len(r.Edges))
		for j, e := range r.Edges {
			on := rel
			if e.FromLane >= 0 {
				on = cur[e.FromLane]
			}
			if !on && j < 64 {
				g.gray[i] |= 1 << j
			}
			if e.ToLane >= 0 && on {
				next[e.ToLane] = true
			}
		}
		cur = next
	}
	return g
}

func headRow(rows []git.GraphRow) int {
	for i := range rows {
		for _, r := range rows[i].Commit.Refs {
			if r.Kind == git.RefHead {
				return i
			}
		}
	}
	return -1
}

// artificial is the row of HEAD when the working directory rows are shown
// above it, else -1.
func (m *model) artificial() int {
	if !prefs.Artificial || m.search != "" {
		return -1
	}
	return m.grid().head
}

// visual converts an index of rows to the line in the list.
func (m *model) visual(i int) int {
	if h := m.artificial(); h >= 0 && i >= h {
		return i + 2
	}
	return i
}

// rowOf is the opposite of visual; art is set for the artificial rows.
func (m *model) rowOf(v int) (i, art int) {
	h := m.artificial()
	switch {
	case h < 0 || v < h:
		return v, 0
	case v == h:
		return -1, artWork
	case v == h+1:
		return -1, artIndex
	}
	return v - 2, 0
}

func (m *model) lines() int {
	if m.artificial() >= 0 {
		return len(m.rows) + 2
	}
	return len(m.rows)
}

// line is the selected line of the list.
func (m *model) line() int {
	if m.art != 0 && m.artificial() >= 0 {
		return m.artificial() + m.art - 1
	}
	if m.selected < 0 {
		return -1
	}
	return m.visual(m.selected)
}

func (m *model) selectLine(v int) {
	if i, art := m.rowOf(v); art != 0 {
		m.selectArt(art)
	} else {
		m.selectCommit(i)
	}
}

// showRow scrolls a commit into view.
func (u *ui) showRow(i int) { u.history.show(u.m.visual(i)) }

func (u *ui) goHead() {
	if h := u.m.grid().head; h >= 0 {
		u.m.selectCommit(h)
		u.showRow(h)
	} else if u.m.status.HeadHash != "" {
		u.goTo(u.m.status.HeadHash)
	}
}

func (u *ui) toggleArtificial() {
	m := u.m
	if h := m.artificial(); h >= 0 {
		v := h + m.art // HEAD or another commit: the working directory comes next
		m.selectLine(v)
		u.history.show(v)
	}
}

func (u *ui) goChild() {
	m := u.m
	c := m.commit()
	if c == nil {
		return
	}
	for i := m.selected - 1; i >= 0; i-- {
		for _, p := range m.rows[i].Commit.Parents {
			if p == c.Hash {
				m.selectCommit(i)
				u.showRow(i)
				return
			}
		}
	}
}

func (u *ui) askGoTo() {
	m := u.m
	u.ask(tr("Go to commit…"), tr("Commit, branch or tag"), "", tr("Go"), func(rev string) {
		m.async(func(ctx context.Context) func() {
			d, err := m.git.CommitDetail(ctx, rev)
			return func() {
				if err != nil {
					u.showError(tr("Go to commit…"), err)
					return
				}
				u.goTo(d.Commit.Hash)
			}
		})
	})
}

// navigate goes through the commits visited before.
func (u *ui) navigate(d int) {
	m := u.m
	i := m.visitAt + d
	if i < 0 || i >= len(m.visits) {
		return
	}
	if row := m.find(m.visits[i]); row >= 0 {
		m.visitAt = i
		m.selectCommit(row)
		u.showRow(row)
	}
}

func (u *ui) historyView(gtx layout.Context) layout.Dimensions {
	m := u.m
	for _, e := range u.history.events(gtx, m.lines()) {
		switch {
		case e.kind == rowMove && m.lines() > 0:
			v := min(max(m.line()+e.row, 0), m.lines()-1)
			m.selectLine(v)
			u.history.show(v)
		case e.row >= 0 && e.row < m.lines() && e.kind != rowEnter && e.kind != rowMove:
			m.selectLine(e.row)
			i, art := m.rowOf(e.row)
			switch {
			case art != 0 && e.kind == rowDouble:
				u.showCommitTab()
			case art != 0 && e.kind == rowContext:
				u.openMenu(u.artMenu()...)
			case e.kind == rowContext:
				u.commitMenu(m.rows[i].Commit)
			}
		}
	}
	if p := u.history.list.Position; p.First+p.Count+100 > len(m.rows) {
		m.loadMore()
	}
	size := gtx.Constraints.Max
	fill(gtx, colBg, size)
	if len(m.rows) == 0 {
		msg, fg := tr("No commits"), colMuted
		if m.loading {
			msg = tr("Loading…")
		}
		if m.logErr != nil {
			msg, fg = m.logErr.Error(), colError
		}
		layout.UniformInset(12).Layout(gtx, u.label(msg, fg, font.Normal))
	} else {
		u.history.layout(gtx, u.th, m.lines(), gridH, u.gridRow)
	}
	frame(gtx, size)
	return layout.Dimensions{Size: size}
}

func (u *ui) artMenu() []menuItem {
	off := u.m.op != nil || u.m.changed() == 0
	return []menuItem{
		{label: tr("Commit…"), icon: "commit", keys: "Ctrl+Space", do: u.showCommitTab},
		{label: tr("Create a stash…"), icon: "stash", disabled: off, do: u.askStash},
		{label: tr("Reset changes…"), icon: "undo", disabled: off, do: u.askResetAll},
	}
}

// frame draws a thin border around a pane.
func frame(gtx layout.Context, size image.Point) {
	paint.FillShape(gtx.Ops, colBorder, clip.Stroke{Path: clip.Rect{Max: size}.Path(), Width: 1}.Op())
}

func (u *ui) gridRow(gtx layout.Context, v int) {
	m, size := u.m, gtx.Constraints.Max
	i, art := m.rowOf(v)
	sel := v == m.line()
	fg, me := colFg, ""
	if c := m.commit(); c != nil {
		me = c.AuthorEmail
	}
	mine := prefs.HighlightMine && art == 0 && me != "" && m.rows[i].Commit.AuthorEmail == me
	switch {
	case sel && gtx.Focused(&u.history):
		fill(gtx, colPrimary, size)
		fg = rgb(0xffffff)
	case sel:
		fill(gtx, rgb(colours.selOff), size)
	case mine:
		fill(gtx, rgb(colours.mine), size)
	case v%2 == 0 && prefs.AltRows:
		fill(gtx, rgb(colours.alt), size)
	}
	if g := m.grid(); art == 0 && prefs.GrayText && g.rel != nil && !g.rel[i] && !sel {
		fg = colMuted
	}
	x := gtx.Dp(6)
	if !prefs.HideGraph {
		w := gtx.Dp(laneW) * min(m.lanes+1, maxLane)
		if art != 0 {
			u.artGraph(gtx, art, w)
		} else {
			u.graph(gtx, i, w)
		}
		x = w + gtx.Dp(4)
	}
	right := size.X - gtx.Dp(6)
	column := func(hide bool, w unit.Dp) int {
		if !hide {
			right -= gtx.Dp(w)
		}
		return right
	}
	hashX := column(prefs.HideHash, 66)
	dateX := column(prefs.HideDate, 130)
	authorX := column(prefs.HideAuthor, 130)
	avatarX := column(prefs.HideAvatar, 30)
	if art != 0 {
		u.artRow(gtx, art, x, fg)
		return
	}
	c := &m.rows[i].Commit
	x = u.refLabels(gtx, c, x, avatarX-gtx.Dp(120))
	weight := func(bold bool) font.Weight {
		if bold {
			return font.Bold
		}
		return font.Normal
	}
	u.cellW(gtx, c.Subject, x, avatarX-x-gtx.Dp(6), fg, weight(i == m.grid().head))
	if !prefs.HideAvatar {
		u.avatar(gtx, c.AuthorName, c.AuthorEmail, avatarX+gtx.Dp(2))
	}
	if !prefs.HideAuthor {
		u.cellW(gtx, c.AuthorName, authorX+gtx.Dp(2), gtx.Dp(124), fg, weight(mine))
	}
	if !prefs.HideDate {
		u.cellRight(gtx, when(c.AuthorDate), dateX, gtx.Dp(116), fg)
	}
	if !prefs.HideHash {
		u.monoCell(gtx, shortHash(c.Hash), hashX+gtx.Dp(6), fg)
	}
}

// avatar is a square with the initials of the author.
func (u *ui) avatar(gtx layout.Context, name, email string, x int) {
	u.avatarSized(gtx, name, email, x, 22)
}

func (u *ui) avatarSized(gtx layout.Context, name, email string, x int, dp unit.Dp) {
	h := fnv.New32a()
	h.Write([]byte(strings.ToLower(email)))
	list := []uint32{0x6b8e23, 0x4682b4, 0xcd853f, 0x8fbc8f, 0xb0726f, 0x9370db, 0x20a0a0, 0xd2a04c, 0x7b98c4, 0xc08497}
	s := gtx.Dp(dp)
	top := (gtx.Constraints.Max.Y - s) / 2
	box := image.Rect(x, top, x+s, top+s)
	paint.FillShape(gtx.Ops, rgb(list[h.Sum32()%uint32(len(list))]), clip.UniformRRect(box, gtx.Dp(2)).Op(gtx.Ops))
	rec := op.Record(gtx.Ops)
	w := u.cell(gtx, initials(name), 0, s*2, rgb(0x000000))
	call := rec.Stop()
	defer op.Offset(image.Pt(x+(s-w)/2, 0)).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
}

func initials(name string) string {
	f := strings.Fields(name)
	if len(f) == 0 {
		return "?"
	}
	first := []rune(f[0])
	out := string(first[:1])
	if len(f) > 1 {
		out += string([]rune(f[len(f)-1])[:1])
	} else if len(first) > 1 {
		out += string(first[1:2])
	}
	return strings.ToUpper(out)
}

func (u *ui) artRow(gtx layout.Context, art, x int, fg color.NRGBA) {
	name, files := tr("Working directory"), u.m.changes(false)
	if art == artIndex {
		name, files = tr("Commit index"), u.m.status.Staged
	}
	x += u.box(gtx, name, x, colMuted, refBox{}) + gtx.Dp(6)
	counts := map[string]int{}
	for _, f := range files {
		counts[stateIcon(f.State)]++
	}
	if !prefs.ShowArtCount {
		return
	}
	for _, k := range []string{"edit", "add", "del", "ren", "warn"} {
		if n := counts[k]; n > 0 {
			u.icon(gtx, k, x, (gtx.Constraints.Max.Y-gtx.Dp(16))/2)
			x += gtx.Dp(19)
			x += u.cell(gtx, strconv.Itoa(n), x, gtx.Dp(60), fg) + gtx.Dp(12)
		}
	}
}

// stateIcon is the icon of a changed file.
func stateIcon(s git.FileState) string {
	switch s {
	case git.StateAdded, git.StateUntracked:
		return "add"
	case git.StateDeleted:
		return "del"
	case git.StateRenamed, git.StateCopied:
		return "ren"
	case git.StateConflicted:
		return "warn"
	}
	return "edit"
}

func stateLetter(s git.FileState) string {
	switch s {
	case git.StateAdded:
		return "A"
	case git.StateDeleted:
		return "D"
	case git.StateRenamed:
		return "R"
	case git.StateCopied:
		return "C"
	case git.StateUntracked:
		return "?"
	case git.StateConflicted:
		return "!"
	case git.StateTypeChange:
		return "T"
	}
	return "M"
}

// ---------- ref labels ----------

type refBox struct {
	bold     bool
	play     int // 1 = filled triangle (HEAD), 2 = hollow
	tag      bool
	trail    string // second part after a chevron
	trailCol color.NRGBA
}

// shapePath is a path through points.
func shapePath(gtx layout.Context, closed bool, pts ...f32.Point) clip.PathSpec {
	var p clip.Path
	p.Begin(gtx.Ops)
	p.MoveTo(pts[0])
	for _, q := range pts[1:] {
		p.LineTo(q)
	}
	if closed {
		p.Close()
	}
	return p.End()
}

// box draws a label and returns its width.
func (u *ui) box(gtx layout.Context, s string, x int, fg color.NRGBA, o refBox) int {
	h, pad := gtx.Constraints.Max.Y, gtx.Dp(4)
	top, bottom := gtx.Dp(3), h-gtx.Dp(3)
	tx := x + pad
	if o.play > 0 {
		tx += gtx.Dp(12)
	}
	if o.tag {
		tx += gtx.Dp(5)
	}
	weight := font.Normal
	if o.bold {
		weight = font.Bold
	}
	rec := op.Record(gtx.Ops)
	end := tx + u.cellW(gtx, s, tx, gtx.Dp(260), fg, weight) + pad
	mid := end
	if o.trail != "" {
		end += gtx.Dp(6)
		end += u.cell(gtx, o.trail, end, gtx.Dp(160), o.trailCol) + pad
	}
	text := rec.Stop()
	line := fg
	line.A = 150
	f := func(x, y int) f32.Point { return f32.Pt(float32(x), float32(y)) }
	border := clip.UniformRRect(image.Rect(x, top, end, bottom), gtx.Dp(2)).Path(gtx.Ops)
	if o.tag {
		a := x + gtx.Dp(6)
		border = shapePath(gtx, true, f(x, (top+bottom)/2), f(a, top), f(end, top), f(end, bottom), f(a, bottom))
	}
	paint.FillShape(gtx.Ops, colBg, clip.Outline{Path: border}.Op())
	if prefs.FillRefs {
		tint := fg
		tint.A = 45
		paint.FillShape(gtx.Ops, tint, clip.Outline{Path: border}.Op())
	}
	paint.FillShape(gtx.Ops, line, clip.Stroke{Path: border, Width: 1}.Op())
	if o.play > 0 {
		l, t := x+gtx.Dp(4), gtx.Dp(7)
		p := shapePath(gtx, true, f(l, h/2-t), f(l+gtx.Dp(8), h/2), f(l, h/2+t))
		if o.play == 1 {
			paint.FillShape(gtx.Ops, fg, clip.Outline{Path: p}.Op())
		} else {
			paint.FillShape(gtx.Ops, fg, clip.Stroke{Path: p, Width: 1}.Op())
		}
	}
	if o.trail != "" {
		a := gtx.Dp(3)
		p := shapePath(gtx, false, f(mid-a, top), f(mid+a, (top+bottom)/2), f(mid-a, bottom))
		paint.FillShape(gtx.Ops, o.trailCol, clip.Stroke{Path: p, Width: 1}.Op())
	}
	text.Add(gtx.Ops)
	return end - x
}

// refLabels draws the labels of a commit and returns where its text starts.
func (u *ui) refLabels(gtx layout.Context, c *git.Commit, x, limit int) int {
	if len(c.Refs) == 0 {
		return x
	}
	local, remote, tag := rgb(colours.local), rgb(colours.remote), rgb(colours.tag)
	upstream := map[string]string{} // local branch -> upstream
	for _, b := range u.m.refs.branches {
		if !b.IsRemote && b.Upstream != "" && !b.UpstreamGone {
			upstream[b.Name] = b.Upstream
		}
	}
	here, joined := map[string]bool{}, map[string]bool{}
	for _, r := range c.Refs {
		if r.Kind == git.RefRemoteBranch {
			here[r.Name] = true
		}
	}
	current, gap := u.m.status.Branch, gtx.Dp(4)
	for _, r := range c.Refs {
		if x > limit {
			break
		}
		o, col := refBox{}, colMuted
		switch r.Kind {
		case git.RefHead:
			if !u.m.status.Detached {
				continue // the branch shows it
			}
			o, col = refBox{bold: true, play: 1}, local
		case git.RefLocalBranch:
			col = local
			if r.Name == current {
				o.bold, o.play = true, 1
			}
			if up := upstream[r.Name]; here[up] {
				joined[up] = true
				o.trail, _, _ = strings.Cut(up, "/")
				o.trailCol = remote
			} else if up != "" {
				o.trail, o.trailCol = "↓", remote
			}
		case git.RefRemoteBranch:
			if joined[r.Name] {
				continue
			}
			col = remote
			if current != "" && upstream[current] == r.Name {
				o.play, o.trail, o.trailCol = 2, "↑", local
			}
		case git.RefTag:
			o.tag, col = true, tag
		}
		x += u.box(gtx, r.Name, x, col, o) + gap
	}
	return x + gtx.Dp(1)
}

// ---------- graph ----------

func laneX(gtx layout.Context, l int) float32 {
	lane := float32(gtx.Dp(laneW))
	return float32(l)*lane + lane/2 + float32(gtx.Dp(2))
}

func graphLine(gtx layout.Context, a, b f32.Point, c color.NRGBA) {
	var p clip.Path
	p.Begin(gtx.Ops)
	p.MoveTo(a)
	if a.X == b.X {
		p.LineTo(b)
	} else {
		my := (a.Y + b.Y) / 2
		p.CubeTo(f32.Pt(a.X, my), f32.Pt(b.X, my), b)
	}
	paint.FillShape(gtx.Ops, c, clip.Stroke{Path: p.End(), Width: float32(gtx.Dp(2))}.Op())
}

// graphDot draws a commit: a square for HEAD, else a circle.
func graphDot(gtx layout.Context, at f32.Point, c color.NRGBA, square bool) {
	r := float32(gtx.Dp(5))
	box := image.Rect(int(at.X-r), int(at.Y-r), int(at.X+r), int(at.Y+r))
	if square {
		paint.FillShape(gtx.Ops, c, clip.Rect(box).Op())
		return
	}
	paint.FillShape(gtx.Ops, c, clip.Ellipse(box).Op(gtx.Ops))
}

// artLane is where the artificial rows are drawn: in the lane of HEAD, or in a
// new one when HEAD has children.
func (m *model) artLane() (lane int, free bool) {
	r := &m.rows[m.grid().head]
	for _, e := range r.Edges {
		if e.FromLane == r.Lane {
			return max(r.Lanes, r.Lane+1), false
		}
	}
	return r.Lane, true
}

// edgeColor is gray for edges that do not belong to an ancestor of HEAD.
func (m *model) edgeColor(i, j int) color.NRGBA {
	if g := m.grid(); prefs.GrayOthers && g.gray != nil && j < 64 && g.gray[i]&(1<<j) != 0 {
		return rgb(colours.others)
	}
	return laneColor(m.rows[i].Edges[j].Color)
}

// graph draws the lanes of a row; edge convention in backend/internal/git/graph.go.
func (u *ui) graph(gtx layout.Context, i, width int) {
	m, r := u.m, &u.m.rows[i]
	g := m.grid()
	h := float32(gtx.Constraints.Max.Y)
	defer clip.Rect{Max: image.Pt(width, gtx.Constraints.Max.Y)}.Push(gtx.Ops).Pop()
	dot := f32.Pt(laneX(gtx, r.Lane), h/2)
	for j, e := range r.Edges {
		a, b := f32.Pt(laneX(gtx, e.FromLane), 0), f32.Pt(laneX(gtx, e.ToLane), h)
		if e.ToLane == -1 {
			b = dot
		} else if e.FromLane == -1 {
			a = dot
		}
		graphLine(gtx, a, b, m.edgeColor(i, j))
	}
	c := laneColor(r.Color)
	if i == m.artificial() {
		if _, free := m.artLane(); free {
			graphLine(gtx, f32.Pt(dot.X, 0), dot, c)
		}
	}
	if prefs.GrayOthers && g.rel != nil && !g.rel[i] {
		c = rgb(colours.others)
	}
	graphDot(gtx, dot, c, i == g.head)
}

// artGraph draws the artificial rows and the lanes that pass them.
func (u *ui) artGraph(gtx layout.Context, art, width int) {
	m := u.m
	head := m.grid().head
	r := &m.rows[head]
	h := float32(gtx.Constraints.Max.Y)
	defer clip.Rect{Max: image.Pt(width, gtx.Constraints.Max.Y)}.Push(gtx.Ops).Pop()
	for j, e := range r.Edges {
		if e.FromLane >= 0 {
			x := laneX(gtx, e.FromLane)
			graphLine(gtx, f32.Pt(x, 0), f32.Pt(x, h), m.edgeColor(head, j))
		}
	}
	lane, _ := m.artLane()
	c, x := laneColor(r.Color), laneX(gtx, lane)
	end := f32.Pt(x, h)
	if art == artIndex {
		graphLine(gtx, f32.Pt(x, 0), f32.Pt(x, h/2), c)
		end.X = laneX(gtx, r.Lane)
	}
	graphLine(gtx, f32.Pt(x, h/2), end, c)
	graphDot(gtx, f32.Pt(x, h/2), c, false)
}

func laneColor(c int) color.NRGBA {
	if !prefs.MultiColor {
		return laneColors[0]
	}
	n := len(laneColors)
	return laneColors[((c%n)+n)%n]
}

// ---------- text ----------

// cellW is cell with a font weight.
func (u *ui) cellW(gtx layout.Context, s string, x, w int, fg color.NRGBA, weight font.Weight) int {
	if w <= 0 || s == "" {
		return 0
	}
	h := gtx.Constraints.Max.Y
	gtx.Constraints = layout.Constraints{Max: image.Pt(w, h)}
	m := op.Record(gtx.Ops)
	l := material.Label(u.th, uiSize, s)
	l.Color, l.MaxLines, l.Font.Weight = fg, 1, weight
	d := layoutLabel(gtx, l)
	call := m.Stop()
	defer op.Offset(image.Pt(x, (h-d.Size.Y)/2)).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
	return d.Size.X
}

// cellRight is cell aligned to the right edge of x+w.
func (u *ui) cellRight(gtx layout.Context, s string, x, w int, fg color.NRGBA) {
	rec := op.Record(gtx.Ops)
	tw := u.cell(gtx, s, 0, w, fg)
	call := rec.Stop()
	defer op.Offset(image.Pt(x+w-tw, 0)).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
}

// monoCell is cell in the monospace font.
func (u *ui) monoCell(gtx layout.Context, s string, x int, fg color.NRGBA) {
	h := gtx.Constraints.Max.Y
	gtx.Constraints = layout.Constraints{Max: image.Pt(1e6, h)}
	l := material.Label(u.th, uiSize, s)
	l.Font.Typeface, l.Color, l.MaxLines = u.mono, fg, 1
	rec := op.Record(gtx.Ops)
	d := layoutLabel(gtx, l)
	call := rec.Stop()
	defer op.Offset(image.Pt(x, middle(gtx, h, d))).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
}

// triangle is the small arrow of drop-down buttons.
func (u *ui) triangle(gtx layout.Context, cx, top, r float32, c color.NRGBA) {
	p := shapePath(gtx, true, f32.Pt(cx-r, top), f32.Pt(cx+r, top), f32.Pt(cx, top+r))
	paint.FillShape(gtx.Ops, c, clip.Outline{Path: p}.Op())
}
