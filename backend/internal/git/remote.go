package git

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// ErrCancelled is returned when a long operation is cancelled via its context.
var ErrCancelled = errors.New("operation cancelled")

func cancelled(ctx context.Context, err error) error {
	if err != nil && ctx.Err() != nil {
		return ErrCancelled
	}
	return err
}

// ListRemotes returns configured remotes sorted by name.
func (r *Runner) ListRemotes(ctx context.Context) ([]Remote, error) {
	out, err := r.Run(ctx, nil, "config", "-z", "--get-regexp", `^remote\..*\.(url|pushurl|fetch)$`)
	if err != nil {
		var ge *Error
		if errors.As(err, &ge) && ge.ExitCode == 1 { // no match
			return []Remote{}, nil
		}
		return nil, err
	}
	byName := map[string]*Remote{}
	fetchSpecs := map[string][]string{}
	for _, rec := range strings.Split(string(out), "\x00") {
		if rec == "" {
			continue
		}
		key, val, _ := strings.Cut(rec, "\n")
		val = strings.TrimRight(val, "\r")
		key = strings.TrimPrefix(key, "remote.")
		i := strings.LastIndex(key, ".")
		if i <= 0 { // remote names may contain dots; the variable is after the last one
			continue
		}
		name, variable := key[:i], key[i+1:]
		if variable == "fetch" { // attached after the loop, only to remotes with a URL
			fetchSpecs[name] = append(fetchSpecs[name], val)
			continue
		}
		rm := byName[name]
		if rm == nil {
			rm = &Remote{Name: name}
			byName[name] = rm
		}
		switch variable {
		case "url":
			if rm.FetchURL == "" {
				rm.FetchURL = val
			}
		case "pushurl":
			if !rm.PushURLSet {
				rm.PushURL = val
				rm.PushURLSet = true
			}
		}
	}
	list := make([]Remote, 0, len(byName))
	for _, rm := range byName {
		if rm.PushURL == "" {
			rm.PushURL = rm.FetchURL
		}
		rm.FetchRefspecs = append([]string{}, fetchSpecs[rm.Name]...)
		list = append(list, *rm)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	return list, nil
}

func requireNonEmpty(what, v string) error {
	if strings.TrimSpace(v) == "" {
		return fmt.Errorf("%s must not be empty", what)
	}
	return nil
}

// AddRemote adds a new remote.
func (r *Runner) AddRemote(ctx context.Context, name, url string) error {
	if err := requireNonEmpty("remote name", name); err != nil {
		return err
	}
	if err := requireNonEmpty("remote URL", url); err != nil {
		return err
	}
	_, err := r.Run(ctx, nil, "remote", "add", "--", strings.TrimSpace(name), strings.TrimSpace(url))
	return err
}

// RemoveRemote deletes a remote and its remote-tracking branches.
func (r *Runner) RemoveRemote(ctx context.Context, name string) error {
	if err := requireNonEmpty("remote name", name); err != nil {
		return err
	}
	_, err := r.Run(ctx, nil, "remote", "remove", name)
	return err
}

// SetRemoteURL changes the fetch URL of a remote.
func (r *Runner) SetRemoteURL(ctx context.Context, name, url string) error {
	if err := requireNonEmpty("remote name", name); err != nil {
		return err
	}
	if err := requireNonEmpty("remote URL", url); err != nil {
		return err
	}
	_, err := r.Run(ctx, nil, "remote", "set-url", name, strings.TrimSpace(url))
	return err
}

// RenameRemote renames a remote; git also moves its remote-tracking branches
// and updates branch.<name>.remote.
func (r *Runner) RenameRemote(ctx context.Context, oldName, newName string) error {
	if err := requireNonEmpty("remote name", oldName); err != nil {
		return err
	}
	if err := requireNonEmpty("new remote name", newName); err != nil {
		return err
	}
	_, err := r.Run(ctx, nil, "remote", "rename", "--", strings.TrimSpace(oldName), strings.TrimSpace(newName))
	return err
}

// unsetAll removes every value of a config key; "nothing to unset" (exit 5) is success.
func (r *Runner) unsetAll(ctx context.Context, key string) error {
	_, err := r.Run(ctx, nil, "config", "--unset-all", key)
	var ge *Error
	if errors.As(err, &ge) && ge.ExitCode == 5 {
		return nil
	}
	return err
}

// requireRemote fails with git's own wording when no remote has this name
// (config would otherwise silently create a phantom remote).
func (r *Runner) requireRemote(ctx context.Context, name string) error {
	_, err := r.Run(ctx, nil, "config", "--get", "remote."+name+".url")
	var ge *Error
	if errors.As(err, &ge) && ge.ExitCode == 1 {
		return fmt.Errorf("No such remote '%s'", name)
	}
	return err
}

// SetRemotePushURL sets the push URL of a remote, replacing any existing push
// URLs. An empty url removes every push URL (pushes then use the fetch URL).
func (r *Runner) SetRemotePushURL(ctx context.Context, name, url string) error {
	if err := requireNonEmpty("remote name", name); err != nil {
		return err
	}
	if err := r.requireRemote(ctx, name); err != nil {
		return err
	}
	if err := r.unsetAll(ctx, "remote."+name+".pushurl"); err != nil {
		return err
	}
	if strings.TrimSpace(url) == "" {
		return nil
	}
	_, err := r.Run(ctx, nil, "remote", "set-url", "--push", "--", name, strings.TrimSpace(url))
	return err
}

// SetRemoteFetchRefspecs replaces the remote.<name>.fetch values. Blank
// entries are dropped; an empty list leaves the remote without fetch refspecs.
func (r *Runner) SetRemoteFetchRefspecs(ctx context.Context, name string, refspecs []string) error {
	if err := requireNonEmpty("remote name", name); err != nil {
		return err
	}
	if err := r.requireRemote(ctx, name); err != nil {
		return err
	}
	key := "remote." + name + ".fetch"
	var old []string
	if out, err := r.Run(ctx, nil, "config", "-z", "--get-all", key); err == nil {
		for _, v := range strings.Split(string(out), "\x00") {
			if v != "" {
				old = append(old, v)
			}
		}
	}
	if err := r.unsetAll(ctx, key); err != nil {
		return err
	}
	for _, spec := range refspecs {
		spec = strings.TrimSpace(spec)
		if spec == "" {
			continue
		}
		if _, err := r.Run(ctx, nil, "config", "--add", key, spec); err != nil {
			// Best effort: put the previous refspecs back.
			rctx := context.WithoutCancel(ctx)
			_ = r.unsetAll(rctx, key)
			for _, o := range old {
				_, _ = r.Run(rctx, nil, "config", "--add", key, o)
			}
			return err
		}
	}
	return nil
}

// PruneRemote deletes remote-tracking branches that no longer exist on the remote.
func (r *Runner) PruneRemote(ctx context.Context, remote string, onLine func(string)) error {
	if err := ctx.Err(); err != nil {
		return ErrCancelled
	}
	if err := requireNonEmpty("remote name", remote); err != nil {
		return err
	}
	return cancelled(ctx, r.RunStream(ctx, onLine, "remote", "prune", "--", remote))
}

// IsShallow reports whether the repository is a shallow clone.
func (r *Runner) IsShallow(ctx context.Context) (bool, error) {
	out, err := r.RunString(ctx, "rev-parse", "--is-shallow-repository")
	if err != nil {
		return false, err
	}
	return out == "true", nil
}

// ListRemoteBranches lists the branches of a remote (a name or URL) with
// `git ls-remote --heads`. The result is never nil.
func (r *Runner) ListRemoteBranches(ctx context.Context, remote string) ([]RemoteHead, error) {
	if err := ctx.Err(); err != nil {
		return nil, ErrCancelled
	}
	if err := requireNonEmpty("remote", remote); err != nil {
		return nil, err
	}
	out, err := r.Run(ctx, nil, "ls-remote", "--heads", "--", remote)
	if err != nil {
		return nil, cancelled(ctx, err)
	}
	heads := []RemoteHead{}
	for _, line := range strings.Split(string(out), "\n") {
		hash, ref, ok := strings.Cut(strings.TrimRight(line, "\r"), "\t")
		if !ok || !strings.HasPrefix(ref, "refs/heads/") {
			continue
		}
		heads = append(heads, RemoteHead{Name: strings.TrimPrefix(ref, "refs/heads/"), Hash: hash})
	}
	return heads, nil
}

// Fetch runs `git fetch --progress`.
func (r *Runner) Fetch(ctx context.Context, opts FetchOptions, onLine func(string)) error {
	if err := ctx.Err(); err != nil {
		return ErrCancelled
	}
	args := []string{"fetch", "--progress"}
	if opts.Prune {
		args = append(args, "--prune")
	}
	if opts.Tags {
		args = append(args, "--tags")
	}
	if opts.Unshallow {
		args = append(args, "--unshallow")
	}
	if opts.Remote == "" {
		args = append(args, "--all")
	} else {
		args = append(args, "--", opts.Remote)
	}
	return cancelled(ctx, r.RunStream(ctx, onLine, args...))
}

// Pull runs `git pull --progress` (or `git fetch` in "fetch" mode). Stopping
// with merge/rebase conflicts is not an error: it returns Success=false with
// the conflicting paths. Success with conflicts means re-applying the
// autostash conflicted; the stash is kept.
func (r *Runner) Pull(ctx context.Context, opts PullOptions, onLine func(string)) (OpResult, error) {
	if err := ctx.Err(); err != nil {
		return OpResult{Conflicts: []string{}}, ErrCancelled
	}
	if opts.Remote != "" && opts.URL != "" {
		return OpResult{}, errors.New("choose either a remote or a URL")
	}
	var modeFlag string
	switch opts.Mode {
	case "":
		if !r.PullRebaseConfigured(ctx) {
			// Respect the user's pull.rebase / branch.<name>.rebase config; only
			// default to merge when nothing is configured (avoids git's
			// "divergent branches" refusal).
			modeFlag = "--no-rebase"
		}
	case "merge":
		modeFlag = "--no-rebase"
	case "rebase":
		modeFlag = "--rebase"
	case "ff-only":
		modeFlag = "--ff-only"
	case "fetch":
	default:
		return OpResult{}, fmt.Errorf("unknown pull mode %q", opts.Mode)
	}
	source := opts.Remote
	if opts.URL != "" {
		if err := requireNonEmpty("URL", opts.URL); err != nil {
			return OpResult{}, err
		}
		source = strings.TrimSpace(opts.URL)
	} else if source == "" && opts.Branch != "" {
		source = r.defaultRemote(ctx)
	}
	fetchOnly := opts.Mode == "fetch"
	var args []string
	if fetchOnly {
		args = []string{"fetch", "--progress"}
	} else {
		args = []string{"pull", "--progress", "--no-edit"}
		if modeFlag != "" {
			args = append(args, modeFlag)
		}
		if opts.Autostash {
			args = append(args, "--autostash")
		}
	}
	if opts.Prune {
		args = append(args, "--prune")
	}
	if source != "" {
		args = append(args, "--", source)
		if opts.Branch != "" {
			args = append(args, opts.Branch)
		}
	}
	var sb strings.Builder
	err := r.RunStream(ctx, func(l string) {
		sb.WriteString(l + "\n")
		if onLine != nil {
			onLine(l)
		}
	}, args...)
	res := OpResult{Conflicts: []string{}, Output: sb.String()}
	if err != nil {
		if ctx.Err() != nil {
			return res, ErrCancelled
		}
		var ge *Error
		if !errors.As(err, &ge) {
			return res, err
		}
	}
	if fetchOnly {
		res.Success = err == nil
		if err != nil {
			return res, err
		}
		return res, nil
	}
	st, _ := r.RepoState(ctx)
	res.InProgress = st != RepoClean
	res.Conflicts = r.conflictPaths(ctx)
	if err == nil {
		// Success with unmerged paths: re-applying the autostash conflicted
		// (the stash is kept), same shape as runOp.
		res.Success = true
		return res, nil
	}
	if len(res.Conflicts) > 0 || res.InProgress {
		return res, nil
	}
	return res, err
}

func (r *Runner) currentBranch(ctx context.Context) (string, error) {
	b, err := r.RunString(ctx, "symbolic-ref", "--short", "-q", "HEAD")
	if err != nil || b == "" {
		return "", errors.New("HEAD is detached: choose a branch to push")
	}
	return b, nil
}

// defaultRemote is the upstream remote of the current branch, else "origin".
func (r *Runner) defaultRemote(ctx context.Context) string {
	if b, err := r.currentBranch(ctx); err == nil {
		if rm, err := r.RunString(ctx, "config", "--get", "branch."+b+".remote"); err == nil && rm != "" && rm != "." {
			return rm
		}
	}
	return "origin"
}

// Push runs `git push --progress`. Empty Remote means the upstream remote of
// the current branch (or "origin"); empty Branch means the current branch.
func (r *Runner) Push(ctx context.Context, opts PushOptions, onLine func(string)) error {
	if err := ctx.Err(); err != nil {
		return ErrCancelled
	}
	branch := opts.Branch
	if branch == "" {
		b, err := r.currentBranch(ctx)
		if err != nil {
			return err
		}
		branch = b
	}
	remote := opts.Remote
	if remote == "" {
		remote = r.defaultRemote(ctx)
	}
	args := []string{"push", "--progress"}
	if opts.SetUpstream {
		args = append(args, "--set-upstream")
	}
	if opts.Force {
		args = append(args, "--force-with-lease")
	}
	if opts.Tags {
		args = append(args, "--tags")
	}
	args = append(args, remote, branch)
	return cancelled(ctx, r.RunStream(ctx, onLine, args...))
}

// DeleteRemoteBranches deletes branches on their remotes with
// `git push <remote> --delete <branch>...`, one push per remote. Names are
// remote-tracking branches such as "origin/feature/x"; the remote is the
// longest configured remote name each starts with, so remote names containing
// '/' work too. On success git also drops the local refs/remotes/<name> refs.
func (r *Runner) DeleteRemoteBranches(ctx context.Context, names []string, onLine func(string)) error {
	if err := ctx.Err(); err != nil {
		return ErrCancelled
	}
	if len(names) == 0 {
		return errors.New("no branch selected")
	}
	var order []string
	byRemote := map[string][]string{}
	for _, n := range names {
		remote, branch, err := r.splitRemoteBranch(ctx, n)
		if err != nil {
			return err
		}
		if _, ok := byRemote[remote]; !ok {
			order = append(order, remote)
		}
		byRemote[remote] = append(byRemote[remote], "refs/heads/"+branch)
	}
	for _, remote := range order {
		args := append([]string{"push", "--progress", remote, "--delete"}, byRemote[remote]...)
		if err := cancelled(ctx, r.RunStream(ctx, onLine, args...)); err != nil {
			return err
		}
	}
	return nil
}

// splitRemoteBranch splits "origin/feature/x" into ("origin", "feature/x").
func (r *Runner) splitRemoteBranch(ctx context.Context, name string) (remote, branch string, err error) {
	out, err := r.RunString(ctx, "remote")
	if err != nil {
		return "", "", err
	}
	for _, rm := range strings.Split(out, "\n") {
		rm = strings.TrimSpace(rm)
		if rm != "" && strings.HasPrefix(name, rm+"/") && len(rm) > len(remote) {
			remote = rm
		}
	}
	if remote == "" {
		return "", "", fmt.Errorf("%q does not belong to a configured remote", name)
	}
	branch = strings.TrimPrefix(name, remote+"/")
	if branch == "" || branch == "HEAD" {
		return "", "", fmt.Errorf("%q is not a remote branch", name)
	}
	return remote, branch, nil
}

// Clone runs `git clone --progress` into opts.Directory.
func (r *Runner) Clone(ctx context.Context, opts CloneOptions, onLine func(string)) error {
	if err := ctx.Err(); err != nil {
		return ErrCancelled
	}
	if err := requireNonEmpty("repository URL", opts.URL); err != nil {
		return err
	}
	if err := requireNonEmpty("destination directory", opts.Directory); err != nil {
		return err
	}
	if opts.Bare && opts.Recursive {
		return errors.New("submodules cannot be checked out in a bare clone")
	}
	dir, err := filepath.Abs(opts.Directory)
	if err != nil {
		return err
	}
	_, statErr := os.Stat(dir)
	existed := !errors.Is(statErr, fs.ErrNotExist) // unknown => assume it existed, never delete
	args := []string{"clone", "--progress"}
	if opts.Bare {
		args = append(args, "--bare")
	}
	if opts.Branch != "" {
		args = append(args, "--branch", opts.Branch)
	}
	if opts.Depth > 0 {
		args = append(args, "--depth", strconv.Itoa(opts.Depth))
	}
	if opts.Recursive {
		args = append(args, "--recurse-submodules")
	}
	if key := strings.TrimSpace(opts.SSHKey); key != "" {
		st, err := os.Stat(key)
		if err != nil {
			return fmt.Errorf("private key: %w", err)
		}
		if st.IsDir() {
			return fmt.Errorf("private key %s is a directory", key)
		}
		// `clone -c` applies the setting during the clone and writes it to the
		// new repository's config.
		args = append(args, "-c", "core.sshCommand="+SSHCommandForKey(key))
	}
	args = append(args, "--", strings.TrimSpace(opts.URL), dir)
	err = r.RunStream(ctx, onLine, args...)
	if err != nil && !existed {
		_ = os.RemoveAll(dir) // don't leave a half-cloned directory behind
	}
	return cancelled(ctx, err)
}

// SSHCommandForKey returns a core.sshCommand value that makes ssh use only the
// given private key. git runs it through a POSIX shell (also on Windows), so the
// path uses forward slashes and is single-quoted.
func SSHCommandForKey(key string) string {
	p := filepath.ToSlash(key)
	return "ssh -i '" + strings.ReplaceAll(p, "'", `'\''`) + "' -o IdentitiesOnly=yes"
}

var authMarkers = []string{
	"Authentication failed",
	"could not read Username",
	"could not read Password",
	"Permission denied (publickey)",
	"Host key verification failed",
	"terminal prompts disabled",
}

// IsAuthError reports whether err looks like a missing-credentials failure.
func IsAuthError(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	for _, m := range authMarkers {
		if strings.Contains(msg, m) {
			return true
		}
	}
	return false
}

// AuthHint wraps authentication failures with setup advice; other errors pass through.
func AuthHint(err error) error {
	if !IsAuthError(err) {
		return err
	}
	return fmt.Errorf("%w\n\nAuthentication failed and git cannot prompt for credentials here. "+
		"For HTTPS, configure a credential helper (Git Credential Manager on Windows/macOS/Linux, "+
		"or osxkeychain on macOS) and sign in once from a terminal. "+
		"For SSH, make sure the public key is added to your account on the server.", err)
}

// PullRebaseConfigured reports whether pull.rebase or branch.<current>.rebase is set.
func (r *Runner) PullRebaseConfigured(ctx context.Context) bool {
	if _, err := r.RunString(ctx, "config", "--get", "pull.rebase"); err == nil {
		return true
	}
	branch, err := r.RunString(ctx, "symbolic-ref", "--short", "-q", "HEAD")
	if err != nil || branch == "" {
		return false
	}
	_, err = r.RunString(ctx, "config", "--get", "branch."+branch+".rebase")
	return err == nil
}
