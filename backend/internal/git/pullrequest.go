package git

import (
	"context"
	"fmt"
	"strings"
)

// FetchPullRequest fetches refs/pull/<number>/head of source (a remote name
// or a URL) into the new local branch <branch>. An existing branch is refused
// (it is never fast-forwarded silently).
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
	if r.RefExists(ctx, "refs/heads/"+branch) {
		return fmt.Errorf("branch %q already exists", branch)
	}
	return r.RunStream(ctx, onLine, "fetch", "--progress", "--", strings.TrimSpace(source),
		fmt.Sprintf("refs/pull/%d/head:refs/heads/%s", number, branch))
}
