package git

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// Operations behind the File tree context menu (Git Extensions'
// RevisionFileTreeControl): blame, reset a path to a revision, save a blob
// and archive.

// BlameLine is one line of a blamed file.
type BlameLine struct {
	Hash string `json:"hash"`
	Text string `json:"text"`
}

// BlameCommit is the metadata of a commit that appears in a blame.
type BlameCommit struct {
	Hash        string `json:"hash"`
	Author      string `json:"author"`
	AuthorEmail string `json:"authorEmail"`
	AuthorTime  int64  `json:"authorTime"`
	Summary     string `json:"summary"`
	Filename    string `json:"filename"` // path in that commit (differs after renames)
	// Previous / PreviousFilename identify the parent version of the blamed
	// lines (porcelain "previous"); empty for root commits.
	Previous         string `json:"previous"`
	PreviousFilename string `json:"previousFilename"`
}

// Blame is `git blame` of one file at a revision.
type Blame struct {
	Path     string                 `json:"path"`
	Binary   bool                   `json:"binary"`
	TooLarge bool                   `json:"tooLarge"`
	Lines    []BlameLine            `json:"lines"`
	Commits  map[string]BlameCommit `json:"commits"`
}

// checkPath rejects empty paths and paths git could take for an option.
func checkPath(path string) error {
	if path == "" {
		return fmt.Errorf("empty path")
	}
	if strings.HasPrefix(path, "-") {
		return fmt.Errorf("invalid path %q", path)
	}
	return nil
}

// BlameOptions tunes `git blame`.
type BlameOptions struct {
	IgnoreWhitespace bool `json:"ignoreWhitespace"` // -w
	DetectMoves      int  `json:"detectMoves"`      // 0 none, 1 -M, 2 -C, 3 -C -C -C
}

func (o BlameOptions) args() ([]string, error) {
	var a []string
	if o.IgnoreWhitespace {
		a = append(a, "-w")
	}
	switch o.DetectMoves {
	case 0:
	case 1:
		a = append(a, "-M")
	case 2:
		a = append(a, "-C")
	case 3:
		a = append(a, "-C", "-C", "-C")
	default:
		return nil, fmt.Errorf("invalid detectMoves %d (want 0..3)", o.DetectMoves)
	}
	return a, nil
}

// Blame is BlameWith with default options.
func (r *Runner) Blame(ctx context.Context, rev, path string) (Blame, error) {
	return r.BlameWith(ctx, rev, path, BlameOptions{})
}

// BlameWith returns the line-by-line blame of path at rev, or of the working
// tree file when rev is "" (uncommitted lines get the all-zero hash).
func (r *Runner) BlameWith(ctx context.Context, rev, path string, o BlameOptions) (Blame, error) {
	oargs, err := o.args()
	if err != nil {
		return Blame{}, err
	}
	if rev == "" {
		return r.blameWorktree(ctx, path, oargs)
	}
	if err := checkRev(rev); err != nil {
		return Blame{}, err
	}
	if err := checkPath(path); err != nil {
		return Blame{}, err
	}
	b := Blame{Path: path, Lines: []BlameLine{}, Commits: map[string]BlameCommit{}}
	obj := rev + ":" + path
	sz, err := r.RunString(ctx, "cat-file", "-s", obj)
	if err != nil {
		return Blame{}, err
	}
	if n, _ := strconv.ParseInt(sz, 10, 64); n > MaxFileContent {
		b.TooLarge = true
		return b, nil
	}
	head, err := r.Run(ctx, nil, "cat-file", "blob", obj)
	if err != nil {
		return Blame{}, err
	}
	if len(head) > 8000 {
		head = head[:8000]
	}
	if bytes.IndexByte(head, 0) >= 0 {
		b.Binary = true
		return b, nil
	}
	args := append(append([]string{"--literal-pathspecs", "blame", "--porcelain"}, oargs...), rev, "--", path)
	out, err := r.Run(ctx, nil, args...)
	if err != nil {
		return Blame{}, err
	}
	parseBlamePorcelain(out, &b)
	return b, nil
}

func (r *Runner) blameWorktree(ctx context.Context, path string, oargs []string) (Blame, error) {
	if err := checkPath(path); err != nil {
		return Blame{}, err
	}
	b := Blame{Path: path, Lines: []BlameLine{}, Commits: map[string]BlameCommit{}}
	full, err := r.worktreeFile(path)
	if err != nil {
		return Blame{}, err
	}
	// Lstat: a symlink's content for git is its target path, never the
	// target's bytes (which may be outside the repository).
	st, err := os.Lstat(full)
	if err != nil {
		return Blame{}, err
	}
	if st.Mode()&os.ModeSymlink != 0 {
		b.Binary = true
		return b, nil
	}
	if st.Size() > MaxFileContent {
		b.TooLarge = true
		return b, nil
	}
	data, err := os.ReadFile(full)
	if err != nil {
		return Blame{}, err
	}
	if bytes.IndexByte(data[:min(len(data), 8000)], 0) >= 0 {
		b.Binary = true
		return b, nil
	}
	args := append(append([]string{"--literal-pathspecs", "blame", "--porcelain"}, oargs...), "--", path)
	out, err := r.Run(ctx, nil, args...)
	if err != nil {
		return Blame{}, err
	}
	parseBlamePorcelain(out, &b)
	return b, nil
}

// parseBlamePorcelain parses `git blame --porcelain`: every line starts with
// "<hash> <orig-line> <final-line> [<group-size>]", followed (the first time a
// commit appears) by "key value" headers, then the content prefixed by a TAB.
func parseBlamePorcelain(out []byte, b *Blame) {
	sc := bufio.NewScanner(bytes.NewReader(out))
	sc.Buffer(make([]byte, 64*1024), MaxFileContent+1024)
	var cur string
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "\t") {
			b.Lines = append(b.Lines, BlameLine{Hash: cur, Text: line[1:]})
			continue
		}
		key, val, _ := strings.Cut(line, " ")
		if len(key) == 40 || len(key) == 64 { // a new line group header (SHA-1 or SHA-256)
			if _, err := strconv.ParseUint(key[:8], 16, 64); err == nil {
				cur = key
				if _, ok := b.Commits[cur]; !ok {
					b.Commits[cur] = BlameCommit{Hash: cur}
				}
				continue
			}
		}
		c := b.Commits[cur]
		switch key {
		case "author":
			c.Author = val
		case "author-mail":
			c.AuthorEmail = strings.TrimSuffix(strings.TrimPrefix(val, "<"), ">")
		case "author-time":
			c.AuthorTime, _ = strconv.ParseInt(val, 10, 64)
		case "summary":
			c.Summary = val
		case "filename":
			c.Filename = unquote(val)
		case "previous":
			var name string
			c.Previous, name, _ = strings.Cut(val, " ")
			c.PreviousFilename = unquote(name)
		default:
			continue
		}
		b.Commits[cur] = c
	}
}

// CheckoutPathFromRevision overwrites path (a file or a directory) in the
// index and working tree with its content at rev: `git checkout rev -- path`.
func (r *Runner) CheckoutPathFromRevision(ctx context.Context, rev, path string) error {
	if err := checkRev(rev); err != nil {
		return err
	}
	if err := checkPath(path); err != nil {
		return err
	}
	_, err := r.Run(ctx, nil, "--literal-pathspecs", "checkout", rev, "--", path)
	return err
}

// SaveBlob writes path at rev to dest, applying the smudge filters and
// end-of-line conversion a checkout would apply (so LFS files are real files).
func (r *Runner) SaveBlob(ctx context.Context, rev, path, dest string) error {
	if err := checkRev(rev); err != nil {
		return err
	}
	if err := checkPath(path); err != nil {
		return err
	}
	out, err := r.Run(ctx, nil, "cat-file", "--filters", rev+":"+path)
	if err != nil {
		return err
	}
	return os.WriteFile(dest, out, 0o644)
}

// ArchiveOptions configures `git archive`.
type ArchiveOptions struct {
	Revision string `json:"revision"`
	Path     string `json:"path"`   // optional: restrict the archive to this file or directory
	Format   string `json:"format"` // zip, tar, tar.gz
	Output   string `json:"output"` // destination file
	Prefix   string `json:"prefix"` // --prefix=<Prefix>; "" = none
}

// Archive writes an archive of the tree at Revision (optionally one path of it).
func (r *Runner) Archive(ctx context.Context, o ArchiveOptions) error {
	if err := checkRev(o.Revision); err != nil {
		return err
	}
	switch o.Format {
	case "zip", "tar", "tar.gz", "tgz":
	default:
		return fmt.Errorf("unknown archive format %q", o.Format)
	}
	if o.Output == "" {
		return fmt.Errorf("no output file")
	}
	args := []string{"--literal-pathspecs", "archive", "--format=" + o.Format}
	if o.Prefix != "" {
		args = append(args, "--prefix="+o.Prefix)
	}
	args = append(args, "-o", o.Output, o.Revision)
	if o.Path != "" {
		if err := checkPath(o.Path); err != nil {
			return err
		}
		args = append(args, "--", o.Path)
	}
	_, err := r.Run(ctx, nil, args...)
	return err
}
