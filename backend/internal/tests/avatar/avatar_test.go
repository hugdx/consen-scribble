package avatartests

import (
	"bytes"
	"context"
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	. "consen-scribble/internal/avatar"
	"consen-scribble/internal/settings"
)

var pngSig = []byte("\x89PNG\r\n\x1a\n")

// pngOf is a body that sniffs as image/png and is exactly n bytes long.
func pngOf(n int) []byte {
	b := make([]byte, n)
	copy(b, pngSig)
	return b
}

type fake struct {
	calls  atomic.Int64
	body   []byte
	status int
	err    error
	delay  time.Duration
	last   atomic.Value
}

func (f *fake) fetch(_ context.Context, url string) ([]byte, int, error) {
	f.calls.Add(1)
	f.last.Store(url)
	if f.delay > 0 {
		time.Sleep(f.delay)
	}
	st := f.status
	if st == 0 {
		st = 200
	}
	return f.body, st, f.err
}

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *clock) add(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

func newClock() *clock { return &clock{t: time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)} }

func gravatar() settings.Avatars { return settings.Avatars{Provider: "gravatar"} }

func get(h http.Handler, query string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", Path+"?"+query, nil))
	return w
}

func files(t *testing.T, dir string) []string {
	t.Helper()
	es, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	var out []string
	for _, e := range es {
		out = append(out, e.Name())
	}
	return out
}

func TestSourceURL(t *testing.T) {
	sum := sha256.Sum256([]byte("me@example.com"))
	u, ok := SourceURL(gravatar(), " Me@Example.COM ", 40)
	want := "https://gravatar.com/avatar/" + hex.EncodeToString(sum[:]) + "?s=64&d=404"
	if !ok || u != want {
		t.Fatalf("got %q %v, want %q", u, ok, want)
	}
	md := md5.Sum([]byte("me@example.com"))
	u, ok = SourceURL(settings.Avatars{Provider: "custom", CustomURL: "https://a/{md5}/{size}?e={email}"}, "Me@example.com", 40)
	want = "https://a/" + hex.EncodeToString(md[:]) + "/64?e=me%40example.com"
	if !ok || u != want {
		t.Fatalf("got %q %v, want %q", u, ok, want)
	}
	for _, p := range []settings.Avatars{{Provider: "off"}, {Provider: "initials"}, {}} {
		if _, ok := SourceURL(p, "a@b", 32); ok {
			t.Errorf("%q must give no URL", p.Provider)
		}
	}
	if _, ok := SourceURL(gravatar(), "  ", 32); ok {
		t.Error("empty e-mail must give no URL")
	}
}

func TestNormalizeEmail(t *testing.T) {
	if got := NormalizeEmail("  A@B.Com\t"); got != "a@b.com" {
		t.Fatal(got)
	}
}

func TestBucket(t *testing.T) {
	for in, want := range map[int]int{1: 32, 32: 32, 33: 64, 64: 64, 65: 128, 500: 128, 0: 32, -3: 32} {
		if got := Bucket(in); got != want {
			t.Errorf("Bucket(%d) = %d, want %d", in, got, want)
		}
	}
}

func TestOffAndInitialsMakeNoRequests(t *testing.T) {
	for _, prov := range []string{"off", "initials"} {
		dir := t.TempDir()
		f := &fake{body: pngOf(100)}
		h := Handler(func() settings.Avatars { return settings.Avatars{Provider: prov} }, NewCache(dir, f.fetch))
		w := get(h, "email=a@b&size=32")
		if w.Code != 404 || f.calls.Load() != 0 || len(files(t, dir)) != 0 {
			t.Fatalf("%s: code %d calls %d files %v", prov, w.Code, f.calls.Load(), files(t, dir))
		}
	}
}

func TestServesAndCaches(t *testing.T) {
	dir := t.TempDir()
	f := &fake{body: pngOf(100)}
	h := Handler(gravatar, NewCache(dir, f.fetch))
	w := get(h, "email=a@b.c&size=32")
	if w.Code != 200 || w.Header().Get("Content-Type") != "image/png" || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("%d %v", w.Code, w.Header())
	}
	if w.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("missing nosniff")
	}
	if !bytes.Equal(w.Body.Bytes(), f.body) {
		t.Fatal("body differs")
	}
	if w := get(h, "email=a@b.c&size=32"); w.Code != 200 || f.calls.Load() != 1 {
		t.Fatalf("second request: %d, calls %d", w.Code, f.calls.Load())
	}
	h2 := Handler(gravatar, NewCache(dir, f.fetch))
	if w := get(h2, "email=a@b.c&size=32"); w.Code != 200 || f.calls.Load() != 1 {
		t.Fatalf("from disk: %d, calls %d", w.Code, f.calls.Load())
	}
	if u := f.last.Load().(string); !strings.HasPrefix(u, "https://gravatar.com/avatar/") || !strings.HasSuffix(u, "?s=32&d=404") {
		t.Fatal(u)
	}
}

func TestMissCached(t *testing.T) {
	dir := t.TempDir()
	f := &fake{status: 404}
	h := Handler(gravatar, NewCache(dir, f.fetch))
	if w := get(h, "email=a@b.c&size=32"); w.Code != 404 {
		t.Fatal(w.Code)
	}
	if w := get(h, "email=a@b.c&size=32"); w.Code != 404 || f.calls.Load() != 1 {
		t.Fatalf("code %d calls %d", w.Code, f.calls.Load())
	}
	miss := false
	for _, n := range files(t, dir) {
		miss = miss || strings.HasSuffix(n, ".miss")
	}
	if !miss {
		t.Fatalf("no .miss file in %v", files(t, dir))
	}
	// 410 is a miss too.
	f2 := &fake{status: 410}
	h = Handler(gravatar, NewCache(t.TempDir(), f2.fetch))
	get(h, "email=a@b.c&size=32")
	get(h, "email=a@b.c&size=32")
	if f2.calls.Load() != 1 {
		t.Fatal("410 not cached as a miss")
	}
}

func TestExpiry(t *testing.T) {
	clk := newClock()
	f := &fake{body: pngOf(100)}
	c := NewCache(t.TempDir(), f.fetch)
	c.Now = clk.now
	if _, _, err := c.Get(context.Background(), "https://x/1"); err != nil {
		t.Fatal(err)
	}
	clk.add(6 * 24 * time.Hour)
	c.Get(context.Background(), "https://x/1")
	if f.calls.Load() != 1 {
		t.Fatalf("fresh image refetched: %d", f.calls.Load())
	}
	clk.add(2 * 24 * time.Hour) // 8 days after the fetch
	if _, _, err := c.Get(context.Background(), "https://x/1"); err != nil || f.calls.Load() != 2 {
		t.Fatalf("expired image: err %v calls %d", err, f.calls.Load())
	}

	m := &fake{status: 404}
	c = NewCache(t.TempDir(), m.fetch)
	c.Now = clk.now
	c.Get(context.Background(), "https://x/2")
	clk.add(23 * time.Hour)
	c.Get(context.Background(), "https://x/2")
	if m.calls.Load() != 1 {
		t.Fatal("fresh miss refetched")
	}
	clk.add(2 * 24 * time.Hour)
	c.Get(context.Background(), "https://x/2")
	if m.calls.Load() != 2 {
		t.Fatalf("expired miss not refetched: %d", m.calls.Load())
	}
}

func TestRejectsNonImage(t *testing.T) {
	big := pngOf(2 << 20)
	for name, body := range map[string][]byte{
		"svg":  []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>1</script></svg>`),
		"html": []byte("<html><body>hi</body></html>"),
		"2MiB": big,
	} {
		dir := t.TempDir()
		f := &fake{body: body}
		h := Handler(gravatar, NewCache(dir, f.fetch))
		if w := get(h, "email=a@b.c&size=32"); w.Code != 404 {
			t.Errorf("%s: code %d", name, w.Code)
		}
		for _, n := range files(t, dir) {
			if !strings.HasSuffix(n, ".miss") {
				t.Errorf("%s: %s cached as an image", name, n)
			}
		}
	}
	// exactly MaxImage is fine
	f := &fake{body: pngOf(MaxImage)}
	if w := get(Handler(gravatar, NewCache(t.TempDir(), f.fetch)), "email=a@b.c"); w.Code != 200 {
		t.Fatalf("1 MiB image refused: %d", w.Code)
	}
}

func TestFailureBackoff(t *testing.T) {
	clk := newClock()
	for name, f := range map[string]*fake{
		"error":  {err: errors.New("boom")},
		"status": {status: 500},
	} {
		dir := t.TempDir()
		c := NewCache(dir, f.fetch)
		c.Now = clk.now
		h := Handler(gravatar, c)
		if w := get(h, "email=a@b.c&size=32"); w.Code != 404 {
			t.Fatal(name, w.Code)
		}
		clk.add(4 * time.Minute)
		get(h, "email=a@b.c&size=32")
		if f.calls.Load() != 1 || len(files(t, dir)) != 0 {
			t.Fatalf("%s: calls %d files %v", name, f.calls.Load(), files(t, dir))
		}
		clk.add(2 * time.Minute)
		get(h, "email=a@b.c&size=32")
		if f.calls.Load() != 2 {
			t.Fatalf("%s: no retry after backoff: %d", name, f.calls.Load())
		}
	}
}

func TestCoalesce(t *testing.T) {
	f := &fake{body: pngOf(100), delay: 100 * time.Millisecond}
	c := NewCache(t.TempDir(), f.fetch)
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, _, err := c.Get(context.Background(), "https://x/same"); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if f.calls.Load() != 1 {
		t.Fatalf("%d fetches", f.calls.Load())
	}
}

func TestSizeCapEvicts(t *testing.T) {
	clk := newClock()
	dir := t.TempDir()
	f := &fake{body: pngOf(1 << 20)}
	fetch := func(ctx context.Context, u string) ([]byte, int, error) {
		clk.add(time.Second)
		return f.fetch(ctx, u)
	}
	c := NewCache(dir, fetch)
	c.Now = clk.now
	urls := make([]string, 21)
	for i := range urls {
		urls[i] = fmt.Sprintf("https://x/%d", i)
	}
	for _, u := range urls[:20] {
		if _, _, err := c.Get(context.Background(), u); err != nil {
			t.Fatal(err)
		}
	}
	if in, _ := c.Info(); in.Bytes != 20<<20 || in.Files != 20 {
		t.Fatalf("after 20: %+v", in)
	}
	if _, _, err := c.Get(context.Background(), urls[20]); err != nil {
		t.Fatal(err)
	}
	in, err := c.Info()
	if err != nil || in.Bytes > 16<<20 {
		t.Fatalf("after 21: %+v %v", in, err)
	}
	have := map[string]bool{}
	for _, n := range files(t, dir) {
		have[n] = true
	}
	for i, u := range urls {
		sum := sha256.Sum256([]byte(u))
		name := hex.EncodeToString(sum[:]) + ".png"
		if want := i >= 5; have[name] != want {
			t.Errorf("url %d: present=%v, want %v", i, have[name], want)
		}
	}
}

func TestClear(t *testing.T) {
	f := &fake{body: pngOf(100)}
	c := NewCache(t.TempDir(), f.fetch)
	c.Get(context.Background(), "https://x/1")
	c.Get(context.Background(), "https://x/2")
	if in, _ := c.Info(); in.Files != 2 {
		t.Fatalf("%+v", in)
	}
	if err := c.Clear(); err != nil {
		t.Fatal(err)
	}
	if in, _ := c.Info(); in.Files != 0 || in.Bytes != 0 {
		t.Fatalf("%+v", in)
	}
	c.Get(context.Background(), "https://x/1") // memory must be cleared too
	if f.calls.Load() != 3 {
		t.Fatalf("calls %d", f.calls.Load())
	}
}

func TestMiddlewareRoutesOnlyPath(t *testing.T) {
	var got []string
	mk := func(name string) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { got = append(got, name) })
	}
	m := Middleware(mk("avatar"))(mk("next"))
	m.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", Path+"?email=a", nil))
	m.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/index.html", nil))
	m.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", Path+"/x", nil))
	if strings.Join(got, ",") != "avatar,next,next" {
		t.Fatal(got)
	}
}

func TestNoCacheDir(t *testing.T) {
	f := &fake{body: pngOf(100)}
	h := Handler(gravatar, NewCache("", f.fetch))
	if w := get(h, "email=a@b.c"); w.Code != 404 || f.calls.Load() != 0 {
		t.Fatalf("%d %d", w.Code, f.calls.Load())
	}
}

func TestSymlinkInCacheIsNotFollowed(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(t.TempDir(), "secret.png")
	if err := os.WriteFile(outside, pngOf(50), 0o600); err != nil {
		t.Skip(err)
	}
	u := "https://x/link"
	sum := sha256.Sum256([]byte(u))
	link := filepath.Join(dir, hex.EncodeToString(sum[:])+".png")
	if err := os.Symlink(outside, link); err != nil {
		t.Skip("symlinks unavailable:", err)
	}
	f := &fake{body: pngOf(80)}
	c := NewCache(dir, f.fetch)
	data, _, err := c.Get(context.Background(), u)
	if err != nil || len(data) != 80 || f.calls.Load() != 1 {
		t.Fatalf("symlink served: len %d err %v calls %d", len(data), err, f.calls.Load())
	}
	if b, _ := os.ReadFile(outside); len(b) != 50 {
		t.Fatal("file outside the cache was overwritten")
	}
}

func TestHandlerRejectsOtherMethodsAndBadEmail(t *testing.T) {
	f := &fake{body: pngOf(100)}
	h := Handler(gravatar, NewCache(t.TempDir(), f.fetch))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", Path+"?email=a@b.c", nil))
	if w.Code != 405 {
		t.Fatal(w.Code)
	}
	if w := get(h, "email="+strings.Repeat("a", 400)+"@b.c"); w.Code != 404 || f.calls.Load() != 0 {
		t.Fatalf("%d %d", w.Code, f.calls.Load())
	}
}

// unwritable is a cache folder that can never be created: its parent is a file.
func unwritable(t *testing.T) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(file, "avatars")
}

func TestUnwritableDirDoesNotRefetch(t *testing.T) {
	f := &fake{body: pngOf(100)}
	c := NewCache(unwritable(t), f.fetch)
	for i := 0; i < 5; i++ {
		if _, _, err := c.Get(context.Background(), "https://x/img"); err != nil {
			t.Fatal(err)
		}
	}
	if f.calls.Load() != 1 {
		t.Fatalf("image: %d fetches for 5 Gets", f.calls.Load())
	}
	m := &fake{status: 404}
	c = NewCache(unwritable(t), m.fetch)
	for i := 0; i < 5; i++ {
		if _, _, err := c.Get(context.Background(), "https://x/miss"); !errors.Is(err, ErrNoAvatar) {
			t.Fatal(err)
		}
	}
	if m.calls.Load() != 1 {
		t.Fatalf("miss: %d fetches for 5 Gets", m.calls.Load())
	}
	// the in-memory miss expires like a disk one
	clk := newClock()
	c = NewCache(unwritable(t), m.fetch)
	c.Now = clk.now
	c.Get(context.Background(), "https://x/miss2")
	clk.add(25 * time.Hour)
	c.Get(context.Background(), "https://x/miss2")
	if m.calls.Load() != 3 {
		t.Fatalf("memory miss did not expire: %d", m.calls.Load())
	}
}

func TestMemoryIsBoundedByBytes(t *testing.T) {
	f := &fake{body: pngOf(1 << 20)}
	c := NewCache(unwritable(t), f.fetch) // memory is the only cache
	for i := 0; i < 20; i++ {
		if _, _, err := c.Get(context.Background(), fmt.Sprintf("https://x/%d", i)); err != nil {
			t.Fatal(err)
		}
	}
	c.Get(context.Background(), "https://x/19") // newest: still in memory
	if f.calls.Load() != 20 {
		t.Fatalf("newest refetched: %d", f.calls.Load())
	}
	c.Get(context.Background(), "https://x/0") // oldest: pushed out by the 16 MiB cap
	if f.calls.Load() != 21 {
		t.Fatalf("oldest still in memory: %d", f.calls.Load())
	}
}

func TestFetchQueueIsBounded(t *testing.T) {
	release := make(chan struct{})
	var calls atomic.Int64
	fetch := func(ctx context.Context, u string) ([]byte, int, error) {
		calls.Add(1)
		<-release
		return pngOf(50), 200, nil
	}
	c := NewCache(t.TempDir(), fetch)
	extra := 10
	var refused atomic.Int64
	var wg sync.WaitGroup
	for i := 0; i < MaxFetches+MaxQueue+extra; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if _, _, err := c.Get(context.Background(), fmt.Sprintf("https://x/%d", i)); errors.Is(err, ErrNoAvatar) {
				refused.Add(1)
			}
		}(i)
	}
	deadline := time.Now().Add(5 * time.Second)
	for refused.Load() < int64(extra) && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if refused.Load() != int64(extra) {
		t.Fatalf("refused %d, want %d", refused.Load(), extra)
	}
	close(release)
	wg.Wait()
	if calls.Load() != MaxFetches+MaxQueue {
		t.Fatalf("%d fetches, want %d", calls.Load(), MaxFetches+MaxQueue)
	}
}

func TestClearDuringFetchIsNotStored(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	fetch := func(ctx context.Context, u string) ([]byte, int, error) {
		close(started)
		<-release
		return pngOf(100), 200, nil
	}
	dir := t.TempDir()
	c := NewCache(dir, fetch)
	done := make(chan error, 1)
	go func() {
		_, _, err := c.Get(context.Background(), "https://x/1")
		done <- err
	}()
	<-started
	if err := c.Clear(); err != nil {
		t.Fatal(err)
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if in, _ := c.Info(); in.Files != 0 {
		t.Fatalf("late write landed after Clear: %+v", in)
	}
}

func TestLeftoverTempFilesAreRemoved(t *testing.T) {
	dir := t.TempDir()
	stale := filepath.Join(dir, ".abc.png.consen-111.tmp")
	fresh := filepath.Join(dir, ".def.png.consen-222.tmp")
	for _, p := range []string{stale, fresh} {
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	old := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(stale, old, old); err != nil {
		t.Fatal(err)
	}
	c := NewCache(dir, (&fake{}).fetch)
	if _, err := c.Info(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(stale); !os.IsNotExist(err) {
		t.Error("stale temp file kept")
	}
	if _, err := os.Lstat(fresh); err != nil {
		t.Error("fresh temp file (maybe being written) removed")
	}
	if err := c.Clear(); err != nil {
		t.Fatal(err)
	}
	if len(files(t, dir)) != 0 {
		t.Fatalf("Clear left %v", files(t, dir))
	}
}
