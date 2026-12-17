package git

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

const defaultLogLimit = 500

// logFormat: fields separated by NUL (%x00), records terminated by %x1e.
const logFormat = "%H%x00%P%x00%an%x00%ae%x00%at%x00%cn%x00%ct%x00%s%x00%b%x1e"

// Log returns one page of commits (without graph layout rows' lane data
// continuing across pages; use LayoutGraph via LogCommits for that).
// Rows are laid out with a fresh graph state; see LogWithState for paging.
func (r *Runner) Log(ctx context.Context, opts LogOptions) (LogPage, error) {
	return r.LogWithState(ctx, opts, nil)
}

// LogWithState is Log with a GraphState carried across pages (nil = fresh).
func (r *Runner) LogWithState(ctx context.Context, opts LogOptions, state *GraphState) (LogPage, error) {
	commits, hasMore, err := r.LogCommits(ctx, opts)
	if err != nil {
		return LogPage{}, err
	}
	var rows []GraphRow
	if opts.Filtered() {
		rows = LinearRows(commits)
		if state != nil {
			state.Rows += len(commits) // no lanes to carry, but paging must not rebuild
		}
	} else {
		rows = LayoutGraph(commits, state)
	}
	return LogPage{Rows: rows, HasMore: hasMore}, nil
}

// LogCommits returns commits (with decorations) and whether more exist.
// Search syntax: plain text matches the message (case-insensitive regex-free
// fixed string); "author:NAME" matches the author name/email.
func (r *Runner) LogCommits(ctx context.Context, opts LogOptions) ([]Commit, bool, error) {
	limit := opts.Limit
	if limit <= 0 {
		limit = defaultLogLimit
	}
	skip := opts.Skip
	if skip < 0 {
		skip = 0
	}
	if strings.HasPrefix(opts.Revision, "-") {
		return nil, false, fmt.Errorf("invalid revision %q", opts.Revision)
	}
	if strings.TrimSpace(opts.Search) != "" && (opts.Author != "" || opts.Committer != "" || opts.Message != "") {
		return nil, false, errors.New("search cannot be combined with author/committer/message filters")
	}
	if opts.NoMerges && opts.MergesOnly {
		return nil, false, errors.New("cannot combine --no-merges and --merges")
	}
	orderFlag, err := logOrderFlag(opts.Order)
	if err != nil {
		return nil, false, err
	}
	if err := ValidateLogArgs(opts.RawArgs); err != nil {
		return nil, false, err
	}
	if opts.MaxCount > 0 {
		if skip >= opts.MaxCount {
			return nil, false, nil
		}
		limit = min(limit, opts.MaxCount-skip)
	}
	args := []string{"log", "--no-color", "--format=" + logFormat,
		"--skip=" + strconv.Itoa(skip), "-n", strconv.Itoa(limit + 1)}
	if orderFlag != "" {
		args = append(args, orderFlag)
	}
	if !opts.Filtered() {
		args = append(args, "--parents") // enables parent rewriting for path-limited logs
	}
	if s := strings.TrimSpace(opts.Search); s != "" {
		if rest, ok := strings.CutPrefix(s, "author:"); ok {
			args = append(args, "-i", "--author="+strings.TrimSpace(rest))
		} else {
			args = append(args, "-i", "-F", "--grep="+s)
		}
	}
	if opts.Author != "" || opts.Committer != "" || opts.Message != "" {
		args = append(args, "--regexp-ignore-case")
		if opts.Regex {
			args = append(args, "--extended-regexp")
		} else {
			args = append(args, "--fixed-strings")
		}
	}
	if opts.Author != "" {
		args = append(args, "--author="+opts.Author)
	}
	if opts.Committer != "" {
		args = append(args, "--committer="+opts.Committer)
	}
	if opts.Message != "" {
		args = append(args, "--grep="+opts.Message)
	}
	if opts.Since != "" {
		args = append(args, "--since="+opts.Since)
	}
	if opts.Until != "" {
		args = append(args, "--until="+opts.Until)
	}
	if opts.Pickaxe != "" {
		if opts.PickaxeRegex {
			args = append(args, "-G"+opts.Pickaxe)
		} else {
			args = append(args, "-S"+opts.Pickaxe)
		}
	}
	if opts.FirstParent {
		args = append(args, "--first-parent")
	}
	if opts.SimplifyByDecoration {
		args = append(args, "--simplify-by-decoration")
	}
	if opts.NoMerges {
		args = append(args, "--no-merges")
	}
	if opts.MergesOnly {
		args = append(args, "--merges")
	}
	args = append(args, opts.RawArgs...)
	switch {
	case opts.Revision != "":
		args = append(args, opts.Revision)
	case opts.AllRefs && opts.BranchFilter != "":
		args = append(args, "--branches="+opts.BranchFilter)
	case opts.AllRefs:
		args = append(args, "--all")
		// --all only reaches the newest stash (refs/stash); list every stash
		// entry so each one shows in the graph, like Git Extensions.
		if entries, err := r.stashEntries(ctx); err == nil {
			for _, e := range entries {
				args = append(args, e.hash)
			}
		}
	}
	if opts.Path != "" {
		args = append(args, "--", opts.Path)
	}
	out, err := r.Run(ctx, nil, args...)
	if err != nil {
		var ge *Error
		if errors.As(err, &ge) && isEmptyRepoError(ge.Stderr) {
			return nil, false, nil
		}
		return nil, false, err
	}
	commits := parseLog(string(out))
	hasMore := false
	if len(commits) > limit {
		commits = commits[:limit]
		hasMore = true
	}
	if opts.MaxCount > 0 && skip+len(commits) >= opts.MaxCount {
		hasMore = false
	}
	if opts.FirstParent {
		for i := range commits {
			if len(commits[i].Parents) > 1 {
				commits[i].Parents = commits[i].Parents[:1]
			}
		}
	}
	if len(commits) > 0 {
		refs, err := r.refsByHash(ctx)
		if err == nil {
			for i := range commits {
				commits[i].Refs = refs[commits[i].Hash]
			}
		}
	}
	return commits, hasMore, nil
}

func logOrderFlag(order string) (string, error) {
	switch order {
	case "", "date":
		return "--date-order", nil
	case "author-date":
		return "--author-date-order", nil
	case "topo":
		return "--topo-order", nil
	case "default":
		return "", nil
	}
	return "", fmt.Errorf("unsupported log order %q", order)
}

var allowedLogFlags = map[string]bool{}

func init() {
	for _, f := range strings.Fields(`--all --branches --tags --remotes --reflog --first-parent --merges --no-merges
		--no-min-parents --no-max-parents --simplify-by-decoration --full-history --dense --sparse --simplify-merges
		--ancestry-path --topo-order --date-order --author-date-order --regexp-ignore-case --extended-regexp
		--fixed-strings --perl-regexp --basic-regexp --all-match --invert-grep --cherry-pick --cherry-mark
		--left-only --right-only --cherry --boundary --pickaxe-all --pickaxe-regex`) {
		allowedLogFlags[f] = true
	}
}

var allowedLogPrefixes = strings.Fields(`--author= --committer= --grep= --since= --after= --until= --before=
	--max-age= --min-age= --branches= --tags= --remotes= --glob= --exclude= --min-parents= --max-parents= --ancestry-path=`)

// ValidateLogArgs accepts only whitelisted `git log` options (no output,
// format, exec, revision or path arguments).
func ValidateLogArgs(args []string) error {
	for _, a := range args {
		if allowedLogFlags[a] {
			continue
		}
		ok := false
		for _, p := range allowedLogPrefixes {
			if len(a) > len(p) && strings.HasPrefix(a, p) {
				ok = true
				break
			}
		}
		if !ok {
			return fmt.Errorf("unsupported git log option %q", a)
		}
	}
	return nil
}

func isEmptyRepoError(stderr string) bool {
	return strings.Contains(stderr, "does not have any commits yet") ||
		strings.Contains(stderr, "bad default revision") ||
		strings.Contains(stderr, "unknown revision or path not in the working tree") && strings.Contains(stderr, "HEAD")
}

func parseLog(out string) []Commit {
	var commits []Commit
	for _, rec := range strings.Split(out, "\x1e") {
		rec = strings.TrimLeft(rec, "\r\n")
		if strings.TrimSpace(rec) == "" {
			continue
		}
		f := strings.Split(rec, "\x00")
		if len(f) < 9 {
			continue
		}
		c := Commit{
			Hash:        f[0],
			Parents:     strings.Fields(f[1]),
			AuthorName:  f[2],
			AuthorEmail: f[3],
			Committer:   f[5],
			Subject:     strings.TrimRight(f[7], "\r"),
			Body:        strings.TrimSpace(strings.ReplaceAll(f[8], "\r", "")),
		}
		if c.Parents == nil {
			c.Parents = []string{}
		}
		c.AuthorDate, _ = strconv.ParseInt(f[4], 10, 64)
		c.CommitDate, _ = strconv.ParseInt(f[6], 10, 64)
		c.ShortHash = c.Hash
		if len(c.ShortHash) > 7 {
			c.ShortHash = c.ShortHash[:7]
		}
		commits = append(commits, c)
	}
	return commits
}

// refsByHash maps commit hash -> refs (annotated tags peeled), plus HEAD.
func (r *Runner) refsByHash(ctx context.Context) (map[string][]Ref, error) {
	out, err := r.RunString(ctx, "for-each-ref", "--format=%(objectname) %(*objectname) %(refname)")
	if err != nil {
		return nil, err
	}
	m := map[string][]Ref{}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" {
			continue
		}
		// "<obj> <peeled or empty> <refname>": empty peeled gives two spaces.
		parts := strings.SplitN(line, " ", 3)
		if len(parts) < 3 {
			continue
		}
		hash, full := parts[0], parts[2]
		if parts[1] != "" {
			hash = parts[1]
		}
		ref := Ref{FullName: full}
		switch {
		case strings.HasPrefix(full, "refs/heads/"):
			ref.Kind, ref.Name = RefLocalBranch, strings.TrimPrefix(full, "refs/heads/")
		case strings.HasPrefix(full, "refs/remotes/"):
			ref.Kind, ref.Name = RefRemoteBranch, strings.TrimPrefix(full, "refs/remotes/")
			if strings.HasSuffix(ref.Name, "/HEAD") {
				continue
			}
		case strings.HasPrefix(full, "refs/tags/"):
			ref.Kind, ref.Name = RefTag, strings.TrimPrefix(full, "refs/tags/")
		default: // refs/stash is added below, one ref per stash entry

			continue
		}
		m[hash] = append(m[hash], ref)
	}
	if entries, err := r.stashEntries(ctx); err == nil {
		for _, e := range entries {
			m[e.hash] = append(m[e.hash], Ref{Name: e.ref, FullName: e.ref, Kind: RefStash})
		}
	}
	if head, err := r.RunString(ctx, "rev-parse", "--verify", "-q", "HEAD"); err == nil && head != "" {
		m[head] = append([]Ref{{Name: "HEAD", FullName: "HEAD", Kind: RefHead}}, m[head]...)
	}
	return m, nil
}

type stashEntry struct{ ref, hash string } // ref is "stash@{n}"

// stashEntries lists the stash reflog, newest first (empty without stashes).
func (r *Runner) stashEntries(ctx context.Context) ([]stashEntry, error) {
	out, err := r.RunString(ctx, "stash", "list", "--format=%gd %H")
	if err != nil {
		return nil, err
	}
	var res []stashEntry
	for _, line := range strings.Split(strings.ReplaceAll(out, "\r", ""), "\n") {
		if ref, hash, ok := strings.Cut(line, " "); ok && strings.HasPrefix(ref, "stash@{") && hash != "" {
			res = append(res, stashEntry{ref, hash})
		}
	}
	return res, nil
}
