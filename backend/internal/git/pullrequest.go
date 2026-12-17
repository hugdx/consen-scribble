package git

import (
	"context"
	"fmt"
	"strings"
)

// FetchPullRequest fetches refs/pull/<number>/head of source (a remote name
// or a URL) into the local branch <branch>. There is no "+" in the refspec, so
// a non-fast-forward update and a checked-out branch are refused by git, and
// that error is returned as it is.
func (r *Runner) FetchPullRequest(ctx context.Context, source string, number int, branch string, onLine func(string)) error {
	if number <= 0 {
		return fmt.Errorf("invalid pull request number %d", number)
	}
	if err := r.validateBranchName(ctx, branch); err != nil {
		return err
	}
	if err := requireNonEmpty("source", source); err != nil {
		return err
	}
	return r.RunStream(ctx, onLine, "fetch", "--progress", "--", strings.TrimSpace(source),
		fmt.Sprintf("refs/pull/%d/head:refs/heads/%s", number, branch))
}
