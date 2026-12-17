package gittests

import (
	"context"
	"strings"
	"testing"
)

func TestReflog(t *testing.T) {
	r, c2 := lostFixture(t)
	ctx := context.Background()

	l, err := r.Reflog(ctx, "", 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(l) < 3 {
		t.Fatalf("entries = %+v", l)
	}
	if l[0].Selector != "HEAD@{0}" || !strings.HasPrefix(l[0].Action, "reset: moving to") {
		t.Errorf("[0] = %+v", l[0])
	}
	if l[1].Hash != c2 || l[1].Subject != "c2" || l[1].Selector != "HEAD@{1}" || l[1].Time <= 0 || l[1].ShortHash == "" {
		t.Errorf("[1] = %+v", l[1])
	}

	p, err := r.Reflog(ctx, "HEAD", 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(p) != 1 || p[0].Selector != "HEAD@{1}" || p[0].Hash != c2 {
		t.Errorf("page = %+v", p)
	}

	b, err := r.Reflog(ctx, "refs/heads/main", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(b) < 3 {
		t.Errorf("main reflog = %+v", b)
	}

	if _, err := r.Reflog(ctx, "-x", 0, 0); err == nil || !strings.Contains(err.Error(), "invalid revision") {
		t.Errorf("-x err = %v", err)
	}
}
