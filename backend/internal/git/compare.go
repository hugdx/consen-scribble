package git

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// MaxRangeDiffCommits caps the commits in the symmetric difference a...b of a range-diff.
const MaxRangeDiffCommits = 500

var errNoRanges = errors.New("revision ranges are not allowed here")

// compareRevs validates base/target; target "" means the working tree.
func compareRevs(base, target string) ([]string, error) {
	if err := checkRev(base); err != nil {
		return nil, err
	}
	if strings.Contains(base, "..") {
		return nil, errNoRanges
	}
	revs := []string{base}
	if target != "" {
		if err := checkRev(target); err != nil {
			return nil, err
		}
		if strings.Contains(target, "..") {
			return nil, errNoRanges
		}
		revs = append(revs, target)
	}
	return revs, nil
}

// CompareFiles lists the files changed from base to target; target "" compares
// with the working tree (tracked files only). Never returns nil.
func (r *Runner) CompareFiles(ctx context.Context, base, target string) ([]FileChange, error) {
	revs, err := compareRevs(base, target)
	if err != nil {
		return nil, err
	}
	run := func(mode string) ([]byte, error) {
		args := append([]string{"diff", "-z", "-M", mode}, revs...)
		return r.Run(ctx, nil, append(args, "--")...)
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

// CompareFileDiff returns the diff of one file from base to target (""
// = working tree). oldPath is the rename source, if any. o.Parent is ignored.
func (r *Runner) CompareFileDiff(ctx context.Context, base, target, path, oldPath string, o DiffOptions) (FileDiff, error) {
	revs, err := compareRevs(base, target)
	if err != nil {
		return FileDiff{}, err
	}
	if err := checkPath(path); err != nil {
		return FileDiff{}, err
	}
	paths := []string{path}
	if oldPath != "" && oldPath != path {
		if err := checkPath(oldPath); err != nil {
			return FileDiff{}, err
		}
		paths = append(paths, oldPath)
	}
	dargs, err := DiffArgs(o)
	if err != nil {
		return FileDiff{}, err
	}
	args := append([]string{"--literal-pathspecs", "diff", "--no-color", "--no-ext-diff", "-M"}, dargs...)
	args = append(args, revs...)
	args = append(args, "--")
	args = append(args, paths...)
	out, err := r.Run(ctx, nil, args...)
	if err != nil {
		return FileDiff{}, err
	}
	for _, d := range ParsePatch(string(out)) {
		if d.Path == path {
			return d, nil
		}
	}
	return FileDiff{Path: path, Hunks: []DiffHunk{}}, nil
}

// MergeBase returns the best common ancestor of two revisions.
func (r *Runner) MergeBase(ctx context.Context, a, b string) (string, error) {
	if err := checkRev(a); err != nil {
		return "", err
	}
	if err := checkRev(b); err != nil {
		return "", err
	}
	out, err := r.RunString(ctx, "merge-base", a, b)
	if err != nil {
		var ge *Error
		if errors.As(err, &ge) && ge.ExitCode == 1 {
			return "", errors.New("the commits have no common ancestor")
		}
		return "", err
	}
	return strings.TrimSpace(out), nil
}

var rangeDiffHeader = regexp.MustCompile(`^ {0,3}(\d+|-):\s+([0-9a-f]+|-+) ([=!<>])\s+(\d+|-):\s+([0-9a-f]+|-+) (.*)$`)

// RangeDiff compares the commits of a...b (symmetric range). Never returns nil.
func (r *Runner) RangeDiff(ctx context.Context, a, b string) ([]RangeDiffEntry, error) {
	if err := checkRev(a); err != nil {
		return nil, err
	}
	if err := checkRev(b); err != nil {
		return nil, err
	}
	if strings.Contains(a, "..") || strings.Contains(b, "..") {
		return nil, errNoRanges
	}
	sym := a + "..." + b
	cnt, err := r.RunString(ctx, "rev-list", "--count", sym, "--")
	if err != nil {
		return nil, err
	}
	n, err := strconv.Atoi(strings.TrimSpace(cnt))
	if err != nil {
		return nil, fmt.Errorf("unexpected rev-list output %q", cnt)
	}
	if n > MaxRangeDiffCommits {
		return nil, fmt.Errorf("range-diff is limited to %d commits; %s...%s has %d", MaxRangeDiffCommits, a, b, n)
	}
	out, err := r.Run(ctx, nil, "range-diff", "--no-color", sym)
	if err != nil {
		return nil, err
	}
	entries := []RangeDiffEntry{}
	var patch []string
	flush := func() {
		if len(entries) > 0 && len(patch) > 0 {
			entries[len(entries)-1].Patch = strings.Join(patch, "\n")
		}
		patch = nil
	}
	for _, line := range strings.Split(strings.ReplaceAll(string(out), "\r\n", "\n"), "\n") {
		if m := rangeDiffHeader.FindStringSubmatch(line); m != nil {
			flush()
			e := RangeDiffEntry{Status: m[3], Subject: m[6]}
			if m[1] != "-" {
				e.OldIndex, _ = strconv.Atoi(m[1])
				e.OldHash = m[2]
			}
			if m[4] != "-" {
				e.NewIndex, _ = strconv.Atoi(m[4])
				e.NewHash = m[5]
			}
			entries = append(entries, e)
			continue
		}
		if strings.HasPrefix(line, "    ") && len(entries) > 0 {
			patch = append(patch, line[4:])
		}
	}
	flush()
	return entries, nil
}
