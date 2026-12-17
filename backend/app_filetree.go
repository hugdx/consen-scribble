package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"consen-scribble/internal/git"
	"consen-scribble/internal/recent"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// Bindings behind the File tree context menu (Git Extensions'
// RevisionFileTreeControl). Paths are repository-relative with '/' separators.

// WorktreePathInfo says whether a repository path exists in the working tree.
type WorktreePathInfo struct {
	Exists bool   `json:"exists"`
	IsDir  bool   `json:"isDir"`
	Full   string `json:"full"` // absolute path with native separators
}

// resolve turns a repository-relative path into an absolute one inside the
// repository, refusing anything that would leave it.
func (a *App) resolve(rel string) (string, error) {
	r, err := a.repo()
	if err != nil {
		return "", err
	}
	if rel == "" {
		return r.Dir, nil
	}
	if filepath.IsAbs(rel) || strings.HasPrefix(rel, "/") || filepath.VolumeName(rel) != "" {
		return "", fmt.Errorf("not a repository path: %s", rel)
	}
	full := filepath.Join(r.Dir, filepath.FromSlash(rel))
	if back, err := filepath.Rel(r.Dir, full); err != nil || back == ".." || strings.HasPrefix(back, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("path is outside the repository: %s", rel)
	}
	return full, nil
}

// GetWorktreePathInfo reports whether path exists in the working tree.
func (a *App) GetWorktreePathInfo(path string) (WorktreePathInfo, error) {
	full, err := a.resolve(path)
	if err != nil {
		return WorktreePathInfo{}, err
	}
	info := WorktreePathInfo{Full: full}
	if st, err := os.Stat(full); err == nil {
		info.Exists, info.IsDir = true, st.IsDir()
	}
	return info, nil
}

// GetBlame returns `git blame` of path at rev.
func (a *App) GetBlame(rev, path string, opts git.BlameOptions) (git.Blame, error) {
	r, err := a.repo()
	if err != nil {
		return git.Blame{}, err
	}
	return r.BlameWith(a.ctx, rev, path, opts)
}

// GrepFiles searches file contents at rev ("" = working tree) with `git grep`.
func (a *App) GrepFiles(rev, pattern string, opts git.GrepOptions) (git.GrepResult, error) {
	r, err := a.repo()
	if err != nil {
		return git.GrepResult{}, err
	}
	return r.GrepFiles(a.ctx, rev, pattern, opts)
}

// ResetPathToRevision overwrites a file or directory with its content at rev.
func (a *App) ResetPathToRevision(rev, path string) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	return r.CheckoutPathFromRevision(a.ctx, rev, path)
}

// SaveRevisionFileAs asks where to save path at rev and writes it there.
// Returns the chosen file, or "" if the dialog was cancelled.
func (a *App) SaveRevisionFileAs(rev, path string) (string, error) {
	r, err := a.repo()
	if err != nil {
		return "", err
	}
	full, err := a.resolve(path)
	if err != nil {
		return "", err
	}
	dir := filepath.Dir(full)
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		dir = r.Dir
	}
	name := filepath.Base(full)
	filters := []runtime.FileFilter{}
	if ext := filepath.Ext(name); ext != "" {
		filters = append(filters, runtime.FileFilter{DisplayName: "Current format (*" + ext + ")", Pattern: "*" + ext})
	}
	filters = append(filters, runtime.FileFilter{DisplayName: "All files (*.*)", Pattern: "*"})
	dest, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title: "Save as", DefaultDirectory: dir, DefaultFilename: name, Filters: filters,
	})
	if err != nil || dest == "" {
		return "", err
	}
	return dest, r.SaveBlob(a.ctx, rev, path, dest)
}

// revisionTempFile writes path at rev to a temporary file named like the
// original (in a folder per revision) and returns its location.
func (a *App) revisionTempFile(rev, path string) (string, error) {
	r, err := a.repo()
	if err != nil {
		return "", err
	}
	short := rev
	if len(short) > 10 {
		short = short[:10]
	}
	dir := filepath.Join(os.TempDir(), recent.ConfigDirName, short)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	dest := filepath.Join(dir, filepath.Base(filepath.FromSlash(path)))
	return dest, r.SaveBlob(a.ctx, rev, path, dest)
}

// OpenRevisionFile saves path at rev to a temporary file and opens it with the
// default application.
func (a *App) OpenRevisionFile(rev, path string) error {
	tmp, err := a.revisionTempFile(rev, path)
	if err != nil {
		return err
	}
	return openDefault(tmp)
}

// ShowInFolder opens the system file manager with path selected.
func (a *App) ShowInFolder(path string) error {
	full, err := a.existing(path)
	if err != nil {
		return err
	}
	return showInFolder(full)
}

func (a *App) existing(path string) (string, error) {
	full, err := a.resolve(path)
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(full); err != nil {
		return "", fmt.Errorf("%s does not exist in the working directory", path)
	}
	return full, nil
}

// PickSaveFile shows the native save dialog. Returns "" if cancelled.
func (a *App) PickSaveFile(title, defaultName, filterName, pattern string) (string, error) {
	opts := runtime.SaveDialogOptions{Title: title, DefaultFilename: defaultName}
	if r, err := a.repo(); err == nil {
		opts.DefaultDirectory = filepath.Dir(r.Dir)
	}
	if pattern != "" {
		opts.Filters = []runtime.FileFilter{{DisplayName: filterName, Pattern: pattern}}
	}
	return runtime.SaveFileDialog(a.ctx, opts)
}

// Archive writes an archive of a revision (optionally restricted to a path).
func (a *App) Archive(opts git.ArchiveOptions) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	return r.Archive(a.ctx, opts)
}
