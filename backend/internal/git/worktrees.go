package git

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Worktree is one entry of `git worktree list`.
type Worktree struct {
	Path           string `json:"path"`   // absolute, native separators
	Head           string `json:"head"`   // full hash ("" when bare)
	Branch         string `json:"branch"` // short name; "" when detached / bare
	Detached       bool   `json:"detached"`
	Bare           bool   `json:"bare"`
	Main           bool   `json:"main"`    // first entry
	Current        bool   `json:"current"` // the worktree this Runner is in
	Locked         bool   `json:"locked"`
	LockReason     string `json:"lockReason"`
	Prunable       bool   `json:"prunable"`
	PrunableReason string `json:"prunableReason"`
}

// AddWorktreeOptions describes `git worktree add`.
type AddWorktreeOptions struct {
	Path       string `json:"path"`       // relative → against the repository root
	Branch     string `json:"branch"`     // existing branch, or the new branch's name
	NewBranch  bool   `json:"newBranch"`  // -b Branch
	StartPoint string `json:"startPoint"` // new branch / detached: commit ("" = HEAD)
	Detach     bool   `json:"detach"`
}

// normPath resolves symlinks (and 8.3 short names on Windows) and cleans the
// path. For a path that does not exist (a lock file, a file not yet written)
// the longest existing ancestor is resolved and the rest kept as it is.
func normPath(p string) string {
	p = filepath.Clean(p)
	if e, err := filepath.EvalSymlinks(p); err == nil {
		return filepath.Clean(e)
	}
	dir, base := filepath.Split(p)
	dir = filepath.Clean(dir)
	if base == "" || dir == p {
		return p
	}
	return filepath.Join(normPath(dir), base)
}

// foldPath applies the case rule of path comparisons: lower case on Windows
// and macOS, unchanged elsewhere.
func foldPath(x string) string {
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		return strings.ToLower(x)
	}
	return x
}

func pathEq(a, b string) bool { return foldPath(a) == foldPath(b) }

// samePathOS reports whether two paths name the same folder: symlinks
// resolved, cleaned, case-insensitive on Windows and macOS.
func samePathOS(a, b string) bool { return pathEq(normPath(a), normPath(b)) }

// SamePath is samePathOS for callers outside the package.
func SamePath(a, b string) bool { return samePathOS(a, b) }

// insidePath reports whether child is parent or lies below it.
func insidePath(child, parent string) bool {
	c, p := normPath(child), normPath(parent)
	if pathEq(c, p) {
		return true
	}
	if !strings.HasSuffix(p, string(filepath.Separator)) {
		p += string(filepath.Separator)
	}
	return len(c) >= len(p) && pathEq(c[:len(p)], p)
}

// parseWorktrees parses `worktree list --porcelain`. current is the open
// worktree's root ("" when unknown).
func parseWorktrees(out, current string) []Worktree {
	res := []Worktree{}
	var cur *Worktree
	for _, line := range strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n") {
		if line == "" {
			cur = nil
			continue
		}
		key, val, _ := strings.Cut(line, " ")
		if key == "worktree" {
			res = append(res, Worktree{Path: filepath.Clean(filepath.FromSlash(val))})
			cur = &res[len(res)-1]
			continue
		}
		if cur == nil {
			continue
		}
		switch key {
		case "HEAD":
			cur.Head = val
		case "branch":
			cur.Branch = strings.TrimPrefix(val, "refs/heads/")
		case "detached":
			cur.Detached = true
		case "bare":
			cur.Bare = true
		case "locked":
			cur.Locked, cur.LockReason = true, unquote(val)
		case "prunable":
			cur.Prunable, cur.PrunableReason = true, unquote(val)
		}
	}
	if len(res) > 0 {
		res[0].Main = true
	}
	if current != "" {
		for i := range res {
			res[i].Current = !res[i].Bare && samePathOS(res[i].Path, current)
		}
	}
	return res
}

// ListWorktrees lists the main worktree and the linked ones (never nil).
func (r *Runner) ListWorktrees(ctx context.Context) ([]Worktree, error) {
	out, err := r.RunString(ctx, "worktree", "list", "--porcelain")
	if err != nil {
		return nil, err
	}
	loc, locErr := r.Location(ctx) // fails in a bare repository
	list := parseWorktrees(out, loc.Root)
	// Inside a submodule git lists its git directory as the main worktree.
	if locErr == nil && len(list) > 0 && !list[0].Bare && samePathOS(list[0].Path, loc.CommonDir) {
		top, err := r.RunString(ctx, "--git-dir="+loc.CommonDir, "rev-parse", "--show-toplevel")
		if err != nil || top == "" {
			list[0].Bare = true
		} else {
			list[0].Path = filepath.Clean(filepath.FromSlash(top))
		}
		for i := range list {
			list[i].Current = !list[i].Bare && samePathOS(list[i].Path, loc.Root)
		}
	}
	// git before 2.31 prints no "locked" line: read the lock files instead.
	if locErr == nil && !r.VersionAtLeast(ctx, 2, 31) {
		ApplyLockFiles(loc.CommonDir, list)
	}
	return list, nil
}

// ApplyLockFiles fills Locked and LockReason of the linked entries from
// <commonDir>/worktrees/<id>/locked, where <id> is the folder named by the
// "gitdir:" line of the worktree's .git file. Entries whose folder cannot be
// read are left as they are.
func ApplyLockFiles(commonDir string, list []Worktree) {
	for i := range list {
		if list[i].Main || list[i].Bare {
			continue
		}
		link, err := os.ReadFile(filepath.Join(list[i].Path, ".git"))
		if err != nil {
			continue
		}
		dir, ok := strings.CutPrefix(strings.TrimSpace(string(link)), "gitdir:")
		if !ok {
			continue
		}
		id := filepath.Base(filepath.FromSlash(strings.TrimSpace(dir)))
		if reason, err := os.ReadFile(filepath.Join(commonDir, "worktrees", id, "locked")); err == nil {
			list[i].Locked, list[i].LockReason = true, strings.TrimSpace(string(reason))
		}
	}
}

// AddWorktree creates a linked worktree and returns its absolute path.
func (r *Runner) AddWorktree(ctx context.Context, o AddWorktreeOptions) (string, error) {
	switch {
	case o.NewBranch && o.Detach:
		return "", fmt.Errorf("choose either a new branch or a detached HEAD")
	case o.NewBranch && o.Branch == "":
		return "", fmt.Errorf("enter a branch name")
	case !o.NewBranch && !o.Detach && o.Branch == "":
		return "", fmt.Errorf("choose a branch")
	case o.Path == "":
		return "", fmt.Errorf("empty path")
	}
	if o.StartPoint != "" {
		if err := checkRev(o.StartPoint); err != nil {
			return "", err
		}
	}
	if !o.Detach {
		if err := checkRev(o.Branch); err != nil {
			return "", err
		}
	}
	abs := filepath.Clean(r.absPath(o.Path))
	args := []string{"worktree", "add"}
	switch {
	case o.Detach:
		start := o.StartPoint
		if start == "" {
			start = o.Branch
		}
		if start == "" {
			start = "HEAD"
		} else if err := checkRev(start); err != nil {
			return "", err
		}
		args = append(args, "--detach", "--", abs, start)
	case o.NewBranch:
		args = append(args, "-b", o.Branch, "--", abs)
		if o.StartPoint != "" {
			args = append(args, o.StartPoint)
		}
	default:
		args = append(args, "--", abs, o.Branch)
	}
	if _, err := r.Run(ctx, nil, args...); err != nil {
		return "", err
	}
	return abs, nil
}

// guardWorktree refuses to remove / move the main worktree and any folder
// that is, or contains, the worktree this Runner has open (git would do it
// and the app would lose its folder).
func (r *Runner) guardWorktree(ctx context.Context, abs, verb string) error {
	list, err := r.ListWorktrees(ctx)
	if err != nil {
		return err
	}
	if len(list) > 0 && samePathOS(list[0].Path, abs) {
		return fmt.Errorf("cannot %s the main working tree", verb)
	}
	top, err := r.TopLevel(ctx)
	if err != nil {
		return err
	}
	if insidePath(top, abs) {
		return fmt.Errorf("cannot %s the worktree that is open; open another worktree first", verb)
	}
	return nil
}

// RemoveWorktree deletes a linked worktree. force allows local changes but
// not a locked worktree (unlock it first).
func (r *Runner) RemoveWorktree(ctx context.Context, path string, force bool) error {
	if path == "" {
		return fmt.Errorf("empty path")
	}
	abs := filepath.Clean(r.absPath(path))
	if err := r.guardWorktree(ctx, abs, "remove"); err != nil {
		return err
	}
	args := []string{"worktree", "remove"}
	if force {
		args = append(args, "--force")
	}
	_, err := r.Run(ctx, nil, append(args, "--", abs)...)
	return err
}

// MoveWorktree moves a linked worktree to a new folder.
func (r *Runner) MoveWorktree(ctx context.Context, from, to string) error {
	if from == "" || to == "" {
		return fmt.Errorf("empty path")
	}
	absFrom := filepath.Clean(r.absPath(from))
	if err := r.guardWorktree(ctx, absFrom, "move"); err != nil {
		return err
	}
	_, err := r.Run(ctx, nil, "worktree", "move", "--", absFrom, filepath.Clean(r.absPath(to)))
	return err
}

// LockWorktree locks a worktree against pruning / removal, with an optional reason.
func (r *Runner) LockWorktree(ctx context.Context, path, reason string) error {
	if path == "" {
		return fmt.Errorf("empty path")
	}
	args := []string{"worktree", "lock"}
	if reason != "" {
		args = append(args, "--reason="+reason)
	}
	_, err := r.Run(ctx, nil, append(args, "--", filepath.Clean(r.absPath(path)))...)
	return err
}

// UnlockWorktree removes the lock.
func (r *Runner) UnlockWorktree(ctx context.Context, path string) error {
	if path == "" {
		return fmt.Errorf("empty path")
	}
	_, err := r.Run(ctx, nil, "worktree", "unlock", "--", filepath.Clean(r.absPath(path)))
	return err
}

// PruneWorktrees runs `worktree prune -v` (-n when dryRun) and returns the
// "Removing worktrees/<id>: <reason>" lines, which git writes to stderr
// (never nil).
func (r *Runner) PruneWorktrees(ctx context.Context, dryRun bool) ([]string, error) {
	args := []string{"worktree", "prune", "-v"}
	if dryRun {
		args = append(args, "-n")
	}
	res := []string{}
	err := r.RunStream(ctx, func(line string) {
		if strings.HasPrefix(line, "Removing ") {
			res = append(res, line)
		}
	}, args...)
	if err != nil {
		return nil, err
	}
	return res, nil
}
