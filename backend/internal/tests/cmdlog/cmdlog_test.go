package cmdlogtests

import (
	"strings"
	"sync"
	"testing"
	"unicode/utf8"

	. "consen-scribble/internal/cmdlog"
)

// The log is global state: no test here is parallel, and each starts clean.

func TestStartFinishSince(t *testing.T) {
	Clear()
	id := Start("git", "/r", []string{"status"}, "")
	p := Since(0)
	if len(p.Entries) != 1 {
		t.Fatalf("entries = %d", len(p.Entries))
	}
	e := p.Entries[0]
	if e.ID != id || e.Kind != "git" || e.Dir != "/r" || e.Duration != -1 || e.ExitCode != -1 || e.Started <= 0 {
		t.Errorf("running entry = %+v", e)
	}
	s := p.Seq
	Finish(id, 0, false, "")
	p = Since(s)
	if len(p.Entries) != 1 || p.Entries[0].ID != id || p.Entries[0].Duration < 0 || p.Entries[0].ExitCode != 0 {
		t.Errorf("finished = %+v", p.Entries)
	}
	if q := Since(Since(0).Seq); len(q.Entries) != 0 || q.Entries == nil {
		t.Errorf("Since(current) = %+v", q)
	}
}

func TestCapacity(t *testing.T) {
	Clear()
	ids := make([]int64, 1005)
	for i := range ids {
		ids[i] = Start("git", "/r", []string{"x"}, "")
	}
	es := Since(0).Entries
	if len(es) != Capacity {
		t.Fatalf("len = %d", len(es))
	}
	if es[0].ID != ids[5] || es[len(es)-1].ID != ids[1004] {
		t.Errorf("first %d last %d, want %d %d", es[0].ID, es[len(es)-1].ID, ids[5], ids[1004])
	}
	Finish(ids[0], 1, false, "late") // evicted: no-op
	if got := Since(0).Entries; len(got) != Capacity || got[0].ID != ids[5] {
		t.Errorf("evicted Finish changed the ring")
	}
}

func TestArgCapsAndOutputTail(t *testing.T) {
	Clear()
	args := make([]string, 70)
	for i := range args {
		args[i] = "a"
	}
	args[0] = strings.Repeat("b", 2000)
	id := Start("git", "/r", args, "")
	e := Since(0).Entries[0]
	if len(e.Args) != 64 || e.Args[63] != "… (7 more)" {
		t.Errorf("args len %d last %q", len(e.Args), e.Args[len(e.Args)-1])
	}
	if e.Args[0] != strings.Repeat("b", 1024)+"…" {
		t.Errorf("long arg len %d", len(e.Args[0]))
	}
	Finish(id, 1, false, strings.Repeat("ố", 10000))
	out := Since(0).Entries[0].Output
	if len(out) > 4096 || !utf8.ValidString(out) || len(out) < 4090 {
		t.Errorf("output len %d valid %v", len(out), utf8.ValidString(out))
	}
}

func TestStartCopiesArgs(t *testing.T) {
	Clear()
	args := []string{"a", "b"}
	Start("git", "/r", args, "")
	args[0] = "changed"
	if Since(0).Entries[0].Args[0] != "a" {
		t.Error("Start kept the caller's slice")
	}
	e := Since(0).Entries[0]
	e.Args[0] = "mutated"
	if Since(0).Entries[0].Args[0] != "a" {
		t.Error("Since returned the ring's own slice")
	}
}

func TestClearReturnsSeq(t *testing.T) {
	Clear()
	Start("git", "/r", nil, "")
	s := Clear()
	if got := Since(0); len(got.Entries) != 0 || got.Seq != s {
		t.Errorf("after Clear: %+v, seq %d", got, s)
	}
}

func TestConcurrent(t *testing.T) {
	Clear()
	var wg sync.WaitGroup
	for g := 0; g < 50; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 20; i++ {
				id := Start("git", "/r", []string{"x"}, "")
				Since(0)
				Finish(id, 0, false, "ok")
			}
		}()
	}
	wg.Wait()
	if n := len(Since(0).Entries); n != Capacity {
		t.Errorf("entries = %d", n)
	}
}
