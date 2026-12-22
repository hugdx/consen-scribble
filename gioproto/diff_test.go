package main

import (
	"fmt"
	"strings"
	"testing"

	"consen-scribble/internal/git"
)

func plainText(s []span) string {
	var b strings.Builder
	for _, x := range s {
		b.WriteString(strings.Repeat(" ", max(0, x.col-len([]rune(b.String())))))
		b.WriteString(x.text)
	}
	return strings.TrimRight(b.String(), " ")
}

func TestSpansMatchLines(t *testing.T) {
	h := git.DiffHunk{Header: "@@ -0,0 +1,1000 @@"}
	for i := range 1000 {
		h.Lines = append(h.Lines, git.DiffLine{Kind: git.LineAdd, NewLine: i + 1, Text: fmt.Sprintf("\tx%d := \"việt\" // c", i)})
	}
	for _, path := range []string{"a.go", "a.unknown"} {
		d := newDiffDoc(git.FileDiff{Path: path, Hunks: []git.DiffHunk{h}})
		for _, i := range []int{1, 199, 200, 201, 999, 1000} {
			want := fmt.Sprintf("    x%d := \"việt\" // c", i-1)
			if got := plainText(d.spans(i)); got != want {
				t.Errorf("%s row %d = %q, want %q", path, i, got, want)
			}
		}
	}
}

func TestChunksAreBounded(t *testing.T) {
	h := git.DiffHunk{Lines: make([]git.DiffLine, 20000)}
	d := newDiffDoc(git.FileDiff{Path: "a.go", Hunks: []git.DiffHunk{h}})
	for i := range d.rows {
		d.spans(i)
	}
	if len(d.chunks) > hlKeep {
		t.Errorf("%d chunks kept", len(d.chunks))
	}
}
