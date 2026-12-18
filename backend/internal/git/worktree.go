package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// hasHead reports whether HEAD resolves to a commit (false in a fresh repo).
func (r *Runner) hasHead(ctx context.Context) bool {
	_, err := r.Run(ctx, nil, "rev-parse", "--verify", "-q", "HEAD")
	return err == nil
}

// pathspecStdin encodes paths NUL-separated for --pathspec-from-file=- so the
// command line never grows with the number of paths (Windows limit ~32k).
func pathspecStdin(paths []string) *bytes.Reader {
	var b bytes.Buffer
	for _, p := range paths {
		b.WriteString(p)
		b.WriteByte(0)
	}
	return bytes.NewReader(b.Bytes())
}

// runPaths runs `git --literal-pathspecs <args> --pathspec-from-file=- --pathspec-file-nul`.
// Literal pathspecs mean names containing '*', '?', '[' or ':' are not globbed.
func (r *Runner) runPaths(ctx context.Context, paths []string, args ...string) error {
	if len(paths) == 0 {
		return nil
	}
	full := append([]string{"--literal-pathspecs"}, args...)
	full = append(full, "--pathspec-from-file=-", "--pathspec-file-nul")
	_, err := r.Run(ctx, pathspecStdin(paths), full...)
	return err
}

// untrackedSet returns which of paths are untracked, meaning not in the index.
// Ignored files count too (no --exclude-standard), so they get the all-added
// diff and can be discarded like untracked ones.
func (r *Runner) untrackedSet(ctx context.Context, paths []string) (map[string]bool, error) {
	set := map[string]bool{}
	if len(paths) == 0 {
		return set, nil
	}
	// ls-files has no pathspec-from-file; chunk to stay below command-line limits.
	for i := 0; i < len(paths); i += 100 {
		end := min(i+100, len(paths))
		a := append([]string{"--literal-pathspecs", "ls-files", "--others", "-z", "--"}, paths[i:end]...)
		out, err := r.Run(ctx, nil, a...)
		if err != nil {
			return nil, err
		}
		for _, p := range strings.Split(string(out), "\x00") {
			if p != "" {
				set[p] = true
			}
		}
	}
	return set, nil
}

// WorkingDiff returns the diff of one file: index vs HEAD (staged) or
// worktree vs index (unstaged; untracked files appear as entirely added).
func (r *Runner) WorkingDiff(ctx context.Context, path string, staged bool) (FileDiff, error) {
	return r.WorkingDiffWith(ctx, path, staged, DiffOptions{})
}

// WorkingDiffWith is WorkingDiff with display options (o.Parent is ignored).
func (r *Runner) WorkingDiffWith(ctx context.Context, path string, staged bool, o DiffOptions) (FileDiff, error) {
	empty := FileDiff{Path: path, State: StateModified, Hunks: []DiffHunk{}}
	dargs, err := DiffArgs(o)
	if err != nil {
		return empty, err
	}
	var out []byte
	untracked := false
	if staged {
		// `diff --cached` compares with the empty tree when HEAD is unborn.
		out, err = r.Run(ctx, nil, withArgs([]string{"--literal-pathspecs", "diff", "--cached", "-M", "--no-ext-diff"}, dargs, "--", path)...)
	} else {
		set, uerr := r.untrackedSet(ctx, []string{path})
		if uerr != nil {
			return empty, uerr
		}
		if untracked = set[path]; untracked {
			out, err = r.Run(ctx, nil, withArgs([]string{"diff", "--no-index", "--no-ext-diff"}, dargs, "--", os.DevNull, filepath.FromSlash(path))...)
			var ge *Error
			if errors.As(err, &ge) && ge.ExitCode == 1 { // 1 == "files differ", expected
				err = nil
			}
		} else {
			out, err = r.Run(ctx, nil, withArgs([]string{"--literal-pathspecs", "diff", "--no-ext-diff"}, dargs, "--", path)...)
		}
	}
	if err == nil && !staged && strings.HasPrefix(string(out), "diff --cc ") {
		// Unmerged path: show the worktree file (with conflict markers)
		// against HEAD as a plain diff instead of a combined diff.
		out, err = r.Run(ctx, nil, withArgs([]string{"--literal-pathspecs", "diff", "--no-ext-diff"}, dargs, "HEAD", "--", path)...)
	}
	if err != nil {
		return empty, err
	}
	files := ParsePatch(string(out))
	if len(files) == 0 {
		if untracked {
			empty.State = StateUntracked
		}
		return empty, nil
	}
	fd := files[0]
	if untracked {
		fd.Path, fd.OldPath, fd.State = path, "", StateUntracked
	}
	return fd, nil
}

// withArgs concatenates head, the diff option args and tail into a new slice.
func withArgs(head, opts []string, tail ...string) []string {
	out := append(append([]string{}, head...), opts...)
	return append(out, tail...)
}

// Stage adds paths (new, modified and deleted files) to the index.
func (r *Runner) Stage(ctx context.Context, paths []string) error {
	return r.runPaths(ctx, paths, "add", "-A")
}

// StageIgnored force-adds ignored paths to the index.
func (r *Runner) StageIgnored(ctx context.Context, paths []string) error {
	return r.runPaths(ctx, paths, "add", "-f")
}

// Unstage removes paths from the index, keeping worktree content.
func (r *Runner) Unstage(ctx context.Context, paths []string) error {
	if r.hasHead(ctx) {
		return r.runPaths(ctx, paths, "restore", "--staged")
	}
	return r.runPaths(ctx, paths, "rm", "--cached", "-r", "-q", "--ignore-unmatch")
}

// StageAll stages every change including untracked files and deletions.
func (r *Runner) StageAll(ctx context.Context) error {
	_, err := r.Run(ctx, nil, "add", "-A")
	return err
}

// UnstageAll empties the index (worktree is untouched).
func (r *Runner) UnstageAll(ctx context.Context) error {
	var err error
	if r.hasHead(ctx) {
		_, err = r.Run(ctx, nil, "reset", "-q")
	} else {
		_, err = r.Run(ctx, nil, "rm", "--cached", "-r", "-q", "--ignore-unmatch", ".")
	}
	return err
}

// Discard throws away worktree changes. Tracked files are restored from the
// index (staged changes are kept: discarding never touches the index);
// untracked files are deleted from disk. Conflicted paths are not supported
// and make git fail with its own error message.
func (r *Runner) Discard(ctx context.Context, paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	untracked, err := r.untrackedSet(ctx, paths)
	if err != nil {
		return err
	}
	var tracked []string
	for _, p := range paths {
		if !untracked[p] {
			tracked = append(tracked, p)
		}
	}
	if err := r.runPaths(ctx, tracked, "restore", "--worktree"); err != nil {
		return err
	}
	for _, p := range paths {
		if untracked[p] {
			if err := r.removeWorktreeFile(p); err != nil {
				return err
			}
		}
	}
	return nil
}

// removeWorktreeFile deletes one file (or symlink) of the working tree.
// Missing files are ignored; directories are refused: with -uall an untracked
// *directory* entry is a nested repository and deleting it could lose its
// history.
func (r *Runner) removeWorktreeFile(p string) error {
	if q := path.Clean(filepath.ToSlash(p)); q == "." || q == ".." {
		return fmt.Errorf("refusing to delete %q: outside the repository", p)
	}
	// Folders are resolved through symlinks: a symlinked folder of the
	// working tree must not lead the delete outside the repository.
	full, err := r.worktreeFile(p)
	if errors.Is(err, errFolderMissing) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("refusing to delete %q: %w", p, err)
	}
	fi, err := os.Lstat(full)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	if fi.IsDir() {
		return fmt.Errorf("refusing to delete %q: it is a directory (nested repository?); remove it manually", p)
	}
	return os.Remove(full)
}

// ApplyPatch applies a unified patch to the index (cached) or worktree,
// optionally reversed. Used for hunk-level stage/unstage/discard.
func (r *Runner) ApplyPatch(ctx context.Context, patch string, cached, reverse bool) error {
	if strings.TrimSpace(patch) == "" {
		return errors.New("empty patch")
	}
	if !strings.HasSuffix(patch, "\n") {
		patch += "\n"
	}
	args := []string{"apply"}
	if cached {
		args = append(args, "--cached")
	}
	if reverse {
		args = append(args, "-R")
	}
	args = append(args, "--whitespace=nowarn", "--recount", "-")
	_, err := r.Run(ctx, strings.NewReader(patch), args...)
	return err
}
