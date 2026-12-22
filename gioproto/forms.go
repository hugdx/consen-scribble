package main

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"

	"consen-scribble/internal/git"
)

// The dialogs of this file follow the forms of Git Extensions.

func field(f *dialogField) dialogItem   { return dialogItem{field: f} }
func check(c *dialogCheck) dialogItem   { return dialogItem{check: c} }
func radios(c *dialogChoice) dialogItem { return dialogItem{choice: c} }

func group(title string, items ...dialogItem) dialogItem {
	return dialogItem{group: title, items: items}
}

// when shows an item only while ok.
func (it dialogItem) when(ok func() bool) dialogItem {
	it.hidden = func() bool { return !ok() }
	return it
}

func (m *model) branchNames(remote bool) (out []string) {
	for _, b := range m.refs.branches {
		if b.IsRemote == remote {
			out = append(out, b.Name)
		}
	}
	return out
}

func (m *model) tagNames() (out []string) {
	for _, t := range m.refs.tags {
		out = append(out, t.Name)
	}
	return out
}

func (m *model) remoteNames() (out []string) {
	for _, r := range m.refs.remotes {
		out = append(out, r.Name)
	}
	return out
}

// mainRemote is the remote of the current branch, else origin or the first.
func (m *model) mainRemote() string {
	names := m.remoteNames()
	if up, _, ok := strings.Cut(m.status.Upstream, "/"); ok && slices.Contains(names, up) {
		return up
	}
	if slices.Contains(names, "origin") || len(names) == 0 {
		return "origin"
	}
	return names[0]
}

// commitSummary describes a commit that is loaded, else "".
func (m *model) commitSummary(rev string) string {
	i := m.find(rev)
	if rev == "HEAD" {
		i = m.grid().head
	}
	if i < 0 {
		return short(rev)
	}
	c := &m.rows[i].Commit
	return shortHash(c.Hash) + "  " + c.Subject + "\n" + c.AuthorName + ", " + when(c.AuthorDate)
}

// ---------- push and pull ----------

func (u *ui) askPush() {
	m := u.m
	st := &m.status
	if len(m.refs.remotes) == 0 {
		u.showError("Push", errors.New(tr("There is no remote to push to.")))
		return
	}
	to := &dialogChoice{options: []choice{{"remote", "Remote"}, {"url", "Url"}}, value: "remote", inline: true}
	remote := newCombo("Remote", m.mainRemote(), true, m.remoteNames)
	url := newField("Url", "")
	what := &dialogChoice{options: []choice{{"branch", tr("Push branches")}, {"tags", tr("Push tags")}, {"many", tr("Push multiple branches")}}, value: "branch", inline: true}
	local := newCombo(tr("Branch to push"), st.Branch, true, func() []string { return m.branchNames(false) })
	target := st.Branch
	if _, b, ok := strings.Cut(st.Upstream, "/"); ok && !st.UpstreamGone {
		target = b
	}
	dest := newCombo(tr("to"), target, false, func() (out []string) {
		for _, b := range m.branchNames(true) {
			if name, ok := strings.CutPrefix(b, remote.text()+"/"); ok {
				out = append(out, name)
			}
		}
		return out
	})
	const all = "[ All ]"
	tag := newCombo(tr("Tag to push"), all, true, func() []string { return append([]string{all}, m.tagNames()...) })
	force, includes := newCheck(tr("Force with lease"), false), newCheck(tr("Only if the remote changes were seen (--force-if-includes)"), false)
	includes.disable = func() bool { return !force.value.Value }
	track := newCheck(tr("Track this remote branch"), st.Upstream == "" || st.UpstreamGone)
	subs := newCombo(tr("Submodules"), tr("no check"), true, func() []string { return []string{tr("no check"), "check", "on-demand"} })
	more := newCheck(tr("Show options"), false)
	var many []*dialogCheck
	var manyItems []dialogItem
	for _, b := range m.refs.branches {
		if !b.IsRemote {
			label := b.Name
			if b.Ahead > 0 {
				label += trf(" (%d↑)", b.Ahead)
			}
			c := newCheck(label, b.Ahead > 0 || b.Upstream == "")
			many, manyItems = append(many, c), append(manyItems, check(c))
		}
	}
	is := func(v string) func() bool { return func() bool { return what.value == v } }
	d := &dialog{title: trf("Push (%s)", tildePath(m.root)), ok: "Push", plain: true}
	d.items = []dialogItem{
		group(tr("Push to"), radios(to), field(remote).when(func() bool { return to.value == "remote" }), field(url).when(func() bool { return to.value == "url" }),
			dialogItem{buttons: []button{{id: "push.remotes", icon: "cloud", label: tr("Manage remotes"), do: func() { u.closeDialog(d); u.openRemotes() }}}}),
		radios(what),
		group(tr("Push branches"), field(local), field(dest), check(track), check(more)).when(is("branch")),
		group(tr("Push tags"), field(tag)).when(is("tags")),
		group(tr("Push multiple branches"), manyItems...).when(is("many")),
		group(tr("Options"), check(force), check(includes), field(subs)).when(func() bool { return what.value != "tags" && more.value.Value }),
	}
	d.extra = []button{{id: "push.pull", icon: "pull", label: "Pull", do: func() { u.closeDialog(d); u.askPullDialog() }}}
	d.do = func(*dialog) bool {
		o := git.PushOptions{Remote: remote.text()}
		if to.value == "url" {
			if o.Remote = strings.TrimSpace(url.text()); o.Remote == "" {
				d.err = tr("Enter the address.")
				return false
			}
		}
		switch what.value {
		case "tags":
			o.TagName = tag.text()
			if o.TagName == all {
				o.TagName, o.AllTags = "", true
			}
		case "many":
			for i, name := range m.branchNames(false) {
				if i < len(many) && many[i].value.Value {
					o.Refspecs = append(o.Refspecs, git.PushRefspec{Local: name, Remote: name})
				}
			}
			if len(o.Refspecs) == 0 {
				d.err = tr("No branch is selected.")
				return false
			}
		default:
			b, t := local.text(), strings.TrimSpace(dest.text())
			if b == "" {
				d.err = tr("No branch is selected.")
				return false
			}
			o.SetUpstream = track.value.Value && to.value == "remote"
			if t == "" || t == b {
				o.Branch = b
			} else {
				o.Refspecs = []git.PushRefspec{{Local: b, Remote: t}}
			}
		}
		if what.value != "tags" {
			o.Force = force.value.Value
			o.ForceIfIncludes = o.Force && includes.value.Value
			if s := subs.text(); s == "check" || s == "on-demand" {
				o.RecurseSubmodules = s
			}
		}
		if o.Force {
			u.confirm("Force push", tr("This overwrites the branch on the remote if nobody else has pushed to it."), "Force push", func() { u.runPush(o) })
			return true
		}
		u.runPush(o)
		return true
	}
	u.openDialog(d)
}

func (u *ui) askPullDialog() {
	m := u.m
	from := &dialogChoice{options: []choice{{"remote", "Remote"}, {"url", "URL"}}, value: "remote", inline: true}
	const all = "[ All ]"
	remote := newCombo("Remote", m.mainRemote(), true, func() []string { return append(m.remoteNames(), all) })
	url := newField("URL", "")
	local := newField(tr("Local branch"), m.status.Branch)
	local.disable = func() bool { return true }
	branch := newCombo(tr("Remote branch"), "", false, func() (out []string) {
		for _, b := range m.branchNames(true) {
			if name, ok := strings.CutPrefix(b, remote.text()+"/"); ok {
				out = append(out, name)
			}
		}
		return out
	})
	mode := &dialogChoice{options: []choice{{"merge", tr("Merge remote branch into current branch")},
		{"rebase", tr("Rebase current branch on top of remote branch, creates linear history (use with caution)")},
		{"fetch", tr("Do not merge, only fetch remote changes")}}, value: "merge"}
	fetch := func() bool { return mode.value == "fetch" }
	tags := &dialogChoice{options: []choice{{"", tr("Follow tagopt, if not specified, fetch tags reachable from remote HEAD")}, {"all", tr("Fetch all tags")}},
		disable: func() bool { return !fetch() }}
	prune := newCheck(tr("Prune remote branches"), false)
	stash := newCheck(tr("Auto stash"), false)
	stash.disable = fetch
	d := &dialog{title: trf("Pull (%s)", tildePath(m.root)), ok: "Pull", plain: true}
	d.items = []dialogItem{
		group(tr("Pull from"), radios(from), field(remote).when(func() bool { return from.value == "remote" }), field(url).when(func() bool { return from.value == "url" }),
			dialogItem{buttons: []button{{id: "pull.remotes", icon: "cloud", label: tr("Manage remotes"), do: func() { u.closeDialog(d); u.openRemotes() }}}}),
		group("Branch", field(local), field(branch)),
		group(tr("Merge options"), radios(mode)),
		group(tr("Tag options"), radios(tags)),
		check(prune), check(stash),
	}
	d.extra = []button{
		{id: "pull.solve", label: tr("Solve conflicts"), disabled: len(m.status.Conflicts) == 0, do: func() { u.closeDialog(d); u.openMerge(m.status.Conflicts[0].Path) }},
		{id: "pull.stash", label: tr("Stash changes"), disabled: m.changed() == 0, do: func() { u.closeDialog(d); u.askStash() }},
	}
	d.do = func(*dialog) bool {
		o := git.PullOptions{Remote: remote.text(), Branch: strings.TrimSpace(branch.text()), Mode: mode.value, Prune: prune.value.Value, Autostash: stash.value.Value && !fetch()}
		if from.value == "url" {
			o.Remote, o.URL = "", strings.TrimSpace(url.text())
			if o.URL == "" {
				d.err = tr("Enter the address.")
				return false
			}
		}
		if o.Remote == all {
			if !fetch() {
				d.err = tr("Only a fetch can use all remotes.")
				return false
			}
			o.Remote = ""
		}
		if fetch() && o.URL == "" && o.Branch == "" {
			u.fetchWith(git.FetchOptions{Remote: o.Remote, Prune: o.Prune, Tags: tags.value == "all"})
			return true
		}
		u.pullWith(o)
		return true
	}
	u.openDialog(d)
}

// ---------- branches ----------

// askCheckout chooses a branch; ref = preselected branch.
func (u *ui) askCheckout(ref string) {
	m := u.m
	remote := slices.Contains(m.branchNames(true), ref)
	kind := &dialogChoice{options: []choice{{"local", tr("Local branch")}, {"remote", tr("Remote branch")}}, value: "local", inline: true}
	if remote {
		kind.value = "remote"
	}
	isRemote := func() bool { return kind.value == "remote" }
	branch := newCombo(tr("Select branch"), ref, false, func() []string { return m.branchNames(isRemote()) })
	name := newField(tr("Local branch"), "")
	how := &dialogChoice{options: []choice{{"create", tr("Create local branch with the name below")}, {"reset", tr("Reset local branch with the name below")}, {"detach", tr("Checkout remote branch (detached)")}}, value: "create"}
	changes := &dialogChoice{options: []choice{{"keep", tr("Don't change")}, {"merge", "Merge"}, {"stash", "Stash"}, {"reset", "Reset"}}, value: "keep", inline: true}
	shown := ""
	d := &dialog{title: tr("Checkout branch"), ok: "Checkout", plain: true, items: []dialogItem{
		radios(kind), field(branch),
		group(tr("Remote branch"), radios(how), field(name).when(func() bool { return how.value != "detach" })).when(isRemote),
		group(tr("Local changes"), radios(changes)).when(func() bool { return !isRemote() }),
	}}
	d.tick = func() { // the local name follows the remote branch
		if s := branch.text(); isRemote() && s != shown {
			shown = s
			_, local, _ := strings.Cut(s, "/")
			name.set(local)
		}
	}
	d.do = func(*dialog) bool {
		d.tick()
		ref, local := strings.TrimSpace(branch.text()), strings.TrimSpace(name.text())
		if ref == "" {
			d.err = tr("No branch is selected.")
			return false
		}
		title := "Checkout " + ref
		if isRemote() {
			if how.value != "detach" && local == "" {
				return false
			}
			run := func() {
				m.run(title, u.withEvents(m.git, "beforeCheckout", "afterCheckout", simple(func(ctx context.Context) error {
					return m.git.CheckoutRemoteBranch(ctx, ref, local, how.value)
				})), nil)
			}
			if how.value == "reset" && slices.Contains(m.branchNames(false), local) {
				u.confirm(title, trf("%s is reset to %s. Commits only on the local branch are lost.", local, ref), "Reset", run)
				return true
			}
			run()
			return true
		}
		o := git.CheckoutOptions{Ref: ref, LocalChanges: changes.value, PopStash: true}
		run := func() {
			m.run(title, u.withEvents(m.git, "beforeCheckout", "afterCheckout", func(ctx context.Context, _ func(string)) (git.OpResult, error) {
				return m.git.CheckoutWith(ctx, o)
			}), nil)
		}
		if o.LocalChanges == "reset" && m.changed() > 0 {
			u.confirm(title, tr("All uncommitted changes to tracked files will be lost. This cannot be undone."), "Reset", run)
			return true
		}
		run()
		return true
	}
	u.openDialog(d)
}

// askBranch creates a branch at start ("" = HEAD).
func (u *ui) askBranch(start string) {
	m := u.m
	if start == "" {
		start = "HEAD"
	}
	name, rev := newField(tr("Branch name"), ""), newField(tr("Create branch at this revision"), short(start))
	checkout := newCheck(tr("Checkout after create"), true)
	orphan, wipe := newCheck(tr("Create orphan"), false), newCheck(tr("Clear working directory and index"), false)
	wipe.disable = func() bool { return !orphan.value.Value }
	checkout.disable = func() bool { return orphan.value.Value }
	u.openDialog(&dialog{title: tr("Create branch"), ok: tr("Create branch"), plain: true,
		items: []dialogItem{field(name), field(rev), {text: m.commitSummary(start)}, check(checkout), group("Orphan", check(orphan), check(wipe))},
		do: func(d *dialog) bool {
			n, at, on := strings.TrimSpace(name.text()), strings.TrimSpace(rev.text()), checkout.value.Value
			if prefs.Normalise {
				n = normaliseBranch(n)
			}
			if n == "" {
				return false
			}
			if at == short(start) {
				at = start
			}
			if orphan.value.Value {
				run := func() {
					u.runSimple(tr("Create branch"), func(ctx context.Context) error { return m.git.CreateOrphanBranch(ctx, n, at, wipe.value.Value) })
				}
				if wipe.value.Value {
					u.confirm(tr("Create orphan"), tr("All tracked files are removed from the working directory. Uncommitted changes will be lost."), tr("Create branch"), run)
					return true
				}
				run()
				return true
			}
			u.runSimple(tr("Create branch"), func(ctx context.Context) error { return m.git.CreateBranch(ctx, n, at, on) })
			return true
		}})
}

func (u *ui) askTag(hash string) {
	m := u.m
	name, rev := newField(tr("Tag name"), ""), newField(tr("Create tag at this revision"), short(hash))
	kinds := []string{tr("Lightweight tag"), tr("Annotate"), tr("Sign with default GPG"), tr("Sign with specific GPG")}
	kind := newCombo(tr("Kind"), kinds[0], true, func() []string { return kinds })
	at := func() int { return slices.Index(kinds, kind.text()) }
	keyID, msg := newField(tr("Key ID"), ""), newText(tr("Message"), "")
	remote := m.mainRemote()
	push := newCheck(trf("Push tag to '%s'", remote), false)
	push.disable = func() bool { return len(m.refs.remotes) == 0 }
	u.openDialog(&dialog{title: tr("Create tag"), ok: tr("Create tag"), plain: true,
		items: []dialogItem{field(name), field(rev), {text: m.commitSummary(hash)}, check(push), field(kind),
			field(keyID).when(func() bool { return at() == 3 }), field(msg).when(func() bool { return at() > 0 })},
		do: func(d *dialog) bool {
			o := git.TagOptions{Name: strings.TrimSpace(name.text()), Ref: strings.TrimSpace(rev.text()),
				Kind: []git.TagKind{git.TagLightweight, git.TagAnnotated, git.TagSigned, git.TagSignedKey}[at()]}
			if o.Ref == short(hash) {
				o.Ref = hash
			}
			if o.Name == "" {
				return false
			}
			if at() > 0 {
				if o.Message = strings.TrimSpace(msg.text()); o.Message == "" {
					d.err = tr("Enter a message.")
					return false
				}
			}
			if at() == 3 {
				o.KeyID = strings.TrimSpace(keyID.text())
			}
			also := push.value.Value
			m.run(tr("Create tag"), func(ctx context.Context, onLine func(string)) (git.OpResult, error) {
				if err := m.git.CreateTag(ctx, o); err != nil || !also {
					return git.OpResult{}, err
				}
				return git.OpResult{}, m.git.PushTag(ctx, remote, o.Name, onLine)
			}, nil)
			return true
		}})
}

func (u *ui) askDeleteBranch() {
	m := u.m
	var names []string
	for _, b := range m.refs.branches {
		if !b.IsRemote && !b.IsCurrent {
			names = append(names, b.Name)
		}
	}
	if len(names) == 0 {
		u.openDialog(&dialog{title: tr("Delete branch"), text: tr("There is no other branch.")})
		return
	}
	u.deleteBranch(names[0], names)
}

// deleteBranch asks and deletes; names = the choice offered, nil = only name.
func (u *ui) deleteBranch(name string, names []string) {
	m := u.m
	f := newCombo(tr("Select branches"), name, true, func() []string { return names })
	force := newCheck(tr("Force delete (also when it is not merged)"), false)
	d := &dialog{title: tr("Delete branch"), ok: tr("Delete"), danger: true, items: []dialogItem{field(f), check(force)}}
	if names == nil {
		d.items = []dialogItem{{text: trf("Delete %s?", name)}, check(force)}
	}
	d.do = func(*dialog) bool {
		b, on := f.text(), force.value.Value
		u.runSimple(tr("Delete branch"), func(ctx context.Context) error { return m.git.DeleteBranch(ctx, b, on) })
		return true
	}
	u.openDialog(d)
}

func (u *ui) askDeleteTag() {
	m := u.m
	names := m.tagNames()
	if len(names) == 0 {
		return
	}
	f := newCombo(tr("Select tag"), names[0], true, m.tagNames)
	remote := m.mainRemote()
	also := newCheck(trf("Delete tag also from '%s'", remote), false)
	also.disable = func() bool { return len(m.refs.remotes) == 0 }
	u.openDialog(&dialog{title: tr("Delete tag"), ok: tr("Delete"), danger: true, items: []dialogItem{field(f), check(also)}, do: func(*dialog) bool {
		name, both := f.text(), also.value.Value
		m.run(tr("Delete tag"), func(ctx context.Context, onLine func(string)) (git.OpResult, error) {
			if err := m.git.DeleteTag(ctx, name); err != nil || !both {
				return git.OpResult{}, err
			}
			return git.OpResult{}, m.git.DeleteRemoteTag(ctx, remote, name, onLine)
		}, nil)
		return true
	}})
}

func (u *ui) askMerge(branch string) {
	m := u.m
	others := func() (out []string) {
		for _, b := range m.refs.branches {
			if !b.IsCurrent {
				out = append(out, b.Name)
			}
		}
		return append(out, m.tagNames()...)
	}
	if branch == "" {
		if c := m.commit(); c != nil {
			for _, r := range c.Refs {
				if slices.Contains(others(), r.Name) {
					branch = r.Name
					break
				}
			}
		}
	}
	from := newCombo(tr("Merge branch"), branch, false, others)
	ff := &dialogChoice{options: []choice{{"ff", tr("Keep a single branch line if possible (fast forward)")}, {"no", tr("Always create a new merge commit")}}, value: "ff"}
	stop, more := newCheck(tr("Do not commit"), false), newCheck(tr("Show advanced options"), false)
	squash, unrelated := newCheck(tr("Squash commits"), false), newCheck(tr("Allow unrelated histories"), false)
	auto := tr("automatic")
	strategy := newCombo(tr("Merge strategy"), auto, true, func() []string { return []string{auto, "ort", "recursive", "resolve", "octopus", "ours", "subtree"} })
	msg := newText(tr("Merge message (empty: the standard one)"), "")
	u.openDialog(&dialog{title: tr("Merge branches"), text: tr("Merge another branch into the current branch"), ok: "Merge", plain: true, items: []dialogItem{
		field(from), {text: trf("into current branch: %s", m.status.Branch)}, radios(ff), check(stop), check(more),
		group(tr("Advanced"), check(squash), check(unrelated), field(strategy), field(msg)).when(func() bool { return more.value.Value }),
	}, do: func(d *dialog) bool {
		o := git.MergeOptions{Branch: strings.TrimSpace(from.text()), NoFF: ff.value == "no", NoCommit: stop.value.Value}
		if o.Branch == "" {
			d.err = tr("No branch is selected.")
			return false
		}
		if more.value.Value {
			o.Squash, o.AllowUnrelated, o.Message = squash.value.Value, unrelated.value.Value, strings.TrimSpace(msg.text())
			if s := strategy.text(); s != auto {
				o.Strategy = s
			}
		}
		u.merge(o)
		return true
	}})
}

func (u *ui) merge(o git.MergeOptions) {
	m := u.m
	m.run("Merge "+o.Branch, func(ctx context.Context, _ func(string)) (git.OpResult, error) { return m.git.Merge(ctx, o) }, nil)
}

func (u *ui) askRebase(onto string) {
	m := u.m
	if m.status.Branch == "" {
		u.showError("Rebase", errors.New(tr("You are not on a branch.")))
		return
	}
	f := newCombo(tr("Rebase on"), short(onto), false, func() []string { return append(m.branchNames(false), m.branchNames(true)...) })
	inter, squash := newCheck(tr("Interactive Rebase"), false), newCheck(tr("Autosquash"), false)
	stash, ignore := newCheck(tr("Auto stash"), m.changed() > 0), newCheck(tr("Ignore date"), false)
	same, refs := newCheck(tr("Committer date is author date"), false), newCheck(tr("Update dependent refs"), false)
	ignore.disable = func() bool { return inter.value.Value || same.value.Value }
	same.disable = func() bool { return inter.value.Value || ignore.value.Value }
	ranged, from := newCheck(tr("Specific range"), false), newField(tr("From (exc.)"), "")
	u.openDialog(&dialog{title: "Rebase", text: tr("Rebase current branch on top of another branch") + "\n\n" + trf("Current branch: %s", m.status.Branch), ok: "Rebase", plain: true, items: []dialogItem{
		field(f), check(inter), check(squash), check(stash), check(ignore), check(same), check(refs), check(ranged), field(from).when(func() bool { return ranged.value.Value }),
	}, do: func(d *dialog) bool {
		to := strings.TrimSpace(f.text())
		if to == short(onto) && onto != "" {
			to = onto
		}
		o := git.RebaseOptions{Upstream: to, Autosquash: squash.value.Value, Autostash: stash.value.Value, UpdateRefs: refs.value.Value}
		if ranged.value.Value {
			o.Upstream, o.Onto = strings.TrimSpace(from.text()), to
		}
		if to == "" || o.Upstream == "" {
			d.err = tr("No branch is selected.")
			return false
		}
		if inter.value.Value {
			u.openRebaseWith(o)
			return true
		}
		o.IgnoreDate, o.CommitterDateIsAuthorDate = ignore.value.Value, same.value.Value
		m.run("Rebase", func(ctx context.Context, _ func(string)) (git.OpResult, error) { return m.git.RebaseWith(ctx, o) }, nil)
		return true
	}})
}

// ---------- commits ----------

func (u *ui) askReset(c git.Commit) {
	m := u.m
	mode := &dialogChoice{options: []choice{{"soft", tr("Soft: leave working directory and index untouched")}, {"mixed", tr("Mixed: leave working directory untouched, reset index")},
		{"keep", tr("Keep: update working directory to the commit (abort if there are local changes), reset index")},
		{"merge", tr("Merge: update working directory to the commit and keep local changes (abort if there are conflicts), reset index")},
		{"hard", tr("Hard: reset working directory and index (discard ALL local changes, even uncommitted changes)")}}, value: "mixed"}
	u.openDialog(&dialog{title: tr("Reset current branch"), ok: "OK", wide: true, items: []dialogItem{
		{text: trf("Reset branch '%s' to revision:", m.status.Branch)}, {text: m.commitSummary(c.Hash)}, group(tr("Reset type"), radios(mode)),
	}, do: func(*dialog) bool {
		v := mode.value
		run := func() {
			u.runSimple("Reset "+v, func(ctx context.Context) error { return m.git.ResetTo(ctx, c.Hash, v) })
		}
		if v == "hard" {
			u.confirm("Reset hard", tr("All uncommitted changes to tracked files will be lost. This cannot be undone."), "Reset hard", run)
			return true
		}
		run()
		return true
	}})
}

func (u *ui) askCheckoutCommit(c git.Commit) {
	u.openDialog(&dialog{title: tr("Checkout revision"), ok: "Checkout", text: u.m.commitSummary(c.Hash) + "\n\n" + tr("This detaches HEAD: new commits will not belong to any branch."),
		do: func(*dialog) bool { u.checkout(c.Hash); return true }})
}

func (u *ui) cherryPick(c git.Commit) {
	m := u.m
	auto, ref := newCheck(tr("Automatically create a commit"), true), newCheck(tr("Add commit reference to commit message"), false)
	u.openDialog(&dialog{title: tr("Cherry pick commit"), ok: "Cherry pick", plain: true, items: []dialogItem{{text: tr("Cherry pick this commit:")}, {text: m.commitSummary(c.Hash)}, check(auto), check(ref)},
		do: func(*dialog) bool {
			o := git.CherryPickOptions{Commits: []string{c.Hash}, NoCommit: !auto.value.Value, RecordOrigin: ref.value.Value}
			m.run("Cherry-pick", func(ctx context.Context, _ func(string)) (git.OpResult, error) { return m.git.CherryPickWith(ctx, o) }, nil)
			return true
		}})
}

func (u *ui) askRevert(c git.Commit) {
	m := u.m
	auto := newCheck(tr("Automatically create a commit"), true)
	u.openDialog(&dialog{title: tr("Revert commit"), ok: "Revert", plain: true, items: []dialogItem{{text: tr("Revert this commit:")}, {text: m.commitSummary(c.Hash)}, check(auto)},
		do: func(*dialog) bool {
			o := git.RevertOptions{Commits: []string{c.Hash}, NoCommit: !auto.value.Value}
			m.run("Revert", func(ctx context.Context, _ func(string)) (git.OpResult, error) { return m.git.RevertWith(ctx, o) }, nil)
			return true
		}})
}

// ---------- working directory ----------

func (u *ui) askResetAll() {
	m := u.m
	clean := newCheck(tr("Also delete untracked files"), false)
	u.openDialog(&dialog{title: tr("Reset changes"), text: tr("Are you sure you want to reset your changes? This will delete any uncommitted work."), ok: "Reset", danger: true,
		items: []dialogItem{check(clean)}, do: func(*dialog) bool {
			also := clean.value.Value
			u.runSimple(tr("Reset changes"), func(ctx context.Context) error {
				if err := m.git.ResetTo(ctx, "HEAD", "hard"); err != nil || !also {
					return err
				}
				st, err := m.git.Status(ctx)
				if err != nil {
					return err
				}
				var paths []string
				for _, f := range st.Unstaged {
					if f.State == git.StateUntracked {
						paths = append(paths, f.Path)
					}
				}
				if len(paths) == 0 {
					return nil
				}
				return m.git.DeleteFiles(paths)
			})
			return true
		}})
}

// askResetUnstaged throws away the changes of tracked files that are not staged.
func (u *ui) askResetUnstaged() {
	var paths []string
	for _, f := range u.m.status.Unstaged {
		if f.State != git.StateUntracked {
			paths = append(paths, f.Path)
		}
	}
	if len(paths) == 0 {
		u.openDialog(&dialog{title: tr("Reset unstaged changes"), text: tr("No changes")})
		return
	}
	u.askDiscard(paths)
}

func (u *ui) stashNow(o git.StashOptions) {
	m := u.m
	m.run("Stash", simple(func(ctx context.Context) error { return m.git.StashSave(ctx, o) }), nil)
}

func (u *ui) stashApply(s git.Stash, pop bool) {
	m, title := u.m, "Stash apply"
	if pop {
		title = "Stash pop"
	}
	m.run(title, func(ctx context.Context, _ func(string)) (git.OpResult, error) {
		if err := sameStash(ctx, m.git, s); err != nil {
			return git.OpResult{}, err
		}
		return m.git.StashApply(ctx, s.Index, pop, false)
	}, nil)
}

func (u *ui) askDrop(s git.Stash) {
	m := u.m
	u.confirmIf(prefs.AskDrop, "Drop stash", trf("Delete %s?", s.Ref+"\n"+s.Message), "Drop", func() {
		u.runSimple("Stash drop", func(ctx context.Context) error {
			if err := sameStash(ctx, m.git, s); err != nil {
				return err
			}
			return m.git.StashDrop(ctx, s.Index)
		})
	})
}

// ---------- clone and init ----------

func (u *ui) askClone() {
	url, dest := newField(tr("Repository to clone"), ""), newField(tr("Destination"), "")
	if u.m != nil {
		dest.set(filepath.Dir(u.m.root))
	}
	if prefs.CloneDir != "" {
		dest.set(prefs.CloneDir)
	}
	dest.browse = u.browse(dest)
	sub, branch := newField(tr("Subdirectory to create"), ""), newField("Branch", "")
	kind := &dialogChoice{options: []choice{{"", tr("Personal repository")}, {"bare", tr("Public repository, no working directory (--bare)")}}}
	subs, full := newCheck(tr("Initialize all submodules"), true), newCheck(tr("Download full history"), true)
	dir := func() string {
		d, s := strings.TrimSpace(dest.text()), strings.TrimSpace(sub.text())
		if d == "" || s == "" {
			return ""
		}
		return filepath.Join(d, s)
	}
	shown := ""
	d := &dialog{title: tr("Clone"), ok: tr("Clone"), plain: true, items: []dialogItem{field(url), field(dest), field(sub), field(branch),
		{dynamic: func() string {
			p := dir()
			if p == "" {
				p = "…"
			}
			return tr("The repository will be cloned to a new directory located here:") + "\n" + p
		}},
		group(tr("Repository type"), radios(kind)), check(subs), check(full)}}
	d.tick = func() { // the folder is named after the repository
		if s := strings.TrimSpace(url.text()); s != shown {
			shown = s
			s = strings.TrimRight(s, `/\`)
			sub.set(strings.TrimSuffix(s[strings.LastIndexAny(s, `/:\`)+1:], ".git"))
		}
	}
	d.do = func(*dialog) bool {
		d.tick()
		o := git.CloneOptions{URL: strings.TrimSpace(url.text()), Directory: dir(), Branch: strings.TrimSpace(branch.text()), Recursive: subs.value.Value, Bare: kind.value == "bare"}
		if !full.value.Value {
			o.Depth = 1
		}
		if o.URL == "" || o.Directory == "" {
			d.err = tr("Enter the URL and the folder.")
			return false
		}
		u.runClone(o)
		return true
	}
	u.openDialog(d)
}

func (u *ui) askInit() {
	dir := newField(tr("Directory"), "")
	dir.browse = u.browse(dir)
	kind := &dialogChoice{options: []choice{{"", tr("Personal repository")}, {"bare", tr("Public repository, no working directory (--bare)")}}}
	u.openDialog(&dialog{title: tr("Create new repository"), ok: tr("Create"), plain: true, items: []dialogItem{field(dir), group(tr("Repository type"), radios(kind))}, do: func(d *dialog) bool {
		path, bare := strings.TrimSpace(dir.text()), kind.value == "bare"
		if path == "" {
			return false
		}
		if err := (&git.Runner{}).Init(u.ctx, path, bare); err != nil {
			d.err = err.Error()
			return false
		}
		if bare { // there is nothing to show
			u.openDialog(&dialog{title: tr("Create new repository"), text: trf("%s was created.", path)})
			return true
		}
		u.openOrExplain(path)
		return true
	}})
}
