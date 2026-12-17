package git

import (
	"context"
	"errors"
	"fmt"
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
	return r.RunString(ctx, "log", "-1", "--format=%B")
}
