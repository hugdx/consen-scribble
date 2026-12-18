package git

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const cleanIndexMessage = "git am needs a clean index: commit, stash or unstage your staged changes first"

// absPatchPaths makes every path absolute (relative paths are taken relative to
// the repository), so none can start with "-".
func (r *Runner) absPatchPaths(paths []string) ([]string, error) {
	if len(paths) == 0 {
		return nil, errors.New("no patch files")
	}
	res := make([]string, len(paths))
	for i, p := range paths {
		if p == "" {
			return nil, errors.New("empty patch path")
		}
		if !filepath.IsAbs(p) {
			p = filepath.Join(r.Dir, p)
		}
		res[i] = p
	}
	return res, nil
}

// indexIsClean reports whether git am can start: the index equals HEAD and has
// no unmerged paths (git am's own rule). An unborn HEAD passes.
func (r *Runner) indexIsClean(ctx context.Context) (bool, error) {
	if !r.hasHead(ctx) {
		return true, nil
	}
	_, err := r.Run(ctx, nil, "diff-index", "--cached", "--quiet", "HEAD", "--")
	var ge *Error
	if errors.As(err, &ge) && ge.ExitCode == 1 {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return len(r.conflictPaths(ctx)) == 0, nil
}

// ApplyPatches applies patch files: with Am as commits (`git am`, which can stop
// and be continued, skipped or aborted), otherwise to the working tree
// (`git apply`). A stop is a result, not an error.
func (r *Runner) ApplyPatches(ctx context.Context, paths []string, o ApplyPatchOptions) (OpResult, error) {
	abs, err := r.absPatchPaths(paths)
	if err != nil {
		return OpResult{}, err
	}
	if o.SignOff && !o.Am {
		return OpResult{}, errors.New("sign-off needs git am")
	}
	var args []string
	if o.Am {
		if err := r.requireNoOperation(ctx, "apply patches"); err != nil {
			return OpResult{}, err
		}
		if ok, err := r.indexIsClean(ctx); err != nil {
			return OpResult{}, err
		} else if !ok {
			return OpResult{}, errors.New(cleanIndexMessage)
		}
		args = []string{"am", "--no-3way"}
		if o.ThreeWay {
			args[1] = "--3way"
		}
		if o.SignOff {
			args = append(args, "--signoff")
		}
	} else {
		args = []string{"apply"}
		if o.ThreeWay {
			args = append(args, "--3way")
		}
	}
	if o.IgnoreWhitespace {
		args = append(args, "--ignore-whitespace")
	}
	args = append(append(args, "--"), abs...)

	pre, err := r.RepoState(ctx)
	if err != nil {
		return OpResult{}, err
	}
	preConflicts := r.conflictPaths(ctx)
	out, err := r.Run(ctx, nil, args...)
	if err != nil && ctx.Err() != nil {
		return OpResult{}, ErrCancelled
	}
	// Unmerged files that were already there: git's refusal is the answer.
	if err != nil && r.sameConflicts(ctx, preConflicts) {
		return OpResult{}, err
	}
	res, err := r.classifyOpResult(ctx, opOutput(out, err), err, pre)
	if err != nil {
		return OpResult{}, err
	}
	if !o.Am {
		// git apply never starts an operation: one that was already running
		// is not a stop of this call.
		post, perr := r.RepoState(ctx)
		res.InProgress = perr == nil && post != pre
	}
	if len(preConflicts) > 0 {
		old := map[string]bool{}
		for _, p := range preConflicts {
			old[p] = true
		}
		kept := []string{}
		for _, p := range res.Conflicts {
			if !old[p] {
				kept = append(kept, p)
			}
		}
		res.Conflicts = kept
	}
	return res, nil
}

var patchExtensions = map[string]bool{".patch": true, ".diff": true, ".eml": true, ".mbox": true}

// ListPatchFiles lists the patch files directly in dir (extension .patch, .diff,
// .eml or .mbox, any case) as absolute paths sorted by file name. Never nil.
// A relative dir is resolved against the repository, like FormatPatch's paths.
func (r *Runner) ListPatchFiles(dir string) ([]string, error) {
	abs := r.absPath(dir)
	entries, err := os.ReadDir(abs)
	if err != nil {
		return nil, err
	}
	res := []string{}
	for _, e := range entries {
		if !patchExtensions[strings.ToLower(filepath.Ext(e.Name()))] {
			continue
		}
		p := filepath.Join(abs, e.Name())
		if fi, err := os.Stat(p); err == nil && fi.Mode().IsRegular() {
			res = append(res, p)
		}
	}
	sort.Strings(res)
	return res, nil
}

func (r *Runner) absPath(p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(r.Dir, p)
}

// FormatPatch writes the commits as patch files (`git format-patch`): To alone
// (Single) or the inclusive range From..To (From "" = from the root), one file
// per commit in OutDir or all in the one file OutFile. Returns the written
// paths in commit order (never nil on success).
func (r *Runner) FormatPatch(ctx context.Context, o FormatPatchOptions, onLine func(string)) ([]string, error) {
	if err := checkRev(o.To); err != nil {
		return nil, err
	}
	if o.From != "" {
		if err := checkRev(o.From); err != nil {
			return nil, err
		}
	}
	if o.Single && o.From != "" {
		return nil, errors.New("choose either a single commit or a range")
	}
	if (o.OutDir == "") == (o.OutFile == "") {
		return nil, errors.New("choose either an output folder or an output file")
	}
	if ctx.Err() != nil {
		return nil, ErrCancelled
	}
	var rng []string
	switch {
	case o.Single:
		rng = []string{"-1", o.To}
	case o.From == "":
		rng = []string{"--root", o.To}
	default:
		ok, err := r.IsAncestor(ctx, o.From, o.To)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ErrCancelled
			}
			return nil, err
		}
		if !ok {
			return nil, errors.New("From must be an ancestor of To")
		}
		out, err := r.RunString(ctx, "rev-list", "--parents", "-n", "1", o.From, "--")
		if err != nil {
			return nil, cancelled(ctx, err)
		}
		if len(strings.Fields(out)) < 2 { // From is a root commit
			rng = []string{"--root", o.To}
		} else {
			rng = []string{o.To, "^" + o.From + "^@"}
		}
	}
	args := []string{"format-patch", "--no-show-signature"}
	if o.CoverLetter {
		args = append(args, "--cover-letter")
	}
	if o.SignOff {
		args = append(args, "--signoff")
	}
	var dir, file string
	if o.OutDir != "" {
		dir = r.absPath(o.OutDir)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, err
		}
		args = append(args, "--output-directory="+dir)
	} else {
		file = r.absPath(o.OutFile)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			return nil, err
		}
		args = append(args, "--output="+file)
	}
	args = append(args, rng...)
	args = append(args, "--")

	files := []string{}
	err := r.RunStream(ctx, func(line string) {
		if dir != "" && filepath.Dir(filepath.Clean(line)) == filepath.Clean(dir) {
			files = append(files, line)
		}
		if onLine != nil {
			onLine(line)
		}
	}, args...)
	if err != nil {
		return nil, cancelled(ctx, err)
	}
	if file != "" {
		return []string{file}, nil
	}
	return files, nil
}
