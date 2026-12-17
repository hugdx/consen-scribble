package main

import "consen-scribble/internal/git"

func (a *App) ListBranches() ([]git.Branch, error) {
	r, err := a.repo()
	if err != nil {
		return []git.Branch{}, err
	}
	return r.ListBranches(a.ctx)
}

func (a *App) ListTags() ([]git.Tag, error) {
	r, err := a.repo()
	if err != nil {
		return []git.Tag{}, err
	}
	return r.ListTags(a.ctx)
}

func (a *App) CreateBranch(name, startPoint string, checkout bool) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	if !checkout {
		return r.CreateBranch(a.ctx, name, startPoint, false)
	}
	if err := a.beforeEventTimed(r, "beforeCheckout"); err != nil {
		return err
	}
	err = r.CreateBranch(a.ctx, name, startPoint, true)
	if err == nil {
		a.afterEvent(r, "afterCheckout")
	}
	return err
}

// Checkout switches to a branch, tag or commit. A remote branch "origin/x"
// creates a tracking local branch "x" if it does not exist.
func (a *App) Checkout(ref string) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	if err := a.beforeEventTimed(r, "beforeCheckout"); err != nil {
		return err
	}
	err = r.Checkout(a.ctx, ref)
	if err == nil {
		a.afterEvent(r, "afterCheckout")
	}
	return err
}

// CheckoutWith switches to ref and applies the chosen handling of local changes.
func (a *App) CheckoutWith(opts git.CheckoutOptions) (git.OpResult, error) {
	r, err := a.repo()
	if err != nil {
		return git.OpResult{}, err
	}
	if err := a.beforeEventTimed(r, "beforeCheckout"); err != nil {
		return git.OpResult{Conflicts: []string{}}, err
	}
	res, err := r.CheckoutWith(a.ctx, opts)
	if err == nil && res.Success {
		a.afterEvent(r, "afterCheckout")
	}
	return res, err
}

// CreateOrphanBranch creates a history-less branch and switches to it.
func (a *App) CreateOrphanBranch(name, start string, clear bool) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	if err := a.beforeEventTimed(r, "beforeCheckout"); err != nil {
		return err
	}
	err = r.CreateOrphanBranch(a.ctx, name, start, clear)
	if err == nil {
		a.afterEvent(r, "afterCheckout")
	}
	return err
}

func (a *App) DeleteBranch(name string, force bool) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	return r.DeleteBranch(a.ctx, name, force)
}

func (a *App) RenameBranch(oldName, newName string) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	return r.RenameBranch(a.ctx, oldName, newName)
}

func (a *App) Merge(opts git.MergeOptions) (git.OpResult, error) {
	r, err := a.repo()
	if err != nil {
		return git.OpResult{}, err
	}
	return r.Merge(a.ctx, opts)
}

func (a *App) CherryPick(opts git.CherryPickOptions) (git.OpResult, error) {
	r, err := a.repo()
	if err != nil {
		return git.OpResult{}, err
	}
	return r.CherryPickWith(a.ctx, opts)
}

func (a *App) Revert(opts git.RevertOptions) (git.OpResult, error) {
	r, err := a.repo()
	if err != nil {
		return git.OpResult{}, err
	}
	return r.RevertWith(a.ctx, opts)
}

// ContinueOperation / AbortOperation / SkipOperation act on whatever
// merge/rebase/cherry-pick/revert is in progress (see Status.State).
func (a *App) ContinueOperation() (git.OpResult, error) {
	r, err := a.repo()
	if err != nil {
		return git.OpResult{}, err
	}
	return r.ContinueOperation(a.ctx)
}

func (a *App) AbortOperation() error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	return r.AbortOperation(a.ctx)
}

func (a *App) SkipOperation() (git.OpResult, error) {
	r, err := a.repo()
	if err != nil {
		return git.OpResult{}, err
	}
	return r.SkipOperation(a.ctx)
}

// ResetTo resets the current branch; mode is "soft", "mixed", "hard", "merge" or "keep".
func (a *App) ResetTo(hash, mode string) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	return r.ResetTo(a.ctx, hash, mode)
}

func (a *App) CreateTag(opts git.TagOptions) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	return r.CreateTag(a.ctx, opts)
}

func (a *App) DeleteTag(name string) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	return r.DeleteTag(a.ctx, name)
}

func (a *App) ListStashes() ([]git.Stash, error) {
	r, err := a.repo()
	if err != nil {
		return []git.Stash{}, err
	}
	return r.ListStashes(a.ctx)
}

func (a *App) StashSave(opts git.StashOptions) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	return r.StashSave(a.ctx, opts)
}

func (a *App) StashApply(index int, pop, restoreIndex bool) (git.OpResult, error) {
	r, err := a.repo()
	if err != nil {
		return git.OpResult{}, err
	}
	return r.StashApply(a.ctx, index, pop, restoreIndex)
}

// StashBranch creates a branch from a stash and drops the stash.
func (a *App) StashBranch(index int, name string) (git.OpResult, error) {
	r, err := a.repo()
	if err != nil {
		return git.OpResult{}, err
	}
	return r.StashBranch(a.ctx, index, name)
}

func (a *App) StashRename(index int, message string) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	return r.StashRename(a.ctx, index, message)
}

func (a *App) StashClear() error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	return r.StashClear(a.ctx)
}

func (a *App) StashDrop(index int) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	return r.StashDrop(a.ctx, index)
}

// ResolveCommit: the full hash of the commit a revision names ("Go to commit").
func (a *App) ResolveCommit(rev string) (string, error) {
	r, err := a.repo()
	if err != nil {
		return "", err
	}
	return r.ResolveCommit(a.ctx, rev)
}

// CheckoutRemoteBranch: mode "create" (new tracking branch `local`), "reset" (reset `local` to it) or "detach".
func (a *App) CheckoutRemoteBranch(ref, local, mode string) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	if err := a.beforeEventTimed(r, "beforeCheckout"); err != nil {
		return err
	}
	err = r.CheckoutRemoteBranch(a.ctx, ref, local, mode)
	if err == nil {
		a.afterEvent(r, "afterCheckout")
	}
	return err
}

func (a *App) SetUpstream(branch, upstream string) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	return r.SetUpstream(a.ctx, branch, upstream)
}

func (a *App) UnsetUpstream(branch string) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	return r.UnsetUpstream(a.ctx, branch)
}

// DeleteBranches deletes several local branches and reports each failure.
func (a *App) DeleteBranches(names []string, force bool) (git.DeleteBranchesResult, error) {
	r, err := a.repo()
	if err != nil {
		return git.DeleteBranchesResult{Deleted: []string{}, Failed: []git.BranchDeleteFailure{}}, err
	}
	return r.DeleteBranches(a.ctx, names, force)
}

// MergedBranches lists local branches merged into `into` ("" = HEAD).
func (a *App) MergedBranches(into string) ([]string, error) {
	r, err := a.repo()
	if err != nil {
		return []string{}, err
	}
	return r.MergedBranches(a.ctx, into)
}

func (a *App) VerifyTag(name string) (git.TagVerification, error) {
	r, err := a.repo()
	if err != nil {
		return git.TagVerification{}, err
	}
	return r.VerifyTag(a.ctx, name)
}
