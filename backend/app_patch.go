package main

import (
	"path/filepath"

	"consen-scribble/internal/git"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// ApplyPatches applies patch files with git am or git apply.
func (a *App) ApplyPatches(paths []string, opts git.ApplyPatchOptions) (git.OpResult, error) {
	r, err := a.repo()
	if err != nil {
		return git.OpResult{}, err
	}
	return r.ApplyPatches(a.ctx, paths, opts)
}

// ListPatchFiles lists the patch files directly in a folder.
func (a *App) ListPatchFiles(dir string) ([]string, error) {
	r, err := a.repo()
	if err != nil {
		return nil, err
	}
	return r.ListPatchFiles(dir)
}

// PickFiles shows the native multi-file open dialog. Returns an empty list if cancelled.
func (a *App) PickFiles(title, filterName, pattern string) ([]string, error) {
	opts := runtime.OpenDialogOptions{Title: title}
	if r, err := a.repo(); err == nil {
		opts.DefaultDirectory = filepath.Dir(r.Dir)
	}
	if pattern != "" {
		opts.Filters = []runtime.FileFilter{{DisplayName: filterName, Pattern: pattern}}
	}
	files, err := runtime.OpenMultipleFilesDialog(a.ctx, opts)
	if err != nil {
		return nil, err
	}
	if files == nil {
		files = []string{}
	}
	return files, nil
}

// FormatPatch writes commits as patch files (a folder of files, or one file).
func (a *App) FormatPatch(opID string, opts git.FormatPatchOptions) ([]string, error) {
	r, err := a.repo()
	if err != nil {
		return nil, err
	}
	ctx, onLine, finish := a.beginOp(opID)
	files, err := r.FormatPatch(ctx, opts, onLine)
	return files, finish(err)
}

// ParsePatchFile parses a patch file (format-patch mbox or plain diff) for viewing.
func (a *App) ParsePatchFile(path string) ([]git.PatchCommit, error) {
	return git.ParsePatchFile(path)
}

// AmCurrentPatch parses the patch git am is stopped on.
func (a *App) AmCurrentPatch() ([]git.PatchCommit, error) {
	r, err := a.repo()
	if err != nil {
		return nil, err
	}
	return r.AmCurrentPatch(a.ctx)
}
