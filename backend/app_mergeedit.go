package main

import (
	"fmt"

	"consen-scribble/internal/git"
)

// Bindings for the built-in merge editor.

// MergeDocument reads a conflicted file from its three stages and merges them
// into chunks. A case the editor cannot handle returns Supported == false with
// the reason. root must be the open repository.
func (a *App) MergeDocument(root, path string) (git.MergeDocument, error) {
	r, err := a.repo()
	if err != nil {
		return git.MergeDocument{Chunks: []git.MergeChunk{}}, err
	}
	if !git.SamePath(root, r.Dir) {
		return git.MergeDocument{Chunks: []git.MergeChunk{}}, fmt.Errorf("the repository changed; the merge document for %s was not loaded", path)
	}
	return r.MergeDocument(a.ctx, path)
}

// SaveMergeResult writes the merge result for path and, with markResolved,
// stages it. root must be the open repository: a delayed save must not land in
// another repository.
func (a *App) SaveMergeResult(root, path, text string, markResolved bool) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	if !git.SamePath(root, r.Dir) {
		return fmt.Errorf("the repository changed; the merge result for %s was not saved", path)
	}
	return r.SaveMergeResult(a.ctx, path, text, markResolved)
}
