package tokens

import (
	"errors"
	"strings"

	"consen-scribble/internal/netclient"
	"consen-scribble/internal/settings"
)

// maxTokenLen bounds what is accepted as a token (real ones are under 300 bytes).
const maxTokenLen = 4096

// Accounts is where the saved account list (metadata, never secrets) lives:
// the settings file in the app, a fake in tests.
type Accounts interface {
	Load() ([]settings.HostAccount, error)
	Update(fn func([]settings.HostAccount) []settings.HostAccount) error
}

// Input is a token the user typed, on its way in. It is never returned.
type Input struct {
	Kind, URL, User, Token string
}

// Verify checks a token against its server and returns the login it belongs
// to. api and origin come from GitHubOrigin.
type Verify func(api, origin, token string) (login string, err error)

// redactedError carries a message with the token removed and the original
// error for errors.Is (a cancelled operation stays recognisable).
type redactedError struct {
	msg string
	err error
}

func (r *redactedError) Error() string { return r.msg }
func (r *redactedError) Unwrap() error { return r.err }

// SaveAccount verifies a GitHub token (other kinds are stored unverified),
// saves the account metadata, then stores the token. The metadata goes first:
// storing a token never fails (it falls back to the session), so a failed
// metadata write cannot destroy a token that already worked. A verification
// failure stores nothing.
func (s *Store) SaveAccount(acc Accounts, servers []settings.HostServer, in Input, verify Verify) (AccountView, error) {
	token := strings.TrimSpace(in.Token)
	if token == "" {
		return AccountView{}, errors.New("the token is empty")
	}
	if len(token) > maxTokenLen || strings.ContainsAny(token, "\r\n\x00") {
		return AccountView{}, errors.New("the token is not valid")
	}
	user := strings.TrimSpace(in.User)
	var api, origin, login string
	var err error
	if in.Kind == KindGitHub {
		api, origin, err = GitHubOrigin(in.URL, servers)
		user = ""
	} else {
		origin, err = AccountOrigin(in.Kind, in.URL, user)
		if in.Kind != KindJenkins {
			user = ""
		}
	}
	if err != nil {
		return AccountView{}, err
	}
	if api != "" && verify != nil {
		if login, err = verify(api, origin, token); err != nil {
			return AccountView{}, &redactedError{msg: netclient.Redact(err.Error(), token), err: err}
		}
	}
	a := settings.HostAccount{Kind: in.Kind, Origin: origin, User: user, Login: login}
	if err := acc.Update(func(list []settings.HostAccount) []settings.HostAccount { return upsert(list, a) }); err != nil {
		return AccountView{}, err
	}
	// The user is acting now, so a keyring that failed earlier gets another try.
	s.Retry()
	st, _ := s.Set(in.Kind, origin, token)
	return AccountView{Kind: a.Kind, Origin: a.Origin, User: a.User, Login: a.Login, HasToken: true, Storage: st}, nil
}

func upsert(list []settings.HostAccount, a settings.HostAccount) []settings.HostAccount {
	for i, x := range list {
		if x.Kind == a.Kind && x.Origin == a.Origin {
			list[i] = a
			return list
		}
	}
	return append(list, a)
}

// RemoveAccount deletes the token and the saved account. When the keyring
// cannot be asked (missing, locked, not answering) the account is removed
// anyway and warning carries the keyring's note: a token that stays behind
// there is out of reach of this app, and keeping the account would make it
// impossible to remove.
func (s *Store) RemoveAccount(acc Accounts, kind, origin string) (warning string, err error) {
	if !ValidKind(kind) {
		return "", errors.New("unknown account kind")
	}
	if derr := s.Delete(kind, origin); derr != nil {
		if !errors.Is(derr, ErrUnavailable) {
			return "", derr
		}
		warning = derr.Error()
	}
	err = acc.Update(func(list []settings.HostAccount) []settings.HostAccount {
		kept := make([]settings.HostAccount, 0, len(list))
		for _, x := range list {
			if x.Kind != kind || x.Origin != origin {
				kept = append(kept, x)
			}
		}
		return kept
	})
	if err != nil {
		return "", err
	}
	return warning, nil
}

// Views lists the accounts for the UI: whether and where each token is kept,
// never the token. A keyring that cannot be read shows in Storage.Note.
func (s *Store) Views(list []settings.HostAccount) []AccountView {
	out := make([]AccountView, 0, len(list))
	for _, a := range list {
		v := AccountView{Kind: a.Kind, Origin: a.Origin, User: a.User, Login: a.Login}
		secret, st, err := s.Get(a.Kind, a.Origin)
		switch {
		case err == nil && secret != "":
			v.HasToken, v.Storage = true, st
		case errors.Is(err, ErrNotFound):
		default:
			v.Storage = st
		}
		out = append(out, v)
	}
	return out
}
