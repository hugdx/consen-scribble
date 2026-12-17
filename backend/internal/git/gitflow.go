package git

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// FlowConfig is the git-flow configuration, stored in the AVH-compatible
// gitflow.* keys of the repository config. Unset keys are "".
type FlowConfig struct {
	Initialized bool   `json:"initialized"`
	Master      string `json:"master"`
	Develop     string `json:"develop"`
	Feature     string `json:"feature"`
	Release     string `json:"release"`
	Hotfix      string `json:"hotfix"`
	Support     string `json:"support"`
	VersionTag  string `json:"versionTag"`
}

// FlowFinishOptions tunes FlowFinish.
type FlowFinishOptions struct {
	TagMessage string `json:"tagMessage"` // "" = the tag name
	NoTag      bool   `json:"noTag"`
	KeepBranch bool   `json:"keepBranch"`
}

// FlowGetConfig reads the gitflow.* keys. Initialized means both branch keys are set.
func (r *Runner) FlowGetConfig(ctx context.Context) (FlowConfig, error) {
	var c FlowConfig
	out, err := r.Run(ctx, nil, "config", "-z", "--get-regexp", `^gitflow\.`)
	if err != nil {
		var ge *Error
		if errors.As(err, &ge) && ge.ExitCode == 1 { // no such keys
			return c, nil
		}
		return c, err
	}
	for _, rec := range strings.Split(string(out), "\x00") {
		key, val, _ := strings.Cut(rec, "\n") // a key set without a value has no "\n"
		val = strings.TrimRight(val, "\r")
		switch key {
		case "gitflow.branch.master":
			c.Master = val
		case "gitflow.branch.develop":
			c.Develop = val
		case "gitflow.prefix.feature":
			c.Feature = val
		case "gitflow.prefix.release":
			c.Release = val
		case "gitflow.prefix.hotfix":
			c.Hotfix = val
		case "gitflow.prefix.support":
			c.Support = val
		case "gitflow.prefix.versiontag":
			c.VersionTag = val
		}
	}
	c.Initialized = c.Master != "" && c.Develop != ""
	return c, nil
}

// FlowInit validates and stores the configuration, creating the develop
// branch from master when it is missing. Nothing is checked out.
func (r *Runner) FlowInit(ctx context.Context, c FlowConfig) error {
	if err := r.validateBranchName(ctx, c.Master); err != nil {
		return err
	}
	if err := r.validateBranchName(ctx, c.Develop); err != nil {
		return err
	}
	if c.Master == c.Develop {
		return errors.New("master and develop must be different branches")
	}
	prefixes := []string{c.Feature, c.Release, c.Hotfix, c.Support}
	seen := map[string]bool{}
	for _, p := range prefixes {
		if p == "" || seen[p] {
			return errors.New("prefixes must be non-empty and different")
		}
		seen[p] = true
		if _, err := r.Run(ctx, nil, "check-ref-format", "--branch", p+"x"); err != nil {
			return fmt.Errorf("invalid prefix %q", p)
		}
	}
	if !r.RefExists(ctx, "refs/heads/"+c.Master) {
		return fmt.Errorf("branch %q does not exist; commit something first", c.Master)
	}
	if !r.RefExists(ctx, "refs/heads/"+c.Develop) {
		if _, err := r.Run(ctx, nil, "branch", "--", c.Develop, c.Master); err != nil {
			return err
		}
	}
	for _, kv := range [][2]string{
		{"gitflow.branch.master", c.Master}, {"gitflow.branch.develop", c.Develop},
		{"gitflow.prefix.feature", c.Feature}, {"gitflow.prefix.release", c.Release},
		{"gitflow.prefix.hotfix", c.Hotfix}, {"gitflow.prefix.support", c.Support},
		{"gitflow.prefix.versiontag", c.VersionTag},
	} {
		if _, err := r.Run(ctx, nil, "config", "--local", "--", kv[0], kv[1]); err != nil {
			return err
		}
	}
	return nil
}

// flowKind returns the branch prefix of a git-flow branch type.
func flowKind(c FlowConfig, kind string) (string, error) {
	switch kind {
	case "feature":
		return c.Feature, nil
	case "release":
		return c.Release, nil
	case "hotfix":
		return c.Hotfix, nil
	}
	return "", fmt.Errorf("unknown git-flow branch type %q", kind)
}

// flowReady loads the configuration of an initialized repository.
func (r *Runner) flowReady(ctx context.Context, kind string) (FlowConfig, string, error) {
	c, err := r.FlowGetConfig(ctx)
	if err != nil {
		return c, "", err
	}
	prefix, err := flowKind(c, kind)
	if err != nil {
		return c, "", err
	}
	if !c.Initialized {
		return c, "", errors.New("git-flow is not initialized")
	}
	return c, prefix, nil
}

// FlowStart creates <prefix><name> and switches to it. base "" is develop
// (feature, release) or master (hotfix). It returns the branch name.
func (r *Runner) FlowStart(ctx context.Context, kind, name, base string) (string, error) {
	c, prefix, err := r.flowReady(ctx, kind)
	if err != nil {
		return "", err
	}
	branch := prefix + name
	if name == "" {
		return "", errors.New("name is empty")
	}
	if kind != "feature" {
		heads, err := r.RunString(ctx, "for-each-ref", "--format=%(refname:short)", "refs/heads")
		if err != nil {
			return "", err
		}
		for _, h := range strings.Split(heads, "\n") {
			if h = strings.TrimRight(h, "\r"); h != "" && strings.HasPrefix(h, prefix) {
				return "", fmt.Errorf("finish %s first", h)
			}
		}
	}
	if base == "" {
		base = c.Develop
		if kind == "hotfix" {
			base = c.Master
		}
	} else if err := checkRev(base); err != nil {
		return "", err
	}
	if err := r.CreateBranch(ctx, branch, base, true); err != nil {
		return "", err
	}
	return branch, nil
}

// FlowFinish merges a feature, release or hotfix branch the git-flow way.
// Every step is skipped when it is already done, so after a conflicting merge
// was committed, running it again completes the rest. A merge that stops is
// returned as its OpResult.
func (r *Runner) FlowFinish(ctx context.Context, kind, name string, o FlowFinishOptions) (OpResult, error) {
	c, prefix, err := r.flowReady(ctx, kind)
	if err != nil {
		return OpResult{}, err
	}
	if err := r.requireNoOperation(ctx, "finish a git-flow branch"); err != nil {
		return OpResult{}, err
	}
	dirty, err := r.RunString(ctx, "status", "--porcelain", "--untracked-files=no")
	if err != nil {
		return OpResult{}, err
	}
	if strings.TrimSpace(dirty) != "" {
		return OpResult{}, errors.New("commit or stash your changes first")
	}
	branch := prefix + name
	for _, b := range []string{c.Master, c.Develop, branch} {
		if err := checkRev(b); err != nil || !r.RefExists(ctx, "refs/heads/"+b) {
			return OpResult{}, fmt.Errorf("branch %q does not exist", b)
		}
	}

	var steps []string
	// mergeInto merges src into target unless target already contains it.
	// ok is false when the merge stopped; res then carries its result.
	mergeInto := func(target, src string) (res OpResult, ok bool, err error) {
		done, err := r.IsAncestor(ctx, "refs/heads/"+src, "refs/heads/"+target)
		if err != nil || done {
			return res, err == nil, err
		}
		if err := r.flowSwitch(ctx, target); err != nil {
			return res, false, err
		}
		res, err = r.Merge(ctx, MergeOptions{Branch: src, NoFF: true})
		if err != nil || !res.Success || res.InProgress {
			return res, false, err
		}
		steps = append(steps, fmt.Sprintf("Merged %s into %s", src, target))
		return res, true, nil
	}

	if kind == "feature" {
		if res, ok, err := mergeInto(c.Develop, branch); !ok {
			return res, err
		}
	} else {
		if res, ok, err := mergeInto(c.Master, branch); !ok {
			return res, err
		}
		if !o.NoTag {
			made, err := r.flowTag(ctx, c, name, branch, o.TagMessage)
			if err != nil {
				return OpResult{}, err
			}
			if made != "" {
				steps = append(steps, "Tagged "+made)
			}
		}
		if res, ok, err := mergeInto(c.Develop, c.Master); !ok {
			return res, err
		}
	}
	if err := r.flowSwitch(ctx, c.Develop); err != nil {
		return OpResult{}, err
	}
	if !o.KeepBranch {
		if _, err := r.Run(ctx, nil, "branch", "-d", "--", branch); err != nil {
			return OpResult{}, err
		}
		steps = append(steps, "Deleted "+branch)
	}
	return OpResult{Success: true, Conflicts: []string{}, Output: strings.Join(steps, "\n")}, nil
}

// flowSwitch switches to a local branch unless it is already checked out.
func (r *Runner) flowSwitch(ctx context.Context, branch string) error {
	if cur, err := r.RunString(ctx, "symbolic-ref", "--short", "-q", "HEAD"); err == nil && cur == branch {
		return nil
	}
	_, err := r.Run(ctx, nil, "switch", branch)
	return err
}

// flowTag creates the annotated version tag on master. It returns the tag
// name, or "" when the tag already exists and contains the branch.
func (r *Runner) flowTag(ctx context.Context, c FlowConfig, name, branch, msg string) (string, error) {
	tag := c.VersionTag + name
	if err := checkRev(tag); err != nil {
		return "", err
	}
	if r.RefExists(ctx, "refs/tags/"+tag) {
		has, err := r.IsAncestor(ctx, "refs/heads/"+branch, "refs/tags/"+tag+"^{commit}")
		if err != nil {
			return "", err
		}
		if has {
			return "", nil
		}
		return "", fmt.Errorf("tag %s already exists", tag)
	}
	if msg == "" {
		msg = tag
	}
	_, err := r.Run(ctx, strings.NewReader(msg), "tag", "-a", "--cleanup=whitespace", "-F", "-", "--", tag, "refs/heads/"+c.Master)
	return tag, err
}
