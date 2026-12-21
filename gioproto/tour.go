package main

import (
	"image"
	"time"

	"gioui.org/layout"
)

// newTour shows one screen after the other, for screenshots.
func newTour(u *ui) *benchmark {
	b := &benchmark{u: u, pause: 3 * time.Second}
	m := u.m
	show := func(name string, open func()) {
		b.stages = append(b.stages, stage{name, 50 * time.Millisecond, func(_ layout.Context, n int) bool {
			if n == 0 {
				u.dialogs, u.pages, u.menu = nil, nil, nil
				open()
			}
			return n > 25
		}})
	}
	u.mouse = image.Pt(400, 200)
	show("browse", func() {})
	show("diff", func() { u.bottom = bottomDiff })
	show("tree", func() {
		u.bottom = bottomTree
		u.showTree()
	})
	show("console", u.showTerm)
	show("menu", func() {
		u.bottom = bottomCommit
		u.openMenu(u.commandsMenu()...)
		u.menu.at = image.Pt(380, 40)
	})
	show("gridmenu", func() { u.commitMenu(m.rows[max(m.grid().head, 0)].Commit) })
	show("push", u.askPush)
	show("pull", u.askPullDialog)
	show("checkout", func() { u.askCheckout("") })
	show("branch", func() { u.askBranch("") })
	show("tag", func() { u.askTag(m.status.HeadHash) })
	show("merge", func() { u.askMerge("") })
	show("rebase", func() { u.askRebase("") })
	show("reset", func() { u.askReset(m.rows[max(m.grid().head, 0)].Commit) })
	show("clone", u.askClone)
	show("settings", u.openSettings)
	show("stash", u.openStashes)
	show("commit", func() {
		u.showCommitTab()
		if f := m.changes(false); len(f) > 0 {
			p := f[len(f)-1].Path
			u.sides[0].sel[p] = true
			m.openWork(p, false)
		}
	})
	show("conflict", func() {
		if len(m.status.Conflicts) > 0 {
			u.openMerge(m.status.Conflicts[0].Path)
		}
	})
	show("vietnamese", func() { u.tab = tabHistory; vietnamese = true; u.askPush() })
	show("dark", func() { vietnamese = false; applyTheme("dark"); u.applyPalette() })
	return b
}
