package git

import (
	"context"
	"os"
	"path/filepath"
	"strings"
)

// Operations behind the Commit tab's file list context menu (Git Extensions'
// FormCommit): reset to HEAD, delete files and add ignore patterns.

// inHeadSet returns which of paths are files in HEAD (empty without HEAD).
func (r *Runner) inHeadSet(ctx context.Context, paths []string) (map[string]bool, error) {
	set := map[string]bool{}
	if len(paths) == 0 || !r.hasHead(ctx) {
		return set, nil
	}
	want := map[string]bool{}
	for _, p := range paths {
		want[p] = true
	}
	for i := 0; i < len(paths); i += 100 {
		end := min(i+100, len(paths))
		a := append([]string{"--literal-pathspecs", "ls-tree", "-r", "-z", "--name-only", "--full-tree", "HEAD", "--"}, paths[i:end]...)
		out, err := r.Run(ctx, nil, a...)
		if err != nil {
			return nil, err
		}
		for _, p := range strings.Split(string(out), "\x00") {
			if want[p] {
				set[p] = true
			}
		}
	}
	return set, nil
}

// ResetToHead throws away all changes (staged and unstaged) of paths: files
// in HEAD get their HEAD content back in the index and the working tree;
// files that are not in HEAD (added to the index, or untracked) are removed
// from the index and deleted from disk.
func (r *Runner) ResetToHead(ctx context.Context, paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	inHead, err := r.inHeadSet(ctx, paths)
	if err != nil {
		return err
	}
	untracked, err := r.untrackedSet(ctx, paths)
	if err != nil {
		return err
	}
	var restore, indexOnly, remove []string
	for _, p := range paths {
		switch {
		case inHead[p]:
			restore = append(restore, p)
		case untracked[p]:
			remove = append(remove, p)
		default:
			indexOnly = append(indexOnly, p)
			remove = append(remove, p)
		}
	}
	if err := r.runPaths(ctx, restore, "restore", "--source=HEAD", "--staged", "--worktree"); err != nil {
		return err
	}
	if err := r.runPaths(ctx, indexOnly, "rm", "--cached", "-q", "-f", "--ignore-unmatch"); err != nil {
		return err
	}
	for _, p := range remove {
		if err := r.removeWorktreeFile(p); err != nil {
			return err
		}
	}
	return nil
}

// DeleteFiles deletes files from the working tree (the index is untouched,
// so a tracked file then shows as deleted).
func (r *Runner) DeleteFiles(paths []string) error {
	for _, p := range paths {
		if err := checkPath(p); err != nil {
			return err
		}
		if err := r.removeWorktreeFile(p); err != nil {
			return err
		}
	}
	return nil
}

// IgnoreFile returns the .gitignore at the top of the working tree, or the
// repository's info/exclude file when exclude is set.
func (r *Runner) IgnoreFile(ctx context.Context, exclude bool) (string, error) {
	if !exclude {
		return filepath.Join(r.Dir, ".gitignore"), nil
	}
	p, err := r.RunString(ctx, "rev-parse", "--git-path", "info/exclude")
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(p) {
		p = filepath.Join(r.Dir, p)
	}
	return p, nil
}

// AddIgnorePatterns appends patterns (one per line, those already present
// skipped) to .gitignore or info/exclude.
func (r *Runner) AddIgnorePatterns(ctx context.Context, patterns []string, exclude bool) error {
	file, err := r.IgnoreFile(ctx, exclude)
	if err != nil {
		return err
	}
	if !exclude {
		if err := refuseLink(file); err != nil {
			return err
		}
	}
	old, err := os.ReadFile(file)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	have := map[string]bool{}
	for _, l := range strings.Split(strings.ReplaceAll(string(old), "\r\n", "\n"), "\n") {
		have[strings.TrimSpace(l)] = true
	}
	var add strings.Builder
	for _, p := range patterns {
		p = strings.TrimSpace(p)
		if p == "" || have[p] {
			continue
		}
		have[p] = true
		add.WriteString(p)
		add.WriteByte('\n')
	}
	if add.Len() == 0 {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(file, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	text := add.String()
	if len(old) > 0 && old[len(old)-1] != '\n' {
		text = "\n" + text
	}
	if _, err := f.WriteString(text); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
