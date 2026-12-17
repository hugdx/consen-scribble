package git

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"strings"
)

// conflictPaths lists unmerged paths (repo-relative, '/' separated).
func (r *Runner) conflictPaths(ctx context.Context) []string {
	out, err := r.Run(ctx, nil, "diff", "--name-only", "--diff-filter=U", "-z")
	res := []string{}
	if err != nil {
		return res
	}
	for _, p := range strings.Split(string(out), "\x00") {
		if p != "" {
			res = append(res, p)
		}
	}
	return res
}

// opOutput builds combined text output from stdout and a possible git error.
func opOutput(stdout []byte, err error) string {
	s := strings.TrimSpace(string(stdout))
	var ge *Error
	if errors.As(err, &ge) {
		if e := strings.TrimSpace(ge.Stderr); e != "" {
			if s != "" {
				s += "\n"
			}
			s += e
		}
	}
	return RedactURL(s)
}

// classifyOpResult turns the outcome of a git command that may stop on
// conflicts into an OpResult. A failure is a "stopped" result (nil error) only
// when it left conflicts, or left an operation in progress that was not already
// running (preState clean); otherwise git's error is returned.
func (r *Runner) classifyOpResult(ctx context.Context, output string, err error, preState RepoState) (OpResult, error) {
	var ge *Error
	if err != nil && !errors.As(err, &ge) {
		return OpResult{}, err
	}
	st, _ := r.RepoState(ctx)
	inProgress := st != RepoClean
	conflicts := r.conflictPaths(ctx)
	if err == nil {
		// Success with unmerged paths: re-applying autostashed changes conflicted
		// (the stash is kept); the caller reports it instead of "completed".
		return OpResult{Success: true, InProgress: inProgress, Conflicts: conflicts, Output: output}, nil
	}
	// A conflicting stash apply leaves conflicts but no state file.
	if len(conflicts) > 0 {
		return OpResult{Success: false, InProgress: inProgress, Conflicts: conflicts, Output: output}, nil
	}
	if inProgress && preState == RepoClean {
		return OpResult{Success: false, InProgress: true, Conflicts: []string{}, Output: output}, nil
	}
	return OpResult{}, err
}

// sameConflicts reports whether the unmerged paths are still exactly pre (not
// empty): a failed command that did not change them was refused by git because
// of the files that were already unmerged, so git's error is the answer.
func (r *Runner) sameConflicts(ctx context.Context, pre []string) bool {
	return len(pre) > 0 && reflect.DeepEqual(pre, r.conflictPaths(ctx))
}

// runOp runs a git command that may stop on conflicts.
func (r *Runner) runOp(ctx context.Context, args ...string) (OpResult, error) {
	out, err := r.Run(ctx, nil, args...)
	return r.classifyOpResult(ctx, opOutput(out, err), err, RepoClean)
}

var strategyOptionRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9-]*(=\S+)?$`)

// Merge merges opts.Branch into the current branch.
func (r *Runner) Merge(ctx context.Context, opts MergeOptions) (OpResult, error) {
	if opts.Branch == "" {
		return OpResult{}, errors.New("branch to merge is empty")
	}
	if strings.HasPrefix(opts.Branch, "-") {
		return OpResult{}, fmt.Errorf("invalid branch %q", opts.Branch)
	}
	if err := r.requireNoOperation(ctx, "merge"); err != nil {
		return OpResult{}, err
	}
	if opts.StrategyOption != "" && !strategyOptionRe.MatchString(opts.StrategyOption) {
		return OpResult{}, fmt.Errorf("invalid strategy option %q", opts.StrategyOption)
	}
	args := []string{"merge"}
	if opts.NoFF {
		args = append(args, "--no-ff")
	}
	switch opts.Strategy {
	case "":
	case "resolve", "recursive", "octopus", "ours", "subtree", "ort":
		args = append(args, "--strategy="+opts.Strategy)
	default:
		return OpResult{}, fmt.Errorf("unknown merge strategy %q", opts.Strategy)
	}
	if opts.StrategyOption != "" {
		args = append(args, "--strategy-option="+opts.StrategyOption)
	}
	if opts.Squash {
		args = append(args, "--squash")
	}
	if opts.NoCommit {
		args = append(args, "--no-commit")
	}
	if opts.AllowUnrelated {
		args = append(args, "--allow-unrelated-histories")
	}
	if opts.Log > 0 {
		args = append(args, fmt.Sprintf("--log=%d", opts.Log))
	}
	if opts.Message != "" {
		args = append(args, "-m", opts.Message)
	} else {
		args = append(args, "--no-edit")
	}
	args = append(args, opts.Branch)
	return r.runOp(ctx, args...)
}

// Rebase rebases the current branch onto onto.
func (r *Runner) Rebase(ctx context.Context, onto string) (OpResult, error) {
	return r.RebaseWith(ctx, RebaseOptions{Upstream: onto})
}

// requireNoOperation errors when a merge, rebase, patch application, cherry-pick or revert is in progress.
func (r *Runner) requireNoOperation(ctx context.Context, what string) error {
	st, err := r.RepoState(ctx)
	if err != nil {
		return err
	}
	var in string
	switch st {
	case RepoMerging:
		in = "a merge"
	case RepoRebasing:
		in = "a rebase"
	case RepoApplying:
		in = "a patch application"
	case RepoCherryPick:
		in = "a cherry-pick"
	case RepoReverting:
		in = "a revert"
	default:
		return nil
	}
	return fmt.Errorf("cannot %s while %s is in progress", what, in)
}

func checkPickInput(commits []string, mainline int) error {
	if len(commits) == 0 {
		return errors.New("no commits selected")
	}
	for _, c := range commits {
		if err := checkRev(c); err != nil {
			return err
		}
	}
	if mainline < 0 {
		return fmt.Errorf("invalid mainline parent %d", mainline)
	}
	return nil
}

// CherryPickWith applies o.Commits in order.
func (r *Runner) CherryPickWith(ctx context.Context, o CherryPickOptions) (OpResult, error) {
	if err := checkPickInput(o.Commits, o.Mainline); err != nil {
		return OpResult{}, err
	}
	if err := r.requireNoOperation(ctx, "cherry-pick"); err != nil {
		return OpResult{}, err
	}
	args := []string{"cherry-pick"}
	if o.RecordOrigin {
		args = append(args, "-x")
	}
	if o.NoCommit {
		args = append(args, "-n")
	}
	if o.Mainline > 0 {
		args = append(args, fmt.Sprintf("--mainline=%d", o.Mainline))
	}
	return r.runOp(ctx, append(args, o.Commits...)...)
}

// RevertWith reverts o.Commits in order.
func (r *Runner) RevertWith(ctx context.Context, o RevertOptions) (OpResult, error) {
	if err := checkPickInput(o.Commits, o.Mainline); err != nil {
		return OpResult{}, err
	}
	if err := r.requireNoOperation(ctx, "revert"); err != nil {
		return OpResult{}, err
	}
	args := []string{"revert", "--no-edit"}
	if o.NoCommit {
		args = append(args, "-n")
	}
	if o.Mainline > 0 {
		args = append(args, fmt.Sprintf("--mainline=%d", o.Mainline))
	}
	return r.runOp(ctx, append(args, o.Commits...)...)
}

func (r *Runner) CherryPick(ctx context.Context, hash string) (OpResult, error) {
	return r.CherryPickWith(ctx, CherryPickOptions{Commits: []string{hash}})
}

func (r *Runner) Revert(ctx context.Context, hash string) (OpResult, error) {
	return r.RevertWith(ctx, RevertOptions{Commits: []string{hash}})
}

func opCommand(state RepoState) (string, error) {
	switch state {
	case RepoMerging:
		return "merge", nil
	case RepoRebasing:
		return "rebase", nil
	case RepoApplying:
		return "am", nil
	case RepoCherryPick:
		return "cherry-pick", nil
	case RepoReverting:
		return "revert", nil
	}
	return "", errors.New("no merge, rebase, patch application, cherry-pick or revert is in progress")
}

// ContinueOperation continues the operation in progress once conflicts are resolved.
func (r *Runner) ContinueOperation(ctx context.Context) (OpResult, error) {
	st, err := r.RepoState(ctx)
	if err != nil {
		return OpResult{}, err
	}
	cmd, err := opCommand(st)
	if err != nil {
		return OpResult{}, err
	}
	if c := r.conflictPaths(ctx); len(c) > 0 {
		return OpResult{Success: false, InProgress: true, Conflicts: c, Output: "unresolved conflicts remain"}, nil
	}
	if st == RepoMerging {
		return r.runOp(ctx, "commit", "--no-edit")
	}
	if st == RepoRebasing {
		return r.rebaseStep(ctx, "--continue")
	}
	return r.runOp(ctx, cmd, "--continue")
}

// AbortOperation aborts the operation in progress.
func (r *Runner) AbortOperation(ctx context.Context) error {
	st, err := r.RepoState(ctx)
	if err != nil {
		return err
	}
	cmd, err := opCommand(st)
	if err != nil {
		return err
	}
	_, err = r.Run(ctx, nil, cmd, "--abort")
	return err
}

// SkipOperation skips the current commit of a rebase / am / cherry-pick / revert.
func (r *Runner) SkipOperation(ctx context.Context) (OpResult, error) {
	st, err := r.RepoState(ctx)
	if err != nil {
		return OpResult{}, err
	}
	cmd, err := opCommand(st)
	if err != nil {
		return OpResult{}, err
	}
	if st == RepoMerging {
		return OpResult{}, errors.New("a merge cannot be skipped; abort it instead")
	}
	if st == RepoRebasing {
		return r.rebaseStep(ctx, "--skip")
	}
	return r.runOp(ctx, cmd, "--skip")
}

// ResetTo resets HEAD to hash; mode is soft, mixed, hard, merge or keep.
func (r *Runner) ResetTo(ctx context.Context, hash, mode string) error {
	switch mode {
	case "soft", "mixed", "hard", "merge", "keep":
	default:
		return fmt.Errorf("invalid reset mode %q", mode)
	}
	if err := checkRev(hash); err != nil {
		return err
	}
	_, err := r.Run(ctx, nil, "reset", "--"+mode, hash, "--")
	return err
}
