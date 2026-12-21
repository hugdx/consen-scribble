package main

import (
	"context"
	"errors"
	"image"
	"maps"
	"os"
	"slices"
	"strings"
	"time"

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

const settingsW, settingsH = unit.Dp(960), unit.Dp(740)

// pane is one page of the settings. A pane without content lists its children.
type pane struct {
	id, icon, title string
	depth           int
	items           []dialogItem
	scoped          bool // the values are in the git configuration of a scope
	table           *tablePage
	draw            layout.Widget
	list            widget.List
}

// settingsPage is the settings window. It has a ui of its own, because menus,
// dialogs and the pointer belong to a window. Nothing is changed before OK or
// Apply, except on the pages that say so.
type settingsPage struct {
	u, main *ui
	draft   prefsData
	binds   []func() error // copy what was entered to the draft
	saves   []func() error // save what is not in the draft
	panes   []*pane
	at      string
	closed  map[string]bool
	search  widget.Editor
	tree    rowList
	err     string

	conf  gitConf
	raise func() // brings the window to the front
	quit  func() // closes the window
}

// child is a ui for another window.
func (u *ui) child() *ui {
	c := &ui{ctx: u.ctx, invalidate: u.invalidate, setTitle: func(string) {}, th: u.th, mono: u.mono, m: u.m, post: u.post, tokens: u.tokens,
		clicks: map[string]*widget.Clickable{}, collapsed: map[string]bool{}, quit: func() {},
		root: u.main(), wins: u.main().wins}
	c.initView()
	// The commit view is shown in a window of its own, but its message, the
	// amend box, the options and the two file lists belong to the repository:
	// the model and the other screens use them too.
	c.sides, c.message, c.amend, c.commitOpts = u.sides, u.message, u.amend, u.commitOpts
	return c
}

func (u *ui) openSettings() { u.openSettingsAt("general") }

func (u *ui) openSettingsAt(id string) {
	root := u.main()
	// If settings is already open, raise it and switch to the desired pane.
	for _, w := range root.wins {
		if p := w.settings; p != nil {
			p.at = id
			if w.raise != nil {
				w.raise()
			}
			return
		}
	}
	p := &settingsPage{main: root, u: root.child(), draft: prefs, at: id, closed: map[string]bool{}, raise: func() {}, quit: func() {}}
	p.draft.Hotkeys = maps.Clone(prefs.Hotkeys)
	p.search.SingleLine = true
	p.tree.hover, p.tree.lastRow = -1, -1
	p.build()
	p.loadConf()
	w := &win{
		u:        p.u,
		owner:    root,
		key:      "settings",
		title:    p.title,
		w:        settingsW,
		h:        settingsH,
		minW:     700,
		minH:     480,
		modal:    true,
		body:     func(gtx layout.Context) layout.Dimensions { return p.layout(gtx) },
		mayClose: func() bool { return true },
		closed: func() {
			p.quit = func() {}
			root.invalidate()
		},
	}
	w.settings = p
	root.openWin(w)
}

// close forgets the window; what was not saved is lost, as with Cancel.
func (p *settingsPage) close() {
	if p.main != nil {
		w := p.main.findWin(func(w *win) bool { return w.settings == p })
		if w != nil {
			w.close()
		}
	}
}

func (p *settingsPage) title() string { return tr("Settings") + " - " + p.pane().title }

func (p *settingsPage) pane() *pane {
	for _, x := range p.panes {
		if x.id == p.at {
			return x
		}
	}
	return p.panes[0]
}

// apply saves everything and reports whether that worked. The git
// configuration is written in the background; then runs after it.
func (p *settingsPage) apply(then func()) {
	fail := func(err error) { p.u.showError(tr("Failed to save all settings"), err) }
	for _, f := range p.binds {
		if err := f(); err != nil {
			fail(err)
			return
		}
	}
	old := prefs
	prefs = p.draft
	prefs.Hotkeys = maps.Clone(p.draft.Hotkeys)
	if err := savePrefs(); err != nil {
		prefs = old
		fail(err)
		return
	}
	for _, f := range p.saves {
		if err := f(); err != nil {
			fail(err)
			return
		}
	}
	u := p.main
	applyLanguage(prefs.Language)
	applyTheme(prefs.Theme)
	applyEnv()
	u.applyPalette()
	u.applyFetch()
	for _, t := range u.repos {
		t.m.detail = nil // the files of merges and the avatar may change
		t.m.reloadLog(true)
	}
	if old.Language != prefs.Language {
		p.build()
		p.conf.show(p.conf.scope)
	}
	p.saveConf(func(err error) {
		if err != nil {
			fail(err)
		} else if then != nil {
			then()
		}
		for _, t := range u.repos {
			t.m.refresh()
		}
	})
	u.invalidate()
}

// ---------- tree ----------

// texts are all words of a pane, for the search.
func (x *pane) texts() string {
	var b strings.Builder
	b.WriteString(x.title)
	var add func(items []dialogItem)
	add = func(items []dialogItem) {
		for _, it := range items {
			b.WriteString("\n" + it.text + "\n" + it.group)
			if it.field != nil {
				b.WriteString(it.field.label)
			}
			if it.check != nil {
				b.WriteString(it.check.label)
			}
			if it.choice != nil {
				b.WriteString(it.choice.label)
				for _, o := range it.choice.options {
					b.WriteString("\n" + o.label)
				}
			}
			add(it.items)
		}
	}
	add(x.items)
	return strings.ToLower(b.String())
}

func (p *settingsPage) hasKids(i int) bool {
	return i+1 < len(p.panes) && p.panes[i+1].depth > p.panes[i].depth
}

// visible are the panes in the tree: those in open groups, or what is found.
func (p *settingsPage) visible() (out []int) {
	want, shut := strings.ToLower(strings.TrimSpace(p.search.Text())), 99
	for i, x := range p.panes {
		if want != "" {
			hit := strings.Contains(x.texts(), want)
			for k := i + 1; !hit && k < len(p.panes) && p.panes[k].depth > x.depth; k++ {
				hit = strings.Contains(p.panes[k].texts(), want)
			}
			if hit {
				out = append(out, i)
			}
			continue
		}
		if x.depth > shut {
			continue
		}
		shut = 99
		out = append(out, i)
		if p.closed[x.id] {
			shut = x.depth
		}
	}
	return out
}

func (p *settingsPage) treeView(gtx layout.Context) layout.Dimensions {
	u, size := p.u, gtx.Constraints.Max
	rows, step := p.visible(), gtx.Dp(18)
	at := slices.IndexFunc(rows, func(i int) bool { return p.panes[i].id == p.at })
	for _, e := range p.tree.events(gtx, len(rows)) {
		row := e.row
		if e.kind == rowMove && len(rows) > 0 {
			row = min(max(at+e.row, 0), len(rows)-1)
			p.tree.show(row)
		}
		if row < 0 || row >= len(rows) || e.kind == rowEnter {
			continue
		}
		x := p.panes[rows[row]]
		if p.hasKids(rows[row]) && (e.kind == rowDouble || e.kind == rowClick && e.x < gtx.Dp(6)+step*x.depth+gtx.Dp(12)) {
			p.closed[x.id] = !p.closed[x.id]
			continue
		}
		p.at, at = x.id, row
	}
	rows = p.visible()
	fill(gtx, colBg, size)
	focused := gtx.Focused(&p.tree)
	p.tree.layout(gtx, u.th, len(rows), treeH, func(gtx layout.Context, i int) {
		x, size := p.panes[rows[i]], gtx.Constraints.Max
		left, mid := gtx.Dp(4)+step*x.depth, size.Y/2
		for d := range x.depth {
			length := mid
			for _, n := range rows[i+1:] {
				if p.panes[n].depth <= d {
					break
				}
				if p.panes[n].depth == d+1 {
					length = size.Y
					break
				}
			}
			if length == size.Y || d == x.depth-1 {
				u.dotted(gtx, gtx.Dp(4)+step*d+gtx.Dp(6), 0, length, false)
			}
		}
		if x.depth > 0 {
			u.dotted(gtx, left-step+gtx.Dp(6), mid, step, true)
		}
		if p.hasKids(rows[i]) {
			u.chevron(gtx, left+gtx.Dp(6), mid, !p.closed[x.id], colFg)
		}
		left += gtx.Dp(15)
		u.icon(gtx, x.icon, left, (size.Y-gtx.Dp(16))/2)
		left += gtx.Dp(19)
		if x.id == p.at {
			rec := op.Record(gtx.Ops)
			w := u.cell(gtx, x.title, left, size.X, colFg)
			rec.Stop()
			box, bg := image.Rect(left-gtx.Dp(2), 1, left+w+gtx.Dp(3), size.Y-1), colSel
			if !focused {
				bg = rgb(colours.selOff)
			}
			paint.FillShape(gtx.Ops, bg, clip.Rect(box).Op())
		}
		u.cell(gtx, x.title, left, size.X, colFg)
	})
	frame(gtx, size)
	return layout.Dimensions{Size: size}
}

// ---------- window ----------

func (p *settingsPage) screen(gtx layout.Context) layout.Dimensions {
	return p.u.screen(gtx, func(gtx layout.Context) { p.layout(gtx) })
}

func (p *settingsPage) layout(gtx layout.Context) layout.Dimensions {
	u := p.u
	if len(u.dialogs) == 0 && u.menu == nil {
		if _, ok := nextKey(gtx, keyFilter{Name: key.NameEscape}); ok {
			u.next = p.close
		}
	}
	p.conf.tick()
	x := p.pane()
	fill(gtx, colBg2, gtx.Constraints.Max)
	body := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				w := gtx.Dp(208)
				gtx.Constraints = layout.Exact(image.Pt(w, gtx.Constraints.Max.Y))
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints = layout.Exact(image.Pt(w, gtx.Dp(22)))
						return u.plainInput(gtx, &p.search, tr("Type to find"))
					}),
					layout.Rigid(layout.Spacer{Height: 7}.Layout),
					layout.Flexed(1, p.treeView))
			}),
			layout.Rigid(layout.Spacer{Width: 8}.Layout),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min = gtx.Constraints.Max
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return p.source(gtx, x) }),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(2))
						fill(gtx, colMuted, size)
						return layout.Dimensions{Size: size}
					}),
					layout.Rigid(layout.Spacer{Height: 12}.Layout),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return p.content(gtx, x) }))
			}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 12, Right: 12, Top: 12}.Layout(gtx, body)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.footer(gtx,
				button{id: "set.ok", label: "OK", primary: true, width: 84, do: func() { u.next = func() { p.apply(p.close) } }},
				button{id: "set.cancel", label: tr("Cancel"), width: 84, do: func() { u.next = p.close }},
				button{id: "set.apply", label: tr("Apply"), width: 84, do: func() { u.next = func() { p.apply(nil) } }})
		}))
}

// source says where the values of the pane are kept.
func (p *settingsPage) source(gtx layout.Context, x *pane) layout.Dimensions {
	u := p.u
	gap := layout.Rigid(layout.Spacer{Width: 10}.Layout)
	kids := []layout.FlexChild{layout.Rigid(u.label(tr("Settings source:"), colFg, font.Bold)), gap}
	add := func(id, label string, on, off bool) {
		kids = append(kids, layout.Rigid(u.radio("set.scope."+id, label, on, off, func() { u.next = func() { p.conf.show(id) } })), gap)
	}
	if x.scoped {
		none := u.m == nil
		add("", tr("Effective"), p.conf.scope == "", false)
		add("local", tr("Local for current repository"), p.conf.scope == "local", none)
		add("global", tr("Global for all repositories"), p.conf.scope == "global", false)
		add("system", tr("System"), p.conf.scope == "system", false)
	} else {
		add("", tr("Global for all repositories"), true, false)
	}
	return layout.Inset{Top: 1, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, kids...)
	})
}

func (p *settingsPage) content(gtx layout.Context, x *pane) layout.Dimensions {
	u := p.u
	if t := x.table; t != nil {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(u.notice(tr("Changes on this page are saved at once. Cancel does not take them back."))),
			layout.Rigid(layout.Spacer{Height: 8}.Layout),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				size := gtx.Constraints.Max
				fill(gtx, colBg, size)
				layout.Inset{Top: 6}.Layout(gtx, t.layout)
				frame(gtx, size)
				return layout.Dimensions{Size: size}
			}),
			layout.Rigid(layout.Spacer{Height: 8}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.buttons(gtx, t.actions()...) }))
	}
	draw := x.draw
	if draw == nil {
		items := x.items
		if items == nil {
			items = p.children(x)
		}
		draw = func(gtx layout.Context) layout.Dimensions { return u.dialogItems(gtx, items) }
	}
	x.list.Axis = layout.Vertical
	return material.List(u.th, &x.list).Layout(gtx, 1, func(gtx layout.Context, _ int) layout.Dimensions {
		return layout.Inset{Left: 8, Right: 8, Bottom: 8}.Layout(gtx, draw)
	})
}

// children lets one go from a group to its pages.
func (p *settingsPage) children(x *pane) []dialogItem {
	var list []button
	i := slices.Index(p.panes, x)
	for _, c := range p.panes[i+1:] {
		if c.depth <= x.depth {
			break
		}
		if c.depth == x.depth+1 {
			list = append(list, button{id: "set.go." + c.id, icon: c.icon, label: c.title, do: func() { p.at = c.id }})
		}
	}
	return []dialogItem{{text: tr("Select one of the pages below:")}, {buttons: list}}
}

// ---------- git configuration ----------

// confItem is a widget that shows a key of the git configuration.
type confItem struct {
	key   func() string
	get   func() string
	set   func(string)
	shown string
}

type gitConf struct {
	p       *settingsPage
	scope   string                       // "" = effective, read only
	loaded  map[string]map[string]string // scope, key
	pending map[string]map[string]string // changes that were not saved; "" removes the key
	items   []*confItem
	tools   string // names of the tools whose paths are shown
	version string
	gitErr  error
	ready   bool
}

func (p *settingsPage) runner() *git.Runner {
	if p.u.m != nil {
		return p.u.m.git
	}
	home, _ := os.UserHomeDir()
	return &git.Runner{Dir: home}
}

func (p *settingsPage) loadConf() {
	c, r, scopes := &p.conf, p.runner(), []string{"", "global", "system"}
	c.p = p
	if p.u.m != nil {
		scopes = append(scopes, "local")
	}
	c.scope = "global"
	p.u.async(func(ctx context.Context) func() {
		loaded := map[string]map[string]string{}
		var errs []error
		for _, s := range scopes {
			list, err := r.GitConfigList(ctx, s)
			loaded[s] = map[string]string{}
			for _, e := range list {
				loaded[s][e.Key] = e.Value
			}
			if s != "system" { // it may not be readable
				errs = append(errs, err)
			}
		}
		version, err := r.Version(ctx)
		return func() {
			c.loaded, c.version, c.gitErr, c.ready = loaded, version, errors.Join(append(errs, err)...), true
			c.pending = map[string]map[string]string{}
			c.show(c.scope)
		}
	})
}

func (c *gitConf) readOnly() bool { return !c.ready || c.scope == "" || c.scope == "system" }

func (c *gitConf) value(key string) string {
	if v, ok := c.pending[c.scope][key]; ok {
		return v
	}
	return c.loaded[c.scope][key]
}

// collect notes what was changed in the widgets.
func (c *gitConf) collect() {
	if c.readOnly() {
		return
	}
	for _, it := range c.items {
		if v := strings.TrimSpace(it.get()); v != it.shown && it.key() != "" {
			if c.pending[c.scope] == nil {
				c.pending[c.scope] = map[string]string{}
			}
			c.pending[c.scope][it.key()] = v
			it.shown = v
		}
	}
}

// show fills the widgets with the values of a scope.
func (c *gitConf) show(scope string) {
	c.collect()
	c.scope = scope
	c.fill()
}

func (c *gitConf) fill() {
	for _, it := range c.items { // the tools come before their paths
		it.shown = ""
		if k := it.key(); k != "" {
			it.shown = strings.TrimSpace(c.value(k))
		}
		it.set(it.shown)
	}
	c.tools = c.toolNames()
}

func (c *gitConf) toolNames() (s string) {
	for _, it := range c.items {
		if k := it.key(); k == "merge.tool" || k == "diff.tool" {
			s += it.get() + "\n"
		}
	}
	return s
}

// tick shows the paths of the tool that was just chosen.
func (c *gitConf) tick() {
	if !c.ready || c.toolNames() == c.tools {
		return
	}
	for _, it := range c.items {
		if k := it.key(); strings.HasPrefix(k, "mergetool.") || strings.HasPrefix(k, "difftool.") || k == "" {
			it.shown = ""
			if k != "" {
				it.shown = strings.TrimSpace(c.value(k))
			}
			it.set(it.shown)
		}
	}
	c.tools = c.toolNames()
}

// saveConf writes the changes one after the other; then runs on the UI
// goroutine.
func (p *settingsPage) saveConf(then func(error)) {
	c, r := &p.conf, p.runner()
	c.collect()
	todo := c.pending
	if len(todo) == 0 {
		then(nil)
		return
	}
	c.pending = map[string]map[string]string{}
	p.u.async(func(ctx context.Context) func() {
		var errs []error
		for scope, values := range todo {
			for _, k := range slices.Sorted(maps.Keys(values)) {
				if v := values[k]; v == "" {
					errs = append(errs, r.GitConfigUnset(ctx, scope, k))
				} else {
					errs = append(errs, r.GitConfigSet(ctx, scope, k, v))
				}
			}
		}
		err := errors.Join(errs...)
		return func() {
			for scope, values := range todo {
				if err == nil {
					maps.Copy(c.loaded[scope], values)
				}
			}
			then(err)
		}
	})
}

// applyFetch (re)starts the background fetch with the interval set.
func (u *ui) applyFetch() {
	if u.fetcher != nil {
		u.fetchPrune.Store(prefs.FetchPrune)
		u.fetcher.SetInterval(time.Duration(prefs.FetchMinutes) * time.Minute)
	}
}

// async runs work in the background and its result on the UI goroutine, with
// or without a repository.
func (u *ui) async(work func(ctx context.Context) func()) {
	if u.m != nil {
		u.m.async(work)
		return
	}
	go func() {
		if f := work(u.ctx); f != nil {
			u.post(f)
		}
	}()
}

// openConfig lists and edits the git configuration of a scope.
func (u *ui) openConfig(scope string) {
	u.openPageWin(pageWinW, pageWinH, func(u *ui) page { return u.configTable(scope) })
}

func (u *ui) configTable(scope string) *tablePage {
	m := u.m
	p := u.newTable("Git config ("+scope+")", []tableCol{{title: "Key", width: 340}, {title: "Value"}}, func(ctx context.Context) ([]tableRow, error) {
		list, err := m.git.GitConfigList(ctx, scope)
		return rowsOf(list, err, func(e git.ConfigEntry) []string { return []string{e.Key, git.RedactURL(e.Value)} })
	})
	edit := func(e git.ConfigEntry) {
		u.openDialog(&dialog{title: "Git config", ok: tr("Save"), fields: []*dialogField{newField(tr("Key"), e.Key), newField(tr("Value"), e.Value)}, do: func(d *dialog) bool {
			k, v := strings.TrimSpace(d.value(0)), d.value(1)
			if k == "" {
				return false
			}
			u.runSimple("Git config", func(ctx context.Context) error { return m.git.GitConfigSet(ctx, scope, k, v) })
			return true
		}})
	}
	p.buttons = func() []button {
		return []button{{id: "cfg.add", label: tr("Add…"), primary: true, disabled: m.op != nil, do: func() { edit(git.ConfigEntry{}) }}}
	}
	p.open = func(r tableRow) { edit(r.data.(git.ConfigEntry)) }
	p.menu = func(r tableRow) []menuItem {
		e := r.data.(git.ConfigEntry)
		return []menuItem{{label: tr("Edit…"), do: func() { edit(e) }}, {label: tr("Delete…"), danger: true, disabled: m.op != nil, do: func() {
			u.confirm("Git config", trf("Delete %s?", e.Key), tr("Delete"), func() {
				u.runSimple("Git config", func(ctx context.Context) error { return m.git.GitConfigUnset(ctx, scope, e.Key) })
			})
		}}}
	}
	return p
}
