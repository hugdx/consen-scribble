package main

import (
	"os"
	"path/filepath"
	"strings"

	"consen-scribble/internal/git"
	"consen-scribble/internal/recent"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// Bindings for the Resolve merge conflicts dialog.

// ListConflicts returns the unmerged paths with their base/local/remote stages.
func (a *App) ListConflicts() ([]git.Conflict, error) {
	r, err := a.repo()
	if err != nil {
		return nil, err
	}
	return r.Conflicts(a.ctx)
}

// ResolveConflictsWith takes side ("local", "remote" or "base") for each path.
func (a *App) ResolveConflictsWith(paths []string, side string) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	return r.ResolveConflictsWith(a.ctx, paths, side)
}

// MarkConflictsResolved stages paths as they are in the working tree.
func (a *App) MarkConflictsResolved(paths []string) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	return r.MarkResolved(a.ctx, paths)
}

// ReadConflictFile returns the working-tree content of a conflicted file.
func (a *App) ReadConflictFile(path string) (git.ConflictFile, error) {
	r, err := a.repo()
	if err != nil {
		return git.ConflictFile{}, err
	}
	full, err := a.resolve(path)
	if err != nil {
		return git.ConflictFile{}, err
	}
	return r.ConflictFileText(full, path)
}

// sideFileName names a stage's temporary copy like git mergetool does:
// "name_LOCAL.ext".
func sideFileName(path, side string) string {
	base := filepath.Base(filepath.FromSlash(path))
	ext := filepath.Ext(base)
	return strings.TrimSuffix(base, ext) + "_" + strings.ToUpper(side) + ext
}

// OpenConflictSide opens the local, remote or base version of a conflicted
// file (saved to a temporary file) with its default application.
func (a *App) OpenConflictSide(path, side string) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	dir := filepath.Join(os.TempDir(), recent.ConfigDirName, "conflicts")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	dest := filepath.Join(dir, sideFileName(path, side))
	if err := r.SaveConflictSide(a.ctx, path, side, dest); err != nil {
		return err
	}
	return openDefault(dest)
}

// SaveConflictSideAs asks where to save the local, remote or base version of
// a conflicted file. Returns the chosen file, or "" if cancelled.
func (a *App) SaveConflictSideAs(path, side string) (string, error) {
	r, err := a.repo()
	if err != nil {
		return "", err
	}
	full, err := a.resolve(path)
	if err != nil {
		return "", err
	}
	name := sideFileName(path, side)
	filters := []runtime.FileFilter{}
	if ext := filepath.Ext(name); ext != "" {
		filters = append(filters, runtime.FileFilter{DisplayName: "Current format (*" + ext + ")", Pattern: "*" + ext})
	}
	filters = append(filters, runtime.FileFilter{DisplayName: "All files (*.*)", Pattern: "*"})
	dest, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title: "Save " + side + " as", DefaultDirectory: filepath.Dir(full), DefaultFilename: name, Filters: filters,
	})
	if err != nil || dest == "" {
		return "", err
	}
	return dest, r.SaveConflictSide(a.ctx, path, side, dest)
}

// MergeToolName returns the configured merge tool ("" when none).
func (a *App) MergeToolName() string {
	r, err := a.repo()
	if err != nil {
		return ""
	}
	return r.MergeToolName(a.ctx)
}

// RunMergeTool opens the merge tool on paths (all conflicts when empty) and
// returns when it is closed.
func (a *App) RunMergeTool(paths []string) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	return r.RunMergeTool(a.ctx, paths)
}

// OpenWorkingFile opens a working-tree file with its default application.
func (a *App) OpenWorkingFile(path string) error {
	full, err := a.existing(path)
	if err != nil {
		return err
	}
	return openDefault(full)
}
