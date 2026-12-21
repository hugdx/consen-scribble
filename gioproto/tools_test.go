package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/io/pointer"

	"consen-scribble/internal/git"
)

// table waits for the table page on top to be loaded.
func (d *driver) table() *tablePage {
	d.t.Helper()
	var p *tablePage
	d.wait("the page", func() bool {
		if len(d.u.pages) == 0 {
			return false
		}
		p, _ = d.u.pages[len(d.u.pages)-1].(*tablePage)
		return p != nil && !p.loading && (p.detail == nil || len(p.rows) == 0 || p.doc != nil || p.docErr != nil)
	})
	if p.err != nil {
		d.t.Fatalf("%s: %v", p.name, p.err)
	}
	if p.docErr != nil {
		d.t.Fatalf("%s: detail: %v", p.name, p.docErr)
	}
	return p
}

// column is the text of column c of every row.
func (p *tablePage) column(c int) string {
	var out []string
	for _, r := range p.rows {
		out = append(out, r.cells[c])
	}
	return strings.Join(out, "|")
}

// Every page opens on a repository with branches, tags, a stash, a worktree
// and lost commits, and its menu can be drawn.
func TestToolPages(t *testing.T) {
	d := start(t)
	d.git("branch", "merged", "HEAD~1")
	d.git("tag", "v1")
	d.git("commit", "--allow-empty", "-qm", "lost")
	d.git("reset", "-q", "--hard", "HEAD~1")
	d.git("remote", "add", "origin", "https://example.com/x.git")
	d.git("worktree", "add", "-q", filepath.Join(t.TempDir(), "wt"), "merged")
	write(t, d.dir, "b.txt", "b\n")
	u := d.u
	for _, c := range []struct {
		name string
		open func()
		want string // text in some cell; "" = may be empty
	}{
		{"tree", func() { u.openTree("HEAD") }, "a.txt"},
		{"compare", func() { u.openCompare("HEAD~1", "HEAD") }, "a.txt"},
		{"reflog", u.openReflog, "HEAD@{0}"},
		{"authors", u.openAuthors, "Dev"},
		{"languages", u.openLanguages, ""},
		{"commands", u.openCommands, "git status"},
		{"remotes", u.openRemotes, "origin"},
		{"submodules", u.openSubmodules, ""},
		{"worktrees", u.openWorktrees, "merged"},
		{"flagged", u.openFlagged, ""},
		{"large", u.openLarge, ""},
		{"lost", u.openLost, ""},
		{"obsolete", u.openObsolete, ""},
		{"history", func() { u.openFileHistory("HEAD", "a.txt") }, "second"},
		{"blame", func() { u.openBlame("", "a.txt") }, "two"},
	} {
		c.open()
		p := d.table()
		all := ""
		for _, r := range p.rows {
			all += strings.Join(r.cells, "\t") + "\n"
		}
		if !strings.Contains(all, c.want) {
			t.Errorf("%s: %q not in\n%s", c.name, c.want, all)
		}
		if p.menu != nil && len(p.rows) > 0 {
			u.openMenu(p.menu(p.rows[0])...)
			d.frame()
			u.menu = nil
		}
		d.click("Close")
		if len(u.pages) != 0 {
			t.Fatalf("%s: not closed", c.name)
		}
		d.noDialogs()
	}
	var walk func(items []menuItem)
	walk = func(items []menuItem) { // every menu of the bar with its submenus
		u.openMenu(items...)
		d.frame()
		for _, it := range items {
			if it.sub != nil && !it.disabled {
				walk(it.sub())
			}
		}
	}
	for _, b := range u.barMenus() {
		walk(b.items())
	}
	walk(u.repoItems())
	walk(u.branchItems())
	u.commitMenu(u.m.rows[0].Commit)
	walk(u.menu.items)
	u.menu = nil
}

func TestFileHistoryFollowsRename(t *testing.T) {
	d := start(t)
	d.git("mv", "a.txt", "c.txt")
	d.git("commit", "-qm", "renamed")
	d.u.openFileHistory("HEAD", "c.txt")
	p := d.table()
	eq(t, "subjects", p.column(3), "renamed|second|first")
	p.choose(2)
	d.table()
	d.click("Close")

	d.u.m.refresh()
	d.u.goTo(d.git("rev-parse", "HEAD~2"))
	d.wait("the commit", func() bool { c := d.u.m.commit(); return c != nil && c.Subject == "first" })
}

// A commit on a page that is not loaded yet is found, also from a search.
func TestGoToLeavesSearch(t *testing.T) {
	d := start(t)
	d.u.search.SetText("second")
	d.u.m.search = "second"
	d.u.m.reloadLog(false)
	d.wait("the search", func() bool { return len(d.u.m.rows) == 1 })
	d.u.goTo(d.git("rev-parse", "HEAD~1"))
	d.wait("the commit", func() bool { c := d.u.m.commit(); return c != nil && c.Subject == "first" })
	eq(t, "search box", d.u.search.Text(), "")
}

func TestCheckoutRemoteBranchCreatesLocal(t *testing.T) {
	d := start(t)
	bare := t.TempDir()
	gitRun(t, bare, "init", "-q", "--bare")
	d.git("remote", "add", "origin", bare)
	d.git("push", "-q", "origin", "HEAD:topic")
	d.git("fetch", "-q")
	d.u.m.refresh()
	d.wait("the remote branch", func() bool { return len(d.u.m.refs.branches) == 2 })
	d.side("topic", pointer.ButtonPrimary)
	d.side("topic", pointer.ButtonPrimary)
	d.wait("the dialog", func() bool { return len(d.u.dialogs) == 1 })
	d.click("Checkout")
	d.idle()
	d.noDialogs()
	eq(t, "branch", d.git("branch", "--show-current"), "topic")
	eq(t, "upstream", d.git("rev-parse", "--abbrev-ref", "@{u}"), "origin/topic")
}

func TestCleanShowsThenDeletes(t *testing.T) {
	d := start(t)
	write(t, d.dir, "junk.txt", "x")
	d.u.askClean()
	d.click("Preview")
	d.wait("the list", func() bool { return len(d.u.dialogs) == 1 && strings.Contains(d.u.dialogs[0].text, "junk.txt") })
	if _, err := os.Stat(filepath.Join(d.dir, "junk.txt")); err != nil {
		t.Fatal("deleted before confirming")
	}
	d.click("Delete")
	d.idle()
	d.noDialogs()
	if _, err := os.Stat(filepath.Join(d.dir, "junk.txt")); err == nil {
		t.Error("still there")
	}
}

func TestEditGitignore(t *testing.T) {
	d := start(t)
	d.u.editRepoFile("gitignore", ".gitignore")
	d.wait("the editor", func() bool { return len(d.u.dialogs) == 1 })
	d.u.dialogs[0].fields[0].editor.SetText("*.log")
	d.click("Save")
	d.idle()
	d.noDialogs()
	eq(t, "file", read(t, d.dir, ".gitignore"), "*.log\n")
}

func TestUndoCommit(t *testing.T) {
	d := start(t)
	d.u.askUndo()
	d.click("Undo")
	d.idle()
	eq(t, "HEAD", d.git("log", "-1", "--format=%s"), "first")
	eq(t, "message", d.u.message.Text(), "second")
	eq(t, "staged", d.git("diff", "--cached", "--name-only"), "a.txt")
}

func TestBisect(t *testing.T) {
	d := start(t)
	d.git("commit", "--allow-empty", "-qm", "third")
	d.u.askBisect()
	d.u.dialogs[0].fields[1].editor.SetText("HEAD~2")
	d.click("Start")
	d.idle()
	if !d.u.m.status.Bisecting {
		t.Fatal("not bisecting")
	}
	d.u.dialogs = nil
	d.u.runSimple("reset", (&git.Runner{Dir: d.dir}).BisectReset)
	d.idle()
	if d.u.m.status.Bisecting {
		t.Fatal("still bisecting")
	}
}
