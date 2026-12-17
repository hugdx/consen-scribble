package main

import (
	"fmt"

	"consen-scribble/internal/hosting"
	"consen-scribble/internal/settings"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// hostServers returns the configured self-hosted servers. A damaged settings
// file gives none (Peek returns the defaults), never an error.
func (a *App) hostServers() []settings.HostServer {
	f, _ := a.settings.Peek()
	return f.Integrations.Servers
}

// HostedRemotes lists the remotes that are on a known host; [] when none.
func (a *App) HostedRemotes() ([]hosting.HostedRemote, error) {
	r, err := a.repo()
	if err != nil {
		return nil, err
	}
	remotes, err := r.ListRemotes(a.ctx)
	if err != nil {
		return nil, err
	}
	return hosting.DescribeRemotes(remotes, a.hostServers()), nil
}

// DefaultHosted is the remote the hosting menu acts on.
type DefaultHosted struct {
	Remote hosting.HostedRemote `json:"remote"`
	Found  bool                 `json:"found"`
}

// DefaultHostedRemote picks the default hosted remote (see hosting.PickDefault).
func (a *App) DefaultHostedRemote() (DefaultHosted, error) {
	list, err := a.HostedRemotes()
	if err != nil {
		return DefaultHosted{}, err
	}
	r, err := a.repo()
	if err != nil {
		return DefaultHosted{}, err
	}
	h, ok := hosting.PickDefault(list, r.DefaultRemote(a.ctx))
	return DefaultHosted{Remote: h, Found: ok}, nil
}

// WebURL builds the web page address of target t on the named remote.
func (a *App) WebURL(remote string, t hosting.WebTarget) (string, error) {
	list, err := a.HostedRemotes()
	if err != nil {
		return "", err
	}
	for _, h := range list {
		if h.Remote == remote {
			return hosting.WebURL(h.Repo, t)
		}
	}
	return "", fmt.Errorf("remote %q is not on a known host", remote)
}

// OpenURL opens an http(s) address in the system browser. Wails drops some
// URLs silently, so the address is made safe for it first or refused.
func (a *App) OpenURL(url string) error {
	if err := hosting.CheckBrowserURL(url); err != nil {
		return err
	}
	s := hosting.OpenerSafe(url)
	if err := hosting.CheckOpenable(s); err != nil {
		return err
	}
	runtime.BrowserOpenURL(a.ctx, s)
	return nil
}
