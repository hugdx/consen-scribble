package gittests

import (
	. "consen-scribble/internal/git"

	"reflect"
	"testing"
)

func mk(h string, parents ...string) Commit { return Commit{Hash: h, Parents: parents} }

func TestGraphLinear(t *testing.T) {
	rows := LayoutGraph([]Commit{mk("c", "b"), mk("b", "a"), mk("a")}, nil)
	for i, r := range rows {
		if r.Lane != 0 || r.Lanes != 1 {
			t.Fatalf("row %d lane=%d lanes=%d", i, r.Lane, r.Lanes)
		}
	}
	if len(rows[0].Edges) != 1 || rows[0].Edges[0].FromLane != -1 {
		t.Fatalf("tip edges: %+v", rows[0].Edges)
	}
	if len(rows[2].Edges) != 1 || rows[2].Edges[0].ToLane != -1 {
		t.Fatalf("root edges: %+v", rows[2].Edges)
	}
}

func TestGraphBranchMerge(t *testing.T) {
	// m merges a(first) and b; both children of base
	cs := []Commit{mk("m", "a", "b"), mk("a", "base"), mk("b", "base"), mk("base")}
	rows := LayoutGraph(cs, nil)
	if rows[0].Lane != 0 || rows[1].Lane != 0 || rows[2].Lane != 1 {
		t.Fatalf("lanes %d %d %d", rows[0].Lane, rows[1].Lane, rows[2].Lane)
	}
	if rows[0].Lanes != 2 {
		t.Fatalf("lanes=%d", rows[0].Lanes)
	}
	// base converges two lanes
	in := 0
	for _, e := range rows[3].Edges {
		if e.ToLane == -1 {
			in++
		}
	}
	if rows[3].Lane != 0 || in != 2 {
		t.Fatalf("base lane=%d incoming=%d", rows[3].Lane, in)
	}
	if rows[1].Color == rows[2].Color {
		t.Fatal("branches share colour")
	}
}

func TestGraphOctopus(t *testing.T) {
	cs := []Commit{mk("m", "a", "b", "c"), mk("a"), mk("b"), mk("c")}
	rows := LayoutGraph(cs, nil)
	if rows[0].Lanes != 3 {
		t.Fatalf("lanes=%d", rows[0].Lanes)
	}
	out := 0
	for _, e := range rows[0].Edges {
		if e.FromLane == -1 {
			out++
		}
	}
	if out != 3 || rows[2].Lane != 1 || rows[3].Lane != 2 {
		t.Fatalf("out=%d lanes %d %d", out, rows[2].Lane, rows[3].Lane)
	}
}

func TestGraphMultipleRoots(t *testing.T) {
	rows := LayoutGraph([]Commit{mk("x", "y"), mk("p", "q"), mk("y"), mk("q")}, nil)
	if rows[0].Lane != 0 || rows[1].Lane != 1 || rows[2].Lane != 0 || rows[3].Lane != 1 {
		t.Fatalf("%d %d %d %d", rows[0].Lane, rows[1].Lane, rows[2].Lane, rows[3].Lane)
	}
	// root y frees lane 0; q still passes at lane 1 in row 2
	found := false
	for _, e := range rows[2].Edges {
		if e.FromLane == 1 && e.ToLane == 1 {
			found = true
		}
	}
	if !found {
		t.Fatalf("missing pass-through: %+v", rows[2].Edges)
	}
}

func TestGraphPagination(t *testing.T) {
	cs := []Commit{
		mk("m2", "m1", "f2"), mk("f2", "f1"), mk("m1", "a", "f1"), mk("f1", "base"),
		mk("a", "base"), mk("o", "x"), mk("base"), mk("x"),
	}
	full := LayoutGraph(cs, nil)
	for split := 1; split < len(cs); split++ {
		st := &GraphState{}
		got := append(LayoutGraph(cs[:split], st), LayoutGraph(cs[split:], st)...)
		if !reflect.DeepEqual(full, got) {
			t.Fatalf("split %d differs", split)
		}
	}
}

func TestLinearRows(t *testing.T) {
	rows := LinearRows([]Commit{mk("b", "a"), mk("a")})
	if len(rows) != 2 {
		t.Fatalf("rows: %d", len(rows))
	}
	for _, r := range rows {
		if r.Lane != 0 || r.Lanes != 1 || len(r.Edges) != 0 || r.Edges == nil {
			t.Fatalf("row: %+v", r)
		}
	}
}
