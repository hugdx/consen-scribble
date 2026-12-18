package askpass

import (
	"errors"
	"path/filepath"
	"sort"
	"sync"
)

// ErrNotFound is returned when no passphrase is cached for a key.
var ErrNotFound = errors.New("askpass: not found")

// SessionCache holds key passphrases in memory only, for the lifetime of the
// process. Nothing is persisted; after a restart the user is asked again.
// The zero value is ready to use.
type SessionCache struct {
	mu    sync.Mutex
	items map[string]string
}

// Get returns the cached passphrase for keyPath or ErrNotFound.
func (c *SessionCache) Get(keyPath string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.items[NormalizeKeyPath(keyPath)]
	if !ok {
		return "", ErrNotFound
	}
	return v, nil
}

// Set caches pass for keyPath.
func (c *SessionCache) Set(keyPath, pass string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.items == nil {
		c.items = map[string]string{}
	}
	c.items[NormalizeKeyPath(keyPath)] = pass
}

// Delete forgets the passphrase for keyPath, if any.
func (c *SessionCache) Delete(keyPath string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.items, NormalizeKeyPath(keyPath))
}

// List returns the remembered key paths, sorted; never nil.
func (c *SessionCache) List() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]string, 0, len(c.items))
	for k := range c.items {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Clear forgets every cached passphrase.
func (c *SessionCache) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.items = nil
}

// NormalizeKeyPath returns the cleaned absolute form of p.
func NormalizeKeyPath(p string) string {
	abs, err := filepath.Abs(p)
	if err != nil {
		return filepath.Clean(p)
	}
	return filepath.Clean(abs)
}
