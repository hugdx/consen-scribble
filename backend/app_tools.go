package main

import "consen-scribble/internal/git"

// ObsoleteBranches lists branches merged into opts.Into that are safe to delete.
func (a *App) ObsoleteBranches(opts git.ObsoleteOptions) ([]git.ObsoleteBranch, error) {
	r, err := a.repo()
	if err != nil {
		return []git.ObsoleteBranch{}, err
	}
	return r.ObsoleteBranches(a.ctx, opts)
}

// DeleteMergedBranches deletes local branches after re-checking they are merged into `into`.
func (a *App) DeleteMergedBranches(into string, names []string) (git.DeleteBranchesResult, error) {
	r, err := a.repo()
	if err != nil {
		return git.DeleteBranchesResult{Deleted: []string{}, Failed: []git.BranchDeleteFailure{}}, err
	}
	return r.DeleteMergedBranches(a.ctx, into, names)
}

// CreateTrackingBranches creates local branches for the remote's branches.
func (a *App) CreateTrackingBranches(remote string) (git.TrackingResult, error) {
	r, err := a.repo()
	if err != nil {
		return git.TrackingResult{Created: []string{}, Skipped: []git.TrackingSkip{}}, err
	}
	return r.CreateTrackingBranches(a.ctx, remote)
}

// LargeFiles lists the biggest blobs in the object store; a cancellable operation.
func (a *App) LargeFiles(opID string, minBytes int64) (git.LargeFilesResult, error) {
	r, err := a.repo()
	if err != nil {
		return git.LargeFilesResult{Blobs: []git.LargeBlob{}}, err
	}
	ctx, onLine, finish := a.beginOp(opID)
	res, err := r.LargeFiles(ctx, minBytes, onLine)
	if res.Blobs == nil {
		res.Blobs = []git.LargeBlob{}
	}
	return res, finish(err)
}

// BlobCommits lists the commits that add or remove a blob.
func (a *App) BlobCommits(hash string, limit int) ([]git.BlobCommit, error) {
	r, err := a.repo()
	if err != nil {
		return []git.BlobCommit{}, err
	}
	return r.BlobCommits(a.ctx, hash, limit)
}
