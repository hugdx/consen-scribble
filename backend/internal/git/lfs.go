package git

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
)

// LfsPattern is one pattern tracked by Git LFS.
type LfsPattern struct {
	Pattern  string `json:"pattern"`
	Source   string `json:"source"` // the .gitattributes file that defines it
	Lockable bool   `json:"lockable"`
}

// LfsInfo describes the Git LFS state of a repository.
type LfsInfo struct {
	Available bool         `json:"available"`
	Version   string       `json:"version"`
	Installed bool         `json:"installed"` // the lfs filter is configured
	Patterns  []LfsPattern `json:"patterns"`  // never nil
}

// LfsLock is a file lock held on the LFS server.
type LfsLock struct {
	ID       string `json:"id"`
	Path     string `json:"path"`
	Owner    string `json:"owner"`
	LockedAt string `json:"lockedAt"`
}

var errEnterPattern = errors.New("enter a pattern")

// ParseLfsTrack reads the text output of `git lfs track`: the lines under
// "Listing tracked patterns" up to "Listing excluded patterns". Each line is
// `    <pattern>[ [lockable]] (<source>)`, parsed from the right.
func ParseLfsTrack(out string) []LfsPattern {
	res := []LfsPattern{}
	inTracked := false
	for _, line := range strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n") {
		switch {
		case strings.HasPrefix(line, "Listing tracked patterns"):
			inTracked = true
			continue
		case strings.HasPrefix(line, "Listing excluded patterns"):
			inTracked = false
			continue
		}
		if !inTracked || line == "" || (line[0] != ' ' && line[0] != '\t') {
			continue
		}
		s := strings.TrimSpace(line)
		if !strings.HasSuffix(s, ")") {
			continue
		}
		open := lfsSourceStart(s)
		if open < 0 {
			continue
		}
		p := LfsPattern{Source: s[open+2 : len(s)-1]}
		rest := strings.TrimSpace(s[:open])
		if strings.HasSuffix(rest, " [lockable]") {
			p.Lockable = true
			rest = strings.TrimSpace(strings.TrimSuffix(rest, " [lockable]"))
		}
		if rest == "" {
			continue
		}
		p.Pattern = rest
		res = append(res, p)
	}
	return res
}

// lfsSourceStart returns the index of the space before the "(" that opens the
// trailing "(<source>)" of s (which ends with ")"), or -1. git-lfs prints
// pattern and source unescaped, so either may contain " (" or unbalanced
// parentheses. Candidates are tried right to left and accepted when the source
// is a root attributes file (no "/", or ".git/info/attributes"), or ends with
// "/.gitattributes" and the pattern starts with that directory. Otherwise the
// last " (" is used.
func lfsSourceStart(s string) int {
	inner := s[:len(s)-1]
	last := -1
	for i := len(inner) - 2; i >= 0; i-- {
		if inner[i] != ' ' || inner[i+1] != '(' {
			continue
		}
		if last < 0 {
			last = i
		}
		src := inner[i+2:]
		if !strings.Contains(src, "/") || src == ".git/info/attributes" {
			return i
		}
		if dir, ok := strings.CutSuffix(src, "/.gitattributes"); ok && strings.HasPrefix(inner[:i], dir+"/") {
			return i
		}
	}
	return last
}

// ParseLfsLocks reads the JSON of `git lfs locks --json`.
func ParseLfsLocks(data []byte) ([]LfsLock, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return []LfsLock{}, nil
	}
	var raw []struct {
		ID    string `json:"id"`
		Path  string `json:"path"`
		Owner struct {
			Name string `json:"name"`
		} `json:"owner"`
		LockedAt string `json:"locked_at"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, err
	}
	locks := make([]LfsLock, 0, len(raw))
	for _, l := range raw {
		locks = append(locks, LfsLock{ID: l.ID, Path: l.Path, Owner: l.Owner.Name, LockedAt: l.LockedAt})
	}
	return locks, nil
}

// lfsVersions caches `git lfs version` per git binary, next to versions.
var lfsVersions sync.Map // binary path -> version output

func (r *Runner) lfsVersion(ctx context.Context) (string, error) {
	bin, err := r.gitPath()
	if err != nil {
		return "", err
	}
	if v, ok := lfsVersions.Load(bin); ok {
		return v.(string), nil
	}
	out, err := r.RunString(ctx, "lfs", "version")
	if err == nil {
		lfsVersions.Store(bin, out)
	}
	return out, err
}

// LfsAvailable reports whether git-lfs is installed, from the cached
// `git lfs version`. Any failure counts as "not available"; nothing else is read.
func (r *Runner) LfsAvailable(ctx context.Context) bool {
	_, err := r.lfsVersion(ctx)
	return err == nil
}

// LfsInfo detects Git LFS. A missing git-lfs is not an error: Available is false.
func (r *Runner) LfsInfo(ctx context.Context) (LfsInfo, error) {
	info := LfsInfo{Patterns: []LfsPattern{}}
	ver, err := r.lfsVersion(ctx)
	if err != nil {
		var ge *Error
		if errors.As(err, &ge) {
			return info, nil
		}
		return info, err
	}
	info.Available, info.Version = true, ver
	out, err := r.RunString(ctx, "config", "--get", "filter.lfs.process")
	if err != nil {
		var ge *Error
		if !errors.As(err, &ge) || ge.ExitCode != 1 {
			return info, err
		}
	} else {
		info.Installed = strings.TrimSpace(out) != ""
	}
	tracked, err := r.RunString(ctx, "lfs", "track")
	if err != nil {
		return info, err
	}
	info.Patterns = ParseLfsTrack(tracked)
	return info, nil
}

// LfsInstall installs the LFS hooks and filter for this repository only.
func (r *Runner) LfsInstall(ctx context.Context) error {
	_, err := r.Run(ctx, nil, "lfs", "install", "--local")
	return err
}

// LfsTrack tracks patterns, optionally lockable.
func (r *Runner) LfsTrack(ctx context.Context, patterns []string, lockable bool) error {
	if len(patterns) == 0 {
		return errEnterPattern
	}
	args := []string{"lfs", "track"}
	if lockable {
		args = append(args, "--lockable")
	}
	_, err := r.Run(ctx, nil, append(append(args, "--"), patterns...)...)
	return err
}

// LfsUntrack stops tracking patterns, given exactly as LfsInfo lists them.
func (r *Runner) LfsUntrack(ctx context.Context, patterns []string) error {
	if len(patterns) == 0 {
		return errEnterPattern
	}
	_, err := r.Run(ctx, nil, append([]string{"lfs", "untrack", "--"}, patterns...)...)
	return err
}

// LfsLocks lists the locks on the server.
func (r *Runner) LfsLocks(ctx context.Context) ([]LfsLock, error) {
	out, err := r.Run(ctx, nil, "lfs", "locks", "--json")
	if err != nil {
		return []LfsLock{}, cancelled(ctx, err)
	}
	return ParseLfsLocks(out)
}

// LfsLock locks a file on the server.
func (r *Runner) LfsLock(ctx context.Context, path string) error {
	_, err := r.Run(ctx, nil, "lfs", "lock", "--json", "--", path)
	return cancelled(ctx, err)
}

// LfsUnlock releases a lock; force also releases locks owned by others.
func (r *Runner) LfsUnlock(ctx context.Context, path string, force bool) error {
	args := []string{"lfs", "unlock"}
	if force {
		args = append(args, "--force")
	}
	_, err := r.Run(ctx, nil, append(args, "--", path)...)
	return cancelled(ctx, err)
}

// LfsFetch downloads LFS objects (all refs when all is set), streaming progress.
func (r *Runner) LfsFetch(ctx context.Context, all bool, onLine func(string)) error {
	args := []string{"lfs", "fetch"}
	if all {
		args = append(args, "--all")
	}
	return cancelled(ctx, r.RunStream(ctx, onLine, args...))
}

// LfsPull fetches LFS objects and checks them out, streaming progress.
func (r *Runner) LfsPull(ctx context.Context, onLine func(string)) error {
	return cancelled(ctx, r.RunStream(ctx, onLine, "lfs", "pull"))
}
