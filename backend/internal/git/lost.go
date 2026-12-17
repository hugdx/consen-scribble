package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
)

// LostObject is an object no branch, tag or reflog references.
type LostObject struct {
	Hash    string `json:"hash"`
	Type    string `json:"type"`    // commit | tag | blob | tree
	Date    int64  `json:"date"`    // commits/tags: committer/tagger unix time, else 0
	Author  string `json:"author"`  // commits: author name; tags: tagger name
	Subject string `json:"subject"` // first line of the message
}

// ObjectPreview is the text of an object, cut at previewCap bytes.
type ObjectPreview struct {
	Text      string `json:"text"`
	Truncated bool   `json:"truncated"`
}

const previewCap = 64 << 10

// LostObjectsCap bounds the list (a var so tests can lower it); fsck is stopped
// once that many dangling objects were seen.
var LostObjectsCap = 10000

// LostObjectsResult is the capped list of dangling objects.
type LostObjectsResult struct {
	Objects   []LostObject `json:"objects"`
	Truncated bool         `json:"truncated"`
}

// LostObjects lists the dangling objects. --no-reflogs is required (a commit
// lost by `reset --hard` is still in the HEAD reflog); --connectivity-only
// keeps it fast on large repositories and still reports dangling objects.
// onLine receives fsck's progress. Order: commits newest first, then tags,
// then blobs and trees in fsck order.
func (r *Runner) LostObjects(ctx context.Context, onLine func(string)) (LostObjectsResult, error) {
	var found []LostObject
	truncated := false
	err := r.StreamLines(ctx, nil, func(line string) error {
		f := strings.Fields(line)
		if len(f) == 3 && f[0] == "dangling" {
			if len(found) >= LostObjectsCap {
				truncated = true
				return ErrStopStream
			}
			found = append(found, LostObject{Hash: f[2], Type: f[1]})
		}
		return nil
	}, onLine, "fsck", "--connectivity-only", "--no-reflogs", "--progress")
	if err != nil {
		return LostObjectsResult{}, err
	}
	var commits, tags, rest []LostObject
	for _, o := range found {
		switch o.Type {
		case "commit":
			commits = append(commits, o)
		case "tag":
			tags = append(tags, o)
		default:
			rest = append(rest, o)
		}
	}
	if ctx.Err() != nil {
		return LostObjectsResult{}, ErrCancelled
	}
	if err := r.fillCommits(ctx, commits); err != nil {
		return LostObjectsResult{}, err
	}
	sort.SliceStable(commits, func(i, j int) bool { return commits[i].Date > commits[j].Date })
	if ctx.Err() != nil {
		return LostObjectsResult{}, ErrCancelled
	}
	if err := r.fillTags(ctx, tags); err != nil {
		return LostObjectsResult{}, err
	}
	res := make([]LostObject, 0, len(found))
	res = append(res, commits...)
	res = append(res, tags...)
	res = append(res, rest...)
	return LostObjectsResult{Objects: res, Truncated: truncated}, nil
}

func hashesInput(l []LostObject) *strings.Reader {
	var b strings.Builder
	for _, o := range l {
		b.WriteString(o.Hash + "\n")
	}
	return strings.NewReader(b.String())
}

// fillCommits sets Date, Author and Subject from one log call.
func (r *Runner) fillCommits(ctx context.Context, l []LostObject) error {
	if len(l) == 0 {
		return nil
	}
	out, err := r.Run(ctx, hashesInput(l), "log", "--no-walk=unsorted", "--no-show-signature", "--stdin", "--format=%H%x00%ct%x00%aN%x00%s")
	if err != nil {
		return cancelled(ctx, err)
	}
	byHash := map[string][]string{}
	for _, line := range strings.Split(string(out), "\n") {
		if f := strings.Split(line, "\x00"); len(f) == 4 {
			byHash[f[0]] = f
		}
	}
	for i := range l {
		if f, ok := byHash[l[i].Hash]; ok {
			l[i].Date, _ = strconv.ParseInt(f[1], 10, 64)
			l[i].Author, l[i].Subject = f[2], f[3]
		}
	}
	return nil
}

// fillTags reads the tagger and the first message line of annotated tags with
// one `cat-file --batch` call (log would peel the tag to its target).
func (r *Runner) fillTags(ctx context.Context, l []LostObject) error {
	if len(l) == 0 {
		return nil
	}
	out, err := r.Run(ctx, hashesInput(l), "cat-file", "--batch")
	if err != nil {
		return cancelled(ctx, err)
	}
	for i := range l {
		nl := bytes.IndexByte(out, '\n')
		if nl < 0 {
			break
		}
		head := strings.Fields(string(out[:nl]))
		out = out[nl+1:]
		if len(head) != 3 || head[1] != "tag" {
			continue // "<hash> missing"
		}
		size, _ := strconv.Atoi(head[2])
		if size > len(out) {
			size = len(out)
		}
		l[i].Date, l[i].Author, l[i].Subject = parseTagObject(string(out[:size]))
		out = out[size:]
		if len(out) > 0 && out[0] == '\n' {
			out = out[1:]
		}
	}
	return nil
}

// parseTagObject reads the tagger line and the message of a raw tag object.
func parseTagObject(raw string) (date int64, author, subject string) {
	head, msg, _ := strings.Cut(raw, "\n\n")
	for _, line := range strings.Split(head, "\n") {
		rest, ok := strings.CutPrefix(line, "tagger ")
		if !ok {
			continue
		}
		lt := strings.LastIndex(rest, " <")
		gt := strings.LastIndex(rest, "> ")
		if lt < 0 || gt < lt {
			break
		}
		author = rest[:lt]
		if f := strings.Fields(rest[gt+2:]); len(f) > 0 {
			date, _ = strconv.ParseInt(f[0], 10, 64)
		}
	}
	for _, line := range strings.Split(msg, "\n") {
		if s := strings.TrimSpace(line); s != "" {
			subject = s
			break
		}
	}
	return
}

// ObjectPreview returns `cat-file -p` of the object, capped at 64 KiB.
func (r *Runner) ObjectPreview(ctx context.Context, hash string) (ObjectPreview, error) {
	if err := checkRev(hash); err != nil {
		return ObjectPreview{}, err
	}
	out, trunc, err := r.runCapped(ctx, previewCap, false, "cat-file", "-p", hash)
	if err != nil {
		return ObjectPreview{}, err
	}
	return ObjectPreview{Text: string(out), Truncated: trunc}, nil
}

func (r *Runner) objectType(ctx context.Context, hash string) (string, error) {
	return r.RunString(ctx, "cat-file", "-t", hash)
}

// RecoverObject gives a lost object a name: kind "branch" (commits only) or
// "tag" (a lightweight tag; any object). HEAD never moves.
func (r *Runner) RecoverObject(ctx context.Context, hash, kind, name string) error {
	if err := checkRev(hash); err != nil {
		return err
	}
	switch kind {
	case "branch":
		if err := r.validateBranchName(ctx, name); err != nil {
			return err
		}
		typ, err := r.objectType(ctx, hash)
		if err != nil {
			return err
		}
		if typ != "commit" {
			return fmt.Errorf("only a commit can become a branch (this is a %s)", typ)
		}
		_, err = r.Run(ctx, nil, "branch", "--", name, hash)
		return err
	case "tag":
		if strings.TrimSpace(name) == "" {
			return errors.New("tag name is empty")
		}
		if _, err := r.Run(ctx, nil, "check-ref-format", "refs/tags/"+name); err != nil {
			return fmt.Errorf("invalid tag name %q", name)
		}
		_, err := r.Run(ctx, nil, "tag", "--", name, hash)
		return err
	}
	return fmt.Errorf("unknown recover kind %q", kind)
}

// SaveLostBlob streams the blob's raw content to dest through a temp file in
// the same directory, so a failure leaves an existing dest intact.
func (r *Runner) SaveLostBlob(ctx context.Context, hash, dest string) error {
	if dest == "" || !filepath.IsAbs(dest) {
		return errors.New("the destination must be an absolute file path")
	}
	if err := checkRev(hash); err != nil {
		return err
	}
	typ, err := r.objectType(ctx, hash)
	if err != nil {
		return err
	}
	if typ != "blob" {
		return fmt.Errorf("not a blob: %s", hash)
	}
	f, err := os.CreateTemp(filepath.Dir(dest), "."+filepath.Base(dest)+".consen-*.tmp")
	if err != nil {
		return err
	}
	err = r.catBlobTo(ctx, hash, f)
	if err == nil && runtime.GOOS != "windows" {
		// CreateTemp makes 0600; keep the mode of the file being replaced.
		mode := os.FileMode(0o644)
		if st, serr := os.Stat(dest); serr == nil {
			mode = st.Mode().Perm()
		}
		err = f.Chmod(mode)
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(f.Name(), dest)
	}
	if err != nil {
		_ = os.Remove(f.Name())
	}
	return err
}

func (r *Runner) catBlobTo(ctx context.Context, hash string, f *os.File) error {
	args := []string{"cat-file", "blob", hash}
	cmd, ent, err := r.command(ctx, args)
	if err != nil {
		return err
	}
	defer ent.release()
	var stderr bytes.Buffer
	cmd.Stdout = f
	cmd.Stderr = &stderr
	if err := startCmd(cmd, ent); err != nil {
		return cancelled(ctx, err)
	}
	if err := cmd.Wait(); err != nil {
		if ent.wasKilled() || ctx.Err() != nil {
			return ErrCancelled
		}
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return &Error{Args: args, ExitCode: ee.ExitCode(), Stderr: stderr.String()}
		}
		return err
	}
	return nil
}
