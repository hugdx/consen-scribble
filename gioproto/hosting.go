package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"consen-scribble/internal/git"
	"consen-scribble/internal/hosting"
	"consen-scribble/internal/netclient"
	"consen-scribble/internal/settings"
	"consen-scribble/internal/tokens"
)

const version = "gio"

// accountList keeps the account names in the settings file; the tokens
// themselves are in the keyring of the system.
type accountList struct{}

func (accountList) Load() ([]settings.HostAccount, error) {
	f, err := store().Peek()
	return f.Integrations.Accounts, err
}

func (accountList) Update(fn func([]settings.HostAccount) []settings.HostAccount) error {
	return store().SaveIntegrations(func(i *settings.Integrations) error {
		i.Accounts = fn(i.Accounts)
		return nil
	})
}

func hostServers() []settings.HostServer {
	f, _ := store().Peek()
	return f.Integrations.Servers
}

// netClient makes an HTTP client that uses git's proxy setting.
func netClient(ctx context.Context, dir string) (*netclient.Client, error) {
	if dir == "" {
		dir = os.TempDir()
	}
	proxy := ""
	if v, err := (&git.Runner{Dir: dir}).GitConfigGet(ctx, "", "http.proxy"); err == nil && v.Set {
		proxy = strings.TrimSpace(v.Value)
	}
	return netclient.New(netclient.Config{UserAgent: "Consen-Scribble/" + version, Proxy: proxy})
}

// hosted finds the remote on a known host that the hosting menu acts on.
func (m *model) hosted(ctx context.Context) (hosting.HostedRemote, []git.Remote, error) {
	remotes, err := m.git.ListRemotes(ctx)
	if err != nil {
		return hosting.HostedRemote{}, nil, err
	}
	h, ok := hosting.PickDefault(hosting.DescribeRemotes(remotes, hostServers()), m.git.DefaultRemote(ctx))
	if !ok {
		return h, remotes, errors.New(tr("No remote of this repository is on a known host (GitHub, GitLab, Bitbucket, …)."))
	}
	return h, remotes, nil
}

// github is hosted for actions that need the GitHub API.
func (u *ui) github(ctx context.Context, m *model) (*hosting.GitHubClient, hosting.HostedRemote, []git.Remote, error) {
	h, remotes, err := m.hosted(ctx)
	if err != nil {
		return nil, h, nil, err
	}
	if h.Repo.Kind != hosting.GitHub {
		return nil, h, nil, errors.New(trf("This needs a GitHub remote; %s is on %s.", h.Remote, h.Repo.Kind))
	}
	c, err := netClient(ctx, m.root)
	if err != nil {
		return nil, h, nil, err
	}
	list, _ := accountList{}.Load()
	return &hosting.GitHubClient{Client: c, API: h.Repo.APIURL, Auth: u.tokens.AuthFor(list, tokens.KindGitHub, h.Repo.APIURL)}, h, remotes, nil
}

// browseURL opens an http(s) address in the browser.
func browseURL(url string) error {
	if err := hosting.CheckBrowserURL(url); err != nil {
		return err
	}
	s := hosting.OpenerSafe(url)
	if err := hosting.CheckOpenable(s); err != nil {
		return err
	}
	return openDefault(s)
}

// openWeb opens the page of t on the host of the repository.
func (u *ui) openWeb(t hosting.WebTarget) {
	m := u.m
	m.async(func(ctx context.Context) func() {
		h, _, err := m.hosted(ctx)
		if err == nil {
			var url string
			if url, err = hosting.WebURL(h.Repo, t); err == nil {
				err = browseURL(url)
			}
		}
		if err == nil {
			return nil
		}
		return func() { u.showError(tr("Open in the browser"), err) }
	})
}

func (u *ui) openPulls(state string) {
	u.openPageWin(pageWinWideW, pageWinWideH, func(u *ui) page {
		m := u.m
		p := u.newTable("Pull requests ("+state+")", []tableCol{{title: "Number", width: 70}, {title: "State", width: 80}, {title: "Title"}, {title: "Author", width: 130}, {title: "Branch", width: 260}, {title: "Updated", width: 130}}, nil)
		p.load = func(ctx context.Context) ([]tableRow, error) {
			g, h, _, err := u.github(ctx, m)
			if err != nil {
				return nil, err
			}
			var all []hosting.PullRequest
			for page := 1; page <= 5; page++ {
				res, err := g.ListPullRequests(ctx, h.Repo.Owner, h.Repo.Name, state, page)
				if err != nil {
					return nil, err
				}
				if all = append(all, res.Items...); !res.HasMore {
					break
				}
			}
			return rowsOf(all, nil, func(x hosting.PullRequest) []string {
				s := x.State
				if x.Draft {
					s = "draft"
				}
				return []string{strconv.Itoa(x.Number), s, x.Title, x.Author, x.Head + " → " + x.Base, shortDate(x.Updated)}
			})
		}
		p.static = true
		p.detail = func(ctx context.Context, r tableRow) (*diffDoc, error) {
			g, h, _, err := u.github(ctx, m)
			if err != nil {
				return nil, err
			}
			x, err := g.PullRequest(ctx, h.Repo.Owner, h.Repo.Name, r.data.(hosting.PullRequest).Number)
			if err != nil {
				return nil, err
			}
			var b strings.Builder
			fmt.Fprintf(&b, "%s\n\n%s\n\n", x.Title, x.Body)
			for _, c := range x.Comments {
				at := ""
				if c.Path != "" {
					at = fmt.Sprintf(" (%s:%d)", c.Path, c.Line)
				}
				fmt.Fprintf(&b, "---\n%s, %s%s\n%s\n\n", c.Author, shortDate(c.Created), at, c.Body)
			}
			return newTextDoc("", b.String(), false), nil
		}
		p.buttons = func() []button {
			var list []button
			for _, s := range []string{"open", "closed", "all"} {
				list = append(list, button{id: "pr." + s, label: s, primary: s == state, do: func() { u.next = func() { u.closePage(p); u.openPulls(s) } }})
			}
			return append(list, button{id: "pr.new", label: tr("Create pull request…"), do: u.askPull})
		}
		p.open = func(r tableRow) { u.openPullFiles(r.data.(hosting.PullRequest)) }
		p.menu = func(r tableRow) []menuItem {
			x := r.data.(hosting.PullRequest)
			return []menuItem{
				{label: tr("Show the changes"), do: func() { u.openPullFiles(x) }},
				{label: tr("Open in the browser"), disabled: x.URL == "", do: func() {
					if err := browseURL(x.URL); err != nil {
						u.showError(tr("Open in the browser"), err)
					}
				}},
				{label: tr("Fetch as a local branch…"), disabled: m.op != nil, do: func() {
					u.ask(tr("Fetch as a local branch…"), tr("Name"), "pr/"+strconv.Itoa(x.Number), "Fetch", func(name string) {
						m.run("Fetch", func(ctx context.Context, onLine func(string)) (git.OpResult, error) {
							h, _, err := m.hosted(ctx)
							if err != nil {
								return git.OpResult{}, err
							}
							return git.OpResult{}, m.git.FetchPullRequest(ctx, h.Remote, x.Number, name, onLine)
						}, nil)
					})
				}},
			}
		}
		return p
	})
}

func (u *ui) openPullFiles(x hosting.PullRequest) {
	u.openPageWin(pageWinWideW, pageWinWideH, func(u *ui) page {
		m := u.m
		diffs := map[string]git.FileDiff{}
		return u.filesPage(trf("#%d %s", x.Number, x.Title), func(ctx context.Context) ([]git.FileChange, error) {
			g, h, _, err := u.github(ctx, m)
			if err != nil {
				return nil, err
			}
			text, cut, err := g.PullRequestDiff(ctx, h.Repo.Owner, h.Repo.Name, x.Number)
			if err != nil {
				return nil, err
			}
			var out []git.FileChange
			for _, d := range git.ParsePatch(text) {
				f := git.FileChange{Path: d.Path, OldPath: d.OldPath, State: d.State}
				for _, h := range d.Hunks {
					for _, l := range h.Lines {
						switch l.Kind {
						case git.LineAdd:
							f.Added++
						case git.LineDelete:
							f.Deleted++
						}
					}
				}
				d.Raw = ""
				diffs[d.Path] = d
				out = append(out, f)
			}
			if cut {
				m.post(func() { m.note = tr("The diff is too large; only its beginning is shown.") })
			}
			return out, nil
		}, func(_ context.Context, f git.FileChange) (git.FileDiff, error) { return diffs[f.Path], nil })
	})
}

// review shows a request before it is sent. Nothing is sent without this step.
func (u *ui) review(title string, o hosting.Outgoing, send func()) {
	u.openDialog(&dialog{title: title, wide: true, text: tr("This is sent to the server:") + "\n\n" + o.Method + " " + o.URL + "\n\n" + o.Body, ok: tr("Send"),
		do: func(*dialog) bool { send(); return true }})
}

func (u *ui) askPull() {
	m, branch := u.m, u.m.status.Branch
	subject := ""
	if c := m.commit(); c != nil {
		subject = c.Subject
	}
	m.async(func(ctx context.Context) func() {
		g, h, _, err := u.github(ctx, m)
		base, owner, name := "main", "", ""
		if err == nil {
			owner, name = h.Repo.Owner, h.Repo.Name
			var info hosting.RepoInfo
			if info, err = g.Repo(ctx, owner, name); err == nil {
				if base = info.DefaultBranch; info.Parent != nil { // a fork: against the original
					owner, name, base = info.Parent.Owner, info.Parent.Name, info.Parent.DefaultBranch
				}
			}
		}
		return func() {
			if err != nil {
				u.showError(tr("Create pull request…"), err)
				return
			}
			u.openDialog(&dialog{title: tr("Create pull request…"), wide: true, ok: tr("Review"), text: trf("From the pushed branch %s", branch),
				fields: []*dialogField{newField(tr("Repository"), owner+"/"+name), newField(tr("Into the branch"), base), newField(tr("Title"), subject), newText(tr("Description"), "")},
				checks: []*dialogCheck{newCheck("Draft", false)},
				do: func(d *dialog) bool {
					o, n, ok := strings.Cut(strings.TrimSpace(d.value(0)), "/")
					in := hosting.PullRequestInput{BaseOwner: o, BaseName: n, Base: strings.TrimSpace(d.value(1)), Title: strings.TrimSpace(d.value(2)), Body: d.value(3), Head: branch, Draft: d.on(0)}
					if !ok || in.Title == "" || in.Base == "" {
						d.err = tr("Fill in the repository, the branch and the title.")
						return false
					}
					plan, err := g.PlanPullRequest(h.Repo, in)
					if err != nil {
						d.err = err.Error()
						return false
					}
					u.review(tr("Create pull request…"), plan, func() {
						var pr hosting.PullRequest
						m.run("Pull request", simple(func(ctx context.Context) (err error) {
							pr, err = g.CreatePullRequest(ctx, h.Repo, in, plan)
							return err
						}), func() {
							u.openDialog(&dialog{title: "Pull request", text: trf("#%d was created.", pr.Number) + "\n" + pr.URL, ok: tr("Open in the browser"), do: func(*dialog) bool {
								if err := browseURL(pr.URL); err != nil {
									u.showError("Pull request", err)
								}
								return true
							}})
						})
					})
					return true
				}})
		}
	})
}

func (u *ui) askFork() {
	m := u.m
	u.openDialog(&dialog{title: tr("Fork…"), ok: tr("Review"), fields: []*dialogField{newField(tr("Organization (empty: your account)"), ""), newField(tr("Add it as the remote"), "fork")}, do: func(d *dialog) bool {
		org, remote := strings.TrimSpace(d.value(0)), strings.TrimSpace(d.value(1))
		m.async(func(ctx context.Context) func() {
			g, h, remotes, err := u.github(ctx, m)
			var plan hosting.Outgoing
			if err == nil {
				plan, err = g.PlanFork(h.Repo.Owner, h.Repo.Name, org)
			}
			return func() {
				if err != nil {
					u.showError(tr("Fork…"), err)
					return
				}
				u.review(tr("Fork…"), plan, func() {
					m.run("Fork", simple(func(ctx context.Context) error {
						fork, err := g.CreateFork(ctx, h.Repo.Owner, h.Repo.Name, org, plan)
						if err != nil || remote == "" {
							return err
						}
						servers := hostServers()
						hosting.SanitizeGitURLs(&fork, h.Repo, servers)
						addr, err := hosting.ForkTarget(remoteURL(remotes, h.Remote), fork, h.Repo, servers)
						if err == nil {
							err = m.git.AddRemote(ctx, remote, addr)
						}
						if err != nil {
							return errors.New(trf("The fork %s was created, but the remote could not be added: %s", fork.FullName, git.RedactURL(err.Error())))
						}
						return nil
					}), nil)
				})
			}
		})
		return true
	}})
}

func remoteURL(remotes []git.Remote, name string) string {
	for _, r := range remotes {
		if r.Name == name {
			return r.FetchURL
		}
	}
	return ""
}

func (u *ui) addUpstream() {
	m := u.m
	m.async(func(ctx context.Context) func() {
		g, h, remotes, err := u.github(ctx, m)
		var plan hosting.UpstreamPlan
		if err == nil {
			var info hosting.RepoInfo
			if info, err = g.Repo(ctx, h.Repo.Owner, h.Repo.Name); err == nil {
				plan, err = hosting.PlanUpstream(info, remotes, remoteURL(remotes, h.Remote), h.Repo, hostServers())
			}
		}
		return func() {
			title := tr("Add the original repository as remote")
			switch {
			case err != nil:
				u.showError(title, err)
			case plan.Exists:
				u.openDialog(&dialog{title: title, text: trf("%s is already the remote %s.", plan.Parent, plan.Name)})
			default:
				u.openDialog(&dialog{title: title, text: plan.Name + "\n" + git.RedactURL(plan.URL), ok: tr("Add"), do: func(*dialog) bool {
					u.runSimple(title, func(ctx context.Context) error { return m.git.AddRemote(ctx, plan.Name, plan.URL) })
					return true
				}})
			}
		}
	})
}

// accountsTable lists the saved GitHub tokens and the self-hosted servers.
func (u *ui) accountsTable() *tablePage {
	m := u.m
	p := u.newTable(tr("GitHub accounts and servers"), []tableCol{{title: "Kind", width: 120}, {title: "Server", width: 320}, {title: "User", width: 160}, {title: "Details"}}, func(context.Context) ([]tableRow, error) {
		f, err := store().Peek()
		rows, _ := rowsOf(u.tokens.Views(f.Integrations.Accounts), nil, func(a tokens.AccountView) []string {
			where := tr("no token")
			if a.HasToken {
				where = trf("token kept in: %s", a.Storage.Where)
			}
			return []string{tr("account") + " " + a.Kind, a.Origin, a.Login + a.User, strings.TrimSpace(where + " " + a.Storage.Note)}
		})
		more, _ := rowsOf(f.Integrations.Servers, nil, func(s settings.HostServer) []string {
			return []string{tr("server") + " " + s.Kind, s.WebURL, "", s.APIURL}
		})
		return append(rows, more...), err
	})
	p.note = tr("Tokens are kept in the keyring of the system, never in the settings file.")
	p.buttons = func() []button {
		return []button{
			{id: "acc.server", label: tr("Add server…"), do: func() {
				kind := &dialogChoice{label: tr("Kind"), options: []choice{{"github", "GitHub Enterprise"}, {"gitlab", "GitLab"}, {"gitea", "Gitea"}}, value: "github"}
				u.openDialog(&dialog{title: tr("Add server…"), ok: tr("Save"), choices: []*dialogChoice{kind},
					fields: []*dialogField{newField(tr("Host names, separated by spaces"), ""), newField(tr("Web address"), "https://"), newField(tr("API address (GitHub Enterprise)"), "")},
					do: func(d *dialog) bool {
						s := settings.HostServer{Kind: kind.value, Hosts: strings.Fields(d.value(0)), WebURL: strings.TrimSpace(d.value(1)), APIURL: strings.TrimSpace(d.value(2))}
						if err := store().SaveIntegrations(func(i *settings.Integrations) error { i.Servers = append(i.Servers, s); return nil }); err != nil {
							d.err = err.Error()
							return false
						}
						p.reload()
						return true
					}})
			}},
			{id: "acc.add", label: tr("Add GitHub token…"), primary: true, do: func() {
				token := newField("Token", "")
				token.editor.Mask = '•'
				u.openDialog(&dialog{title: tr("Add GitHub token…"), text: tr("The token is checked with the server and then saved in the keyring."), ok: tr("Save"),
					fields: []*dialogField{newField(tr("Server (empty: github.com)"), ""), token}, do: func(d *dialog) bool {
						in := tokens.Input{Kind: tokens.KindGitHub, URL: strings.TrimSpace(d.value(0)), Token: d.value(1)}
						m.async(func(ctx context.Context) func() {
							_, err := u.tokens.SaveAccount(accountList{}, hostServers(), in, func(api, origin, token string) (string, error) {
								c, err := netClient(ctx, m.root)
								if err != nil {
									return "", err
								}
								a, err := (&hosting.GitHubClient{Client: c, API: api, Auth: netclient.BearerAuth(origin, token)}).User(ctx)
								return a.Login, err
							})
							return func() {
								if err != nil {
									d.err = err.Error()
									return
								}
								u.closeDialog(d)
								p.reload()
							}
						})
						return false // closed once the token was accepted
					}})
			}},
		}
	}
	p.menu = func(r tableRow) []menuItem {
		return []menuItem{{label: tr("Delete…"), danger: true, do: func() {
			u.confirm(tr("Delete"), trf("Delete %s?", r.cells[0]+" "+r.cells[1]), tr("Delete"), func() {
				m.async(func(context.Context) func() {
					var err error
					switch x := r.data.(type) {
					case tokens.AccountView:
						_, err = u.tokens.RemoveAccount(accountList{}, x.Kind, x.Origin)
					case settings.HostServer:
						err = store().SaveIntegrations(func(i *settings.Integrations) error {
							kept := []settings.HostServer{}
							for _, s := range i.Servers {
								if s.WebURL != x.WebURL || s.Kind != x.Kind {
									kept = append(kept, s)
								}
							}
							i.Servers = kept
							return nil
						})
					}
					return func() {
						if err != nil {
							u.showError(tr("Delete"), err)
						}
						p.reload()
					}
				})
			})
		}}}
	}
	return p
}
