package tokenstests

import (
	"consen-scribble/internal/netclient"
	"consen-scribble/internal/settings"
	. "consen-scribble/internal/tokens"

	"encoding/json"
	"errors"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	keyring "github.com/zalando/go-keyring"
)

// fakeBackend is an in-memory keyring; it never touches the OS.
type fakeBackend struct {
	mu    sync.Mutex
	items map[string]string
	gets  int
}

func newFake() *fakeBackend { return &fakeBackend{items: map[string]string{}} }

func (f *fakeBackend) Get(service, user string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.gets++
	v, ok := f.items[service+"|"+user]
	if !ok {
		return "", ErrNotFound
	}
	return v, nil
}
func (f *fakeBackend) Set(service, user, secret string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.items[service+"|"+user] = secret
	return nil
}
func (f *fakeBackend) Delete(service, user string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.items[service+"|"+user]; !ok {
		return ErrNotFound
	}
	delete(f.items, service+"|"+user)
	return nil
}
func (f *fakeBackend) getCount() int { f.mu.Lock(); defer f.mu.Unlock(); return f.gets }

// failBackend is a keyring that is not there; its error carries the secret
// that was passed, as a careless backend might.
type failBackend struct {
	mu   sync.Mutex
	gets int
}

var errDBus = errors.New("dbus: no secret service s3cret")

func (f *failBackend) Get(string, string) (string, error) {
	f.mu.Lock()
	f.gets++
	f.mu.Unlock()
	return "", errDBus
}
func (f *failBackend) Set(string, string, string) error { return errDBus }
func (f *failBackend) Delete(string, string) error      { return errDBus }
func (f *failBackend) getCount() int                    { f.mu.Lock(); defer f.mu.Unlock(); return f.gets }

// blockBackend is a fakeBackend that does not answer until released, and
// counts how many calls are inside it at once.
type blockBackend struct {
	*fakeBackend
	release chan struct{}
	mu2     sync.Mutex
	in, max int
}

func newBlock() *blockBackend {
	return &blockBackend{fakeBackend: newFake(), release: make(chan struct{})}
}

func (b *blockBackend) enter() {
	b.mu2.Lock()
	b.in++
	if b.in > b.max {
		b.max = b.in
	}
	b.mu2.Unlock()
	<-b.release
}
func (b *blockBackend) leave() { b.mu2.Lock(); b.in--; b.mu2.Unlock() }
func (b *blockBackend) maxInside() int {
	b.mu2.Lock()
	defer b.mu2.Unlock()
	return b.max
}
func (b *blockBackend) Get(s, u string) (string, error) {
	b.enter()
	defer b.leave()
	return b.fakeBackend.Get(s, u)
}
func (b *blockBackend) Set(s, u, v string) error {
	b.enter()
	defer b.leave()
	return b.fakeBackend.Set(s, u, v)
}
func (b *blockBackend) Delete(s, u string) error {
	b.enter()
	defer b.leave()
	return b.fakeBackend.Delete(s, u)
}
func (b *blockBackend) unblock() {
	select {
	case <-b.release:
	default:
		close(b.release)
	}
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for i := 0; i < 200; i++ {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestSetGetDelete(t *testing.T) {
	fb := newFake()
	s := NewStore(fb)
	st, err := s.Set("github", "https://api.github.com", "t")
	if err != nil || st.Where != "keyring" {
		t.Fatalf("Set = %+v, %v", st, err)
	}
	if got := fb.items["consen-scribble|github https://api.github.com"]; got != "t" {
		t.Fatalf("backend items = %v", fb.items)
	}
	v, st, err := s.Get("github", "https://api.github.com")
	if err != nil || v != "t" || st.Where != "keyring" {
		t.Fatalf("Get = %q %+v %v", v, st, err)
	}
	if err := s.Delete("github", "https://api.github.com"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Get("github", "https://api.github.com"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get after Delete = %v, want ErrNotFound", err)
	}
	if len(fb.items) != 0 {
		t.Fatalf("backend still holds %v", fb.items)
	}
	// deleting what is not there is not an error
	if err := s.Delete("github", "https://api.github.com"); err != nil {
		t.Fatalf("second Delete = %v", err)
	}
}

func TestKey(t *testing.T) {
	if Key("github", "https://api.github.com") != "github https://api.github.com" {
		t.Fatal(Key("github", "https://api.github.com"))
	}
	if Service != "consen-scribble" {
		t.Fatal(Service)
	}
}

func TestFallbackToSession(t *testing.T) {
	s := NewStore(&failBackend{})
	st, err := s.Set("github", "https://api.github.com", "tok-1")
	if err != nil {
		t.Fatal(err)
	}
	if st.Where != "session" || !strings.HasPrefix(st.Note, "The system keyring is not available") {
		t.Fatalf("Set = %+v", st)
	}
	v, st2, err := s.Get("github", "https://api.github.com")
	if err != nil || v != "tok-1" || st2.Where != "session" {
		t.Fatalf("Get = %q %+v %v", v, st2, err)
	}
	// a session token can be removed even though the keyring is unavailable
	if err := s.Delete("github", "https://api.github.com"); err != nil {
		t.Fatalf("Delete of a session token = %v", err)
	}
	if _, _, err := s.Get("github", "https://api.github.com"); err == nil {
		t.Fatal("token survived Delete")
	}
}

func TestKeyringErrorRedacted(t *testing.T) {
	s := NewStore(&failBackend{})
	st, _ := s.Set("github", "https://api.github.com", "s3cret")
	if st.Note == "" || strings.Contains(st.Note, "s3cret") {
		t.Fatalf("note = %q", st.Note)
	}
	if !strings.Contains(st.Note, "dbus: no secret service") {
		t.Fatalf("note lost the reason: %q", st.Note)
	}
}

func TestGetCachesBackend(t *testing.T) {
	fb := newFake()
	fb.items["consen-scribble|github https://api.github.com"] = "t"
	s := NewStore(fb)
	for i := 0; i < 2; i++ {
		v, _, err := s.Get("github", "https://api.github.com")
		if err != nil || v != "t" {
			t.Fatalf("Get = %q %v", v, err)
		}
	}
	if fb.getCount() != 1 {
		t.Fatalf("backend Get called %d times, want 1", fb.getCount())
	}
	// a missing token is cached too, until Set
	for i := 0; i < 2; i++ {
		if _, _, err := s.Get("gitlab", "https://gitlab.com"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("Get = %v", err)
		}
	}
	if fb.getCount() != 2 {
		t.Fatalf("backend Get called %d times, want 2", fb.getCount())
	}
}

func TestGetCachesFailure(t *testing.T) {
	fb := &failBackend{}
	s := NewStore(fb)
	for i := 0; i < 2; i++ {
		v, st, err := s.Get("github", "https://api.github.com")
		if !errors.Is(err, ErrUnavailable) || v != "" || st.Where != "session" {
			t.Fatalf("Get = %q %+v %v", v, st, err)
		}
		if !strings.HasPrefix(st.Note, "The system keyring is not available") {
			t.Fatalf("note = %q", st.Note)
		}
	}
	// the failure is remembered for the whole keyring, not only for one key
	if _, _, err := s.Get("gitlab", "https://gitlab.com"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("Get of another key = %v", err)
	}
	if fb.getCount() != 1 {
		t.Fatalf("backend called %d times, want 1", fb.getCount())
	}
	// Set respects the remembered failure (no new prompt) and keeps the token in memory
	st, _ := s.Set("github", "https://api.github.com", "tok-1")
	if st.Where != "session" || fb.getCount() != 1 {
		t.Fatalf("Set = %+v", st)
	}
	// Retry forgets the failure: the next Get asks again
	s.Retry()
	_, _, _ = s.Get("gitlab", "https://gitlab.com")
	if fb.getCount() != 2 {
		t.Fatalf("backend called %d times after Retry, want 2", fb.getCount())
	}
}

func TestRetryKeepsSessionTokens(t *testing.T) {
	s := NewStore(&failBackend{})
	s.Set("github", "https://api.github.com", "tok-1")
	s.Retry()
	v, st, err := s.Get("github", "https://api.github.com")
	if err != nil || v != "tok-1" || st.Where != "session" {
		t.Fatalf("Get = %q %+v %v", v, st, err)
	}
}

func TestKeyringMapsNotFound(t *testing.T) {
	keyring.MockInit() // go-keyring's in-memory provider; the OS keyring is never used
	b := Keyring()
	if _, err := b.Get(Service, "nothing here"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get = %v, want ErrNotFound", err)
	}
	if err := b.Set(Service, "k", "v"); err != nil {
		t.Fatal(err)
	}
	if v, err := b.Get(Service, "k"); err != nil || v != "v" {
		t.Fatalf("Get = %q %v", v, err)
	}
	if err := b.Delete(Service, "k"); err != nil {
		t.Fatal(err)
	}
	if err := b.Delete(Service, "k"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Delete of a missing item = %v, want ErrNotFound", err)
	}
}

func TestAccountOrigin(t *testing.T) {
	ok := []struct{ kind, url, user, want string }{
		{"github", "", "", "https://api.github.com"},
		{"github", "https://GHE.corp:8443/", "", "https://ghe.corp:8443"},
		{"github", "https://ghe.corp/api/v3/", "", "https://ghe.corp"},
		{"azure", "", "", "https://dev.azure.com"},
		{"azure", "https://dev.azure.com/org", "", "https://dev.azure.com"},
		{"gitlab", "", "", "https://gitlab.com"},
		{"gitlab", "https://gitlab.corp/api/v4", "", "https://gitlab.corp"},
		{"jenkins", "https://ci.corp:8443/job/x", "bob", "https://ci.corp:8443"},
	}
	for _, c := range ok {
		got, err := AccountOrigin(c.kind, c.url, c.user)
		if err != nil || got != c.want {
			t.Errorf("AccountOrigin(%q, %q, %q) = %q, %v; want %q", c.kind, c.url, c.user, got, err, c.want)
		}
	}
	bad := []struct{ kind, url, user, want string }{
		{"jenkins", "https://ci.corp", "", "a Jenkins account needs a user name"},
		{"jenkins", "", "bob", "needs the server address"},
		{"x", "https://h", "", "unknown"},
		{"azure", "https://evil.example/org", "", "Azure DevOps"},
		{"azure", "https://a.b.visualstudio.com", "", "Azure DevOps"},
		{"azure", "https://org.visualstudio.com", "", "use https://dev.azure.com/<organization> for Azure DevOps tokens"},
		{"github", "ftp://ghe.corp", "", "http"},
		{"github", "https://u:p@ghe.corp", "", "user name"},
	}
	for _, c := range bad {
		_, err := AccountOrigin(c.kind, c.url, c.user)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("AccountOrigin(%q, %q, %q) error = %v; want it to contain %q", c.kind, c.url, c.user, err, c.want)
		}
	}
}

// A token is never bound to a plain-http origin (controller ruling from the T4
// review): github.com and api.github.com in particular, but every host.
func TestPlainHTTPRefused(t *testing.T) {
	for _, kind := range []string{"github", "gitlab", "azure", "jenkins"} {
		for _, in := range []string{"http://github.com", "http://api.github.com", "http://ghe.corp", "http://dev.azure.com", "http://127.0.0.1:8080"} {
			if _, err := AccountOrigin(kind, in, "bob"); err == nil || !strings.Contains(err.Error(), "https") {
				t.Errorf("AccountOrigin(%q, %q) = %v; want an https error", kind, in, err)
			}
		}
	}
	// a configured self-hosted server given as http:// is refused as well
	servers := []settings.HostServer{{Kind: "github", Hosts: []string{"git.corp"}, WebURL: "http://git.corp"}}
	if _, _, err := GitHubOrigin("http://git.corp", servers); err == nil || !strings.Contains(err.Error(), "https") {
		t.Errorf("GitHubOrigin for an http server = %v", err)
	}
	if _, _, err := GitHubOrigin("http://github.com", nil); err == nil || !strings.Contains(err.Error(), "https") {
		t.Errorf("GitHubOrigin(http://github.com) = %v", err)
	}
	if err := CheckSecureOrigin("https://ghe.corp"); err != nil {
		t.Error(err)
	}
	if err := CheckSecureOrigin("http://ghe.corp"); err == nil {
		t.Error("CheckSecureOrigin accepted http")
	}
}

func TestGitHubOriginUsesConfiguredServer(t *testing.T) {
	servers := []settings.HostServer{{Kind: "github", Hosts: []string{"git.corp.example"}, WebURL: "https://git.corp.example", APIURL: "https://api.corp.example"}}
	api, origin, err := GitHubOrigin("https://git.corp.example", servers)
	if err != nil || api != "https://api.corp.example" || origin != "https://api.corp.example" {
		t.Fatalf("GitHubOrigin = %q %q %v", api, origin, err)
	}
	api, origin, err = GitHubOrigin("", nil)
	if err != nil || api != "https://api.github.com" || origin != "https://api.github.com" {
		t.Fatalf("GitHubOrigin = %q %q %v", api, origin, err)
	}
}

func TestAuthFor(t *testing.T) {
	fb := newFake()
	s := NewStore(fb)
	s.Set("github", "https://api.github.com", "ghtok")
	s.Set("github", "https://ghe.corp", "ghetok")
	s.Set("gitlab", "https://gitlab.com", "gltok")
	s.Set("azure", "https://dev.azure.com", "pat123")
	s.Set("jenkins", "https://ci.corp:8443", "jtok")
	s.Set("github", "http://plain.corp", "plaintok")
	accounts := []settings.HostAccount{
		{Kind: "github", Origin: "https://api.github.com"},
		{Kind: "github", Origin: "https://ghe.corp"},
		{Kind: "gitlab", Origin: "https://gitlab.com"},
		{Kind: "azure", Origin: "https://dev.azure.com"},
		{Kind: "jenkins", Origin: "https://ci.corp:8443", User: "bob"},
		{Kind: "github", Origin: "http://plain.corp"},
	}

	cases := []struct {
		name, kind, api string
		want            netclient.Auth
	}{
		{"github", "github", "https://api.github.com", netclient.BearerAuth("https://api.github.com", "ghtok")},
		{"enterprise", "github", "https://ghe.corp/api/v3", netclient.BearerAuth("https://ghe.corp", "ghetok")},
		{"gitlab", "gitlab", "https://gitlab.com/api/v4", netclient.HeaderAuth("https://gitlab.com", "PRIVATE-TOKEN", "gltok")},
		{"azure", "azure", "https://dev.azure.com/org", netclient.BasicAuth("https://dev.azure.com", "", "pat123")},
		{"jenkins", "jenkins", "https://ci.corp:8443/job/x/api/json", netclient.BasicAuth("https://ci.corp:8443", "bob", "jtok")},
		{"no token", "github", "https://other.corp/api/v3", netclient.Auth{}},
		{"plain http", "github", "http://plain.corp/api/v3", netclient.Auth{}},
		{"bad url", "github", "::", netclient.Auth{}},
		{"unknown kind", "bitbucket", "https://api.github.com", netclient.Auth{}},
	}
	for _, c := range cases {
		if got := s.AuthFor(accounts, c.kind, c.api); got != c.want {
			t.Errorf("%s: AuthFor = %+v, want %+v", c.name, got, c.want)
		}
	}
	// jenkins without a saved user is anonymous
	if got := s.AuthFor([]settings.HostAccount{{Kind: "jenkins", Origin: "https://ci.corp:8443"}}, "jenkins", "https://ci.corp:8443/x"); got != (netclient.Auth{}) {
		t.Errorf("jenkins without user = %+v", got)
	}
	// an unavailable keyring is "no token", not an error
	if got := NewStore(&failBackend{}).AuthFor(accounts, "github", "https://api.github.com"); got != (netclient.Auth{}) {
		t.Errorf("failing keyring = %+v", got)
	}
}

func TestAuthForWithoutAccountNeverAsksKeyring(t *testing.T) {
	fb := newFake()
	NewStore(fb).Set("github", "https://api.github.com", "orphan") // in the backend only
	s := NewStore(fb)
	before := fb.getCount()
	// no matching account: anonymous, and the keyring is not asked
	other := []settings.HostAccount{{Kind: "github", Origin: "https://ghe.corp"}}
	for _, accs := range [][]settings.HostAccount{nil, other} {
		if got := s.AuthFor(accs, "github", "https://api.github.com"); got != (netclient.Auth{}) {
			t.Errorf("orphan token was sent: %+v", got)
		}
	}
	if fb.getCount() != before {
		t.Errorf("backend Get called %d times without an account", fb.getCount()-before)
	}
	// with the account the token is used
	acc := []settings.HostAccount{{Kind: "github", Origin: "https://api.github.com"}}
	if got := s.AuthFor(acc, "github", "https://api.github.com"); got != netclient.BearerAuth("https://api.github.com", "orphan") {
		t.Errorf("with account = %+v", got)
	}
}

// errBackend blocks in Get until released, then fails.
type errBackend struct {
	*fakeBackend
	release chan struct{}
	err     error
}

func (b *errBackend) Get(s, u string) (string, error) {
	b.fakeBackend.Get(s, u) // counts
	<-b.release
	return "", b.err
}

func TestAbandonedGetThatFailsIsRemembered(t *testing.T) {
	b := &errBackend{fakeBackend: newFake(), release: make(chan struct{}), err: errDBus}
	s := NewStore(b)
	s.Timeout = 20 * time.Millisecond
	if _, _, err := s.Get("github", "https://api.github.com"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("first Get = %v", err)
	}
	close(b.release)                   // the prompt is cancelled: the call returns an error
	time.Sleep(100 * time.Millisecond) // the worker finishes the abandoned job
	n := b.getCount()
	if _, _, err := s.Get("github", "https://gitlab.com"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("second Get = %v", err)
	}
	if b.getCount() != n {
		t.Errorf("keyring asked again after the abandoned Get failed (%d -> %d)", n, b.getCount())
	}
	s.Retry()
	s.Get("github", "https://gitlab.com")
	if b.getCount() == n {
		t.Errorf("Retry did not allow asking again")
	}
}

func TestAccountViewHasNoSecret(t *testing.T) {
	v := AccountView{Kind: "github", Origin: "https://api.github.com", User: "", Login: "octo", HasToken: true,
		Storage: Storage{Where: "keyring", Note: ""}}
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"token", "secret", "password"} {
		for k := range m {
			if strings.EqualFold(k, bad) {
				t.Errorf("AccountView JSON has a %q key", k)
			}
		}
	}
	for _, k := range []string{"kind", "origin", "user", "login", "hasToken", "storage"} {
		if _, ok := m[k]; !ok {
			t.Errorf("AccountView JSON lacks %q: %s", k, b)
		}
	}
	var walk func(reflect.Type)
	walk = func(rt reflect.Type) {
		for i := 0; i < rt.NumField(); i++ {
			f := rt.Field(i)
			switch f.Name {
			case "Token", "Secret", "Password":
				t.Errorf("%s has a field named %s", rt.Name(), f.Name)
			}
			if f.Type.Kind() == reflect.Struct {
				walk(f.Type)
			}
		}
	}
	walk(reflect.TypeOf(AccountView{}))
}

func TestGetTimeout(t *testing.T) {
	bb := newBlock()
	t.Cleanup(bb.unblock)
	s := NewStore(bb)
	s.Timeout = 100 * time.Millisecond
	start := time.Now()
	_, st, err := s.Get("github", "https://api.github.com")
	if !errors.Is(err, ErrUnavailable) || !strings.HasPrefix(st.Note, "The system keyring did not answer") {
		t.Fatalf("Get = %+v %v", st, err)
	}
	if time.Since(start) > time.Second {
		t.Fatal("Get did not return within 1 s")
	}
	// Set on a blocked keyring falls back to the session at once
	start = time.Now()
	st, err = s.Set("github", "https://api.github.com", "tok-1")
	if err != nil || st.Where != "session" || !strings.HasPrefix(st.Note, "The system keyring did not answer") {
		t.Fatalf("Set = %+v %v", st, err)
	}
	if time.Since(start) > 50*time.Millisecond {
		t.Fatalf("Set waited %v on a keyring that is known not to answer", time.Since(start))
	}
}

// The wait is bounded for the whole store: N keys cost about one Timeout.
func TestBlockedKeyringBoundsTotalWait(t *testing.T) {
	bb := newBlock()
	t.Cleanup(bb.unblock)
	s := NewStore(bb)
	s.Timeout = 200 * time.Millisecond
	base := runtime.NumGoroutine()
	start := time.Now()
	for i := 0; i < 10; i++ { // sequential, like HostAccounts over ten accounts
		if _, _, err := s.Get("github", "https://h"+strconv.Itoa(i)); !errors.Is(err, ErrUnavailable) {
			t.Fatalf("Get %d = %v", i, err)
		}
	}
	if d := time.Since(start); d > 600*time.Millisecond {
		t.Fatalf("10 keys took %v, want about one Timeout (200ms)", d)
	}
	// the same with concurrent first Gets
	var wg sync.WaitGroup
	start = time.Now()
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s.Get("gitlab", "https://h"+strconv.Itoa(i))
		}(i)
	}
	wg.Wait()
	if d := time.Since(start); d > 600*time.Millisecond {
		t.Fatalf("10 concurrent keys took %v", d)
	}
	if n := bb.maxInside(); n != 1 {
		t.Fatalf("%d backend calls ran at once, want exactly 1", n)
	}
	if extra := runtime.NumGoroutine() - base; extra > 1 {
		t.Fatalf("%d goroutines leaked, want at most 1 (the worker inside the blocked call)", extra)
	}
}

// An abandoned Set must not land after a later Delete (a removed token would
// come back), and the order of the calls is kept.
func TestSetThenDeleteOnBlockedBackend(t *testing.T) {
	bb := newBlock()
	t.Cleanup(bb.unblock)
	s := NewStore(bb)
	s.Timeout = 100 * time.Millisecond
	if st, _ := s.Set("github", "https://api.github.com", "tok-1"); st.Where != "session" {
		t.Fatalf("Set = %+v", st)
	}
	err := s.Delete("github", "https://api.github.com")
	if err != nil && !errors.Is(err, ErrUnavailable) {
		t.Fatalf("Delete = %v", err)
	}
	bb.unblock()
	waitFor(t, "the queued calls", func() bool {
		s.Retry()
		_, _, err := s.Get("github", "https://api.github.com")
		return errors.Is(err, ErrNotFound)
	})
	bb.fakeBackend.mu.Lock()
	n := len(bb.fakeBackend.items)
	bb.fakeBackend.mu.Unlock()
	if n != 0 {
		t.Fatalf("the backend holds %d items after Set, Delete and release; the removed token came back", n)
	}
}

// The unavailable state is cleared when the abandoned call returns.
func TestStuckClearsWhenCallReturns(t *testing.T) {
	bb := newBlock()
	t.Cleanup(bb.unblock)
	bb.items["consen-scribble|github https://api.github.com"] = "t"
	s := NewStore(bb)
	s.Timeout = 50 * time.Millisecond
	if _, _, err := s.Get("github", "https://api.github.com"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("Get = %v", err)
	}
	bb.unblock()
	waitFor(t, "the keyring to answer again", func() bool {
		v, _, err := s.Get("github", "https://api.github.com")
		return err == nil && v == "t"
	})
}

// Two concurrent first Gets of one key ask the keyring once.
func TestConcurrentFirstGetsAskOnce(t *testing.T) {
	fb := newFake()
	fb.items["consen-scribble|github https://api.github.com"] = "t"
	s := NewStore(fb)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if v, _, err := s.Get("github", "https://api.github.com"); err != nil || v != "t" {
				t.Errorf("Get = %q %v", v, err)
			}
		}()
	}
	wg.Wait()
	if fb.getCount() != 1 {
		t.Fatalf("backend asked %d times, want 1", fb.getCount())
	}
}

// A fallback to the session removes an older keyring entry of the same account.
func TestFallbackDropsOlderKeyringEntry(t *testing.T) {
	fb := &flakyBackend{fakeBackend: newFake()}
	fb.items["consen-scribble|github https://api.github.com"] = "old"
	s := NewStore(fb)
	fb.failSet = true
	st, _ := s.Set("github", "https://api.github.com", "new")
	if st.Where != "session" {
		t.Fatalf("Set = %+v", st)
	}
	// Set failed outright, so the keyring is known to be down and the old
	// entry cannot be reached now; after Retry a Delete reaches it.
	s.Retry()
	fb.failSet = false
	if err := s.Delete("github", "https://api.github.com"); err != nil {
		t.Fatal(err)
	}
	if len(fb.items) != 0 {
		t.Fatalf("old entry survived: %v", fb.items)
	}
}

type flakyBackend struct {
	*fakeBackend
	failSet bool
}

func (f *flakyBackend) Set(s, u, v string) error {
	if f.failSet {
		return errors.New("locked")
	}
	return f.fakeBackend.Set(s, u, v)
}

// ---- accounts (orchestration) ----

type fakeAccounts struct {
	list    []settings.HostAccount
	failing error
}

func (f *fakeAccounts) Load() ([]settings.HostAccount, error) { return f.list, f.failing }
func (f *fakeAccounts) Update(fn func([]settings.HostAccount) []settings.HostAccount) error {
	if f.failing != nil {
		return f.failing
	}
	f.list = fn(f.list)
	return nil
}

func okVerify(login string) Verify {
	return func(api, origin, token string) (string, error) { return login, nil }
}

func TestSaveAccountStoresMetadataAndToken(t *testing.T) {
	fb := newFake()
	s := NewStore(fb)
	acc := &fakeAccounts{}
	var gotAPI, gotOrigin, gotToken string
	v, err := s.SaveAccount(acc, nil, Input{Kind: "github", URL: "https://GHE.corp/", Token: "  ghp_secret1  "},
		func(api, origin, token string) (string, error) {
			gotAPI, gotOrigin, gotToken = api, origin, token
			return "octo", nil
		})
	if err != nil {
		t.Fatal(err)
	}
	if gotAPI != "https://ghe.corp/api/v3" || gotOrigin != "https://ghe.corp" || gotToken != "ghp_secret1" {
		t.Fatalf("verify got %q %q %q", gotAPI, gotOrigin, gotToken)
	}
	if v.Login != "octo" || !v.HasToken || v.Storage.Where != "keyring" || v.Origin != "https://ghe.corp" {
		t.Fatalf("view = %+v", v)
	}
	if len(acc.list) != 1 || acc.list[0].Login != "octo" {
		t.Fatalf("accounts = %+v", acc.list)
	}
	if fb.items["consen-scribble|github https://ghe.corp"] != "ghp_secret1" {
		t.Fatalf("keyring = %v", fb.items)
	}
	b, _ := json.Marshal(v)
	if strings.Contains(string(b), "ghp_secret1") {
		t.Fatalf("view leaks the token: %s", b)
	}
	// saving again updates the account instead of adding one
	if _, err := s.SaveAccount(acc, nil, Input{Kind: "github", URL: "https://ghe.corp", Token: "ghp_secret2"}, okVerify("octo2")); err != nil {
		t.Fatal(err)
	}
	if len(acc.list) != 1 || acc.list[0].Login != "octo2" {
		t.Fatalf("accounts = %+v", acc.list)
	}
}

func TestSaveAccountVerifyFailureStoresNothing(t *testing.T) {
	fb := newFake()
	s := NewStore(fb)
	acc := &fakeAccounts{}
	_, err := s.SaveAccount(acc, nil, Input{Kind: "github", Token: "ghp_secret1"},
		func(api, origin, token string) (string, error) {
			return "", errors.New("api.github.com answered 401: bad ghp_secret1")
		})
	if err == nil || strings.Contains(err.Error(), "ghp_secret1") || !strings.Contains(err.Error(), "401") {
		t.Fatalf("err = %v", err)
	}
	if len(acc.list) != 0 || len(fb.items) != 0 {
		t.Fatalf("stored something: %v %v", acc.list, fb.items)
	}
}

func TestSaveAccountRefusesPlainHTTPBeforeVerifying(t *testing.T) {
	s := NewStore(newFake())
	called := false
	verify := func(api, origin, token string) (string, error) { called = true; return "", nil }
	for _, u := range []string{"http://github.com", "http://ghe.corp"} {
		if _, err := s.SaveAccount(&fakeAccounts{}, nil, Input{Kind: "github", URL: u, Token: "ghp_secret1"}, verify); err == nil {
			t.Errorf("%s accepted", u)
		}
	}
	if called {
		t.Fatal("a token was sent to verification over plain http")
	}
}

// A failed metadata write (newer settings file, disk error) must leave the
// previous working token alone.
func TestSaveAccountMetadataFailureKeepsOldToken(t *testing.T) {
	fb := newFake()
	s := NewStore(fb)
	if _, err := s.SaveAccount(&fakeAccounts{}, nil, Input{Kind: "github", Token: "old-token-1"}, okVerify("octo")); err != nil {
		t.Fatal(err)
	}
	broken := &fakeAccounts{failing: errors.New("settings.json is from a newer version")}
	if _, err := s.SaveAccount(broken, nil, Input{Kind: "github", Token: "new-token-2"}, okVerify("octo")); err == nil {
		t.Fatal("SaveAccount succeeded with a failing settings file")
	}
	if v, _, err := s.Get("github", "https://api.github.com"); err != nil || v != "old-token-1" {
		t.Fatalf("Get = %q %v; the old token was lost", v, err)
	}
	if fb.items["consen-scribble|github https://api.github.com"] != "old-token-1" {
		t.Fatalf("keyring = %v", fb.items)
	}
}

func TestSaveAccountJenkinsKeepsUser(t *testing.T) {
	s := NewStore(newFake())
	acc := &fakeAccounts{}
	v, err := s.SaveAccount(acc, nil, Input{Kind: "jenkins", URL: "https://ci.corp:8443/job/x", User: " bob ", Token: "jtok-1"}, nil)
	if err != nil || v.User != "bob" || v.Origin != "https://ci.corp:8443" {
		t.Fatalf("view = %+v %v", v, err)
	}
	if got := s.AuthFor(acc.list, "jenkins", "https://ci.corp:8443/api/json"); got != netclient.BasicAuth("https://ci.corp:8443", "bob", "jtok-1") {
		t.Fatalf("auth = %+v", got)
	}
}

// After a restart the token is gone from memory, and the keyring is dead: the
// account must still be removable, with the keyring's note as a warning.
func TestRemoveAccountWithDeadKeyring(t *testing.T) {
	acc := &fakeAccounts{list: []settings.HostAccount{
		{Kind: "github", Origin: "https://api.github.com", Login: "octo"},
		{Kind: "gitlab", Origin: "https://gitlab.com"},
	}}
	s := NewStore(&failBackend{})
	warning, err := s.RemoveAccount(acc, "github", "https://api.github.com")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(warning, "The system keyring is not available") || strings.Contains(warning, "s3cret") == false && !strings.Contains(warning, "dbus") {
		t.Fatalf("warning = %q", warning)
	}
	if len(acc.list) != 1 || acc.list[0].Kind != "gitlab" {
		t.Fatalf("accounts = %+v", acc.list)
	}
}

func TestRemoveAccountBlockedKeyring(t *testing.T) {
	bb := newBlock()
	t.Cleanup(bb.unblock)
	s := NewStore(bb)
	s.Timeout = 50 * time.Millisecond
	acc := &fakeAccounts{list: []settings.HostAccount{{Kind: "github", Origin: "https://api.github.com"}}}
	warning, err := s.RemoveAccount(acc, "github", "https://api.github.com")
	if err != nil || !strings.HasPrefix(warning, "The system keyring did not answer") || len(acc.list) != 0 {
		t.Fatalf("warning=%q err=%v accounts=%+v", warning, err, acc.list)
	}
}

func TestRemoveAccountComplete(t *testing.T) {
	fb := newFake()
	s := NewStore(fb)
	acc := &fakeAccounts{}
	if _, err := s.SaveAccount(acc, nil, Input{Kind: "github", Token: "ghp_secret1"}, okVerify("octo")); err != nil {
		t.Fatal(err)
	}
	warning, err := s.RemoveAccount(acc, "github", "https://api.github.com")
	if err != nil || warning != "" || len(acc.list) != 0 || len(fb.items) != 0 {
		t.Fatalf("warning=%q err=%v accounts=%+v items=%v", warning, err, acc.list, fb.items)
	}
	if _, err := s.RemoveAccount(acc, "nope", "x"); err == nil {
		t.Fatal("unknown kind accepted")
	}
}

func TestRemoveAccountSettingsFailure(t *testing.T) {
	s := NewStore(newFake())
	acc := &fakeAccounts{failing: errors.New("read-only")}
	if _, err := s.RemoveAccount(acc, "github", "https://api.github.com"); err == nil {
		t.Fatal("a failing settings file was ignored")
	}
}

func TestViews(t *testing.T) {
	fb := newFake()
	s := NewStore(fb)
	s.Set("github", "https://api.github.com", "t")
	list := []settings.HostAccount{
		{Kind: "github", Origin: "https://api.github.com", Login: "octo"},
		{Kind: "gitlab", Origin: "https://gitlab.com"},
	}
	v := s.Views(list)
	if len(v) != 2 || !v[0].HasToken || v[0].Storage.Where != "keyring" || v[1].HasToken {
		t.Fatalf("views = %+v", v)
	}
	dead := NewStore(&failBackend{}).Views(list)
	if dead[0].HasToken || !strings.HasPrefix(dead[0].Storage.Note, "The system keyring is not available") {
		t.Fatalf("dead views = %+v", dead)
	}
	if s.Views(nil) == nil {
		t.Fatal("Views(nil) must be a non-nil slice")
	}
}
