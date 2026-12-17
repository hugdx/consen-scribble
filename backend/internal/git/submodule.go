package git

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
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

// ChangedSubmodules lists the direct submodule paths (relative to the repository
// root) whose recorded gitlink differs between two revisions, including gitlinks
// that were added or deleted. Never nil.
func (r *Runner) ChangedSubmodules(ctx context.Context, from, to string) ([]string, error) {
	if err := checkRev(from); err != nil {
		return nil, err
	}
	if err := checkRev(to); err != nil {
		return nil, err
	}
	out, err := r.Run(ctx, nil, literal, "diff", "--raw", "--no-renames", "-z", from, to, "--")
	if err != nil {
		return nil, err
	}
	res := []string{}
	// -z --raw: ":<old mode> <new mode> <old sha> <new sha> <status>" NUL path NUL, repeated.
	f := strings.Split(string(out), "\x00")
	for i := 0; i+1 < len(f); i += 2 {
		meta := strings.Fields(strings.TrimPrefix(f[i], ":"))
		if len(meta) >= 2 && (meta[0] == "160000" || meta[1] == "160000") {
			res = append(res, f[i+1])
		}
	}
	return res, nil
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

// AddSubmoduleOptions describes `git submodule add`.
type AddSubmoduleOptions struct {
	URL    string `json:"url"`
	Path   string `json:"path"`   // relative to the repository root (absolute inside it is accepted)
	Branch string `json:"branch"` // "" = the remote's HEAD
}

// UpdateSubmodulesOptions describes `git submodule update`.
type UpdateSubmodulesOptions struct {
	Recursive bool     `json:"recursive"`
	Remote    bool     `json:"remote"` // --remote: the remote-tracking branch, not the recorded commit
	Init      bool     `json:"init"`
	Force     bool     `json:"force"` // discards local changes in the submodules
	Paths     []string `json:"paths"` // direct submodules; empty = all
}

// strictlyInside reports whether p lies below root (never equal), lexically.
func strictlyInside(root, p string) bool {
	rel, err := filepath.Rel(filepath.Clean(root), filepath.Clean(p))
	return err == nil && rel != "." && !filepath.IsAbs(rel) && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// repoRelative turns an absolute path inside the repository into a path
// relative to root ('/' separated on every system); a relative path is only
// slash-converted (on Windows) and cleaned.
func repoRelative(root, p string) (string, error) {
	if !filepath.IsAbs(p) {
		return path.Clean(filepath.ToSlash(p)), nil
	}
	// Resolve the existing parent so that symlinked temp folders compare equal.
	abs := filepath.Join(normPath(filepath.Dir(p)), filepath.Base(p))
	if !insidePath(abs, root) || samePathOS(abs, root) {
		return "", fmt.Errorf("path is outside the repository: %s", p)
	}
	rel, err := filepath.Rel(normPath(root), abs)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("path is outside the repository: %s", p)
	}
	return path.Clean(filepath.ToSlash(rel)), nil
}

// indexEntry returns the `ls-files --stage` record of one path ("" = none).
func (r *Runner) indexEntry(ctx context.Context, p string) (string, error) {
	out, err := r.RunString(ctx, literal, "ls-files", "--stage", "--", p)
	return out, err
}

// addSnapshot is what AddSubmodule found before running, so a failure can
// remove exactly what the failed call created.
type addSnapshot struct {
	root          string
	folder        string
	folderExisted bool
	modules       string // "" = unknown or unsafe: never deleted
	modulesExists bool
	configExisted bool
	gitmodules    string
	gmExisted     bool
	gmSection     bool
	gmModified    bool
	indexEntry    string
	lockExisted   bool
	lock          string
}

// AddSubmodule clones url into path and stages the gitlink and .gitmodules
// (not committed). A cancelled or failed call removes what it created.
func (r *Runner) AddSubmodule(ctx context.Context, o AddSubmoduleOptions, onLine func(string)) error {
	if ctx.Err() != nil {
		return ErrCancelled
	}
	if strings.TrimSpace(o.URL) == "" {
		return errors.New("enter a repository URL")
	}
	if strings.TrimSpace(o.Path) == "" {
		return errors.New("enter a path")
	}
	if err := checkPath(o.Path); err != nil {
		return err
	}
	if o.Branch != "" {
		if err := checkRev(o.Branch); err != nil {
			return err
		}
	}
	top, err := r.TopLevel(ctx)
	if err != nil {
		return cancelled(ctx, err)
	}
	root := filepath.Clean(filepath.FromSlash(top))
	rel, err := repoRelative(root, o.Path)
	if err != nil {
		return err
	}
	if err := checkPath(rel); err != nil {
		return err
	}
	if err := r.requireNoOperation(ctx, "add a submodule"); err != nil {
		return cancelled(ctx, err)
	}
	rr := r.at(root)
	snap, err := rr.snapshotAdd(ctx, root, rel)
	if err != nil {
		return cancelled(ctx, err)
	}
	args := []string{literal, "submodule", "add", "--progress"}
	if o.Branch != "" {
		args = append(args, "-b", o.Branch)
	}
	args = append(args, "--", strings.TrimSpace(o.URL), rel)
	err = rr.RunStream(ctx, onLine, args...)
	if err == nil {
		return nil
	}
	ret := cancelled(ctx, err)
	// the cleanup must run although ctx was cancelled
	cctx := context.WithoutCancel(ctx)
	if cerr := rr.restoreAdd(cctx, snap, rel); cerr != nil {
		ret = errors.Join(ret, cerr)
	}
	if pathExists(snap.lock) && !snap.lockExisted {
		ret = fmt.Errorf("%w; index.lock was left by the cancelled git process", ret)
	}
	return ret
}

func (r *Runner) snapshotAdd(ctx context.Context, root, rel string) (addSnapshot, error) {
	s := addSnapshot{root: root, folder: filepath.Join(root, filepath.FromSlash(rel))}
	s.folderExisted = true
	if _, err := os.Lstat(s.folder); errors.Is(err, fs.ErrNotExist) {
		s.folderExisted = false
	}
	if dir, err := r.ModulesDir(ctx, rel); err == nil {
		s.modules, s.modulesExists = dir, pathExists(dir)
	}
	if _, err := r.Run(ctx, nil, "config", "--get", "submodule."+rel+".url"); err == nil {
		s.configExisted = true
	}
	s.gitmodules = filepath.Join(root, ".gitmodules")
	if _, err := os.Stat(s.gitmodules); err == nil {
		s.gmExisted = true
		entries, err := r.readGitmodules(ctx, root)
		if err != nil {
			return s, err
		}
		for _, e := range entries {
			if e.name == rel || e.path == rel {
				s.gmSection = true
			}
		}
		out, err := r.RunString(ctx, literal, "status", "--porcelain", "-z", "--", ".gitmodules")
		if err != nil {
			return s, err
		}
		s.gmModified = out != ""
	}
	entry, err := r.indexEntry(ctx, rel)
	if err != nil {
		return s, err
	}
	s.indexEntry = entry
	if ps, err := r.gitPaths(ctx, "index.lock"); err == nil && len(ps) == 1 {
		s.lock = ps[0]
		s.lockExisted = pathExists(s.lock)
	}
	return s, nil
}

// restoreAdd undoes a failed add: the folder, repository copy and config
// section that did not exist before, the staged gitlink and the .gitmodules
// section. It never deletes index.lock (another git may hold it).
func (r *Runner) restoreAdd(ctx context.Context, s addSnapshot, rel string) error {
	var errs []error
	if !s.folderExisted && strictlyInside(s.root, s.folder) && pathExists(s.folder) {
		errs = append(errs, os.RemoveAll(s.folder))
	}
	if !s.modulesExists && s.modules != "" && pathExists(s.modules) {
		errs = append(errs, os.RemoveAll(s.modules))
	}
	if !s.configExisted {
		if _, err := r.Run(ctx, nil, "config", "--get", "submodule."+rel+".url"); err == nil {
			if _, err := r.Run(ctx, nil, "config", "--remove-section", "submodule."+rel); err != nil {
				errs = append(errs, err)
			}
		}
	}
	if pathExists(s.lock) && !s.lockExisted {
		// the index cannot be touched while the lock is there
		return errors.Join(errs...)
	}
	if now, err := r.indexEntry(ctx, rel); err != nil {
		errs = append(errs, err)
	} else if s.indexEntry == "" && strings.HasPrefix(now, "160000 ") {
		if _, err := r.Run(ctx, nil, literal, "rm", "--cached", "-q", "--ignore-unmatch", "--", rel); err != nil {
			errs = append(errs, err)
		}
	}
	switch {
	case !s.gmExisted:
		if pathExists(s.gitmodules) {
			if _, err := r.Run(ctx, nil, literal, "rm", "--cached", "-q", "--ignore-unmatch", "--", ".gitmodules"); err != nil {
				errs = append(errs, err)
			}
			if err := os.Remove(s.gitmodules); err != nil {
				errs = append(errs, err)
			}
		}
	case !s.gmSection:
		entries, err := r.readGitmodules(ctx, s.root)
		if err != nil {
			errs = append(errs, err)
			break
		}
		for _, e := range entries {
			if e.name != rel && e.path != rel {
				continue
			}
			if _, err := r.Run(ctx, nil, "config", "-f", ".gitmodules", "--remove-section", "submodule."+e.name); err != nil {
				errs = append(errs, err)
			}
		}
		if s.gmModified {
			errs = append(errs, errors.New(".gitmodules had local changes before the add and was left as it is"))
		} else if _, err := r.Run(ctx, nil, literal, "add", "--", ".gitmodules"); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// pendingClone is a submodule that `submodule update --init` may clone.
type pendingClone struct {
	sub           Submodule
	modules       string // its repository copy
	modulesExists bool
	folderEmpty   bool // the folder was absent or empty before
	root          string
}

// cloneSnapshot records, for every uninitialized submodule the call reaches
// (git also clones an uninitialized-but-init'ed one without --init),
// whether its repository copy and folder exist.
func (r *Runner) cloneSnapshot(ctx context.Context, o UpdateSubmodulesOptions, list []Submodule) ([]pendingClone, error) {
	top, err := r.TopLevel(ctx)
	if err != nil {
		return nil, err
	}
	root := filepath.Clean(filepath.FromSlash(top))
	byPath := map[string]Submodule{}
	for _, s := range list {
		byPath[s.Path] = s
	}
	wanted := func(s Submodule) bool {
		if len(o.Paths) == 0 {
			return true
		}
		top := s
		for top.Parent != "" {
			top = byPath[top.Parent]
		}
		if s.Parent != "" && !o.Recursive {
			return false
		}
		for _, p := range o.Paths {
			if path.Clean(filepath.ToSlash(p)) == top.Path {
				return true
			}
		}
		return false
	}
	var res []pendingClone
	for _, s := range list {
		if s.Status != SubUninitialized || !wanted(s) {
			continue
		}
		parentDir := root
		if s.Parent != "" {
			parentDir = byPath[s.Parent].FullPath
		}
		dir, err := r.at(parentDir).modulesDirIn(ctx, s.Name, list)
		if err != nil {
			continue // cannot be cleaned safely: left alone
		}
		p := pendingClone{sub: s, modules: dir, modulesExists: pathExists(dir), root: root}
		if entries, err := os.ReadDir(s.FullPath); err != nil {
			p.folderEmpty = errors.Is(err, fs.ErrNotExist)
		} else {
			p.folderEmpty = len(entries) == 0
		}
		res = append(res, p)
	}
	return res, nil
}

// restore removes, deepest first, the repository copy and the folder
// contents of every snapshotted submodule that was cloned (or half cloned) by
// the failed call. The empty folder stays, as git keeps it.
func restoreClones(pending []pendingClone) error {
	var errs []error
	for i := len(pending) - 1; i >= 0; i-- {
		p := pending[i]
		if !p.modulesExists && pathExists(p.modules) {
			errs = append(errs, os.RemoveAll(p.modules))
		}
		folder := p.sub.FullPath
		fi, err := os.Lstat(folder)
		if !p.folderEmpty || err != nil || !fi.IsDir() || !strictlyInside(p.root, folder) {
			continue
		}
		entries, err := os.ReadDir(folder)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		for _, e := range entries {
			errs = append(errs, os.RemoveAll(filepath.Join(folder, e.Name())))
		}
	}
	return errors.Join(errs...)
}

// UpdateSubmodules runs `git submodule update --progress`. A cancelled or
// failed call removes the repositories it started to clone, so the
// submodules stay uninitialized and the next update starts clean.
func (r *Runner) UpdateSubmodules(ctx context.Context, o UpdateSubmodulesOptions, onLine func(string)) error {
	if ctx.Err() != nil {
		return ErrCancelled
	}
	if err := checkPaths(o.Paths); err != nil {
		return err
	}
	list, err := r.ListSubmodules(ctx)
	if err != nil {
		return cancelled(ctx, err)
	}
	pending, err := r.cloneSnapshot(ctx, o, list)
	if err != nil {
		return cancelled(ctx, err)
	}
	args := []string{literal, "submodule", "update", "--progress"}
	for _, f := range []struct {
		on   bool
		flag string
	}{{o.Init, "--init"}, {o.Recursive, "--recursive"}, {o.Remote, "--remote"}, {o.Force, "--force"}} {
		if f.on {
			args = append(args, f.flag)
		}
	}
	args = append(args, "--")
	args = append(args, o.Paths...)
	top, err := r.TopLevel(ctx)
	if err != nil {
		return cancelled(ctx, err)
	}
	err = r.at(filepath.Clean(filepath.FromSlash(top))).RunStream(ctx, onLine, args...)
	if err == nil {
		return nil
	}
	ret := cancelled(ctx, err)
	if cerr := restoreClones(pending); cerr != nil {
		ret = errors.Join(ret, cerr)
	}
	return ret
}
