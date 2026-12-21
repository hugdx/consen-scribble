package main

import (
	"context"
	"image"
	"path/filepath"
	"slices"
	"strings"

	"gioui.org/font"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"consen-scribble/internal/git"
	"consen-scribble/internal/hosting"
)

const (
	menuBarH = unit.Dp(26)
	toolBarH = unit.Dp(28)
	stripH   = unit.Dp(29)
)

// ---------- menu bar ----------

type barMenu struct {
	title string
	items func() []menuItem
}

func (u *ui) barMenus() []barMenu {
	return []barMenu{{"Start", u.startMenu}, {"Repository", u.repositoryMenu}, {"Navigate", u.navigateMenu}, {"View", u.viewMenu},
		{"Commands", u.commandsMenu}, {"GitHub", u.githubMenu}, {"Plugins", u.pluginsMenu}, {"Tools", u.toolItems}, {"Help", u.helpMenu}}
}

func (u *ui) menuBar(gtx layout.Context) layout.Dimensions {
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(menuBarH))
	fill(gtx, colBg, size)
	x, pad := gtx.Dp(4), gtx.Dp(9)
	for i, b := range u.barMenus() {
		if u.m == nil && b.title != "Start" && b.title != "Help" {
			continue
		}
		label, c := tr(b.title), u.click("bar."+b.title)
		rec := op.Record(gtx.Ops)
		in := gtx
		in.Constraints = layout.Constraints{Max: image.Pt(1e5, size.Y)}
		w := u.cell(in, label, pad, 1e5, colFg) + 2*pad
		call := rec.Stop()
		open := func() {
			u.openMenu(b.items()...)
			if u.menu != nil {
				u.menu.at, u.menu.bar = image.Pt(x, size.Y), i+1
			}
		}
		for c.Clicked(gtx) {
			open()
		}
		if m := u.menu; m != nil && m.bar > 0 && m.bar != i+1 && u.mouse.Y < size.Y && u.mouse.X >= x && u.mouse.X < x+w {
			open() // moving along the bar opens the neighbours
		}
		st := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
		in.Constraints = layout.Exact(image.Pt(w, size.Y))
		c.Layout(in, func(gtx layout.Context) layout.Dimensions {
			if c.Hovered() || u.menu != nil && u.menu.bar == i+1 {
				fill(gtx, colSel, gtx.Constraints.Max)
			}
			call.Add(gtx.Ops)
			return layout.Dimensions{Size: gtx.Constraints.Max}
		})
		st.Pop()
		x += w
	}
	return layout.Dimensions{Size: size}
}

func checkOf(on bool) int {
	if on {
		return checkOn
	}
	return checkOff
}

// flip is a menu item that toggles a preference.
func (u *ui) flip(label, keys string, v *bool, reload bool) menuItem {
	return menuItem{label: label, keys: keys, check: checkOf(*v), do: func() { *v = !*v; u.prefsChanged(reload) }}
}

func (u *ui) prefsChanged(reload bool) {
	if err := savePrefs(); err != nil {
		u.showError(tr("Settings"), err)
	}
	if reload && u.m != nil {
		u.m.reloadLog(true)
	}
}

func (u *ui) startMenu() []menuItem {
	recents := func() []menuItem {
		var out []menuItem
		for i, p := range u.recent {
			if i == 20 {
				break
			}
			out = append(out, menuItem{label: p, icon: "repo", do: func() { u.openOrExplain(p) }})
		}
		return out
	}
	return []menuItem{
		{label: tr("Create new repository…"), icon: "repo", do: u.askInit},
		{label: tr("Open…"), icon: "folder", keys: "Ctrl+O", do: u.askOpen},
		{label: tr("Recent repositories"), icon: "repo", disabled: len(u.recent) == 0, sub: recents},
		menuSep,
		{label: tr("Clone repository…"), icon: "down", do: u.askClone},
		menuSep,
		{label: tr("Exit"), keys: "Ctrl+Q", do: u.quit},
	}
}

func (u *ui) repositoryMenu() []menuItem {
	m, busy := u.m, u.m.op != nil
	file := func(label, kind, name string) menuItem {
		return menuItem{label: label, icon: "edit", do: func() { u.editRepoFile(kind, name) }}
	}
	return []menuItem{
		{label: tr("Refresh"), icon: "refresh", keys: "F5", do: m.refresh},
		{label: tr("File Explorer"), icon: "folder", keys: "Ctrl+Shift+O", do: u.openExplorer},
		menuSep,
		{label: tr("Remote repositories…"), icon: "cloud", do: u.openRemotes},
		menuSep,
		{label: tr("Manage submodules…"), icon: "subdir", do: u.openSubmodules},
		menuSep,
		{label: tr("Manage worktrees…"), icon: "tree", do: u.openWorktrees},
		{label: "Git LFS…", icon: "files", do: u.openLfs},
		menuSep,
		file(tr("Edit .gitignore"), "gitignore", ".gitignore"),
		file(tr("Edit .git/info/exclude"), "exclude", ".git/info/exclude"),
		file(tr("Edit .gitattributes"), "gitattributes", ".gitattributes"),
		file(tr("Edit .mailmap"), "mailmap", ".mailmap"),
		{label: tr("Sparse Working Copy"), icon: "tree", disabled: busy, do: u.askSparse},
		{label: tr("Files hidden from git status"), icon: "file", do: u.openFlagged},
		menuSep,
		{label: tr("Git maintenance"), icon: "gear", sub: func() []menuItem {
			return []menuItem{
				{label: tr("Compress the repository (gc)"), disabled: busy, do: u.gc},
				{label: tr("Lost commits and files"), do: u.openLost},
				{label: tr("Remove a stale index.lock…"), disabled: busy, do: u.askIndexLock},
				{label: tr("Edit .git/config"), do: func() { u.editRepoFile("config", ".git/config") }},
			}
		}},
		{label: tr("Repository settings…"), icon: "gear", do: func() { u.openSettingsAt("gitconfig") }},
		menuSep,
		{label: tr("Close (go to Dashboard)"), keys: "Ctrl+W", do: u.closeCurrent},
	}
}

// closeCurrent closes the repository on screen before the next frame.
func (u *ui) closeCurrent() { u.next = func() { u.closeRepo(u.current()) } }

func (u *ui) navigateMenu() []menuItem {
	m := u.m
	c := m.commit()
	none := c == nil || len(c.Parents) == 0
	parent := func(last bool) func() {
		return func() {
			if last {
				u.goTo(c.Parents[len(c.Parents)-1])
			} else {
				u.goTo(c.Parents[0])
			}
		}
	}
	return []menuItem{
		{label: tr("Toggle between artificial and HEAD commits"), keys: "Ctrl+\\", do: u.toggleArtificial},
		{label: tr("Go to current revision"), icon: "glyph", keys: "Ctrl+Shift+C", do: u.goHead},
		{label: tr("Go to commit…"), icon: "search", keys: "Ctrl+Shift+G", do: u.askGoTo},
		menuSep,
		{label: tr("Go to child commit"), keys: "Ctrl+N", disabled: c == nil, do: u.goChild},
		{label: tr("Go to parent commit"), keys: "Ctrl+P", disabled: none, do: parent(false)},
		{label: tr("Go to last parent commit"), disabled: none, do: parent(true)},
		menuSep,
		{label: tr("Navigate backward"), keys: "Alt+Left", disabled: m.visitAt <= 0, do: func() { u.navigate(-1) }},
		{label: tr("Navigate forward"), keys: "Alt+Right", disabled: m.visitAt >= len(m.visits)-1, do: func() { u.navigate(1) }},
	}
}

func (u *ui) viewMenu() []menuItem {
	m := u.m
	mode := func(label, keys, v string) menuItem {
		return menuItem{label: label, keys: keys, check: checkOf(m.branches == v), do: func() { u.setBranches(v) }}
	}
	order := func(label, v string) menuItem {
		return menuItem{label: label, check: checkOf(prefs.Order == v), do: func() {
			if prefs.Order == v {
				v = ""
			}
			prefs.Order = v
			u.prefsChanged(true)
		}}
	}
	column := func(label string, hide *bool) menuItem {
		return menuItem{label: label, check: checkOf(!*hide), do: func() { *hide = !*hide; u.prefsChanged(false) }}
	}
	return []menuItem{
		{label: tr("Branches"), head: true},
		mode(tr("Show all branches"), "Ctrl+Shift+A", ""),
		mode(tr("Show current branch only"), "Ctrl+Shift+U", "current"),
		mode(tr("Show filtered branches"), "Ctrl+Shift+T", "filtered"),
		u.flip(tr("Show reflog references"), "", &prefs.ShowReflog, true),
		u.flip(tr("First parent only"), "", &prefs.FirstParent, true),
		menuSep,
		u.flip(tr("Draw non relatives gray"), "", &prefs.GrayOthers, false),
		{label: tr("Commits"), head: true},
		u.flip(tr("Show artificial commits"), "", &prefs.Artificial, false),
		u.flip(tr("Show stashes"), "", &prefs.ShowStashes, true),
		{label: tr("Grid labels"), head: true},
		u.flip(tr("Show remote branches"), "", &prefs.ShowRemotes, true),
		u.flip(tr("Show tags"), "", &prefs.ShowTags, true),
		{label: tr("Grid info"), head: true},
		u.flip(tr("Show relative date"), "", &prefs.RelativeDates, false),
		{label: tr("Columns"), head: true},
		column(tr("Show revision graph column"), &prefs.HideGraph),
		column(tr("Show author avatar column"), &prefs.HideAvatar),
		column(tr("Show author name column"), &prefs.HideAuthor),
		column(tr("Show date column"), &prefs.HideDate),
		column(tr("Show SHA-1 column"), &prefs.HideHash),
		{label: tr("Sorting"), head: true},
		order(tr("Sort commits by author date"), "author-date"),
		order(tr("Arrange commits by topo order (ancestor order)"), "topo"),
	}
}

func (u *ui) commandsMenu() []menuItem {
	m, busy := u.m, u.m.op != nil
	cur, sel := u.selectedRev(), m.commit()
	mark := func(v string) func() {
		return func() {
			u.bisect(func(ctx context.Context) (string, error) { return m.git.BisectMark(ctx, "", v) })
		}
	}
	on := m.status.Bisecting
	return []menuItem{
		{label: tr("Commit…"), icon: "commit", keys: "Ctrl+Space", do: u.showCommitTab},
		{label: tr("Undo last commit…"), icon: "undo", disabled: busy, do: u.askUndo},
		{label: tr("Pull/Fetch…"), icon: "pull", keys: "Ctrl+Down", disabled: busy, do: u.askPullDialog},
		{label: tr("Push…"), icon: "push", keys: "Ctrl+Up", disabled: busy, do: u.askPush},
		menuSep,
		{label: tr("Manage stashes…"), icon: "stash", do: u.openStashes},
		{label: tr("Reset changes…"), icon: "undo", disabled: busy || m.changed() == 0, do: u.askResetAll},
		{label: tr("Clean working directory…"), icon: "del", disabled: busy, do: u.askClean},
		menuSep,
		{label: tr("Create branch…"), icon: "addbranch", keys: "Ctrl+B", disabled: busy, do: func() { u.askBranch(cur) }},
		{label: tr("Delete branch…"), icon: "branch", disabled: busy, do: u.askDeleteBranch},
		{label: tr("Checkout branch…"), icon: "branch", keys: "Ctrl+.", disabled: busy, do: func() { u.askCheckout("") }},
		{label: tr("Merge branches…"), icon: "merge", keys: "Ctrl+M", disabled: busy, do: func() { u.askMerge("") }},
		{label: tr("Rebase…"), icon: "rebase", keys: "Ctrl+Shift+E", disabled: busy, do: func() { u.askRebase("") }},
		{label: tr("Solve merge conflicts…"), icon: "warn", disabled: len(m.status.Conflicts) == 0, do: func() { u.openMerge(m.status.Conflicts[0].Path) }},
		{label: "Git flow…", icon: "merge", do: u.flowMenu},
		menuSep,
		{label: tr("Create tag…"), icon: "tag", keys: "Ctrl+T", disabled: busy, do: func() { u.askTag(cur) }},
		{label: tr("Delete tag…"), icon: "tag", disabled: busy || len(m.refs.tags) == 0, do: u.askDeleteTag},
		menuSep,
		{label: tr("Cherry pick…"), disabled: busy || sel == nil || len(sel.Parents) > 1, do: func() { u.cherryPick(*sel) }},
		{label: tr("Archive revision…"), disabled: busy, do: func() { u.askArchive(cur) }},
		{label: tr("Checkout revision…"), disabled: busy || sel == nil, do: func() { u.askCheckoutCommit(*sel) }},
		{label: tr("Bisect…"), sub: func() []menuItem {
			return []menuItem{
				{label: tr("Start…"), disabled: busy || on, do: u.askBisect},
				{label: tr("This version is good"), disabled: busy || !on, do: mark("good")},
				{label: tr("This version is bad"), disabled: busy || !on, do: mark("bad")},
				{label: tr("Skip this version"), disabled: busy || !on, do: mark("skip")},
				{label: tr("End the bisect"), disabled: busy || !on, do: func() { u.runSimple("Bisect reset", m.git.BisectReset) }},
			}
		}},
		{label: tr("Show reflog…"), icon: "book", do: u.openReflog},
		menuSep,
		{label: tr("Format patch…"), icon: "diff", disabled: busy || sel == nil, do: func() { u.askFormatPatch(*sel) }},
		{label: tr("Apply patch…"), icon: "diff", disabled: busy, do: u.askApplyPatch},
	}
}

func (u *ui) githubMenu() []menuItem {
	st := u.m.status
	return []menuItem{
		{label: tr("Fork repository…"), icon: "github", do: u.askFork},
		{label: tr("View pull requests…"), icon: "github", do: func() { u.openPulls("open") }},
		{label: tr("Create pull request…"), icon: "github", disabled: st.Branch == "", do: u.askPull},
		{label: tr("Add upstream remote"), icon: "cloud", do: u.addUpstream},
		menuSep,
		{label: tr("Open the repository in the browser"), icon: "link", do: func() { u.openWeb(hosting.WebTarget{Kind: "repo"}) }},
		{label: tr("Open the branch in the browser"), icon: "link", disabled: st.Branch == "", do: func() { u.openWeb(hosting.WebTarget{Kind: "branch", Ref: st.Branch}) }},
		menuSep,
		{label: tr("GitHub accounts and servers"), icon: "key", do: func() { u.openSettingsAt("github") }},
	}
}

func (u *ui) pluginsMenu() []menuItem {
	items := []menuItem{
		{label: tr("Delete obsolete branches"), icon: "branch", do: u.openObsolete},
		{label: tr("Find large files"), icon: "file", do: u.openLarge},
		{label: tr("Release Notes Generator"), icon: "doc", do: u.askReleaseNotes},
		{label: tr("Statistics"), icon: "files", sub: func() []menuItem {
			return []menuItem{{label: tr("Commits per author"), do: u.openAuthors}, {label: tr("Lines per language"), do: u.openLanguages}}
		}},
	}
	if list := u.scriptItems(false, nil); len(list) > 0 {
		items = append(append(items, menuSep), list...)
	}
	return append(items, menuSep, menuItem{label: "Scripts…", icon: "console", do: func() { u.openSettingsAt("scripts") }})
}

func (u *ui) toolItems() []menuItem {
	return []menuItem{
		{label: "Git bash", icon: "bash", keys: "Ctrl+G", do: u.showTerm},
		menuSep,
		{label: tr("Search in files") + "…", icon: "search", do: func() { u.askGrep("") }},
		{label: tr("Compare…"), icon: "diff", do: u.askCompare},
		menuSep,
		{label: tr("Git command log"), icon: "doc", keys: "F12", do: u.openCommands},
		menuSep,
		{label: tr("Settings…"), icon: "gear", keys: "Ctrl+,", do: u.openSettings},
	}
}

func (u *ui) helpMenu() []menuItem {
	return []menuItem{{label: tr("About"), icon: "help", do: u.openAbout}}
}

// ---------- toolbar ----------

// tool is one toolbar entry. name is what it is called; text is drawn.
type tool struct {
	id, icon, name, text string
	on, disabled         bool
	do                   func()
	menu                 func() []menuItem // the arrow; without do the whole button opens it
}

// toolRow places tools from left to right.
type toolRow struct {
	u   *ui
	gtx layout.Context
	x   int
	h   int
}

func (r *toolRow) sep() {
	gtx := r.gtx
	r.x += gtx.Dp(3)
	paint.FillShape(gtx.Ops, colBorder, clip.Rect{Min: image.Pt(r.x, gtx.Dp(3)), Max: image.Pt(r.x+1, r.h-gtx.Dp(3))}.Op())
	r.x += gtx.Dp(3) + 1
}

func (r *toolRow) label(s string) {
	gtx := r.gtx
	gtx.Constraints.Max.Y = r.h
	r.x += r.u.cell(gtx, s, r.x+gtx.Dp(3), 1e5, colFg) + gtx.Dp(6)
}

func (r *toolRow) add(t tool) {
	u, gtx := r.u, r.gtx
	gtx.Constraints = layout.Constraints{Max: image.Pt(1e5, r.h)}
	pad := gtx.Dp(3)
	w := pad
	rec := op.Record(gtx.Ops)
	if t.icon != "" {
		u.iconSized(gtx, t.icon, w, (r.h-gtx.Dp(16))/2, 16, t.disabled)
		w += gtx.Dp(16) + pad
	}
	fg := colFg
	if t.disabled {
		fg = colMuted
	}
	if t.text != "" {
		w += u.cell(gtx, t.text, w+gtx.Dp(1), 1e5, fg) + gtx.Dp(4)
	}
	call := rec.Stop()
	open := func() { u.openMenu(t.menu()...) }
	part := func(id, name string, w int, draw func(gtx layout.Context), do func()) {
		c := u.click(id)
		in := gtx
		if t.disabled {
			in = in.Disabled()
		}
		for c.Clicked(in) {
			if do != nil {
				do()
			}
		}
		in.Constraints = layout.Exact(image.Pt(w, r.h-gtx.Dp(2)))
		defer op.Offset(image.Pt(r.x, gtx.Dp(1))).Push(gtx.Ops).Pop()
		r.x += w
		c.Layout(in, func(gtx layout.Context) layout.Dimensions {
			size := gtx.Constraints.Max
			semantic.LabelOp(name).Add(gtx.Ops)
			if t.on || c.Hovered() && !t.disabled {
				fill(gtx, colSel, size)
				paint.FillShape(gtx.Ops, colPrimary, clip.Stroke{Path: clip.Rect{Max: size}.Path(), Width: 1}.Op())
			}
			defer op.Offset(image.Pt(0, -gtx.Dp(1))).Push(gtx.Ops).Pop()
			draw(gtx)
			return layout.Dimensions{Size: size}
		})
	}
	aw := gtx.Dp(11)
	arrow := func(gtx layout.Context, x int) {
		a := float32(gtx.Dp(3))
		u.triangle(gtx, float32(x), (float32(r.h)-a)/2, a, fg)
	}
	switch {
	case t.menu != nil && t.do == nil:
		part(t.id, t.name, w+aw, func(gtx layout.Context) { call.Add(gtx.Ops); arrow(gtx, w+aw/2-gtx.Dp(1)) }, open)
	case t.menu != nil:
		part(t.id, t.name, w, func(gtx layout.Context) { call.Add(gtx.Ops) }, t.do)
		part(t.id+".more", t.name+" ▾", aw, func(gtx layout.Context) { arrow(gtx, aw/2) }, open)
	default:
		part(t.id, t.name, w, func(gtx layout.Context) { call.Add(gtx.Ops) }, t.do)
	}
}

// edit places an input box of width w.
func (r *toolRow) edit(e *widget.Editor, hint string, w unit.Dp) {
	gtx, px := r.gtx, r.gtx.Dp(w)
	h := gtx.Dp(22)
	defer op.Offset(image.Pt(r.x, (r.h-h)/2)).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(image.Pt(px, h))
	r.u.plainInput(gtx, e, hint)
	r.x += px + gtx.Dp(2)
}

func (u *ui) toolbar(gtx layout.Context) layout.Dimensions {
	m, st := u.m, &u.m.status
	busy, changed := m.op != nil, m.changed()
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(toolBarH))
	fill(gtx, colBg, size)
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	r := &toolRow{u: u, gtx: gtx, x: gtx.Dp(6), h: size.Y}
	head := st.Branch
	if st.Detached {
		head = "(" + tr("no branch") + ")"
	}
	commit := "Commit"
	if changed > 0 && prefs.ShowCommitCount {
		commit = trf("%s (%d)", commit, changed)
	}
	count := func(n int, arrow string) string {
		if n == 0 || !prefs.ShowAheadBehind {
			return ""
		}
		return trf("%d", n) + arrow
	}
	r.add(tool{id: "tb.refresh", icon: "refresh", name: tr("Refresh"), do: m.refresh})
	r.sep()
	r.add(tool{id: "tb.left", icon: "left", name: tr("Toggle left panel"), on: !u.hideLeft, do: func() { u.hideLeft = !u.hideLeft }})
	r.add(tool{id: "tb.bottom", icon: "bottom", name: tr("Toggle split view"), on: !u.hideBottom, do: func() { u.hideBottom = !u.hideBottom }})
	r.add(tool{id: "tb.layout", icon: "layout", name: tr("Commit info position"), menu: func() []menuItem {
		var out []menuItem
		for i, s := range []string{tr("Commit info below graph"), tr("Commit info left of graph"), tr("Commit info right of graph")} {
			out = append(out, menuItem{label: s, check: checkOf(u.infoPos == i), do: func() { u.infoPos = i }})
		}
		return out
	}})
	r.sep()
	r.add(tool{id: "tb.sub", icon: "sub", name: "Submodules", do: u.openSubmodules, menu: func() []menuItem {
		var out []menuItem
		for _, s := range m.refs.subs {
			out = append(out, menuItem{label: s.Path, icon: "subdir", do: func() { u.openOrExplain(filepath.Join(m.root, filepath.FromSlash(s.Path))) }})
		}
		return append(out, menuItem{label: tr("Manage submodules…"), icon: "subdir", do: u.openSubmodules})
	}})
	r.add(tool{id: "tb.repo", icon: "repo", name: tr("Change working directory"), text: tildePath(m.root), menu: u.repoItems})
	r.add(tool{id: "tb.branch", icon: "branch", name: tr("Change branch"), text: head, disabled: busy, menu: u.branchItems})
	r.sep()
	r.add(tool{id: "tb.pull", icon: "pull", name: "Pull", text: count(st.Behind, "↓"), disabled: busy, do: u.pullDefault, menu: func() []menuItem {
		return []menuItem{
			{label: tr("Open pull dialog…"), icon: "pull", do: u.askPullDialog},
			menuSep,
			{label: "Pull - merge", icon: "merge", do: func() { u.pull("merge") }},
			{label: "Pull - rebase", icon: "rebase", do: func() { u.pull("rebase") }},
			{label: tr("Pull (fast-forward only)"), icon: "down", do: func() { u.pull("ff-only") }},
			menuSep,
			{label: "Fetch", icon: "down", do: u.fetch},
			{label: tr("Fetch and prune"), icon: "down", do: u.askPrune},
		}
	}})
	r.add(tool{id: "tb.push", icon: "push", name: "Push", text: count(st.Ahead, "↑"), disabled: busy, do: u.askPush})
	r.add(tool{id: "tb.commit", icon: "commit", name: "Commit", text: commit, do: u.showCommitTab})
	stashes := ""
	if n := len(m.refs.stashes); n > 0 && prefs.ShowStashCount {
		stashes = trf("(%d)", n)
	}
	r.add(tool{id: "tb.stash", icon: "stash", name: "Stash", text: stashes, disabled: busy, do: u.openStashes, menu: func() []menuItem {
		return []menuItem{
			{label: "Stash", icon: "stash", disabled: changed == 0, do: func() { u.stashNow(git.StashOptions{IncludeUntracked: prefs.StashUntracked}) }},
			{label: tr("Stash staged"), icon: "stash", disabled: len(st.Staged) == 0, do: func() { u.stashNow(git.StashOptions{Staged: true}) }},
			{label: "Stash pop", icon: "stash", disabled: len(m.refs.stashes) == 0, do: func() { u.stashApply(m.refs.stashes[0], true) }},
			menuSep,
			{label: tr("Manage stashes…"), icon: "stash", do: u.openStashes},
			{label: tr("Create a stash…"), icon: "stash", disabled: changed == 0, do: u.askStash},
		}
	}})
	r.sep()
	r.add(tool{id: "tb.explorer", icon: "folder", name: tr("File Explorer"), do: u.openExplorer})
	r.add(tool{id: "tb.bash", icon: "bash", name: "Git bash", do: u.showTerm})
	r.add(tool{id: "tb.settings", icon: "gear", name: tr("Settings"), do: u.openSettings})
	r.sep()
	u.filterTools(r)
	return layout.Dimensions{Size: size}
}

func (u *ui) filterTools(r *toolRow) {
	m := u.m
	modes := map[string]string{"": tr("All branches"), "current": tr("Current branch"), "filtered": tr("Filtered branches")}
	r.add(tool{id: "tb.reflog", icon: "book", name: tr("Show reflog references"), on: prefs.ShowReflog, do: func() { prefs.ShowReflog = !prefs.ShowReflog; u.prefsChanged(true) }})
	r.add(tool{id: "tb.mode", icon: "branch", name: modes[m.branches], text: modes[m.branches], menu: func() []menuItem {
		var out []menuItem
		for _, v := range []string{"", "current", "filtered"} {
			out = append(out, menuItem{label: modes[v], check: checkOf(m.branches == v), do: func() { u.setBranches(v) }})
		}
		return out
	}})
	if submitted(r.gtx, &u.branchBox) {
		u.applyBranchFilter()
	}
	r.label(tr("Branches:"))
	r.edit(&u.branchBox, "", 100)
	r.add(tool{id: "tb.branchfilter", icon: "funnel", name: tr("Filter branches"), on: m.branches == "filtered", do: u.applyBranchFilter})
	r.sep()
	if submitted(r.gtx, &u.search) {
		u.applySearch()
	}
	r.label(tr("Filter:"))
	r.edit(&u.search, "", 150)
	kinds := []choice{{"", tr("Commit message or author:name")}, {"author", tr("Author")}, {"committer", "Committer"}, {"diff", tr("Diff contains (SLOW)")}}
	r.add(tool{id: "tb.filter", icon: "funnel", name: tr("Filter"), on: m.search != "", do: u.applySearch, menu: func() []menuItem {
		var out []menuItem
		for _, k := range kinds {
			out = append(out, menuItem{label: k.label, check: checkOf(m.searchKind == k.value), do: func() {
				m.searchKind = k.value
				if m.search != "" {
					u.restartLog()
				}
			}})
		}
		return out
	}})
	if m.search != "" || u.search.Len() > 0 {
		r.add(tool{id: "search.clear", icon: "close", name: tr("Clear"), do: func() { u.search.SetText(""); u.applySearch() }})
	}
}

func (u *ui) restartLog() {
	u.history.list.Position = layout.Position{}
	u.m.reloadLog(false)
}

func (u *ui) applySearch() {
	if s := strings.TrimSpace(u.search.Text()); s != u.m.search {
		u.m.search = s
		u.restartLog()
	}
}

func (u *ui) applyBranchFilter() {
	s := strings.TrimSpace(u.branchBox.Text())
	if s == "" {
		u.setBranches("")
		return
	}
	u.m.branchFilter, u.m.branches = s, "filtered"
	u.restartLog()
}

// setBranches chooses the branches in the history: "" = all, "current" or
// "filtered".
func (u *ui) setBranches(v string) {
	switch {
	case v == "filtered" && strings.TrimSpace(u.branchBox.Text()) == "":
		u.ask(tr("Show filtered branches"), tr("Branch name or pattern, such as feature/*"), "", tr("Filter"), func(s string) {
			u.branchBox.SetText(s)
			u.applyBranchFilter()
		})
	case v == "filtered":
		u.applyBranchFilter()
	case u.m.branches != v:
		u.m.branches = v
		u.restartLog()
	}
}

func (u *ui) repoItems() []menuItem {
	var items []menuItem
	for _, p := range u.recent {
		if p != u.m.root && len(items) < 12 {
			items = append(items, menuItem{label: p, icon: "repo", do: func() { u.openOrExplain(p) }})
		}
	}
	if len(items) > 0 {
		items = append(items, menuSep)
	}
	return append(items, menuItem{label: tr("Open…"), icon: "folder", keys: "Ctrl+O", do: u.askOpen},
		menuItem{label: tr("Close repository"), keys: "Ctrl+W", do: u.closeCurrent})
}

func (u *ui) branchItems() []menuItem {
	items := []menuItem{{label: tr("Checkout branch…"), icon: "branch", keys: "Ctrl+.", do: func() { u.askCheckout("") }}, menuSep}
	for _, b := range u.m.refs.branches {
		if !b.IsRemote {
			items = append(items, menuItem{label: b.Name, icon: "branch", disabled: b.IsCurrent, do: func() { u.chooseBranch(b) }})
		}
	}
	return items
}

// ---------- window body ----------

func (u *ui) repoView(gtx layout.Context) layout.Dimensions {
	if u.tab == tabCommit {
		return u.commitTab(gtx)
	}
	u.mainKeys(gtx)
	right := func(gtx layout.Context) layout.Dimensions {
		grid := u.historyView
		switch u.infoPos {
		case 1:
			grid = func(gtx layout.Context) layout.Dimensions {
				return u.splitPosL.layout(gtx, u.commitInfo, u.historyView)
			}
		case 2:
			grid = func(gtx layout.Context) layout.Dimensions {
				return u.splitPosR.layout(gtx, u.historyView, u.commitInfo)
			}
		}
		if u.hideBottom {
			return grid(gtx)
		}
		return u.splitLog.layout(gtx, grid, u.bottomView)
	}
	body := func(gtx layout.Context) layout.Dimensions { return u.splitSide.layout(gtx, u.sidebarView, right) }
	if u.hideLeft {
		body = right
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(u.menuBar), layout.Rigid(u.toolbar), layout.Rigid(u.repoTabs), layout.Rigid(u.operationBar),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			fill(gtx, colBg, gtx.Constraints.Max)
			return layout.Inset{Left: 6, Right: 6, Bottom: 6, Top: 2}.Layout(gtx, body)
		}))
}

func (u *ui) selectedRev() string {
	if c := u.m.commit(); c != nil {
		return c.Hash
	}
	return "HEAD"
}

// ---------- bottom tabs ----------

type bottomTab int

const (
	bottomCommit bottomTab = iota
	bottomDiff
	bottomTree
	bottomGPG
	bottomConsole
	bottomOutput
)

type stripTab struct {
	t           bottomTab
	icon, label string
}

func (u *ui) bottomView(gtx layout.Context) layout.Dimensions {
	tabs := []stripTab{{bottomCommit, "wax", "Commit"}, {bottomDiff, "diff", "Diff"}, {bottomTree, "files", tr("File tree")}, {bottomGPG, "key", "GPG"},
		{bottomConsole, "console", "Console"}, {bottomOutput, "doc", "Output"}}
	if u.infoPos != 0 {
		tabs = tabs[1:]
		if u.bottom == bottomCommit {
			u.bottom = bottomDiff
		}
	}
	hidden := map[bottomTab]bool{bottomConsole: prefs.HideConsole, bottomGPG: prefs.HideGPG, bottomOutput: prefs.HideOutput}
	tabs = slices.DeleteFunc(tabs, func(t stripTab) bool { return hidden[t.t] })
	if hidden[u.bottom] {
		u.bottom = bottomDiff
	}
	body := []layout.Widget{u.commitInfo, u.diffTab, u.treeTab, u.gpgTab, u.termTab, u.outputTab}[u.bottom]
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.tabStrip(gtx, tabs) }), layout.Flexed(1, body))
}

func (u *ui) tabStrip(gtx layout.Context, tabs []stripTab) layout.Dimensions {
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(stripH))
	fill(gtx, colBg, size)
	x := 0
	paint.FillShape(gtx.Ops, colBorder, clip.Rect{Min: image.Pt(0, size.Y-1), Max: size}.Op())
	for _, t := range tabs {
		on, c := u.bottom == t.t, u.click("bottom."+t.icon)
		for c.Clicked(gtx) {
			if t.t == bottomConsole {
				u.showTerm()
			} else {
				u.bottom = t.t
			}
		}
		in := gtx
		in.Constraints = layout.Constraints{Max: image.Pt(1e5, size.Y)}
		rec := op.Record(gtx.Ops)
		w := u.cell(in, t.label, gtx.Dp(30), 1e5, colFg) + gtx.Dp(38)
		call := rec.Stop()
		top := gtx.Dp(2)
		if on {
			top = 0
		}
		st := op.Offset(image.Pt(x, top)).Push(gtx.Ops)
		in.Constraints = layout.Exact(image.Pt(w, size.Y-top))
		c.Layout(in, func(gtx layout.Context) layout.Dimensions {
			sz := gtx.Constraints.Max
			semantic.LabelOp("tab " + t.label).Add(gtx.Ops)
			if on {
				fill(gtx, colBg, sz)
			} else {
				fill(gtx, colBg2, image.Pt(sz.X, sz.Y-1))
			}
			for _, r := range []image.Rectangle{image.Rect(0, 0, sz.X, 1), image.Rect(0, 0, 1, sz.Y), image.Rect(sz.X-1, 0, sz.X, sz.Y)} {
				paint.FillShape(gtx.Ops, colBorder, clip.Rect(r).Op())
			}
			u.icon(gtx, t.icon, gtx.Dp(8), (sz.Y-gtx.Dp(16))/2)
			call.Add(gtx.Ops)
			return layout.Dimensions{Size: sz}
		})
		st.Pop()
		x += w
	}
	// Git Extensions has no status bar: short messages go here.
	note := u.m.note
	if u.m.loading {
		note = tr("Loading…")
	}
	gtx.Constraints.Max.Y = size.Y
	if w := size.X - x - gtx.Dp(20); w > gtx.Dp(60) {
		u.cell(gtx, firstLine(note), x+gtx.Dp(12), w, colMuted)
	}
	return layout.Dimensions{Size: size}
}

func firstLine(s string) string {
	s, _, _ = strings.Cut(strings.TrimSpace(s), "\n")
	return s
}

// ---------- operations ----------

// operationBar shows a merge, rebase, … that waits for the user.
func (u *ui) operationBar(gtx layout.Context) layout.Dimensions {
	title := map[git.RepoState]string{git.RepoMerging: "Merge in progress", git.RepoRebasing: "Rebase in progress",
		git.RepoCherryPick: "Cherry-pick in progress", git.RepoReverting: "Revert in progress", git.RepoApplying: "Patch apply in progress"}[u.m.status.State]
	if title == "" {
		return layout.Dimensions{}
	}
	title = tr(title)
	if o := u.m.status.Operation; o.Total > 0 {
		title += trf(" (%d/%d)", o.Step, o.Total)
	}
	busy, conflicts := u.m.op != nil, u.m.status.Conflicts
	var list []button
	if len(conflicts) > 0 {
		list = append(list, button{id: "op.solve", label: tr("Solve conflicts"), do: func() { u.openMerge(conflicts[0].Path) }})
	}
	list = append(list, button{id: "op.continue", label: tr("Continue"), primary: true, disabled: busy || len(conflicts) > 0, do: u.continueOp})
	if u.m.status.State != git.RepoMerging {
		list = append(list, button{id: "op.skip", label: tr("Skip"), disabled: busy, do: u.skipOp})
	}
	list = append(list, button{id: "op.abort", label: tr("Abort"), disabled: busy, do: u.abortOp})
	return background(gtx, rgb(colours.banner), func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.UniformInset(4).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Spacing: layout.SpaceBetween, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(u.label(title, colFg, font.Bold)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.buttons(gtx, list...) }))
		})
	})
}

// processLayer shows the output of an operation that takes a while.
func (u *ui) processLayer(gtx layout.Context) {
	if u.m == nil || u.m.op == nil || len(u.dialogs) > 0 {
		return
	}
	o := u.m.op
	if o.started.IsZero() {
		o.started = gtx.Now
	}
	if wait := processDelay - gtx.Now.Sub(o.started); wait > 0 {
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(wait)})
		return
	}
	o.shown = true
	blocker(gtx, o)
	u.window(gtx, windowSpec{title: o.title, w: 620, h: 360}, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				size, rowH := gtx.Constraints.Max, gtx.Dp(codeHeight())
				fill(gtx, colBg, size)
				for i, l := range o.lines[max(0, len(o.lines)-size.Y/rowH+1):] {
					u.codeClipped(gtx, l, image.Pt(gtx.Dp(6), i*rowH+gtx.Dp(4)), size.X-gtx.Dp(12), colFg)
				}
				return layout.Dimensions{Size: size}
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(4))
				fill(gtx, colBg2, size)
				if o.percent >= 0 {
					fill(gtx, rgb(0x06b025), image.Pt(size.X*o.percent/100, size.Y))
				}
				return layout.Dimensions{Size: size}
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.footer(gtx, button{id: "op.cancel", label: tr("Abort"), do: o.cancel})
			}))
	})
}

func (u *ui) openExplorer() {
	if err := openDefault(u.m.root); err != nil {
		u.showError(tr("File Explorer"), err)
	}
}
