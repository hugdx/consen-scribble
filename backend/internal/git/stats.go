package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// AuthorCount is the number of commits by one author (mailmap applied).
type AuthorCount struct {
	Name    string `json:"name"`
	Email   string `json:"email"`
	Commits int    `json:"commits"`
}

// revArgs selects the commits to read: every branch, remote branch and tag
// (not stash, notes or bisect refs), or HEAD. A revision is always passed,
// because shortlog without one reads stdin.
func revArgs(all bool) []string {
	if all {
		return []string{"--branches", "--remotes", "--tags"}
	}
	return []string{"HEAD"}
}

// AuthorStats counts commits per author, most first.
func (r *Runner) AuthorStats(ctx context.Context, all, noMerges bool) ([]AuthorCount, error) {
	if !all && !r.hasHead(ctx) {
		return []AuthorCount{}, nil
	}
	args := []string{"shortlog", "-sne"}
	if noMerges {
		args = append(args, "--no-merges")
	}
	args = append(args, revArgs(all)...)
	args = append(args, "--")
	out, err := r.Run(ctx, nil, args...)
	if err != nil {
		return []AuthorCount{}, cancelled(ctx, err)
	}
	res := []AuthorCount{}
	for _, line := range strings.Split(string(out), "\n") {
		cnt, who, ok := strings.Cut(strings.TrimSpace(line), "\t")
		if !ok {
			continue
		}
		n, err := strconv.Atoi(strings.TrimSpace(cnt))
		if err != nil {
			continue
		}
		name, email := who, ""
		if i := strings.LastIndex(who, " <"); i >= 0 && strings.HasSuffix(who, ">") {
			name, email = who[:i], who[i+2:len(who)-1]
		} else if strings.HasPrefix(who, "<") && strings.HasSuffix(who, ">") {
			name, email = "", who[1:len(who)-1]
		}
		res = append(res, AuthorCount{Name: name, Email: email, Commits: n})
	}
	sort.SliceStable(res, func(i, j int) bool { return res[i].Commits > res[j].Commits })
	return res, nil
}

// LinesOptions filters LinesByLanguage.
type LinesOptions struct {
	Extensions []string `json:"extensions"`
	IgnoreDirs []string `json:"ignoreDirs"`
}

// LanguageLines is the line count of one language.
type LanguageLines struct {
	Language  string `json:"language"`
	Files     int    `json:"files"`
	Lines     int64  `json:"lines"`
	TestLines int64  `json:"testLines"`
}

var languageTable = map[string]string{
	".go": "Go", ".c": "C", ".h": "C",
	".cc": "C++", ".cpp": "C++", ".cxx": "C++", ".hpp": "C++", ".hh": "C++",
	".cs": "C#", ".java": "Java", ".kt": "Kotlin", ".kts": "Kotlin", ".swift": "Swift",
	".m": "Objective-C", ".mm": "Objective-C",
	".rs": "Rust", ".py": "Python", ".rb": "Ruby", ".php": "PHP",
	".js": "JavaScript", ".mjs": "JavaScript", ".cjs": "JavaScript", ".jsx": "JavaScript",
	".ts": "TypeScript", ".tsx": "TypeScript", ".dart": "Dart", ".scala": "Scala",
	".sh": "Shell", ".bash": "Shell", ".ps1": "PowerShell", ".sql": "SQL",
	".html": "HTML", ".htm": "HTML", ".css": "CSS", ".scss": "CSS", ".less": "CSS",
	".vue": "Vue", ".svelte": "Svelte", ".lua": "Lua", ".r": "R",
	".pl": "Perl", ".pm": "Perl", ".hs": "Haskell", ".ex": "Elixir", ".exs": "Elixir",
	".erl": "Erlang", ".fs": "F#", ".vb": "Visual Basic",
}

// LanguageForExtension maps a lower-case extension with its dot to a language
// name; "" when unknown.
func LanguageForExtension(ext string) string { return languageTable[ext] }

const (
	maxCountedFile = 4 << 20
	binarySniff    = 8000
)

// countLines returns the line count of data, or -1 for binary content.
func countLines(data []byte) int64 {
	head := data
	if len(head) > binarySniff {
		head = head[:binarySniff]
	}
	if bytes.IndexByte(head, 0) >= 0 {
		return -1
	}
	n := int64(bytes.Count(data, []byte{'\n'}))
	if len(data) > 0 && data[len(data)-1] != '\n' {
		n++
	}
	return n
}

// LinesByLanguage counts lines of tracked working-tree files per language.
func (r *Runner) LinesByLanguage(ctx context.Context, o LinesOptions) ([]LanguageLines, error) {
	out, err := r.Run(ctx, nil, "ls-files", "-s", "-z")
	if err != nil {
		return []LanguageLines{}, cancelled(ctx, err)
	}
	wanted := map[string]bool{}
	for _, e := range o.Extensions {
		e = strings.ToLower(strings.TrimSpace(e))
		if e == "" {
			continue
		}
		if !strings.HasPrefix(e, ".") {
			e = "." + e
		}
		wanted[e] = true
	}
	ignore := map[string]bool{}
	for _, d := range o.IgnoreDirs {
		if d = strings.Trim(strings.TrimSpace(d), "/"); d != "" {
			ignore[d] = true
		}
	}
	byLang := map[string]*LanguageLines{}
	seen := map[string]bool{} // unmerged paths are listed once per stage
	for _, rec := range strings.Split(string(out), "\x00") {
		meta, path, ok := strings.Cut(rec, "\t")
		if !ok {
			continue
		}
		if mode, _, _ := strings.Cut(meta, " "); mode == "160000" || mode == "120000" {
			continue
		}
		if seen[path] {
			continue
		}
		seen[path] = true
		skip := false
		for _, seg := range strings.Split(path, "/") {
			if ignore[seg] {
				skip = true
				break
			}
		}
		if skip {
			continue
		}
		ext := strings.ToLower(filepath.Ext(path))
		lang := LanguageForExtension(ext)
		if len(wanted) > 0 {
			if !wanted[ext] {
				continue
			}
			if lang == "" {
				lang = ext
			}
		} else if lang == "" {
			continue
		}
		if ctx.Err() != nil {
			return []LanguageLines{}, ErrCancelled
		}
		full := filepath.Join(r.Dir, filepath.FromSlash(path))
		fi, err := os.Lstat(full)
		if err != nil || !fi.Mode().IsRegular() || fi.Size() > maxCountedFile {
			continue
		}
		data, err := os.ReadFile(full)
		if err != nil {
			continue
		}
		n := countLines(data)
		if n < 0 {
			continue
		}
		l := byLang[lang]
		if l == nil {
			l = &LanguageLines{Language: lang}
			byLang[lang] = l
		}
		l.Files++
		l.Lines += n
		if strings.Contains(strings.ToLower(path), "test") {
			l.TestLines += n
		}
	}
	res := make([]LanguageLines, 0, len(byLang))
	for _, l := range byLang {
		res = append(res, *l)
	}
	sort.Slice(res, func(i, j int) bool {
		if res[i].Lines != res[j].Lines {
			return res[i].Lines > res[j].Lines
		}
		return res[i].Language < res[j].Language
	})
	return res, nil
}

// ImpactOptions selects what Impact reads.
type ImpactOptions struct {
	Bucket string `json:"bucket"` // "week" | "month"
	All    bool   `json:"all"`    // all branches, remotes and tags instead of HEAD
	Since  string `json:"since"`  // passed as --since=<v>; "" = none
}

// ImpactPoint is one author's activity in one bucket (index into Buckets).
type ImpactPoint struct {
	Bucket  int   `json:"bucket"` // index into ImpactData.Buckets
	Commits int   `json:"commits"`
	Added   int64 `json:"added"`
	Deleted int64 `json:"deleted"`
}

// ImpactAuthor is one author's totals and per-bucket points.
type ImpactAuthor struct {
	Name    string        `json:"name"`
	Email   string        `json:"email"`
	Commits int           `json:"commits"`
	Added   int64         `json:"added"`
	Deleted int64         `json:"deleted"`
	Points  []ImpactPoint `json:"points"`
}

// ImpactData is the result of Impact.
type ImpactData struct {
	Buckets   []int64        `json:"buckets"`
	Authors   []ImpactAuthor `json:"authors"`
	Commits   int            `json:"commits"`
	Truncated bool           `json:"truncated"`
}

// ImpactCommitCap is the most commits Impact reads.
const ImpactCommitCap = 200000

func bucketStart(t time.Time, month bool) time.Time {
	t = t.UTC()
	if month {
		return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
	}
	back := (int(t.Weekday()) + 6) % 7 // Monday = 0
	return time.Date(t.Year(), t.Month(), t.Day()-back, 0, 0, 0, 0, time.UTC)
}

type impactCell struct {
	commits        int
	added, deleted int64
}

type impactAcc struct {
	name, email string
	cells       map[int64]*impactCell // key: bucket start (unix)
}

// Impact aggregates commits and changed lines per author per week or month
// (UTC). Merge commits are excluded. Cancellable.
func (r *Runner) Impact(ctx context.Context, o ImpactOptions, onLine func(string)) (ImpactData, error) {
	res := ImpactData{Buckets: []int64{}, Authors: []ImpactAuthor{}}
	if o.Bucket != "week" && o.Bucket != "month" {
		return res, fmt.Errorf("invalid bucket %q", o.Bucket)
	}
	month := o.Bucket == "month"
	if ctx.Err() != nil {
		return res, ErrCancelled
	}
	if !o.All && !r.hasHead(ctx) {
		if ctx.Err() != nil { // hasHead reports false for a cancelled run
			return res, ErrCancelled
		}
		return res, nil
	}
	if ctx.Err() != nil {
		return res, ErrCancelled
	}
	args := []string{"log", "--no-merges", "--numstat", "--no-show-signature", "--format=%x1e%H%x00%at%x00%aN%x00%aE"}
	if o.Since != "" {
		args = append(args, "--since="+o.Since)
	}
	args = append(args, revArgs(o.All)...)
	args = append(args, "--")

	authors := map[string]*impactAcc{}
	var cur *impactCell

	var minB, maxB int64
	count := 0
	err := r.StreamLines(ctx, nil, func(line string) error {
		if strings.HasPrefix(line, "\x1e") {
			if count >= ImpactCommitCap {
				res.Truncated = true
				return ErrStopStream
			}
			f := strings.Split(line[1:], "\x00")
			if len(f) != 4 {
				cur = nil
				return nil
			}
			at, _ := strconv.ParseInt(f[1], 10, 64)
			b := bucketStart(time.Unix(at, 0), month).Unix()
			key := f[2] + "\x00" + f[3]
			a := authors[key]
			if a == nil {
				a = &impactAcc{name: f[2], email: f[3], cells: map[int64]*impactCell{}}
				authors[key] = a
			}
			cur = a.cells[b]
			if cur == nil {
				cur = &impactCell{}
				a.cells[b] = cur
			}
			cur.commits++
			if count == 0 || b < minB {
				minB = b
			}
			if count == 0 || b > maxB {
				maxB = b
			}
			count++
			if count%1000 == 0 && onLine != nil {
				onLine(fmt.Sprintf("Read %d commits", count))
			}
			return nil
		}
		if cur == nil {
			return nil
		}
		f := strings.SplitN(line, "\t", 3)
		if len(f) != 3 {
			return nil
		}
		add, _ := strconv.ParseInt(f[0], 10, 64) // "-" (binary) -> 0
		del, _ := strconv.ParseInt(f[1], 10, 64)
		cur.added += add
		cur.deleted += del

		return nil
	}, nil, args...)
	if err != nil {
		return ImpactData{Buckets: []int64{}, Authors: []ImpactAuthor{}}, err
	}
	if count == 0 {
		return res, nil
	}
	res.Commits = count

	index := map[int64]int{}
	for t := time.Unix(minB, 0).UTC(); t.Unix() <= maxB; {
		index[t.Unix()] = len(res.Buckets)
		res.Buckets = append(res.Buckets, t.Unix())
		if month {
			t = t.AddDate(0, 1, 0)
		} else {
			t = t.AddDate(0, 0, 7)
		}
	}
	for _, a := range authors {
		ia := ImpactAuthor{Name: a.name, Email: a.email, Points: []ImpactPoint{}}
		for b, c := range a.cells {
			ia.Commits += c.commits
			ia.Added += c.added
			ia.Deleted += c.deleted
			ia.Points = append(ia.Points, ImpactPoint{Bucket: index[b], Commits: c.commits, Added: c.added, Deleted: c.deleted})
		}
		sort.Slice(ia.Points, func(i, j int) bool { return ia.Points[i].Bucket < ia.Points[j].Bucket })
		res.Authors = append(res.Authors, ia)
	}
	sort.Slice(res.Authors, func(i, j int) bool {
		a, b := res.Authors[i], res.Authors[j]
		if a.Commits != b.Commits {
			return a.Commits > b.Commits
		}
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		return a.Email < b.Email
	})
	return res, nil
}

// ReleaseLine is one commit of the release notes.
type ReleaseLine struct {
	Hash      string `json:"hash"`
	ShortHash string `json:"shortHash"`
	Author    string `json:"author"`
	Date      int64  `json:"date"`
	Subject   string `json:"subject"`
	Body      string `json:"body"`
}

// ReleaseNotesResult is the commit list between two revisions.
type ReleaseNotesResult struct {
	Lines     []ReleaseLine `json:"lines"`
	Truncated bool          `json:"truncated"`
}

// ReleaseNotesCap is the most commits ReleaseNotes returns.
const ReleaseNotesCap = 5000

// ReleaseNotes lists the commits in from..to, newest first. from "" means all
// history reachable from to; to "" means HEAD.
func (r *Runner) ReleaseNotes(ctx context.Context, from, to string, noMerges bool) (ReleaseNotesResult, error) {
	res := ReleaseNotesResult{Lines: []ReleaseLine{}}
	if from != "" {
		if err := checkRev(from); err != nil {
			return res, err
		}
	}
	if to == "" {
		to = "HEAD"
	} else if err := checkRev(to); err != nil {
		return res, err
	}
	if to == "HEAD" && !r.hasHead(ctx) {
		return res, nil
	}
	rng := to
	if from != "" {
		rng = from + ".." + to
	}
	args := []string{"log", "--no-show-signature", "--format=%H%x00%h%x00%aN%x00%at%x00%s%x00%b%x1e"}
	if noMerges {
		args = append(args, "--no-merges")
	}
	args = append(args, "-n", strconv.Itoa(ReleaseNotesCap+1), rng, "--")
	out, err := r.Run(ctx, nil, args...)
	if err != nil {
		return res, cancelled(ctx, err)
	}
	for _, rec := range strings.Split(string(out), "\x1e") {
		rec = strings.TrimLeft(rec, "\n")
		f := strings.SplitN(rec, "\x00", 6)
		if len(f) != 6 {
			continue
		}
		if len(res.Lines) == ReleaseNotesCap {
			res.Truncated = true
			break
		}
		at, _ := strconv.ParseInt(f[3], 10, 64)
		res.Lines = append(res.Lines, ReleaseLine{Hash: f[0], ShortHash: f[1], Author: f[2], Date: at, Subject: f[4], Body: strings.TrimSpace(f[5])})
	}
	return res, nil
}

// LatestTag returns the nearest tag reachable from HEAD, or "" when there is none.
func (r *Runner) LatestTag(ctx context.Context) (string, error) {
	// An unborn branch has no commits to describe; describe would fail with
	// "Not a valid object name HEAD" even when tags exist.
	if !r.hasHead(ctx) {
		if ctx.Err() != nil {
			return "", ErrCancelled
		}
		if _, err := r.RunString(ctx, "symbolic-ref", "-q", "HEAD"); err == nil {
			return "", nil
		}
	}
	out, err := r.RunString(ctx, "describe", "--tags", "--abbrev=0", "HEAD")
	if err != nil {
		var ge *Error
		if errors.As(err, &ge) && ge.ExitCode == 128 && ctx.Err() == nil &&
			(strings.Contains(ge.Stderr, "No names found") || strings.Contains(ge.Stderr, "No tags can describe")) {
			return "", nil
		}
		return "", cancelled(ctx, err)
	}
	return out, nil
}
