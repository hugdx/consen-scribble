package git

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

// CommitDetail returns commit metadata and the files changed vs the first
// parent (or the empty tree for a root commit).
func (r *Runner) CommitDetail(ctx context.Context, hash string) (CommitDetail, error) {
	if err := checkRev(hash); err != nil {
		return CommitDetail{}, err
	}
	out, err := r.Run(ctx, nil, "show", "-s", "--no-color", "--no-show-signature", "--format="+logFormatNotes, hash, "--")
	if err != nil {
		return CommitDetail{}, err
	}
	cs := parseLog(string(out))
	if len(cs) == 0 {
		return CommitDetail{}, fmt.Errorf("commit %s not found", hash)
	}
	c := cs[0]
	if refs, err := r.refsByHash(ctx); err == nil {
		c.Refs = refs[c.Hash]
	}
	files, err := r.CommitFiles(ctx, c.Hash, 0)
	if err != nil {
		return CommitDetail{}, err
	}
	return CommitDetail{Commit: c, Files: files}, nil
}

func checkRev(s string) error {
	if s == "" || strings.HasPrefix(s, "-") {
		return fmt.Errorf("invalid revision %q", s)
	}
	return nil
}

// commitParents returns the full hash of the commit and its parents.
func (r *Runner) commitParents(ctx context.Context, hash string) (string, []string, error) {
	if err := checkRev(hash); err != nil {
		return "", nil, err
	}
	out, err := r.RunString(ctx, "rev-list", "--parents", "-n", "1", hash, "--")
	if err != nil {
		return "", nil, err
	}
	f := strings.Fields(out)
	if len(f) == 0 {
		return "", nil, fmt.Errorf("commit %s not found", hash)
	}
	return f[0], f[1:], nil
}

// diffBase picks the revisions (and diff-tree mode) a commit diff compares:
// parent 0/1 first parent (root: empty tree), n >= 2 n-th parent, -1 combined
// for merges (same as parent 1 otherwise).
func diffBase(hash, short string, parents []string, parent int) (base string, combined bool, err error) {
	if parent < -1 {
		return "", false, fmt.Errorf("invalid parent %d", parent)
	}
	if parent == -1 {
		if len(parents) >= 2 {
			return "", true, nil
		}
		parent = 1
	}
	if parent >= 2 {
		if parent > len(parents) {
			return "", false, fmt.Errorf("commit %s has only %d parent(s)", short, len(parents))
		}
		return parents[parent-1], false, nil
	}
	if len(parents) > 0 {
		return parents[0], false, nil
	}
	return "", false, nil // root: empty tree
}

func shortHash(h string) string {
	if len(h) > 7 {
		return h[:7]
	}
	return h
}

// CommitFiles lists the files a commit changes. parent selects the base: 0/1
// the first parent (root: empty tree), n >= 2 the n-th parent, -1 the combined
// diff of a merge. Never returns nil.
func (r *Runner) CommitFiles(ctx context.Context, hash string, parent int) ([]FileChange, error) {
	full, parents, err := r.commitParents(ctx, hash)
	if err != nil {
		return nil, err
	}
	base, combined, err := diffBase(hash, shortHash(full), parents, parent)
	if err != nil {
		return nil, err
	}
	// Diff explicitly against a parent: plain diff-tree prints nothing for
	// merge commits. Root commits use --root (diff against the empty tree).
	head := []string{"diff-tree", "-r", "-z", "--no-commit-id"}
	var revs []string
	switch {
	case combined:
		head, revs = append(head, "-c"), []string{full}
	case base != "":
		head, revs = append(head, "-M"), []string{base, full}
	default:
		head, revs = append(head, "-M"), []string{"--root", full}
	}
	run := func(mode string) ([]byte, error) {
		return r.Run(ctx, nil, append(append(append([]string{}, head...), mode), revs...)...)
	}
	out, err := run("--name-status")
	if err != nil {
		return nil, err
	}
	files := parseNameStatusZ(string(out))
	if files == nil {
		files = []FileChange{}
	}
	nout, err := run("--numstat")
	if err != nil {
		return nil, err
	}
	stats := parseNumstatZ(string(nout))
	for i := range files {
		if s, ok := stats[files[i].Path]; ok {
			files[i].Added, files[i].Deleted, files[i].Binary = s.a, s.d, s.bin
		} else {
			files[i].Added, files[i].Deleted = -1, -1
		}
	}
	return files, nil
}

type numstat struct {
	a, d int
	bin  bool
}

func parseNameStatusZ(s string) []FileChange {
	var files []FileChange
	toks := strings.Split(s, "\x00")
	for i := 0; i < len(toks); i++ {
		st := toks[i]
		if st == "" {
			continue
		}
		fc := FileChange{}
		switch st[0] {
		case 'A':
			fc.State = StateAdded
		case 'D':
			fc.State = StateDeleted
		case 'R':
			fc.State = StateRenamed
		case 'C':
			fc.State = StateCopied
		case 'T':
			fc.State = StateTypeChange
		default:
			fc.State = StateModified
		}
		if st[0] == 'R' || st[0] == 'C' {
			if i+2 >= len(toks) {
				break
			}
			fc.OldPath, fc.Path = toks[i+1], toks[i+2]
			i += 2
		} else {
			if i+1 >= len(toks) {
				break
			}
			fc.Path = toks[i+1]
			i++
		}
		files = append(files, fc)
	}
	return files
}

// parseNumstatZ parses `--numstat -z` keyed by the new path.
func parseNumstatZ(s string) map[string]numstat {
	m := map[string]numstat{}
	toks := strings.Split(s, "\x00")
	for i := 0; i < len(toks); i++ {
		t := toks[i]
		if t == "" {
			continue
		}
		parts := strings.SplitN(t, "\t", 3)
		if len(parts) < 3 {
			continue
		}
		var ns numstat
		if parts[0] == "-" {
			ns = numstat{-1, -1, true}
		} else {
			ns.a, _ = strconv.Atoi(parts[0])
			ns.d, _ = strconv.Atoi(parts[1])
		}
		path := parts[2]
		if path == "" { // rename: old and new follow as separate tokens
			if i+2 >= len(toks) {
				break
			}
			path = toks[i+2]
			i += 2
		}
		m[path] = ns
	}
	return m
}

// CommitFileDiff returns the diff of one file in a commit vs its first parent.
func (r *Runner) CommitFileDiff(ctx context.Context, hash, path string) (FileDiff, error) {
	return r.CommitFileDiffWith(ctx, hash, path, DiffOptions{})
}

// CommitFileDiffWith returns the diff of one file in a commit using the given
// display options; o.Parent selects the base (see CommitFiles).
func (r *Runner) CommitFileDiffWith(ctx context.Context, hash, path string, o DiffOptions) (FileDiff, error) {
	dargs, err := DiffArgs(o)
	if err != nil {
		return FileDiff{}, err
	}
	full, parents, err := r.commitParents(ctx, hash)
	if err != nil {
		return FileDiff{}, err
	}
	from, combined, err := diffBase(hash, shortHash(full), parents, o.Parent)
	if err != nil {
		return FileDiff{}, err
	}
	var args []string
	if combined {
		args = append([]string{"--literal-pathspecs", "diff-tree", "-p", "--cc", "--no-commit-id", "--no-ext-diff"}, dargs...)
		args = append(args, full, "--", path)
	} else {
		files, err := r.CommitFiles(ctx, full, o.Parent)
		if err != nil {
			return FileDiff{}, err
		}
		paths := []string{path}
		for _, f := range files {
			if f.Path == path && f.OldPath != "" {
				paths = append(paths, f.OldPath)
			}
		}
		if from == "" {
			// root commit: diff against the empty tree (hash is algorithm-dependent)
			out, err := r.Run(ctx, strings.NewReader(""), "hash-object", "-t", "tree", "--stdin")
			if err != nil {
				return FileDiff{}, err
			}
			from = strings.TrimSpace(string(out))
		}
		args = append([]string{"--literal-pathspecs", "diff", "--no-color", "--no-ext-diff", "-M"}, dargs...)
		args = append(args, from, full, "--")
		args = append(args, paths...)
	}
	out, err := r.Run(ctx, nil, args...)
	if err != nil {
		return FileDiff{}, err
	}
	diffs := ParsePatch(string(out))
	for _, d := range diffs {
		if d.Path == path {
			return d, nil
		}
	}
	if len(diffs) > 0 {
		return diffs[0], nil
	}
	return FileDiff{Path: path, Hunks: []DiffHunk{}}, nil
}

// ResolveCommit returns the full hash of the commit a revision (hash prefix,
// branch, tag, HEAD~2, ...) names.
func (r *Runner) ResolveCommit(ctx context.Context, rev string) (string, error) {
	rev = strings.TrimSpace(rev)
	if err := checkRev(rev); err != nil {
		return "", err
	}
	h, err := r.RunString(ctx, "rev-parse", "--verify", "-q", rev+"^{commit}")
	if err != nil || h == "" {
		return "", fmt.Errorf("unknown revision %q", rev)
	}
	return h, nil
}

// UserEmail returns the configured user.email ("" when unset or on error).
func (r *Runner) UserEmail(ctx context.Context) string {
	v, err := r.RunString(ctx, "config", "--get", "user.email")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(v)
}
