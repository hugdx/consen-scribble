package git

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// ObjectCounts is the parsed `git count-objects -v`; sizes are in bytes.
type ObjectCounts struct {
	Loose       int64 `json:"loose"`
	LooseSize   int64 `json:"looseSize"`
	InPack      int64 `json:"inPack"`
	Packs       int64 `json:"packs"`
	PackSize    int64 `json:"packSize"`
	Garbage     int64 `json:"garbage"`
	GarbageSize int64 `json:"garbageSize"`
}

// GcOptions are the options of Gc. Prune is "" (git's gc.pruneExpire), "now" or "never".
type GcOptions struct {
	Aggressive bool   `json:"aggressive"`
	Prune      string `json:"prune"`
}

// GcResult holds the object counts before and after a gc.
type GcResult struct {
	Before ObjectCounts `json:"before"`
	After  ObjectCounts `json:"after"`
}

// IndexLockInfo describes the per-worktree index.lock file.
type IndexLockInfo struct {
	Path     string `json:"path"`
	Exists   bool   `json:"exists"`
	Modified int64  `json:"modified"` // unix seconds, 0 when missing
	Size     int64  `json:"size"`
}

// ErrGitBusy means a git command started by the app is still running.
var ErrGitBusy = errors.New("a git command started by the app is still running")

// CountObjects runs `count-objects -v`.
func (r *Runner) CountObjects(ctx context.Context) (ObjectCounts, error) {
	out, err := r.RunString(ctx, "count-objects", "-v")
	if err != nil {
		return ObjectCounts{}, cancelled(ctx, err)
	}
	return parseCountObjects(out), nil
}

func parseCountObjects(out string) ObjectCounts {
	var c ObjectCounts
	for _, line := range strings.Split(out, "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(line), ":")
		if !ok {
			continue
		}
		n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		if err != nil {
			continue
		}
		switch k {
		case "count":
			c.Loose = n
		case "size": // KiB
			c.LooseSize = n * 1024
		case "in-pack":
			c.InPack = n
		case "packs":
			c.Packs = n
		case "size-pack":
			c.PackSize = n * 1024
		case "garbage":
			c.Garbage = n
		case "size-garbage":
			c.GarbageSize = n * 1024
		}
	}
	return c
}

// Gc runs `git gc` and returns the object counts before and after. gc prints
// nothing without a terminal, so onLine only sees what git writes anyway.
func (r *Runner) Gc(ctx context.Context, o GcOptions, onLine func(string)) (GcResult, error) {
	args := []string{"gc"}
	if o.Aggressive {
		args = append(args, "--aggressive")
	}
	switch o.Prune {
	case "":
	case "now":
		if err := r.requireNoOperation(ctx, "prune unreachable objects now"); err != nil {
			return GcResult{}, cancelled(ctx, err)
		}
		args = append(args, "--prune=now")
	case "never":
		args = append(args, "--no-prune")
	default:
		return GcResult{}, fmt.Errorf("invalid prune mode %q", o.Prune)
	}
	before, err := r.CountObjects(ctx)
	if err != nil {
		return GcResult{}, err
	}
	if err := r.RunStream(ctx, onLine, args...); err != nil {
		return GcResult{}, cancelled(ctx, err)
	}
	after, err := r.CountObjects(ctx)
	if err != nil {
		return GcResult{}, err
	}
	return GcResult{Before: before, After: after}, nil
}

func (r *Runner) indexLockPath(ctx context.Context) (string, error) {
	p, err := r.gitPaths(ctx, "index.lock")
	if err != nil {
		return "", err
	}
	if len(p) != 1 {
		return "", errors.New("cannot locate index.lock")
	}
	return p[0], nil
}

// IndexLock reports the per-worktree index.lock file.
func (r *Runner) IndexLock(ctx context.Context) (IndexLockInfo, error) {
	p, err := r.indexLockPath(ctx)
	if err != nil {
		return IndexLockInfo{}, err
	}
	info := IndexLockInfo{Path: p}
	if st, err := os.Stat(p); err == nil {
		info.Exists, info.Size, info.Modified = true, st.Size(), st.ModTime().Unix()
	}
	return info, nil
}

// DeleteIndexLock removes the per-worktree index.lock. It refuses while any
// git process started by the app is running.
func (r *Runner) DeleteIndexLock(ctx context.Context) error {
	p, err := r.indexLockPath(ctx)
	if err != nil {
		return err
	}
	if procs := RunningProcesses(); len(procs) > 0 {
		return fmt.Errorf("%w: git %s", ErrGitBusy, strings.Join(procs[0].Args, " "))
	}
	st, err := os.Lstat(p)
	if err != nil {
		if os.IsNotExist(err) {
			return errors.New("no index.lock to delete")
		}
		return err
	}
	if !st.Mode().IsRegular() {
		return errors.New("index.lock is not a regular file")
	}
	if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
