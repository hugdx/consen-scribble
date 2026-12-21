package main

import (
	"context"
	"errors"
	"slices"
	"strings"

	"consen-scribble/internal/git"
	"consen-scribble/internal/hosting"
)

// ---------- remotes ----------

func (u *ui) fetch() { u.fetchWith(git.FetchOptions{}) }

func (u *ui) fetchWith(o git.FetchOptions) {
	m := u.m
	u.remoteOp("Fetch", "beforeFetch", "afterFetch", func(ctx context.Context, onLine func(string)) (git.OpResult, error) {
		return git.OpResult{}, m.git.Fetch(ctx, o, onLine)
	})
}

// remoteOp runs a transfer with the user's scripts and keeps the background
// fetch away meanwhile.
func (u *ui) remoteOp(title, before, after string, f opFunc) {
	m := u.m
	g := u.withEvents(m.git, before, after, f)
	m.run(title, func(ctx context.Context, onLine func(string)) (git.OpResult, error) {
		if u.fetcher != nil {
			release, err := u.fetcher.Hold(ctx)
			if err != nil {
				return git.OpResult{}, err
			}
			defer release()
		}
		return g(ctx, onLine)
	}, nil)
}

// pull uses git's configuration when mode is "".
func (u *ui) pull(mode string) { u.pullWith(git.PullOptions{Mode: mode}) }

// pullDefault is the button in the toolbar.
func (u *ui) pullDefault() {
	switch a := prefs.PullAction; a {
	case "dialog":
		u.askPullDialog()
	case "fetch":
		u.fetch()
	case "prune":
		u.askPrune()
	default:
		u.pull(a)
	}
}

func (u *ui) askPrune() { u.prune("") }

// prune fetches and removes the branches that are gone on the remote.
func (u *ui) prune(remote string) {
	u.confirmIf(prefs.AskPrune, tr("Fetch and prune"), tr("Branches deleted on the remote are removed here too."), "Fetch", func() { u.fetchWith(git.FetchOptions{Remote: remote, Prune: true}) })
}

func (u *ui) pullWith(o git.PullOptions) {
	m := u.m
	u.remoteOp("Pull", "beforePull", "afterPull", func(ctx context.Context, onLine func(string)) (git.OpResult, error) {
		return m.git.Pull(ctx, o, onLine)
	})
}

func (u *ui) runPush(o git.PushOptions) {
	m := u.m
	u.remoteOp("Push", "beforePush", "afterPush", func(ctx context.Context, onLine func(string)) (git.OpResult, error) {
		return git.OpResult{}, m.git.Push(ctx, o, onLine)
	})
}

// push pushes the current branch; a branch without upstream needs the dialog.
func (u *ui) push() {
	st := &u.m.status
	switch {
	case st.Branch == "":
		u.showError("Push", errors.New(tr("You are not on a branch.")))
	case len(u.m.refs.remotes) == 0, st.Upstream == "", st.UpstreamGone:
		u.askPush()
	default:
		u.runPush(git.PushOptions{})
	}
}

// commitMenu is the context menu of the revision grid.
func (u *ui) commitMenu(c git.Commit) {
	m, busy := u.m, u.m.op != nil
	copyMenu := func() []menuItem {
		msg := c.Subject
		if d := m.detail; d != nil && d.Hash == c.Hash && d.Body != "" {
			msg += "\n\n" + strings.TrimSpace(d.Body)
		}
		items := []menuItem{{label: tr("Copy hash"), do: func() { u.clip = c.Hash }}, {label: tr("Copy message"), do: func() { u.clip = msg }},
			{label: c.AuthorName, do: func() { u.clip = c.AuthorName }}, {label: shortDate(c.AuthorDate), do: func() { u.clip = shortDate(c.AuthorDate) }}}
		for _, r := range c.Refs {
			items = append(items, menuItem{label: r.Name, do: func() { u.clip = r.Name }})
		}
		return items
	}
	if i := slices.IndexFunc(m.refs.stashes, func(s git.Stash) bool { return s.Hash == c.Hash }); i >= 0 {
		s := m.refs.stashes[i]
		u.openMenu(menuItem{label: "Apply stash", icon: "stash", disabled: busy, do: func() { u.stashApply(s, false) }},
			menuItem{label: "Pop stash", icon: "stash", disabled: busy, do: func() { u.stashApply(s, true) }},
			menuItem{label: "Drop stash…", icon: "del", disabled: busy, danger: true, do: func() { u.askDrop(s) }},
			menuSep, menuItem{label: tr("Copy to clipboard"), icon: "doc", sub: copyMenu})
		return
	}
	cur, merge := m.status.Branch, len(c.Parents) > 1 // a merge needs a choice of parent: see "Advanced"
	// refs lists the branches (and tags) of the commit, for a submenu.
	refs := func(tags, local bool, do func(name string)) []menuItem {
		var out []menuItem
		for _, r := range c.Refs {
			if r.Name == cur || r.Kind == git.RefRemoteBranch && local || r.Kind == git.RefTag && !tags ||
				r.Kind != git.RefLocalBranch && r.Kind != git.RefRemoteBranch && r.Kind != git.RefTag {
				continue
			}
			icon := "branch"
			if r.Kind == git.RefTag {
				icon = "tag"
			}
			out = append(out, menuItem{label: r.Name, icon: icon, do: func() { do(r.Name) }})
		}
		return out
	}
	with := func(label, icon string, list, rest []menuItem) menuItem {
		list = append(list, rest...)
		return menuItem{label: label, icon: icon, disabled: busy || len(list) == 0, sub: func() []menuItem { return list }}
	}
	this := func(do func(string)) []menuItem {
		return []menuItem{{label: shortHash(c.Hash), do: func() { do(c.Hash) }}}
	}
	merges := func(name string) { u.askMerge(name) }
	items := []menuItem{
		{label: tr("Copy to clipboard"), icon: "doc", sub: copyMenu},
		menuSep,
		with(tr("Checkout branch"), "branch", refs(false, false, func(n string) {
			u.chooseBranch(git.Branch{Name: n, IsRemote: slices.Contains(m.branchNames(true), n)})
		}), nil),
		with(tr("Merge into current branch"), "merge", refs(true, false, merges), this(merges)),
		with(tr("Rebase current branch on"), "rebase", refs(true, false, u.askRebase), append(this(u.askRebase),
			menuItem{label: tr("Interactive rebase from here…"), do: func() { u.openRebase(c) }})),
		{label: tr("Reset current branch to here…"), icon: "reset", disabled: busy || cur == "", do: func() { u.askReset(c) }},
		menuSep,
		{label: tr("Create branch here…"), icon: "addbranch", keys: "Ctrl+B", disabled: busy, do: func() { u.askBranch(c.Hash) }},
		with(tr("Rename branch"), "edit", refs(false, true, u.renameBranch), nil),
		with(tr("Delete branch"), "del", refs(false, true, func(n string) { u.deleteBranch(n, nil) }), nil),
		menuSep,
		{label: tr("Create tag here…"), icon: "tag", keys: "Ctrl+T", disabled: busy, do: func() { u.askTag(c.Hash) }},
		menuSep,
		{label: tr("Checkout this commit…"), icon: "glyph", disabled: busy, do: func() { u.askCheckoutCommit(c) }},
		{label: tr("Revert this commit…"), icon: "undo", disabled: busy || merge, do: func() { u.askRevert(c) }},
		{label: tr("Cherry pick this commit…"), icon: "commit", disabled: busy || merge, do: func() { u.cherryPick(c) }},
		{label: tr("Archive this commit…"), icon: "files", disabled: busy, do: func() { u.askArchive(c.Hash) }},
		{label: tr("Advanced"), icon: "gear", sub: func() []menuItem { return u.commitAdvanced(c) }},
		menuSep,
		{label: tr("Compare"), icon: "diff", sub: func() []menuItem {
			return []menuItem{
				{label: tr("Compare with the working directory"), do: func() { u.openCompare(c.Hash, "") }},
				{label: tr("Compare with HEAD"), do: func() { u.openCompare(c.Hash, "HEAD") }},
				{label: tr("Compare…"), do: u.askCompare},
			}
		}},
		{label: tr("Navigate"), icon: "search", sub: u.navigateMenu},
		{label: tr("Search in files") + "…", icon: "search", do: func() { u.askGrep(c.Hash) }},
		{label: tr("Open in the browser"), icon: "link", do: func() { u.openWeb(hosting.WebTarget{Kind: "commit", Ref: c.Hash}) }},
	}
	if list := u.scriptItems(true, []string{c.Hash}); len(list) > 0 {
		items = append(items, menuItem{label: "Scripts", icon: "console", sub: func() []menuItem { return list }})
	}
	u.openMenu(items...)
}

// commitAdvanced rewrites a commit or works with its parts.
func (u *ui) commitAdvanced(c git.Commit) []menuItem {
	m, busy := u.m, u.m.op != nil
	merge, none := len(c.Parents) > 1, len(m.status.Staged) == 0
	fixup := func(kind string) func() {
		return func() {
			m.run("Fixup", simple(func(ctx context.Context) error {
				_, err := m.git.CreateFixupCommit(ctx, c.Hash, kind, "")
				return err
			}), nil)
		}
	}
	items := []menuItem{
		{label: tr("Commit staged changes as fixup!"), disabled: busy || none, do: fixup("fixup")},
		{label: tr("Reword…"), disabled: busy, do: func() { u.askReword(c.Hash) }},
		{label: tr("Stop here to edit (rebase)"), disabled: busy || merge, do: func() {
			m.run("Rebase", func(ctx context.Context, _ func(string)) (git.OpResult, error) { return m.git.EditCommit(ctx, c.Hash) }, nil)
		}},
		{label: tr("Edit the note (git notes)…"), disabled: busy, do: func() { u.askNote(c.Hash) }},
		{label: tr("Format patch…"), icon: "diff", disabled: busy, do: func() { u.askFormatPatch(c) }},
	}
	if merge {
		items = append(items, menuSep)
		for i, p := range c.Parents {
			n := i + 1
			items = append(items,
				menuItem{label: trf("Cherry-pick against parent %d (%s)", n, shortHash(p)), disabled: busy, do: func() {
					m.run("Cherry-pick", func(ctx context.Context, _ func(string)) (git.OpResult, error) {
						return m.git.CherryPickWith(ctx, git.CherryPickOptions{Commits: []string{c.Hash}, Mainline: n})
					}, nil)
				}},
				menuItem{label: trf("Revert against parent %d (%s)", n, shortHash(p)), disabled: busy, do: func() {
					m.run("Revert", func(ctx context.Context, _ func(string)) (git.OpResult, error) {
						return m.git.RevertWith(ctx, git.RevertOptions{Commits: []string{c.Hash}, Mainline: n})
					}, nil)
				}})
		}
	}
	return items
}

func (u *ui) renameBranch(old string) {
	m := u.m
	u.ask(tr("Rename branch"), tr("New name"), old, tr("Rename"), func(name string) {
		if name != old {
			u.runSimple(tr("Rename branch"), func(ctx context.Context) error { return m.git.RenameBranch(ctx, old, name) })
		}
	})
}

func (u *ui) askNote(hash string) {
	m := u.m
	m.async(func(ctx context.Context) func() {
		old, err := m.git.Notes(ctx, hash)
		return func() {
			if err != nil {
				u.showError("Git notes", err)
				return
			}
			u.openDialog(&dialog{title: "Git notes " + shortHash(hash), text: tr("Empty: the note is removed."), ok: tr("Save"), wide: true, fields: []*dialogField{newText(tr("Note"), old)},
				do: func(d *dialog) bool {
					text := strings.TrimSpace(d.value(0))
					u.runSimple("Git notes", func(ctx context.Context) error {
						if text != "" {
							return m.git.SetNote(ctx, hash, text)
						}
						if old == "" {
							return nil
						}
						return m.git.RemoveNote(ctx, hash)
					})
					return true
				}})
		}
	})
}

// checkoutBranch checks out a local branch, or asks how to check out a remote
// one.
// chooseBranch checks a branch out that was clicked.
func (u *ui) chooseBranch(b git.Branch) {
	if prefs.CheckoutDialog {
		u.askCheckout(b.Name)
		return
	}
	u.confirmIf(prefs.AskCheckout, tr("Checkout branch"), b.Name, "Checkout", func() { u.checkoutBranch(b) })
}

func (u *ui) checkoutBranch(b git.Branch) {
	if !b.IsRemote {
		u.checkout(b.Name)
		return
	}
	m := u.m
	_, local, _ := strings.Cut(b.Name, "/")
	if slices.ContainsFunc(m.refs.branches, func(x git.Branch) bool { return !x.IsRemote && x.Name == local && x.Upstream == b.Name }) {
		u.checkout(local) // its own local branch exists
		return
	}
	u.askCheckout(b.Name)
}

func (u *ui) checkout(ref string) {
	m := u.m
	m.run("Checkout "+short(ref), u.withEvents(m.git, "beforeCheckout", "afterCheckout", simple(func(ctx context.Context) error { return m.git.Checkout(ctx, ref) })), nil)
}

// short shortens a full commit hash and leaves names alone.
func short(ref string) string {
	if len(ref) >= 40 && strings.Trim(ref, "0123456789abcdef") == "" {
		return shortHash(ref)
	}
	return ref
}

// ---------- branches, tags, stashes ----------

func (u *ui) branchMenu(b git.Branch) {
	m, busy := u.m, u.m.op != nil
	items := []menuItem{{label: "Checkout", disabled: busy || b.IsCurrent, do: func() { u.chooseBranch(b) }}}
	if cur := m.status.Branch; cur != "" && !b.IsCurrent {
		items = append(items, menuItem{label: trf("Merge into %s", cur), icon: "merge", disabled: busy, do: func() { u.merge(git.MergeOptions{Branch: b.Name}) }},
			menuItem{label: tr("Merge branches…"), icon: "merge", disabled: busy, do: func() { u.askMerge(b.Name) }})
	}
	if m.status.Branch != "" && !b.IsCurrent {
		items = append(items, menuItem{label: trf("Rebase %s onto this…", m.status.Branch), disabled: busy, do: func() { u.askRebase(b.Name) }})
	}
	items = append(items, menuItem{label: tr("Create branch here…"), disabled: busy, do: func() { u.askBranch(b.Hash) }})
	items = append(items, menuItem{label: tr("Compare with HEAD"), do: func() { u.openCompare(b.Name, "HEAD") }})
	if b.IsRemote {
		items = append(items, menuSep, menuItem{label: tr("Delete on the remote…"), disabled: busy, danger: true, do: func() {
			u.confirm(tr("Delete on the remote…"), trf("Delete %s? This removes it for everyone.", b.Name), tr("Delete"), func() {
				m.run("Push --delete", func(ctx context.Context, onLine func(string)) (git.OpResult, error) {
					return git.OpResult{}, m.git.DeleteRemoteBranches(ctx, []string{b.Name}, onLine)
				}, nil)
			})
		}})
	} else {
		items = append(items, menuItem{label: tr("Set upstream…"), disabled: busy, do: func() {
			u.openDialog(&dialog{title: tr("Set upstream…"), ok: tr("Save"), text: tr("Empty: no upstream."), fields: []*dialogField{newField("Upstream", b.Upstream)}, do: func(d *dialog) bool {
				up := strings.TrimSpace(d.value(0))
				u.runSimple("Upstream", func(ctx context.Context) error {
					if up == "" {
						return m.git.UnsetUpstream(ctx, b.Name)
					}
					return m.git.SetUpstream(ctx, b.Name, up)
				})
				return true
			}})
		}})
		items = append(items, menuSep,
			menuItem{label: tr("Rename…"), disabled: busy, do: func() {
				u.renameBranch(b.Name)
			}},
			menuItem{label: tr("Delete…"), disabled: busy || b.IsCurrent, danger: true, do: func() {
				u.deleteBranch(b.Name, nil)
			}})
	}
	u.openMenu(append(items, menuSep, menuItem{label: tr("Copy name"), do: func() { u.clip = b.Name }})...)
}

func (u *ui) tagMenu(t git.Tag) {
	m, busy := u.m, u.m.op != nil
	u.openMenu(
		menuItem{label: "Checkout", disabled: busy, do: func() { u.checkout("refs/tags/" + t.Name) }},
		menuItem{label: tr("Push this tag"), disabled: busy || len(m.refs.remotes) == 0, do: func() {
			m.run("Push "+t.Name, func(ctx context.Context, onLine func(string)) (git.OpResult, error) {
				return git.OpResult{}, m.git.PushTag(ctx, "", t.Name, onLine)
			}, nil)
		}},
		menuItem{label: tr("Compare with HEAD"), do: func() { u.openCompare(t.Name, "HEAD") }},
		menuItem{label: tr("Create branch here…"), disabled: busy, do: func() { u.askBranch(t.Hash) }},
		menuItem{label: tr("Delete…"), disabled: busy, danger: true, do: func() {
			u.confirm(tr("Delete tag"), trf("Delete %s?", t.Name), tr("Delete"), func() {
				m.run(tr("Delete tag"), simple(func(ctx context.Context) error { return m.git.DeleteTag(ctx, t.Name) }), nil)
			})
		}},
		menuSep, menuItem{label: tr("Copy name"), do: func() { u.clip = t.Name }})
}

func (u *ui) stashMenu(s git.Stash) {
	busy := u.m.op != nil
	u.openMenu(
		menuItem{label: tr("Show its changes"), icon: "diff", do: func() { u.openCompare(s.Hash+"^1", s.Hash) }},
		menuItem{label: "Apply", icon: "stash", disabled: busy, do: func() { u.stashApply(s, false) }},
		menuItem{label: "Pop", icon: "stash", disabled: busy, do: func() { u.stashApply(s, true) }},
		menuItem{label: "Drop…", icon: "del", disabled: busy, danger: true, do: func() { u.askDrop(s) }})
}

// sameStash makes sure that stash@{n} is still the one the user picked:
// another program may have added or dropped one meanwhile.
func sameStash(ctx context.Context, g *git.Runner, s git.Stash) error {
	list, err := g.ListStashes(ctx)
	if err != nil {
		return err
	}
	for _, x := range list {
		if x.Index == s.Index && x.Hash == s.Hash {
			return nil
		}
	}
	return errors.New("the stash list has changed, try again")
}

func (u *ui) askStash() {
	m := u.m
	u.openDialog(&dialog{title: tr("Create stash"), ok: tr("Create stash"), fields: []*dialogField{newField(tr("Message"), "")},
		checks: []*dialogCheck{newCheck(tr("Include untracked files"), true)},
		do: func(d *dialog) bool {
			o := git.StashOptions{Message: strings.TrimSpace(d.value(0)), IncludeUntracked: d.on(0)}
			m.run(tr("Create stash"), simple(func(ctx context.Context) error { return m.git.StashSave(ctx, o) }), nil)
			return true
		}})
}

// ---------- working directory ----------

func (u *ui) stage(paths []string) {
	m := u.m
	if c := m.conflicted(paths); len(c) > 0 {
		u.askResolved(paths) // staging marks them as resolved
	} else if len(paths) > 0 {
		m.run("Stage", simple(func(ctx context.Context) error { return m.git.Stage(ctx, paths) }), nil)
	}
}

func (u *ui) unstage(paths []string) {
	if m := u.m; len(paths) > 0 {
		m.run("Unstage", simple(func(ctx context.Context) error { return m.git.Unstage(ctx, paths) }), nil)
	}
}

func (u *ui) moveAll(staged bool) {
	m := u.m
	if staged {
		m.run("Unstage", simple(m.git.UnstageAll), nil)
	} else {
		if len(m.status.Conflicts) > 0 {
			var paths []string
			for _, f := range m.changes(false) {
				paths = append(paths, f.Path)
			}
			u.stage(paths)
			return
		}
		m.run("Stage", simple(m.git.StageAll), nil)
	}
}

func (u *ui) askDiscard(paths []string) {
	m := u.m
	list := paths
	if len(list) > 20 {
		list = append(slices.Clone(list[:20]), "…")
	}
	u.confirm(tr("Reset changes"), trf("These changes will be lost. Untracked files will be deleted. This cannot be undone.\n\n%s", strings.Join(list, "\n")),
		tr("Reset"), func() {
			m.run(tr("Reset changes"), simple(func(ctx context.Context) error { return m.git.Discard(ctx, paths) }), nil)
		})
}

// ---------- operation in progress ----------

func (u *ui) continueOp() {
	m := u.m
	m.run(tr("Continue"), func(ctx context.Context, _ func(string)) (git.OpResult, error) { return m.git.ContinueOperation(ctx) }, nil)
}

func (u *ui) skipOp() {
	m := u.m
	m.run(tr("Skip"), func(ctx context.Context, _ func(string)) (git.OpResult, error) { return m.git.SkipOperation(ctx) }, nil)
}

func (u *ui) abortOp() {
	m := u.m
	u.confirmIf(prefs.AskAbort, tr("Abort"), tr("The branch returns to where it was before. Conflict resolutions made so far are lost."), tr("Abort"),
		func() { m.run(tr("Abort"), simple(m.git.AbortOperation), nil) })
}
