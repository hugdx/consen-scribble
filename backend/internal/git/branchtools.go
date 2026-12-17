package git

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
)

// ObsoleteOptions selects the merged branches ObsoleteBranches lists.
type ObsoleteOptions struct {
	Into          string `json:"into"`          // "" = HEAD
	OlderThanDays int    `json:"olderThanDays"` // 0 = any age
	Remote        string `json:"remote"`        // "" = local branches only
	Protected     string `json:"protected"`     // Go regexp on the short name; "" = none
}

// ObsoleteBranch is a branch that is merged into the target and safe to offer.
type ObsoleteBranch struct {
	Name    string `json:"name"` // "feat" or "origin/feat"
	Remote  bool   `json:"remote"`
	Hash    string `json:"hash"`
	Date    int64  `json:"date"` // tip committer date, unix seconds
	Author  string `json:"author"`
	Subject string `json:"subject"`
}

// TrackingSkip is a remote branch CreateTrackingBranches did not turn into a local one.
type TrackingSkip struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

type TrackingResult struct {
	Created []string       `json:"created"` // never nil
	Skipped []TrackingSkip `json:"skipped"` // never nil
}

// flowBranches returns the branch names configured as git-flow master/develop.
func (r *Runner) flowBranches(ctx context.Context) (map[string]bool, error) {
	set := map[string]bool{}
	out, err := r.Run(ctx, nil, "config", "-z", "--get-regexp", `^gitflow\.branch\.(master|develop)$`)
	if err != nil {
		var ge *Error
		if errors.As(err, &ge) && ge.ExitCode == 1 { // no match
			return set, nil
		}
		return nil, err
	}
	for _, rec := range strings.Split(string(out), "\x00") {
		if _, v, ok := strings.Cut(rec, "\n"); ok && v != "" {
			set[strings.TrimRight(v, "\r")] = true
		}
	}
	return set, nil
}

// remoteNames returns the configured remote names.
func (r *Runner) remoteNames(ctx context.Context) ([]string, error) {
	rms, err := r.ListRemotes(ctx)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(rms))
	for _, rm := range rms {
		names = append(names, rm.Name)
	}
	return names, nil
}

// ownsRef reports whether refs/remotes/<ref> belongs to `remote` and not to a
// configured remote with a longer name that starts with remote + "/".
func ownsRef(remote string, all []string, ref string) bool {
	if !strings.HasPrefix(ref, remote+"/") {
		return false
	}
	for _, o := range all {
		if len(o) > len(remote) && strings.HasPrefix(o, remote+"/") && strings.HasPrefix(ref, o+"/") {
			return false
		}
	}
	return true
}

// ObsoleteBranches lists branches merged into o.Into that are safe to delete:
// never the current branch, the target, a branch checked out in any worktree,
// the git-flow master/develop, <remote>/HEAD or a name matching o.Protected.
// Local branches come first, then remote ones, each by date ascending.
func (r *Runner) ObsoleteBranches(ctx context.Context, o ObsoleteOptions) ([]ObsoleteBranch, error) {
	into := o.Into
	if into == "" {
		into = "HEAD"
	} else if err := checkRev(into); err != nil {
		return nil, err
	}
	var prot *regexp.Regexp
	if o.Protected != "" {
		re, err := regexp.Compile(o.Protected)
		if err != nil {
			return nil, fmt.Errorf("invalid protected pattern: %v", err)
		}
		prot = re
	}
	var remotes []string
	if o.Remote != "" {
		var err error
		if remotes, err = r.remoteNames(ctx); err != nil {
			return nil, err
		}
		known := false
		for _, n := range remotes {
			known = known || n == o.Remote
		}
		if !known {
			return nil, fmt.Errorf("unknown remote %q", o.Remote)
		}
	}
	flow, err := r.flowBranches(ctx)
	if err != nil {
		return nil, err
	}

	args := []string{"for-each-ref", "--merged=" + into,
		"--format=%(refname)%00%(objectname)%00%(committerdate:unix)%00%(authorname)%00%(subject)%00%(worktreepath)%00%(HEAD)",
		"refs/heads"}
	if o.Remote != "" {
		args = append(args, "refs/remotes/"+o.Remote+"/")
	}
	out, err := r.RunString(ctx, args...)
	if err != nil {
		return nil, err
	}

	var cutoff int64
	if o.OlderThanDays > 0 {
		cutoff = time.Now().Add(-time.Duration(o.OlderThanDays) * 24 * time.Hour).Unix()
	}
	local, remote := []ObsoleteBranch{}, []ObsoleteBranch{}
	for _, line := range strings.Split(strings.ReplaceAll(out, "\r", ""), "\n") {
		f := strings.Split(line, "\x00")
		if len(f) < 7 {
			continue
		}
		full, worktree, head := f[0], f[5], f[6]
		var date int64
		fmt.Sscan(f[2], &date)
		b := ObsoleteBranch{Hash: f[1], Date: date, Author: f[3], Subject: f[4]}
		var short string // the name without the remote prefix
		switch {
		case strings.HasPrefix(full, "refs/heads/"):
			short = strings.TrimPrefix(full, "refs/heads/")
			b.Name = short
		case strings.HasPrefix(full, "refs/remotes/"):
			rest := strings.TrimPrefix(full, "refs/remotes/")
			if !ownsRef(o.Remote, remotes, rest) {
				continue
			}
			short = strings.TrimPrefix(rest, o.Remote+"/")
			if short == "HEAD" {
				continue
			}
			b.Name, b.Remote = rest, true
		default:
			continue
		}
		if head == "*" || worktree != "" || flow[short] {
			continue
		}
		if into == short || into == b.Name || into == full || "refs/heads/"+into == full || "refs/remotes/"+into == full {
			continue
		}
		if prot != nil && prot.MatchString(short) {
			continue
		}
		if cutoff > 0 && date >= cutoff {
			continue
		}
		if b.Remote {
			remote = append(remote, b)
		} else {
			local = append(local, b)
		}
	}
	byDate := func(s []ObsoleteBranch) {
		sort.SliceStable(s, func(i, j int) bool {
			if s[i].Date != s[j].Date {
				return s[i].Date < s[j].Date
			}
			return s[i].Name < s[j].Name
		})
	}
	byDate(local)
	byDate(remote)
	return append(local, remote...), nil
}

// DeleteMergedBranches force-deletes local branches that are merged into `into`
// ("" = HEAD). `branch -d` only compares with HEAD, so merged-ness is re-checked
// here. The current branch, the target, a branch checked out in a worktree and
// the git-flow master/develop are refused.
func (r *Runner) DeleteMergedBranches(ctx context.Context, into string, names []string) (DeleteBranchesResult, error) {
	res := DeleteBranchesResult{Deleted: []string{}, Failed: []BranchDeleteFailure{}}
	if len(names) == 0 {
		return res, errors.New("no branch selected")
	}
	target := into
	if into == "" {
		target = "HEAD"
	} else if err := checkRev(into); err != nil {
		return res, err
	}
	flow, err := r.flowBranches(ctx)
	if err != nil {
		return res, err
	}
	fail := func(name, msg string, unmerged bool) {
		res.Failed = append(res.Failed, BranchDeleteFailure{Name: name, Error: msg, Unmerged: unmerged})
	}
	for _, n := range names {
		if err := ctx.Err(); err != nil {
			return res, ErrCancelled
		}
		if checkRev(n) != nil {
			fail(n, fmt.Sprintf("invalid branch name %q", n), false)
			continue
		}
		full := "refs/heads/" + n
		// Format has no newline inside a field; the exact-match test below
		// guards against for-each-ref's prefix and glob matching.
		out, err := r.RunString(ctx, "for-each-ref", "--merged="+target,
			"--format=%(refname)%00%(worktreepath)%00%(HEAD)", full)
		if err != nil {
			return res, cancelled(ctx, err)
		}
		var worktree, head string
		merged := false
		for _, line := range strings.Split(strings.ReplaceAll(out, "\r", ""), "\n") {
			f := strings.Split(line, "\x00")
			if len(f) == 3 && f[0] == full {
				merged, worktree, head = true, f[1], f[2]
			}
		}
		switch {
		case !merged:
			fail(n, "not merged into "+displayInto(into), true)
		case head == "*":
			fail(n, "cannot delete the current branch", false)
		case worktree != "":
			fail(n, "checked out in a worktree: "+worktree, false)
		case flow[n]:
			fail(n, "git-flow branch", false)
		case into == n || into == full:
			fail(n, "it is the target branch", false)
		default:
			if _, err := r.Run(ctx, nil, "branch", "-D", "--", n); err != nil {
				fail(n, err.Error(), false)
				continue
			}
			res.Deleted = append(res.Deleted, n)
		}
	}
	return res, nil
}

func displayInto(into string) string {
	if into == "" {
		return "HEAD"
	}
	return into
}

// CreateTrackingBranches creates a local branch tracking every
// refs/remotes/<remote>/<b> (except HEAD) that has no local namesake. HEAD
// never moves.
func (r *Runner) CreateTrackingBranches(ctx context.Context, remote string) (TrackingResult, error) {
	res := TrackingResult{Created: []string{}, Skipped: []TrackingSkip{}}
	remotes, err := r.remoteNames(ctx)
	if err != nil {
		return res, err
	}
	known := false
	for _, n := range remotes {
		known = known || n == remote
	}
	if !known {
		return res, fmt.Errorf("unknown remote %q", remote)
	}
	prefix := "refs/remotes/" + remote + "/"
	out, err := r.RunString(ctx, "for-each-ref", "--format=%(refname)", prefix)
	if err != nil {
		return res, err
	}
	localOut, err := r.RunString(ctx, "for-each-ref", "--format=%(refname:lstrip=2)", "refs/heads")
	if err != nil {
		return res, err
	}
	local := map[string]bool{}
	for _, l := range strings.Split(strings.ReplaceAll(localOut, "\r", ""), "\n") {
		if l != "" {
			local[l] = true
		}
	}
	for _, ref := range strings.Split(strings.ReplaceAll(out, "\r", ""), "\n") {
		if ref == "" || !ownsRef(remote, remotes, strings.TrimPrefix(ref, "refs/remotes/")) {
			continue
		}
		name := strings.TrimPrefix(ref, prefix)
		if name == "" || name == "HEAD" {
			continue
		}
		if err := ctx.Err(); err != nil {
			return res, ErrCancelled
		}
		if local[name] {
			res.Skipped = append(res.Skipped, TrackingSkip{Name: name, Reason: "a local branch with this name exists"})
			continue
		}
		if _, err := r.Run(ctx, nil, "branch", "--track", "--", name, ref); err != nil {
			if e := cancelled(ctx, err); e == ErrCancelled {
				return res, e
			}
			res.Skipped = append(res.Skipped, TrackingSkip{Name: name, Reason: err.Error()})
			continue
		}
		res.Created = append(res.Created, name)
	}
	sort.Strings(res.Created)
	sort.Slice(res.Skipped, func(i, j int) bool { return res.Skipped[i].Name < res.Skipped[j].Name })
	return res, nil
}
