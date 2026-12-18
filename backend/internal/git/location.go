package git

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
)

// RepoLocation says where a repository lives: the worktree root, its git
// directory, the shared git directory, and the superproject for a submodule.
type RepoLocation struct {
	Root           string `json:"root"`           // worktree root (show-toplevel)
	GitDir         string `json:"gitDir"`         // absolute-git-dir
	CommonDir      string `json:"commonDir"`      // git-common-dir, absolute
	Superproject   string `json:"superproject"`   // "" unless this is a submodule
	LinkedWorktree bool   `json:"linkedWorktree"` // GitDir != CommonDir
}

// Location answers from any subfolder of a repository, linked worktree or
// submodule with one rev-parse call.
func (r *Runner) Location(ctx context.Context) (RepoLocation, error) {
	out, err := r.RunString(ctx, "rev-parse", "--show-toplevel", "--absolute-git-dir",
		"--git-common-dir", "--show-superproject-working-tree")
	if err != nil {
		return RepoLocation{}, err
	}
	lines := strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n")
	if len(lines) < 3 {
		return RepoLocation{}, fmt.Errorf("unexpected rev-parse output %q", out)
	}
	clean := func(p string) string { return filepath.Clean(filepath.FromSlash(p)) }
	loc := RepoLocation{
		Root:   clean(lines[0]),
		GitDir: clean(lines[1]),
	}
	loc.CommonDir = clean(r.absPath(filepath.FromSlash(lines[2])))
	// A relative common dir is joined to r.Dir, which may be spelled another
	// way (an 8.3 short name on Windows); when it is the git dir, use that.
	if !filepath.IsAbs(filepath.FromSlash(lines[2])) && samePathOS(loc.CommonDir, loc.GitDir) {
		loc.CommonDir = loc.GitDir
	}
	if len(lines) > 3 && lines[3] != "" {
		loc.Superproject = clean(lines[3])
	}
	loc.LinkedWorktree = !samePathOS(loc.GitDir, loc.CommonDir)
	return loc, nil
}
