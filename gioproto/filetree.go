package main

import (
	"cmp"
	"image"
	"image/color"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"consen-scribble/internal/git"
)

const treeH = unit.Dp(19)

// treeRow is a line of a fileTree: a folder or a file.
type treeRow struct {
	name  string
	depth int
	file  int    // index of the file, -1 = folder
	dir   string // path of the folder
	open  bool
	head  bool // title of a group
}

// treeHead is the title of the files from index at on.
type treeHead struct {
	at   int
	text string
}

// groupBy specifies how files are grouped in the tree.
type groupBy int

const (
	groupByPath   groupBy = iota // default: directory structure
	groupByStatus                // group by git status (Added, Modified, etc.)
	groupByExt                   // group by file extension
)

// fileTree shows paths as a tree of folders, or as a flat list. Folders with a
// single subfolder are joined, as in Git Extensions.
type fileTree struct {
	rowList
	flat    bool
	shut    bool            // folders are closed until they are opened
	toggle  map[string]bool // folders that differ from that
	filter  widget.Editor
	shown   string // filter in effect
	bad     bool   // the filter is no valid expression
	rows    []treeRow
	paths   []string      // what rows was built from
	changes []git.FileChange // associated file changes (for status grouping)
	flatAt  bool
	group   groupBy
	heads   []treeHead
	src     *git.FileChange // first element, to notice a new list
	n       int
}

// setFiles shows changed files; heads divide them into groups.
func (t *fileTree) setFiles(files []git.FileChange, heads ...treeHead) {
	var first *git.FileChange
	if len(files) > 0 {
		first = &files[0]
	}
	same := slices.Equal(heads, t.heads)
	t.heads = heads
	if same && first == t.src && len(files) == t.n && t.paths != nil {
		t.sync()
		return
	}
	t.src, t.n, t.changes = first, len(files), files
	paths := make([]string, len(files))
	for i := range files {
		paths[i] = files[i].Path
	}
	t.setPaths(paths)
}

func (t *fileTree) setPaths(paths []string) {
	t.paths = paths
	t.build()
}

// sync rebuilds the rows after the filter or the mode changed.
func (t *fileTree) sync() {
	if t.filter.Text() != t.shown || t.flat != t.flatAt || t.group != 0 {
		t.build()
	}
}

// groupKey returns the group label for a file based on the grouping mode.
func (t *fileTree) groupKey(i int) string {
	switch t.group {
	case groupByStatus:
		if i < len(t.changes) {
			return stateLabel(t.changes[i].State)
		}
		return ""
	case groupByExt:
		if i < len(t.changes) {
			ext := strings.ToLower(filepath.Ext(t.changes[i].Path))
			if ext == "" {
				return tr("(no extension)")
			}
			return ext
		}
		return ""
	default:
		return ""
	}
}

// stateLabel returns a human-readable label for a file state.
func stateLabel(s git.FileState) string {
	switch s {
	case git.StateAdded:
		return tr("Added")
	case git.StateModified:
		return tr("Modified")
	case git.StateDeleted:
		return tr("Deleted")
	case git.StateRenamed:
		return tr("Renamed")
	case git.StateCopied:
		return tr("Copied")
	case git.StateUntracked:
		return tr("Untracked")
	case git.StateIgnored:
		return tr("Ignored")
	case git.StateConflicted:
		return tr("Conflicted")
	case git.StateTypeChange:
		return tr("Type change")
	default:
		return string(s)
	}
}

func (t *fileTree) isOpen(dir string) bool { return t.shut == t.toggle[dir] || t.shown != "" }

func (t *fileTree) build() {
	t.shown, t.flatAt, t.rows, t.bad = t.filter.Text(), t.flat, nil, false
	var re *regexp.Regexp
	if t.shown != "" {
		var err error
		if re, err = regexp.Compile("(?i)" + t.shown); err != nil {
			t.bad = true
			re = regexp.MustCompile("(?i)" + regexp.QuoteMeta(t.shown))
		}
	}
	part := func(from, to int) {
		var idx []int
		for i := from; i < to; i++ {
			if re == nil || re.MatchString(t.paths[i]) {
				idx = append(idx, i)
			}
		}
		if t.flat || t.group != 0 {
			for _, i := range idx {
				t.rows = append(t.rows, treeRow{name: t.paths[i], file: i})
			}
			return
		}
		slices.SortStableFunc(idx, func(a, b int) int { return comparePaths(t.paths[a], t.paths[b]) })
		t.level(idx, "", 0)
	}
	// When groupBy is set, build group headers from the filtered files.
	if t.group != 0 {
		// Collect matching indices grouped by key.
		type keyed struct {
			key string
			idx int
		}
		groups := make(map[string][]int)
		for i := 0; i < len(t.paths); i++ {
			if re != nil && !re.MatchString(t.paths[i]) {
				continue
			}
			k := t.groupKey(i)
			groups[k] = append(groups[k], i)
		}
		// Sort group keys.
		keys := make([]string, 0, len(groups))
		for k := range groups {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		for _, k := range keys {
			t.rows = append(t.rows, treeRow{name: k, file: -1, head: true})
			slices.SortStableFunc(groups[k], func(a, b int) int { return comparePaths(t.paths[a], t.paths[b]) })
			for _, i := range groups[k] {
				t.rows = append(t.rows, treeRow{name: t.paths[i], file: i})
			}
		}
		return
	}
	if len(t.heads) == 0 {
		part(0, len(t.paths))
		return
	}
	for i, h := range t.heads {
		end := len(t.paths)
		if i+1 < len(t.heads) {
			end = t.heads[i+1].at
		}
		t.rows = append(t.rows, treeRow{name: h.text, file: -1, head: true})
		part(h.at, end)
	}
}

// comparePaths puts folders before files.
func comparePaths(a, b string) int {
	for {
		x, restA, dirA := strings.Cut(a, "/")
		y, restB, dirB := strings.Cut(b, "/")
		if dirA != dirB {
			if dirA {
				return -1
			}
			return 1
		}
		if c := cmp.Compare(strings.ToLower(x), strings.ToLower(y)); c != 0 {
			return c
		}
		if c := cmp.Compare(x, y); c != 0 || !dirA {
			return c
		}
		a, b = restA, restB
	}
}

// level adds the sorted paths below prefix.
func (t *fileTree) level(idx []int, prefix string, depth int) {
	for len(idx) > 0 {
		name, _, dir := strings.Cut(t.paths[idx[0]][len(prefix):], "/")
		if !dir {
			t.rows = append(t.rows, treeRow{name: name, depth: depth, file: idx[0]})
			idx = idx[1:]
			continue
		}
		full := prefix + name + "/"
		n := 1
		for n < len(idx) && strings.HasPrefix(t.paths[idx[n]], full) {
			n++
		}
		sub := idx[:n]
		idx = idx[n:]
		for { // join a folder whose only entry is a folder
			next, _, more := strings.Cut(t.paths[sub[0]][len(full):], "/")
			if !more || !strings.HasPrefix(t.paths[sub[len(sub)-1]], full+next+"/") {
				break
			}
			full += next + "/"
			name += "/" + next
		}
		open := t.isOpen(full)
		t.rows = append(t.rows, treeRow{name: name, depth: depth, file: -1, dir: full, open: open})
		if open {
			t.level(sub, full, depth+1)
		}
	}
}

// flip opens or closes the folder of a row.
func (t *fileTree) flip(row int) {
	if r := t.rows[row]; r.file < 0 && !r.head {
		if t.toggle == nil {
			t.toggle = map[string]bool{}
		}
		t.toggle[r.dir] = !t.toggle[r.dir]
		t.build()
	}
}

// under lists the files of a row: one file, or all in a folder.
func (t *fileTree) under(row int) []int {
	r := t.rows[row]
	if r.file >= 0 {
		return []int{r.file}
	}
	var out []int
	for i, p := range t.paths {
		if strings.HasPrefix(p, r.dir) {
			out = append(out, i)
		}
	}
	return out
}

// row finds the line of a file.
func (t *fileTree) row(file int) int {
	return slices.IndexFunc(t.rows, func(r treeRow) bool { return r.file == file })
}

// onArrow reports whether the pointer is left of the name of a folder.
func (t *fileTree) onArrow(gtx layout.Context, e rowEvent) bool {
	row := e.row
	return t.rows[row].file < 0 && e.x < gtx.Dp(unit.Dp(4+16*t.rows[row].depth+14))
}

// drawTree draws the rows; icon names the icon of a file and sel tells which
// rows are selected.
func (u *ui) drawTree(gtx layout.Context, t *fileTree, icon func(file int) string, sel func(row int) bool) layout.Dimensions {
	size := gtx.Constraints.Max
	fill(gtx, colBg, size)
	focused := gtx.Focused(&t.rowList)
	return t.layout(gtx, u.th, len(t.rows), treeH, func(gtx layout.Context, i int) {
		r, size := &t.rows[i], gtx.Constraints.Max
		step := gtx.Dp(16)
		x := gtx.Dp(4) + step*r.depth
		fg := colFg
		name := "file"
		if r.head {
			u.icon(gtx, "diff", x, (size.Y-gtx.Dp(16))/2)
			u.cell(gtx, r.name, x+gtx.Dp(20), size.X-x-gtx.Dp(24), fg)
			return
		}
		if r.file < 0 {
			name = "folder"
			u.chevron(gtx, x+gtx.Dp(5), size.Y/2, r.open, colMuted)
		} else if icon != nil {
			name = icon(r.file)
		}
		for d := range r.depth {
			u.dotted(gtx, gtx.Dp(4)+step*d+gtx.Dp(5), 0, size.Y, false)
		}
		if !t.flat {
			x += gtx.Dp(12)
		}
		if sel(i) {
			bg := rgb(colours.selOff)
			if focused {
				bg, fg = colPrimary, rgb(0xffffff)
			}
			fill(gtx, bg, size)
		}
		u.icon(gtx, name, x, (size.Y-gtx.Dp(16))/2)
		x += gtx.Dp(20)
		u.cell(gtx, r.name, x, size.X-x-gtx.Dp(scrollbarW), fg)
	})
}

// chevron is the arrow of a tree node.
func (u *ui) chevron(gtx layout.Context, x, y int, open bool, fg color.NRGBA) {
	a := gtx.Dp(4)
	p := []image.Point{{X: x - a/2, Y: y - a}, {X: x + a/2, Y: y}, {X: x - a/2, Y: y + a}}
	if open {
		p = []image.Point{{X: x - a, Y: y - a/2}, {X: x, Y: y + a/2}, {X: x + a, Y: y - a/2}}
	}
	path := shapePath(gtx, false, layout.FPt(p[0]), layout.FPt(p[1]), layout.FPt(p[2]))
	paint.FillShape(gtx.Ops, fg, clip.Stroke{Path: path, Width: gtx.Metric.PxPerDp}.Op())
}

// dotted draws the connecting line of a tree, down from or right of (x, y).
func (u *ui) dotted(gtx layout.Context, x, y, length int, across bool) {
	step := max(2, gtx.Dp(2))
	for d := 0; d < length; d += step {
		at := image.Pt(x, y+d)
		if across {
			at = image.Pt(x+d, y)
		}
		paint.FillShape(gtx.Ops, colBorder, clip.Rect{Min: at, Max: at.Add(image.Pt(1, 1))}.Op())
	}
}

// filterBox is the box above a tree.
func (u *ui) filterBox(gtx layout.Context, t *fileTree) layout.Dimensions {
	for {
		if _, ok := t.filter.Update(gtx); !ok {
			break
		}
	}
	t.sync()
	gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, gtx.Dp(22)))
	u.plainInput(gtx, &t.filter, tr("Filter files using a regular expression…"))
	if t.bad {
		paint.FillShape(gtx.Ops, colError, clip.Stroke{Path: clip.Rect{Max: gtx.Constraints.Max}.Path(), Width: 1}.Op())
	}
	return layout.Dimensions{Size: gtx.Constraints.Max}
}

// treeTools adds the buttons that all file trees have.
func (u *ui) treeTools(r *toolRow, id string, t *fileTree) {
	r.add(tool{id: id + ".tree", icon: "files", name: tr("Show as a tree"), on: !t.flat && t.group == 0, do: func() {
		if t.flat || t.group != 0 {
			t.flat, t.group = false, 0
		} else {
			t.flat = true
		}
		t.sync()
	}})
	r.add(tool{id: id + ".collapse", icon: "collapse", name: tr("Open or close all folders"), disabled: t.flat || t.group != 0, do: func() { t.shut, t.toggle = !t.shut, nil; t.build() }})
	r.add(tool{id: id + ".group.status", icon: "diff", name: tr("Group by status"), on: t.group == groupByStatus, do: func() {
		t.group = groupByStatus; t.flat = true; t.sync()
	}})
	r.add(tool{id: id + ".group.ext", icon: "file", name: tr("Group by extension"), on: t.group == groupByExt, do: func() {
		t.group = groupByExt; t.flat = true; t.sync()
	}})
}
