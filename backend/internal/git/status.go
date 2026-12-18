package git

import (
	"context"
	"strconv"
	"strings"
)

// Status returns branch information plus staged, unstaged (incl. untracked)
// and conflicted files. Slices are never nil.
func (r *Runner) Status(ctx context.Context) (Status, error) {
	st := Status{Staged: []FileChange{}, Unstaged: []FileChange{}, Conflicts: []FileChange{}, State: RepoClean, Operation: OperationInfo{Kind: RepoClean}}
	out, err := r.Run(ctx, nil, "status", "--porcelain=v2", "-z", "--branch", "--untracked-files=all")
	if err != nil {
		return st, err
	}
	parseStatus(string(out), &st)

	if len(st.Staged) > 0 {
		applyNumstat(r.numstat(ctx, "--cached"), st.Staged)
	}
	if len(st.Unstaged) > 0 {
		applyNumstat(r.numstat(ctx), st.Unstaged)
	}
	if state, p, err := r.stateAndPaths(ctx); err == nil {
		st.State = state
		st.Bisecting = p != nil && pathExists(p[6])
		if state != RepoClean {
			conflicts := make([]string, 0, len(st.Conflicts))
			for _, c := range st.Conflicts {
				conflicts = append(conflicts, c.Path)
			}
			st.Operation = r.operationFrom(ctx, state, p, conflicts)
		}
	}
	return st, nil
}

func parseStatus(out string, st *Status) {
	recs := strings.Split(out, "\x00")
	for i := 0; i < len(recs); i++ {
		rec := recs[i]
		if rec == "" {
			continue
		}
		switch rec[0] {
		case '#':
			parseBranchHeader(rec, st)
		case '1':
			// 1 XY sub mH mI mW hH hI path
			f := strings.SplitN(rec, " ", 9)
			if len(f) < 9 {
				continue
			}
			addChange(st, f[1], f[8], "")
		case '2':
			// 2 XY sub mH mI mW hH hI Xscore path \0 origPath
			f := strings.SplitN(rec, " ", 10)
			if len(f) < 10 {
				continue
			}
			orig := ""
			if i+1 < len(recs) {
				i++
				orig = recs[i]
			}
			addChange(st, f[1], f[9], orig)
		case 'u':
			// u XY sub m1 m2 m3 mW h1 h2 h3 path
			f := strings.SplitN(rec, " ", 11)
			if len(f) < 11 {
				continue
			}
			st.Conflicts = append(st.Conflicts, FileChange{Path: f[10], State: StateConflicted})
		case '?':
			if len(rec) > 2 {
				st.Unstaged = append(st.Unstaged, FileChange{Path: rec[2:], State: StateUntracked, Added: -1, Deleted: -1})
			}
		}
	}
}

func parseBranchHeader(rec string, st *Status) {
	key, val, _ := strings.Cut(strings.TrimPrefix(rec, "# "), " ")
	switch key {
	case "branch.oid":
		if val != "(initial)" {
			st.HeadHash = val
		}
	case "branch.head":
		if val == "(detached)" {
			st.Detached = true
		} else {
			st.Branch = val
		}
	case "branch.upstream":
		st.Upstream = val
		st.UpstreamGone = true // branch.ab follows when the upstream still exists
	case "branch.ab":
		st.UpstreamGone = false
		for _, p := range strings.Fields(val) {
			n, _ := strconv.Atoi(p[1:])
			if p[0] == '+' {
				st.Ahead = n
			} else if p[0] == '-' {
				st.Behind = n
			}
		}
	}
}

func stateFromCode(c byte) (FileState, bool) {
	switch c {
	case 'M':
		return StateModified, true
	case 'A':
		return StateAdded, true
	case 'D':
		return StateDeleted, true
	case 'R':
		return StateRenamed, true
	case 'C':
		return StateCopied, true
	case 'T':
		return StateTypeChange, true
	}
	return "", false
}

func addChange(st *Status, xy, path, orig string) {
	if len(xy) < 2 {
		return
	}
	if s, ok := stateFromCode(xy[0]); ok {
		st.Staged = append(st.Staged, FileChange{Path: path, OldPath: orig, State: s})
	}
	if s, ok := stateFromCode(xy[1]); ok {
		fc := FileChange{Path: path, State: s}
		if xy[1] == 'R' || xy[1] == 'C' { // only with renames=worktree; treat as modified
			fc.State = StateModified
		}
		st.Unstaged = append(st.Unstaged, fc)
	}
}

type numstatEntry struct{ added, deleted int }

// numstat returns counts keyed by (new) path; binary files are -1/-1.
func (r *Runner) numstat(ctx context.Context, extra ...string) map[string]numstatEntry {
	args := append([]string{"diff"}, extra...)
	args = append(args, "--numstat", "-z")
	out, err := r.Run(ctx, nil, args...)
	m := map[string]numstatEntry{}
	if err != nil {
		return m
	}
	recs := strings.Split(string(out), "\x00")
	for i := 0; i < len(recs); i++ {
		parts := strings.SplitN(recs[i], "\t", 3)
		if len(parts) < 3 {
			continue
		}
		e := numstatEntry{-1, -1}
		if parts[0] != "-" {
			e.added, _ = strconv.Atoi(parts[0])
			e.deleted, _ = strconv.Atoi(parts[1])
		}
		path := parts[2]
		if path == "" { // rename/copy: old\0new follow
			if i+2 < len(recs) {
				path = recs[i+2]
				i += 2
			}
		}
		m[path] = e
	}
	return m
}

func applyNumstat(m map[string]numstatEntry, list []FileChange) {
	for i := range list {
		if list[i].State == StateUntracked {
			continue
		}
		if e, ok := m[list[i].Path]; ok {
			list[i].Added, list[i].Deleted = e.added, e.deleted
			list[i].Binary = e.added < 0
		} else {
			list[i].Added, list[i].Deleted = -1, -1
		}
	}
}

// ListIgnored returns ignored files; fully ignored directories are collapsed
// into one entry that keeps its trailing "/". The slice is never nil.
func (r *Runner) ListIgnored(ctx context.Context) ([]FileChange, error) {
	list := []FileChange{}
	out, err := r.Run(ctx, nil, "ls-files", "--others", "--ignored", "--exclude-standard", "--directory", "-z")
	if err != nil {
		return list, err
	}
	for _, p := range strings.Split(string(out), "\x00") {
		if p != "" {
			list = append(list, FileChange{Path: p, State: StateIgnored, Added: -1, Deleted: -1})
		}
	}
	return list, nil
}
