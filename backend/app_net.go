package main

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"consen-scribble/internal/git"
	"consen-scribble/internal/netclient"
)

// proxyTTL is how long the effective http.proxy is trusted before git is asked again.
const proxyTTL = 30 * time.Second

// netState is the shared client and the proxy value it was built for.
type netState struct {
	mu     sync.Mutex
	client *netclient.Client
	proxy  string
	root   string
	at     time.Time
}

// netClient returns the app's HTTP client: User-Agent "Consen-Scribble/<version>"
// and git's effective http.proxy (read in the open repository, or in the
// temp dir without one; cached 30 s), else the environment.
func (a *App) netClient() (*netclient.Client, error) {
	a.mu.RLock()
	root := a.root
	a.mu.RUnlock()

	a.net.mu.Lock()
	defer a.net.mu.Unlock()
	if a.net.client != nil && a.net.root == root && time.Since(a.net.at) < proxyTTL {
		return a.net.client, nil
	}
	proxy := a.effectiveProxy(root)
	if a.net.client != nil && a.net.proxy == proxy {
		a.net.root, a.net.at = root, time.Now()
		return a.net.client, nil
	}
	c, err := netclient.New(netclient.Config{UserAgent: "Consen-Scribble/" + version, Proxy: proxy})
	if err != nil {
		return nil, err
	}
	if a.net.client != nil {
		a.net.client.Close() // the old transport's idle connections would linger
	}
	a.net.client, a.net.proxy, a.net.root, a.net.at = c, proxy, root, time.Now()
	return c, nil
}

// effectiveProxy is `git config --get http.proxy`; a git failure means none.
func (a *App) effectiveProxy(root string) string {
	r := &git.Runner{Dir: root}
	if root == "" {
		var err error
		if r, err = git.NoRepoRunner(); err != nil {
			return ""
		}
	}
	ctx, cancel := context.WithTimeout(a.ctx, 5*time.Second)
	defer cancel()
	v, err := r.GitConfigGet(ctx, "", "http.proxy")
	if err != nil || !v.Set {
		return ""
	}
	return strings.TrimSpace(v.Value)
}

// beginNetOp registers a cancellable context for opID (CancelOperation stops
// it) for an operation that only makes HTTP requests. finish releases it and
// reports a cancelled operation as git.ErrCancelled.
func (a *App) beginNetOp(opID string) (ctx context.Context, finish func(error) error) {
	ctx, cancel := context.WithCancel(a.ctx)
	ctx = git.WithOpID(ctx, opID)
	opsMu.Lock()
	ops[opID] = cancel
	opsMu.Unlock()
	return ctx, func(err error) error {
		opsMu.Lock()
		delete(ops, opID)
		opsMu.Unlock()
		cancelled := ctx.Err() != nil && errors.Is(err, context.Canceled)
		cancel()
		if err != nil && cancelled {
			return git.ErrCancelled
		}
		return err
	}
}
