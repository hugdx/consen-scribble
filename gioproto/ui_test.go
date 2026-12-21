package main

import (
	"context"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"consen-scribble/internal/editor"
	"consen-scribble/internal/git"
)

// driver runs the real UI without a window: it lays out frames, finds texts
// through the accessibility tree and sends pointer and key events.
type driver struct {
	t      *testing.T
	u      *ui
	r      input.Router
	ops    op.Ops
	now    time.Duration
	dir    string
	posted chan func()
}

func TestMain(m *testing.M) {
	// git starts this program again as its editor.
	if editor.IsHelperInvocation(os.Args[1:]) {
		os.Exit(editor.RunHelper(os.Args[2:]))
	}
	// Keep the user's configuration out of the tests, and the tests out of it.
	dir, err := os.MkdirTemp("", "gioproto")
	if err != nil {
		panic(err)
	}
	cfg := filepath.Join(dir, "gitconfig")
	if err := os.WriteFile(cfg, []byte("[user]\n\tname = Dev\n\temail = dev@example.com\n[init]\n\tdefaultBranch = main\n[core]\n\tautocrlf = false\n"), 0o600); err != nil {
		panic(err)
	}
	for k, v := range map[string]string{"GIT_CONFIG_GLOBAL": cfg, "GIT_CONFIG_NOSYSTEM": "1", "APPDATA": dir, "XDG_CONFIG_HOME": dir, "HOME": dir} {
		os.Setenv(k, v)
	}
	git.HelperExe, _ = os.Executable()
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

func gitRun(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func write(t *testing.T, dir, name, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// start opens the UI on a repository with two commits.
func start(t *testing.T) *driver {
	t.Helper()
	t.Parallel()
	return open(t, repo(t), false)
}

// repo makes a repository with two commits.
func repo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	gitRun(t, dir, "init", "-q")
	write(t, dir, "a.txt", "one\n")
	gitRun(t, dir, "add", ".")
	gitRun(t, dir, "commit", "-qm", "first")
	write(t, dir, "a.txt", "one\ntwo\n")
	gitRun(t, dir, "commit", "-qam", "second")
	return dir
}

// open shows a repository. prompts lets git ask for messages; that uses global
// hooks, so such a test cannot be parallel.
func open(t *testing.T, dir string, prompts bool) *driver {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	d := &driver{t: t, dir: dir, u: newUI(ctx, func() {}, func(string) {}, false)}
	d.posted = make(chan func(), 16)
	d.u.post = func(f func()) { d.posted <- f }
	stop := func() {}
	if prompts {
		stop = startEditor(d.u, func(f func()) { d.posted <- f })
	}
	if err := d.u.open(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		stop()
		d.u.shutdown()
		cancel()
		time.Sleep(50 * time.Millisecond) // git children let go of the folder
	})
	d.wait("the first load", func() bool {
		return len(d.u.m.rows) > 0 && d.u.m.diff != nil && d.u.m.status.HeadHash != "" && len(d.u.m.refs.branches) > 0
	})
	return d
}

func (d *driver) frame() {
	d.now += 10 * time.Millisecond
	select {
	case f := <-d.posted:
		f()
	default:
	}
	if d.u.m != nil {
		d.u.m.apply()
	}
	d.ops.Reset()
	gtx := layout.Context{Ops: &d.ops, Source: d.r.Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(1280, 800)), Now: time.Unix(0, 0).Add(d.now)}
	d.u.layout(gtx)
	// The program shows the windows besides the main one as system windows.
	// Here they are drawn over the frame instead, so their buttons and dialogs
	// can be found and clicked like the rest.
	wins := slices.Clone(d.u.main().wins) // a window may close another one
	for _, w := range wins {
		if w.modal || w.closing {
			continue // screen draws the window that blocks the main one
		}
		d.u.window(gtx, windowSpec{title: w.title(), w: w.w, h: w.h, close: func() { d.u.next = func() { w.close() } }},
			func(gtx layout.Context) layout.Dimensions {
				w.u.screen(gtx, func(gtx layout.Context) { w.body(gtx) })
				return layout.Dimensions{Size: gtx.Constraints.Max}
			})
	}
	d.r.Frame(&d.ops)
}

func (d *driver) wait(what string, ok func() bool) {
	d.t.Helper()
	for end := time.Now().Add(15 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if d.frame(); ok() {
			d.frame()
			return
		}
	}
	d.t.Fatalf("timeout waiting for %s; note %q, dialogs %v", what, d.u.m.note, d.dialogTexts())
}

// idle waits for the running operation and the reload after it.
func (d *driver) idle() {
	d.t.Helper()
	gen := d.u.m.statusGen
	d.wait("the operation", func() bool { return d.u.m.op == nil && d.u.m.statusGen > gen && !d.u.m.loading })
	// The status and the refs are read in parallel with the log.
	for range 20 {
		time.Sleep(10 * time.Millisecond)
		d.frame()
	}
}

// dialogs are the open dialogs: those of the main window and of every window.
func (d *driver) dialogs() []*dialog {
	out := append([]*dialog{}, d.u.dialogs...)
	for _, w := range d.u.main().wins {
		out = append(out, w.u.dialogs...)
	}
	return out
}

func (d *driver) dialogTexts() (out []string) {
	for _, x := range d.dialogs() {
		out = append(out, x.title+": "+x.text+" "+x.err)
	}
	return out
}

// topPage returns the page shown now and the ui that holds it: the main window,
// or the window that was opened last.
func (d *driver) topPage() (page, *ui) {
	if n := len(d.u.pages); n > 0 {
		return d.u.pages[n-1], d.u
	}
	ws := d.u.main().wins
	for i := len(ws) - 1; i >= 0; i-- {
		if n := len(ws[i].u.pages); n > 0 {
			return ws[i].u.pages[n-1], ws[i].u
		}
	}
	return nil, nil
}

// topUI is the ui of the window that shows the top page: the main window when
// no screen is open.
func (d *driver) topUI() *ui {
	if _, cu := d.topPage(); cu != nil {
		return cu
	}
	return d.u
}

// closeTop closes what is on top, the way the close button does.
func (d *driver) closeTop() {
	d.t.Helper()
	p, cu := d.topPage()
	if p == nil {
		return
	}
	if p.mayClose() {
		cu.closePage(p)
	}
}

func (d *driver) find(label string) (f32.Point, bool) {
	var at f32.Point
	found := false
	for _, n := range d.r.AppendSemantics(nil) {
		if n.Desc.Label == label { // the last one is on top
			// Only the top left corner is exact: the size is the room the text had.
			b := n.Desc.Bounds
			at, found = f32.Pt(float32(b.Min.X+4), float32(b.Min.Y+6)), true
		}
	}
	return at, found
}

func (d *driver) press(label string, b pointer.Buttons, mods key.Modifiers) {
	d.t.Helper()
	d.frame()
	at, ok := d.find(label)
	if !ok {
		d.t.Fatalf("no text %q in the window", label)
	}
	e := pointer.Event{Source: pointer.Mouse, Position: at, Time: d.now, Modifiers: mods}
	e.Kind = pointer.Move
	d.r.Queue(e)
	d.frame()
	e.Kind, e.Buttons = pointer.Press, b
	d.r.Queue(e)
	d.frame()
	e.Kind, e.Buttons = pointer.Release, 0
	d.r.Queue(e)
	d.frame()
	d.frame()
}

func (d *driver) click(label string) { d.t.Helper(); d.press(label, pointer.ButtonPrimary, 0) }
func (d *driver) menu(label string)  { d.t.Helper(); d.press(label, pointer.ButtonSecondary, 0) }

// typeText sends text to the focused editor.
func (d *driver) typeText(s string) {
	d.frame()
	d.r.Queue(key.EditEvent{Text: s})
	d.frame()
}

func (d *driver) key(name key.Name, mods key.Modifiers) {
	d.frame() // handlers of a new dialog are known after one frame
	d.r.Queue(key.Event{Name: name, Modifiers: mods, State: key.Press}, key.Event{Name: name, Modifiers: mods, State: key.Release})
	d.frame()
	d.frame()
}

func (d *driver) git(args ...string) string { d.t.Helper(); return gitRun(d.t, d.dir, args...) }

func (d *driver) noDialogs() {
	d.t.Helper()
	if x := d.dialogTexts(); len(x) > 0 {
		d.t.Fatalf("unexpected dialog: %v", x)
	}
}

// dialog returns the only open dialog, wherever it is.
func (d *driver) dialog() *dialog {
	d.t.Helper()
	if x := d.dialogs(); len(x) == 1 {
		return x[0]
	}
	d.t.Fatalf("dialogs: %v", d.dialogTexts())
	return nil
}

func eq(t *testing.T, what, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %q, want %q", what, got, want)
	}
}

func TestStageAndCommit(t *testing.T) {
	d := start(t)
	write(t, d.dir, "a.txt", "changed\n")
	write(t, d.dir, "b.txt", "new\n")
	d.u.m.refresh()
	d.u.showCommitTab()
	d.wait("the changes", func() bool { return len(d.u.m.changes(false)) == 2 })

	d.click("b.txt")
	d.wait("the diff", func() bool { return d.u.m.work != nil })
	d.click("Stage")
	d.idle()
	eq(t, "staged", d.git("diff", "--cached", "--name-only"), "b.txt")

	d.u.message.SetText("")
	d.frame()
	at, _ := d.find("Enter commit message")
	d.r.Queue(pointer.Event{Source: pointer.Mouse, Kind: pointer.Press, Buttons: pointer.ButtonPrimary, Position: at},
		pointer.Event{Source: pointer.Mouse, Kind: pointer.Release, Position: at})
	d.frame()
	d.typeText("Thêm tệp mới")
	d.key(key.NameReturn, key.ModShortcut)
	d.idle()
	d.noDialogs()
	eq(t, "subject", d.git("log", "-1", "--format=%s"), "Thêm tệp mới")
	eq(t, "committed files", d.git("show", "--name-only", "--format="), "b.txt")
	eq(t, "message box", d.u.message.Text(), "")
	eq(t, "first row", d.u.m.rows[0].Commit.Subject, "Thêm tệp mới")
	eq(t, "still changed", d.git("status", "--porcelain"), "M a.txt")
}

func TestCommitNeedsMessageAndStagedFiles(t *testing.T) {
	d := start(t)
	head := d.git("rev-parse", "HEAD")
	d.u.commit(false)
	if len(d.u.dialogs) != 1 {
		t.Fatal("no message: want an error")
	}
	d.key(key.NameEscape, 0)
	d.noDialogs()
	d.u.message.SetText("x")
	d.u.commit(false)
	if len(d.u.dialogs) != 1 {
		t.Fatal("nothing staged: want an error")
	}
	eq(t, "HEAD", d.git("rev-parse", "HEAD"), head)
}

func TestDiscardAsksFirst(t *testing.T) {
	d := start(t)
	write(t, d.dir, "a.txt", "changed\n")
	d.u.m.refresh()
	d.u.showCommitTab()
	d.wait("the change", func() bool { return len(d.u.m.changes(false)) == 1 })

	d.menu("a.txt")
	d.click("Reset file changes…")
	if len(d.dialogs()) != 1 {
		t.Fatal("discard must ask")
	}
	d.key(key.NameReturn, 0) // a stray Enter does nothing
	d.click("Cancel")
	d.noDialogs()
	eq(t, "after cancel", d.git("status", "--porcelain"), "M a.txt")

	d.menu("a.txt")
	d.click("Reset file changes…")
	d.click("Reset")
	d.idle()
	eq(t, "after discard", d.git("status", "--porcelain"), "")
}

func TestBranchFromMenuAndCheckout(t *testing.T) {
	d := start(t)
	d.menu("first")
	d.click("Create branch here…")
	d.typeText("topic")
	d.key(key.NameReturn, 0)
	d.idle()
	d.noDialogs()
	eq(t, "branch", d.git("branch", "--show-current"), "topic")
	eq(t, "start", d.git("log", "-1", "--format=%s"), "first")

	// A double click in the sidebar checks out.
	d.side("main", pointer.ButtonPrimary)
	d.side("main", pointer.ButtonPrimary)
	d.idle()
	eq(t, "after double click", d.git("branch", "--show-current"), "main")
}

// side presses the sidebar row with the given text.
func (d *driver) side(label string, b pointer.Buttons) {
	d.t.Helper()
	top, ok := d.find("Branches")
	if !ok {
		d.t.Fatal("no sidebar")
	}
	for i, it := range d.u.sideItems() {
		if it.label == label {
			e := pointer.Event{Source: pointer.Mouse, Kind: pointer.Press, Buttons: b, Position: f32.Pt(100, top.Y+float32(i*d.u.sidebar.rowPx)), Time: d.now}
			d.r.Queue(e)
			e.Kind, e.Buttons = pointer.Release, 0
			d.r.Queue(e)
			d.frame()
			d.frame()
			return
		}
	}
	d.t.Fatalf("no sidebar row %q", label)
}

func TestResetHardAsks(t *testing.T) {
	d := start(t)
	head := d.git("rev-parse", "HEAD")
	d.menu("first")
	d.click("Reset current branch to here…")
	d.click("Hard: reset working directory and index (discard ALL local changes, even uncommitted changes)")
	d.click("OK")
	eq(t, "before confirming", d.git("rev-parse", "HEAD"), head)
	d.click("Reset hard")
	d.idle()
	eq(t, "after", d.git("log", "-1", "--format=%s"), "first")
}

func TestPushNewBranchAndForce(t *testing.T) {
	d := start(t)
	bare := t.TempDir()
	gitRun(t, bare, "init", "-q", "--bare")
	d.git("remote", "add", "origin", bare)
	d.u.m.refresh()
	d.wait("the remote", func() bool { return len(d.u.m.refs.remotes) == 1 })
	d.u.push()
	if len(d.u.dialogs) != 1 {
		t.Fatal("a branch without upstream must ask")
	}
	d.key(key.NameReturn, 0)
	d.idle()
	d.noDialogs()
	eq(t, "pushed", gitRun(t, bare, "rev-parse", "main"), d.git("rev-parse", "HEAD"))
	eq(t, "upstream", d.u.m.status.Upstream, "origin/main")

	d.git("commit", "--amend", "-qm", "rewritten")
	d.u.m.refresh()
	d.idleReload()
	d.u.push()
	d.wait("the rejection", func() bool { return len(d.u.dialogs) == 1 })
	d.key(key.NameEscape, 0)
	d.u.askPush()
	d.click("Show options")
	d.click("Force with lease")
	d.key(key.NameReturn, 0)
	d.click("Force push")
	d.idle()
	d.noDialogs()
	eq(t, "forced", gitRun(t, bare, "log", "-1", "--format=%s", "main"), "rewritten")
}

// idleReload waits for a refresh without operation.
func (d *driver) idleReload() {
	for range 40 {
		time.Sleep(10 * time.Millisecond)
		d.frame()
	}
}

func TestConflictThenAbort(t *testing.T) {
	d := start(t)
	d.git("switch", "-qc", "side", "HEAD~1")
	write(t, d.dir, "a.txt", "one\nside\n")
	d.git("commit", "-qam", "side change")
	d.git("switch", "-q", "main")
	d.u.m.refresh()
	d.idleReload()
	d.side("side", pointer.ButtonSecondary)
	d.click("Merge into main")
	d.wait("the conflict", func() bool { return len(d.u.dialogs) == 1 && len(d.u.m.status.Conflicts) == 1 })
	if !strings.Contains(d.u.dialogs[0].text, "a.txt") {
		t.Errorf("conflict text = %q", d.u.dialogs[0].text)
	}
	d.key(key.NameEscape, 0)
	if _, ok := d.find("Merge in progress"); !ok {
		t.Error("no banner for the merge")
	}
	d.click("Abort")
	d.press("Abort", pointer.ButtonPrimary, 0) // the dialog's button is on top
	d.idle()
	eq(t, "clean", d.git("status", "--porcelain"), "")
}

func TestStashRoundTrip(t *testing.T) {
	d := start(t)
	write(t, d.dir, "a.txt", "stashed\n")
	d.u.m.refresh()
	d.idleReload()
	d.u.askStash()
	d.typeText("work")
	d.key(key.NameReturn, 0)
	d.idle()
	eq(t, "clean after stash", d.git("status", "--porcelain"), "")
	if len(d.u.m.refs.stashes) != 1 {
		t.Fatalf("stashes = %v", d.u.m.refs.stashes)
	}
	d.u.collapsed["stashes"] = false
	d.frame()
	d.side("stash@{0}: "+d.u.m.refs.stashes[0].Message, pointer.ButtonSecondary)
	d.click("Pop")
	d.idle()
	d.noDialogs()
	eq(t, "restored", d.git("status", "--porcelain"), "M a.txt")
}

func TestSearch(t *testing.T) {
	d := start(t)
	d.u.search.SetText("second")
	d.u.m.search = ""
	d.frame()
	d.r.Source().Execute(key.FocusCmd{Tag: &d.u.search})
	d.frame()
	d.key(key.NameReturn, 0)
	d.r.Queue(key.EditEvent{Text: "\n"})
	d.wait("the result", func() bool { return len(d.u.m.rows) == 1 && !d.u.m.loading })
	eq(t, "match", d.u.m.rows[0].Commit.Subject, "second")
	d.u.search.SetText("")
	d.u.applySearch()
	d.wait("all commits", func() bool { return len(d.u.m.rows) == 2 })
}

func TestDiffSelection(t *testing.T) {
	d := start(t)
	p := &d.u.diff
	d.u.bottom = bottomDiff
	d.frame()
	h := d.u.m.diff.heads
	p.from, p.to = h+2, h+1
	eq(t, "selection", p.selection(), "one\ntwo\n")
}

// drag moves the pressed mouse from one point to another.
func (d *driver) drag(x0, y0, x1, y1 float32) {
	d.frame()
	e := pointer.Event{Source: pointer.Mouse, Kind: pointer.Press, Buttons: pointer.ButtonPrimary, Position: f32.Pt(x0, y0), Time: d.now}
	d.r.Queue(e)
	d.frame()
	for i := range 10 {
		e.Kind, e.Position = pointer.Move, f32.Pt(x0+(x1-x0)*float32(i+1)/10, y0+(y1-y0)*float32(i+1)/10)
		d.r.Queue(e)
		d.frame()
	}
	e.Kind, e.Buttons = pointer.Release, 0
	d.r.Queue(e)
	d.frame()
}

func TestTranslationsKeepPlaceholders(t *testing.T) {
	for en, v := range vi {
		for _, verb := range []string{"%s", "%d"} {
			if strings.Count(en, verb) != strings.Count(v, verb) {
				t.Errorf("%q -> %q: different %s", en, v, verb)
			}
		}
	}
}

// The files of a merge are listed against each parent.
func TestMergeShowsEveryParent(t *testing.T) {
	d := start(t)
	d.git("switch", "-qc", "side", "HEAD~1")
	write(t, d.dir, "side.txt", "side\n")
	d.git("add", ".")
	d.git("commit", "-qm", "side change")
	d.git("switch", "-q", "main")
	d.git("merge", "-q", "--no-edit", "side")
	head := d.git("rev-parse", "HEAD")
	d.u.m.refresh()
	d.wait("the merge", func() bool { return d.u.m.find(head) >= 0 })
	d.u.goTo(head)
	d.u.bottom = bottomDiff
	m := d.u.m
	d.wait("its files", func() bool { return m.detail != nil && m.detail.Hash == head && m.diff != nil })
	if len(m.files) != 2 || m.files[0].Path != "side.txt" || m.files[1].Path != "a.txt" {
		t.Fatalf("files = %+v", m.files)
	}
	d.click("(1) Diff with A " + shortHash(m.detail.Parents[1]) + ": side change") // a title: nothing happens
	d.click("a.txt")
	d.wait("the diff with the second parent", func() bool { return m.file == 1 && m.diff != nil })
	if n := len(m.diff.rows); m.diff.path != "a.txt" || m.diff.rows[n-1].line.Text != "two" {
		t.Errorf("diff of %s", m.diff.path)
	}
}
