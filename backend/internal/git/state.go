package git

import (
	"context"
	"os"
	"path/filepath"
	"strings"
)

// gitPaths resolves state-file names with `rev-parse --git-path` (correct for
// worktrees and submodules) and returns absolute paths in the same order.
func (r *Runner) gitPaths(ctx context.Context, names ...string) ([]string, error) {
	args := []string{"rev-parse"}
	for _, n := range names {
		args = append(args, "--git-path", n)
	}
	out, err := r.RunString(ctx, args...)
	if err != nil {
		return nil, err
	}
	paths := strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n")
	if len(paths) != len(names) {
		return nil, nil
	}
	for i, p := range paths {
		if !filepath.IsAbs(p) {
			paths[i] = filepath.Join(r.Dir, p)
		}
	}
	return paths, nil
}

func pathExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// RepoState detects an in-progress merge / rebase / cherry-pick / revert by
// looking for git's marker files. A multi-commit cherry-pick or revert that
// stopped and was committed by hand has no CHERRY_PICK_HEAD / REVERT_HEAD any
// more; the remaining sequencer/todo still identifies it.
func (r *Runner) RepoState(ctx context.Context) (RepoState, error) {
	p, err := r.gitPaths(ctx, "rebase-merge", "rebase-apply", "MERGE_HEAD",
		"CHERRY_PICK_HEAD", "REVERT_HEAD", "sequencer/todo")
	if err != nil {
		return RepoClean, err
	}
	if p == nil {
		return RepoClean, nil
	}
	switch {
	case pathExists(p[0]) || pathExists(p[1]):
		return RepoRebasing, nil
	case pathExists(p[2]):
		return RepoMerging, nil
	case pathExists(p[3]):
		return RepoCherryPick, nil
	case pathExists(p[4]):
		return RepoReverting, nil
	}
	if lines := todoLines(p[5]); len(lines) > 0 {
		switch todoWord(lines[0]) {
		case "pick":
			return RepoCherryPick, nil
		case "revert":
			return RepoReverting, nil
		}
	}
	return RepoClean, nil
}

// todoLines returns the non-empty, non-comment lines of a todo/done file.
func todoLines(path string) []string {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var res []string
	for _, l := range strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n") {
		l = strings.TrimSpace(l)
		if l != "" && !strings.HasPrefix(l, "#") {
			res = append(res, l)
		}
	}
	return res
}

func todoWord(line string) string {
	w, _, _ := strings.Cut(line, " ")
	return normalizeTodoWord(w)
}

func normalizeTodoWord(w string) string {
	switch w {
	case "p":
		return "pick"
	case "r":
		return "reword"
	case "e":
		return "edit"
	case "s":
		return "squash"
	case "f":
		return "fixup"
	case "x":
		return "exec"
	case "b":
		return "break"
	case "d":
		return "drop"
	case "l":
		return "label"
	case "t":
		return "reset"
	case "m":
		return "merge"
	case "u":
		return "update-ref"
	}
	return w
}

func readTrim(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

func atoi(s string) int {
	n := 0
	for _, c := range strings.TrimSpace(s) {
		if c < '0' || c > '9' {
			return 0
		}
		n = n*10 + int(c-'0')
	}
	return n
}

// Operation describes the operation in progress (Kind == RepoClean if none).
func (r *Runner) Operation(ctx context.Context) (OperationInfo, error) {
	st, err := r.RepoState(ctx)
	if err != nil || st == RepoClean {
		return OperationInfo{Kind: RepoClean}, err
	}
	p, err := r.gitPaths(ctx, "rebase-merge", "rebase-apply", "MERGE_HEAD",
		"CHERRY_PICK_HEAD", "REVERT_HEAD", "sequencer/todo")
	if err != nil || p == nil {
		return OperationInfo{Kind: st}, err
	}
	op := OperationInfo{Kind: st}
	switch st {
	case RepoRebasing:
		r.fillRebase(&op, p[0], p[1])
	case RepoMerging:
		op.Action = "merge"
		if first, _, _ := strings.Cut(readTrim(p[2]), "\n"); first != "" {
			op.Hash = strings.TrimSpace(first)
		}
	case RepoCherryPick:
		op.Action = "pick"
		op.Hash = firstLine(readTrim(p[3]))
		op.Remaining = len(todoLines(p[5]))
	case RepoReverting:
		op.Action = "revert"
		op.Hash = firstLine(readTrim(p[4]))
		op.Remaining = len(todoLines(p[5]))
	}
	if op.Hash != "" {
		if s, err := r.RunString(ctx, "log", "-1", "--no-show-signature", "--format=%s", op.Hash, "--"); err == nil {
			op.Subject = s
		}
	}
	if len(r.conflictPaths(ctx)) > 0 {
		op.Stopped = "conflict"
	} else if st == RepoRebasing && pathExists(filepath.Join(p[0], "amend")) {
		op.Stopped = "edit"
	} else if op.Action == "exec" || op.Action == "break" {
		op.Stopped = op.Action
	}
	return op, nil
}

func firstLine(s string) string {
	l, _, _ := strings.Cut(s, "\n")
	return strings.TrimSpace(l)
}

// fillRebase reads rebase-merge/ (or rebase-apply/) state files.
func (r *Runner) fillRebase(op *OperationInfo, merge, apply string) {
	dir := merge
	stepFile, totalFile := "msgnum", "end"
	if !pathExists(merge) {
		dir = apply
		stepFile, totalFile = "next", "last"
	}
	op.Step = atoi(readTrim(filepath.Join(dir, stepFile)))
	op.Total = atoi(readTrim(filepath.Join(dir, totalFile)))
	if hn := readTrim(filepath.Join(dir, "head-name")); strings.HasPrefix(hn, "refs/heads/") {
		op.HeadName = strings.TrimPrefix(hn, "refs/heads/")
	}
	op.Onto = readTrim(filepath.Join(dir, "onto"))
	op.Action = "pick"
	if dir == merge {
		op.Remaining = len(todoLines(filepath.Join(dir, "git-rebase-todo")))
		if done := todoLines(filepath.Join(dir, "done")); len(done) > 0 {
			word, rest, _ := strings.Cut(done[len(done)-1], " ")
			op.Action = normalizeTodoWord(word)
			rest = strings.TrimSpace(rest)
			switch op.Action {
			case "exec", "update-ref":
				op.Arg = rest
			case "break", "label", "reset", "drop":
			default:
				fields := strings.Fields(rest)
				if len(fields) > 1 && strings.HasPrefix(fields[0], "-") {
					op.Arg = fields[0]
					fields = fields[1:]
				}
				if len(fields) > 0 {
					op.Hash = fields[0]
				}
			}
		}
	}
}
