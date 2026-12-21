package main

import (
	"image/color"
	"os"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"

	"consen-scribble/internal/git"
)

const (
	hlChunk   = 200 // lines highlighted at a time
	hlContext = 100 // lines before a chunk, so that most comments and strings start inside it
	hlKeep    = 8   // chunks kept
	hlMaxLine = 2000
	maxCols   = 1000 // characters drawn per line
)

// diffRow is one display row: a hunk header (line == nil) or a diff line.
type diffRow struct {
	header string
	file   bool // header of the file, not of a hunk
	line   *git.DiffLine
}

// span is a run of one colour starting at a character column.
type span struct {
	col  int
	text string
	fg   color.NRGBA
}

// diffDoc is a diff flattened to rows. Only the rows on screen are
// highlighted, in chunks, and only the latest chunks are kept.
type diffDoc struct {
	path   string
	binary bool
	rows   []diffRow
	digits int // of the largest line number
	signs  int // width of the +/- column
	cols   int // longest line, in characters
	lexer  chroma.Lexer
	chunks map[int][][]span
	src    *git.FileDiff
	refs   []lineRef // hunk and line of every row; line -1 = header
	plain  bool      // text, not a diff
	lined  bool      // plain text with line numbers
	heads  int       // rows before the first hunk
	theme  int       // themeGen of the cached chunks
	order  []int
}

func newDiffDoc(d git.FileDiff) *diffDoc {
	n := 0
	for _, h := range d.Hunks {
		n += len(h.Lines) + 1
	}
	doc := &diffDoc{path: d.Path, binary: d.Binary, rows: make([]diffRow, 0, n), digits: 1, signs: 1, chunks: map[int][][]span{}}
	top, plain := 0, false
	if head, _, _ := strings.Cut(d.Raw, "\n@@"); strings.HasPrefix(head, "diff ") {
		for _, l := range strings.Split(strings.TrimSuffix(head, "\n"), "\n") {
			if os.PathSeparator == '\\' && strings.Contains(l, `\\`) { // an untracked file
				l = strings.ReplaceAll(l, `\\`, "/")
				if !strings.Contains(l, `\`) {
					l = strings.ReplaceAll(l, `"`, "")
				}
			}
			doc.rows = append(doc.rows, diffRow{header: strings.Clone(strings.TrimSuffix(l, "\r")), file: true})
			doc.refs = append(doc.refs, lineRef{-1, -1})
		}
	}
	doc.heads = len(doc.rows)
	for i := range d.Hunks {
		h := &d.Hunks[i]
		doc.rows = append(doc.rows, diffRow{header: h.Header})
		doc.refs = append(doc.refs, lineRef{i, -1})
		for j := range h.Lines {
			l := &h.Lines[j]
			doc.rows = append(doc.rows, diffRow{line: l})
			doc.refs = append(doc.refs, lineRef{i, j})
			top = max(top, l.OldLine, l.NewLine)
			plain = plain || len(l.Text) > hlMaxLine
			doc.signs = max(doc.signs, len(l.Prefix))
			_, w := expand(l.Text, 0)
			doc.cols = max(doc.cols, min(w, maxCols))
		}
	}
	doc.src = &d
	doc.digits = len(strconv.Itoa(top))
	if lx := lexers.Match(d.Path); lx != nil && !plain {
		doc.lexer = chroma.Coalesce(lx)
	}
	return doc
}

// gutter is the number of characters before the text.
func (d *diffDoc) gutter() int {
	if d.plain {
		return d.numbers()
	}
	return d.numbers() + d.signs
}

// numbers is the number of characters of the columns with line numbers.
func (d *diffDoc) numbers() int {
	switch {
	case !d.plain:
		return 2*d.digits + 2
	case d.lined:
		return d.digits + 1
	}
	return 0
}

// spans returns the coloured text of a row.
func (d *diffDoc) spans(i int) []span {
	if d.theme != themeGen {
		d.theme, d.chunks, d.order = themeGen, map[int][][]span{}, nil
	}
	c := i / hlChunk
	ch, ok := d.chunks[c]
	if !ok {
		ch = d.highlight(c)
		d.chunks[c] = ch
		if d.order = append(d.order, c); len(d.order) > hlKeep {
			delete(d.chunks, d.order[0])
			d.order = d.order[1:]
		}
	}
	return ch[i%hlChunk]
}

func (d *diffDoc) highlight(c int) [][]span {
	from, to := c*hlChunk, min((c+1)*hlChunk, len(d.rows))
	start := max(0, from-hlContext)
	out := make([][]span, to-from)
	var b strings.Builder
	for i := start; i < to; i++ {
		if l := d.rows[i].line; l != nil && l.Kind != git.LineNoEOL {
			b.WriteString(l.Text)
		}
		b.WriteByte('\n')
	}
	put := func(row, col int, s string, fg color.NRGBA) int {
		s, end := expand(s, col)
		if row >= from && row < to && strings.TrimSpace(s) != "" && col < maxCols {
			out[row-from] = append(out[row-from], span{col, s, fg})
		}
		return end
	}
	row, col := start, 0
	walk := func(text string, fg color.NRGBA) {
		for {
			line, rest, more := strings.Cut(text, "\n")
			col = put(row, col, line, fg)
			if !more {
				return
			}
			row, col, text = row+1, 0, rest
		}
	}
	if d.lexer != nil && prefs.HighlightDiff {
		if it, err := d.lexer.Tokenise(&chroma.TokeniseOptions{State: "root"}, b.String()); err == nil {
			for t := it(); t != chroma.EOF; t = it() {
				walk(t.Value, tokenColor(t.Type))
			}
			return out
		}
	}
	walk(b.String(), colFg)
	return out
}

// expand replaces tabs by spaces and returns the column after s.
func expand(s string, col int) (string, int) {
	if !strings.Contains(s, "\t") {
		return s, col + utf8.RuneCountInString(s)
	}
	var b strings.Builder
	for _, r := range s {
		n := 1
		if r == '\t' {
			n, r = prefs.TabSize-col%prefs.TabSize, ' '
		}
		for range n {
			b.WriteRune(r)
		}
		col += n
	}
	return b.String(), col
}

func tokenColor(t chroma.TokenType) color.NRGBA {
	switch {
	case t.InCategory(chroma.Comment):
		return rgb(colours.comment)
	case t.InSubCategory(chroma.LiteralString):
		return rgb(colours.str)
	case t.InSubCategory(chroma.LiteralNumber):
		return rgb(colours.number)
	case t == chroma.KeywordType, t == chroma.NameClass, t == chroma.NameBuiltin:
		return rgb(colours.typ)
	case t.InCategory(chroma.Keyword):
		return rgb(colours.keyword)
	case t == chroma.NameFunction:
		return rgb(colours.function)
	case t == chroma.NameAttribute, t == chroma.NameTag:
		return rgb(colours.attribute)
	}
	return colFg
}
