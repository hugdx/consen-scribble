package main

import (
	"consen-scribble/internal/hosting"
	"consen-scribble/internal/netclient"
	"consen-scribble/internal/settings"
	"consen-scribble/internal/tokens"
)

// AccountInput is a token the user typed. It comes in through SetHostToken and
// is never returned.
type AccountInput struct {
	Kind  string `json:"kind"`
	URL   string `json:"url"`
	User  string `json:"user"`
	Token string `json:"token"`
}

// settingsAccounts keeps the account list in settings.json.
type settingsAccounts struct{ s *settings.Store }

func (a settingsAccounts) Load() ([]settings.HostAccount, error) {
	f, err := a.s.Peek()
	if err != nil {
		return nil, err
	}
	return f.Integrations.Accounts, nil
}

func (a settingsAccounts) Update(fn func([]settings.HostAccount) []settings.HostAccount) error {
	return a.s.SaveIntegrations(func(i *settings.Integrations) error {
		i.Accounts = fn(i.Accounts)
		return nil
	})
}

// HostAccounts lists the saved accounts. The token itself never leaves the
// backend: HasToken and Storage say whether and where it is kept.
func (a *App) HostAccounts() ([]tokens.AccountView, error) {
	list, err := settingsAccounts{a.settings}.Load()
	if err != nil {
		return nil, err
	}
	return a.tokens.Views(list), nil
}

// SetHostToken verifies a token (GitHub: GET /user; the other kinds are stored
// unverified), saves the account and stores the token (tokens.Store.SaveAccount).
func (a *App) SetHostToken(opID string, in AccountInput) (tokens.AccountView, error) {
	verify := func(api, origin, token string) (string, error) {
		client, err := a.netClient()
		if err != nil {
			return "", err
		}
		ctx, finish := a.beginNetOp(opID)
		acct, err := (&hosting.GitHubClient{Client: client, API: api, Auth: netclient.BearerAuth(origin, token)}).User(ctx)
		if err = finish(err); err != nil {
			return "", err
		}
		return acct.Login, nil
	}
	v, err := a.tokens.SaveAccount(settingsAccounts{a.settings}, a.hostServers(), tokens.Input(in), verify)
	a.builds.Reset() // a fixed token must not keep showing a cached 401
	return v, err
}

// RemoveHostToken deletes the token and the saved account. A keyring that
// cannot be reached does not keep the account: its note comes back as the
// warning (empty when the removal was complete).
func (a *App) RemoveHostToken(kind, origin string) (string, error) {
	w, err := a.tokens.RemoveAccount(settingsAccounts{a.settings}, kind, origin)
	a.builds.Reset()
	return w, err
}

// RetryKeyring forgets a remembered keyring failure (the Hosting page's Refresh).
func (a *App) RetryKeyring() {
	a.tokens.Retry()
	a.builds.Reset() // a cached answer may have been fetched without the token
}

// authFor is the credential for a request to apiURL of the given kind; the
// zero Auth (anonymous) when there is none or it cannot be read.
func (a *App) authFor(kind, apiURL string) netclient.Auth {
	list, _ := settingsAccounts{a.settings}.Load()
	return a.tokens.AuthFor(list, kind, apiURL)
}
