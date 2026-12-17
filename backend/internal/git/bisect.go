package git

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
)

// ErrNotBisecting is returned by bisect commands that need a running session.
var ErrNotBisecting = errors.New("no bisect in progress")

// bisectFiles are the per-worktree bisect state files, resolved in this order.
var bisectFiles = []string{"BISECT_START", "BISECT_TERMS", "BISECT_LOG", "BISECT_FIRST_PARENT"}

// firstBadRe matches the result line of BISECT_LOG; the term depends on
// --term-bad (git writes "# first broken commit: [...]" with custom terms).
var firstBadRe = regexp.MustCompile(`^# first (.+) commit: \[([0-9a-f]{40,64})\]`)

// bisecting reports whether a bisect session exists in this worktree.
func (r *Runner) bisecting(ctx context.Context) (bool, error) {
	p, err := r.gitPaths(ctx, bisectFiles[0])
	if err != nil || p == nil {
		return false, err
	}
	return pathExists(p[0]), nil
}

// BisectStart begins a bisect session:
// bisect start [--term-bad=..] [--term-good=..] [--first-parent] [<bad> [<good>...]] --
func (r *Runner) BisectStart(ctx context.Context, o BisectStartOptions) (string, error) {
	if o.Bad == "" && len(o.Good) > 0 {
		return "", errors.New("a bad commit is needed before good commits")
	}
	if o.Bad != "" {
		if err := checkRev(o.Bad); err != nil {
			return "", err
		}
	}
	for _, g := range o.Good {
		if err := checkRev(g); err != nil {
			return "", err
		}
	}
	if err := r.requireNoOperation(ctx, "start a bisect"); err != nil {
		return "", err
	}
	on, err := r.bisecting(ctx)
	if err != nil {
		return "", err
	}
	if on {
		return "", errors.New("a bisect is already in progress; reset it first")
	}
	args := []string{"bisect", "start"}
	if o.TermBad != "" {
		args = append(args, "--term-bad="+o.TermBad)
	}
	if o.TermGood != "" {
		args = append(args, "--term-good="+o.TermGood)
	}
	if o.FirstParent {
		args = append(args, "--first-parent")
	}
	if o.Bad != "" {
		args = append(args, o.Bad)
		args = append(args, o.Good...)
	}
	args = append(args, "--")
	out, err := r.Run(ctx, nil, args...)
	return strings.TrimRight(string(out), "\r\n"), err
}

// bisectLog returns the BISECT_LOG content ("" when absent).
func (r *Runner) bisectLog(ctx context.Context) string {
	p, err := r.gitPaths(ctx, "BISECT_LOG")
	if err != nil || p == nil {
		return ""
	}
	data, _ := os.ReadFile(p[0])
	return string(data)
}

// RunBisectStep runs a bisect command that marks commits or runs a script
// (not start) and returns its stdout. A failing git is still a success when
// the command did its job: BISECT_LOG changed during the call and git exited
// with 2 ("only skipped commits left"), or the re-read state shows a result
// (FirstBad or Candidates). Without a log change the error stands, so a bad
// revision is reported even after a result exists. before is the BISECT_LOG
// snapshot taken before the call.
func (r *Runner) RunBisectStep(ctx context.Context, before string, args ...string) (string, error) {
	out, err := r.Run(ctx, nil, args...)
	text := strings.TrimRight(string(out), "\r\n")
	if err == nil {
		return text, nil
	}
	var ge *Error
	if !errors.As(err, &ge) || r.bisectLog(context.WithoutCancel(ctx)) == before {
		return text, err
	}
	if ge.ExitCode == 2 {
		return text, nil
	}
	if info, ierr := r.BisectState(context.WithoutCancel(ctx)); ierr == nil && info.Active &&
		(info.FirstBad != "" || len(info.Candidates) > 0) {
		return text, nil
	}
	return text, err
}

// BisectMark marks rev (HEAD when "") as good, bad or skip. good and bad are
// mapped to the session's terms, which `git bisect good` does not accept once
// they are customised.
func (r *Runner) BisectMark(ctx context.Context, rev, verdict string) (string, error) {
	if verdict != "good" && verdict != "bad" && verdict != "skip" {
		return "", fmt.Errorf("unknown bisect verdict %q", verdict)
	}
	if rev != "" {
		if err := checkRev(rev); err != nil {
			return "", err
		}
	}
	info, err := r.BisectState(ctx)
	if err != nil {
		return "", err
	}
	if !info.Active {
		return "", ErrNotBisecting
	}
	term := verdict
	switch verdict {
	case "bad":
		term = info.TermBad
	case "good":
		term = info.TermGood
	}
	args := []string{"bisect", term}
	if rev != "" {
		args = append(args, rev)
	}
	return r.RunBisectStep(ctx, info.Log, args...)
}

// BisectReset ends the session and returns to where it started.
func (r *Runner) BisectReset(ctx context.Context) error {
	on, err := r.bisecting(ctx)
	if err != nil {
		return err
	}
	if !on {
		return ErrNotBisecting
	}
	_, err = r.Run(ctx, nil, "bisect", "reset")
	return err
}

// BisectState reads the bisect session of this worktree.
func (r *Runner) BisectState(ctx context.Context) (BisectInfo, error) {
	info := BisectInfo{TermBad: "bad", TermGood: "good", Good: []string{}, Skipped: []string{},
		Candidates: []string{}, Remaining: -1, Steps: -1}
	p, err := r.gitPaths(ctx, bisectFiles...)
	if err != nil {
		return info, err
	}
	if p == nil || !pathExists(p[0]) {
		return info, nil
	}
	info.Active = true
	info.Start = readTrim(p[0])
	if terms := strings.Split(strings.ReplaceAll(readTrim(p[1]), "\r\n", "\n"), "\n"); len(terms) >= 2 {
		if t := strings.TrimSpace(terms[0]); t != "" {
			info.TermBad = t
		}
		if t := strings.TrimSpace(terms[1]); t != "" {
			info.TermGood = t
		}
	}
	if data, err := os.ReadFile(p[2]); err == nil {
		info.Log = string(data)
	}
	info.FirstParent = pathExists(p[3])
	if cur, err := r.RunString(ctx, "rev-parse", "--verify", "-q", "HEAD"); err == nil {
		info.Current = cur
	}

	out, err := r.RunString(ctx, "for-each-ref", "--format=%(objectname) %(refname)", "refs/bisect/")
	if err != nil {
		return info, err
	}
	goodPrefix := "refs/bisect/" + info.TermGood + "-"
	for _, l := range strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n") {
		hash, ref, ok := strings.Cut(l, " ")
		switch {
		case !ok:
		case ref == "refs/bisect/"+info.TermBad:
			info.Bad = hash
		case strings.HasPrefix(ref, "refs/bisect/skip-"):
			info.Skipped = append(info.Skipped, hash)
		case strings.HasPrefix(ref, goodPrefix):
			info.Good = append(info.Good, hash)
		}
	}

	info.FirstBad = firstBadFromLog(info.Log, info.TermBad)
	if info.Bad == "" || len(info.Good) == 0 || info.FirstBad != "" {
		return info, nil
	}
	rev := []string{"rev-list"}
	if info.FirstParent {
		rev = append(rev, "--first-parent")
	}
	rev = append(rev, info.Bad, "--not")
	rev = append(rev, info.Good...)
	rev = append(rev, "--")

	vars, err := r.RunString(ctx, append([]string{"rev-list", "--bisect-vars"}, rev[1:]...)...)
	if err == nil {
		for _, l := range strings.Split(strings.ReplaceAll(vars, "\r\n", "\n"), "\n") {
			k, v, _ := strings.Cut(strings.TrimSpace(l), "=")
			if n, cerr := strconv.Atoi(strings.Trim(v, "'")); cerr == nil {
				switch k {
				case "bisect_nr":
					info.Remaining = n
				case "bisect_steps":
					info.Steps = n
				}
			}
		}
	}
	info.Candidates = r.skippedOnly(ctx, rev, info.Bad, info.Skipped)
	return info, nil
}

// firstBadFromLog returns the hash of the result line, which git writes last.
func firstBadFromLog(log, termBad string) string {
	lines := strings.Split(strings.ReplaceAll(log, "\r\n", "\n"), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		l := strings.TrimSpace(lines[i])
		if l == "" {
			continue
		}
		if m := firstBadRe.FindStringSubmatch(l); m != nil && m[1] == termBad {
			return m[2]
		}
		return ""
	}
	return ""
}

// skippedOnly returns the commits still in play when every one of them besides
// bad was skipped (git's "only skipped commits left to test"); else an empty,
// non-nil slice. Computed from refs, not log text, so it works on every git.
func (r *Runner) skippedOnly(ctx context.Context, revList []string, bad string, skipped []string) []string {
	none := []string{}
	out, err := r.RunString(ctx, revList...)
	if err != nil || out == "" {
		return none
	}
	cand := strings.Fields(out)
	if len(cand) < 2 {
		return none
	}
	skip := make(map[string]bool, len(skipped))
	for _, s := range skipped {
		skip[s] = true
	}
	for _, c := range cand {
		if c != bad && !skip[c] {
			return none
		}
	}
	return cand
}
