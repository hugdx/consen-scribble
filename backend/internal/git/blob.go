package git

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// MaxBlobData is the largest file whose bytes Blob returns (16 MiB).
const MaxBlobData = 16 << 20

// Blob reads one file. rev "" = working tree file, ":" = index, otherwise a
// revision. A missing file gives Exists false and a nil error. Data is only
// returned when withData is set and the file is at most MaxBlobData bytes.
func (r *Runner) Blob(ctx context.Context, rev, path string, withData bool) (Blob, error) {
	b := Blob{Path: path}
	if err := checkPath(path); err != nil {
		return b, err
	}
	if rev == "" {
		return r.worktreeBlob(b, withData)
	}
	obj := rev + ":" + path
	if rev == ":" {
		obj = ":0:" + path
	} else if err := checkRev(rev); err != nil {
		return b, err
	}
	if _, err := r.Run(ctx, nil, "cat-file", "-e", obj); err != nil {
		return b, nil // not present at this revision
	}
	out, err := r.RunString(ctx, "cat-file", "-s", obj)
	if err != nil {
		return b, err
	}
	if b.Size, err = strconv.ParseInt(strings.TrimSpace(out), 10, 64); err != nil {
		return b, err
	}
	b.Exists = true
	if !withData {
		return b, nil
	}
	if b.Size > MaxBlobData {
		b.TooLarge = true
		return b, nil
	}
	data, err := r.Run(ctx, nil, "cat-file", "blob", obj)
	if err != nil {
		return b, err
	}
	b.Base64 = base64.StdEncoding.EncodeToString(data)
	return b, nil
}

func (r *Runner) worktreeBlob(b Blob, withData bool) (Blob, error) {
	if filepath.IsAbs(b.Path) || strings.HasPrefix(b.Path, "/") || strings.HasPrefix(b.Path, `\`) || filepath.VolumeName(b.Path) != "" {
		return b, fmt.Errorf("path is outside the repository: %s", b.Path)
	}
	for _, seg := range strings.FieldsFunc(b.Path, func(c rune) bool { return c == '/' || c == '\\' }) {
		if seg == ".." {
			return b, fmt.Errorf("path is outside the repository: %s", b.Path)
		}
	}
	full := filepath.Join(r.Dir, filepath.FromSlash(b.Path))
	fi, err := os.Lstat(full)
	if err != nil {
		if os.IsNotExist(err) {
			return b, nil
		}
		return b, err
	}
	if fi.IsDir() {
		return b, nil
	}
	b.Exists, b.Size = true, fi.Size()
	if !withData || fi.Mode()&os.ModeSymlink != 0 || !r.insideRepo(full) { // never follow a link out of the repository
		return b, nil
	}
	if b.Size > MaxBlobData {
		b.TooLarge = true
		return b, nil
	}
	data, err := os.ReadFile(full)
	if err != nil {
		return b, err
	}
	b.Base64 = base64.StdEncoding.EncodeToString(data)
	return b, nil
}

// insideRepo reports whether full, with every symlink resolved, stays under the repository directory.
func (r *Runner) insideRepo(full string) bool {
	root, err := filepath.EvalSymlinks(r.Dir)
	if err != nil {
		return false
	}
	real, err := filepath.EvalSymlinks(full)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(root, real)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
