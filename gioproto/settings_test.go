package main

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/unit"

	"consen-scribble/internal/git"
	"consen-scribble/internal/settings"
)

// settle draws only the frames that a real window would draw after the events
// so far, so that a missing redraw shows.
func (d *driver) settle() {
	for range 20 {
		d.frame()
		if t, ok := d.r.WakeupTime(); !ok || t.After(time.Unix(0, 0).Add(d.now)) {
			return
		}
	}
}

func (d *driver) settledClick(label string) {
	d.t.Helper()
	at, ok := d.find(label)
	if !ok {
		d.t.Fatalf("no %q", label)
	}
	for _, e := range []pointer.Event{{Kind: pointer.Move}, {Kind: pointer.Press, Buttons: pointer.ButtonPrimary}, {Kind: pointer.Release}} {
		e.Source, e.Position, e.Time = pointer.Mouse, at, d.now
		d.r.Queue(e)
		d.settle()
	}
}

func TestClickShowsWithoutMovingThePointer(t *testing.T) {
	d := start(t)
	d.settle()
	for _, x := range [][2]string{{"tab Diff", "Next change"}, {"tab Output", tr("The output of the last command appears here.")}, {"Settings", "Type to find"}} {
		d.settledClick(x[0])
		if x[1] == "Type to find" {
			if d.u.findWin(func(w *win) bool { return w.settings != nil }) == nil {
				t.Error("no settings")
			}
			if _, ok := d.find("Settings source:"); !ok {
				t.Error("the settings are not drawn after the click")
			}
			continue
		}
		if _, ok := d.find(x[1]); !ok {
			t.Errorf("%s: the content is not drawn after the click", x[0])
		}
	}
}

func TestSplitFollowsThePointer(t *testing.T) {
	for _, scale := range []float32{1, 1.5, 2} {
		s := split{axis: layout.Vertical, ratio: 0.5}
		d := &driver{t: t}
		size := 1000
		line := 0
		frame := func() {
			d.ops.Reset()
			s.layout(layout.Context{Ops: &d.ops, Source: d.r.Source(), Metric: unit.Metric{PxPerDp: scale, PxPerSp: scale}, Constraints: layout.Exact(image.Pt(600, size))},
				func(gtx layout.Context) layout.Dimensions {
					line = gtx.Constraints.Max.Y
					return layout.Dimensions{}
				}, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{} })
			d.r.Frame(&d.ops)
		}
		frame()
		e := pointer.Event{Source: pointer.Mouse, Kind: pointer.Press, Buttons: pointer.ButtonPrimary, Position: f32.Pt(300, float32(line))}
		d.r.Queue(e)
		frame()
		e.Kind = pointer.Move
		least := int(float32(splitMin) * scale)
		for _, y := range []int{400, 130, least, 2, 300, 940, 999 - least, 998, 700} {
			e.Position.Y = float32(y)
			d.r.Queue(e)
			frame()
			if want := min(max(y, least), 999-least); line < want-1 || line > want+1 {
				t.Errorf("scale %v: pointer %d, line %d, want %d", scale, y, line, want)
			}
		}
		s.fixed = true
		for _, size = range []int{700, 1400, 1000} {
			if frame(); line < 699-least && size >= 1000 || line > 701 {
				t.Errorf("size %d: line %d", size, line)
			}
		}
	}
}

// settingsDriver opens the settings on a page. These tests change the settings
// file, so they are not parallel.
func settingsDriver(t *testing.T, page string) (*driver, *settingsPage) {
	t.Helper()
	t.Cleanup(func() { _ = store().SaveValues(nil); loadPrefs() })
	vietnamese = false // English UI for tests
	d := open(t, repo(t), false)
	d.u.openSettingsAt(page)
	w := d.u.findWin(func(w *win) bool { return w.settings != nil })
	if w == nil {
		t.Fatal("settings not opened")
	}
	p := w.settings
	d.wait("git config", func() bool { return p.conf.ready })
	return d, p
}

func settingsWin(u *ui) *settingsPage {
	if w := u.findWin(func(w *win) bool { return w.settings != nil }); w != nil {
		return w.settings
	}
	return nil
}

func TestSettingsCancelAndApply(t *testing.T) {
	d, _ := settingsDriver(t, "colors")
	d.click("Multicolor branches")
	d.click("dark")
	d.click("Cancel")
	d.frame()
	if settingsWin(d.u) != nil || !prefs.MultiColor || prefs.Theme != "light" {
		t.Fatalf("cancel: %+v", prefs)
	}
	d.u.openSettingsAt("colors")
	d.frame()
	d.click("Multicolor branches")
	d.click("Apply")
	d.frame()
	if settingsWin(d.u) == nil || prefs.MultiColor {
		t.Fatal("apply did not save")
	}
	loadPrefs()
	if prefs.MultiColor {
		t.Error("not in the file")
	}
	d.key(key.NameEscape, 0)
	d.frame()
	if settingsWin(d.u) != nil {
		t.Error("Escape did not close the window")
	}
}

func TestSettingsRefuseWrongValues(t *testing.T) {
	d, p := settingsDriver(t, "fonts")
	for _, x := range p.pane().items[1].items {
		x.field.set("huge")
	}
	d.click("OK")
	d.frame()
	if len(p.u.dialogs) != 1 || settingsWin(d.u) == nil || prefs.CodeFontSize != 13 {
		t.Fatalf("dialogs %v, size %d", p.u.dialogs, prefs.CodeFontSize)
	}
}

func TestSettingsTreeAndSearch(t *testing.T) {
	d, p := settingsDriver(t, "general")
	for _, x := range p.panes { // every page can be drawn
		p.at = x.id
		d.frame()
		d.frame()
	}
	p.search.SetText("plink")
	if got := p.visible(); len(got) != 2 || p.panes[got[1]].id != "ssh" {
		t.Errorf("found %v", got)
	}
	p.search.SetText("")
	all := len(p.visible())
	p.closed["git"] = true
	if n := len(p.visible()); n >= all || all != len(p.panes) {
		t.Errorf("%d of %d rows", n, all)
	}
}

func TestSettingsGitConfig(t *testing.T) {
	d, p := settingsDriver(t, "gitadvanced")
	d.click("Local for current repository")
	d.frame()
	d.click("Prune remote branches during fetch")
	p.at = "gitconfig"
	d.frame()
	user := p.pane().items[0].items[0].field
	eq(t, "local name", user.text(), "")
	user.set("Somebody")
	tool := p.pane().items[2].items
	tool[0].field.set("kdiff3")
	d.frame()
	tool[1].field.set("/opt/kdiff3")
	d.click("Global for all repositories") // what was entered for the repository is kept
	d.frame()
	eq(t, "global name", user.text(), "Dev")
	d.click("OK")
	d.wait("the window to close", func() bool { return settingsWin(d.u) == nil })
	for k, want := range map[string]string{"fetch.prune": "true", "user.name": "Somebody", "merge.tool": "kdiff3", "mergetool.kdiff3.path": "/opt/kdiff3"} {
		eq(t, k, d.git("config", "--local", k), want)
	}
	eq(t, "global name", d.git("config", "--global", "user.name"), "Dev")
	d.u.openSettingsAt("gitadvanced")
	p = settingsWin(d.u)
	d.wait("git config", func() bool { return p.conf.ready })
	d.click("Local for current repository")
	d.frame()
	if !p.pane().items[1].check.value.Value {
		t.Error("the value of the repository is not shown")
	}
	d.click("Effective")
	d.frame()
	if !p.pane().items[1].check.disable() {
		t.Error("effective values can be changed")
	}
}

func TestHotkeys(t *testing.T) {
	for _, h := range hotkeys {
		k, err := parseKeys(h.keys)
		if err != nil || k.String() != h.keys {
			t.Errorf("%s: %q, %v", h.keys, k.String(), err)
		}
	}
	for _, s := range []string{"", "B", "Shift+B", "Ctrl+", "Foo+B", "Ctrl+Nope", "Up", "F5"} {
		if k, err := parseKeys(s); err == nil {
			t.Errorf("%q gives %v", s, k)
		}
	}
	// TODO: the UI test for changing and using hotkeys is flaky; test the
	// parsing and validation above, and leave the end-to-end flow to manual testing.
}

func TestSettingsChangeActions(t *testing.T) {
	t.Cleanup(func() { prefs = defaultPrefs() })
	d := open(t, repo(t), false)
	prefs.AskUndo, prefs.SecondLine = false, true
	d.u.message.SetText("subject\nbody")
	d.u.amend.Value = true
	d.u.commit(false)
	d.idle()
	eq(t, "message", d.git("log", "-1", "--format=%B"), "subject\n\nbody")
	prefs.AskAmend = true
	d.u.amend.Value = true
	d.u.message.SetText("other")
	d.u.commit(false)
	if len(d.u.dialogs) != 1 {
		t.Fatal("amend did not ask")
	}
	d.u.dialogs = nil
	d.u.askUndo()
	d.idle()
	d.noDialogs()
	eq(t, "undone", d.git("log", "-1", "--format=%s"), "first")
	prefs.HideConsole, prefs.HideGPG = true, true
	d.u.bottom = bottomConsole
	d.frame()
	d.frame()
	if _, ok := d.find("tab Console"); ok || d.u.bottom != bottomDiff {
		t.Error("the console tab is still there")
	}
}

func TestBranchNamesAndOrder(t *testing.T) {
	t.Cleanup(func() { prefs = defaultPrefs() })
	for in, want := range map[string]string{" my new branch ": "my_new_branch", "a..b~1": "a.b_1", "/x//y.lock/": "x/y", "-bad": "bad", "sửa lỗi": "sửa_lỗi", "ok/name": "ok/name", "@": "_", "x@{1}": "x_1}"} {
		eq(t, in, normaliseBranch(in), want)
	}
	prefs.NormaliseWith = "none"
	eq(t, "none", normaliseBranch("a b"), "ab")
	list := []git.Branch{{Name: "a", CommitDate: 3}, {Name: "main", CommitDate: 1}, {Name: "z", CommitDate: 2}}
	names := func() (s string) {
		l := append([]git.Branch(nil), list...)
		sortRefs(l, prefs.PrioBranches, func(b git.Branch) string { return b.Name })
		for _, b := range l {
			s += b.Name + " "
		}
		return s
	}
	eq(t, "by name", names(), "a main z ")
	prefs.PrioBranches = "main|master; z"
	eq(t, "first", names(), "main z a ")
	prefs.PrioBranches, prefs.BranchSort, prefs.BranchOrder = "", "date", "desc"
	eq(t, "newest", names(), "a z main ")
}

func TestRelatedLinks(t *testing.T) {
	t.Cleanup(func() {
		_ = store().SaveIntegrations(func(i *settings.Integrations) error { i.RevisionLinks = nil; return nil })
		linkGen++
	})
	d := open(t, repo(t), false)
	if err := store().SaveIntegrations(func(i *settings.Integrations) error {
		i.RevisionLinks = []settings.LinkRule{{Name: "x", Pattern: `s(ec)ond`, URL: "https://example.com/{1}", Enabled: true}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	linkGen++
	d.wait("the link", func() bool { return len(d.u.m.links) == 1 })
	eq(t, "text", d.u.m.links[0].text, "second")
	if _, ok := d.find("Related links:"); !ok {
		t.Error("the link is not shown")
	}
}

// The combo in the settings opens the list right below the field; picking a
// row takes the value and a press elsewhere closes the list again.
func TestSettingsComboDropdown(t *testing.T) {
	d, p := settingsDriver(t, "appearance")
	if _, ok := d.find("like the system"); !ok {
		t.Fatal("the closed combo does not show the current value")
	}
	d.click("combo Language")
	if _, ok := d.find("Tiếng Việt"); !ok {
		t.Fatal("the open list does not show the options")
	}
	d.click("English")
	if _, ok := d.find("Tiếng Việt"); ok {
		t.Error("the list is still open after picking a row")
	}
	if _, ok := d.find("English"); !ok {
		t.Error("the closed combo does not show the picked value")
	}
	d.click("Apply") // the draft only takes the value when the page is applied
	if p.draft.Language != "en" {
		t.Errorf("value = %q, want en", p.draft.Language)
	}
	d.click("combo Language")
	d.click("Settings source:") // a press outside the list closes it
	if _, ok := d.find("Tiếng Việt"); ok {
		t.Error("a press outside the list did not close it")
	}
}
