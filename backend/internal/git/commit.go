package git

import (
	"context"
	"errors"
	"strings"
)

// Commit creates a commit from the index and returns the new HEAD hash.
// The message is passed on stdin so UTF-8 and newlines survive on every OS.
func (r *Runner) Commit(ctx context.Context, opts CommitOptions) (string, error) {
	msg := strings.ReplaceAll(opts.Message, "\r\n", "\n")
	if strings.TrimSpace(msg) == "" {
		return "", errors.New("commit message must not be empty")
	}
	args := []string{"commit", "-F", "-", "--cleanup=whitespace"}
	if opts.Amend {
		args = append(args, "--amend")
	}
	if opts.SignOff {
		args = append(args, "--signoff")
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
	return r.RunString(ctx, "log", "-1", "--format=%B")
}
