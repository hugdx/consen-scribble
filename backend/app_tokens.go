package main

import (
	"errors"
	"strings"

	"consen-scribble/internal/git"
	"consen-scribble/internal/hosting"
	"consen-scribble/internal/netclient"
	"consen-scribble/internal/settings"
	"consen-scribble/internal/tokens"
)

// maxTokenLen bounds what is accepted as a token (real ones are under 300 bytes).
const maxTokenLen = 4096

// AccountInput is a token the user typed. It comes in through SetHostToken and
// is never returned.
type AccountInput struct {
	Kind  string `json:"kind"`
	URL   string `json:"url"`
	User  string `json:"user"`
	Token string `json:"token"`
}

// HostAccounts lists the saved accounts. The token itself never leaves the
// backend: HasToken and Storage say whether and where it is kept.
func (a *App) HostAccounts() ([]tokens.AccountView, error) {
	f, err := a.settings.Peek()
	if err != nil {
		return nil, err
	}
	out := make([]tokens.AccountView, 0, len(f.Integrations.Accounts))
	for _, acc := range f.Integrations.Accounts {
		v := tokens.AccountView{Kind: acc.Kind, Origin: acc.Origin, User: acc.User, Login: acc.Login}
		secret, st, err := a.tokens.Get(acc.Kind, acc.Origin)
		switch {
		case err == nil && secret != "":
			v.HasToken, v.Storage = true, st
		case errors.Is(err, tokens.ErrNotFound):
		default:
			v.Storage = st // the keyring could not be read: the note says why
		}
		out = append(out, v)
	}
	return out, nil
}

// SetHostToken verifies a token (GitHub: GET /user; the other kinds are stored
// unverified), stores it and saves the account. A failure stores nothing.
func (a *App) SetHostToken(opID string, in AccountInput) (tokens.AccountView, error) {
	token := strings.TrimSpace(in.Token)
	if token == "" {
		return tokens.AccountView{}, errors.New("the token is empty")
	}
	if len(token) > maxTokenLen || strings.ContainsAny(token, "\r\n\x00") {
		return tokens.AccountView{}, errors.New("the token is not valid")
	}
	user := strings.TrimSpace(in.User)
	var origin, login, api string
	var err error
	if in.Kind == tokens.KindGitHub {
		api, origin, err = tokens.GitHubOrigin(in.URL, a.hostServers())
		user = ""
	} else {
		origin, err = tokens.AccountOrigin(in.Kind, in.URL, user)
		if in.Kind != tokens.KindJenkins {
			user = ""
		}
	}
	if err != nil {
		return tokens.AccountView{}, err
	}
	if api != "" {
		client, err := a.netClient()
		if err != nil {
			return tokens.AccountView{}, err
		}
		ctx, finish := a.beginNetOp(opID)
		acct, err := (&hosting.GitHubClient{Client: client, API: api, Auth: netclient.BearerAuth(origin, token)}).User(ctx)
		if err = finish(err); err != nil {
			if errors.Is(err, git.ErrCancelled) {
				return tokens.AccountView{}, err
			}
			return tokens.AccountView{}, errors.New(netclient.Redact(err.Error(), token))
		}
		login = acct.Login
	}
	st, err := a.tokens.Set(in.Kind, origin, token)
	if err != nil {
		return tokens.AccountView{}, err
	}
	acc := settings.HostAccount{Kind: in.Kind, Origin: origin, User: user, Login: login}
	if err := a.settings.SaveIntegrations(func(i *settings.Integrations) error {
		i.Accounts = upsertAccount(i.Accounts, acc)
		return nil
	}); err != nil {
		_ = a.tokens.Delete(in.Kind, origin) // do not leave a token no list shows
		return tokens.AccountView{}, err
	}
	return tokens.AccountView{Kind: acc.Kind, Origin: acc.Origin, User: acc.User, Login: acc.Login, HasToken: true, Storage: st}, nil
}

func upsertAccount(list []settings.HostAccount, acc settings.HostAccount) []settings.HostAccount {
	for i, a := range list {
		if a.Kind == acc.Kind && a.Origin == acc.Origin {
			list[i] = acc
			return list
		}
	}
	return append(list, acc)
}

// RemoveHostToken deletes the token and the saved account. When the keyring
// cannot remove the token the account stays, so the user can try again.
func (a *App) RemoveHostToken(kind, origin string) error {
	if !tokens.ValidKind(kind) {
		return errors.New("unknown account kind")
	}
	if err := a.tokens.Delete(kind, origin); err != nil {
		return err
	}
	return a.settings.SaveIntegrations(func(i *settings.Integrations) error {
		kept := make([]settings.HostAccount, 0, len(i.Accounts))
		for _, acc := range i.Accounts {
			if acc.Kind != kind || acc.Origin != origin {
				kept = append(kept, acc)
			}
		}
		i.Accounts = kept
		return nil
	})
}

// RetryKeyring forgets cached keyring failures (the Hosting page's Refresh).
func (a *App) RetryKeyring() { a.tokens.Retry() }

// authFor is the credential for a request to apiURL of the given kind; the
// zero Auth (anonymous) when there is none or it cannot be read.
func (a *App) authFor(kind, apiURL string) netclient.Auth {
	f, _ := a.settings.Peek()
	return a.tokens.AuthFor(f.Integrations.Accounts, kind, apiURL)
}
