package hosting

// Account is the authenticated GitHub user.
type Account struct {
	Login string `json:"login"`
	Name  string `json:"name"`
}

// RepoInfo is a repository as the UI needs it. Every http(s) URL field has
// passed CheckBrowserURL (else ""); SSHURL is only checked for control
// characters, and callers hand it to CheckGitURL before using it with git.
type RepoInfo struct {
	FullName      string    `json:"fullName"`
	Owner         string    `json:"owner"`
	Name          string    `json:"name"`
	Description   string    `json:"description"`
	Private       bool      `json:"private"`
	Fork          bool      `json:"fork"`
	DefaultBranch string    `json:"defaultBranch"`
	CloneURL      string    `json:"cloneUrl"`
	SSHURL        string    `json:"sshUrl"`
	HTMLURL       string    `json:"htmlUrl"`
	Stars         int       `json:"stars"`
	Parent        *RepoInfo `json:"parent"`
}

// RepoPage is one page of repositories.
type RepoPage struct {
	Items   []RepoInfo `json:"items"`
	Total   int        `json:"total"`
	HasMore bool       `json:"hasMore"`
}

// PullRequest is a list row. Times are unix seconds; State is open, closed or merged.
type PullRequest struct {
	Number   int    `json:"number"`
	Title    string `json:"title"`
	State    string `json:"state"`
	Draft    bool   `json:"draft"`
	Author   string `json:"author"`
	Head     string `json:"head"`
	HeadRepo string `json:"headRepo"`
	Base     string `json:"base"`
	URL      string `json:"url"`
	Created  int64  `json:"created"`
	Updated  int64  `json:"updated"`
	Comments int    `json:"comments"`
}

// PullRequestPage is one page of pull requests.
type PullRequestPage struct {
	Items   []PullRequest `json:"items"`
	HasMore bool          `json:"hasMore"`
}

// Comment is an issue comment or, with Review set, an inline review comment.
type Comment struct {
	Author  string `json:"author"`
	Body    string `json:"body"`
	Path    string `json:"path"`
	Line    int    `json:"line"`
	Created int64  `json:"created"`
	URL     string `json:"url"`
	Review  bool   `json:"review"`
}

// PullRequestInfo is one pull request with its comments.
type PullRequestInfo struct {
	PullRequest
	Body              string    `json:"body"`
	Additions         int       `json:"additions"`
	Deletions         int       `json:"deletions"`
	ChangedFiles      int       `json:"changedFiles"`
	Commits           int       `json:"commits"`
	Comments          []Comment `json:"commentList"`
	CommentsTruncated bool      `json:"commentsTruncated"`
}

// PullRequestInput is what the create dialog collects. BaseOwner/BaseName is
// the repository the pull request is opened against.
type PullRequestInput struct {
	BaseOwner string `json:"baseOwner"`
	BaseName  string `json:"baseName"`
	Title     string `json:"title"`
	Body      string `json:"body"`
	Head      string `json:"head"`
	Base      string `json:"base"`
	Draft     bool   `json:"draft"`
}

// Outgoing is a request that changes something on the server. It is shown to
// the user and then sent exactly as shown.
type Outgoing struct {
	Method string `json:"method"`
	URL    string `json:"url"`
	Body   string `json:"body"`
}

// GitHubHeaders are the headers every GitHub API request carries.
func GitHubHeaders() map[string]string {
	return map[string]string{
		"Accept":               "application/vnd.github+json",
		"X-GitHub-Api-Version": "2022-11-28",
	}
}
