package git

import (
	"context"
	"fmt"
	"strings"
)

// SetupIssue is one finding of the setup check.
type SetupIssue struct {
	ID       string `json:"id"`
	Severity string `json:"severity"` // error | warning | info
	Message  string `json:"message"`
	Fix      string `json:"fix"` // install-git | gitconfig
}

// SetupIssues turns the git version and the effective identity / merge tool
// into the list of problems. It never returns nil.
func SetupIssues(versionOut string, versionErr error, name, email, mergeTool string) []SetupIssue {
	if versionErr != nil {
		return []SetupIssue{{
			ID: "git-missing", Severity: "error", Fix: "install-git",
			Message: fmt.Sprintf("git was not found (%s). Install git 2.30 or newer and make sure it is on PATH.", RedactURL(versionErr.Error())),
		}}
	}
	issues := []SetupIssue{}
	if ma, mi, pa, ok := ParseGitVersion(versionOut); ok && (ma < 2 || (ma == 2 && mi < 30)) {
		issues = append(issues, SetupIssue{
			ID: "git-old", Severity: "error", Fix: "install-git",
			Message: fmt.Sprintf("git %d.%d.%d is older than 2.30; some features will fail. Update git.", ma, mi, pa),
		})
	}
	if strings.TrimSpace(name) == "" {
		issues = append(issues, SetupIssue{ID: "user-name", Severity: "warning", Fix: "gitconfig",
			Message: "user.name is not set: commits will fail."})
	}
	if strings.TrimSpace(email) == "" {
		issues = append(issues, SetupIssue{ID: "user-email", Severity: "warning", Fix: "gitconfig",
			Message: "user.email is not set: commits will fail."})
	}
	if strings.TrimSpace(mergeTool) == "" {
		issues = append(issues, SetupIssue{ID: "merge-tool", Severity: "info", Fix: "gitconfig",
			Message: "No merge tool is configured (merge.tool); conflicts can be resolved in the app or by hand."})
	}
	return issues
}

// CheckSetup runs the setup check with the effective configuration of r.Dir.
func (r *Runner) CheckSetup(ctx context.Context) []SetupIssue {
	out, err := r.Version(ctx)
	if err != nil {
		return SetupIssues("", err, "", "", "")
	}
	get := func(key string) string {
		v, _ := r.GitConfigGet(ctx, "", key)
		return v.Value
	}
	return SetupIssues(out, nil, get("user.name"), get("user.email"), get("merge.tool"))
}
