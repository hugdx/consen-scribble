package hosting

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"consen-scribble/internal/netclient"
	"consen-scribble/internal/settings"
)

const (
	defaultGitHubAPI = "https://api.github.com"

	prPageSize     = 50
	searchPageSize = 30
	userPageSize   = 50
	commentPage    = 100
	// maxCommentPages bounds each comment endpoint (issue and review) separately.
	maxCommentPages = 3
	maxPage         = 1000

	maxDiffBytes = 32 << 20
	diffTimeout  = 60 * time.Second

	maxTitle  = 256
	maxBody   = 65536
	maxBranch = 255
	maxQuery  = 256

	anonymousHint = " (add a token in Settings › Hosting)"
	noDiffText    = "GitHub cannot produce a diff for this pull request; open it in the browser"
)

// GitHubClient is a client of the GitHub REST API (github.com or Enterprise).
// API is the API base without a trailing slash ("" = https://api.github.com);
// Auth binds the token to that origin (the zero value is anonymous). Every
// method takes a context and makes exactly the requests it describes.
type GitHubClient struct {
	Client *netclient.Client
	API    string
	Auth   netclient.Auth
}

var repoPart = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,100}$`)

func validPart(s string) bool { return repoPart.MatchString(s) && s != "." && s != ".." }

// ValidRepoPath checks an owner and a repository name before they are put into
// an API path: letters, digits, "_", "." and "-", at most 100 each, and
// neither part may be "." or "..".
func ValidRepoPath(owner, name string) error {
	if !validPart(owner) || !validPart(name) {
		return fmt.Errorf("invalid repository %q", owner+"/"+name)
	}
	return nil
}

// GitHubAPIBase resolves what the user typed for a GitHub account or search
// server: "" gives https://api.github.com; a URL whose origin equals a
// configured github server's web or API origin gives that server's API base;
// a URL whose path ends in /api/v3 is used as it is (without a trailing
// slash); any other http(s) URL gives <origin>/api/v3.
func GitHubAPIBase(input string, servers []settings.HostServer) (string, error) {
	input = strings.TrimSpace(input)
	if input == "" {
		return defaultGitHubAPI, nil
	}
	u, err := url.Parse(input)
	if err != nil {
		return "", errors.New("the address is not valid")
	}
	if s := strings.ToLower(u.Scheme); s != "http" && s != "https" {
		return "", errors.New("only http and https addresses are supported")
	}
	if u.Hostname() == "" {
		return "", errors.New("the address has no host")
	}
	if u.User != nil {
		return "", errors.New("the address must not contain a user name or password")
	}
	if u.RawQuery != "" || u.Fragment != "" || strings.Contains(input, "?") || strings.Contains(input, "#") {
		return "", errors.New("the address must not contain a query or fragment")
	}
	origin, err := netclient.Origin(input)
	if err != nil {
		return "", err
	}
	for _, s := range servers {
		if s.Kind != string(GitHub) {
			continue
		}
		for _, candidate := range []string{s.WebURL, s.APIURL} {
			if candidate == "" {
				continue
			}
			if o, err := netclient.Origin(candidate); err == nil && o == origin {
				if s.APIURL != "" {
					return strings.TrimRight(s.APIURL, "/"), nil
				}
				return strings.TrimRight(s.WebURL, "/") + "/api/v3", nil
			}
		}
	}
	switch origin {
	case defaultGitHubAPI, "https://github.com":
		return defaultGitHubAPI, nil
	}
	p := strings.TrimRight(u.EscapedPath(), "/")
	if strings.HasSuffix(p, "/api/v3") {
		return origin + p, nil
	}
	return origin + "/api/v3", nil
}

func (g *GitHubClient) api() string {
	if g.API == "" {
		return defaultGitHubAPI
	}
	return strings.TrimRight(g.API, "/")
}

func repoPath(owner, name string) (string, error) {
	if err := ValidRepoPath(owner, name); err != nil {
		return "", err
	}
	return "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(name), nil
}

// request is the one place GitHub requests are built: the shared headers, the
// token and the API base.
func (g *GitHubClient) request(method, path string, q url.Values, accept string) netclient.Request {
	u := g.api() + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	h := GitHubHeaders()
	if accept != "" {
		h["Accept"] = accept
	}
	return netclient.Request{Method: method, URL: u, Header: h, Auth: g.Auth}
}

// hinted adds the anonymous hint to a 401 / 404 that an unauthenticated
// request got, keeping the original error for errors.As.
type hinted struct{ err error }

func (h *hinted) Error() string { return h.err.Error() + anonymousHint }
func (h *hinted) Unwrap() error { return h.err }

func (g *GitHubClient) fail(err error) error {
	var he *netclient.HTTPError
	if g.Auth.Value == "" && errors.As(err, &he) && (he.Status == 401 || he.Status == 404) {
		return &hinted{err}
	}
	return err
}

func (g *GitHubClient) getJSON(ctx context.Context, path string, q url.Values, out any) (http.Header, error) {
	resp, err := g.Client.JSON(ctx, g.request(http.MethodGet, path, q, ""), out)
	if err != nil {
		return nil, g.fail(err)
	}
	return resp.Header, nil
}

// hasNext reports whether a Link header offers rel="next".
func hasNext(h http.Header) bool {
	for _, v := range h.Values("Link") {
		for _, link := range strings.Split(v, ",") {
			_, params, ok := strings.Cut(link, ">")
			if !ok {
				continue
			}
			for _, p := range strings.Split(params, ";") {
				k, val, ok := strings.Cut(strings.TrimSpace(p), "=")
				if !ok || !strings.EqualFold(strings.TrimSpace(k), "rel") {
					continue
				}
				for _, rel := range strings.Fields(strings.Trim(strings.TrimSpace(val), `"`)) {
					if strings.EqualFold(rel, "next") {
						return true
					}
				}
			}
		}
	}
	return false
}

func pageNumber(page int) (string, error) {
	if page < 1 {
		page = 1
	}
	if page > maxPage {
		return "", errors.New("page number too large")
	}
	return strconv.Itoa(page), nil
}

// ---- wire types ------------------------------------------------------------

type apiUser struct {
	Login string `json:"login"`
}

type apiRepo struct {
	Name          string   `json:"name"`
	FullName      string   `json:"full_name"`
	Description   string   `json:"description"`
	Private       bool     `json:"private"`
	Fork          bool     `json:"fork"`
	Owner         apiUser  `json:"owner"`
	DefaultBranch string   `json:"default_branch"`
	CloneURL      string   `json:"clone_url"`
	SSHURL        string   `json:"ssh_url"`
	HTMLURL       string   `json:"html_url"`
	Stars         int      `json:"stargazers_count"`
	Parent        *apiRepo `json:"parent"`
}

func safeSSHURL(s string) string {
	if len(s) > 2048 {
		return ""
	}
	for _, c := range s {
		if c < 0x20 || c == 0x7f || unicode.IsSpace(c) {
			return ""
		}
	}
	return s
}

func safeURL(s string) string {
	if CheckBrowserURL(s) != nil {
		return ""
	}
	return s
}

func (a *apiRepo) info() RepoInfo {
	out := RepoInfo{
		FullName: a.FullName, Owner: a.Owner.Login, Name: a.Name, Description: a.Description,
		Private: a.Private, Fork: a.Fork, DefaultBranch: a.DefaultBranch,
		CloneURL: safeURL(a.CloneURL), SSHURL: safeSSHURL(a.SSHURL), HTMLURL: safeURL(a.HTMLURL), Stars: a.Stars,
	}
	if a.Parent != nil {
		p := a.Parent.info()
		out.Parent = &p
	}
	return out
}

// DecodeRepo decodes a repository answer (for example the one of a fork
// request) with the same URL filtering as every other read of the client.
func DecodeRepo(raw []byte) (RepoInfo, error) {
	var a apiRepo
	if err := json.Unmarshal(raw, &a); err != nil {
		return RepoInfo{}, errors.New("unexpected answer from the server")
	}
	if ValidRepoPath(a.Owner.Login, a.Name) != nil {
		return RepoInfo{}, errors.New("the server returned an unexpected repository")
	}
	return a.info(), nil
}

type apiPull struct {
	Number   int      `json:"number"`
	Title    string   `json:"title"`
	State    string   `json:"state"`
	Draft    bool     `json:"draft"`
	MergedAt *string  `json:"merged_at"`
	User     *apiUser `json:"user"`
	HTMLURL  string   `json:"html_url"`
	Created  string   `json:"created_at"`
	Updated  string   `json:"updated_at"`
	Head     apiRef   `json:"head"`
	Base     apiRef   `json:"base"`
	Body     string   `json:"body"`
	Comments int      `json:"comments"`
	Reviews  int      `json:"review_comments"`
	Commits  int      `json:"commits"`
	Adds     int      `json:"additions"`
	Dels     int      `json:"deletions"`
	Files    int      `json:"changed_files"`
}

type apiRef struct {
	Ref  string `json:"ref"`
	Repo *struct {
		FullName string `json:"full_name"`
	} `json:"repo"`
}

func unix(s string) int64 {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return 0
	}
	return t.Unix()
}

func (a *apiPull) summary() PullRequest {
	state := a.State
	if state == "closed" && a.MergedAt != nil && *a.MergedAt != "" {
		state = "merged"
	}
	pr := PullRequest{
		Number: a.Number, Title: a.Title, State: state, Draft: a.Draft, Head: a.Head.Ref, Base: a.Base.Ref,
		URL: safeURL(a.HTMLURL), Created: unix(a.Created), Updated: unix(a.Updated), Comments: a.Comments + a.Reviews,
	}
	if a.User != nil {
		pr.Author = a.User.Login
	}
	if a.Head.Repo != nil {
		pr.HeadRepo = a.Head.Repo.FullName
	}
	return pr
}

// ---- reads -----------------------------------------------------------------

// User returns the account the token belongs to.
func (g *GitHubClient) User(ctx context.Context) (Account, error) {
	var out Account
	if _, err := g.getJSON(ctx, "/user", nil, &out); err != nil {
		return Account{}, err
	}
	return out, nil
}

// Repo returns one repository, with its parent when it is a fork.
func (g *GitHubClient) Repo(ctx context.Context, owner, name string) (RepoInfo, error) {
	p, err := repoPath(owner, name)
	if err != nil {
		return RepoInfo{}, err
	}
	var a apiRepo
	if _, err := g.getJSON(ctx, p, nil, &a); err != nil {
		return RepoInfo{}, err
	}
	return a.info(), nil
}

// ListPullRequests lists 50 pull requests of state open, closed or all.
// A closed pull request with merged_at has state merged.
func (g *GitHubClient) ListPullRequests(ctx context.Context, owner, name, state string, page int) (PullRequestPage, error) {
	switch state {
	case "open", "closed", "all":
	default:
		return PullRequestPage{}, fmt.Errorf("unknown pull request state %q", state)
	}
	p, err := repoPath(owner, name)
	if err != nil {
		return PullRequestPage{}, err
	}
	pg, err := pageNumber(page)
	if err != nil {
		return PullRequestPage{}, err
	}
	var list []apiPull
	h, err := g.getJSON(ctx, p+"/pulls", url.Values{"state": {state}, "per_page": {strconv.Itoa(prPageSize)}, "page": {pg}}, &list)
	if err != nil {
		return PullRequestPage{}, err
	}
	out := PullRequestPage{Items: make([]PullRequest, 0, len(list)), HasMore: hasNext(h)}
	for i := range list {
		out.Items = append(out.Items, list[i].summary())
	}
	return out, nil
}

type apiComment struct {
	User      *apiUser `json:"user"`
	Body      string   `json:"body"`
	Path      string   `json:"path"`
	Line      *int     `json:"line"`
	OrigLine  *int     `json:"original_line"`
	CreatedAt string   `json:"created_at"`
	HTMLURL   string   `json:"html_url"`
}

// comments reads at most maxCommentPages pages of one comment endpoint.
func (g *GitHubClient) comments(ctx context.Context, path string, review bool) ([]Comment, bool, error) {
	var out []Comment
	for page := 1; ; page++ {
		var list []apiComment
		h, err := g.getJSON(ctx, path, url.Values{"per_page": {strconv.Itoa(commentPage)}, "page": {strconv.Itoa(page)}}, &list)
		if err != nil {
			return nil, false, err
		}
		for _, a := range list {
			c := Comment{Body: a.Body, Path: a.Path, Created: unix(a.CreatedAt), URL: safeURL(a.HTMLURL), Review: review}
			if a.User != nil {
				c.Author = a.User.Login
			}
			switch {
			case a.Line != nil:
				c.Line = *a.Line
			case a.OrigLine != nil:
				c.Line = *a.OrigLine
			}
			out = append(out, c)
		}
		if !hasNext(h) {
			return out, false, nil
		}
		if page == maxCommentPages {
			return out, true, nil
		}
	}
}

func checkNumber(n int) error {
	if n < 1 {
		return errors.New("invalid pull request number")
	}
	return nil
}

// PullRequest returns one pull request with its issue and review comments
// (at most 3 pages of 100 per endpoint), merged by creation time.
func (g *GitHubClient) PullRequest(ctx context.Context, owner, name string, number int) (PullRequestInfo, error) {
	p, err := repoPath(owner, name)
	if err != nil {
		return PullRequestInfo{}, err
	}
	if err := checkNumber(number); err != nil {
		return PullRequestInfo{}, err
	}
	n := strconv.Itoa(number)
	var a apiPull
	if _, err := g.getJSON(ctx, p+"/pulls/"+n, nil, &a); err != nil {
		return PullRequestInfo{}, err
	}
	issue, t1, err := g.comments(ctx, p+"/issues/"+n+"/comments", false)
	if err != nil {
		return PullRequestInfo{}, err
	}
	review, t2, err := g.comments(ctx, p+"/pulls/"+n+"/comments", true)
	if err != nil {
		return PullRequestInfo{}, err
	}
	all := append(issue, review...)
	sort.SliceStable(all, func(i, j int) bool { return all[i].Created < all[j].Created })
	if all == nil {
		all = []Comment{}
	}
	return PullRequestInfo{
		PullRequest: a.summary(), Body: a.Body, Additions: a.Adds, Deletions: a.Dels, ChangedFiles: a.Files, Commits: a.Commits,
		Comments: all, CommentsTruncated: t1 || t2,
	}, nil
}

// PullRequestDiff returns the unified diff, at most 32 MiB (truncated is then true).
func (g *GitHubClient) PullRequestDiff(ctx context.Context, owner, name string, number int) (diff string, truncated bool, err error) {
	p, err := repoPath(owner, name)
	if err != nil {
		return "", false, err
	}
	if err := checkNumber(number); err != nil {
		return "", false, err
	}
	req := g.request(http.MethodGet, p+"/pulls/"+strconv.Itoa(number), nil, "application/vnd.github.diff")
	req.MaxBytes, req.AllowTruncate, req.Timeout = maxDiffBytes, true, diffTimeout
	resp, err := g.Client.Do(ctx, req)
	if err != nil {
		var he *netclient.HTTPError
		if errors.As(err, &he) && (he.Status == 406 || he.Status == 422) {
			return "", false, errors.New(noDiffText)
		}
		return "", false, g.fail(err)
	}
	return string(resp.Body), resp.Truncated, nil
}

func (g *GitHubClient) repoPage(ctx context.Context, path string, q url.Values, wrapped bool) (RepoPage, error) {
	var list []apiRepo
	var h http.Header
	var err error
	total := 0
	if wrapped {
		var env struct {
			Total int       `json:"total_count"`
			Items []apiRepo `json:"items"`
		}
		h, err = g.getJSON(ctx, path, q, &env)
		list, total = env.Items, env.Total
	} else {
		h, err = g.getJSON(ctx, path, q, &list)
		total = len(list)
	}
	if err != nil {
		return RepoPage{}, err
	}
	out := RepoPage{Items: make([]RepoInfo, 0, len(list)), Total: total, HasMore: hasNext(h)}
	for i := range list {
		out.Items = append(out.Items, list[i].info())
	}
	return out, nil
}

// SearchRepos searches repositories, 30 per page.
func (g *GitHubClient) SearchRepos(ctx context.Context, query string, page int) (RepoPage, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return RepoPage{}, errors.New("enter something to search for")
	}
	if len(query) > maxQuery {
		return RepoPage{}, errors.New("the search text is too long")
	}
	pg, err := pageNumber(page)
	if err != nil {
		return RepoPage{}, err
	}
	return g.repoPage(ctx, "/search/repositories", url.Values{"q": {query}, "per_page": {strconv.Itoa(searchPageSize)}, "page": {pg}}, true)
}

// UserRepos lists the repositories of the token's user, most recently updated first.
func (g *GitHubClient) UserRepos(ctx context.Context, page int) (RepoPage, error) {
	pg, err := pageNumber(page)
	if err != nil {
		return RepoPage{}, err
	}
	return g.repoPage(ctx, "/user/repos", url.Values{"sort": {"updated"}, "per_page": {strconv.Itoa(userPageSize)}, "page": {pg}}, false)
}

// ---- outgoing requests -----------------------------------------------------

func jsonBody(v any) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	enc.Encode(v)
	return strings.TrimRight(b.String(), "\n")
}

func validBranch(s string) bool {
	if s == "" || len(s) > maxBranch || strings.Contains(s, "..") || strings.ContainsAny(s, ":?*[\\^~") {
		return false
	}
	for _, c := range s {
		if c < 0x20 || c == 0x7f || unicode.IsSpace(c) {
			return false
		}
	}
	return true
}

// PlanPullRequest builds, without any request, the call that opens a pull
// request on in.BaseOwner/in.BaseName from a branch of from. When the base is
// another repository, head is "<from owner>:<branch>".
func (g *GitHubClient) PlanPullRequest(from Repo, in PullRequestInput) (Outgoing, error) {
	if from.Kind != GitHub {
		return Outgoing{}, errors.New("pull requests can only be created on GitHub")
	}
	if err := ValidRepoPath(from.Owner, from.Name); err != nil {
		return Outgoing{}, err
	}
	base, err := repoPath(in.BaseOwner, in.BaseName)
	if err != nil {
		return Outgoing{}, err
	}
	title := strings.TrimSpace(in.Title)
	switch {
	case title == "":
		return Outgoing{}, errors.New("pull request title is required")
	case len([]rune(title)) > maxTitle:
		return Outgoing{}, fmt.Errorf("the title is longer than %d characters", maxTitle)
	case len(in.Body) > maxBody:
		return Outgoing{}, fmt.Errorf("the description is longer than %d characters", maxBody)
	}
	for _, b := range []string{in.Head, in.Base} {
		if !validBranch(b) {
			return Outgoing{}, fmt.Errorf("invalid branch name %q", b)
		}
	}
	head := in.Head
	if strings.EqualFold(from.Owner, in.BaseOwner) && strings.EqualFold(from.Name, in.BaseName) {
		if in.Head == in.Base {
			return Outgoing{}, errors.New("head and base are the same branch")
		}
	} else {
		head = from.Owner + ":" + in.Head
	}
	body := struct {
		Title    string `json:"title"`
		Head     string `json:"head"`
		Base     string `json:"base"`
		Body     string `json:"body"`
		Draft    bool   `json:"draft"`
		Maintain bool   `json:"maintainer_can_modify"`
	}{title, head, in.Base, in.Body, in.Draft, true}
	return Outgoing{Method: http.MethodPost, URL: g.api() + base + "/pulls", Body: jsonBody(body)}, nil
}

// PlanFork builds the call that forks owner/name, into organization when it is
// not empty. An invalid owner, name or organization is an error, never an
// unsendable plan.
func (g *GitHubClient) PlanFork(owner, name, organization string) (Outgoing, error) {
	p, err := repoPath(owner, name)
	if err != nil {
		return Outgoing{}, err
	}
	o := Outgoing{Method: http.MethodPost, URL: g.api() + p + "/forks"}
	if organization != "" {
		if !validPart(organization) {
			return Outgoing{}, fmt.Errorf("invalid organization %q", organization)
		}
		o.Body = jsonBody(struct {
			Organization string `json:"organization"`
		}{organization})
	}
	return o, nil
}

// checkOutgoing accepts only what PlanPullRequest and PlanFork produce: a POST
// to <api>/repos/<owner>/<name>/pulls or /forks, without query or fragment.
func (g *GitHubClient) checkOutgoing(o Outgoing) error {
	bad := errors.New("this request was not prepared by the app and will not be sent")
	if o.Method != http.MethodPost {
		return bad
	}
	rest, ok := strings.CutPrefix(o.URL, g.api()+"/repos/")
	if !ok || strings.ContainsAny(rest, "?#") {
		return bad
	}
	parts := strings.Split(rest, "/")
	if len(parts) != 3 || (parts[2] != "pulls" && parts[2] != "forks") {
		return bad
	}
	owner, err1 := url.PathUnescape(parts[0])
	name, err2 := url.PathUnescape(parts[1])
	if err1 != nil || err2 != nil || ValidRepoPath(owner, name) != nil || url.PathEscape(owner) != parts[0] || url.PathEscape(name) != parts[1] {
		return bad
	}
	return nil
}

// Send makes the planned request exactly as planned and decodes the answer
// into out (nil = ignore it).
func (g *GitHubClient) Send(ctx context.Context, o Outgoing, out any) error {
	if err := g.checkOutgoing(o); err != nil {
		return err
	}
	req := g.request(http.MethodPost, "", nil, "")
	req.URL = o.URL
	if o.Body != "" {
		req.Body = []byte(o.Body)
	}
	if _, err := g.Client.JSON(ctx, req, out); err != nil {
		return g.fail(err)
	}
	return nil
}
