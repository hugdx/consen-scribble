package main

import "consen-scribble/internal/git"

// GetStatus returns branch info plus staged/unstaged/conflicted files.
func (a *App) GetStatus() (git.Status, error) {
	r, err := a.repo()
	if err != nil {
		return git.Status{}, err
	}
	return r.Status(a.ctx)
}

// GetWorkingDiff returns the diff of one file: index vs HEAD (staged=true)
// or worktree vs index (staged=false; untracked files shown as all-added).
func (a *App) GetWorkingDiff(path string, staged bool, opts git.DiffOptions) (git.FileDiff, error) {
	r, err := a.repo()
	if err != nil {
		return git.FileDiff{}, err
	}
	return r.WorkingDiffWith(a.ctx, path, staged, opts)
}

func (a *App) Stage(paths []string) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	return r.Stage(a.ctx, paths)
}

func (a *App) Unstage(paths []string) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	return r.Unstage(a.ctx, paths)
}

func (a *App) StageAll() error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	return r.StageAll(a.ctx)
}

func (a *App) UnstageAll() error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	return r.UnstageAll(a.ctx)
}

// Discard reverts worktree changes for paths (untracked files are deleted).
func (a *App) Discard(paths []string) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	return r.Discard(a.ctx, paths)
}

// ApplyPatch applies a unified patch (hunk/line staging).
// cached=true applies to the index; reverse=true reverses it.
func (a *App) ApplyPatch(patch string, cached, reverse bool) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	return r.ApplyPatch(a.ctx, patch, cached, reverse)
}

// Commit creates a commit and returns its hash.
func (a *App) Commit(opts git.CommitOptions) (string, error) {
	r, err := a.repo()
	if err != nil {
		return "", err
	}
	if err := a.beforeEventTimed(r, "beforeCommit"); err != nil {
		return "", err
	}
	hash, err := r.Commit(a.ctx, opts)
	if err == nil {
		a.afterEvent(r, "afterCommit")
	}
	return hash, err
}

// LastCommitMessage returns HEAD's full message (for amend).
func (a *App) LastCommitMessage() (string, error) {
	r, err := a.repo()
	if err != nil {
		return "", err
	}
	return r.LastCommitMessage(a.ctx)
}

// RecentCommitMessages returns the messages of the last n commits (newest first, no duplicates).
func (a *App) RecentCommitMessages(n int) ([]string, error) {
	r, err := a.repo()
	if err != nil {
		return nil, err
	}
	return r.RecentCommitMessages(a.ctx, n)
}

// CommitTemplate returns the content of the commit.template file ("" when unset).
func (a *App) CommitTemplate() (string, error) {
	r, err := a.repo()
	if err != nil {
		return "", err
	}
	return r.CommitTemplate(a.ctx)
}

// UndoLastCommit resets HEAD~1 softly and returns the undone message.
func (a *App) UndoLastCommit() (string, error) {
	r, err := a.repo()
	if err != nil {
		return "", err
	}
	return r.UndoLastCommit(a.ctx)
}

// ResetToHead discards staged and unstaged changes of paths (files not in
// HEAD are deleted).
func (a *App) ResetToHead(paths []string) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	return r.ResetToHead(a.ctx, paths)
}

// DeleteFiles deletes files from the working tree.
func (a *App) DeleteFiles(paths []string) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	return r.DeleteFiles(paths)
}

// AddIgnorePatterns appends patterns to .gitignore (exclude=false) or
// .git/info/exclude (exclude=true).
func (a *App) AddIgnorePatterns(patterns []string, exclude bool) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	return r.AddIgnorePatterns(a.ctx, patterns, exclude)
}

// SetAssumeUnchanged sets or clears the assume-unchanged flag of tracked files.
func (a *App) SetAssumeUnchanged(paths []string, on bool) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	return r.SetAssumeUnchanged(a.ctx, paths, on)
}

// SetSkipWorktree sets or clears the skip-worktree flag of tracked files.
func (a *App) SetSkipWorktree(paths []string, on bool) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	return r.SetSkipWorktree(a.ctx, paths, on)
}

// ListFlaggedFiles lists files marked assume-unchanged or skip-worktree.
func (a *App) ListFlaggedFiles() ([]git.FlaggedFile, error) {
	r, err := a.repo()
	if err != nil {
		return nil, err
	}
	return r.ListFlaggedFiles(a.ctx)
}

// CleanPreview lists the untracked/ignored items `git clean` would delete.
func (a *App) CleanPreview(opts git.CleanOptions) ([]string, error) {
	r, err := a.repo()
	if err != nil {
		return nil, err
	}
	return r.CleanPreview(a.ctx, opts)
}

// Clean deletes exactly the listed paths (those shown by CleanPreview).
func (a *App) Clean(opts git.CleanOptions) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	return r.Clean(a.ctx, opts)
}

// ListIgnored returns ignored files (fully ignored directories collapsed).
func (a *App) ListIgnored() ([]git.FileChange, error) {
	r, err := a.repo()
	if err != nil {
		return []git.FileChange{}, err
	}
	return r.ListIgnored(a.ctx)
}

// StageIgnored force-adds ignored paths to the index.
func (a *App) StageIgnored(paths []string) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	return r.StageIgnored(a.ctx, paths)
}

// MoveFile renames/moves oldPath to newPath (git mv for tracked, OS rename for untracked).
func (a *App) MoveFile(oldPath, newPath string) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	return r.MoveFile(a.ctx, oldPath, newPath)
}

// StopTracking removes paths from the index (git rm --cached) without deleting
// them from the working tree.
func (a *App) StopTracking(paths []string) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	return r.StopTracking(a.ctx, paths)
}

// CheckoutFileFromRevision checks out a single file from rev into the working
// tree (cherry-pick changes of one file).
func (a *App) CheckoutFileFromRevision(rev, path string) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	return r.CheckoutPathFromRevision(a.ctx, rev, path)
}
