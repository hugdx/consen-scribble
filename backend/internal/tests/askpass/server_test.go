package askpasstests

import (
	. "consen-scribble/internal/askpass"

	"bytes"
	"encoding/json"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	if HelperRequested() {
		os.Exit(RunHelper(os.Args[1:], os.Stdout))
	}
	os.Exit(m.Run())
}

const waitTimeout = 10 * time.Second

type fakeUI struct {
	shows   chan Prompt
	cancels chan string
	onShow  func(p Prompt) // optional; called instead of recording
}

func newFakeUI() *fakeUI {
	return &fakeUI{shows: make(chan Prompt, 16), cancels: make(chan string, 16)}
}

func (f *fakeUI) Show(p Prompt) {
	if f.onShow != nil {
		f.onShow(p)
		return
	}
	f.shows <- p
}

func (f *fakeUI) Cancel(id string) { f.cancels <- id }

func (f *fakeUI) nextShow(t *testing.T) Prompt {
	t.Helper()
	select {
	case p := <-f.shows:
		return p
	case <-time.After(waitTimeout):
		t.Fatal("timed out waiting for UI.Show")
	}
	return Prompt{}
}

func (f *fakeUI) noShow(t *testing.T, d time.Duration) {
	t.Helper()
	select {
	case p := <-f.shows:
		t.Fatalf("unexpected UI.Show: %+v", p)
	case <-time.After(d):
	}
}

type fixture struct {
	srv      *Server
	ui       *fakeUI
	cache    *SessionCache
	key      string
	mu       sync.Mutex
	canceled []string
}

func (fx *fixture) cancelledOps() []string {
	fx.mu.Lock()
	defer fx.mu.Unlock()
	return append([]string(nil), fx.canceled...)
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	if _, err := exec.LookPath("ssh-keygen"); err != nil {
		t.Skip("ssh-keygen not in PATH")
	}
	fx := &fixture{ui: newFakeUI(), cache: &SessionCache{}}
	fx.key = filepath.Join(t.TempDir(), "id_test")
	keygen(t, fx.key, "secret")
	srv, err := NewServer(Config{
		Executable: os.Args[0],
		Cache:      fx.cache,
		UI:         fx.ui,
		CancelOp: func(opID string) {
			fx.mu.Lock()
			fx.canceled = append(fx.canceled, opID)
			fx.mu.Unlock()
		},
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	t.Cleanup(func() { srv.Close() })
	fx.srv = srv
	return fx
}

// setEnv applies an Issue env list to the test process.
func setEnv(t *testing.T, env []string) {
	t.Helper()
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		t.Setenv(k, v)
	}
}

func (fx *fixture) issueEnv(t *testing.T, opID string) {
	t.Helper()
	env, release := fx.srv.Issue(opID)
	t.Cleanup(release)
	setEnv(t, env)
}

type helperRun struct {
	done chan struct{}
	code int
	out  bytes.Buffer
}

func startHelper(prompt string) *helperRun {
	h := &helperRun{done: make(chan struct{})}
	go func() {
		defer close(h.done)
		h.code = RunHelper([]string{prompt}, &h.out)
	}()
	return h
}

func (h *helperRun) wait(t *testing.T) (int, string) {
	t.Helper()
	select {
	case <-h.done:
		return h.code, h.out.String()
	case <-time.After(waitTimeout):
		t.Fatal("timed out waiting for helper")
	}
	return 0, ""
}

func (h *helperRun) stillRunning(t *testing.T) {
	t.Helper()
	select {
	case <-h.done:
		t.Fatalf("helper exited early: code %d", h.code)
	case <-time.After(100 * time.Millisecond):
	}
}

func passPrompt(key string) string { return "Enter passphrase for key '" + key + "': " }

func TestServerPromptAndRemember(t *testing.T) {
	fx := newFixture(t)
	fx.issueEnv(t, "")
	h := startHelper(passPrompt(fx.key))

	p := fx.ui.nextShow(t)
	if p.Kind != KindPassphrase || p.KeyPath != fx.key || !p.CanRemember || !p.Verifiable || p.ID == "" {
		t.Fatalf("prompt = %+v", p)
	}
	if err := fx.srv.Answer(p.ID, "nope", true, false); !errors.Is(err, ErrWrongPassphrase) {
		t.Fatalf("wrong answer: err = %v, want ErrWrongPassphrase", err)
	}
	h.stillRunning(t)
	if err := fx.srv.Answer(p.ID, "secret", true, false); err != nil {
		t.Fatalf("Answer: %v", err)
	}
	code, out := h.wait(t)
	if code != 0 || out != "secret\n" {
		t.Fatalf("helper = %d %q", code, out)
	}
	if got, err := fx.cache.Get(fx.key); err != nil || got != "secret" {
		t.Fatalf("cache.Get = %q, %v", got, err)
	}
	if got := fx.cache.List(); !reflect.DeepEqual(got, []string{NormalizeKeyPath(fx.key)}) {
		t.Fatalf("cache.List = %v", got)
	}
	if err := fx.srv.Answer(p.ID, "secret", false, false); err == nil {
		t.Fatal("Answer on finished prompt: want error")
	}
}

func TestServerUsesRememberedSilently(t *testing.T) {
	fx := newFixture(t)
	fx.cache.Set(fx.key, "secret")
	fx.issueEnv(t, "")
	code, out := startHelper(passPrompt(fx.key)).wait(t)
	if code != 0 || out != "secret\n" {
		t.Fatalf("helper = %d %q", code, out)
	}
	fx.ui.noShow(t, 50*time.Millisecond)
}

func TestServerDropsStaleRemembered(t *testing.T) {
	fx := newFixture(t)
	fx.cache.Set(fx.key, "old")
	fx.issueEnv(t, "")
	h := startHelper(passPrompt(fx.key))
	p := fx.ui.nextShow(t)
	if _, err := fx.cache.Get(fx.key); !errors.Is(err, ErrNotFound) {
		t.Fatalf("stale entry still cached: err = %v", err)
	}
	fx.srv.Answer(p.ID, "", false, true)
	h.wait(t)
}

func TestServerForgetThenPromptAgain(t *testing.T) {
	fx := newFixture(t)
	fx.issueEnv(t, "")
	h := startHelper(passPrompt(fx.key))
	p := fx.ui.nextShow(t)
	if err := fx.srv.Answer(p.ID, "secret", true, false); err != nil {
		t.Fatal(err)
	}
	h.wait(t)

	fx.cache.Delete(fx.key)
	h = startHelper(passPrompt(fx.key))
	p = fx.ui.nextShow(t)
	fx.srv.Answer(p.ID, "secret", false, false)
	if code, out := h.wait(t); code != 0 || out != "secret\n" {
		t.Fatalf("helper = %d %q", code, out)
	}
}

func TestServerNoRememberNotCached(t *testing.T) {
	fx := newFixture(t)
	fx.issueEnv(t, "")
	h := startHelper(passPrompt(fx.key))
	p := fx.ui.nextShow(t)
	if err := fx.srv.Answer(p.ID, "secret", false, false); err != nil {
		t.Fatal(err)
	}
	if code, out := h.wait(t); code != 0 || out != "secret\n" {
		t.Fatalf("helper = %d %q", code, out)
	}
	if got := fx.cache.List(); len(got) != 0 {
		t.Fatalf("cache.List = %v, want empty", got)
	}
}

func TestServerCancelCancelsOp(t *testing.T) {
	fx := newFixture(t)
	fx.issueEnv(t, "op1")
	h := startHelper(passPrompt(fx.key))
	p := fx.ui.nextShow(t)
	if err := fx.srv.Answer(p.ID, "", false, true); err != nil {
		t.Fatal(err)
	}
	if code, out := h.wait(t); code != 1 || out != "" {
		t.Fatalf("helper = %d %q", code, out)
	}
	if got := fx.cancelledOps(); !reflect.DeepEqual(got, []string{"op1"}) {
		t.Fatalf("CancelOp calls = %v", got)
	}
}

func TestServerHelperDropEmitsCancel(t *testing.T) {
	fx := newFixture(t)
	env, release := fx.srv.Issue("")
	defer release()
	var sock, token string
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		switch k {
		case EnvSock:
			sock = v
		case EnvToken:
			token = v
		}
	}
	conn, err := net.Dial("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	req, _ := json.Marshal(map[string]string{"token": token, "prompt": passPrompt(fx.key)})
	conn.Write(append(req, '\n'))
	p := fx.ui.nextShow(t)
	conn.Close()
	select {
	case id := <-fx.ui.cancels:
		if id != p.ID {
			t.Fatalf("Cancel(%q), want %q", id, p.ID)
		}
	case <-time.After(waitTimeout):
		t.Fatal("timed out waiting for UI.Cancel")
	}
	if err := fx.srv.Answer(p.ID, "secret", false, false); err == nil {
		t.Fatal("Answer on dropped prompt: want error")
	}
}

func TestServerRejectsRevokedToken(t *testing.T) {
	fx := newFixture(t)
	env, release := fx.srv.Issue("")
	release()
	release() // idempotent
	setEnv(t, env)
	if code, out := startHelper(passPrompt(fx.key)).wait(t); code != 1 || out != "" {
		t.Fatalf("helper = %d %q", code, out)
	}
	fx.ui.noShow(t, 50*time.Millisecond)
}

func TestServerQueuesPrompts(t *testing.T) {
	fx := newFixture(t)
	fx.issueEnv(t, "")
	h1 := startHelper("first? ")
	p1 := fx.ui.nextShow(t)
	h2 := startHelper("second? ")
	fx.ui.noShow(t, 200*time.Millisecond)
	if err := fx.srv.Answer(p1.ID, "a1", false, false); err != nil {
		t.Fatal(err)
	}
	p2 := fx.ui.nextShow(t)
	if p1.Text != "first? " || p2.Text != "second? " {
		t.Fatalf("order: %q then %q", p1.Text, p2.Text)
	}
	fx.srv.Answer(p2.ID, "a2", false, false)
	if code, out := h1.wait(t); code != 0 || out != "a1\n" {
		t.Fatalf("helper1 = %d %q", code, out)
	}
	if code, out := h2.wait(t); code != 0 || out != "a2\n" {
		t.Fatalf("helper2 = %d %q", code, out)
	}
}

func TestServerHostKeyAndGeneric(t *testing.T) {
	fx := newFixture(t)
	fx.issueEnv(t, "")
	h := startHelper("Are you sure you want to continue connecting (yes/no/[fingerprint])? ")
	p := fx.ui.nextShow(t)
	if p.Kind != KindHostKey || p.CanRemember || p.Verifiable {
		t.Fatalf("host-key prompt = %+v", p)
	}
	fx.srv.Answer(p.ID, "yes", true, false)
	if code, out := h.wait(t); code != 0 || out != "yes\n" {
		t.Fatalf("helper = %d %q", code, out)
	}

	h = startHelper("user@host's password: ")
	p = fx.ui.nextShow(t)
	if p.Kind != KindGeneric || p.CanRemember || p.Verifiable {
		t.Fatalf("generic prompt = %+v", p)
	}
	fx.srv.Answer(p.ID, "pw", true, false)
	h.wait(t)
	if got := fx.cache.List(); len(got) != 0 {
		t.Fatalf("cache.List = %v, want empty", got)
	}
}

func TestServerCloseFailsPending(t *testing.T) {
	fx := newFixture(t)
	fx.issueEnv(t, "")
	h := startHelper("anything? ")
	fx.ui.nextShow(t)
	dir := filepath.Dir(os.Getenv(EnvSock))
	if err := fx.srv.Close(); err != nil {
		t.Fatal(err)
	}
	if code, _ := h.wait(t); code != 1 {
		t.Fatalf("helper code = %d, want 1", code)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("socket dir still exists: %v", err)
	}
}

func TestSSHKeygenEndToEnd(t *testing.T) {
	fx := newFixture(t)
	var shown atomic.Bool
	fx.ui.onShow = func(p Prompt) {
		shown.Store(true)
		go fx.srv.Answer(p.ID, "secret", false, false)
	}
	env, release := fx.srv.Issue("")
	defer release()
	cmd := exec.Command("ssh-keygen", "-y", "-f", fx.key)
	cmd.Env = append(os.Environ(), env...)
	cmd.Stdin = nil
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("ssh-keygen -y: %v", err)
	}
	if !shown.Load() {
		t.Fatal("ssh-keygen did not go through the askpass server")
	}
	pub, err := os.ReadFile(fx.key + ".pub")
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Join(strings.Fields(string(pub))[:2], " ")
	got := strings.Join(strings.Fields(strings.TrimSpace(string(out)))[:2], " ")
	if got != want {
		t.Fatalf("public key = %q, want %q", got, want)
	}
}

func TestServerReleaseCancelsInFlightPrompt(t *testing.T) {
	fx := newFixture(t)
	env, release := fx.srv.Issue("op1")
	setEnv(t, env)
	h := startHelper(passPrompt(fx.key))
	p := fx.ui.nextShow(t)
	release()
	select {
	case id := <-fx.ui.cancels:
		if id != p.ID {
			t.Fatalf("Cancel(%q), want %q", id, p.ID)
		}
	case <-time.After(waitTimeout):
		t.Fatal("timed out waiting for UI.Cancel")
	}
	if code, out := h.wait(t); code != 1 || out != "" {
		t.Fatalf("helper = %d %q", code, out)
	}
	if err := fx.srv.Answer(p.ID, "secret", true, false); err == nil {
		t.Fatal("Answer after release: want error")
	}
	if got := fx.cache.List(); len(got) != 0 {
		t.Fatalf("cache.List = %v, want empty", got)
	}
	if got := fx.cancelledOps(); len(got) != 0 {
		t.Fatalf("CancelOp calls = %v, want none", got)
	}
}

func TestServerReleaseShowsNextPrompt(t *testing.T) {
	fx := newFixture(t)
	envA, releaseA := fx.srv.Issue("")
	envB, releaseB := fx.srv.Issue("")
	defer releaseB()
	setEnv(t, envA)
	hA := startHelper("a? ")
	pA := fx.ui.nextShow(t)
	setEnv(t, envB)
	hB := startHelper("b? ")
	fx.ui.noShow(t, 100*time.Millisecond)
	releaseA()
	pB := fx.ui.nextShow(t)
	if pB.Text != "b? " || pB.ID == pA.ID {
		t.Fatalf("next prompt = %+v", pB)
	}
	if code, _ := hA.wait(t); code != 1 {
		t.Fatalf("helper A code = %d, want 1", code)
	}
	fx.srv.Answer(pB.ID, "ok", false, false)
	if code, out := hB.wait(t); code != 0 || out != "ok\n" {
		t.Fatalf("helper B = %d %q", code, out)
	}
}

func TestServerSilentAnswerRefusedAfterRelease(t *testing.T) {
	fx := newFixture(t)
	fx.cache.Set(fx.key, "secret")
	entered := make(chan struct{})
	proceed := make(chan struct{})
	VerifyHook = func(keyPath, pass string) VerifyResult {
		close(entered)
		<-proceed
		return Verify(keyPath, pass)
	}
	t.Cleanup(func() { VerifyHook = Verify })
	env, release := fx.srv.Issue("")
	setEnv(t, env)
	h := startHelper(passPrompt(fx.key))
	select {
	case <-entered:
	case <-time.After(waitTimeout):
		t.Fatal("timed out waiting for cached-passphrase check")
	}
	release()
	close(proceed)
	if code, out := h.wait(t); code != 1 || out != "" {
		t.Fatalf("helper = %d %q", code, out)
	}
	fx.ui.noShow(t, 50*time.Millisecond)
}

func TestServerQuietNeverPrompts(t *testing.T) {
	fx := newFixture(t)
	env, release := fx.srv.IssueQuiet("op1")
	defer release()
	setEnv(t, env)
	for _, prompt := range []string{
		passPrompt(fx.key),
		"Are you sure you want to continue connecting (yes/no/[fingerprint])? ",
		"Password: ",
	} {
		if code, _ := startHelper(prompt).wait(t); code == 0 {
			t.Fatalf("quiet helper answered %q", prompt)
		}
		fx.ui.noShow(t, 100*time.Millisecond)
	}
	if ops := fx.cancelledOps(); len(ops) != 0 {
		t.Fatalf("quiet refusal cancelled ops: %v", ops)
	}
}

func TestServerQuietUsesRemembered(t *testing.T) {
	fx := newFixture(t)
	fx.cache.Set(fx.key, "secret")
	env, release := fx.srv.IssueQuiet("op1")
	defer release()
	setEnv(t, env)
	code, out := startHelper(passPrompt(fx.key)).wait(t)
	if code != 0 || out != "secret\n" {
		t.Fatalf("helper = %d %q", code, out)
	}
	fx.ui.noShow(t, 50*time.Millisecond)
}

func TestServerQuietEnvSetsGitAskpass(t *testing.T) {
	fx := newFixture(t)
	env, release := fx.srv.IssueQuiet("op1")
	defer release()
	want := "GIT_ASKPASS=" + os.Args[0]
	if !reflect.DeepEqual(filterEnv(env, "GIT_ASKPASS="), []string{want}) {
		t.Fatalf("quiet env = %v, want %s", env, want)
	}
	loud, rel2 := fx.srv.Issue("op2")
	defer rel2()
	if len(filterEnv(loud, "GIT_ASKPASS=")) != 0 {
		t.Fatal("normal env must not set GIT_ASKPASS")
	}
}

func filterEnv(env []string, prefix string) []string {
	var out []string
	for _, kv := range env {
		if strings.HasPrefix(kv, prefix) {
			out = append(out, kv)
		}
	}
	return out
}
