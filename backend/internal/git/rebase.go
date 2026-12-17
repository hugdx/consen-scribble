package git

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"consen-scribble/internal/editor"
)

// HelperExe is the program git runs as sequence/message editor (this app's
// binary; tests: the test binary).
var HelperExe string

// MessageEditorEnv, when set, adds env (editor.Server.Issue) so the helper can
// ask the UI for messages. release is called once the git command finished.
var MessageEditorEnv func(opID string) (env []string, release func())

// cleanupArgs keep '#'-leading message lines intact (the helper strips git's
// own comments itself).
var cleanupArgs = []string{"-c", "commit.cleanup=whitespace", "-c", "core.commentChar=#"}

var errNoHelper = errors.New("the interactive rebase helper is not available")

// rebaseArgs builds the option part shared by every rebase flavour
// (autosquash is handled by the callers).
func (r *Runner) rebaseArgs(ctx context.Context, o RebaseOptions) ([]string, error) {
	if o.Root && o.Upstream != "" {
		return nil, errors.New("choose either an upstream or the root")
	}
	if !o.Root && o.Upstream == "" {
		return nil, errors.New("rebase target is empty")
	}
	if !o.Root {
		if err := checkRev(o.Upstream); err != nil {
			return nil, err
		}
	}
	var args []string
	if o.Onto != "" {
		if err := checkRev(o.Onto); err != nil {
			return nil, err
		}
		args = append(args, "--onto="+o.Onto)
	}
	if o.Autostash {
		args = append(args, "--autostash")
	}
	if o.IgnoreDate {
		args = append(args, "--ignore-date")
	}
	if o.CommitterDateIsAuthorDate {
		args = append(args, "--committer-date-is-author-date")
	}
	if o.UpdateRefs {
		if !r.Features(ctx).UpdateRefs {
			return nil, errors.New("update refs needs git 2.38 or newer")
		}
		args = append(args, "--update-refs")
	}
	if o.Root {
		args = append(args, "--root")
	} else {
		args = append(args, o.Upstream)
	}
	return args, nil
}

// editorEnv returns the environment that makes git use the helper as message
// editor, with the preset dir and the UI server when available.
func (r *Runner) editorEnv(ctx context.Context, presetDir string) ([]string, func(), error) {
	if HelperExe == "" {
		return nil, nil, errNoHelper
	}
	env := []string{"GIT_EDITOR=" + editor.EditorCommand(HelperExe)}
	if presetDir != "" {
		env = append(env, editor.EnvMsgPreset+"="+presetDir)
	}
	release := func() {}
	if MessageEditorEnv != nil {
		e, rel := MessageEditorEnv(OpIDFrom(ctx))
		env = append(env, e...)
		if rel != nil {
			release = rel
		}
	}
	return env, release, nil
}

var todoActions = map[string]bool{"pick": true, "reword": true, "edit": true, "squash": true,
	"fixup": true, "drop": true, "exec": true, "break": true, "update-ref": true}

func isCommitAction(a string) bool {
	switch a {
	case "pick", "reword", "edit", "squash", "fixup", "drop":
		return true
	}
	return false
}

// ParseTodo parses a rebase todo list; comments, blank lines and noop are skipped.
func ParseTodo(text string) []TodoItem {
	items := []TodoItem{}
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		word, rest, _ := strings.Cut(line, " ")
		rest = strings.TrimSpace(rest)
		action := normalizeTodoWord(word)
		if action == "noop" {
			continue
		}
		it := TodoItem{Action: action}
		switch {
		case action == "exec" || action == "update-ref":
			it.Arg = rest
		case action == "break":
		case isCommitAction(action):
			fields := strings.Fields(rest)
			if action == "fixup" && len(fields) > 1 && (fields[0] == "-C" || fields[0] == "-c") {
				it.Arg, fields = fields[0], fields[1:]
				rest = strings.TrimSpace(strings.TrimPrefix(rest, it.Arg))
			}
			if len(fields) > 0 {
				it.Hash = fields[0]
				rest = strings.TrimSpace(strings.TrimPrefix(rest, fields[0]))
				it.Subject = strings.TrimSpace(strings.TrimPrefix(rest, "#"))
			}
		default:
			it.Arg = rest
		}
		items = append(items, it)
	}
	return items
}

var fullHashRe = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)

// FormatTodo renders todo items for git; unsupported or malformed items are rejected.
func FormatTodo(items []TodoItem) (string, error) {
	if len(items) == 0 {
		return "", errors.New("the todo list is empty")
	}
	var b strings.Builder
	seenCommit := false
	for _, it := range items {
		if !todoActions[it.Action] {
			return "", fmt.Errorf("unsupported todo command %q", it.Action)
		}
		switch {
		case isCommitAction(it.Action):
			if !fullHashRe.MatchString(it.Hash) {
				return "", fmt.Errorf("invalid commit %q", it.Hash)
			}
			if it.Action == "fixup" {
				if it.Arg != "" && it.Arg != "-C" && it.Arg != "-c" {
					return "", fmt.Errorf("invalid fixup option %q", it.Arg)
				}
			} else if it.Arg != "" {
				return "", fmt.Errorf("unexpected argument for %s", it.Action)
			}
			if it.Action != "drop" {
				if !seenCommit && (it.Action == "squash" || it.Action == "fixup") {
					return "", errors.New("the first commit cannot be squashed or fixed up")
				}
				seenCommit = true
			}
			b.WriteString(it.Action)
			if it.Arg != "" {
				b.WriteString(" " + it.Arg)
			}
			b.WriteString(" " + it.Hash + "\n")
		case it.Hash != "":
			return "", fmt.Errorf("%s takes no commit", it.Action)
		case it.Action == "exec":
			if strings.TrimSpace(it.Arg) == "" || strings.ContainsAny(it.Arg, "\r\n") {
				return "", errors.New("exec command must be one non-empty line")
			}
			b.WriteString("exec " + it.Arg + "\n")
		case it.Action == "update-ref":
			if !strings.HasPrefix(it.Arg, "refs/") || strings.ContainsAny(it.Arg, "\r\n \t") {
				return "", fmt.Errorf("invalid ref %q", it.Arg)
			}
			b.WriteString("update-ref " + it.Arg + "\n")
		default: // break
			if it.Arg != "" {
				return "", errors.New("break takes no argument")
			}
			b.WriteString("break\n")
		}
	}
	return b.String(), nil
}

// CheckTodoFeatures rejects todo items that need a newer git than the one
// installed: fixup -C / -c needs git 2.32.
func CheckTodoFeatures(items []TodoItem, fixupAmend bool) error {
	if fixupAmend {
		return nil
	}
	for _, it := range items {
		if it.Action == "fixup" && it.Arg != "" {
			return errors.New("fixup -C needs git 2.32 or newer")
		}
	}
	return nil
}

// RebaseWith rebases with options. Autosquash goes through git's own
// interactive todo; everything else is a plain rebase.
func (r *Runner) RebaseWith(ctx context.Context, o RebaseOptions) (OpResult, error) {
	ra, err := r.rebaseArgs(ctx, o)
	if err != nil {
		return OpResult{}, err
	}
	if err := r.requireNoOperation(ctx, "rebase"); err != nil {
		return OpResult{}, err
	}
	if !o.Autosquash {
		return r.runOp(ctx, append([]string{"rebase"}, ra...)...)
	}
	env, release, err := r.editorEnv(ctx, "")
	if err != nil {
		return OpResult{}, err
	}
	defer release()
	args := append(append([]string{}, cleanupArgs...), "rebase", "-i", "--autosquash")
	return r.runOp(withEnv(ctx, env...), append(args, ra...)...)
}

// rebaseStep runs `rebase --continue` / `--skip` with the helper when available.
func (r *Runner) rebaseStep(ctx context.Context, flag string) (OpResult, error) {
	env, release, err := r.editorEnv(ctx, "")
	if err != nil {
		return r.runOp(ctx, "rebase", flag)
	}
	defer release()
	args := append(append([]string{}, cleanupArgs...), "rebase", flag)
	return r.runOp(withEnv(ctx, env...), args...)
}

// RebaseTodo returns the todo list git would generate for an interactive
// rebase with o, without changing the repository. Never nil on success.
func (r *Runner) RebaseTodo(ctx context.Context, o RebaseOptions) ([]TodoItem, error) {
	ra, err := r.rebaseArgs(ctx, o)
	if err != nil {
		return nil, err
	}
	if err := r.requireNoOperation(ctx, "rebase"); err != nil {
		return nil, err
	}
	if HelperExe == "" {
		return nil, errNoHelper
	}
	dir, err := os.MkdirTemp("", "consen-todo-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	capture := filepath.Join(dir, "todo")
	ctx = withEnv(ctx,
		"GIT_SEQUENCE_EDITOR="+editor.EditorCommand(HelperExe),
		editor.EnvSeqCapture+"="+capture)
	args := []string{"-c", "rebase.instructionFormat=%s", "-c", "rebase.abbreviateCommands=false"}
	// core.abbrev=no (full hashes in the todo) needs git 2.31; older git writes
	// short hashes, which ExpandTodoHashes resolves by object prefix.
	if v, err := r.Version(ctx); err == nil && SupportsAbbrevNo(v) {
		args = append(args, "-c", "core.abbrev=no")
	}
	args = append(args, "rebase", "-i", "--no-verify")
	if o.Autosquash {
		args = append(args, "--autosquash")
	}
	_, runErr := r.Run(ctx, nil, append(args, ra...)...)
	data, readErr := os.ReadFile(capture)
	// The capture helper exits 1 on purpose so git stops before changing anything.
	var ge *Error
	captured := readErr == nil && errors.As(runErr, &ge) && ge.ExitCode == 1
	if st, _ := r.RepoState(ctx); st == RepoRebasing {
		_, _ = r.Run(ctx, nil, "rebase", "--abort")
		return nil, errors.New("git started the rebase while reading the todo list; it was aborted")
	}
	if !captured {
		if runErr != nil {
			return nil, runErr
		}
		return nil, errors.New("git did not produce a todo list")
	}
	items := ParseTodo(string(data))
	return r.ExpandTodoHashes(ctx, items)
}

var hexPrefixRe = regexp.MustCompile(`^[0-9a-f]{4,63}$`)

// ExpandTodoHashes makes every hash of items a full object id. Full hashes are
// only validated; abbreviations (older git) are resolved by object prefix, never
// as a ref, and must name exactly one commit.
func (r *Runner) ExpandTodoHashes(ctx context.Context, items []TodoItem) ([]TodoItem, error) {
	for k := range items {
		h := items[k].Hash
		if h == "" || fullHashRe.MatchString(h) {
			continue
		}
		if !hexPrefixRe.MatchString(h) {
			return nil, fmt.Errorf("invalid commit %q", h)
		}
		out, err := r.RunString(ctx, "rev-parse", "--disambiguate="+h)
		if err != nil {
			return nil, err
		}
		var commits []string
		if out != "" {
			in := out + "\n"
			types, err := r.Run(ctx, strings.NewReader(in), "cat-file", "--batch-check=%(objecttype) %(objectname)")
			if err != nil {
				return nil, err
			}
			for _, l := range strings.Split(strings.TrimSpace(string(types)), "\n") {
				if t, name, ok := strings.Cut(strings.TrimSpace(l), " "); ok && t == "commit" {
					commits = append(commits, name)
				}
			}
		}
		if len(commits) != 1 {
			return nil, fmt.Errorf("commit prefix %q is not unique or unknown", h)
		}
		items[k].Hash = commits[0]
	}
	return items, nil
}

// StartInteractiveRebase starts an interactive rebase with the given todo list.
func (r *Runner) StartInteractiveRebase(ctx context.Context, o RebaseOptions, todo []TodoItem) (OpResult, error) {
	if err := r.requireNoOperation(ctx, "rebase"); err != nil {
		return OpResult{}, err
	}
	return r.startTodo(ctx, o, todo, "")
}

// startTodo runs `rebase -i` with todo written to a temp file that the
// sequence editor copies over git's list. presetDir (may be "") holds ready
// commit messages named by full hash.
func (r *Runner) startTodo(ctx context.Context, o RebaseOptions, todo []TodoItem, presetDir string) (OpResult, error) {
	text, err := FormatTodo(todo)
	if err != nil {
		return OpResult{}, err
	}
	if err := CheckTodoFeatures(todo, r.Features(ctx).FixupAmend); err != nil {
		return OpResult{}, err
	}
	o.Autosquash = false
	ra, err := r.rebaseArgs(ctx, o)
	if err != nil {
		return OpResult{}, err
	}
	env, release, err := r.editorEnv(ctx, presetDir)
	if err != nil {
		return OpResult{}, err
	}
	defer release()
	dir, err := os.MkdirTemp("", "consen-todo-")
	if err != nil {
		return OpResult{}, err
	}
	defer os.RemoveAll(dir)
	file := filepath.Join(dir, "todo")
	if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
		return OpResult{}, err
	}
	env = append(env, "GIT_SEQUENCE_EDITOR="+editor.EditorCommand(HelperExe), editor.EnvSeqTodo+"="+file)
	args := append(append([]string{}, cleanupArgs...), "-c", "rebase.missingCommitsCheck=ignore", "rebase", "-i")
	res, err := r.runOp(withEnv(ctx, env...), append(args, ra...)...)
	if err != nil {
		return res, err
	}
	if res.InProgress {
		if st, p, perr := r.stateAndPaths(ctx); perr == nil && st == RepoRebasing && p != nil &&
			!pathExists(filepath.Join(p[0], "done")) {
			_, _ = r.Run(ctx, nil, "rebase", "--abort")
			return OpResult{}, fmt.Errorf("git rejected the todo list: %s", res.Output)
		}
	}
	return res, nil
}
