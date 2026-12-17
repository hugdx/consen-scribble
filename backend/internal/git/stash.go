package git

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// ListStashes returns stash entries, newest first (never nil).
func (r *Runner) ListStashes(ctx context.Context) ([]Stash, error) {
	out, err := r.RunString(ctx, "stash", "list", "--format=%gd%x00%H%x00%ct%x00%gs")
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

// StashSave stashes local changes.
func (r *Runner) StashSave(ctx context.Context, message string, includeUntracked bool) error {
	args := []string{"stash", "push"}
	if includeUntracked {
		args = append(args, "-u")
	}
	if message != "" {
		args = append(args, "-m", message)
	}
	out, err := r.Run(ctx, nil, args...)
	if err != nil {
		return err
	}
	if strings.Contains(string(out), "No local changes to save") {
		return errors.New("no local changes to stash")
	}
	return nil
}

// StashStaged stashes only the staged changes (`git stash push --staged`,
// git 2.35+); unstaged changes stay in the working tree.
func (r *Runner) StashStaged(ctx context.Context, message string) error {
	args := []string{"stash", "push", "--staged"}
	if message != "" {
		args = append(args, "-m", message)
	}
	out, err := r.Run(ctx, nil, args...)
	if err != nil {
		return err
	}
	if strings.Contains(string(out), "No local changes to save") {
		return errors.New("no staged changes to stash")
	}
	return nil
}

// StashApply applies (or pops) a stash; conflicts are reported in the result.
func (r *Runner) StashApply(ctx context.Context, index int, pop bool) (OpResult, error) {
	if index < 0 {
		return OpResult{}, errors.New("invalid stash index")
	}
	verb := "apply"
	if pop {
		verb = "pop"
	}
	return r.runOp(ctx, "stash", verb, fmt.Sprintf("stash@{%d}", index))
}

func (r *Runner) StashDrop(ctx context.Context, index int) error {
	if index < 0 {
		return errors.New("invalid stash index")
	}
	_, err := r.Run(ctx, nil, "stash", "drop", fmt.Sprintf("stash@{%d}", index))
	return err
}
