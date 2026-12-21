package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"consen-scribble/internal/cmdlog"
	"consen-scribble/internal/git"
)

// rowsOf turns a list into table rows.
func rowsOf[T any](list []T, err error, cells func(T) []string) ([]tableRow, error) {
	rows := make([]tableRow, len(list))
	for i, x := range list {
		rows[i] = tableRow{cells: cells(x), data: x}
	}
	return rows, err
}

func yes(b bool) string {
	if b {
		return "✓"
	}
	return ""
}

func sizeText(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}

func (u *ui) askUndo() {
	m := u.m
	undo := func() {
		var msg string
		m.run(tr("Undo"), simple(func(ctx context.Context) (err error) { msg, err = m.git.UndoLastCommit(ctx); return err }), func() {
			if u.message.Len() == 0 {
				u.message.SetText(strings.TrimSpace(msg))
			}
			u.showCommitTab()
		})
	}
	if !prefs.AskUndo {
		undo()
		return
	}
	u.openDialog(&dialog{title: tr("Undo the last commit…"), text: tr("The commit is removed. Its changes stay staged."), ok: tr("Undo"), do: func(*dialog) bool { undo(); return true }})
}

func (u *ui) askCompare() {
	u.openDialog(&dialog{title: tr("Compare…"), ok: tr("Show"), fields: []*dialogField{newField(tr("From (branch, tag or commit)"), "HEAD"), newField(tr("To (empty: working directory)"), "")},
		do: func(d *dialog) bool {
			from := strings.TrimSpace(d.value(0))
			if from == "" {
				return false
			}
			u.openCompare(from, strings.TrimSpace(d.value(1)))
			return true
		}})
}

func (u *ui) openReflog() {
	u.openPageWin(pageWinW, pageWinH, func(u *ui) page {
		m := u.m
		p := u.newTable("Reflog", []tableCol{{title: "Entry", width: 100}, {title: "Commit", width: 80}, {title: "Date", width: 130}, {title: "Action", width: 320}, {title: "Subject"}},
			func(ctx context.Context) ([]tableRow, error) {
				list, err := m.git.Reflog(ctx, "HEAD", 0, 1000)
				return rowsOf(list, err, func(e git.ReflogEntry) []string {
					return []string{e.Selector, e.ShortHash, shortDate(e.Time), e.Action, e.Subject}
				})
			})
		p.menu = func(r tableRow) []menuItem {
			e, busy := r.data.(git.ReflogEntry), m.op != nil
			return []menuItem{
				{label: tr("Show in the history"), do: func() { u.goTo(e.Hash) }},
				{label: tr("Compare with the working directory"), do: func() { u.openCompare(e.Hash, "") }},
				{label: tr("Create branch here…"), disabled: busy, do: func() { u.askBranch(e.Hash) }},
				{label: tr("Copy hash"), do: func() { u.clip = e.Hash }},
			}
		}
		return p
	})
}

func (u *ui) openAuthors() {
	u.openPageWin(pageWinW, pageWinH, func(u *ui) page {
		m := u.m
		p := u.newTable(tr("Commits per author"), []tableCol{{title: "Commits", width: 90}, {title: "Share", width: 80}, {title: "Author", width: 220}, {title: "Email"}},
			func(ctx context.Context) ([]tableRow, error) {
				list, err := m.git.AuthorStats(ctx, true, false)
				total := 0
				for _, a := range list {
					total += a.Commits
				}
				return rowsOf(list, err, func(a git.AuthorCount) []string {
					return []string{strconv.Itoa(a.Commits), fmt.Sprintf("%.1f%%", 100*float64(a.Commits)/float64(max(total, 1))), a.Name, a.Email}
				})
			})
		p.static = true
		return p
	})
}

func (u *ui) openLanguages() {
	u.openPageWin(pageWinW, pageWinH, func(u *ui) page {
		m := u.m
		p := u.newTable(tr("Lines per language"), []tableCol{{title: "Language", width: 220}, {title: "Files", width: 100}, {title: "Lines", width: 120}, {title: "Of which tests"}},
			func(ctx context.Context) ([]tableRow, error) {
				list, err := m.git.LinesByLanguage(ctx, git.LinesOptions{})
				return rowsOf(list, err, func(l git.LanguageLines) []string {
					return []string{l.Language, strconv.Itoa(l.Files), strconv.FormatInt(l.Lines, 10), strconv.FormatInt(l.TestLines, 10)}
				})
			})
		p.static = true
		return p
	})
}

func (u *ui) askReleaseNotes() {
	m := u.m
	m.async(func(ctx context.Context) func() {
		tag, _ := m.git.LatestTag(ctx) // none is fine: all commits
		return func() {
			u.openDialog(&dialog{title: tr("Release notes…"), ok: tr("Show"), fields: []*dialogField{newField(tr("From (tag or commit, empty: the beginning)"), tag), newField(tr("To"), "HEAD")},
				checks: []*dialogCheck{newCheck(tr("Without merge commits"), true)},
				do: func(d *dialog) bool {
					from, to, noMerges := strings.TrimSpace(d.value(0)), strings.TrimSpace(d.value(1)), d.on(0)
					u.openText(tr("Release notes"), "notes.md", func(ctx context.Context) (string, error) {
						res, err := m.git.ReleaseNotes(ctx, from, to, noMerges)
						var b strings.Builder
						for _, l := range res.Lines {
							fmt.Fprintf(&b, "- %s (%s, %s)\n", l.Subject, l.ShortHash, l.Author)
						}
						return b.String(), err
					})
					return true
				}})
		}
	})
}

func (u *ui) openCommands() {
	u.openPageWin(pageWinWideW, pageWinH, func(u *ui) page {
		p := u.newTable(tr("Git commands run so far"), []tableCol{{title: "Time", width: 80}, {title: "ms", width: 70}, {title: "Exit", width: 50}, {title: "Command", mono: true}},
			func(context.Context) ([]tableRow, error) {
				list := cmdlog.Since(0).Entries
				rows := make([]tableRow, 0, len(list))
				for i := len(list) - 1; i >= 0; i-- {
					e := list[i]
					r := tableRow{cells: []string{time.UnixMilli(e.Started).Format("15:04:05"), strconv.FormatInt(e.Duration, 10), strconv.Itoa(e.ExitCode), git.RedactURL("git " + strings.Join(e.Args, " "))}, data: e}
					if e.ExitCode != 0 {
						r.fg = &colError
					}
					rows = append(rows, r)
				}
				return rows, nil
			})
		p.detail = func(_ context.Context, r tableRow) (*diffDoc, error) {
			e := r.data.(cmdlog.Entry)
			return newTextDoc("", git.RedactURL("git "+strings.Join(e.Args, " ")+"\n\n"+e.Output), false), nil
		}
		p.menu = func(r tableRow) []menuItem {
			return []menuItem{{label: tr("Copy"), do: func() { u.clip = r.cells[3] }}}
		}
		return p
	})
}

// ---------- remotes, submodules, worktrees ----------

func (u *ui) askRemote(r *git.Remote) {
	m, title := u.m, tr("Add remote")
	d := &dialog{title: title, ok: tr("Save"), fields: []*dialogField{newField(tr("Name"), ""), newField("URL", ""), newField(tr("Push URL (optional)"), "")}}
	if r != nil {
		d.title = tr("Edit remote")
		d.fields[0], d.fields[1] = newField(tr("Name"), r.Name), newField("URL", r.FetchURL)
		if r.PushURLSet {
			d.fields[2] = newField(tr("Push URL (optional)"), r.PushURL)
		}
	}
	d.do = func(d *dialog) bool {
		name, url, push := strings.TrimSpace(d.value(0)), strings.TrimSpace(d.value(1)), strings.TrimSpace(d.value(2))
		if name == "" || url == "" {
			return false
		}
		u.runSimple(d.title, func(ctx context.Context) error {
			if r == nil {
				if err := m.git.AddRemote(ctx, name, url); err != nil {
					return err
				}
			} else {
				if name != r.Name {
					if err := m.git.RenameRemote(ctx, r.Name, name); err != nil {
						return err
					}
				}
				if url != r.FetchURL {
					if err := m.git.SetRemoteURL(ctx, name, url); err != nil {
						return err
					}
				}
			}
			if push != "" || r != nil && r.PushURLSet {
				return m.git.SetRemotePushURL(ctx, name, push)
			}
			return nil
		})
		return true
	}
	u.openDialog(d)
}

func (u *ui) openRemotes() {
	u.openPageWin(pageWinW, pageWinH, func(u *ui) page {
		m := u.m
		p := u.newTable(tr("Remotes"), []tableCol{{title: "Name", width: 160}, {title: "URL"}, {title: "Push URL", width: 340}},
			func(ctx context.Context) ([]tableRow, error) {
				list, err := m.git.ListRemotes(ctx)
				return rowsOf(list, err, func(r git.Remote) []string {
					push := ""
					if r.PushURLSet {
						push = git.RedactURL(r.PushURL)
					}
					return []string{r.Name, git.RedactURL(r.FetchURL), push}
				})
			})
		p.buttons = func() []button {
			return []button{{id: "remote.add", label: tr("Add remote"), primary: true, disabled: m.op != nil, do: func() { u.askRemote(nil) }}}
		}
		p.open = func(r tableRow) { x := r.data.(git.Remote); u.askRemote(&x) }
		p.menu = func(r tableRow) []menuItem {
			x, busy := r.data.(git.Remote), m.op != nil
			return []menuItem{
				{label: tr("Edit…"), disabled: busy, do: func() { u.askRemote(&x) }},
				{label: "Fetch", disabled: busy, do: func() {
					m.run("Fetch "+x.Name, func(ctx context.Context, onLine func(string)) (git.OpResult, error) {
						return git.OpResult{}, m.git.Fetch(ctx, git.FetchOptions{Remote: x.Name}, onLine)
					}, nil)
				}},
				{label: tr("Remove branches deleted on the remote (prune)"), disabled: busy, do: func() {
					m.run("Prune "+x.Name, func(ctx context.Context, onLine func(string)) (git.OpResult, error) {
						return git.OpResult{}, m.git.PruneRemote(ctx, x.Name, onLine)
					}, nil)
				}},
				{label: tr("Create local branches for all its branches"), disabled: busy, do: func() {
					u.runSimple("Tracking", func(ctx context.Context) error { _, err := m.git.CreateTrackingBranches(ctx, x.Name); return err })
				}},
				menuSep,
				{label: tr("Delete…"), disabled: busy, danger: true, do: func() {
					u.confirm(tr("Delete remote"), trf("Delete %s?", x.Name), tr("Delete"), func() {
						u.runSimple(tr("Delete remote"), func(ctx context.Context) error { return m.git.RemoveRemote(ctx, x.Name) })
					})
				}},
			}
		}
		return p
	})
}

func (u *ui) openSubmodules() {
	u.openPageWin(pageWinW, pageWinH, func(u *ui) page {
		m := u.m
		p := u.newTable("Submodules", []tableCol{{title: "Path", width: 280}, {title: "State", width: 120}, {title: "Changed", width: 80}, {title: "Commit", width: 90}, {title: "URL"}},
			func(ctx context.Context) ([]tableRow, error) {
				list, err := m.git.ListSubmodules(ctx)
				return rowsOf(list, err, func(s git.Submodule) []string {
					return []string{s.Path, string(s.Status), yes(s.Dirty), shortHash(s.Hash), git.RedactURL(s.URL)}
				})
			})
		update := func(title string, o git.UpdateSubmodulesOptions) {
			m.run(title, u.withEvents(m.git, "", "afterSubmoduleUpdate", func(ctx context.Context, onLine func(string)) (git.OpResult, error) {
				return git.OpResult{}, m.git.UpdateSubmodules(ctx, o, onLine)
			}), nil)
		}
		p.buttons = func() []button {
			busy := m.op != nil
			return []button{
				{id: "sub.update", label: tr("Update all"), disabled: busy || len(p.all) == 0, do: func() { update("Submodule update", git.UpdateSubmodulesOptions{Init: true, Recursive: true}) }},
				{id: "sub.add", label: tr("Add…"), primary: true, disabled: busy, do: func() {
					u.openDialog(&dialog{title: tr("Add submodule"), ok: tr("Add"), fields: []*dialogField{newField("URL", ""), newField(tr("Folder"), ""), newField(tr("Branch (optional)"), "")},
						do: func(d *dialog) bool {
							o := git.AddSubmoduleOptions{URL: strings.TrimSpace(d.value(0)), Path: strings.TrimSpace(d.value(1)), Branch: strings.TrimSpace(d.value(2))}
							if o.URL == "" || o.Path == "" {
								return false
							}
							m.run(tr("Add submodule"), func(ctx context.Context, onLine func(string)) (git.OpResult, error) {
								return git.OpResult{}, m.git.AddSubmodule(ctx, o, onLine)
							}, nil)
							return true
						}})
				}},
			}
		}
		p.menu = func(r tableRow) []menuItem {
			s, busy := r.data.(git.Submodule), m.op != nil
			nested := s.Parent != ""
			return []menuItem{
				{label: tr("Open as repository"), disabled: s.Status == git.SubUninitialized, do: func() { u.openOrExplain(s.FullPath) }},
				{label: tr("Update"), disabled: busy || nested, do: func() { update("Submodule update", git.UpdateSubmodulesOptions{Init: true, Paths: []string{s.Path}}) }},
				{label: tr("Update to the newest remote commit"), disabled: busy || nested, do: func() {
					update("Submodule update", git.UpdateSubmodulesOptions{Init: true, Remote: true, Paths: []string{s.Path}})
				}},
				{label: tr("Copy the URL from .gitmodules (sync)"), disabled: busy || nested, do: func() {
					u.runSimple("Submodule sync", func(ctx context.Context) error { return m.git.SyncSubmodules(ctx, []string{s.Path}) })
				}},
				menuSep,
				{label: tr("Delete…"), disabled: busy || nested, danger: true, do: func() {
					u.openDialog(&dialog{title: tr("Delete submodule"), text: trf("Delete %s?", s.Path), ok: tr("Delete"), danger: true, checks: []*dialogCheck{newCheck(tr("Force (loses local changes in it)"), false)},
						do: func(d *dialog) bool {
							force := d.on(0)
							u.runSimple(tr("Delete submodule"), func(ctx context.Context) error { return m.git.RemoveSubmodule(ctx, s.Path, force) })
							return true
						}})
				}},
			}
		}
		return p
	})
}

func (u *ui) openWorktrees() {
	u.openPageWin(pageWinW, pageWinH, func(u *ui) page {
		m := u.m
		p := u.newTable("Worktrees", []tableCol{{title: "Folder"}, {title: "Branch", width: 220}, {title: "Commit", width: 90}, {title: "Locked", width: 70}, {title: "Missing", width: 70}},
			func(ctx context.Context) ([]tableRow, error) {
				list, err := m.git.ListWorktrees(ctx)
				return rowsOf(list, err, func(w git.Worktree) []string {
					return []string{w.Path, w.Branch, shortHash(w.Head), yes(w.Locked), yes(w.Prunable)}
				})
			})
		p.buttons = func() []button {
			busy := m.op != nil
			return []button{
				{id: "wt.prune", label: tr("Forget missing ones"), disabled: busy, do: func() {
					u.runSimple("Worktree prune", func(ctx context.Context) error { _, err := m.git.PruneWorktrees(ctx, false); return err })
				}},
				{id: "wt.add", label: tr("Add…"), primary: true, disabled: busy, do: func() {
					u.openDialog(&dialog{title: tr("Add worktree"), ok: tr("Add"),
						fields: []*dialogField{newField(tr("Folder"), m.root+"-2"), newField(tr("Branch"), "")}, checks: []*dialogCheck{newCheck(tr("Create this branch"), true)},
						do: func(d *dialog) bool {
							o := git.AddWorktreeOptions{Path: strings.TrimSpace(d.value(0)), Branch: strings.TrimSpace(d.value(1)), NewBranch: d.on(0)}
							if o.Path == "" || o.Branch == "" {
								return false
							}
							u.runSimple(tr("Add worktree"), func(ctx context.Context) error { _, err := m.git.AddWorktree(ctx, o); return err })
							return true
						}})
				}},
			}
		}
		p.open = func(r tableRow) { u.openOrExplain(r.data.(git.Worktree).Path) }
		p.menu = func(r tableRow) []menuItem {
			w, busy := r.data.(git.Worktree), m.op != nil
			lock := menuItem{label: tr("Lock"), disabled: busy || w.Main, do: func() {
				u.runSimple("Worktree lock", func(ctx context.Context) error { return m.git.LockWorktree(ctx, w.Path, "") })
			}}
			if w.Locked {
				lock = menuItem{label: tr("Unlock"), disabled: busy, do: func() {
					u.runSimple("Worktree unlock", func(ctx context.Context) error { return m.git.UnlockWorktree(ctx, w.Path) })
				}}
			}
			return []menuItem{
				{label: tr("Open as repository"), disabled: w.Current || w.Prunable, do: func() { u.openOrExplain(w.Path) }},
				lock,
				{label: tr("Rename or move…"), disabled: busy || w.Main || w.Current, do: func() {
					u.ask(tr("Rename or move…"), tr("New path"), w.Path, tr("Move"), func(to string) {
						u.runSimple("Worktree move", func(ctx context.Context) error { return m.git.MoveWorktree(ctx, w.Path, to) })
					})
				}},
				menuSep,
				{label: tr("Delete…"), disabled: busy || w.Main || w.Current, danger: true, do: func() {
					u.openDialog(&dialog{title: tr("Delete worktree"), text: trf("Delete the folder %s? Its branch stays.", w.Path), ok: tr("Delete"), danger: true,
						checks: []*dialogCheck{newCheck(tr("Force (loses uncommitted changes in it)"), false)}, do: func(d *dialog) bool {
							force := d.on(0)
							u.runSimple(tr("Delete worktree"), func(ctx context.Context) error { return m.git.RemoveWorktree(ctx, w.Path, force) })
							return true
						}})
				}},
			}
		}
		return p
	})
}

// ---------- LFS, git-flow, sparse, hidden files ----------

func (u *ui) openLfs() {
	u.openPageWin(pageWinW, pageWinH, func(u *ui) page {
		m := u.m
		p := u.newTable("Git LFS", []tableCol{{title: "Kind", width: 90}, {title: "Pattern or file"}, {title: "Details", width: 340}}, nil)
		p.load = func(ctx context.Context) ([]tableRow, error) {
			info, err := m.git.LfsInfo(ctx)
			if err != nil {
				return nil, err
			}
			if !info.Available {
				return nil, errors.New(tr("Git LFS is not installed."))
			}
			rows, _ := rowsOf(info.Patterns, nil, func(x git.LfsPattern) []string { return []string{tr("pattern"), x.Pattern, x.Source} })
			if len(info.Patterns) > 0 && len(m.refs.remotes) > 0 {
				locks, err := m.git.LfsLocks(ctx) // servers without locking answer with an error
				if err == nil {
					more, _ := rowsOf(locks, nil, func(x git.LfsLock) []string { return []string{tr("lock"), x.Path, x.Owner + " " + x.LockedAt} })
					rows = append(rows, more...)
				}
			}
			return rows, nil
		}
		stream := func(title string, f func(ctx context.Context, onLine func(string)) error) func() {
			return func() {
				m.run(title, func(ctx context.Context, onLine func(string)) (git.OpResult, error) {
					return git.OpResult{}, f(ctx, onLine)
				}, nil)
			}
		}
		p.buttons = func() []button {
			busy := m.op != nil
			return []button{
				{id: "lfs.install", label: tr("Set up"), disabled: busy, do: func() { u.runSimple("LFS install", m.git.LfsInstall) }},
				{id: "lfs.pull", label: "LFS pull", disabled: busy, do: stream("LFS pull", m.git.LfsPull)},
				{id: "lfs.lock", label: tr("Lock a file…"), disabled: busy, do: func() {
					u.ask(tr("Lock a file…"), tr("File"), "", tr("Lock"), func(f string) {
						u.runSimple("LFS lock", func(ctx context.Context) error { return m.git.LfsLock(ctx, f) })
					})
				}},
				{id: "lfs.track", label: tr("Add a pattern…"), primary: true, disabled: busy, do: func() {
					u.ask(tr("Add a pattern…"), tr("Pattern"), "*.psd", tr("Add"), func(s string) {
						u.runSimple("LFS track", func(ctx context.Context) error { return m.git.LfsTrack(ctx, []string{s}, false) })
					})
				}},
			}
		}
		p.menu = func(r tableRow) []menuItem {
			busy := m.op != nil
			if l, ok := r.data.(git.LfsLock); ok {
				unlock := func(force bool) func() {
					return func() {
						u.runSimple("LFS unlock", func(ctx context.Context) error { return m.git.LfsUnlock(ctx, l.Path, force) })
					}
				}
				return []menuItem{{label: tr("Unlock"), disabled: busy, do: unlock(false)},
					{label: tr("Unlock by force…"), disabled: busy, danger: true, do: func() {
						u.confirm("LFS unlock", trf("Take the lock of %s away from %s?", l.Path, l.Owner), tr("Unlock"), unlock(true))
					}}}
			}
			x := r.data.(git.LfsPattern)
			return []menuItem{{label: tr("Delete"), disabled: busy, do: func() {
				u.runSimple("LFS untrack", func(ctx context.Context) error { return m.git.LfsUntrack(ctx, []string{x.Pattern}) })
			}}}
		}
		return p
	})
}

func (u *ui) flowMenu() {
	m := u.m
	m.async(func(ctx context.Context) func() {
		c, err := m.git.FlowGetConfig(ctx)
		return func() {
			if err != nil {
				u.showError("Git-flow", err)
				return
			}
			busy := m.op != nil
			if !c.Initialized {
				u.openDialog(&dialog{title: "Git-flow", ok: tr("Set up"), fields: []*dialogField{newField(tr("Production branch"), c.Master), newField(tr("Development branch"), c.Develop),
					newField("Feature", c.Feature), newField("Release", c.Release), newField("Hotfix", c.Hotfix), newField(tr("Tag prefix"), c.VersionTag)},
					do: func(d *dialog) bool {
						n := c
						n.Master, n.Develop, n.Feature, n.Release, n.Hotfix, n.VersionTag = d.value(0), d.value(1), d.value(2), d.value(3), d.value(4), d.value(5)
						u.runSimple("Git-flow init", func(ctx context.Context) error { return m.git.FlowInit(ctx, n) })
						return true
					}})
				return
			}
			var items []menuItem
			for _, kind := range []string{"feature", "release", "hotfix"} {
				items = append(items, menuItem{label: trf("Start %s…", kind), disabled: busy, do: func() {
					u.ask("Git-flow "+kind, tr("Name"), "", tr("Start"), func(name string) {
						u.runSimple("Git-flow "+kind, func(ctx context.Context) error { _, err := m.git.FlowStart(ctx, kind, name, ""); return err })
					})
				}})
				prefix := map[string]string{"feature": c.Feature, "release": c.Release, "hotfix": c.Hotfix}[kind]
				if name, ok := strings.CutPrefix(m.status.Branch, prefix); ok && prefix != "" {
					items = append(items, menuItem{label: trf("Finish %s %s…", kind, name), disabled: busy, do: func() {
						u.openDialog(&dialog{title: trf("Finish %s %s…", kind, name), text: tr("The branch is merged and then deleted."), ok: tr("Finish"), checks: []*dialogCheck{newCheck(tr("Keep the branch"), false)},
							do: func(d *dialog) bool {
								o := git.FlowFinishOptions{KeepBranch: d.on(0)}
								m.run("Git-flow "+kind, func(ctx context.Context, _ func(string)) (git.OpResult, error) {
									return m.git.FlowFinish(ctx, kind, name, o)
								}, nil)
								return true
							}})
					}})
				}
			}
			u.openMenu(items...)
		}
	})
}

func (u *ui) askSparse() {
	m := u.m
	m.async(func(ctx context.Context) func() {
		info, err := m.git.SparseList(ctx)
		return func() {
			if err != nil {
				u.showError("Sparse checkout", err)
				return
			}
			u.openDialog(&dialog{title: "Sparse checkout", text: tr("Only these folders are kept in the working directory. Empty: all files."), ok: tr("Apply"),
				fields: []*dialogField{newText(tr("Folders or patterns, one per line"), strings.Join(info.Patterns, "\n"))},
				checks: []*dialogCheck{newCheck(tr("Folders only (cone mode)"), info.Cone || !info.Enabled)},
				do: func(d *dialog) bool {
					var list []string
					for _, l := range strings.Split(d.value(0), "\n") {
						if l = strings.TrimSpace(l); l != "" {
							list = append(list, l)
						}
					}
					cone := d.on(0)
					u.runSimple("Sparse checkout", func(ctx context.Context) error {
						if len(list) == 0 {
							return m.git.SparseDisable(ctx)
						}
						_, err := m.git.SparseSet(ctx, list, cone)
						return err
					})
					return true
				}})
		}
	})
}

func (u *ui) openFlagged() {
	u.openPageWin(pageWinW, pageWinH, func(u *ui) page {
		m := u.m
		p := u.newTable(tr("Files hidden from git status"), []tableCol{{title: "Assume unchanged", width: 150}, {title: "Skip worktree", width: 130}, {title: "Path"}},
			func(ctx context.Context) ([]tableRow, error) {
				list, err := m.git.ListFlaggedFiles(ctx)
				return rowsOf(list, err, func(f git.FlaggedFile) []string { return []string{yes(f.AssumeUnchanged), yes(f.SkipWorktree), f.Path} })
			})
		p.menu = func(r tableRow) []menuItem {
			f := r.data.(git.FlaggedFile)
			return []menuItem{{label: tr("Show its changes again"), disabled: m.op != nil, do: func() {
				u.runSimple(tr("Show its changes again"), func(ctx context.Context) error {
					if f.AssumeUnchanged {
						if err := m.git.SetAssumeUnchanged(ctx, []string{f.Path}, false); err != nil {
							return err
						}
					}
					if f.SkipWorktree {
						return m.git.SetSkipWorktree(ctx, []string{f.Path}, false)
					}
					return nil
				})
			}}}
		}
		return p
	})
}

// ---------- bisect ----------

// bisect runs a step and shows what git answers.
func (u *ui) bisect(step func(ctx context.Context) (string, error)) {
	m := u.m
	var out string
	m.run("Bisect", simple(func(ctx context.Context) (err error) { out, err = step(ctx); return err }), func() {
		if out = strings.TrimSpace(out); out != "" {
			u.openDialog(&dialog{title: "Bisect", text: out})
		}
	})
}

func (u *ui) askBisect() {
	m := u.m
	u.openDialog(&dialog{title: "Bisect", text: tr("Finds the commit that introduced a bug by testing versions between a good and a bad one."), ok: tr("Start"),
		fields: []*dialogField{newField(tr("Bad version"), "HEAD"), newField(tr("Good version (tag or commit)"), "")},
		do: func(d *dialog) bool {
			o := git.BisectStartOptions{Bad: strings.TrimSpace(d.value(0)), Good: strings.Fields(d.value(1))}
			if o.Bad == "" || len(o.Good) == 0 {
				return false
			}
			u.bisect(func(ctx context.Context) (string, error) { return m.git.BisectStart(ctx, o) })
			return true
		}})
}

// ---------- patches ----------

func (u *ui) askApplyPatch() {
	m := u.m
	u.openDialog(&dialog{title: tr("Apply patch files…"), ok: tr("Apply"), fields: []*dialogField{newText(tr("Patch files or a folder with patches, one per line"), "")},
		checks: []*dialogCheck{newCheck(tr("Create commits (git am)"), true), newCheck(tr("Try a 3-way merge"), true)},
		do: func(d *dialog) bool {
			var in []string
			for _, l := range strings.Split(d.value(0), "\n") {
				if l = strings.Trim(strings.TrimSpace(l), `"`); l != "" {
					in = append(in, l)
				}
			}
			if len(in) == 0 {
				return false
			}
			o := git.ApplyPatchOptions{Am: d.on(0), ThreeWay: d.on(1)}
			m.run(tr("Apply"), func(ctx context.Context, _ func(string)) (git.OpResult, error) {
				var files []string
				for _, p := range in {
					if st, err := os.Stat(p); err == nil && st.IsDir() {
						list, err := m.git.ListPatchFiles(p)
						if err != nil {
							return git.OpResult{}, err
						}
						files = append(files, list...)
						continue
					}
					files = append(files, p)
				}
				return m.git.ApplyPatches(ctx, files, o)
			}, nil)
			return true
		}})
}

func (u *ui) askFormatPatch(c git.Commit) {
	m := u.m
	u.openDialog(&dialog{title: tr("Save as patch…"), ok: tr("Save"), fields: []*dialogField{newField(tr("Folder"), filepath.Dir(m.root))},
		checks: []*dialogCheck{newCheck(tr("All commits from here to HEAD"), false)},
		do: func(d *dialog) bool {
			o := git.FormatPatchOptions{To: c.Hash, Single: true, OutDir: strings.TrimSpace(d.value(0))}
			if d.on(0) {
				o.From, o.To, o.Single = c.Hash, "HEAD", false
			}
			if o.OutDir == "" {
				return false
			}
			var files []string
			m.run(tr("Save as patch…"), func(ctx context.Context, onLine func(string)) (git.OpResult, error) {
				var err error
				files, err = m.git.FormatPatch(ctx, o, onLine)
				return git.OpResult{}, err
			}, func() { u.openDialog(&dialog{title: tr("Saved"), text: strings.Join(files, "\n")}) })
			return true
		}})
}

func (u *ui) askArchive(rev string) {
	m := u.m
	name := filepath.Base(m.root) + "-" + short(rev) + ".zip"
	u.ask(tr("Create archive…"), tr("File (.zip, .tar or .tar.gz)"), filepath.Join(filepath.Dir(m.root), name), tr("Save"), func(out string) {
		format := strings.TrimPrefix(filepath.Ext(out), ".")
		if strings.HasSuffix(out, ".tar.gz") {
			format = "tar.gz"
		}
		save := func() {
			u.runSimple(tr("Create archive…"), func(ctx context.Context) error {
				return m.git.Archive(ctx, git.ArchiveOptions{Revision: rev, Format: format, Output: out})
			})
		}
		if _, err := os.Stat(out); err == nil {
			u.confirm(tr("Create archive…"), trf("%s already exists. Overwrite it?", out), tr("Overwrite"), save)
			return
		}
		save()
	})
}

// ---------- maintenance ----------

func (u *ui) askClean() {
	m := u.m
	u.openDialog(&dialog{title: tr("Delete untracked files…"), ok: tr("Preview"), checks: []*dialogCheck{newCheck(tr("Folders too"), true), newCheck(tr("Ignored files too"), false)},
		do: func(d *dialog) bool {
			o := git.CleanOptions{Directories: d.on(0), IgnoredToo: d.on(1)}
			m.async(func(ctx context.Context) func() {
				list, err := m.git.CleanPreview(ctx, o)
				return func() {
					switch {
					case err != nil:
						u.showError(tr("Delete untracked files…"), err)
					case len(list) == 0:
						u.openDialog(&dialog{title: tr("Delete untracked files…"), text: tr("There is nothing to delete.")})
					default:
						u.confirm(tr("Delete untracked files…"), trf("These %d files and folders are deleted. This cannot be undone.", len(list))+"\n\n"+strings.Join(list, "\n"), tr("Delete"), func() {
							o.Paths = list
							u.runSimple(tr("Delete"), func(ctx context.Context) error { return m.git.Clean(ctx, o) })
						})
					}
				}
			})
			return true
		}})
}

func (u *ui) gc() {
	m := u.m
	var res git.GcResult
	m.run("Git gc", func(ctx context.Context, onLine func(string)) (git.OpResult, error) {
		var err error
		res, err = m.git.Gc(ctx, git.GcOptions{}, onLine)
		return git.OpResult{}, err
	}, func() {
		before, after := res.Before.LooseSize+res.Before.PackSize, res.After.LooseSize+res.After.PackSize
		m.note = trf("Git gc: %s before, %s now", sizeText(before), sizeText(after))
	})
}

func (u *ui) openLarge() {
	u.openPageWin(pageWinWideW, pageWinWideH, func(u *ui) page {
		m := u.m
		p := u.newTable(tr("Large files in the history"), []tableCol{{title: "Size", width: 100}, {title: "Compressed", width: 110}, {title: "Path"}, {title: "Object", width: 90}},
			func(ctx context.Context) ([]tableRow, error) {
				res, err := m.git.LargeFiles(ctx, 1<<20, func(string) {})
				return rowsOf(res.Blobs, err, func(b git.LargeBlob) []string {
					return []string{sizeText(b.Size), sizeText(b.DiskSize), b.Path, shortHash(b.Hash)}
				})
			})
		p.static, p.note = true, tr("Files of 1 MB and more in any version, also deleted ones.")
		p.detail = func(ctx context.Context, r tableRow) (*diffDoc, error) {
			list, err := m.git.BlobCommits(ctx, r.data.(git.LargeBlob).Hash, 50)
			var b strings.Builder
			for _, c := range list {
				fmt.Fprintf(&b, "%s  %s  %s\n", c.ShortHash, shortDate(c.Date), c.Subject)
			}
			return newTextDoc("", b.String(), false), err
		}
		p.fraction = 0.6
		return p
	})
}

func (u *ui) openLost() {
	u.openPageWin(pageWinWideW, pageWinWideH, func(u *ui) page {
		m := u.m
		p := u.newTable(tr("Lost commits and files"), []tableCol{{title: "Kind", width: 80}, {title: "Object", width: 90}, {title: "Date", width: 130}, {title: "Author", width: 150}, {title: "Subject"}},
			func(ctx context.Context) ([]tableRow, error) {
				res, err := m.git.LostObjects(ctx, func(string) {})
				return rowsOf(res.Objects, err, func(o git.LostObject) []string {
					date := ""
					if o.Date > 0 {
						date = shortDate(o.Date)
					}
					return []string{o.Type, shortHash(o.Hash), date, o.Author, o.Subject}
				})
			})
		p.note = tr("Objects that no branch, tag or reflog entry reaches any more. Give one a branch to get it back.")
		p.detail = func(ctx context.Context, r tableRow) (*diffDoc, error) {
			o, err := m.git.ObjectPreview(ctx, r.data.(git.LostObject).Hash)
			return newTextDoc("", o.Text, false), err
		}
		p.menu = func(r tableRow) []menuItem {
			o, busy := r.data.(git.LostObject), m.op != nil
			kind := "tag"
			if o.Type == "commit" {
				kind = "branch"
			}
			return []menuItem{
				{label: trf("Recover as a %s…", kind), disabled: busy, do: func() {
					u.ask(trf("Recover as a %s…", kind), tr("Name"), "recovered-"+shortHash(o.Hash), tr("Recover"), func(name string) {
						u.runSimple(tr("Recover"), func(ctx context.Context) error { return m.git.RecoverObject(ctx, o.Hash, kind, name) })
					})
				}},
				{label: tr("Copy hash"), do: func() { u.clip = o.Hash }},
			}
		}
		return p
	})
}

func (u *ui) openObsolete() {
	u.openPageWin(pageWinW, pageWinH, func(u *ui) page {
		m := u.m
		p := u.newTable(tr("Merged branches"), []tableCol{{title: "Branch", width: 280}, {title: "Date", width: 130}, {title: "Author", width: 160}, {title: "Subject"}},
			func(ctx context.Context) ([]tableRow, error) {
				list, err := m.git.ObsoleteBranches(ctx, git.ObsoleteOptions{Protected: "^(main|master|develop)$"})
				return rowsOf(list, err, func(b git.ObsoleteBranch) []string {
					return []string{b.Name, shortDate(b.Date), b.Author, b.Subject}
				})
			})
		p.note = tr("Local branches whose commits are all in HEAD. The list respects the filter.")
		p.buttons = func() []button {
			return []button{{id: "obs.delete", label: trf("Delete these %d…", len(p.rows)), danger: true, disabled: m.op != nil || len(p.rows) == 0, do: func() {
				var names []string
				for _, r := range p.rows {
					names = append(names, r.data.(git.ObsoleteBranch).Name)
				}
				u.confirm(tr("Merged branches"), trf("Delete %s?", strings.Join(names, ", ")), tr("Delete"), func() {
					u.runSimple(tr("Delete branch"), func(ctx context.Context) error {
						res, err := m.git.DeleteMergedBranches(ctx, "HEAD", names)
						for _, f := range res.Failed {
							err = errors.Join(err, errors.New(f.Name+": "+f.Error))
						}
						return err
					})
				})
			}}}
		}
		return p
	})
}

func (u *ui) askIndexLock() {
	m := u.m
	m.async(func(ctx context.Context) func() {
		l, err := m.git.IndexLock(ctx)
		return func() {
			switch {
			case err != nil:
				u.showError("index.lock", err)
			case !l.Exists:
				u.openDialog(&dialog{title: "index.lock", text: tr("There is no lock file.")})
			default:
				u.confirm("index.lock", trf("The lock file is from %s. Delete it only if no other git program is running in this repository.", shortDate(l.Modified)), tr("Delete"), func() {
					u.runSimple("index.lock", m.git.DeleteIndexLock)
				})
			}
		}
	})
}

// editRepoFile edits .gitignore and the like. Saving fails when the file
// changed on disk meanwhile.
func (u *ui) editRepoFile(kind, name string) {
	m := u.m
	m.async(func(ctx context.Context) func() {
		f, err := m.git.ReadRepoFile(ctx, kind)
		return func() {
			if err != nil {
				u.showError(name, err)
				return
			}
			crlf := strings.Contains(f.Content, "\r\n")
			u.openDialog(&dialog{title: name, ok: tr("Save"), wide: true, fields: []*dialogField{newText(f.Path, strings.ReplaceAll(f.Content, "\r\n", "\n"))},
				do: func(d *dialog) bool {
					text := d.value(0)
					if text != "" && !strings.HasSuffix(text, "\n") {
						text += "\n"
					}
					if crlf {
						text = strings.ReplaceAll(text, "\n", "\r\n")
					}
					d.err = ""
					m.run(name, simple(func(ctx context.Context) error { return m.git.WriteRepoFile(ctx, kind, text, f.Content) }), func() { u.closeDialog(d) })
					return false // stays open when saving fails
				}})
		}
	})
}
