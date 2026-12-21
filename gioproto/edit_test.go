package main

import (
	"context"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"consen-scribble/internal/git"
)

func read(t *testing.T, dir, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// index is the staged content of a file, byte for byte.
func index(t *testing.T, r *git.Runner, name string) string {
	t.Helper()
	b, err := r.Run(context.Background(), nil, "show", ":"+name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// merged is the expected file after applying only the selected changes of d
// to the old side.
func merged(old string, d *git.FileDiff, sel map[lineRef]bool, eol string) string {
	lines := strings.SplitAfter(old, "\n")
	var b strings.Builder
	next := 1 // old line to copy next
	copyTo := func(n int) {
		for ; next < n; next++ {
			b.WriteString(lines[next-1])
		}
	}
	for hi, h := range d.Hunks {
		for li, l := range h.Lines {
			on := sel[lineRef{hi, li}]
			switch l.Kind {
			case git.LineContext:
				copyTo(l.OldLine + 1)
			case git.LineDelete:
				copyTo(l.OldLine)
				if on {
					next++
				} else {
					copyTo(l.OldLine + 1)
				}
			case git.LineAdd:
				if on {
					b.WriteString(l.Text + eol)
				}
			}
		}
	}
	copyTo(len(lines) + 1)
	return b.String()
}

// Random edits, random selections: staging, unstaging and discarding the
// selected lines must give exactly the expected file.
func TestLinePatchRandom(t *testing.T) {
	for _, eol := range []string{"\n", "\r\n"} {
		t.Run(fmt.Sprintf("%q", eol), func(t *testing.T) {
			t.Parallel()
			ctx, dir := context.Background(), t.TempDir()
			gitRun(t, dir, "init", "-q")
			r := &git.Runner{Dir: dir}
			rnd := rand.New(rand.NewSource(7))
			for n := range 12 {
				var old, cur strings.Builder
				for i := range 60 {
					l := fmt.Sprintf("line %d%s", i, eol)
					old.WriteString(l)
					switch rnd.Intn(6) {
					case 0:
					case 1:
						cur.WriteString(fmt.Sprintf("new %d%s", i, eol))
					case 2:
						cur.WriteString(l + fmt.Sprintf("added %d%s", i, eol))
					default:
						cur.WriteString(l)
					}
				}
				write(t, dir, "f.txt", old.String())
				gitRun(t, dir, "add", "f.txt")
				write(t, dir, "f.txt", cur.String())
				d, err := r.WorkingDiff(ctx, "f.txt", false)
				if err != nil {
					t.Fatal(err)
				}
				sel, rest := map[lineRef]bool{}, map[lineRef]bool{}
				for hi, h := range d.Hunks {
					for li := range h.Lines {
						if rnd.Intn(2) == 0 {
							sel[lineRef{hi, li}] = true
						} else {
							rest[lineRef{hi, li}] = true
						}
					}
				}
				apply := func(reverse, cached bool) {
					p, err := linePatch(&d, sel, reverse)
					if err != nil {
						t.Fatal(err)
					}
					if err := r.ApplyPatch(ctx, p, cached, reverse); err != nil {
						t.Fatalf("round %d: %v\n%s", n, err, p)
					}
				}
				apply(false, true)
				if got, want := index(t, r, "f.txt"), merged(old.String(), &d, sel, eol); got != want {
					t.Fatalf("round %d, stage: got\n%q\nwant\n%q", n, got, want)
				}
				gitRun(t, dir, "add", "f.txt")
				apply(true, true)
				if got, want := index(t, r, "f.txt"), merged(old.String(), &d, rest, eol); got != want {
					t.Fatalf("round %d, unstage: got\n%q\nwant\n%q", n, got, want)
				}
				apply(true, false)
				if got, want := read(t, dir, "f.txt"), merged(old.String(), &d, rest, eol); got != want {
					t.Fatalf("round %d, discard: got\n%q\nwant\n%q", n, got, want)
				}
			}
		})
	}
}

// Part of a new file can be staged; part of a deleted one too.
func TestLinePatchNewAndDeletedFile(t *testing.T) {
	ctx, dir := context.Background(), t.TempDir()
	gitRun(t, dir, "init", "-q")
	write(t, dir, "old.txt", "a\nb\nc\n")
	gitRun(t, dir, "add", ".")
	gitRun(t, dir, "commit", "-qm", "x")
	r := &git.Runner{Dir: dir}
	write(t, dir, "new.txt", "1\n2\n3\n")
	os.Remove(filepath.Join(dir, "old.txt"))
	for _, c := range []struct{ file, want string }{{"new.txt", "2\n"}, {"old.txt", "a\nc\n"}} {
		d, err := r.WorkingDiff(ctx, c.file, false)
		if err != nil {
			t.Fatal(err)
		}
		p, err := linePatch(&d, map[lineRef]bool{{0, 1}: true}, false)
		if err != nil {
			t.Fatal(err)
		}
		if err := r.ApplyPatch(ctx, p, true, false); err != nil {
			t.Fatalf("%v\n%s", err, p)
		}
		eq(t, c.file, index(t, r, c.file), c.want)
	}
}

func TestStageLinesInUI(t *testing.T) {
	d := start(t)
	write(t, d.dir, "a.txt", "one\ntwo\nthree\nfour\n")
	d.u.m.refresh()
	d.u.showCommitTab()
	d.wait("the change", func() bool { return len(d.u.m.changes(false)) == 1 })
	d.click("a.txt")
	d.wait("the diff", func() bool { return d.u.m.work != nil })
	for i, r := range d.u.m.work.rows {
		if r.line != nil && r.line.Text == "three" {
			d.topUI().work.from, d.topUI().work.to = i, i
		}
	}
	cu := d.topUI() // the commit view is in a window of its own
	cu.openMenu(cu.lineItems()...)
	d.click("Stage lines")
	d.idle()
	d.noDialogs()
	eq(t, "index", d.git("show", ":a.txt"), "one\ntwo\nthree")

	d.wait("the new diff", func() bool { return d.u.m.work != nil && d.u.m.op == nil })
	cu.work.from, cu.work.to = len(d.u.m.work.rows)-1, len(d.u.m.work.rows)-1
	cu.openMenu(cu.lineItems()...)
	d.click("Discard lines…")
	if len(d.dialogs()) != 1 {
		t.Fatal("discard must ask")
	}
	d.click("Discard")
	d.idle()
	eq(t, "file", read(t, d.dir, "a.txt"), "one\ntwo\nthree\n")
}

// conflict leaves a merge with one conflict in a.txt.
func conflict(t *testing.T) *driver {
	d := start(t)
	d.git("switch", "-qc", "side", "HEAD~1")
	write(t, d.dir, "a.txt", "one\nside\n")
	d.git("commit", "-qam", "side change")
	d.git("switch", "-q", "main")
	d.u.m.run("Merge", func(ctx context.Context, _ func(string)) (git.OpResult, error) {
		return d.u.m.git.Merge(ctx, git.MergeOptions{Branch: "side"})
	}, nil)
	d.wait("the conflict", func() bool { return len(d.u.dialogs) == 1 && len(d.u.m.status.Conflicts) == 1 })
	d.u.dialogs = nil
	return d
}

func TestMergeEditor(t *testing.T) {
	d := conflict(t)
	d.u.openMerge("a.txt")
	d.wait("the merge editor", func() bool { p, _ := d.topPage(); m, ok := p.(*mergePage); return ok && m.doc != nil })
	d.click("Incoming + current")
	d.click("Save and mark resolved")
	d.idle()
	d.noDialogs()
	eq(t, "result", read(t, d.dir, "a.txt"), "one\nside\ntwo\n")
	if top, _ := d.topPage(); top != nil || len(d.u.m.status.Conflicts) != 0 {
		t.Errorf("page %v, conflicts %v", top, d.u.m.status.Conflicts)
	}
	d.click("Continue")
	d.idle()
	d.noDialogs()
	eq(t, "parents", fmt.Sprint(len(strings.Fields(d.git("log", "-1", "--format=%P")))), "2")
}

func TestMergeEditorAsksBeforeLosingChoices(t *testing.T) {
	d := conflict(t)
	d.u.openMerge("a.txt")
	d.wait("the merge editor", func() bool { p, _ := d.topPage(); m, ok := p.(*mergePage); return ok && m.doc != nil })
	d.click("Current")
	d.closeTop()
	d.frame()
	if len(d.dialogs()) != 1 {
		t.Fatal("closing must ask")
	}
	d.click("Close without saving")
	d.frame()
	if top, _ := d.topPage(); top != nil {
		t.Error("the editor is still open")
	}
}

func TestStagingMarkersAsks(t *testing.T) {
	d := conflict(t)
	d.u.moveAll(false)
	if len(d.u.dialogs) != 1 || !strings.Contains(d.u.dialogs[0].text, "a.txt") {
		t.Fatalf("dialogs = %v", d.dialogTexts())
	}
}

func TestInteractiveRebase(t *testing.T) {
	d := open(t, repo(t), true)
	for _, s := range []string{"third", "fourth", "fifth"} {
		write(t, d.dir, s, s)
		d.git("add", ".")
		d.git("commit", "-qm", s)
	}
	d.u.m.refresh()
	d.wait("the commits", func() bool { return len(d.u.m.rows) == 5 && !d.u.m.loading })
	i := d.u.m.find(d.git("rev-parse", ":/third"))
	d.u.openRebase(d.u.m.rows[i].Commit)
	var p *rebasePage
	d.wait("the todo list", func() bool {
		top, _ := d.topPage()
		p, _ = top.(*rebasePage)
		return p != nil && p.loaded
	})
	if len(p.items) != 3 {
		t.Fatalf("items = %+v", p.items)
	}
	// fifth first, third reworded, fourth dropped
	p.sel = 2
	d.click("▲")
	d.click("▲")
	p.sel = 1
	d.click("reword")
	p.sel = 2
	d.click("drop")
	d.click("Start rebase")
	d.wait("the message dialog", func() bool { return len(d.u.dialogs) == 1 })
	eq(t, "message", strings.TrimSpace(d.u.dialogs[0].value(0)), "third")
	d.u.dialogs[0].fields[0].editor.SetText("renamed")
	d.click("Use this message")
	d.idle()
	d.noDialogs()
	eq(t, "history", d.git("log", "--format=%s"), "renamed\nfifth\nsecond\nfirst")
}

func TestReword(t *testing.T) {
	d := start(t)
	d.u.askReword(d.git("rev-parse", "HEAD~1"))
	d.wait("the dialog", func() bool { return len(d.u.dialogs) == 1 })
	d.u.dialogs[0].fields[0].editor.SetText("new first\n\nwith a body")
	d.click("Reword")
	d.idle()
	d.noDialogs()
	eq(t, "history", d.git("log", "--format=%s"), "second\nnew first")
}
