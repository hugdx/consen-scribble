package git

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
)

// ScriptVars returns the values of the script placeholders (see
// scripts.VarNames) for the current commit and the selected commits (hashes;
// the first one is "sHash"). Every name except UserInput is present, possibly
// with no values. The values are exactly what git printed: a commit subject or
// branch name is attacker-controlled, so callers must never interpret them.
func (r *Runner) ScriptVars(ctx context.Context, hashes []string) (map[string][]string, error) {
	for _, h := range hashes {
		if err := checkRev(h); err != nil {
			return nil, err
		}
	}
	v := map[string][]string{}
	for _, n := range []string{"cHash", "cBranch", "cMessage", "cAuthor", "cAuthorEmail", "cTag",
		"cDefaultRemote", "cDefaultRemoteUrl", "sHash", "sHashes", "sMessage", "sAuthor",
		"sAuthorEmail", "sAuthorDate", "sBranch", "sRemoteBranch", "sTag"} {
		v[n] = []string{}
	}
	v["WorkingDir"] = []string{r.Dir}
	v["RepoName"] = []string{filepath.Base(r.Dir)}

	// Current commit. An unborn HEAD has no commit.
	if head, err := r.RunString(ctx, "rev-parse", "--verify", "-q", "HEAD"); err != nil {
		var ge *Error
		if !errors.As(err, &ge) || ge.ExitCode != 1 {
			return nil, err
		}
	} else if head != "" {
		f, err := r.commitFields(ctx, head)
		if err != nil {
			return nil, err
		}
		v["cHash"], v["cMessage"], v["cAuthor"], v["cAuthorEmail"] = []string{f[0]}, []string{f[1]}, []string{f[2]}, []string{f[3]}
		_, _, v["cTag"] = r.refsAt(ctx, f[0])
	}
	branch, err := r.RunString(ctx, "branch", "--show-current")
	if err != nil {
		return nil, err
	}
	if branch != "" {
		v["cBranch"] = []string{branch}
	}
	v["cDefaultRemote"], v["cDefaultRemoteUrl"] = r.scriptDefaultRemote(ctx, branch)

	// Selected commits.
	if len(hashes) > 0 {
		f, err := r.commitFields(ctx, hashes[0])
		if err != nil {
			return nil, err
		}
		v["sHash"], v["sHashes"] = []string{f[0]}, append([]string{}, hashes...)
		v["sMessage"], v["sAuthor"], v["sAuthorEmail"], v["sAuthorDate"] = []string{f[1]}, []string{f[2]}, []string{f[3]}, []string{f[4]}
		v["sBranch"], v["sRemoteBranch"], v["sTag"] = r.refsAt(ctx, f[0])
	}
	return v, nil
}

// commitFields returns hash, subject, author name, author email and strict
// ISO author date of one commit, from one log call.
func (r *Runner) commitFields(ctx context.Context, rev string) ([]string, error) {
	out, err := r.RunString(ctx, "log", "--no-walk", "--no-show-signature", "-1",
		"--format=%H%x00%s%x00%an%x00%ae%x00%aI", rev, "--")
	if err != nil {
		return nil, err
	}
	f := strings.Split(out, "\x00")
	if len(f) != 5 {
		return nil, errors.New("unexpected log output for " + rev)
	}
	return f, nil
}

// refsAt lists the local branches, remote branches and tags that point at hash
// (annotated tags are peeled), each sorted by ref name.
func (r *Runner) refsAt(ctx context.Context, hash string) (branches, remotes, tags []string) {
	branches, remotes, tags = []string{}, []string{}, []string{}
	out, err := r.RunString(ctx, "for-each-ref", "--points-at="+hash, "--format=%(refname)")
	if err != nil {
		return
	}
	for _, ref := range strings.Split(out, "\n") {
		switch {
		case strings.HasPrefix(ref, "refs/heads/"):
			branches = append(branches, strings.TrimPrefix(ref, "refs/heads/"))
		case strings.HasPrefix(ref, "refs/remotes/"):
			if !strings.HasSuffix(ref, "/HEAD") {
				remotes = append(remotes, strings.TrimPrefix(ref, "refs/remotes/"))
			}
		case strings.HasPrefix(ref, "refs/tags/"):
			tags = append(tags, strings.TrimPrefix(ref, "refs/tags/"))
		}
	}
	return
}

// scriptDefaultRemote is the remote of the branch's upstream, else "origin", else the
// first remote by name; with its fetch URL as configured.
func (r *Runner) scriptDefaultRemote(ctx context.Context, branch string) (name, url []string) {
	name, url = []string{}, []string{}
	remotes, err := r.ListRemotes(ctx)
	if err != nil || len(remotes) == 0 {
		return
	}
	pick := remotes[0]
	if i := slices.IndexFunc(remotes, func(x Remote) bool { return x.Name == "origin" }); i >= 0 {
		pick = remotes[i]
	}
	if branch != "" {
		if up, err := r.RunString(ctx, "for-each-ref", "--format=%(upstream:remotename)", "refs/heads/"+branch); err == nil {
			if i := slices.IndexFunc(remotes, func(x Remote) bool { return x.Name == up }); i >= 0 {
				pick = remotes[i]
			}
		}
	}
	return []string{pick.Name}, []string{pick.FetchURL}
}
