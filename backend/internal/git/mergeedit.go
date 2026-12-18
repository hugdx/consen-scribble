package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"
)

// MergeMarkerSize is the conflict marker length used for `git merge-file`.
// Git's own 7 character markers in file content stay content.
const MergeMarkerSize = 31

// MergeChunk is a run of merged text, or one conflict. Every field is the
// exact text including line endings.
type MergeChunk struct {
	Conflict bool   `json:"conflict"`
	Text     string `json:"text"`  // merged text (Conflict == false)
	Local    string `json:"local"` // Conflict == true
	Base     string `json:"base"`
	Remote   string `json:"remote"`
}

// MergeDocument is a conflicted file read from its three stages.
type MergeDocument struct {
	Path       string       `json:"path"`
	Supported  bool         `json:"supported"`
	Reason     string       `json:"reason"` // "" when supported
	Chunks     []MergeChunk `json:"chunks"` // never nil
	Conflicts  int          `json:"conflicts"`
	NoBase     bool         `json:"noBase"`
	Executable bool         `json:"executable"` // local stage mode 100755
}

const (
	reasonSubmodule = "The conflict is in a submodule."
	reasonDeleted   = "The file was deleted on one side."
	reasonSymlink   = "The file is a symbolic link."
	reasonBinary    = "The file is binary."
	reasonLarge     = "The file is larger than 4 MiB."
	reasonNotUTF8   = "The file is not UTF-8 text."
	reasonMarkers   = "The file contains lines that look like conflict markers."
)

// markerKind reports whether line (without its line ending) is a conflict
// marker of the given size: '<' '|' '>' followed by end or a space, '=' alone.
func markerKind(line string, size int) (byte, bool) {
	if len(line) < size {
		return 0, false
	}
	c := line[0]
	if c != '<' && c != '|' && c != '=' && c != '>' {
		return 0, false
	}
	for i := 1; i < size; i++ {
		if line[i] != c {
			return 0, false
		}
	}
	if len(line) == size {
		return c, true
	}
	if c != '=' && line[size] == ' ' {
		return c, true
	}
	return 0, false
}

func splitLines(s string) []string {
	var lines []string
	for len(s) > 0 {
		i := strings.IndexByte(s, '\n')
		if i < 0 {
			lines = append(lines, s)
			break
		}
		lines = append(lines, s[:i+1])
		s = s[i+1:]
	}
	return lines
}

func trimEOL(line string) string {
	line = strings.TrimSuffix(line, "\n")
	return strings.TrimSuffix(line, "\r")
}

// ParseMergeOutput splits the output of `git merge-file --diff3` (markers of
// markerSize characters) into chunks. Marker lines are dropped with their line
// ending and content lines are kept verbatim.
func ParseMergeOutput(text string, markerSize int) ([]MergeChunk, error) {
	chunks := []MergeChunk{}
	var merged strings.Builder
	flush := func() {
		if merged.Len() > 0 {
			chunks = append(chunks, MergeChunk{Text: merged.String()})
			merged.Reset()
		}
	}
	// state: 0 merged text, 1 local, 2 base, 3 remote
	state, openLine := 0, 0
	var cur MergeChunk
	for i, line := range splitLines(text) {
		n := i + 1
		kind, isMarker := markerKind(trimEOL(line), markerSize)
		if !isMarker {
			switch state {
			case 0:
				merged.WriteString(line)
			case 1:
				cur.Local += line
			case 2:
				cur.Base += line
			case 3:
				cur.Remote += line
			}
			continue
		}
		switch {
		case kind == '<' && state == 0:
			flush()
			cur, state, openLine = MergeChunk{Conflict: true}, 1, n
		case kind == '|' && state == 1:
			state = 2
		case kind == '=' && state == 2:
			state = 3
		case kind == '>' && state == 3:
			chunks = append(chunks, cur)
			state = 0
		default:
			return nil, fmt.Errorf("unexpected conflict marker at line %d", n)
		}
	}
	if state != 0 {
		return nil, fmt.Errorf("unterminated conflict at line %d", openLine)
	}
	flush()
	return chunks, nil
}

func hasMarkerLine(s string, size int) bool {
	for _, l := range splitLines(s) {
		if _, ok := markerKind(trimEOL(l), size); ok {
			return true
		}
	}
	return false
}

// stageSize is the raw size of a stage's blob.
func (r *Runner) stageSize(ctx context.Context, stage, path string) (int64, error) {
	out, err := r.Run(ctx, nil, "cat-file", "-s", ":"+stage+":"+path)
	if err != nil {
		return 0, err
	}
	return strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64)
}

// MergeDocument reads the three stages of a conflicted path (through the
// working-tree filters), merges them with `git merge-file --diff3` and returns
// the chunks. Cases the editor does not handle return Supported == false with
// a Reason.
func (r *Runner) MergeDocument(ctx context.Context, path string) (MergeDocument, error) {
	doc := MergeDocument{Path: path, Chunks: []MergeChunk{}}
	if err := checkPath(path); err != nil {
		return doc, err
	}
	conflicts, err := r.Conflicts(ctx)
	if err != nil {
		return doc, err
	}
	var c *Conflict
	for i := range conflicts {
		if conflicts[i].Path == path {
			c = &conflicts[i]
		}
	}
	if c == nil {
		return doc, fmt.Errorf("%s has no merge conflict", path)
	}
	doc.NoBase = !c.Base.Exists
	doc.Executable = c.Local.Mode == "100755"
	unsupported := func(reason string) (MergeDocument, error) {
		doc.Reason = reason
		return doc, nil
	}

	sides := []ConflictSide{c.Local, c.Base, c.Remote}
	if c.Submodule {
		return unsupported(reasonSubmodule)
	}
	if !c.Local.Exists || !c.Remote.Exists {
		return unsupported(reasonDeleted)
	}
	for _, s := range sides {
		if s.Mode == "120000" {
			return unsupported(reasonSymlink)
		}
	}
	// Sizes first, so a huge blob is never read.
	stages := []string{"2", "1", "3"}
	for i, s := range sides {
		if !s.Exists {
			continue
		}
		n, err := r.stageSize(ctx, stages[i], path)
		if err != nil {
			return doc, err
		}
		if n > MaxFileContent {
			return unsupported(reasonLarge)
		}
	}
	texts := make([][]byte, 3)
	for i, s := range sides {
		if !s.Exists {
			continue // add/add: the base is an empty file
		}
		out, err := r.Run(ctx, nil, "cat-file", "--filters", ":"+stages[i]+":"+path)
		if err != nil {
			return doc, err
		}
		texts[i] = out
	}
	for _, b := range texts {
		head := b
		if len(head) > 8000 {
			head = head[:8000]
		}
		if bytes.IndexByte(head, 0) >= 0 {
			return unsupported(reasonBinary)
		}
	}
	for _, b := range texts { // a smudge filter can grow a blob
		if len(b) > MaxFileContent {
			return unsupported(reasonLarge)
		}
	}
	for _, b := range texts {
		if !utf8.Valid(b) {
			return unsupported(reasonNotUTF8)
		}
	}
	for _, b := range texts {
		if hasMarkerLine(string(b), MergeMarkerSize) {
			return unsupported(reasonMarkers)
		}
	}

	out, err := r.mergeFile(ctx, texts[0], texts[1], texts[2])
	if err != nil {
		return doc, err
	}
	chunks, err := ParseMergeOutput(string(out), MergeMarkerSize)
	if err != nil {
		return unsupported(reasonMarkers)
	}
	// merge-file adds a "\n" to a side that has no final newline when it ends
	// a conflict; take it off again so choosing that side round-trips.
	if n := len(chunks); n > 0 && chunks[n-1].Conflict {
		last := &chunks[n-1]
		fix := func(side *string, src []byte) {
			if len(src) == 0 || src[len(src)-1] == '\n' {
				return
			}
			// git appends "\r\n" to a CRLF side, "\n" to any other.
			if strings.HasSuffix(*side, "\r\n") && src[len(src)-1] != '\r' {
				*side = strings.TrimSuffix(*side, "\r\n")
			} else {
				*side = strings.TrimSuffix(*side, "\n")
			}
		}
		fix(&last.Local, texts[0])
		fix(&last.Base, texts[1])
		fix(&last.Remote, texts[2])
	}
	for _, ch := range chunks {
		if ch.Conflict {
			doc.Conflicts++
		}
	}
	doc.Supported = true
	doc.Chunks = chunks
	return doc, nil
}

// mergeFile runs `git merge-file -p --diff3` on three texts held in a private
// temporary directory.
func (r *Runner) mergeFile(ctx context.Context, local, base, remote []byte) ([]byte, error) {
	dir, err := os.MkdirTemp("", "consen-merge-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	names := []string{"local", "base", "remote"}
	for i, b := range [][]byte{local, base, remote} {
		names[i] = filepath.Join(dir, names[i])
		if err := os.WriteFile(names[i], b, 0o600); err != nil {
			return nil, err
		}
	}
	args := []string{"merge-file", "-p", "--diff3", "--marker-size=" + strconv.Itoa(MergeMarkerSize),
		"-L", "local", "-L", "base", "-L", "remote"}
	out, err := r.Run(ctx, nil, append(args, names...)...)
	if err != nil {
		var ge *Error
		if !errors.As(err, &ge) || ge.ExitCode < 1 || ge.ExitCode > 127 || len(out) == 0 {
			return nil, err
		}
	}
	return out, nil
}

// errFolderMissing is worktreeFile's error when the file's folder is gone.
var errFolderMissing = errors.New("folder does not exist")

// repoFile resolves a repository path to a file below the repository,
// refusing paths that leave it, also through a symbolic link folder.
func (r *Runner) repoFile(path string) (string, error) {
	full, err := r.worktreeFile(path)
	if errors.Is(err, errFolderMissing) {
		return "", fmt.Errorf("the folder of %s no longer exists; the result was not saved", path)
	}
	return full, err
}

// worktreeFile is repoFile with errFolderMissing when the folder is gone.
// The last component is not resolved: a symlink there is the file itself.
func (r *Runner) worktreeFile(path string) (string, error) {
	if err := checkPath(path); err != nil {
		return "", err
	}
	if filepath.IsAbs(path) || strings.HasPrefix(path, "/") || filepath.VolumeName(path) != "" {
		return "", fmt.Errorf("not a repository path: %s", path)
	}
	full := filepath.Join(r.Dir, filepath.FromSlash(path))
	if back, err := filepath.Rel(r.Dir, full); err != nil || back == ".." || strings.HasPrefix(back, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("path is outside the repository: %s", path)
	}
	root, err := filepath.EvalSymlinks(r.Dir)
	if err != nil {
		return "", err
	}
	dir, err := filepath.EvalSymlinks(filepath.Dir(full))
	if errors.Is(err, os.ErrNotExist) {
		return "", errFolderMissing
	}
	if err != nil {
		return "", err
	}
	if back, err := filepath.Rel(root, dir); err != nil || back == ".." || strings.HasPrefix(back, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("path is outside the repository: %s", path)
	}
	return full, nil
}

// SaveMergeResult writes text as the working file of a conflicted path
// (atomically, in the same folder) and, with markResolved, stages it. The path
// must still be unmerged.
func (r *Runner) SaveMergeResult(ctx context.Context, path, text string, markResolved bool) error {
	full, err := r.repoFile(path)
	if err != nil {
		return err
	}
	conflicts, err := r.Conflicts(ctx)
	if err != nil {
		return err
	}
	var c *Conflict
	for i := range conflicts {
		if conflicts[i].Path == path {
			c = &conflicts[i]
		}
	}
	if c == nil {
		return fmt.Errorf("%s is no longer in conflict; the result was not saved", path)
	}
	mode := os.FileMode(0o644)
	if c.Local.Mode == "100755" {
		mode = 0o755
	}
	if st, err := os.Lstat(full); err == nil {
		if st.IsDir() {
			return fmt.Errorf("%s is a directory", path)
		}
		if st.Mode().IsRegular() {
			if st.Mode().Perm()&0o200 == 0 {
				return fmt.Errorf("the file is read-only: %s; the result was not saved", path)
			}
			mode = st.Mode().Perm()
		}
	}
	tmp, err := os.CreateTemp(filepath.Dir(full), ".consen-merge-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	_, werr := tmp.WriteString(text)
	if werr == nil {
		werr = tmp.Sync()
	}
	if cerr := tmp.Close(); werr == nil {
		werr = cerr
	}
	if werr == nil {
		werr = os.Chmod(name, mode)
	}
	if werr == nil {
		werr = os.Rename(name, full)
	}
	if werr != nil {
		os.Remove(name)
		return werr
	}
	if markResolved {
		return r.MarkResolved(ctx, []string{path})
	}
	return nil
}
