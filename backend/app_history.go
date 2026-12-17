package main

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"consen-scribble/internal/git"
)

// Graph lane state is kept per (repo root, query) so successive pages
// (Skip > 0) continue the layout of the previous page; Skip == 0 resets it.
var (
	graphMu     sync.Mutex
	graphStates = map[string]*git.GraphState{}
)

func graphKey(root string, o git.LogOptions) string {
	o.Skip, o.Limit = 0, 0
	b, _ := json.Marshal(o)
	return root + "\x00" + string(b)
}

// GetLog returns one page of commits with graph layout.
func (a *App) GetLog(opts git.LogOptions) (git.LogPage, error) {
	r, err := a.repo()
	if err != nil {
		return git.LogPage{}, err
	}
	key := graphKey(r.Dir, opts)
	graphMu.Lock()
	defer graphMu.Unlock() // serialise so paging order is preserved
	st := graphStates[key]
	if opts.Skip == 0 || st == nil || st.Rows != opts.Skip {
		// Fresh query, or pages requested out of order (e.g. a stale request
		// after a reload): rebuild the lane state for the rows before Skip.
		st = &git.GraphState{}
		graphStates[key] = st
		if opts.Skip > 0 {
			prefix := opts
			prefix.Skip, prefix.Limit = 0, opts.Skip
			if _, err := r.LogWithState(a.ctx, prefix, st); err != nil {
				return git.LogPage{}, err
			}
		}
		if len(graphStates) > 32 { // bound memory
			for k := range graphStates {
				if k != key {
					delete(graphStates, k)
				}
			}
		}
	}
	return r.LogWithState(a.ctx, opts, st)
}

// GetUserEmail returns the configured user.email ("" when unset).
func (a *App) GetUserEmail() string {
	r, err := a.repo()
	if err != nil {
		return ""
	}
	return r.UserEmail(a.ctx)
}

// GetCommitDetail returns commit metadata and changed files (vs first parent).
func (a *App) GetCommitDetail(hash string) (git.CommitDetail, error) {
	r, err := a.repo()
	if err != nil {
		return git.CommitDetail{}, err
	}
	return r.CommitDetail(a.ctx, hash)
}

// GetCommitFileDiff returns the diff of one file in a commit (opts.Parent picks the base).
func (a *App) GetCommitFileDiff(hash, path string, opts git.DiffOptions) (git.FileDiff, error) {
	r, err := a.repo()
	if err != nil {
		return git.FileDiff{}, err
	}
	return r.CommitFileDiffWith(a.ctx, hash, path, opts)
}

// GetCommitFiles lists the files a commit changes vs the chosen parent
// (0/1 first, n-th, -1 combined).
func (a *App) GetCommitFiles(hash string, parent int) ([]git.FileChange, error) {
	r, err := a.repo()
	if err != nil {
		return nil, err
	}
	return r.CommitFiles(a.ctx, hash, parent)
}

// GetTree lists every file in the tree of a revision.
func (a *App) GetTree(rev string) ([]git.TreeEntry, error) {
	r, err := a.repo()
	if err != nil {
		return nil, err
	}
	return r.ListTree(a.ctx, rev)
}

// GetFileContent returns one file's content at a revision.
func (a *App) GetFileContent(rev, path string) (git.FileContent, error) {
	r, err := a.repo()
	if err != nil {
		return git.FileContent{}, err
	}
	return r.FileContent(a.ctx, rev, path)
}

// CompareFiles lists the files changed from base to target ("" = working tree).
func (a *App) CompareFiles(base, target string) ([]git.FileChange, error) {
	r, err := a.repo()
	if err != nil {
		return nil, err
	}
	return r.CompareFiles(a.ctx, base, target)
}

// CompareFileDiff returns the diff of one file between two revisions (or the working tree).
func (a *App) CompareFileDiff(base, target, path, oldPath string, opts git.DiffOptions) (git.FileDiff, error) {
	r, err := a.repo()
	if err != nil {
		return git.FileDiff{}, err
	}
	return r.CompareFileDiff(a.ctx, base, target, path, oldPath, opts)
}

// MergeBase returns the best common ancestor of two revisions.
func (a *App) MergeBase(x, y string) (string, error) {
	r, err := a.repo()
	if err != nil {
		return "", err
	}
	return r.MergeBase(a.ctx, x, y)
}

// RangeDiff compares the commit series x...y.
func (a *App) RangeDiff(x, y string) ([]git.RangeDiffEntry, error) {
	r, err := a.repo()
	if err != nil {
		return nil, err
	}
	return r.RangeDiff(a.ctx, x, y)
}

// GetBlob reads one side of a file for image/binary previews (rev "" = working
// tree, ":" = index). Data is only returned for files up to git.MaxBlobData.
func (a *App) GetBlob(rev, path string, withData bool) (git.Blob, error) {
	r, err := a.repo()
	if err != nil {
		return git.Blob{}, err
	}
	return r.Blob(a.ctx, rev, path, withData)
}

// ListDifftools returns the configured and available external diff tools.
func (a *App) ListDifftools() ([]string, error) {
	r, err := a.repo()
	if err != nil {
		return nil, err
	}
	return r.ListDifftools(a.ctx)
}

// RunDifftool starts the external diff tool. It does not wait for the tool to
// be closed: failures within the first moments (no tool configured, tool not
// found, no terminal) are returned, a tool that keeps running is left alone.
func (a *App) RunDifftool(opts git.DifftoolOptions) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- r.RunDifftool(a.ctx, opts) }()
	select {
	case err := <-done:
		return err
	case <-time.After(3 * time.Second):
		return nil
	}
}

// GetSignature returns the GPG verification of a commit.
func (a *App) GetSignature(hash string) (git.Signature, error) {
	r, err := a.repo()
	if err != nil {
		return git.Signature{}, err
	}
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second) // a stuck gpg-agent must not hang the UI
	defer cancel()
	return r.Signature(ctx, hash)
}

// GetNotes returns the git note of a commit ("" when none).
func (a *App) GetNotes(hash string) (string, error) {
	r, err := a.repo()
	if err != nil {
		return "", err
	}
	return r.Notes(a.ctx, hash)
}

// SetNote adds or replaces the git note of a commit.
func (a *App) SetNote(hash, text string) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	return r.SetNote(a.ctx, hash, text)
}

// RemoveNote deletes the git note of a commit.
func (a *App) RemoveNote(hash string) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	return r.RemoveNote(a.ctx, hash)
}

// ContainedIn lists the refs containing a commit and its nearest tag.
func (a *App) ContainedIn(hash string) (git.Containment, error) {
	r, err := a.repo()
	if err != nil {
		return git.Containment{}, err
	}
	return r.ContainedIn(a.ctx, hash)
}
