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
	"sync/atomic"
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
	maxMemBytes = 16 << 20 // the in-memory LRU holds at most this many image bytes
	missExt     = ".miss"
	staleTmp    = time.Hour // a leftover temp file older than this is deleted

	// MaxFetches downloads run at once; MaxQueue more may wait for a slot.
	// Past that Get answers ErrNoAvatar at once, so an offline machine with
	// a long commit list cannot pile up goroutines.
	MaxFetches = 4
	MaxQueue   = 64
	queueWait  = 30 * time.Second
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
	gen  uint64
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
	queue atomic.Int64 // fetches waiting for a slot

	mu       sync.Mutex
	gen      uint64 // bumped by Clear: a fetch started before it is not stored
	lru      *list.List
	memBytes int
	mem      map[string]*list.Element
	misses   map[string]time.Time // misses that could not be written to disk
	inflight map[string]*flight
	backoff  map[string]time.Time
}

// NewCache returns a cache in dir. An empty dir disables it: Get never
// fetches and always answers ErrNoAvatar.
func NewCache(dir string, fetch Fetcher) *Cache {
	return &Cache{
		Now: time.Now, dir: dir, fetch: fetch, sem: make(chan struct{}, MaxFetches),
		lru: list.New(), mem: map[string]*list.Element{},
		misses: map[string]time.Time{}, inflight: map[string]*flight{}, backoff: map[string]time.Time{},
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
	if at, ok := c.misses[key]; ok {
		if now.Sub(at) < MissAge {
			c.mu.Unlock()
			return nil, "", ErrNoAvatar
		}
		delete(c.misses, key)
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
	f := &flight{done: make(chan struct{}), gen: c.gen}
	c.inflight[key] = f
	c.mu.Unlock()

	// A cancelled first caller must not fail the callers waiting on it.
	f.data, f.ct, f.err = c.load(context.WithoutCancel(ctx), key, url, f.gen)
	c.mu.Lock()
	delete(c.inflight, key)
	c.mu.Unlock()
	close(f.done)
	return f.data, f.ct, f.err
}

func (c *Cache) load(ctx context.Context, key, url string, gen uint64) ([]byte, string, error) {
	if c.queue.Add(1) > MaxQueue {
		c.queue.Add(-1)
		return nil, "", ErrNoAvatar // too many waiting: nothing is remembered, a later request retries
	}
	wait, cancel := context.WithTimeout(ctx, queueWait)
	select {
	case c.sem <- struct{}{}:
		c.queue.Add(-1)
		cancel()
	case <-wait.Done():
		c.queue.Add(-1)
		cancel()
		return nil, "", ErrNoAvatar
	}
	body, status, err := c.fetch(ctx, url)
	<-c.sem

	switch {
	case err != nil:
		c.fail(key, gen)
		return nil, "", ErrNoAvatar
	case status == http.StatusNotFound || status == http.StatusGone:
		c.store(key, missExt, nil, "", gen)
		return nil, "", ErrNoAvatar
	case status != http.StatusOK || len(body) == 0 || len(body) > MaxImage:
		c.fail(key, gen)
		return nil, "", ErrNoAvatar
	}
	ct := http.DetectContentType(body)
	ext, ok := imageExts[ct]
	if !ok {
		c.fail(key, gen)
		return nil, "", ErrNoAvatar
	}
	c.store(key, ext, body, ct, gen)
	return body, ct, nil
}

func (c *Cache) fail(key string, gen uint64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if gen != c.gen {
		return
	}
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
		c.memRemove(el)
		return nil
	}
	c.lru.MoveToFront(el)
	return e
}

func (c *Cache) memRemove(el *list.Element) {
	e := el.Value.(*memEntry)
	c.lru.Remove(el)
	delete(c.mem, e.key)
	c.memBytes -= len(e.data)
}

// memPut keeps at most lruSize entries and maxMemBytes of image data.
func (c *Cache) memPut(e *memEntry) {
	c.memDrop(e.key)
	c.mem[e.key] = c.lru.PushFront(e)
	c.memBytes += len(e.data)
	for c.lru.Len() > 1 && (c.lru.Len() > lruSize || c.memBytes > maxMemBytes) {
		c.memRemove(c.lru.Back())
	}
}

func (c *Cache) memDrop(key string) {
	if el, ok := c.mem[key]; ok {
		c.memRemove(el)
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
func (c *Cache) store(key, ext string, data []byte, ct string, gen uint64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if gen != c.gen {
		return // Clear ran while this was downloading
	}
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
	// Memory keeps the entry even when the disk refuses it, so an unwritable
	// folder does not turn every request into a download.
	if ext == missExt {
		c.misses[key] = now
	} else {
		c.memPut(&memEntry{key: key, data: data, ct: ct, at: now})
	}
	if err := settings.WriteAtomic(p, data, 0o600); err != nil {
		return
	}
	_ = os.Chtimes(p, now, now)
	delete(c.misses, key)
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
		name := e.Name()
		fi, err := os.Lstat(filepath.Join(c.dir, name))
		if err != nil || !fi.Mode().IsRegular() {
			continue
		}
		if isTemp(name) {
			if c.Now().Sub(fi.ModTime()) > staleTmp {
				_ = os.Remove(filepath.Join(c.dir, name))
			}
			continue
		}
		ext := filepath.Ext(name)
		if _, ok := extTypes[ext]; !ok && ext != missExt {
			continue
		}
		if strings.HasPrefix(name, ".") {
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
	c.gen++
	c.lru.Init()
	c.memBytes = 0
	c.mem = map[string]*list.Element{}
	c.misses = map[string]time.Time{}
	c.backoff = map[string]time.Time{}
	fs, err := c.scan()
	if err != nil {
		return err
	}
	var first error
	if es, err := os.ReadDir(c.dir); err == nil {
		for _, e := range es {
			if isTemp(e.Name()) {
				_ = os.Remove(filepath.Join(c.dir, e.Name()))
			}
		}
	}
	for _, f := range fs {
		if err := os.Remove(filepath.Join(c.dir, f.name)); err != nil && !os.IsNotExist(err) && first == nil {
			first = err
		}
	}
	return first
}

// isTemp matches the temp files settings.WriteAtomic leaves after a crash.
func isTemp(name string) bool {
	return strings.HasPrefix(name, ".") && strings.Contains(name, ".consen-") && strings.HasSuffix(name, ".tmp")
}
