package avatar

import (
	"container/list"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"consen-scribble/internal/settings"
)

const (
	// MaxAge is how long a cached image is served; MissAge how long a 404 is remembered.
	MaxAge  = 7 * 24 * time.Hour
	MissAge = 24 * time.Hour
	// MaxBytes is the disk cap; eviction brings the total down to lowWater.
	MaxBytes = 20 << 20
	lowWater = 16 << 20
	// MaxImage is the largest accepted avatar.
	MaxImage = 1 << 20

	failBackoff = 5 * time.Minute
	lruSize     = 256
	maxFetches  = 4
	missExt     = ".miss"
)

// ErrNoAvatar means there is no usable avatar for the URL (a miss, a failure,
// a refused body or no cache folder).
var ErrNoAvatar = errors.New("no avatar")

// Fetcher downloads url. status is the HTTP status; err is only for
// transport failures (a non-2xx answer is a status with a nil error).
type Fetcher func(ctx context.Context, url string) (body []byte, status int, err error)

var imageExts = map[string]string{
	"image/png": ".png", "image/jpeg": ".jpg", "image/gif": ".gif", "image/webp": ".webp",
}

var extTypes = map[string]string{
	".png": "image/png", ".jpg": "image/jpeg", ".gif": "image/gif", ".webp": "image/webp",
}

// DefaultDir is <user cache dir>/consen-scribble/avatars, or "" when the
// system has no cache dir.
func DefaultDir() string {
	d, err := os.UserCacheDir()
	if err != nil || d == "" {
		return ""
	}
	return filepath.Join(d, "consen-scribble", "avatars")
}

type memEntry struct {
	key  string
	data []byte
	ct   string
	at   time.Time
}

type flight struct {
	done chan struct{}
	data []byte
	ct   string
	err  error
}

// Cache is the avatar disk cache with a small in-memory LRU in front.
// Entries are named sha256(url) + extension; the file mtime is the fetch time.
type Cache struct {
	// Now is the clock for expiry and eviction order; set it before first use.
	Now func() time.Time

	dir   string
	fetch Fetcher
	sem   chan struct{}

	mu       sync.Mutex
	lru      *list.List
	mem      map[string]*list.Element
	inflight map[string]*flight
	backoff  map[string]time.Time
}

// NewCache returns a cache in dir. An empty dir disables it: Get never
// fetches and always answers ErrNoAvatar.
func NewCache(dir string, fetch Fetcher) *Cache {
	return &Cache{
		Now: time.Now, dir: dir, fetch: fetch, sem: make(chan struct{}, maxFetches),
		lru: list.New(), mem: map[string]*list.Element{},
		inflight: map[string]*flight{}, backoff: map[string]time.Time{},
	}
}

func keyOf(url string) string {
	s := sha256.Sum256([]byte(url))
	return hex.EncodeToString(s[:])
}

// Get returns the image for url, from memory, disk or the fetcher.
func (c *Cache) Get(ctx context.Context, url string) ([]byte, string, error) {
	if c.dir == "" {
		return nil, "", ErrNoAvatar
	}
	key := keyOf(url)

	c.mu.Lock()
	now := c.Now()
	if until, ok := c.backoff[key]; ok {
		if now.Before(until) {
			c.mu.Unlock()
			return nil, "", ErrNoAvatar
		}
		delete(c.backoff, key)
	}
	if e := c.memGet(key, now); e != nil {
		c.mu.Unlock()
		return e.data, e.ct, nil
	}
	if data, ct, miss, ok := c.readDisk(key, now); ok {
		c.mu.Unlock()
		if miss {
			return nil, "", ErrNoAvatar
		}
		return data, ct, nil
	}
	if f, ok := c.inflight[key]; ok {
		c.mu.Unlock()
		select {
		case <-f.done:
			return f.data, f.ct, f.err
		case <-ctx.Done():
			return nil, "", ctx.Err()
		}
	}
	f := &flight{done: make(chan struct{})}
	c.inflight[key] = f
	c.mu.Unlock()

	// A cancelled first caller must not fail the callers waiting on it.
	f.data, f.ct, f.err = c.load(context.WithoutCancel(ctx), key, url)
	c.mu.Lock()
	delete(c.inflight, key)
	c.mu.Unlock()
	close(f.done)
	return f.data, f.ct, f.err
}

func (c *Cache) load(ctx context.Context, key, url string) ([]byte, string, error) {
	c.sem <- struct{}{}
	body, status, err := c.fetch(ctx, url)
	<-c.sem

	switch {
	case err != nil:
		c.fail(key)
		return nil, "", ErrNoAvatar
	case status == http.StatusNotFound || status == http.StatusGone:
		c.store(key, missExt, nil, "")
		return nil, "", ErrNoAvatar
	case status != http.StatusOK || len(body) == 0 || len(body) > MaxImage:
		c.fail(key)
		return nil, "", ErrNoAvatar
	}
	ct := http.DetectContentType(body)
	ext, ok := imageExts[ct]
	if !ok {
		c.fail(key)
		return nil, "", ErrNoAvatar
	}
	c.store(key, ext, body, ct)
	return body, ct, nil
}

func (c *Cache) fail(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.Now()
	if len(c.backoff) > 1024 {
		for k, t := range c.backoff {
			if !now.Before(t) {
				delete(c.backoff, k)
			}
		}
	}
	c.backoff[key] = now.Add(failBackoff)
}

// memGet returns a fresh in-memory entry (caller holds mu).
func (c *Cache) memGet(key string, now time.Time) *memEntry {
	el, ok := c.mem[key]
	if !ok {
		return nil
	}
	e := el.Value.(*memEntry)
	if now.Sub(e.at) >= MaxAge {
		c.lru.Remove(el)
		delete(c.mem, key)
		return nil
	}
	c.lru.MoveToFront(el)
	return e
}

func (c *Cache) memPut(e *memEntry) {
	if el, ok := c.mem[e.key]; ok {
		c.lru.Remove(el)
	}
	c.mem[e.key] = c.lru.PushFront(e)
	for c.lru.Len() > lruSize {
		old := c.lru.Back()
		c.lru.Remove(old)
		delete(c.mem, old.Value.(*memEntry).key)
	}
}

func (c *Cache) memDrop(key string) {
	if el, ok := c.mem[key]; ok {
		c.lru.Remove(el)
		delete(c.mem, key)
	}
}

// readDisk looks for a fresh file for key (caller holds mu). Anything that
// is not a regular file (a symlink, a directory) is ignored, never followed.
func (c *Cache) readDisk(key string, now time.Time) (data []byte, ct string, miss, ok bool) {
	for ext, typ := range extTypes {
		p := filepath.Join(c.dir, key+ext)
		fi, err := os.Lstat(p)
		if err != nil || !fi.Mode().IsRegular() || now.Sub(fi.ModTime()) >= MaxAge {
			continue
		}
		f, err := os.Open(p)
		if err != nil {
			continue
		}
		b, err := io.ReadAll(io.LimitReader(f, MaxImage+1))
		f.Close()
		if err != nil || len(b) > MaxImage || http.DetectContentType(b) != typ {
			continue
		}
		c.memPut(&memEntry{key: key, data: b, ct: typ, at: fi.ModTime()})
		return b, typ, false, true
	}
	p := filepath.Join(c.dir, key+missExt)
	if fi, err := os.Lstat(p); err == nil && fi.Mode().IsRegular() && now.Sub(fi.ModTime()) < MissAge {
		return nil, "", true, true
	}
	return nil, "", false, false
}

// store writes the entry atomically, then trims the cache to its cap.
func (c *Cache) store(key, ext string, data []byte, ct string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.Now()
	c.memDrop(key)
	for e := range extTypes {
		if e != ext {
			_ = os.Remove(filepath.Join(c.dir, key+e))
		}
	}
	if ext != missExt {
		_ = os.Remove(filepath.Join(c.dir, key+missExt))
	}
	p := filepath.Join(c.dir, key+ext)
	if err := settings.WriteAtomic(p, data, 0o600); err != nil {
		return // not cached; the caller still gets the image
	}
	_ = os.Chtimes(p, now, now)
	if ext != missExt {
		c.memPut(&memEntry{key: key, data: data, ct: ct, at: now})
	}
	c.evict()
}

type diskFile struct {
	name string
	size int64
	mod  time.Time
}

// scan lists the cache's own regular files.
func (c *Cache) scan() ([]diskFile, error) {
	es, err := os.ReadDir(c.dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []diskFile
	for _, e := range es {
		ext := filepath.Ext(e.Name())
		if _, ok := extTypes[ext]; !ok && ext != missExt {
			continue
		}
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		fi, err := os.Lstat(filepath.Join(c.dir, e.Name()))
		if err != nil || !fi.Mode().IsRegular() {
			continue
		}
		out = append(out, diskFile{e.Name(), fi.Size(), fi.ModTime()})
	}
	return out, nil
}

// evict deletes the oldest files once the total is over MaxBytes, down to
// lowWater (caller holds mu).
func (c *Cache) evict() {
	fs, err := c.scan()
	if err != nil {
		return
	}
	var total int64
	for _, f := range fs {
		total += f.size
	}
	if total <= MaxBytes {
		return
	}
	sort.Slice(fs, func(i, j int) bool {
		if !fs[i].mod.Equal(fs[j].mod) {
			return fs[i].mod.Before(fs[j].mod)
		}
		return fs[i].name < fs[j].name
	})
	for _, f := range fs {
		if total <= lowWater {
			break
		}
		if os.Remove(filepath.Join(c.dir, f.name)) == nil {
			total -= f.size
			c.memDrop(strings.TrimSuffix(f.name, filepath.Ext(f.name)))
		}
	}
}

// CacheInfo describes the cache for the settings page.
type CacheInfo struct {
	Dir   string `json:"dir"`
	Files int    `json:"files"`
	Bytes int64  `json:"bytes"`
}

// Info counts the cached files. Dir is "" when there is no cache folder.
func (c *Cache) Info() (CacheInfo, error) {
	if c.dir == "" {
		return CacheInfo{}, nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	fs, err := c.scan()
	info := CacheInfo{Dir: c.dir}
	for _, f := range fs {
		info.Files++
		info.Bytes += f.size
	}
	return info, err
}

// Clear deletes every cached file and forgets failures.
func (c *Cache) Clear() error {
	if c.dir == "" {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.lru.Init()
	c.mem = map[string]*list.Element{}
	c.backoff = map[string]time.Time{}
	fs, err := c.scan()
	if err != nil {
		return err
	}
	var first error
	for _, f := range fs {
		if err := os.Remove(filepath.Join(c.dir, f.name)); err != nil && !os.IsNotExist(err) && first == nil {
			first = err
		}
	}
	return first
}
