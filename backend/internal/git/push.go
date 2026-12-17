package git

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// Push runs `git push --progress`. With no target (branch, refspecs, all
// branches, tags) and no Remote it is a plain `git push`, so git's own
// push.default decides (unless SetUpstream, which needs an explicit remote);
// with a Remote it pushes the current branch there.
// Empty Remote with a target means the upstream remote of the current branch,
// else "origin".
func (r *Runner) Push(ctx context.Context, opts PushOptions, onLine func(string)) error {
	if err := ctx.Err(); err != nil {
		return ErrCancelled
	}
	targets := 0
	for _, set := range []bool{opts.Branch != "", len(opts.Refspecs) > 0, opts.AllBranches, opts.AllTags, opts.TagName != ""} {
		if set {
			targets++
		}
	}
	if targets > 1 {
		return errors.New("choose one of: a branch, refspecs, all branches, all tags or one tag")
	}
	switch opts.RecurseSubmodules {
	case "", "check", "on-demand":
	default:
		return fmt.Errorf("invalid recurse-submodules value %q", opts.RecurseSubmodules)
	}
	if opts.TagName != "" {
		if err := requireNonEmpty("tag name", opts.TagName); err != nil {
			return err
		}
	}

	args := []string{"push", "--progress"}
	if opts.SetUpstream {
		args = append(args, "--set-upstream")
	}
	if opts.Force {
		args = append(args, "--force-with-lease")
	}
	var specs []string
	for _, rs := range opts.Refspecs {
		spec, lease, err := r.refspecArg(ctx, rs)
		if err != nil {
			return err
		}
		if lease != "" {
			args = append(args, lease)
		}
		specs = append(specs, spec)
	}
	if opts.ForceIfIncludes {
		args = append(args, "--force-if-includes")
	}
	if opts.Tags || opts.AllTags {
		args = append(args, "--tags")
	}
	if opts.AllBranches {
		args = append(args, "--all")
	}
	if opts.RecurseSubmodules != "" {
		args = append(args, "--recurse-submodules="+opts.RecurseSubmodules)
	}

	switch {
	case opts.Branch != "":
		specs = []string{opts.Branch}
	case opts.TagName != "":
		specs = []string{"refs/tags/" + opts.TagName}
	case targets == 0:
		b, err := r.currentBranch(ctx)
		if err != nil {
			return err
		}
		if opts.Remote == "" && !opts.SetUpstream {
			return cancelled(ctx, r.RunStream(ctx, onLine, args...))
		}
		specs = []string{b}
	}
	remote := opts.Remote
	if remote == "" {
		remote = r.defaultRemote(ctx)
	}
	args = append(args, "--", remote)
	args = append(args, specs...)
	return cancelled(ctx, r.RunStream(ctx, onLine, args...))
}

// refspecArg builds the refspec for one row and, when the row is forced, its
// --force-with-lease=<dst> flag.
func (r *Runner) refspecArg(ctx context.Context, rs PushRefspec) (spec, lease string, err error) {
	dst := rs.Remote
	if rs.Delete {
		if strings.TrimSpace(dst) == "" {
			return "", "", errors.New("choose the remote branch to delete")
		}
		if rs.Force {
			lease = "--force-with-lease=" + dst
		}
		return ":" + dst, lease, nil
	}
	if strings.TrimSpace(rs.Local) == "" {
		return "", "", errors.New("choose the local branch or commit to push")
	}
	if err := checkRev(rs.Local); err != nil {
		return "", "", err
	}
	isBranch := r.RefExists(ctx, "refs/heads/"+rs.Local)
	if dst == "" {
		// Never let a commit or other non-branch source create refs/heads/<name>.
		if !isBranch && rs.Local != "HEAD" && !strings.HasPrefix(rs.Local, "refs/") {
			return "", "", errors.New("choose the remote branch name to push to")
		}
		dst = rs.Local
		if rs.Local == "HEAD" {
			return rs.Local, "", nil
		}
	} else if !strings.HasPrefix(dst, "refs/") {
		// A bare name is a remote branch; spelled out so a commit source works.
		if !isBranch && r.RefExists(ctx, "refs/tags/"+rs.Local) {
			dst = "refs/tags/" + dst
		} else {
			dst = "refs/heads/" + dst
		}
	}
	if rs.Force {
		lease = "--force-with-lease=" + dst
	}
	return rs.Local + ":" + dst, lease, nil
}
