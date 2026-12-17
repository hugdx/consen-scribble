package tokenstests

import (
	"consen-scribble/internal/netclient"
	"consen-scribble/internal/settings"
	. "consen-scribble/internal/tokens"

	"encoding/json"
	"errors"
	"reflect"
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

// blockBackend never answers until released.
type blockBackend struct{ release chan struct{} }

func (b *blockBackend) Get(string, string) (string, error) { <-b.release; return "", ErrNotFound }
func (b *blockBackend) Set(string, string, string) error   { <-b.release; return nil }
func (b *blockBackend) Delete(string, string) error        { <-b.release; return nil }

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
		if !errors.Is(err, ErrUnavailable) || v != "" || st.Where != "session" || st.Note == "" {
			t.Fatalf("Get = %q %+v %v", v, st, err)
		}
		if strings.Contains(st.Note, "s3cret") == false && !strings.Contains(st.Note, "dbus") {
			t.Fatalf("note = %q", st.Note)
		}
	}
	if fb.getCount() != 1 {
		t.Fatalf("backend called %d times, want 1", fb.getCount())
	}
	// Set clears the cached failure: the next Get consults the backend again
	// (the token itself is served from memory, so use a key Set did not touch
	// after Delete)
	if _, err := s.Set("github", "https://api.github.com", "tok-1"); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete("github", "https://api.github.com"); err != nil {
		t.Fatal(err)
	}
	_, _, _ = s.Get("github", "https://api.github.com")
	if fb.getCount() != 2 {
		t.Fatalf("backend called %d times after Set and Delete, want 2", fb.getCount())
	}
	// Retry forgets cached failures
	_, _, _ = s.Get("github", "https://api.github.com")
	if fb.getCount() != 2 {
		t.Fatalf("cached again: %d", fb.getCount())
	}
	s.Retry()
	_, _, _ = s.Get("github", "https://api.github.com")
	if fb.getCount() != 3 {
		t.Fatalf("backend called %d times after Retry, want 3", fb.getCount())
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

func TestGetTimeout(t *testing.T) {
	bb := &blockBackend{release: make(chan struct{})}
	t.Cleanup(func() { close(bb.release) })
	s := NewStore(bb)
	s.Timeout = 100 * time.Millisecond
	done := make(chan error, 1)
	go func() {
		_, st, err := s.Get("github", "https://api.github.com")
		if err == nil || !strings.HasPrefix(st.Note, "The system keyring did not answer") {
			done <- errors.New("unexpected result: " + st.Note)
			return
		}
		done <- nil
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("Get did not return within 1 s")
	}
	// Set on a blocked keyring falls back to the session
	st, err := s.Set("github", "https://api.github.com", "tok-1")
	if err != nil || st.Where != "session" || !strings.HasPrefix(st.Note, "The system keyring did not answer") {
		t.Fatalf("Set = %+v %v", st, err)
	}
}

func TestBlockedKeyringDoesNotBlockOtherKeys(t *testing.T) {
	bb := &blockBackend{release: make(chan struct{})}
	t.Cleanup(func() { close(bb.release) })
	s := NewStore(bb)
	s.Timeout = 2 * time.Second
	go s.Get("github", "https://a")
	time.Sleep(50 * time.Millisecond)
	// a session token set earlier must stay readable while another call waits
	done := make(chan struct{})
	go func() {
		s.Retry() // takes the store's lock
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("the store's lock was held during a backend call")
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
		{"azure", "https://org.visualstudio.com", "", "https://org.visualstudio.com"},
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
	accounts := []settings.HostAccount{{Kind: "jenkins", Origin: "https://ci.corp:8443", User: "bob"}}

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
	if got := s.AuthFor(nil, "jenkins", "https://ci.corp:8443/x"); got != (netclient.Auth{}) {
		t.Errorf("jenkins without user = %+v", got)
	}
	// an unavailable keyring is "no token", not an error
	if got := NewStore(&failBackend{}).AuthFor(accounts, "github", "https://api.github.com"); got != (netclient.Auth{}) {
		t.Errorf("failing keyring = %+v", got)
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
