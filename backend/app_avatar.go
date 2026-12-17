package main

import (
	"context"
	"errors"
	"net/http"
	"time"

	"consen-scribble/internal/avatar"
	"consen-scribble/internal/netclient"
	"consen-scribble/internal/settings"
)

// avatarTimeout bounds one avatar download.
const avatarTimeout = 10 * time.Second

// avatarHandler is served by the asset middleware. Avatars are off until the
// integrations say otherwise.
func (a *App) avatarHandler() http.Handler {
	return avatar.Handler(func() settings.Avatars {
		if p := a.avatars.Load(); p != nil {
			return *p
		}
		return settings.Avatars{Provider: "off"}
	}, a.avatarCache)
}

// refreshAvatarPrefs loads the provider choice without touching the file.
func (a *App) refreshAvatarPrefs() {
	prefs := settings.Avatars{Provider: "off"}
	if f, err := a.settings.Peek(); err == nil {
		// A hand-edited file may hold anything: only a valid choice is used.
		if clean, err := settings.ValidateIntegrations(settings.Integrations{Avatars: f.Integrations.Avatars}); err == nil {
			prefs = clean.Avatars
		}
	}
	a.avatars.Store(&prefs)
}

// fetchAvatar downloads one avatar. An HTTP error answer is a status, not an
// error: the cache turns 404 into a remembered miss. It is not logged.
func (a *App) fetchAvatar(ctx context.Context, url string) ([]byte, int, error) {
	c, err := a.netClient()
	if err != nil {
		return nil, 0, err
	}
	resp, err := c.Do(ctx, netclient.Request{
		URL: url, Accept: "image/png,image/jpeg,image/gif,image/webp",
		MaxBytes: avatar.MaxImage, Timeout: avatarTimeout, NoLog: true,
	})
	var he *netclient.HTTPError
	if errors.As(err, &he) {
		return nil, he.Status, nil
	}
	if err != nil {
		return nil, 0, err
	}
	return resp.Body, resp.Status, nil
}

// AvatarCacheInfo reports the avatar cache folder, file count and size.
func (a *App) AvatarCacheInfo() (avatar.CacheInfo, error) { return a.avatarCache.Info() }

// ClearAvatarCache deletes every cached avatar.
func (a *App) ClearAvatarCache() error { return a.avatarCache.Clear() }
