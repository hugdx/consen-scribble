package git

import (
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
)

// ListStashes returns stash entries, newest first (never nil).
func (r *Runner) ListStashes(ctx context.Context) ([]Stash, error) {
	out, err := r.RunString(ctx, "stash", "list", "--no-show-signature", "--format=%gd%x00%H%x00%ct%x00%gs")
	if err != nil {
		return nil, err
	}
	res := []Stash{}
	for _, line := range strings.Split(strings.ReplaceAll(out, "\r", ""), "\n") {
		if line == "" {
			continue
		}
		f := strings.Split(line, "\x00")
		if len(f) < 4 {
			continue
		}
		idx := -1
		if a, b := strings.Index(f[0], "{"), strings.LastIndex(f[0], "}"); a >= 0 && b > a {
			if n, err := strconv.Atoi(f[0][a+1 : b]); err == nil {
				idx = n
			}
		}
		if idx < 0 {
			continue
		}
		date, _ := strconv.ParseInt(f[2], 10, 64)
		res = append(res, Stash{Index: idx, Ref: f[0], Hash: f[1], Message: f[3], Date: date})
	}
	return res, nil
}

// StashSave stashes local changes according to opts.
func (r *Runner) StashSave(ctx context.Context, opts StashOptions) error {
	if opts.Staged && (opts.IncludeUntracked || opts.KeepIndex) {
		return errors.New("a staged-only stash cannot keep the index or include untracked files")
	}
	args := []string{}
	if len(opts.Paths) > 0 {
		args = append(args, "--literal-pathspecs")
	}
	args = append(args, "stash", "push")
	if opts.IncludeUntracked {
		args = append(args, "-u")
	}
	if opts.KeepIndex {
		args = append(args, "--keep-index")
	}
	if opts.Staged {
		args = append(args, "--staged")
	}
	if opts.Message != "" {
		args = append(args, "--message="+opts.Message)
	}
	var stdin io.Reader
	if len(opts.Paths) > 0 {
		args = append(args, "--pathspec-from-file=-", "--pathspec-file-nul")
		stdin = pathspecStdin(opts.Paths)
	}
	out, err := r.Run(ctx, stdin, args...)
	if err != nil {
		return err
	}
	if strings.Contains(string(out), "No local changes to save") {
		if opts.Staged {
			return errors.New("no staged changes to stash")
		}
		return errors.New("no local changes to stash")
	}
	return nil
}

// StashApply applies (or pops) a stash; conflicts are reported in the result.
// restoreIndex also restores the staged state (--index).
func (r *Runner) StashApply(ctx context.Context, index int, pop, restoreIndex bool) (OpResult, error) {
	if index < 0 {
		return OpResult{}, errors.New("invalid stash index")
	}
	verb := "apply"
	if pop {
		verb = "pop"
	}
	args := []string{"stash", verb}
	if restoreIndex {
		args = append(args, "--index")
	}
	return r.runOp(ctx, append(args, fmt.Sprintf("stash@{%d}", index))...)
}

// StashBranch creates a branch from a stash and drops the stash.
func (r *Runner) StashBranch(ctx context.Context, index int, name string) (OpResult, error) {
	if index < 0 {
		return OpResult{}, errors.New("invalid stash index")
	}
	if err := r.validateBranchName(ctx, name); err != nil {
		return OpResult{}, err
	}
	return r.runOp(ctx, "stash", "branch", name, fmt.Sprintf("stash@{%d}", index))
}

var stashSubjectPrefix = regexp.MustCompile(`^(WIP on|On) [^:]*: `)

// StashRename changes the message of stash@{index} and keeps the order of all
// stashes. Git has no rename, so stashes 0..index are dropped and stored again
// (oldest first). Every hash is resolved before the first drop; if a later step
// fails the error lists the hashes so they can be restored with
// `git stash store -m <message> <hash>`.
func (r *Runner) StashRename(ctx context.Context, index int, message string) error {
	message = strings.TrimSpace(message)
	if index < 0 {
		return errors.New("invalid stash index")
	}
	if message == "" {
		return errors.New("stash message is empty")
	}
	list, err := r.ListStashes(ctx)
	if err != nil {
		return err
	}
	if index >= len(list) {
		return fmt.Errorf("stash@{%d} does not exist", index)
	}
	entries := make([]Stash, index+1)
	for _, s := range list {
		if s.Index >= 0 && s.Index <= index {
			entries[s.Index] = s
		}
	}
	for i, e := range entries {
		if e.Hash == "" {
			return fmt.Errorf("stash@{%d} could not be read", i)
		}
	}
	subjects := make([]string, len(entries))
	for i, e := range entries {
		subjects[i] = e.Message
	}
	subjects[index] = stashSubjectPrefix.FindString(entries[index].Message) + message

	for i := 0; i <= index; i++ {
		if _, err := r.Run(ctx, nil, "stash", "drop", "-q", "stash@{0}"); err != nil {
			if i == 0 {
				return err
			}
			return stashRenameFailure(entries, subjects, err)
		}
	}
	for k := index; k >= 0; k-- {
		if _, err := r.Run(ctx, nil, "stash", "store", "--message="+subjects[k], entries[k].Hash); err != nil {
			return stashRenameFailure(entries, subjects, err)
		}
	}
	return nil
}

func stashRenameFailure(entries []Stash, subjects []string, cause error) error {
	var b strings.Builder
	fmt.Fprintf(&b, "renaming the stash failed (%v); stashes may be missing. Restore them oldest first with `git stash store -m <message> <hash>`:", cause)
	for k := len(entries) - 1; k >= 0; k-- {
		fmt.Fprintf(&b, "\n%s  %s", entries[k].Hash, subjects[k])
	}
	return errors.New(b.String())
}

// StashClear removes every stash.
func (r *Runner) StashClear(ctx context.Context) error {
	_, err := r.Run(ctx, nil, "stash", "clear")
	return err
}

func (r *Runner) StashDrop(ctx context.Context, index int) error {
	if index < 0 {
		return errors.New("invalid stash index")
	}
	_, err := r.Run(ctx, nil, "stash", "drop", fmt.Sprintf("stash@{%d}", index))
	return err
}
