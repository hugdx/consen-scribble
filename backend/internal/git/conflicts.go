package git

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"strings"
)

// Merge conflict resolution (Git Extensions' Resolve merge conflicts dialog).
// The index holds up to three stages of an unmerged path: 1 = base (common
// ancestor), 2 = local/current ("ours"), 3 = remote/incoming ("theirs").

// ConflictSide is one stage of a conflicted path.
type ConflictSide struct {
	Exists bool   `json:"exists"`
	Hash   string `json:"hash"`
	Mode   string `json:"mode"`
}

// Conflict is a path with unresolved merge conflicts.
type Conflict struct {
	Path      string       `json:"path"`
	Base      ConflictSide `json:"base"`
	Local     ConflictSide `json:"local"`
	Remote    ConflictSide `json:"remote"`
	Submodule bool         `json:"submodule"`
}

// ConflictFile is the working-tree content of a conflicted file.
type ConflictFile struct {
	Path     string `json:"path"`
	Exists   bool   `json:"exists"`
	Binary   bool   `json:"binary"`
	TooLarge bool   `json:"tooLarge"`
	Text     string `json:"text"`
}

var sideStage = map[string]string{"base": "1", "local": "2", "remote": "3"}

// Conflicts lists the unmerged paths with their three stages.
func (r *Runner) Conflicts(ctx context.Context) ([]Conflict, error) {
	out, err := r.Run(ctx, nil, "ls-files", "-z", "--unmerged")
	if err != nil {
		return nil, err
	}
	return parseUnmerged(string(out)), nil
}

// parseUnmerged parses `ls-files -z --unmerged`: "<mode> <hash> <stage>\t<path>\0".
func parseUnmerged(s string) []Conflict {
	list := []Conflict{}
	idx := map[string]int{}
	for _, rec := range strings.Split(s, "\x00") {
		tab := strings.IndexByte(rec, '\t')
		if tab < 0 {
			continue
		}
		meta := strings.Fields(rec[:tab])
		if len(meta) != 3 {
			continue
		}
		path := rec[tab+1:]
		i, ok := idx[path]
		if !ok {
			i = len(list)
			idx[path] = i
			list = append(list, Conflict{Path: path})
		}
		side := ConflictSide{Exists: true, Mode: meta[0], Hash: meta[1]}
		switch meta[2] {
		case "1":
			list[i].Base = side
		case "2":
			list[i].Local = side
		case "3":
			list[i].Remote = side
		}
		if meta[0] == "160000" {
			list[i].Submodule = true
		}
	}
	return list
}

func checkSide(side string) (string, error) {
	stage, ok := sideStage[side]
	if !ok {
		return "", fmt.Errorf("unknown conflict side %q", side)
	}
	return stage, nil
}

// ResolveConflictsWith takes one side for each path: the file at that stage
// is written to the working tree and staged. When the side has no version
// (deleted on that side) the path is removed, which is what choosing that
// side means.
func (r *Runner) ResolveConflictsWith(ctx context.Context, paths []string, side string) error {
	stage, err := checkSide(side)
	if err != nil {
		return err
	}
	conflicts, err := r.Conflicts(ctx)
	if err != nil {
		return err
	}
	byPath := map[string]Conflict{}
	for _, c := range conflicts {
		byPath[c.Path] = c
	}
	for _, p := range paths {
		if err := checkPath(p); err != nil {
			return err
		}
		c, ok := byPath[p]
		if !ok {
			return fmt.Errorf("%s has no merge conflict", p)
		}
		s := map[string]ConflictSide{"base": c.Base, "local": c.Local, "remote": c.Remote}[side]
		if !s.Exists {
			if side == "base" {
				return fmt.Errorf("%s has no base revision", p)
			}
			if _, err := r.Run(ctx, nil, "--literal-pathspecs", "rm", "-q", "-f", "--", p); err != nil {
				return err
			}
			continue
		}
		if _, err := r.Run(ctx, nil, "--literal-pathspecs", "checkout-index", "-f", "--stage="+stage, "--", p); err != nil {
			return err
		}
		if _, err := r.Run(ctx, nil, "--literal-pathspecs", "add", "--", p); err != nil {
			return err
		}
	}
	return nil
}

// MarkResolved stages paths as they are in the working tree (a deleted file
// is staged as deleted).
func (r *Runner) MarkResolved(ctx context.Context, paths []string) error {
	for _, p := range paths {
		if err := checkPath(p); err != nil {
			return err
		}
	}
	return r.runPaths(ctx, paths, "add", "-A")
}

// SaveConflictSide writes one stage of a conflicted path to dest.
func (r *Runner) SaveConflictSide(ctx context.Context, path, side, dest string) error {
	stage, err := checkSide(side)
	if err != nil {
		return err
	}
	if err := checkPath(path); err != nil {
		return err
	}
	out, err := r.Run(ctx, nil, "cat-file", "--filters", ":"+stage+":"+path)
	if err != nil {
		return fmt.Errorf("%s has no %s version", path, side)
	}
	return os.WriteFile(dest, out, 0o644)
}

// ConflictFileText reads the working-tree file (with its conflict markers).
func (r *Runner) ConflictFileText(full, path string) (ConflictFile, error) {
	cf := ConflictFile{Path: path}
	st, err := os.Lstat(full)
	if err != nil {
		return cf, nil // deleted in the working tree
	}
	if st.Mode()&os.ModeSymlink != 0 {
		// Never the target's content (it may be any file of the user, and
		// saving the result would copy it into the repository): a link is
		// resolved like a binary file, by picking a side.
		cf.Exists = true
		cf.Binary = true
		return cf, nil
	}
	if st.IsDir() {
		return cf, fmt.Errorf("%s is a directory", path)
	}
	cf.Exists = true
	if st.Size() > MaxFileContent {
		cf.TooLarge = true
		return cf, nil
	}
	data, err := os.ReadFile(full)
	if err != nil {
		return cf, err
	}
	head := data
	if len(head) > 8000 {
		head = head[:8000]
	}
	if bytes.IndexByte(head, 0) >= 0 {
		cf.Binary = true
		return cf, nil
	}
	cf.Text = string(data)
	return cf, nil
}

// MergeToolName returns the configured merge tool (merge.guitool, then
// merge.tool), or "" when none is configured.
func (r *Runner) MergeToolName(ctx context.Context) string {
	for _, key := range []string{"merge.guitool", "merge.tool"} {
		if v, err := r.RunString(ctx, "config", "--get", key); err == nil && v != "" {
			return v
		}
	}
	return ""
}

// RunMergeTool opens the configured merge tool on paths (all conflicts when
// empty) and returns when it is closed. git stages a file itself when the tool
// reports success.
func (r *Runner) RunMergeTool(ctx context.Context, paths []string) error {
	tool := r.MergeToolName(ctx)
	if tool == "" {
		return fmt.Errorf("there is no mergetool configured; set one with: git config --global merge.tool <tool>")
	}
	args := []string{"--literal-pathspecs", "mergetool", "--no-prompt", "--tool=" + tool, "--"}
	for _, p := range paths {
		if err := checkPath(p); err != nil {
			return err
		}
		args = append(args, p)
	}
	_, err := r.Run(ctx, nil, args...)
	return err
}
