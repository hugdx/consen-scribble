package git

import (
	"context"
	"errors"
	"regexp"
	"strings"
)

var toolNameRe = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// DefaultDifftool returns the first set of diff.guitool, merge.guitool,
// diff.tool, merge.tool, or "".
func (r *Runner) DefaultDifftool(ctx context.Context) string {
	for _, key := range []string{"diff.guitool", "merge.guitool", "diff.tool", "merge.tool"} {
		if v, err := r.RunString(ctx, "config", "--get", key); err == nil && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// ListDifftools returns the default tool first, then tools with a
// difftool.<name>.cmd, then tools git reports as available. Never nil.
func (r *Runner) ListDifftools(ctx context.Context) ([]string, error) {
	tools := []string{}
	seen := map[string]bool{}
	add := func(n string) {
		if n != "" && !seen[n] {
			seen[n] = true
			tools = append(tools, n)
		}
	}
	add(r.DefaultDifftool(ctx))
	if out, err := r.RunString(ctx, "config", "--get-regexp", `^difftool\..*\.cmd$`); err == nil {
		for _, line := range strings.Split(out, "\n") {
			key := strings.Fields(line)
			if len(key) == 0 {
				continue
			}
			add(strings.TrimSuffix(strings.TrimPrefix(key[0], "difftool."), ".cmd"))
		}
	}
	// --tool-help lists tools; failure (e.g. unsupported) just means no extras.
	if out, err := r.RunString(ctx, "difftool", "--tool-help"); err == nil {
		for _, n := range ParseToolHelp(out) {
			add(n)
		}
	}
	return tools, nil
}

// ParseToolHelp extracts tool names from `git difftool --tool-help` output.
func ParseToolHelp(out string) []string {
	var names []string
	lines := strings.Split(out, "\n")
	for i, l := range lines {
		if i == 0 {
			continue
		}
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "The following tools are valid, but not currently available") {
			break
		}
		if l == "" || strings.HasSuffix(l, ":") {
			continue
		}
		if f := strings.Fields(l); len(f) > 0 {
			names = append(names, strings.TrimSuffix(f[0], ".cmd"))
		}
	}
	return names
}

// RunDifftool opens the external diff tool and blocks until it exits. The
// process has no terminal (own session, no stdin), so a terminal-only tool
// fails instead of hanging; --gui is only used when a tool is configured.
func (r *Runner) RunDifftool(ctx context.Context, o DifftoolOptions) error {
	args := []string{"--literal-pathspecs", "difftool", "--no-prompt", "--trust-exit-code"}
	if o.Tool != "" {
		if !toolNameRe.MatchString(o.Tool) {
			return errors.New("invalid difftool name")
		}
		args = append(args, "--tool="+o.Tool)
	} else {
		if r.DefaultDifftool(ctx) == "" {
			return errors.New("no difftool is configured; set one with: git config --global diff.tool <tool>")
		}
		args = append(args, "--gui")
	}
	switch {
	case o.Cached:
		args = append(args, "--cached")
	case o.Base != "":
		revs, err := compareRevs(o.Base, o.Target)
		if err != nil {
			return err
		}
		args = append(args, revs...)
	case o.Target != "":
		return errors.New("a target needs a base revision")
	}
	if o.Path == "" {
		args = append(args, "--dir-diff", "--")
	} else {
		if err := checkPath(o.Path); err != nil {
			return err
		}
		args = append(args, "--", o.Path)
		if o.OldPath != "" && o.OldPath != o.Path {
			if err := checkPath(o.OldPath); err != nil {
				return err
			}
			args = append(args, o.OldPath)
		}
	}
	_, err := r.Run(ctx, nil, args...)
	return err
}
