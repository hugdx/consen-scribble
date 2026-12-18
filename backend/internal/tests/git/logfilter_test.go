package gittests

import (
	. "consen-scribble/internal/git"

	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// commitAs writes rel, commits it with the given author ("Name <mail>"), committer name and date (author+committer).
func commitAs(t *testing.T, r *Runner, rel, content, msg, author, committer, date string) string {
	t.Helper()
	t.Setenv("GIT_AUTHOR_DATE", date)
	t.Setenv("GIT_COMMITTER_DATE", date)
	t.Setenv("GIT_COMMITTER_NAME", committer)
	writeFile(t, r, rel, content)
	mustGit(t, r, "add", "--", rel)
	mustGit(t, r, "commit", "-q", "-m", msg, "--author="+author)
	return mustGit(t, r, "rev-parse", "HEAD")
}

func logRows(t *testing.T, r *Runner, o LogOptions) []GraphRow {
	t.Helper()
	p, err := r.Log(bctx, o)
	if err != nil {
		t.Fatalf("Log(%+v): %v", o, err)
	}
	return p.Rows
}

func subjects(t *testing.T, r *Runner, o LogOptions) []string {
	t.Helper()
	out := []string{}
	for _, row := range logRows(t, r, o) {
		out = append(out, row.Commit.Subject)
	}
	return out
}

func filterRepo(t *testing.T) *Runner {
	r := newTestRepo(t)
	commitAs(t, r, "a.txt", "1\n", "first alpha", "Alice <a@x.com>", "Test User", "2020-01-01T10:00:00Z")
	commitAs(t, r, "a.txt", "2\n", "second beta", "Bob <b@x.com>", "Test User", "2020-02-01T10:00:00Z")
	commitAs(t, r, "b.txt", "x\n", "third alpha", "Alice <a@x.com>", "Carol", "2020-03-01T10:00:00Z")
	commitAs(t, r, "a.txt", "3\n", "fourth gamma", "Bob <b@x.com>", "Test User", "2020-04-01T10:00:00Z")
	return r
}

func TestLogFilterFields(t *testing.T) {
	r := filterRepo(t)
	tests := []struct {
		name string
		o    LogOptions
		want []string
	}{
		{"author", LogOptions{Author: "alice"}, []string{"third alpha", "first alpha"}},
		{"author+dates", LogOptions{Author: "Alice", Since: "2020-01-15", Until: "2020-03-15"}, []string{"third alpha"}},
		{"committer", LogOptions{Committer: "carol"}, []string{"third alpha"}},
		{"message ci", LogOptions{Message: "ALPHA"}, []string{"third alpha", "first alpha"}},
		{"message regex", LogOptions{Message: "al(pha)$", Regex: true}, []string{"third alpha", "first alpha"}},
		{"message fixed", LogOptions{Message: "al(pha)$"}, []string{}},
		{"author fixed dot", LogOptions{Author: "Ali.e"}, []string{}},
		{"author regex dot", LogOptions{Author: "Ali.e", Regex: true}, []string{"third alpha", "first alpha"}},
		{"pickaxe", LogOptions{Pickaxe: "x"}, []string{"third alpha"}},
		{"pickaxe regex", LogOptions{Pickaxe: "^[23]$", PickaxeRegex: true}, []string{"fourth gamma", "second beta"}},
		{"dash value", LogOptions{Author: "-x"}, []string{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := subjects(t, r, tc.o); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %v want %v", got, tc.want)
			}
		})
	}
}

func TestLogFilterErrors(t *testing.T) {
	r := filterRepo(t)
	tests := []struct {
		name, contains string
		o              LogOptions
	}{
		{"bad regex", "", LogOptions{Message: "(", Regex: true}},
		{"merge conflict", "cannot combine", LogOptions{NoMerges: true, MergesOnly: true}},
		{"bad order", "", LogOptions{Order: "bogus"}},
		{"raw output", "", LogOptions{RawArgs: []string{"--output=out.txt"}}},
	}
	for _, tc := range tests {
		_, err := r.Log(bctx, tc.o)
		if err == nil {
			t.Fatalf("%s: expected error", tc.name)
		}
		if tc.contains != "" && !strings.Contains(err.Error(), tc.contains) {
			t.Fatalf("%s: error %q lacks %q", tc.name, err, tc.contains)
		}
	}
	if _, err := os.Stat(filepath.Join(r.Dir, "out.txt")); err == nil {
		t.Fatal("out.txt was created")
	}
}

func TestValidateLogArgs(t *testing.T) {
	if err := ValidateLogArgs([]string{"--author=Alice", "--since=2020-01-15", "--no-merges", "--branches=fe*", "--all-match"}); err != nil {
		t.Fatal(err)
	}
	for _, a := range []string{"--output=x", "-o", "main", "--", "--format=%H", "-p", "--exec=x", "", "--author", "--author="} {
		err := ValidateLogArgs([]string{a})
		if err == nil || !strings.Contains(err.Error(), "unsupported git log option") {
			t.Fatalf("%q: err = %v", a, err)
		}
	}
}

func TestLogRawArgs(t *testing.T) {
	r := filterRepo(t)
	got := subjects(t, r, LogOptions{RawArgs: []string{"--author=Bob"}})
	if want := []string{"fourth gamma", "second beta"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestLogMergeFilters(t *testing.T) {
	r := newTestRepo(t)
	commitFile(t, r, "base.txt", "b\n", "base")
	mustGit(t, r, "tag", "v0")
	mustGit(t, r, "checkout", "-q", "-b", "feat")
	commitFile(t, r, "f.txt", "f\n", "feat1")
	mustGit(t, r, "checkout", "-q", "main")
	commitFile(t, r, "m.txt", "m\n", "main1")
	mustGit(t, r, "merge", "--no-ff", "-q", "-m", "merge feat", "feat")

	if got, want := subjects(t, r, LogOptions{MergesOnly: true}), []string{"merge feat"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("merges: %v", got)
	}
	rows := logRows(t, r, LogOptions{NoMerges: true})
	if len(rows) != 3 {
		t.Fatalf("no-merges: %d rows", len(rows))
	}
	for _, row := range rows {
		if len(row.Commit.Parents) == 2 {
			t.Fatal("merge commit in --no-merges")
		}
	}
	rows = logRows(t, r, LogOptions{FirstParent: true})
	var got []string
	for _, row := range rows {
		got = append(got, row.Commit.Subject)
	}
	if want := []string{"merge feat", "main1", "base"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("first-parent: %v", got)
	}
	if len(rows[0].Commit.Parents) != 1 {
		t.Fatalf("parents not truncated: %v", rows[0].Commit.Parents)
	}
	dec := strings.Join(subjects(t, r, LogOptions{AllRefs: true, SimplifyByDecoration: true}), "|")
	for _, s := range []string{"merge feat", "feat1", "base"} {
		if !strings.Contains(dec, s) {
			t.Fatalf("decoration: missing %q in %s", s, dec)
		}
	}
	if strings.Contains(dec, "main1") {
		t.Fatalf("decoration: unexpected main1 in %s", dec)
	}
	if got, want := subjects(t, r, LogOptions{AllRefs: true, BranchFilter: "fe*"}), []string{"feat1", "base"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("branch filter: %v", got)
	}
	for _, o := range []string{"topo", "author-date", "default"} {
		if n := len(logRows(t, r, LogOptions{Order: o})); n != 4 {
			t.Fatalf("order %s: %d rows", o, n)
		}
	}
}

func TestLogMaxCount(t *testing.T) {
	r := filterRepo(t)
	p, err := r.Log(bctx, LogOptions{Limit: 2, MaxCount: 3})
	if err != nil || len(p.Rows) != 2 || !p.HasMore {
		t.Fatalf("page1: %v %d %v", err, len(p.Rows), p.HasMore)
	}
	p, err = r.Log(bctx, LogOptions{Skip: 2, Limit: 2, MaxCount: 3})
	if err != nil || len(p.Rows) != 1 || p.HasMore {
		t.Fatalf("page2: %v %d %v", err, len(p.Rows), p.HasMore)
	}
	p, err = r.Log(bctx, LogOptions{Skip: 3, MaxCount: 3})
	if err != nil || len(p.Rows) != 0 || p.HasMore {
		t.Fatalf("page3: %v %d %v", err, len(p.Rows), p.HasMore)
	}
}

func TestLogPathRewritesParents(t *testing.T) {
	r := filterRepo(t)
	second := mustGit(t, r, "rev-parse", "HEAD~2")
	rows := logRows(t, r, LogOptions{Path: "a.txt"})
	if len(rows) == 0 || rows[0].Commit.Subject != "fourth gamma" {
		t.Fatalf("rows: %+v", rows)
	}
	if !reflect.DeepEqual(rows[0].Commit.Parents, []string{second}) {
		t.Fatalf("parents %v want %v", rows[0].Commit.Parents, second)
	}
}

func TestLogFilteredIsLinear(t *testing.T) {
	r := filterRepo(t)
	rows := logRows(t, r, LogOptions{Author: "Alice"})
	if len(rows) != 2 {
		t.Fatalf("rows: %d", len(rows))
	}
	for _, row := range rows {
		if row.Lane != 0 || len(row.Edges) != 0 || row.Lanes != 1 {
			t.Fatalf("row not linear: %+v", row)
		}
	}
	if (LogOptions{Path: "a"}).Filtered() || (LogOptions{FirstParent: true}).Filtered() || (LogOptions{Since: "x"}).Filtered() {
		t.Fatal("unexpected Filtered() true")
	}
	if !(LogOptions{Message: "m"}).Filtered() || !(LogOptions{RawArgs: []string{"--all"}}).Filtered() {
		t.Fatal("expected Filtered() true")
	}
}

func TestLogFilteredAdvancesState(t *testing.T) {
	r := filterRepo(t)
	st := &GraphState{}
	p, err := r.LogWithState(bctx, LogOptions{Author: "Bob", Limit: 1}, st)
	if err != nil || len(p.Rows) != 1 || st.Rows != 1 {
		t.Fatalf("err=%v rows=%d state.Rows=%d", err, len(p.Rows), st.Rows)
	}
}

func TestLogSearchExclusiveWithFields(t *testing.T) {
	r := filterRepo(t)
	_, err := r.Log(bctx, LogOptions{Search: "alpha", Author: "Alice"})
	if err == nil || !strings.Contains(err.Error(), "search cannot be combined") {
		t.Fatalf("err = %v", err)
	}
	if !(LogOptions{Search: "  "}).Filtered() == false {
		t.Fatal("whitespace Search must not count as filtered")
	}
}
