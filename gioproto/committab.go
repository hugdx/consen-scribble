package main

import (
	"context"
	"errors"
	"strings"

	"consen-scribble/internal/git"
)

// lineItems are the actions on the lines selected in the worktree diff.
func (u *ui) lineItems() []menuItem {
	none := len(u.work.picked(false)) == 0 || u.m.op != nil
	if u.m.workSide {
		return []menuItem{
			{label: tr("Unstage lines"), disabled: none, do: func() { u.applyLines(false, true, true) }},
			{label: tr("Unstage hunk"), disabled: none, do: func() { u.applyLines(true, true, true) }}}
	}
	return []menuItem{
		{label: tr("Stage lines"), disabled: none, do: func() { u.applyLines(false, true, false) }},
		{label: tr("Stage hunk"), disabled: none, do: func() { u.applyLines(true, true, false) }},
		{label: tr("Discard lines…"), danger: true, disabled: none, do: func() { u.applyLines(false, false, true) }},
		{label: tr("Discard hunk…"), danger: true, disabled: none, do: func() { u.applyLines(true, false, true) }}}
}

// applyLines applies the selected lines to the index, or (cached false)
// removes them from the working file.
func (u *ui) applyLines(hunks, cached, reverse bool) {
	m := u.m
	if m.work == nil || prefs.DiffWhitespace != "" {
		return
	}
	title := tr("Stage lines")
	if !cached {
		title = tr("Discard lines")
	} else if reverse {
		title = tr("Unstage lines")
	}
	patch, err := linePatch(m.work.src, u.work.picked(hunks), reverse)
	if err == nil && patch == "" {
		err = errors.New(tr("No changed line is selected."))
	}
	if err != nil {
		u.showError(title, err)
		return
	}
	do := func() {
		m.run(title, simple(func(ctx context.Context) error { return m.git.ApplyPatch(ctx, patch, cached, reverse) }), nil)
	}
	if cached {
		do()
		return
	}
	u.confirm(title, trf("The selected changes in %s will be lost. This cannot be undone.", m.workPath), tr("Discard"), do)
}

func (u *ui) loadLastMessage() {
	m := u.m
	go func() {
		s, err := m.git.LastCommitMessage(m.ctx)
		m.post(func() {
			if err == nil && u.m == m && u.amend.Value && u.message.Len() == 0 {
				u.message.SetText(strings.TrimSpace(s))
			}
		})
	}()
}

func (u *ui) commit(push bool) {
	m := u.m
	msg, amend := u.message.Text(), u.amend.Value
	switch {
	case strings.TrimSpace(msg) == "":
		u.showError("Commit", errors.New(tr("Enter a commit message.")))
		return
	case len(m.status.Staged) == 0 && !amend && m.status.State == git.RepoClean:
		u.showError("Commit", errors.New(tr("Nothing is staged.")))
		return
	}
	switch {
	case amend && prefs.AskAmend:
		u.confirm(tr("Amend commit"), tr("This replaces the last commit. Do not do it when others already have it."), tr("Amend commit"), func() { u.commitNow(push) })
	case m.status.Detached && prefs.AskDetached:
		u.confirm("Commit", tr("You are not on a branch. The commit can be lost when you check out something else."), "Commit", func() { u.commitNow(push) })
	default:
		u.commitNow(push)
	}
}

func (u *ui) commitNow(push bool) {
	m := u.m
	msg, amend := u.message.Text(), u.amend.Value
	if prefs.SecondLine {
		msg = secondLine(msg)
	}
	opts := u.commitOpts
	opts.Message, opts.Amend = msg, amend
	m.run("Commit", u.withEvents(m.git, "beforeCommit", "afterCommit", simple(func(ctx context.Context) error {
		_, err := m.git.Commit(ctx, opts)
		return err
	})), func() { // runs while this repository is on screen
		u.message.SetText("")
		u.amend.Value = amend && prefs.RememberAmend
		m.wantHash = "" // select the new commit, not the old one
		m.selected, m.art = -1, 0
		u.commitOpts.Author = "" // only for this commit
		if prefs.CloseCommit && u.tab == tabCommit {
			u.closeCommitTab()
		}
		if push && amend && prefs.PushLease && m.status.Upstream != "" {
			u.runPush(git.PushOptions{Force: true})
		} else if push {
			u.push()
		}
	})
}
