package main

import (
	"cmp"
	"image"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"

	"consen-scribble/internal/git"
)

// sideItem is one row of the left panel.
type sideItem struct {
	id    string
	label string
	icon  string
	depth int
	kids  bool // can be opened and closed
	bold  bool
	hash  string // commit to show on click
	open  func() // double click
	menu  func()
}

type sideSection struct{ id, title, icon string }

var sideSections = []sideSection{{"local", "Branches", "monitor"}, {"remote", "Remotes", "cloud"}, {"worktrees", "Worktrees", "tree"},
	{"tags", "Tags", "tag"}, {"subs", "Submodules", "sub"}, {"stashes", "Stashes", "stash"}}

// sideHidden lists the sections switched off in the toolbar of the panel.
func sideHidden() []string { return strings.Split(prefs.HiddenSections, ",") }

func (u *ui) toggleSection(id string) {
	list := sideHidden()
	if i := slices.Index(list, id); i >= 0 {
		list = slices.Delete(list, i, i+1)
	} else {
		list = append(list, id)
	}
	prefs.HiddenSections = strings.Trim(strings.Join(list, ","), ",")
	u.prefsChanged(false)
}

func (u *ui) sideItems() []sideItem {
	m := u.m
	r := &m.refs
	var out []sideItem
	isOpen := func(id string) bool { return !u.collapsed[id] }
	// node adds a row that can be opened and reports whether it is.
	node := func(it sideItem) bool {
		it.kids = true
		out = append(out, it)
		return isOpen(it.id)
	}
	// branches adds names as folders at their slashes.
	var branches func(list []git.Branch, prefix, id string, depth int)
	branches = func(list []git.Branch, prefix, id string, depth int) {
		done := map[string]bool{}
		for _, b := range list {
			name, rest, dir := strings.Cut(b.Name[len(prefix):], "/")
			if dir && rest != "" {
				full := prefix + name + "/"
				if done[full] {
					continue
				}
				done[full] = true
				if node(sideItem{id: id + full, label: name, icon: "brdir", depth: depth}) {
					var sub []git.Branch
					for _, x := range list {
						if strings.HasPrefix(x.Name, full) {
							sub = append(sub, x)
						}
					}
					branches(sub, full, id, depth+1)
				}
				continue
			}
			label, count := b.Name[len(prefix):], ""
			if b.Ahead > 0 {
				count += trf("%d↑", b.Ahead)
			}
			if b.Behind > 0 {
				count += trf("%d↓", b.Behind)
			}
			if count != "" {
				label += " (" + count + ")"
			}
			it := sideItem{id: b.FullName, label: label, icon: "branch", depth: depth, bold: b.IsCurrent, hash: b.Hash, menu: func() { u.branchMenu(b) }}
			if !b.IsCurrent {
				it.open = func() { u.chooseBranch(b) }
			}
			out = append(out, it)
		}
	}
	var local, remote []git.Branch
	for _, b := range r.branches {
		if b.IsRemote {
			remote = append(remote, b)
		} else {
			local = append(local, b)
		}
	}
	sortRefs(local, prefs.PrioBranches, func(b git.Branch) string { return b.Name })
	sortRefs(remote, prefs.PrioBranches, func(b git.Branch) string { _, n, _ := strings.Cut(b.Name, "/"); return n })
	remotes := slices.Clone(r.remotes)
	firstMatch(remotes, prefs.PrioRemotes, func(x git.Remote) string { return x.Name })
	slices.SortStableFunc(local, func(a, b git.Branch) int { // the current branch comes first
		if a.IsCurrent != b.IsCurrent {
			if a.IsCurrent {
				return -1
			}
			return 1
		}
		return 0
	})
	hidden := sideHidden()
	for _, s := range sideSections {
		if slices.Contains(hidden, s.id) {
			continue
		}
		if !node(sideItem{id: s.id, label: tr(s.title), icon: s.icon, menu: func() { u.sectionMenu(s.id) }}) {
			continue
		}
		switch s.id {
		case "local":
			branches(local, "", "local:", 1)
		case "remote":
			for _, x := range remotes {
				var list []git.Branch
				for _, b := range remote {
					if strings.HasPrefix(b.Name, x.Name+"/") {
						list = append(list, b)
					}
				}
				if node(sideItem{id: "remote:" + x.Name, label: x.Name, icon: "cloud", depth: 1, menu: func() { u.remoteNodeMenu(x) }}) {
					branches(list, x.Name+"/", "remote:", 2)
				}
			}
		case "worktrees":
			for _, w := range r.worktrees {
				name := w.Branch
				if name == "" {
					name = shortHash(w.Head)
				}
				it := sideItem{id: "wt:" + w.Path, label: filepath.Base(w.Path) + " (" + name + ")", icon: "tree", depth: 1, bold: w.Current, hash: w.Head,
					menu: func() { u.sectionMenu("worktrees") }}
				if !w.Current {
					it.open = func() { u.openOrExplain(w.Path) }
				}
				out = append(out, it)
			}
		case "tags":
			for _, t := range r.tags {
				out = append(out, sideItem{id: "refs/tags/" + t.Name, label: t.Name, icon: "tag", depth: 1, hash: t.Hash, menu: func() { u.tagMenu(t) }})
			}
		case "subs":
			out = append(out, sideItem{id: "sub:", label: filepath.Base(m.root) + " (" + m.status.Branch + ")", icon: "sub", depth: 1, bold: true, hash: m.status.HeadHash, menu: func() { u.sectionMenu("subs") }})
			for _, x := range r.subs {
				out = append(out, sideItem{id: "sub:" + x.Path, label: x.Path, icon: "subdir", depth: 2, menu: func() { u.sectionMenu("subs") },
					open: func() { u.openOrExplain(filepath.Join(m.root, filepath.FromSlash(x.Path))) }})
			}
		case "stashes":
			for _, x := range r.stashes {
				out = append(out, sideItem{id: x.Ref, label: x.Ref + ": " + x.Message, icon: "stash", depth: 1, hash: x.Hash, open: func() { u.openStashes() }, menu: func() { u.stashMenu(x) }})
			}
		}
	}
	return out
}

// sortRefs orders branches as chosen in the settings.
func sortRefs(list []git.Branch, prio string, name func(git.Branch) string) {
	if prefs.BranchSort == "date" {
		slices.SortStableFunc(list, func(a, b git.Branch) int { return cmp.Compare(a.CommitDate, b.CommitDate) })
	}
	if prefs.BranchOrder == "desc" {
		slices.Reverse(list)
	}
	firstMatch(list, prio, name)
}

// firstMatch moves the names that match the patterns to the front.
func firstMatch[T any](list []T, prio string, name func(T) string) {
	patterns, err := priorities(prio)
	if err != nil || len(patterns) == 0 {
		return
	}
	rank := func(x T) int {
		i := slices.IndexFunc(patterns, func(re *regexp.Regexp) bool { return re.MatchString(name(x)) })
		if i < 0 {
			return len(patterns)
		}
		return i
	}
	slices.SortStableFunc(list, func(a, b T) int { return rank(a) - rank(b) })
}

func (u *ui) sectionMenu(id string) {
	m, busy := u.m, u.m.op != nil
	items := map[string][]menuItem{
		"local": {{label: tr("Create branch…"), icon: "addbranch", disabled: busy, do: func() { u.askBranch(u.selectedRev()) }},
			{label: tr("Delete obsolete branches"), icon: "branch", do: u.openObsolete}},
		"remote":    {{label: tr("Remote repositories…"), icon: "cloud", do: u.openRemotes}, {label: "Fetch", icon: "down", disabled: busy, do: u.fetch}},
		"worktrees": {{label: tr("Manage worktrees…"), icon: "tree", do: u.openWorktrees}},
		"tags":      {{label: tr("Create tag…"), icon: "tag", disabled: busy, do: func() { u.askTag(u.selectedRev()) }}, {label: tr("Push tags"), icon: "push", disabled: busy || len(m.refs.remotes) == 0, do: func() { u.runPush(git.PushOptions{AllTags: true}) }}},
		"subs":      {{label: tr("Manage submodules…"), icon: "subdir", do: u.openSubmodules}},
		"stashes":   {{label: tr("Manage stashes…"), icon: "stash", do: u.openStashes}, {label: tr("Create a stash…"), icon: "stash", disabled: busy || m.changed() == 0, do: u.askStash}},
	}[id]
	u.openMenu(items...)
}

func (u *ui) remoteNodeMenu(r git.Remote) {
	busy := u.m.op != nil
	u.openMenu(
		menuItem{label: "Fetch " + r.Name, icon: "down", disabled: busy, do: func() { u.fetchWith(git.FetchOptions{Remote: r.Name}) }},
		menuItem{label: tr("Fetch and prune"), icon: "down", disabled: busy, do: func() { u.prune(r.Name) }},
		menuSep,
		menuItem{label: tr("Remote repositories…"), icon: "cloud", do: u.openRemotes})
}

func (u *ui) sidebarView(gtx layout.Context) layout.Dimensions {
	size := gtx.Constraints.Max
	layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(u.sideTools), layout.Rigid(u.sideSearch), layout.Flexed(1, u.sideTree))
	frame(gtx, size)
	return layout.Dimensions{Size: size}
}

func (u *ui) sideTools(gtx layout.Context) layout.Dimensions {
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(22))
	fill(gtx, colBg2, size)
	r := &toolRow{u: u, gtx: gtx, x: gtx.Dp(2), h: size.Y}
	r.add(tool{id: "side.collapse", icon: "collapse", name: tr("Collapse all"), do: func() {
		u.next = func() {
			for _, it := range u.sideItems() {
				if it.kids {
					u.collapsed[it.id] = true
				}
			}
		}
	}})
	hidden := sideHidden()
	for _, s := range sideSections {
		r.add(tool{id: "side." + s.id, icon: s.icon, name: trf("Show %s", strings.ToLower(tr(s.title))), on: !slices.Contains(hidden, s.id),
			do: func() { u.next = func() { u.toggleSection(s.id) } }})
	}
	return layout.Dimensions{Size: size}
}

func (u *ui) sideSearch(gtx layout.Context) layout.Dimensions {
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(22))
	fill(gtx, colBg2, size)
	if submitted(gtx, &u.sideBox) {
		u.findSide()
	}
	bw := gtx.Dp(28)
	r := &toolRow{u: u, gtx: gtx, x: size.X - bw + gtx.Dp(3), h: size.Y}
	r.add(tool{id: "side.search", icon: "search", name: tr("Search"), do: u.findSide})
	defer op.Offset(image.Pt(1, 0)).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(image.Pt(size.X-bw, size.Y))
	u.plainInput(gtx, &u.sideBox, "")
	return layout.Dimensions{Size: size}
}

// findSide selects the next row that contains the text of the search box.
func (u *ui) findSide() {
	want := strings.ToLower(strings.TrimSpace(u.sideBox.Text()))
	if want == "" {
		return
	}
	u.next = func() {
		clear(u.collapsed) // the match may be in a closed folder
		items := u.sideItems()
		at := slices.IndexFunc(items, func(it sideItem) bool { return it.id == u.sideRow })
		for k := range items {
			i := (at + 1 + k) % len(items)
			if it := &items[i]; it.depth > 0 && strings.Contains(strings.ToLower(it.label), want) {
				u.sideRow = it.id
				u.sidebar.show(i)
				return
			}
		}
		u.m.note = tr("Nothing found")
	}
}

func (u *ui) sideTree(gtx layout.Context) layout.Dimensions {
	items := u.sideItems()
	step := gtx.Dp(18)
	for _, e := range u.sidebar.events(gtx, len(items)) {
		if e.kind == rowMove && len(items) > 0 {
			i := slices.IndexFunc(items, func(it sideItem) bool { return it.id == u.sideRow })
			i = min(max(i+e.row, 0), len(items)-1)
			u.sideRow = items[i].id
			u.sidebar.show(i)
			continue
		}
		if e.row < 0 || e.row >= len(items) || e.kind == rowMove || e.kind == rowEnter {
			continue
		}
		it := &items[e.row]
		u.sideRow = it.id
		onArrow := e.x < gtx.Dp(4)+step*(it.depth+1)
		switch {
		case e.kind == rowContext:
			if it.menu != nil {
				it.menu()
			}
		case it.kids && (e.kind == rowDouble || onArrow):
			u.collapsed[it.id] = !u.collapsed[it.id]
		case e.kind == rowDouble && it.open != nil:
			it.open()
		case e.kind == rowClick && it.hash != "":
			if i := u.m.find(it.hash); i >= 0 {
				u.m.selectCommit(i)
				u.showRow(i)
			}
		}
	}
	fill(gtx, colBg, gtx.Constraints.Max)
	items = u.sideItems() // a section may have been toggled
	focused := gtx.Focused(&u.sidebar)
	return u.sidebar.layout(gtx, u.th, len(items), treeH, func(gtx layout.Context, i int) {
		it, size := &items[i], gtx.Constraints.Max
		x, mid := gtx.Dp(4)+step*it.depth, size.Y/2
		for d := range it.depth {
			// The line goes on while a later row is at this level.
			length := mid
			for _, next := range items[i+1:] {
				if next.depth <= d {
					break
				}
				if next.depth == d+1 {
					length = size.Y
					break
				}
			}
			if length == size.Y || d == it.depth-1 {
				u.dotted(gtx, gtx.Dp(4)+step*d+gtx.Dp(6), 0, length, false)
			}
		}
		if it.depth > 0 {
			u.dotted(gtx, x-step+gtx.Dp(6), mid, step, true)
		}
		if it.kids {
			u.chevron(gtx, x+gtx.Dp(6), mid, !u.collapsed[it.id], colFg)
		}
		x += gtx.Dp(14)
		u.icon(gtx, it.icon, x+gtx.Dp(1), (size.Y-gtx.Dp(16))/2)
		x += gtx.Dp(20)
		w, fg := font.Normal, colFg
		if it.bold {
			w = font.Bold
		}
		if it.id == u.sideRow {
			rec := op.Record(gtx.Ops)
			tw := u.cellW(gtx, it.label, x, size.X, colFg, w)
			rec.Stop()
			bg := rgb(colours.selOff)
			if focused {
				bg, fg = colPrimary, rgb(0xffffff)
			}
			st := op.Offset(image.Pt(x-gtx.Dp(2), 0)).Push(gtx.Ops)
			fill(gtx, bg, image.Pt(tw+gtx.Dp(4), size.Y))
			st.Pop()
		}
		u.cellW(gtx, it.label, x, size.X-x-gtx.Dp(scrollbarW), fg, w)
	})
}
