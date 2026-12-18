package git

import (
	"bytes"
	"context"
	"fmt"
	"strconv"
	"strings"
)

// MaxFileContent caps how many bytes FileContent will load for display.
const MaxFileContent = 4 << 20

// ListTree returns every file and submodule in the tree of rev, recursively.
func (r *Runner) ListTree(ctx context.Context, rev string) ([]TreeEntry, error) {
	if err := checkRev(rev); err != nil {
		return nil, err
	}
	out, err := r.Run(ctx, nil, "ls-tree", "-r", "-z", "--full-tree", rev)
	if err != nil {
		return nil, err
	}
	return parseLsTreeZ(string(out)), nil
}

// parseLsTreeZ parses `ls-tree -r -z` output: "<mode> SP <type> SP <hash> TAB <path> NUL".
func parseLsTreeZ(s string) []TreeEntry {
	entries := []TreeEntry{}
	for _, rec := range strings.Split(s, "\x00") {
		tab := strings.IndexByte(rec, '\t')
		if tab < 0 {
			continue
		}
		meta := strings.Fields(rec[:tab])
		if len(meta) < 3 {
			continue
		}
		switch meta[1] {
		case "blob":
			entries = append(entries, TreeEntry{Path: rec[tab+1:]})
		case "commit":
			entries = append(entries, TreeEntry{Path: rec[tab+1:], Submodule: true})
		}
	}
	return entries
}

// FileContent returns the content of path at rev. Files larger than
// MaxFileContent are reported with TooLarge and no text; binary files
// (a NUL byte in the first 8000 bytes) with Binary and no text.
func (r *Runner) FileContent(ctx context.Context, rev, path string) (FileContent, error) {
	if err := checkRev(rev); err != nil {
		return FileContent{}, err
	}
	if path == "" {
		return FileContent{}, fmt.Errorf("empty path")
	}
	obj := rev + ":" + path
	fc := FileContent{Path: path}
	typ, err := r.RunString(ctx, "cat-file", "-t", obj)
	if err != nil {
		return FileContent{}, err
	}
	if typ != "blob" {
		return FileContent{}, fmt.Errorf("%s is a %s, not a file", path, typ)
	}
	sz, err := r.RunString(ctx, "cat-file", "-s", obj)
	if err != nil {
		return FileContent{}, err
	}
	fc.Size, _ = strconv.ParseInt(sz, 10, 64)
	if fc.Size > MaxFileContent {
		fc.TooLarge = true
		return fc, nil
	}
	out, err := r.Run(ctx, nil, "cat-file", "blob", obj)
	if err != nil {
		return FileContent{}, err
	}
	head := out
	if len(head) > 8000 {
		head = head[:8000]
	}
	if bytes.IndexByte(head, 0) >= 0 {
		fc.Binary = true
		return fc, nil
	}
	fc.Text = string(out)
	return fc, nil
}
