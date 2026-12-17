package git

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var trackRe = regexp.MustCompile(`(ahead|behind) (\d+)`)

// parseTrack parses `%(upstream:track)` output: "[ahead 1, behind 2]", "[gone]".
func parseTrack(s string) (ahead, behind int, gone bool) {
	gone = strings.TrimSpace(s) == "[gone]"
	for _, m := range trackRe.FindAllStringSubmatch(s, -1) {
		n, _ := strconv.Atoi(m[2])
		if m[1] == "ahead" {
			ahead = n
		} else {
			behind = n
		}
	}
	return
}

// ListBranches returns local and remote-tracking branches (never nil).
func (r *Runner) ListBranches(ctx context.Context) ([]Branch, error) {
	format := "%(refname)%00%(refname:short)%00%(objectname)%00%(upstream:short)%00%(upstream:track)%00%(HEAD)%00%(subject)%00%(committerdate:unix)"
	out, err := r.RunString(ctx, "for-each-ref", "--format="+format, "refs/heads", "refs/remotes")
	if err != nil {
		return nil, err
	}
	res := []Branch{}
	for _, line := range strings.Split(strings.ReplaceAll(out, "\r", ""), "\n") {
		if line == "" {
			continue
		}
		f := strings.Split(line, "\x00")
		if len(f) < 8 {
			continue
		}
		full := f[0]
		isRemote := strings.HasPrefix(full, "refs/remotes/")
		if isRemote && strings.HasSuffix(full, "/HEAD") {
			continue
		}
		ahead, behind, gone := parseTrack(f[4])
		date, _ := strconv.ParseInt(f[7], 10, 64)
		name := f[1]
		if isRemote {
			name = strings.TrimPrefix(full, "refs/remotes/")
		} else {
			name = strings.TrimPrefix(full, "refs/heads/")
		}
		res = append(res, Branch{
			Name: name, FullName: full, IsRemote: isRemote,
			IsCurrent: f[5] == "*", Hash: f[2], Upstream: f[3],
			Ahead: ahead, Behind: behind, UpstreamGone: gone, Subject: f[6], CommitDate: date,
		})
	}
	return res, nil
}

func (r *Runner) validateBranchName(ctx context.Context, name string) error {
	if strings.TrimSpace(name) == "" {
		return errors.New("branch name is empty")
	}
	if _, err := r.Run(ctx, nil, "check-ref-format", "--branch", name); err != nil {
		return fmt.Errorf("invalid branch name %q", name)
	}
	return nil
}

// RefExists reports whether the fully qualified ref exists.
func (r *Runner) RefExists(ctx context.Context, full string) bool {
	_, err := r.Run(ctx, nil, "show-ref", "--verify", "--quiet", full)
	return err == nil
}

// CreateBranch creates a branch at start ("" = HEAD), optionally switching to it.
func (r *Runner) CreateBranch(ctx context.Context, name, start string, checkout bool) error {
	if err := r.validateBranchName(ctx, name); err != nil {
		return err
	}
	var args []string
	if checkout {
		args = []string{"switch", "-c", name}
	} else {
		args = []string{"branch", name}
	}
	if start != "" {
		args = append(args, start)
	}
	_, err := r.Run(ctx, nil, args...)
	return err
}

// Checkout switches to a local branch, tracks a remote branch, or detaches at a tag/commit.
func (r *Runner) Checkout(ctx context.Context, ref string) error {
	if ref == "" {
		return errors.New("ref is empty")
	}
	switch {
	case r.RefExists(ctx, "refs/heads/"+ref):
		_, err := r.Run(ctx, nil, "switch", ref)
		return err
	case r.RefExists(ctx, "refs/remotes/"+ref):
		i := strings.Index(ref, "/")
		if i < 0 {
			return fmt.Errorf("invalid remote branch %q", ref)
		}
		local := ref[i+1:]
		if r.RefExists(ctx, "refs/heads/"+local) {
			_, err := r.Run(ctx, nil, "switch", local)
			return err
		}
		_, err := r.Run(ctx, nil, "switch", "--track", "-c", local, ref)
		return err
	default:
		_, err := r.Run(ctx, nil, "switch", "--detach", ref)
		return err
	}
}

// DeleteBranch deletes a local branch.
func (r *Runner) DeleteBranch(ctx context.Context, name string, force bool) error {
	if name == "" {
		return errors.New("branch name is empty")
	}
	if !r.RefExists(ctx, "refs/heads/"+name) {
		if r.RefExists(ctx, "refs/remotes/"+name) {
			return fmt.Errorf("%q is a remote branch; delete it on the remote instead", name)
		}
		return fmt.Errorf("branch %q not found", name)
	}
	flag := "-d"
	if force {
		flag = "-D"
	}
	_, err := r.Run(ctx, nil, "branch", flag, "--", name)
	return err
}

// RenameBranch renames a local branch.
func (r *Runner) RenameBranch(ctx context.Context, oldName, newName string) error {
	if err := r.validateBranchName(ctx, newName); err != nil {
		return err
	}
	_, err := r.Run(ctx, nil, "branch", "-m", oldName, newName)
	return err
}

// CheckoutRemoteBranch checks out a remote-tracking branch such as
// "origin/topic" (Git Extensions' "Checkout remote branch" dialog):
//   - "create": a new local branch `local` tracking it
//   - "reset": the local branch `local` (created if missing) reset to it and
//     tracking it; commits only on the local branch are lost
//   - "detach": a detached HEAD at it
func (r *Runner) CheckoutRemoteBranch(ctx context.Context, ref, local, mode string) error {
	if ref == "" || strings.HasPrefix(ref, "-") || !r.RefExists(ctx, "refs/remotes/"+ref) {
		return fmt.Errorf("unknown remote branch %q", ref)
	}
	switch mode {
	case "detach":
		_, err := r.Run(ctx, nil, "switch", "--detach", "refs/remotes/"+ref)
		return err
	case "create", "reset":
		if err := r.validateBranchName(ctx, local); err != nil {
			return err
		}
		flag := "-c"
		if mode == "reset" {
			flag = "-C"
		} else if r.RefExists(ctx, "refs/heads/"+local) {
			return fmt.Errorf("a local branch named %q already exists", local)
		}
		_, err := r.Run(ctx, nil, "switch", "--track", flag, local, "refs/remotes/"+ref)
		return err
	}
	return fmt.Errorf("invalid checkout mode %q", mode)
}

// SetUpstream makes branch track upstream (e.g. "origin/topic").
func (r *Runner) SetUpstream(ctx context.Context, branch, upstream string) error {
	if err := requireNonEmpty("branch", branch); err != nil {
		return err
	}
	if err := requireNonEmpty("upstream", upstream); err != nil {
		return err
	}
	_, err := r.Run(ctx, nil, "branch", "--set-upstream-to="+upstream, "--", branch)
	return err
}

// UnsetUpstream removes the upstream of branch.
func (r *Runner) UnsetUpstream(ctx context.Context, branch string) error {
	if err := requireNonEmpty("branch", branch); err != nil {
		return err
	}
	_, err := r.Run(ctx, nil, "branch", "--unset-upstream", "--", branch)
	return err
}

// DeleteBranches deletes each named local branch via DeleteBranch and
// collects the outcome per branch; an error is returned only for an empty list.
func (r *Runner) DeleteBranches(ctx context.Context, names []string, force bool) (DeleteBranchesResult, error) {
	res := DeleteBranchesResult{Deleted: []string{}, Failed: []BranchDeleteFailure{}}
	if len(names) == 0 {
		return res, errors.New("no branch selected")
	}
	for _, n := range names {
		if err := r.DeleteBranch(ctx, n, force); err != nil {
			res.Failed = append(res.Failed, BranchDeleteFailure{
				Name: n, Error: err.Error(), Unmerged: strings.Contains(err.Error(), "not fully merged"),
			})
			continue
		}
		res.Deleted = append(res.Deleted, n)
	}
	return res, nil
}

// MergedBranches lists local branches merged into `into` ("" = HEAD).
func (r *Runner) MergedBranches(ctx context.Context, into string) ([]string, error) {
	if into == "" {
		into = "HEAD"
	} else if err := checkRev(into); err != nil {
		return nil, err
	}
	out, err := r.RunString(ctx, "for-each-ref", "--merged="+into, "--format=%(refname:short)", "refs/heads")
	if err != nil {
		return nil, err
	}
	res := []string{}
	for _, l := range strings.Split(strings.ReplaceAll(out, "\r", ""), "\n") {
		if l != "" {
			res = append(res, l)
		}
	}
	return res, nil
}
