package gittests

import (
	"consen-scribble/internal/editor"
	. "consen-scribble/internal/git"

	"fmt"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
)

// linearRepo commits f<i>.txt = "<i>\n" with subject c<i> for i = 1..n.
func linearRepo(t *testing.T, n int) (*Runner, []string) {
	t.Helper()
	r := newTestRepo(t)
	var hs []string
	for i := 1; i <= n; i++ {
		hs = append(hs, commitFile(t, r, fmt.Sprintf("f%d.txt", i), fmt.Sprintf("%d\n", i), fmt.Sprintf("c%d", i)))
	}
	return r, hs
}

func subjectsFrom(t *testing.T, r *Runner, n int) []string {
	t.Helper()
	out := mustGit(t, r, "log", fmt.Sprintf("-%d", n), "--format=%s")
	return strings.Split(out, "\n")
}

func TestParseFormatTodo(t *testing.T) {
	got := ParseTodo("pick 1a2b # one\np 3c4d two\nfixup -C 5e6f # x\nexec make test\nbreak\nupdate-ref refs/heads/mid\n\n# comment\nnoop\n")
	want := []TodoItem{
		{Action: "pick", Hash: "1a2b", Subject: "one"}, {Action: "pick", Hash: "3c4d", Subject: "two"},
		{Action: "fixup", Hash: "5e6f", Subject: "x", Arg: "-C"},
		{Action: "exec", Arg: "make test"}, {Action: "break"}, {Action: "update-ref", Arg: "refs/heads/mid"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ParseTodo = %#v\nwant %#v", got, want)
	}
	h1, h2 := strings.Repeat("a", 40), strings.Repeat("b", 40)
	text, err := FormatTodo([]TodoItem{{Action: "pick", Hash: h1}, {Action: "fixup", Hash: h2, Arg: "-c"}, {Action: "exec", Arg: "true"}})
	if err != nil || text != "pick "+h1+"\nfixup -c "+h2+"\nexec true\n" {
		t.Fatalf("FormatTodo = %q, %v", text, err)
	}
	bad := map[string][]TodoItem{
		"squash first":     {{Action: "squash", Hash: h1}, {Action: "pick", Hash: h2}},
		"fixup after drop": {{Action: "drop", Hash: h1}, {Action: "fixup", Hash: h2}},
		"short hash":       {{Action: "pick", Hash: "abc"}},
		"exec newline":     {{Action: "exec", Arg: "a\nb"}},
		"ref":              {{Action: "update-ref", Arg: "heads/x"}},
		"merge":            {{Action: "merge", Hash: h1}},
		"exec with hash":   {{Action: "exec", Hash: h1, Arg: "true"}},
		"break with arg":   {{Action: "break", Arg: "x"}},
		"empty":            {},
	}
	for name, items := range bad {
		if _, err := FormatTodo(items); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestRebaseTodoCapture(t *testing.T) {
	r, hs := linearRepo(t, 4)
	writeFile(t, r, "f2.txt", "2\nx\n")
	mustGit(t, r, "commit", "-q", "-a", "-m", "fixup! c2")
	head := mustGit(t, r, "rev-parse", "HEAD")

	subjects := func(items []TodoItem) []string {
		var s []string
		for _, it := range items {
			s = append(s, it.Subject)
		}
		return s
	}
	items, err := r.RebaseTodo(bctx, RebaseOptions{Upstream: hs[0]})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(subjects(items), []string{"c2", "c3", "c4", "fixup! c2"}) {
		t.Fatalf("subjects = %v", subjects(items))
	}
	for i, it := range items {
		if it.Action != "pick" || len(it.Hash) != 40 {
			t.Fatalf("item %d = %+v", i, it)
		}
		if want := mustGit(t, r, "rev-parse", "HEAD~"+fmt.Sprint(len(items)-1-i)); it.Hash != want {
			t.Fatalf("item %d hash %s, want %s", i, it.Hash, want)
		}
	}
	items, err = r.RebaseTodo(bctx, RebaseOptions{Upstream: hs[0], Autosquash: true})
	if err != nil {
		t.Fatal(err)
	}
	wantAct := []string{"pick", "fixup", "pick", "pick"}
	var acts []string
	for _, it := range items {
		acts = append(acts, it.Action)
	}
	if !reflect.DeepEqual(acts, wantAct) || !reflect.DeepEqual(subjects(items), []string{"c2", "fixup! c2", "c3", "c4"}) {
		t.Fatalf("autosquash todo = %+v", items)
	}
	items, err = r.RebaseTodo(bctx, RebaseOptions{Root: true})
	if err != nil || len(items) != 5 || items[0].Subject != "c1" {
		t.Fatalf("root todo = %+v, %v", items, err)
	}
	check := func() {
		t.Helper()
		if st, _ := r.RepoState(bctx); st != RepoClean {
			t.Fatalf("state = %q", st)
		}
		if mustGit(t, r, "rev-parse", "HEAD") != head {
			t.Fatal("HEAD moved")
		}
	}
	check()
	if s := mustGit(t, r, "status", "--porcelain"); s != "" {
		t.Fatalf("status not empty: %q", s)
	}

	writeFile(t, r, "f1.txt", "dirty\n")
	if _, err := r.RebaseTodo(bctx, RebaseOptions{Upstream: hs[0]}); err == nil || !strings.Contains(err.Error(), "unstaged changes") {
		t.Fatalf("dirty err = %v", err)
	}
	items, err = r.RebaseTodo(bctx, RebaseOptions{Upstream: hs[0], Autostash: true})
	if err != nil || len(items) != 4 {
		t.Fatalf("autostash todo = %+v, %v", items, err)
	}
	if !strings.Contains(mustGit(t, r, "status", "--porcelain"), "f1.txt") || readFile(t, r, "f1.txt") != "dirty\n" {
		t.Fatal("f1.txt should still be modified")
	}
	check()
	for _, o := range []RebaseOptions{{}, {Upstream: "-x"}, {Root: true, Upstream: hs[0]}} {
		if _, err := r.RebaseTodo(bctx, o); err == nil {
			t.Errorf("%+v: expected an error", o)
		}
	}
}

func todoOf(act string, hs ...string) []TodoItem {
	var items []TodoItem
	for _, h := range hs {
		items = append(items, TodoItem{Action: act, Hash: h})
	}
	return items
}

func TestInteractiveReorderSquash(t *testing.T) {
	keepingServer(t)
	r, hs := linearRepo(t, 4)
	todo := []TodoItem{{Action: "pick", Hash: hs[3]}, {Action: "pick", Hash: hs[1]}, {Action: "squash", Hash: hs[2]}}
	res, err := r.StartInteractiveRebase(bctx, RebaseOptions{Upstream: hs[0]}, todo)
	if err != nil || !res.Success || res.InProgress {
		t.Fatalf("res = %+v, %v", res, err)
	}
	if got := subjectsFrom(t, r, 3); !reflect.DeepEqual(got, []string{"c2", "c4", "c1"}) {
		t.Fatalf("subjects = %v", got)
	}
	if msg := strings.TrimSpace(mustGit(t, r, "log", "-1", "--format=%B")); msg != "c2\n\nc3" {
		t.Fatalf("squashed message = %q", msg)
	}
	for _, f := range []string{"f2.txt", "f3.txt", "f4.txt"} {
		if !exists(r, f) {
			t.Errorf("%s missing", f)
		}
	}

	r2, hs2 := linearRepo(t, 4)
	todo = []TodoItem{{Action: "pick", Hash: hs2[1]}, {Action: "drop", Hash: hs2[2]}, {Action: "pick", Hash: hs2[3]}}
	res, err = r2.StartInteractiveRebase(bctx, RebaseOptions{Upstream: hs2[0]}, todo)
	if err != nil || !res.Success {
		t.Fatalf("drop res = %+v, %v", res, err)
	}
	if exists(r2, "f3.txt") || mustGit(t, r2, "rev-list", "--count", "HEAD") != "3" {
		t.Fatal("c3 should be dropped")
	}
}

func TestInteractiveStops(t *testing.T) {
	t.Run("edit", func(t *testing.T) {
		r, hs := linearRepo(t, 4)
		todo := []TodoItem{{Action: "edit", Hash: hs[1]}, {Action: "pick", Hash: hs[2]}, {Action: "pick", Hash: hs[3]}}
		res, err := r.StartInteractiveRebase(bctx, RebaseOptions{Upstream: hs[0]}, todo)
		if err != nil || !res.Success || !res.InProgress {
			t.Fatalf("res = %+v, %v", res, err)
		}
		op, _ := r.Operation(bctx)
		want := OperationInfo{Kind: RepoRebasing, Stopped: "edit", Action: "edit", Hash: hs[1], Step: 1, Total: 3, HeadName: "main"}
		op.Subject, op.Onto, op.Remaining = "", "", 0
		if op != want {
			t.Fatalf("op = %+v\nwant %+v", op, want)
		}
		writeFile(t, r, "f2.txt", "2\nmore\n")
		mustGit(t, r, "add", "f2.txt")
		res, err = r.ContinueOperation(bctx)
		if err != nil || !res.Success || res.InProgress {
			t.Fatalf("continue = %+v, %v", res, err)
		}
		if !strings.Contains(mustGit(t, r, "show", "HEAD~2:f2.txt"), "more") {
			t.Fatal("amendment missing")
		}
	})
	t.Run("break", func(t *testing.T) {
		r, hs := linearRepo(t, 4)
		todo := []TodoItem{{Action: "pick", Hash: hs[1]}, {Action: "break"}, {Action: "pick", Hash: hs[2]}, {Action: "pick", Hash: hs[3]}}
		res, err := r.StartInteractiveRebase(bctx, RebaseOptions{Upstream: hs[0]}, todo)
		if err != nil || !res.InProgress {
			t.Fatalf("res = %+v, %v", res, err)
		}
		if op, _ := r.Operation(bctx); op.Stopped != "break" {
			t.Fatalf("stopped = %q", op.Stopped)
		}
		if err := r.AbortOperation(bctx); err != nil {
			t.Fatal(err)
		}
		if mustGit(t, r, "rev-parse", "HEAD") != hs[3] {
			t.Fatal("abort did not restore HEAD")
		}
	})
	t.Run("exec", func(t *testing.T) {
		r, hs := linearRepo(t, 4)
		todo := []TodoItem{{Action: "pick", Hash: hs[1]}, {Action: "exec", Arg: "false"}, {Action: "pick", Hash: hs[2]}, {Action: "pick", Hash: hs[3]}}
		res, err := r.StartInteractiveRebase(bctx, RebaseOptions{Upstream: hs[0]}, todo)
		if err != nil || res.Success || !res.InProgress {
			t.Fatalf("res = %+v, %v", res, err)
		}
		op, _ := r.Operation(bctx)
		if op.Stopped != "exec" || op.Arg != "false" {
			t.Fatalf("op = %+v", op)
		}
		res, err = r.ContinueOperation(bctx)
		if err != nil || !res.Success {
			t.Fatalf("continue = %+v, %v", res, err)
		}
	})
}

func TestInteractiveConflictBanner(t *testing.T) {
	r := newTestRepo(t)
	p := commitFile(t, r, "c.txt", "a\n", "base")
	a := commitFile(t, r, "c.txt", "A\n", "A")
	b := commitFile(t, r, "c.txt", "B\n", "B")
	res, err := r.StartInteractiveRebase(bctx, RebaseOptions{Upstream: p},
		[]TodoItem{{Action: "pick", Hash: b}, {Action: "pick", Hash: a}})
	if err != nil || res.Success || !res.InProgress || !reflect.DeepEqual(res.Conflicts, []string{"c.txt"}) {
		t.Fatalf("res = %+v, %v", res, err)
	}
	st := mustStatus(t, r)
	if st.State != RepoRebasing || st.Operation.Stopped != "conflict" || st.Operation.Hash != b {
		t.Fatalf("status = %+v", st.Operation)
	}
	if err := r.AbortOperation(bctx); err != nil {
		t.Fatal(err)
	}
	if st := mustStatus(t, r); st.State != RepoClean {
		t.Fatalf("state after abort = %q", st.State)
	}
}

func TestInteractiveRejectedTodoAborts(t *testing.T) {
	r, hs := linearRepo(t, 3)
	bad := strings.Repeat("0", 39) + "1"
	_, err := r.StartInteractiveRebase(bctx, RebaseOptions{Upstream: hs[0]}, todoOf("pick", bad))
	if err == nil || !strings.Contains(err.Error(), "rejected the todo list") {
		t.Fatalf("err = %v", err)
	}
	if st, _ := r.RepoState(bctx); st != RepoClean {
		t.Fatalf("state = %q", st)
	}
	if mustGit(t, r, "rev-parse", "HEAD") != hs[2] {
		t.Fatal("HEAD moved")
	}
}

type answerUI struct {
	mu   sync.Mutex
	srv  *editor.Server
	text string
	echo bool // answer with the proposed message unchanged
	got  []editor.MessagePrompt
}

func (u *answerUI) Show(p editor.MessagePrompt) {
	u.mu.Lock()
	u.got = append(u.got, p)
	u.mu.Unlock()
	text := u.text
	if u.echo {
		text = p.Message
	}
	go u.srv.Answer(p.ID, text, false)
}
func (u *answerUI) Cancel(string) {}

func askingServer(t *testing.T, text string) *answerUI {
	t.Helper()
	ui := &answerUI{text: text}
	srv, err := editor.NewServer(ui)
	if err != nil {
		t.Fatal(err)
	}
	ui.srv = srv
	t.Cleanup(func() { srv.Close() })
	old := MessageEditorEnv
	MessageEditorEnv = srv.Issue
	t.Cleanup(func() { MessageEditorEnv = old })
	return ui
}

// keepingServer answers every message prompt with the proposed text, like a
// user pressing OK.
func keepingServer(t *testing.T) {
	t.Helper()
	askingServer(t, "").echo = true
}

func TestInteractiveRewordAsksUI(t *testing.T) {
	ui := askingServer(t, "asked ✓ #1")
	r, hs := linearRepo(t, 3)
	todo := []TodoItem{{Action: "reword", Hash: hs[1]}, {Action: "pick", Hash: hs[2]}}
	res, err := r.StartInteractiveRebase(bctx, RebaseOptions{Upstream: hs[0]}, todo)
	if err != nil || !res.Success {
		t.Fatalf("res = %+v, %v", res, err)
	}
	if msg := strings.TrimSpace(mustGit(t, r, "log", "-1", "--format=%B", "HEAD~1")); msg != "asked ✓ #1" {
		t.Fatalf("message = %q", msg)
	}
	ui.mu.Lock()
	defer ui.mu.Unlock()
	if len(ui.got) != 1 || ui.got[0].Action != "reword" || ui.got[0].Hash != hs[1] || ui.got[0].Message != "c2" {
		t.Fatalf("prompts = %+v", ui.got)
	}
}

func TestInteractiveRewordKeepsHashLine(t *testing.T) {
	askingServer(t, "#42 fix the thing\n\nbody")
	r, hs := linearRepo(t, 3)
	todo := []TodoItem{{Action: "reword", Hash: hs[1]}, {Action: "pick", Hash: hs[2]}}
	res, err := r.StartInteractiveRebase(bctx, RebaseOptions{Upstream: hs[0]}, todo)
	if err != nil || !res.Success {
		t.Fatalf("res = %+v, %v", res, err)
	}
	if msg := strings.TrimSpace(mustGit(t, r, "log", "-1", "--format=%B", "HEAD~1")); msg != "#42 fix the thing\n\nbody" {
		t.Fatalf("message = %q", msg)
	}
}

func TestRebaseWithOptions(t *testing.T) {
	t.Run("onto", func(t *testing.T) {
		r, _ := linearRepo(t, 1)
		mustGit(t, r, "switch", "-q", "-c", "other")
		commitFile(t, r, "o1.txt", "o\n", "o1")
		mustGit(t, r, "switch", "-q", "-c", "feat", "main")
		commitFile(t, r, "g1.txt", "1\n", "f1")
		commitFile(t, r, "g2.txt", "2\n", "f2")
		res, err := r.RebaseWith(bctx, RebaseOptions{Upstream: "feat~1", Onto: "other"})
		if err != nil || !res.Success {
			t.Fatalf("res = %+v, %v", res, err)
		}
		if got := subjectsFrom(t, r, 3); !reflect.DeepEqual(got, []string{"f2", "o1", "c1"}) {
			t.Fatalf("subjects = %v", got)
		}
	})
	t.Run("autosquash", func(t *testing.T) {
		r, hs := linearRepo(t, 3)
		writeFile(t, r, "f2.txt", "2\nfix\n")
		mustGit(t, r, "commit", "-q", "-a", "-m", "fixup! c2")
		res, err := r.RebaseWith(bctx, RebaseOptions{Upstream: hs[0], Autosquash: true})
		if err != nil || !res.Success || res.InProgress {
			t.Fatalf("res = %+v, %v", res, err)
		}
		if mustGit(t, r, "rev-list", "--count", "HEAD") != "3" || strings.Contains(mustGit(t, r, "log", "--format=%s"), "fixup!") {
			t.Fatal("fixup not squashed")
		}
		if !strings.Contains(mustGit(t, r, "show", "HEAD~1:f2.txt"), "fix") {
			t.Fatal("fixup content missing")
		}
	})
	t.Run("dates", func(t *testing.T) {
		r := newTestRepo(t)
		var hs []string
		for i := 1; i <= 3; i++ {
			t.Setenv("GIT_AUTHOR_DATE", fmt.Sprintf("2020-01-0%dT00:00:00Z", i))
			t.Setenv("GIT_COMMITTER_DATE", fmt.Sprintf("2021-01-0%dT00:00:00Z", i))
			hs = append(hs, commitFile(t, r, fmt.Sprintf("f%d.txt", i), "x\n", fmt.Sprintf("c%d", i)))
		}
		t.Setenv("GIT_AUTHOR_DATE", "")
		t.Setenv("GIT_COMMITTER_DATE", "")
		os.Unsetenv("GIT_AUTHOR_DATE")
		os.Unsetenv("GIT_COMMITTER_DATE")
		if res, err := r.RebaseWith(bctx, RebaseOptions{Upstream: hs[0], IgnoreDate: true}); err != nil || !res.Success {
			t.Fatalf("ignore-date: %+v, %v", res, err)
		}
		if y := mustGit(t, r, "log", "-1", "--format=%ad", "--date=format:%Y"); y == "2020" {
			t.Fatalf("author year still %s", y)
		}
		if res, err := r.RebaseWith(bctx, RebaseOptions{Upstream: hs[0], CommitterDateIsAuthorDate: true}); err != nil || !res.Success {
			t.Fatalf("committer-date: %+v, %v", res, err)
		}
		if mustGit(t, r, "log", "-1", "--format=%at") != mustGit(t, r, "log", "-1", "--format=%ct") {
			t.Fatal("author and committer dates differ")
		}
	})
	t.Run("update-refs", func(t *testing.T) {
		r, hs := linearRepo(t, 3)
		if !r.Features(bctx).UpdateRefs {
			t.Skip("git < 2.38")
		}
		mustGit(t, r, "branch", "mid", "HEAD~1")
		res, err := r.RebaseWith(bctx, RebaseOptions{Upstream: hs[0], UpdateRefs: true, IgnoreDate: true})
		if err != nil || !res.Success {
			t.Fatalf("res = %+v, %v", res, err)
		}
		if mustGit(t, r, "rev-parse", "mid") != mustGit(t, r, "rev-parse", "HEAD~1") {
			t.Fatal("mid was not moved with the rebase")
		}
	})
	t.Run("invalid", func(t *testing.T) {
		r, _ := linearRepo(t, 2)
		for _, o := range []RebaseOptions{{}, {Upstream: "-x"}} {
			if _, err := r.RebaseWith(bctx, o); err == nil {
				t.Errorf("%+v: expected an error", o)
			}
		}
	})
}

func TestRebaseTodoRefNamedLikeHash(t *testing.T) {
	r, hs := linearRepo(t, 4)
	// A branch named like the short hash of c3 but pointing at c2.
	mustGit(t, r, "branch", hs[2][:7], hs[1])
	items, err := r.RebaseTodo(bctx, RebaseOptions{Upstream: hs[0]})
	if err != nil {
		t.Fatal(err)
	}
	for i, it := range items {
		if it.Hash != hs[i+1] {
			t.Fatalf("item %d hash %s, want %s", i, it.Hash, hs[i+1])
		}
	}
	// Abbreviated hashes (older git) are resolved by object prefix, not as refs.
	short := []TodoItem{{Action: "pick", Hash: hs[2][:7]}, {Action: "exec", Arg: "true"}, {Action: "pick", Hash: hs[3][:12]}}
	got, err := r.ExpandTodoHashes(bctx, short)
	if err != nil || got[0].Hash != hs[2] || got[2].Hash != hs[3] {
		t.Fatalf("expanded = %+v, %v", got, err)
	}
	if _, err := r.ExpandTodoHashes(bctx, []TodoItem{{Action: "pick", Hash: "zzzz"}}); err == nil {
		t.Fatal("non-hex prefix should fail")
	}
	if _, err := r.ExpandTodoHashes(bctx, []TodoItem{{Action: "pick", Hash: "0000000"}}); err == nil {
		t.Fatal("unknown prefix should fail")
	}
}

func TestSupportsAbbrevNo(t *testing.T) {
	for v, want := range map[string]bool{
		"git version 2.30.2": false, "git version 2.31.0": true, "git version 2.53.0": true,
		"git version 3.0.0": true, "git version 1.9.1": false, "garbage": false,
		"git version 2.39.2.windows.1": true,
	} {
		if got := SupportsAbbrevNo(v); got != want {
			t.Errorf("SupportsAbbrevNo(%q) = %v, want %v", v, got, want)
		}
	}
}

func TestCheckTodoFeatures(t *testing.T) {
	h := strings.Repeat("a", 40)
	plain := []TodoItem{{Action: "pick", Hash: h}, {Action: "fixup", Hash: h}}
	for _, arg := range []string{"-C", "-c"} {
		withC := []TodoItem{{Action: "pick", Hash: h}, {Action: "fixup", Hash: h, Arg: arg}}
		if err := CheckTodoFeatures(withC, false); err == nil || !strings.Contains(err.Error(), "fixup -C needs git 2.32 or newer") {
			t.Errorf("fixup %s on old git: err = %v", arg, err)
		}
		if err := CheckTodoFeatures(withC, true); err != nil {
			t.Errorf("fixup %s on new git: %v", arg, err)
		}
	}
	if err := CheckTodoFeatures(plain, false); err != nil {
		t.Errorf("plain fixup: %v", err)
	}
}

func TestContinueReportsAutostashConflict(t *testing.T) {
	r, hs := linearRepo(t, 4)
	writeFile(t, r, "f2.txt", "stashed\n")
	todo := []TodoItem{{Action: "edit", Hash: hs[1]}, {Action: "pick", Hash: hs[2]}, {Action: "pick", Hash: hs[3]}}
	res, err := r.StartInteractiveRebase(bctx, RebaseOptions{Upstream: hs[0], Autostash: true}, todo)
	if err != nil || !res.Success || !res.InProgress {
		t.Fatalf("start = %+v, %v", res, err)
	}
	writeFile(t, r, "f2.txt", "2\nmore\n")
	mustGit(t, r, "add", "f2.txt")
	res, err = r.ContinueOperation(bctx)
	if err != nil {
		t.Fatal(err)
	}
	if res.InProgress || !reflect.DeepEqual(res.Conflicts, []string{"f2.txt"}) {
		t.Fatalf("continue = %+v, want finished rebase with conflicts [f2.txt]", res)
	}
	if mustGit(t, r, "stash", "list") == "" {
		t.Fatal("the stash should be kept")
	}
}

// With no message server installed (it failed to start), squash keeps git's
// default combined message so Continue keeps working; reword stops visibly.
func TestNoServerSquashCompletesRewordStops(t *testing.T) {
	old := MessageEditorEnv
	MessageEditorEnv = nil
	t.Cleanup(func() { MessageEditorEnv = old })

	r, hs := linearRepo(t, 4)
	todo := []TodoItem{{Action: "pick", Hash: hs[1]}, {Action: "squash", Hash: hs[2]}, {Action: "pick", Hash: hs[3]}}
	res, err := r.StartInteractiveRebase(bctx, RebaseOptions{Upstream: hs[0]}, todo)
	if err != nil || !res.Success || res.InProgress {
		t.Fatalf("squash = %+v, %v", res, err)
	}
	if msg := strings.TrimSpace(mustGit(t, r, "log", "-1", "--format=%B", "HEAD~1")); msg != "c2\n\nc3" {
		t.Fatalf("combined message = %q", msg)
	}

	r2, hs2 := linearRepo(t, 3)
	res, err = r2.StartInteractiveRebase(bctx, RebaseOptions{Upstream: hs2[0]},
		[]TodoItem{{Action: "reword", Hash: hs2[1]}, {Action: "pick", Hash: hs2[2]}})
	if err != nil {
		t.Fatalf("reword err = %v", err)
	}
	if !res.InProgress {
		t.Fatalf("reword without a server should leave the rebase in progress: %+v", res)
	}
}
