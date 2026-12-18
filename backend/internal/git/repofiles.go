package git

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode/utf8"
)

// RepoFile is a text file the repository editors work on.
type RepoFile struct {
	Kind    string `json:"kind"`
	Path    string `json:"path"`
	Exists  bool   `json:"exists"`
	Content string `json:"content"`
}

const maxRepoFile = 1 << 20

func (r *Runner) repoFilePath(ctx context.Context, kind string) (string, error) {
	switch kind {
	case "gitignore", "gitattributes", "mailmap":
		top, err := r.TopLevel(ctx)
		if err != nil {
			return "", err
		}
		return filepath.Join(filepath.FromSlash(top), "."+kind), nil
	case "exclude", "config":
		name := "config"
		if kind == "exclude" {
			name = "info/exclude"
		}
		p, err := r.gitPaths(ctx, name)
		if err != nil {
			return "", err
		}
		if len(p) != 1 {
			return "", fmt.Errorf("cannot locate %s", name)
		}
		return p[0], nil
	}
	return "", fmt.Errorf("unknown repository file %q", kind)
}

// fromWorktree reports whether kind is a file of the working tree, which a
// clone controls (unlike config and info/exclude under the git directory).
func fromWorktree(kind string) bool {
	return kind == "gitignore" || kind == "gitattributes" || kind == "mailmap"
}

// refuseLink fails when p is a symbolic link. A cloned repository can make
// .gitignore and the like links to any file of the user (git itself has not
// followed them since 2.32), so the app neither shows nor writes the target.
func refuseLink(p string) error {
	if st, err := os.Lstat(p); err == nil && st.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%s is a symbolic link, which is not followed for safety; edit its target in an external editor", filepath.Base(p))
	}
	return nil
}

// readCapped returns the file bytes ("" and false when it does not exist).
func readCapped(p string) ([]byte, bool, error) {
	st, err := os.Stat(p)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, false, nil
		}
		return nil, false, err
	}
	if st.Size() > maxRepoFile {
		return nil, true, errors.New("file is too large to edit here (over 1 MiB)")
	}
	b, err := os.ReadFile(p)
	return b, err == nil, err
}

// ReadRepoFile reads one of the repository files; a missing file is empty.
func (r *Runner) ReadRepoFile(ctx context.Context, kind string) (RepoFile, error) {
	p, err := r.repoFilePath(ctx, kind)
	if err != nil {
		return RepoFile{}, err
	}
	if fromWorktree(kind) {
		if err := refuseLink(p); err != nil {
			return RepoFile{}, err
		}
	}
	b, exists, err := readCapped(p)
	if err != nil {
		return RepoFile{}, err
	}
	if !utf8.Valid(b) {
		return RepoFile{}, fmt.Errorf("%s is not UTF-8 text; edit it in an external editor", filepath.Base(p))
	}
	return RepoFile{Kind: kind, Path: p, Exists: exists, Content: string(b)}, nil
}

// resolveLinks follows symlinks at p up to a fixed depth and returns the path
// the write must go to. A dangling link resolves to its (missing) target.
func resolveLinks(p string) (string, error) {
	for i := 0; i < 32; i++ {
		st, err := os.Lstat(p)
		if err != nil || st.Mode()&os.ModeSymlink == 0 {
			return p, nil
		}
		to, err := os.Readlink(p)
		if err != nil {
			return "", err
		}
		if !filepath.IsAbs(to) {
			to = filepath.Join(filepath.Dir(p), to)
		}
		p = to
	}
	return "", errors.New("too many levels of symbolic links")
}

// WriteRepoFile replaces the file with content when the bytes on disk still
// equal original. The write is atomic (temp file + rename). The config file
// goes through git's own config.lock, taken before the comparison so that a
// concurrent git command cannot slip a change in between, and is validated by
// git first.
func (r *Runner) WriteRepoFile(ctx context.Context, kind, content, original string) error {
	if len(content) > maxRepoFile {
		return errors.New("content is too large to save here (over 1 MiB)")
	}
	p, err := r.repoFilePath(ctx, kind)
	if err != nil {
		return err
	}
	if fromWorktree(kind) {
		if err := refuseLink(p); err != nil {
			return err
		}
	}
	// config and info/exclude are written through a symlink (the user's own,
	// as nothing under the git directory is cloned): the link stays, its
	// target gets the content.
	target, err := resolveLinks(p)
	if err != nil {
		return err
	}
	dir := filepath.Dir(target)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	mode := os.FileMode(0o644)
	if st, err := os.Stat(target); err == nil {
		mode = st.Mode().Perm()
	}

	var tmp *os.File
	if kind == "config" {
		lock := target + ".lock"
		tmp, err = os.OpenFile(lock, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
		if os.IsExist(err) {
			return fmt.Errorf("the config file is locked by another git command (%s exists)", lock)
		}
	} else {
		tmp, err = os.CreateTemp(dir, "."+filepath.Base(target)+".consen-*.tmp")
	}
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	fail := func(err error) error {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}

	// Compare while holding the lock (config) or the temp file (others).
	cur, exists, err := readCapped(target)
	if err != nil {
		return fail(err)
	}
	if string(cur) != original {
		return fail(errors.New("the file changed on disk since it was opened; reload it"))
	}
	if strings.Contains(original, "\r\n") && !strings.Contains(content, "\r") {
		content = strings.ReplaceAll(content, "\n", "\r\n")
	}
	if len(content) > maxRepoFile { // the CRLF conversion can push it over
		return fail(errors.New("content is too large to save here (over 1 MiB)"))
	}
	if content == "" && !exists {
		return fail(nil)
	}

	if _, err := tmp.WriteString(content); err != nil {
		return fail(err)
	}
	if err := tmp.Chmod(mode); err != nil && runtime.GOOS != "windows" {
		return fail(err)
	}
	if err := tmp.Sync(); err != nil {
		return fail(err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if kind == "config" {
		if _, err := r.Run(ctx, nil, "config", "--no-includes", "--file", tmpName, "--list"); err != nil {
			msg := err.Error()
			var ge *Error
			if errors.As(err, &ge) {
				msg = strings.TrimSpace(RedactURL(ge.Stderr))
			}
			_ = os.Remove(tmpName)
			return fmt.Errorf("invalid config: %s", msg)
		}
	}
	if err := os.Rename(tmpName, target); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}
