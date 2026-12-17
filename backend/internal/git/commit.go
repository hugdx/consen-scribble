package git

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	authorRe = regexp.MustCompile(`^[^<>\-][^<>]* <[^<>]*>$`)
	gpgKeyRe = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z@._+<> -]*$`)
)

// Commit creates a commit from the index and returns the new HEAD hash.
// The message is passed on stdin so UTF-8 and newlines survive on every OS.
func (r *Runner) Commit(ctx context.Context, opts CommitOptions) (string, error) {
	msg := strings.ReplaceAll(opts.Message, "\r\n", "\n")
	if strings.TrimSpace(msg) == "" {
		return "", errors.New("commit message must not be empty")
	}
	if opts.ResetAuthor && !opts.Amend {
		return "", errors.New("reset author requires amend")
	}
	if opts.ResetAuthor && opts.Author != "" {
		return "", errors.New("reset author cannot be combined with an explicit author")
	}
	author := strings.TrimSpace(opts.Author)
	if author != "" && !authorRe.MatchString(author) {
		return "", fmt.Errorf("author must look like \"Name <email>\", got %q", author)
	}
	if k := opts.GPGSign; k != "" && k != "default" && !gpgKeyRe.MatchString(k) {
		return "", fmt.Errorf("invalid GPG key %q", k)
	}
	args := []string{"commit", "-F", "-", "--cleanup=whitespace"}
	if opts.Amend {
		args = append(args, "--amend")
	}
	if opts.SignOff {
		args = append(args, "--signoff")
	}
	if opts.ResetAuthor {
		args = append(args, "--reset-author")
	}
	if author != "" {
		args = append(args, "--author="+author)
	}
	if d := strings.TrimSpace(opts.Date); d != "" {
		args = append(args, "--date="+d)
	}
	if opts.NoVerify {
		args = append(args, "--no-verify")
	}
	switch opts.GPGSign {
	case "":
	case "default":
		args = append(args, "--gpg-sign")
	default:
		args = append(args, "--gpg-sign="+opts.GPGSign)
	}
	if !strings.HasSuffix(msg, "\n") {
		msg += "\n"
	}
	if _, err := r.Run(ctx, strings.NewReader(msg), args...); err != nil {
		return "", err
	}
	return r.RunString(ctx, "rev-parse", "HEAD")
}

// LastCommitMessage returns HEAD's full message (empty when there is no commit).
func (r *Runner) LastCommitMessage(ctx context.Context) (string, error) {
	if !r.hasHead(ctx) {
		return "", nil
	}
	return r.RunString(ctx, "log", "-1", "--no-show-signature", "--format=%B")
}

// UndoLastCommit removes HEAD with `reset --soft HEAD~1` (its changes stay
// staged) and returns the undone commit's message.
func (r *Runner) UndoLastCommit(ctx context.Context) (string, error) {
	if !r.hasHead(ctx) {
		return "", errors.New("there is no commit to undo")
	}
	state, err := r.RepoState(ctx)
	if err != nil {
		return "", err
	}
	if state != RepoClean {
		word := "an operation"
		switch state {
		case RepoMerging:
			word = "a merge"
		case RepoRebasing:
			word = "a rebase"
		case RepoApplying:
			word = "a patch application"
		case RepoCherryPick:
			word = "a cherry-pick"
		case RepoReverting:
			word = "a revert"
		}
		return "", fmt.Errorf("cannot undo the last commit while %s is in progress", word)
	}
	if _, err := r.RunString(ctx, "rev-parse", "--verify", "-q", "HEAD~1"); err != nil {
		return "", errors.New("cannot undo the first commit of the repository")
	}
	msg, err := r.RunString(ctx, "log", "-1", "--no-show-signature", "--format=%B")
	if err != nil {
		return "", err
	}
	if _, err := r.RunString(ctx, "reset", "--soft", "HEAD~1", "--"); err != nil {
		return "", err
	}
	return strings.TrimRight(msg, "\r\n"), nil
}

// RecentCommitMessages returns the messages of the last n commits reachable
// from HEAD (n clamped to 1..100), newest first, trailing newlines trimmed and
// exact duplicates removed. It is empty (not nil) on an unborn branch.
func (r *Runner) RecentCommitMessages(ctx context.Context, n int) ([]string, error) {
	out := []string{}
	if !r.hasHead(ctx) {
		return out, nil
	}
	n = max(1, min(100, n))
	raw, err := r.Run(ctx, nil, "log", "-z", "--no-show-signature", "-n", fmt.Sprint(n), "--format=%B", "HEAD")
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, m := range strings.Split(string(raw), "\x00") {
		m = strings.TrimRight(m, "\r\n")
		if m == "" || seen[m] {
			continue
		}
		seen[m] = true
		out = append(out, m)
	}
	return out, nil
}

// CommitTemplate returns the content of the file named by commit.template
// ("" when unset), with LF line endings.
func (r *Runner) CommitTemplate(ctx context.Context) (string, error) {
	path, err := r.RunString(ctx, "config", "--path", "--get", "commit.template")
	if err != nil {
		var ge *Error
		if errors.As(err, &ge) && ge.ExitCode == 1 {
			return "", nil
		}
		return "", err
	}
	if path == "" {
		return "", nil
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(r.Dir, path)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("commit template %s: %w", path, err)
	}
	return strings.ReplaceAll(string(b), "\r\n", "\n"), nil
}
