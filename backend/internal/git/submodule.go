package git

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
)

type SubmoduleStatus string

const (
	SubUninitialized SubmoduleStatus = "uninitialized"
	SubClean         SubmoduleStatus = "clean"
	SubModified      SubmoduleStatus = "modified"
	SubOutOfDate     SubmoduleStatus = "outofdate"
	SubConflict      SubmoduleStatus = "conflict"
)

// Submodule is one entry of the recursive submodule list.
type Submodule struct {
	Name     string          `json:"name"`     // .gitmodules name (default: the path)
	Path     string          `json:"path"`     // relative to the open repository, '/' separated
	FullPath string          `json:"fullPath"` // absolute, native separators
	Parent   string          `json:"parent"`   // "" for direct submodules, else the containing submodule's Path
	URL      string          `json:"url"`      // from .gitmodules
	Branch   string          `json:"branch"`   // from .gitmodules ("" = none)
	Hash     string          `json:"hash"`     // checked-out commit, or the recorded one when not initialized
	Status   SubmoduleStatus `json:"status"`
	Dirty    bool            `json:"dirty"` // tracked changes or untracked files in its working tree
}

// at returns a Runner for the same git in another directory.
func (r *Runner) at(dir string) *Runner {
	c := *r
	c.Dir = dir
	return &c
}

// literal is the global option that makes every path argument a plain path:
// a submodule called "x*" must not match "xy".
const literal = "--literal-pathspecs"

// gitmodulesEntry is one [submodule "<name>"] section of a .gitmodules file.
type gitmodulesEntry struct{ name, path, url, branch string }

// readGitmodules parses <dir>/.gitmodules (a missing file means none).
func (r *Runner) readGitmodules(ctx context.Context, dir string) ([]gitmodulesEntry, error) {
	file := filepath.Join(dir, ".gitmodules")
	if _, err := os.Stat(file); err != nil {
		return nil, nil
	}
	out, err := r.at(dir).Run(ctx, nil, "config", "-z", "--file", file, "--get-regexp", `^submodule\.`)
	if err != nil {
		var ge *Error
		if errors.As(err, &ge) && ge.ExitCode == 1 { // no match
			return nil, nil
		}
		return nil, err
	}
	var res []gitmodulesEntry
	byName := map[string]int{}
	for _, rec := range strings.Split(string(out), "\x00") {
		key, val, _ := strings.Cut(rec, "\n")
		key = strings.TrimPrefix(key, "submodule.")
		i := strings.LastIndex(key, ".")
		if i <= 0 {
			continue
		}
		name, variable := key[:i], strings.ToLower(key[i+1:])
		idx, ok := byName[name]
		if !ok {
			idx = len(res)
			byName[name] = idx
			res = append(res, gitmodulesEntry{name: name})
		}
		switch variable {
		case "path":
			res[idx].path = val
		case "url":
			res[idx].url = val
		case "branch":
			res[idx].branch = val
		}
	}
	return res, nil
}

// statusLine is one line of `git submodule status --recursive`.
type statusLine struct {
	flag byte
	hash string
	rest string // path, possibly followed by " (<describe>)"
}

func parseSubmoduleStatus(out string) []statusLine {
	var res []statusLine
	for _, line := range strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n") {
		if len(line) < 3 {
			continue
		}
		hash, rest, ok := strings.Cut(line[1:], " ")
		if !ok {
			continue
		}
		res = append(res, statusLine{flag: line[0], hash: hash, rest: rest})
	}
	return res
}

// stripDescribe removes a trailing " (<describe>)".
func stripDescribe(s string) string {
	if strings.HasSuffix(s, ")") {
		if i := strings.LastIndex(s, " ("); i > 0 {
			return s[:i]
		}
	}
	return s
}

// subFlags are the m / u flags of a submodule in `status --porcelain=v2`.
type subFlags struct{ modified, untracked bool }

// submoduleFlags runs status in a parent for its child paths (relative to it).
func (r *Runner) submoduleFlags(ctx context.Context, parentDir string, children []string) (map[string]subFlags, error) {
	args := append([]string{literal, "status", "--porcelain=v2", "-z", "--"}, children...)
	out, err := r.at(parentDir).Run(ctx, nil, args...)
	if err != nil {
		return nil, err
	}
	res := map[string]subFlags{}
	toks := strings.Split(string(out), "\x00")
	for i := 0; i < len(toks); i++ {
		t := toks[i]
		var n int
		switch {
		case strings.HasPrefix(t, "1 "):
			n = 9
		case strings.HasPrefix(t, "2 "):
			n = 10
			i++ // the original path follows as its own token
		case strings.HasPrefix(t, "u "):
			n = 11
		default:
			continue
		}
		f := strings.SplitN(t, " ", n)
		if len(f) != n || len(f[2]) != 4 || f[2][0] != 'S' {
			continue
		}
		res[f[n-1]] = subFlags{modified: f[2][2] == 'M', untracked: f[2][3] == 'U'}
	}
	return res, nil
}

// ListSubmodules lists the submodules of the open repository and, recursively,
// of every initialized submodule, in git's order (never nil).
func (r *Runner) ListSubmodules(ctx context.Context) ([]Submodule, error) {
	root, err := r.TopLevel(ctx)
	if err != nil {
		return nil, err
	}
	root = filepath.Clean(filepath.FromSlash(root))
	out, err := r.at(root).RunString(ctx, literal, "submodule", "status", "--recursive")
	if err != nil {
		return nil, err
	}
	lines := parseSubmoduleStatus(out)
	res := []Submodule{}
	if len(lines) == 0 {
		return res, nil
	}

	// The .gitmodules of the repository and of every initialized submodule
	// give name / url / branch and tell a path apart from a " (describe)".
	type known struct {
		parent string
		entry  gitmodulesEntry
	}
	byPath := map[string]known{}
	loaded := map[string]bool{}
	load := func(parent string) error {
		if loaded[parent] {
			return nil
		}
		loaded[parent] = true
		dir := root
		if parent != "" {
			dir = filepath.Join(root, filepath.FromSlash(parent))
		}
		entries, err := r.readGitmodules(ctx, dir)
		if err != nil {
			return err
		}
		for _, e := range entries {
			full := e.path
			if parent != "" {
				full = parent + "/" + e.path
			}
			byPath[full] = known{parent: parent, entry: e}
		}
		return nil
	}
	if err := load(""); err != nil {
		return nil, err
	}

	children := map[string][]string{} // parent path -> child paths relative to the parent
	var parents []string              // initialized parents with listed children, in order
	for _, l := range lines {
		p := l.rest
		k, ok := byPath[p]
		if !ok {
			p = stripDescribe(l.rest)
			k, ok = byPath[p]
		}
		if !ok { // no .gitmodules entry: git's order guarantees the parent came first
			parent := ""
			for _, q := range res {
				if strings.HasPrefix(p, q.Path+"/") && len(q.Path) > len(parent) {
					parent = q.Path
				}
			}
			k = known{parent: parent, entry: gitmodulesEntry{name: strings.TrimPrefix(strings.TrimPrefix(p, parent), "/"), path: strings.TrimPrefix(strings.TrimPrefix(p, parent), "/")}}
			if parent == "" {
				k.entry.name = p
			}
		}
		s := Submodule{
			Name: k.entry.name, Path: p, Parent: k.parent, URL: k.entry.url, Branch: k.entry.branch, Hash: l.hash,
			FullPath: filepath.Join(root, filepath.FromSlash(p)),
		}
		if s.Name == "" {
			s.Name = p
		}
		switch l.flag {
		case 'U':
			s.Status = SubConflict
		case '-':
			s.Status = SubUninitialized
		case '+':
			s.Status = SubOutOfDate
		default:
			s.Status = SubClean
		}
		if len(children[k.parent]) == 0 && k.parent != "" {
			parents = append(parents, k.parent)
		}
		rel := p
		if k.parent != "" {
			rel = strings.TrimPrefix(p, k.parent+"/")
		}
		children[k.parent] = append(children[k.parent], rel)
		res = append(res, s)
		if l.flag != '-' {
			if err := load(p); err != nil {
				return nil, err
			}
		}
	}
	parents = append([]string{""}, parents...)

	flags := map[string]subFlags{}
	for _, parent := range parents {
		if len(children[parent]) == 0 {
			continue
		}
		dir := root
		if parent != "" {
			dir = filepath.Join(root, filepath.FromSlash(parent))
		}
		f, err := r.submoduleFlags(ctx, dir, children[parent])
		if err != nil {
			return nil, err
		}
		for rel, v := range f {
			if parent != "" {
				rel = parent + "/" + rel
			}
			flags[rel] = v
		}
	}
	for i := range res {
		f := flags[res[i].Path]
		res[i].Dirty = f.modified || f.untracked
		if res[i].Dirty && res[i].Status == SubClean {
			res[i].Status = SubModified
		}
	}
	return res, nil
}

func checkPaths(paths []string) error {
	for _, p := range paths {
		if err := checkPath(p); err != nil {
			return err
		}
	}
	return nil
}

// InitSubmodules copies the .gitmodules settings of the given submodules (all
// when paths is empty) into the repository's config. It does not clone.
func (r *Runner) InitSubmodules(ctx context.Context, paths []string) error {
	if err := checkPaths(paths); err != nil {
		return err
	}
	_, err := r.Run(ctx, nil, append([]string{literal, "submodule", "init", "--"}, paths...)...)
	return err
}

// SyncSubmodules copies the .gitmodules URLs into the config and into the
// submodules' remotes, recursively.
func (r *Runner) SyncSubmodules(ctx context.Context, paths []string) error {
	if err := checkPaths(paths); err != nil {
		return err
	}
	_, err := r.Run(ctx, nil, append([]string{literal, "submodule", "sync", "--recursive", "--"}, paths...)...)
	return err
}

// ModulesDir returns the repository copy of the submodule called name,
// <git-path>/modules/<name> (inside <common>/worktrees/<id> in a linked
// worktree), after checking that deleting it cannot reach anything else:
// the name is a clean relative path without "." / ".." components, the result
// lies strictly inside the modules directory, and no repository lies above or
// below it (name "a" overlaps name "a/b" in both directions).
func (r *Runner) ModulesDir(ctx context.Context, name string) (string, error) {
	list, err := r.ListSubmodules(ctx)
	if err != nil {
		return "", err
	}
	return r.modulesDirIn(ctx, name, list)
}

func (r *Runner) modulesDirIn(ctx context.Context, name string, list []Submodule) (string, error) {
	bad := fmt.Errorf("unsafe submodule name %q", name)
	if name == "" || (runtime.GOOS == "windows" && strings.ContainsAny(name, `\:`)) {
		return "", bad
	}
	for _, c := range strings.Split(name, "/") {
		if c == "" || c == "." || c == ".." {
			return "", bad
		}
	}
	ps, err := r.gitPaths(ctx, "modules", "modules/"+name)
	if err != nil {
		return "", err
	}
	if len(ps) != 2 {
		return "", fmt.Errorf("cannot resolve the repository copy of submodule %q", name)
	}
	base, dir := filepath.Clean(ps[0]), filepath.Clean(ps[1])
	rel, err := filepath.Rel(base, dir)
	if err != nil || rel == "." || filepath.IsAbs(rel) || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", bad
	}
	overlap := fmt.Errorf("submodule repository folder overlaps another submodule's repository; remove it manually")
	fold := func(x string) string {
		if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
			return strings.ToLower(x)
		}
		return x
	}
	for _, s := range list {
		if s.Parent == "" && fold(s.Name) != fold(name) && strings.HasPrefix(fold(s.Name), fold(name)+"/") {
			return "", overlap
		}
		// the reverse: modules/<name> inside another listed submodule's own git dir
		if s.Parent == "" && fold(s.Name) != fold(name) && strings.HasPrefix(fold(name), fold(s.Name)+"/") {
			return "", overlap
		}
	}
	// A repository on disk (also one of a submodule that exists only on
	// another branch) must not lie above dir: name "a/objects" resolves into
	// the object store of "a".
	for anc := filepath.Dir(dir); anc != base && len(anc) > len(base); anc = filepath.Dir(anc) {
		if pathExists(filepath.Join(anc, "HEAD")) ||
			(pathExists(filepath.Join(anc, "objects")) && pathExists(filepath.Join(anc, "refs"))) {
			return "", overlap
		}
	}
	return dir, nil
}

// RemoveSubmodule removes a direct submodule: deinit, rm (folder, gitlink and
// .gitmodules section, staged, not committed) and its repository copy under
// the git directory. force discards local changes.
//
// With more than one worktree `submodule deinit` is skipped: it deletes the
// shared submodule.<name> config section, which would deinitialize the
// submodule in every other worktree too. Only this worktree's folder and
// repository copy (--git-path) go.
func (r *Runner) RemoveSubmodule(ctx context.Context, subPath string, force bool) error {
	if err := checkPath(subPath); err != nil {
		return err
	}
	if err := r.requireNoOperation(ctx, "remove a submodule"); err != nil {
		return err
	}
	list, err := r.ListSubmodules(ctx)
	if err != nil {
		return err
	}
	subPath = path.Clean(filepath.ToSlash(subPath))
	var sub *Submodule
	for i := range list {
		if list[i].Path == subPath {
			sub = &list[i]
		}
	}
	switch {
	case sub == nil:
		return fmt.Errorf("not a submodule: %s", subPath)
	case sub.Parent != "":
		return fmt.Errorf("open %s to remove %s", sub.Parent, sub.Path)
	}
	modules, err := r.modulesDirIn(ctx, sub.Name, list)
	if err != nil {
		return err
	}
	wts, err := r.ListWorktrees(ctx)
	if err != nil {
		return err
	}
	root, err := r.TopLevel(ctx)
	if err != nil {
		return err
	}
	rr := r.at(filepath.Clean(filepath.FromSlash(root)))
	var f []string
	if force {
		f = []string{"-f"}
	}
	if len(wts) <= 1 {
		if _, err := rr.Run(ctx, nil, append([]string{literal, "submodule", "deinit"}, append(f, "--", sub.Path)...)...); err != nil {
			return err
		}
	}
	if _, err := rr.Run(ctx, nil, append([]string{literal, "rm"}, append(f, "--", sub.Path)...)...); err != nil {
		return err
	}
	return os.RemoveAll(modules)
}
