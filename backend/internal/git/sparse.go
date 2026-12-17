package git

import (
	"context"
	"errors"
	"os"
	"strings"
)

// SparseInfo is the sparse-checkout state of the working tree.
type SparseInfo struct {
	Enabled  bool     `json:"enabled"`
	Cone     bool     `json:"cone"`
	Patterns []string `json:"patterns"` // never nil
}

// configBool reads a boolean key; unset (exit 1) is false.
func (r *Runner) configBool(ctx context.Context, key string) (bool, error) {
	out, err := r.RunString(ctx, "config", "--bool", key)
	if err != nil {
		var ge *Error
		if errors.As(err, &ge) && ge.ExitCode == 1 {
			return false, nil
		}
		return false, err
	}
	return out == "true", nil
}

// SparseList reports the sparse-checkout state and its patterns (directories in cone mode).
func (r *Runner) SparseList(ctx context.Context) (SparseInfo, error) {
	info := SparseInfo{Patterns: []string{}}
	on, err := r.configBool(ctx, "core.sparseCheckout")
	if err != nil || !on {
		return info, err
	}
	info.Enabled = true
	if info.Cone, err = r.configBool(ctx, "core.sparseCheckoutCone"); err != nil {
		return info, err
	}
	out, err := r.RunString(ctx, "sparse-checkout", "list")
	if err != nil {
		return info, err
	}
	for _, l := range strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n") {
		if l == "" {
			continue
		}
		if strings.HasPrefix(l, `"`) {
			l = unquote(l)
		}
		info.Patterns = append(info.Patterns, l)
	}
	return info, nil
}

// SparseSet enables sparse checkout with the given patterns and returns git's
// warnings. In cone mode the patterns are directories (an empty list keeps only
// top-level files); otherwise they are gitignore-style patterns.
func (r *Runner) SparseSet(ctx context.Context, patterns []string, cone bool) (string, error) {
	var lines []string
	for _, p := range patterns {
		if strings.ContainsAny(p, "\r\n") {
			return "", errors.New("a pattern cannot contain a line break")
		}
		if cone {
			p = strings.Trim(strings.ReplaceAll(p, `\`, "/"), "/")
		}
		if strings.TrimSpace(p) == "" {
			continue
		}
		lines = append(lines, p)
	}
	if len(lines) == 0 && !cone {
		return "", errors.New("enter at least one pattern")
	}
	if err := r.requireNoOperation(ctx, "change the sparse checkout"); err != nil {
		return "", err
	}
	// git before 2.36 fails `init` when $GIT_DIR/info does not exist.
	if paths, err := r.gitPaths(ctx, "info"); err == nil && len(paths) == 1 {
		if err := os.MkdirAll(paths[0], 0o755); err != nil {
			return "", err
		}
	}
	mode := "--no-cone"
	if cone {
		mode = "--cone"
	}
	// init's stderr (it may warn about the previous patterns) is dropped on success.
	if _, err := r.Run(ctx, nil, "sparse-checkout", "init", mode); err != nil {
		return "", err
	}
	var warn []string
	err := r.StreamLines(ctx, strings.NewReader(strings.Join(lines, "\n")+"\n"),
		func(string) error { return nil },
		func(l string) { warn = append(warn, l) },
		"sparse-checkout", "set", "--stdin")
	if err != nil {
		if errors.Is(err, ErrCancelled) {
			return "", err
		}
		return "", errors.New("sparse checkout was enabled but the list could not be set: " + err.Error())
	}
	return strings.Join(warn, "\n"), nil
}

// SparseDisable turns sparse checkout off and restores every file.
func (r *Runner) SparseDisable(ctx context.Context) error {
	if err := r.requireNoOperation(ctx, "change the sparse checkout"); err != nil {
		return err
	}
	_, err := r.Run(ctx, nil, "sparse-checkout", "disable")
	return err
}
