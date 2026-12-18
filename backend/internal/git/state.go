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

// RepoState detects an in-progress merge / rebase / am / cherry-pick / revert by
// looking for git's marker files. A multi-commit cherry-pick or revert that
// stopped and was committed by hand has no CHERRY_PICK_HEAD / REVERT_HEAD any
// more; the remaining sequencer/todo still identifies it.
func (r *Runner) RepoState(ctx context.Context) (RepoState, error) {
	st, _, err := r.stateAndPaths(ctx)
	return st, err
}

// opPaths are the state files inspected, in the order stateAndPaths returns them.
var opPaths = []string{"rebase-merge", "rebase-apply", "MERGE_HEAD",
	"CHERRY_PICK_HEAD", "REVERT_HEAD", "sequencer/todo", "BISECT_START"}

// stateAndPaths returns the repo state together with the resolved opPaths.
func (r *Runner) stateAndPaths(ctx context.Context) (RepoState, []string, error) {
	p, err := r.gitPaths(ctx, opPaths...)
	if err != nil {
		return RepoClean, nil, err
	}
	if p == nil {
		return RepoClean, nil, nil
	}
	switch {
	case pathExists(filepath.Join(p[1], "applying")):
		return RepoApplying, p, nil
	case pathExists(p[0]) || pathExists(p[1]):
		return RepoRebasing, p, nil
	case pathExists(p[2]):
		return RepoMerging, p, nil
	case pathExists(p[3]):
		return RepoCherryPick, p, nil
	case pathExists(p[4]):
		return RepoReverting, p, nil
	}
	if lines := todoLines(p[5]); len(lines) > 0 {
		switch todoWord(lines[0]) {
		case "pick":
			return RepoCherryPick, p, nil
		case "revert":
			return RepoReverting, p, nil
		}
	}
	return RepoClean, p, nil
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
	f := strings.Fields(line)
	if len(f) == 0 {
		return ""
	}
	return normalizeTodoWord(f[0])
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
	st, p, err := r.stateAndPaths(ctx)
	if err != nil {
		return OperationInfo{Kind: RepoClean}, err
	}
	return r.operationFrom(ctx, st, p, nil), nil
}

// operationFrom builds the OperationInfo for an already detected state. conflicts
// are the known unmerged paths; nil means "look them up".
func (r *Runner) operationFrom(ctx context.Context, st RepoState, p []string, conflicts []string) OperationInfo {
	op := OperationInfo{Kind: st}
	if st == RepoClean || p == nil {
		return op
	}
	switch st {
	case RepoRebasing:
		r.fillRebase(&op, p[0], p[1])
	case RepoApplying:
		r.fillAm(&op, p[1])
	case RepoMerging:
		op.Action = "merge"
		op.Hash = firstLine(readTrim(p[2]))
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
	if conflicts == nil {
		conflicts = r.conflictPaths(ctx)
	}
	if len(conflicts) > 0 {
		op.Stopped = "conflict"
	} else if st == RepoRebasing && pathExists(filepath.Join(p[0], "amend")) {
		op.Stopped = "edit"
	} else if op.Action == "exec" || op.Action == "break" {
		op.Stopped = op.Action
	} else if st == RepoApplying {
		op.Stopped = "patch" // the patch did not apply
	}
	return op
}

func firstLine(s string) string {
	l, _, _ := strings.Cut(s, "\n")
	return strings.TrimSpace(l)
}

// fillAm reads rebase-apply/ of a stopped `git am`. The patch's hash belongs to
// another repository, so Hash stays empty and the subject comes from info.
func (r *Runner) fillAm(op *OperationInfo, applyDir string) {
	op.Step = atoi(readTrim(filepath.Join(applyDir, "next")))
	op.Total = atoi(readTrim(filepath.Join(applyDir, "last")))
	op.Action = "apply"
	for _, l := range strings.Split(strings.ReplaceAll(readTrim(filepath.Join(applyDir, "info")), "\r\n", "\n"), "\n") {
		if s, ok := strings.CutPrefix(l, "Subject: "); ok {
			op.Subject = strings.TrimSpace(s)
			break
		}
	}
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
			line := done[len(done)-1]
			word := strings.Fields(line)[0]
			op.Action = normalizeTodoWord(word)
			rest := strings.TrimSpace(strings.TrimPrefix(line, word))
			switch op.Action {
			case "exec", "update-ref":
				op.Arg = rest
			case "break", "label", "reset", "drop":
			default:
				fields := strings.Fields(rest)
				hasFlag := len(fields) > 1 && strings.HasPrefix(fields[0], "-")
				if hasFlag {
					op.Arg = fields[0]
					fields = fields[1:]
				}
				// "merge <label>" without -C/-c names no commit.
				if len(fields) > 0 && (op.Action != "merge" || hasFlag) {
					op.Hash = fields[0]
				}
			}
		}
	}
}
