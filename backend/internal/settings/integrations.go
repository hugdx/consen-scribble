package settings

// HostServer is a self-hosted Git server the user configured: GitHub
// Enterprise, GitLab or Gitea. Hosts are matched against remote URLs; WebURL
// is where its web pages live and APIURL, when set, replaces the default API
// base.
type HostServer struct {
	Kind   string   `json:"kind"`
	Hosts  []string `json:"hosts"`
	WebURL string   `json:"webUrl"`
	APIURL string   `json:"apiUrl"`
}
