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
	out, err := r.Run(ctx, nil, "show", "-s", "--no-color", "--format="+logFormatNotes, hash, "--")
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
	files, err := r.commitFiles(ctx, c.Hash)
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

func (r *Runner) commitFiles(ctx context.Context, hash string) ([]FileChange, error) {
	// Diff explicitly against the first parent: plain diff-tree prints nothing
	// for merge commits. Root commits use --root (diff against the empty tree).
	base := []string{"diff-tree", "-r", "-z", "--no-commit-id", "-M"}
	revs := []string{"--root", hash}
	if parent, err := r.RunString(ctx, "rev-parse", "--verify", "-q", hash+"^1"); err == nil && parent != "" {
		revs = []string{parent, hash}
	}
	out, err := r.Run(ctx, nil, append(append(append([]string{}, base...), "--name-status"), revs...)...)
	if err != nil {
		return nil, err
	}
	files := parseNameStatusZ(string(out))
	if files == nil {
		files = []FileChange{}
	}
	nout, err := r.Run(ctx, nil, append(append(append([]string{}, base...), "--numstat"), revs...)...)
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
	if err := checkRev(hash); err != nil {
		return FileDiff{}, err
	}
	detail, err := r.CommitDetail(ctx, hash)
	if err != nil {
		return FileDiff{}, err
	}
	paths := []string{path}
	for _, f := range detail.Files {
		if f.Path == path && f.OldPath != "" {
			paths = append(paths, f.OldPath)
		}
	}
	var from string
	if ps := detail.Commit.Parents; len(ps) > 0 {
		from = ps[0]
	} else {
		// root commit: diff against the empty tree (hash is algorithm-dependent)
		out, err := r.Run(ctx, strings.NewReader(""), "hash-object", "-t", "tree", "--stdin")
		if err != nil {
			return FileDiff{}, err
		}
		from = strings.TrimSpace(string(out))
	}
	args := append([]string{"diff", "--no-color", "--no-ext-diff", "-M", from, detail.Commit.Hash, "--"}, paths...)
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
