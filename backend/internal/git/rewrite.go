package git

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// IsAncestor reports whether commit is an ancestor of (or equal to) of.
func (r *Runner) IsAncestor(ctx context.Context, commit, of string) (bool, error) {
	if err := checkRev(commit); err != nil {
		return false, err
	}
	if err := checkRev(of); err != nil {
		return false, err
	}
	_, err := r.Run(ctx, nil, "merge-base", "--is-ancestor", commit, of)
	if err == nil {
		return true, nil
	}
	var ge *Error
	if errors.As(err, &ge) && ge.ExitCode == 1 {
		return false, nil
	}
	return false, err
}

// resolveCommit returns the full hash of hash^{commit}.
func (r *Runner) resolveCommit(ctx context.Context, hash string) (string, error) {
	if err := checkRev(hash); err != nil {
		return "", err
	}
	return r.RunString(ctx, "rev-parse", "--verify", "--end-of-options", hash+"^{commit}")
}

// rewriteTarget validates a commit that is going to be rewritten: it must be
// in the current branch, not a merge, with no merges between it and HEAD.
// root reports that the commit has no parent.
func (r *Runner) rewriteTarget(ctx context.Context, hash, what string) (full string, root bool, err error) {
	if err := r.requireNoOperation(ctx, what); err != nil {
		return "", false, err
	}
	if full, err = r.resolveCommit(ctx, hash); err != nil {
		return "", false, err
	}
	short := shortHash(full)
	ok, err := r.IsAncestor(ctx, full, "HEAD")
	if err != nil {
		return "", false, err
	}
	if !ok {
		return "", false, fmt.Errorf("commit %s is not in the current branch", short)
	}
	_, parents, err := r.commitParents(ctx, full)
	if err != nil {
		return "", false, err
	}
	if len(parents) >= 2 {
		return "", false, fmt.Errorf("%s is a merge commit; use interactive rebase", short)
	}
	n, err := r.RunString(ctx, "rev-list", "--merges", "--count", full+"..HEAD")
	if err != nil {
		return "", false, err
	}
	if n != "0" {
		return "", false, fmt.Errorf("there are merge commits between %s and HEAD; use interactive rebase", short)
	}
	return full, len(parents) == 0, nil
}

func (r *Runner) headHash(ctx context.Context) (string, error) {
	return r.RunString(ctx, "rev-parse", "--verify", "HEAD")
}

// rewriteTodo builds a pick list from full..HEAD (full included), the first
// item getting action, and the matching rebase options.
func (r *Runner) rewriteTodo(ctx context.Context, full string, root bool, action string) ([]TodoItem, RebaseOptions, error) {
	rng := []string{"rev-list", "--reverse", full + "^..HEAD"}
	o := RebaseOptions{Upstream: full + "^", Autostash: true}
	if root {
		rng = []string{"rev-list", "--reverse", "HEAD"}
		o = RebaseOptions{Root: true, Autostash: true}
	}
	out, err := r.RunString(ctx, rng...)
	if err != nil {
		return nil, o, err
	}
	var todo []TodoItem
	for _, h := range strings.Fields(out) {
		todo = append(todo, TodoItem{Action: "pick", Hash: h})
	}
	if len(todo) == 0 || todo[0].Hash != full {
		return nil, o, errors.New("could not build the rebase list")
	}
	todo[0].Action = action
	return todo, o, nil
}

// RewordCommit changes the message of a commit in the current branch.
func (r *Runner) RewordCommit(ctx context.Context, hash, message string) (OpResult, error) {
	message = strings.ReplaceAll(message, "\r\n", "\n")
	if strings.TrimSpace(message) == "" {
		return OpResult{}, errors.New("commit message must not be empty")
	}
	full, root, err := r.rewriteTarget(ctx, hash, "reword a commit")
	if err != nil {
		return OpResult{}, err
	}
	head, err := r.headHash(ctx)
	if err != nil {
		return OpResult{}, err
	}
	if full == head {
		_, err := r.Run(ctx, strings.NewReader(message+"\n"), "commit", "--amend", "--only", "--cleanup=whitespace", "-F", "-")
		if err != nil {
			return OpResult{}, err
		}
		return OpResult{Success: true, Conflicts: []string{}}, nil
	}
	dir, err := os.MkdirTemp("", "consen-msg-")
	if err != nil {
		return OpResult{}, err
	}
	defer os.RemoveAll(dir)
	if err := os.WriteFile(filepath.Join(dir, full), []byte(message+"\n"), 0o600); err != nil {
		return OpResult{}, err
	}
	todo, o, err := r.rewriteTodo(ctx, full, root, "reword")
	if err != nil {
		return OpResult{}, err
	}
	return r.startTodo(ctx, o, todo, dir)
}

// EditCommit starts a rebase that stops at hash so it can be changed.
func (r *Runner) EditCommit(ctx context.Context, hash string) (OpResult, error) {
	full, root, err := r.rewriteTarget(ctx, hash, "edit a commit")
	if err != nil {
		return OpResult{}, err
	}
	todo, o, err := r.rewriteTodo(ctx, full, root, "edit")
	if err != nil {
		return OpResult{}, err
	}
	return r.startTodo(ctx, o, todo, "")
}

func (r *Runner) hasStaged(ctx context.Context) (bool, error) {
	_, err := r.Run(ctx, nil, "diff", "--cached", "--quiet")
	if err == nil {
		return false, nil
	}
	var ge *Error
	if errors.As(err, &ge) && ge.ExitCode == 1 {
		return true, nil
	}
	return false, err
}

// CreateFixupCommit commits the staged changes as a fixup! / squash! / amend!
// commit for hash (kind "fixup" | "squash" | "amend") and returns the new HEAD.
func (r *Runner) CreateFixupCommit(ctx context.Context, hash, kind, message string) (string, error) {
	if err := r.requireNoOperation(ctx, "create a fixup commit"); err != nil {
		return "", err
	}
	full, err := r.resolveCommit(ctx, hash)
	if err != nil {
		return "", err
	}
	ok, err := r.IsAncestor(ctx, full, "HEAD")
	if err != nil {
		return "", err
	}
	if !ok {
		return "", fmt.Errorf("commit %s is not in the current branch", shortHash(full))
	}
	staged, err := r.hasStaged(ctx)
	if err != nil {
		return "", err
	}
	blank := strings.TrimSpace(message) == ""
	message = strings.ReplaceAll(message, "\r\n", "\n")
	switch kind {
	case "fixup":
		if !staged {
			return "", errors.New("stage the changes for the fixup commit first")
		}
		_, err = r.Run(ctx, nil, "commit", "--fixup="+full)
	case "squash":
		if !staged {
			return "", errors.New("stage the changes for the fixup commit first")
		}
		args := []string{"commit", "--squash=" + full}
		if !blank {
			args = append(args, "--message="+message)
		}
		_, err = r.Run(ctx, nil, args...)
	case "amend":
		if !r.Features(ctx).FixupAmend {
			return "", errors.New("amend! commits need git 2.32 or newer")
		}
		if blank {
			mode := "reword"
			if staged {
				mode = "amend"
			}
			_, err = r.Run(ctx, nil, "commit", "--fixup="+mode+":"+full)
			break
		}
		subject, serr := r.RunString(ctx, "log", "-1", "--no-show-signature", "--format=%s", full)
		if serr != nil {
			return "", serr
		}
		args := []string{"commit", "--cleanup=whitespace", "-F", "-"}
		if !staged {
			args = append(args, "--allow-empty")
		}
		_, err = r.Run(ctx, strings.NewReader("amend! "+subject+"\n\n"+message+"\n"), args...)
	default:
		return "", fmt.Errorf("unknown fixup kind %q", kind)
	}
	if err != nil {
		return "", err
	}
	return r.headHash(ctx)
}

// AmendCommit folds the staged changes into hash.
func (r *Runner) AmendCommit(ctx context.Context, hash string) (OpResult, error) {
	full, root, err := r.rewriteTarget(ctx, hash, "amend a commit")
	if err != nil {
		return OpResult{}, err
	}
	staged, err := r.hasStaged(ctx)
	if err != nil {
		return OpResult{}, err
	}
	if !staged {
		return OpResult{}, errors.New("there are no staged changes to amend with")
	}
	head, err := r.headHash(ctx)
	if err != nil {
		return OpResult{}, err
	}
	if full == head {
		if _, err := r.Run(ctx, nil, "commit", "--amend", "--no-edit"); err != nil {
			return OpResult{}, err
		}
		return OpResult{Success: true, Conflicts: []string{}}, nil
	}
	if HelperExe == "" {
		return OpResult{}, errNoHelper
	}
	fix, err := r.CreateFixupCommit(ctx, full, "fixup", "")
	if err != nil {
		return OpResult{}, err
	}
	res, err := r.amendWithFixup(ctx, full, fix, root)
	if err != nil || (!res.Success && !res.InProgress) {
		// The rebase never started: give the changes back as staged.
		if cur, herr := r.headHash(ctx); herr == nil && cur == fix {
			if st, _ := r.RepoState(ctx); st == RepoClean {
				if _, rerr := r.Run(ctx, nil, "reset", "--soft", "HEAD~1"); rerr != nil && err == nil {
					err = rerr
				}
			}
		}
	}
	return res, err
}

// amendWithFixup replays full..HEAD with the fixup commit squashed into full;
// other fixup!/squash! commits in the range stay untouched.
func (r *Runner) amendWithFixup(ctx context.Context, full, fix string, root bool) (OpResult, error) {
	todo, o, err := r.rewriteTodo(ctx, full, root, "pick")
	if err != nil {
		return OpResult{}, err
	}
	out := []TodoItem{todo[0], {Action: "fixup", Hash: fix}}
	for _, it := range todo[1:] {
		if it.Hash != fix {
			out = append(out, it)
		}
	}
	return r.startTodo(ctx, o, out, "")
}
