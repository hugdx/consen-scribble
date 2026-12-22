package main

import (
	"context"
	"fmt"
	"image"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget/material"

	"consen-scribble/internal/cmdlog"
	"consen-scribble/internal/git"
)

// ---------- Commit ----------

type linkText struct {
	id, text string
	do       func()
}

// commitInfo shows the selected commit with links to its relatives.
func (u *ui) commitInfo(gtx layout.Context) layout.Dimensions {
	m, size := u.m, gtx.Constraints.Max
	gtx.Constraints = layout.Exact(size)
	fill(gtx, colBg, size)
	defer frame(gtx, size)
	d := m.detail
	if m.art != 0 {
		s := tr("Working directory")
		if m.art == artIndex {
			s = tr("Commit index")
		}
		layout.UniformInset(10).Layout(gtx, u.label(s, colFg, font.Bold))
		return layout.Dimensions{Size: size}
	}
	if d == nil {
		if m.diffErr != nil {
			layout.UniformInset(10).Layout(gtx, u.label(m.diffErr.Error(), colError, font.Normal))
		}
		return layout.Dimensions{Size: size}
	}
	goLink := func(prefix, hash string) linkText {
		return linkText{prefix + hash, shortHash(hash), func() { u.goTo(hash) }}
	}
	line := func(label string, w layout.Widget) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(96)
					return u.label(label, colFg, font.Normal)(gtx)
				}), layout.Flexed(1, w))
		}
	}
	plain := func(s string) layout.Widget { return u.label(s, colFg, font.Normal) }
	full := time.Unix(d.AuthorDate, 0).Format("2006-01-02 15:04:05")
	lines := []layout.Widget{
		line(tr("Author:"), u.links(linkText{"info.author", d.AuthorName + " <" + d.AuthorEmail + ">", func() {
			u.search.SetText("author:" + d.AuthorEmail)
			u.applySearch()
		}})),
		line(tr("Date:"), plain(ago(d.AuthorDate)+" ("+full+")")),
	}
	if d.Committer != "" && d.Committer != d.AuthorName {
		lines = append(lines, line("Committer:", plain(d.Committer)))
	}
	lines = append(lines, line(tr("Commit hash:"), plain(d.Hash)))
	var kids, parents []linkText
	for _, h := range m.kids {
		kids = append(kids, goLink("kid.", h))
	}
	for _, h := range d.Parents {
		parents = append(parents, goLink("parent.", h))
	}
	if len(kids) > 0 {
		lines = append(lines, line(tr("Children:"), u.links(kids...)))
	}
	if len(parents) > 0 {
		lines = append(lines, line(tr("Parents:"), u.links(parents...)))
	}
	msg := d.Subject
	if d.Body != "" {
		msg += "\n\n" + strings.TrimSpace(d.Body)
	}
	if d.Notes != "" {
		msg += "\n\nNotes:\n" + strings.TrimSpace(d.Notes)
	}
	if msg != u.info.Text() {
		u.info.SetText(msg)
		u.infoList.Position = layout.Position{}
	}
	pad := layout.Inset{Left: 9, Right: 9, Top: 9, Bottom: 9}
	block := func(title string, names []string) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			var list []linkText
			for _, n := range names {
				list = append(list, linkText{"in." + title + n, n, func() { u.goToRef(n) }})
			}
			return layout.Inset{Left: 9, Right: 9, Top: 9}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(plain(title)), layout.Rigid(u.links(list...)))
			})
		}
	}
	parts := []layout.Widget{
		func(gtx layout.Context) layout.Dimensions {
			return pad.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				var kids []layout.FlexChild
				for _, w := range lines {
					kids = append(kids, layout.Rigid(w))
				}
				text := func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
				}
				if prefs.HideInfoAvatar {
					return text(gtx)
				}
				return layout.Flex{}.Layout(gtx, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					s := gtx.Dp(56)
					gtx.Constraints.Max.Y = s
					u.avatarSized(gtx, d.AuthorName, d.AuthorEmail, 0, 56)
					return layout.Dimensions{Size: image.Pt(s+gtx.Dp(12), s)}
				}), layout.Flexed(1, text))
			})
		},
		func(gtx layout.Context) layout.Dimensions {
			return background(gtx, rgb(colours.message), func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return pad.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					l := material.Label(u.th, uiSize, msg)
					l.Color, l.SelectionColor, l.State = colFg, colSelText, &u.info
					return layoutLabel(gtx, l)
				})
			})
		},
	}
	if list := u.relatedLinks(d.Hash, msg); len(list) > 0 {
		parts = append(parts, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 9, Right: 9, Top: 9}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(plain(tr("Related links:"))), layout.Rigid(u.links(list...)))
			})
		})
	}
	if c := m.contained; c != nil {
		if len(c.Branches) > 0 {
			parts = append(parts, block(tr("Contained in branches:"), c.Branches))
		}
		if len(c.Tags) > 0 {
			parts = append(parts, block(tr("Contained in tags:"), c.Tags))
		}
		if c.NearestTag != "" {
			s := c.NearestTag
			if c.Distance > 0 {
				s += trf(" + %d commits", c.Distance)
			}
			parts = append(parts, func(gtx layout.Context) layout.Dimensions {
				return pad.Layout(gtx, plain(tr("Derives from tag:")+" "+s))
			})
		}
	}
	material.List(u.th, &u.infoList).Layout(gtx, len(parts), func(gtx layout.Context, i int) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return parts[i](gtx)
	})
	return layout.Dimensions{Size: size}
}

// links lays links out like words.
func (u *ui) links(list ...linkText) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		width, x, y, line := gtx.Constraints.Max.X, 0, 0, 0
		for _, l := range list {
			rec := op.Record(gtx.Ops)
			in := gtx
			in.Constraints = layout.Constraints{Max: image.Pt(width, gtx.Constraints.Max.Y)}
			d := u.link(in, l.id, l.text, l.do)
			call := rec.Stop()
			if x > 0 && x+d.Size.X > width {
				x, y = 0, y+line
			}
			st := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
			call.Add(gtx.Ops)
			st.Pop()
			x, line = x+d.Size.X+gtx.Dp(5), d.Size.Y
		}
		return layout.Dimensions{Size: image.Pt(width, y+line)}
	}
}

// goToRef shows the commit of a branch or tag.
func (u *ui) goToRef(name string) {
	for _, b := range u.m.refs.branches {
		if b.Name == name {
			u.goTo(b.Hash)
			return
		}
	}
	for _, t := range u.m.refs.tags {
		if t.Name == name {
			u.goTo(t.Hash)
			return
		}
	}
}

// ---------- Diff ----------

func (u *ui) diffTab(gtx layout.Context) layout.Dimensions {
	return u.splitDiff.layout(gtx, u.filesView, func(gtx layout.Context) layout.Dimensions {
		m := u.m
		loading := m.art == 0 && m.selected >= 0 && m.detail == nil || len(m.files) > 0
		return u.viewer(gtx, &u.diff, m.diff, m.diffErr, loading, func() { m.selectFile(m.file) })
	})
}

// viewer is a diff with the toolbar of its options above it. changed loads the
// diff again.
func (u *ui) viewer(gtx layout.Context, p *diffPane, d *diffDoc, err error, loading bool, changed func()) layout.Dimensions {
	size := gtx.Constraints.Max
	set := func(f func()) func() { return func() { f(); u.prefsChanged(false); changed() } }
	layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			bar := image.Pt(gtx.Constraints.Max.X, gtx.Dp(22))
			fill(gtx, colBg2, bar)
			r := &toolRow{u: u, gtx: gtx, x: gtx.Dp(2), h: bar.Y}
			id := fmt.Sprintf("view.%p.", p)
			step := func(d int) func() { return func() { p.step(d) } }
			r.add(tool{id: id + "next", icon: "down", name: tr("Next change"), disabled: d == nil || d.plain, do: step(1)})
			r.add(tool{id: id + "prev", icon: "push", name: tr("Previous change"), disabled: d == nil || d.plain, do: step(-1)})
			r.sep()
			r.add(tool{id: id + "ws", icon: "pilcrow", name: tr("Ignore all whitespace changes"), on: prefs.DiffWhitespace == "all",
				do: set(func() {
					if prefs.DiffWhitespace == "all" {
						prefs.DiffWhitespace = ""
					} else {
						prefs.DiffWhitespace = "all"
					}
				})})
			r.add(tool{id: id + "full", icon: "doc", name: tr("Show the whole file"), on: prefs.DiffFull, do: set(func() { prefs.DiffFull = !prefs.DiffFull })})
			r.add(tool{id: id + "opt", icon: "gear", name: tr("Diff settings"), menu: func() []menuItem {
				ws := func(label, v string) menuItem {
					return menuItem{label: label, check: checkOf(prefs.DiffWhitespace == v), do: set(func() { prefs.DiffWhitespace = v })}
				}
				items := []menuItem{{label: tr("Whitespace"), head: true}, ws(tr("Show all changes"), ""), ws(tr("Ignore changes at the end of lines"), "eol"),
					ws(tr("Ignore changes in the amount"), "change"), ws(tr("Ignore all whitespace changes"), "all"), {label: tr("Lines around a change"), head: true}}
				for _, n := range []int{3, 10, 25} {
					items = append(items, menuItem{label: trf("%d", n), check: checkOf(max(prefs.DiffContext, 3) == n), do: set(func() { prefs.DiffContext = n })})
				}
				return append(items, menuSep, u.flip(tr("Colour the code in diffs"), "", &prefs.HighlightDiff, false))
			}})
			if d != nil && d.path != "" {
				r.gtx.Constraints.Max.Y = bar.Y
				u.cell(r.gtx, d.path, r.x+gtx.Dp(8), bar.X-r.x-gtx.Dp(12), colMuted)
			}
			return layout.Dimensions{Size: bar}
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			fill(gtx, colBg, gtx.Constraints.Max)
			return u.diffView(gtx, p, d, err, loading)
		}))
	frame(gtx, size)
	return layout.Dimensions{Size: size}
}

func diffOptions() git.DiffOptions {
	return git.DiffOptions{IgnoreWhitespace: prefs.DiffWhitespace, Context: prefs.DiffContext, FullFile: prefs.DiffFull}
}

// fileHeads are the titles in the list of files: one for every parent.
func (u *ui) fileHeads() []treeHead {
	m := u.m
	switch {
	case m.art == artWork:
		return []treeHead{{0, trf("(%d) Working directory", len(m.files))}}
	case m.art == artIndex:
		return []treeHead{{0, trf("(%d) Commit index", len(m.files))}}
	case m.detail == nil:
		return nil
	case len(m.detail.Parents) == 0:
		return []treeHead{{0, trf("(%d) First commit", len(m.files))}}
	}
	var out []treeHead
	for k, at := range m.starts {
		end := len(m.files)
		if k+1 < len(m.starts) {
			end = m.starts[k+1]
		}
		p := m.detail.Parents[k]
		text := trf("(%d) Diff with A %s", end-at, shortHash(p))
		if i := m.find(p); i >= 0 {
			text += ": " + m.rows[i].Commit.Subject
		}
		out = append(out, treeHead{at, text})
	}
	return out
}

func (u *ui) filesView(gtx layout.Context) layout.Dimensions {
	m, t, size := u.m, &u.files, gtx.Constraints.Max
	t.setFiles(m.files, u.fileHeads()...)
	for _, e := range t.events(gtx, len(t.rows)) {
		row := e.row
		if e.kind == rowMove && len(t.rows) > 0 {
			row = min(max(t.row(m.file)+e.row, 0), len(t.rows)-1)
			for row > 0 && row < len(t.rows)-1 && t.rows[row].file < 0 { // skip folders
				row += max(-1, min(e.row, 1))
			}
			t.show(row)
		}
		if row < 0 || row >= len(t.rows) || e.kind == rowEnter {
			continue
		}
		f := t.rows[row].file
		if f < 0 {
			if e.kind == rowDouble || e.kind == rowClick && t.onArrow(gtx, e) {
				t.flip(row)
			}
			continue
		}
		if f != m.file {
			m.selectFile(f)
		}
		path := m.files[f].Path
		switch {
		case e.kind == rowContext && m.art != 0:
			u.openMenu(u.workFileMenu([]string{path})...)
		case e.kind == rowContext && m.detail != nil:
			items := u.fileMenu(m.detail.Hash, path)
			items = append(items,
				menuSep,
				menuItem{label: tr("Advanced difftool"), sub: func() []menuItem {
					return u.diffToolMenu(m.detail.Hash, f, path)
				}},
			)
			u.openMenu(items...)
		case e.kind == rowDouble && m.detail != nil:
			u.openFileHistory(m.detail.Hash, path)
		}
	}
	layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			bar := image.Pt(gtx.Constraints.Max.X, gtx.Dp(22))
			fill(gtx, colBg2, bar)
			u.treeTools(&toolRow{u: u, gtx: gtx, x: gtx.Dp(2), h: bar.Y}, "files", t)
			return layout.Dimensions{Size: bar}
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.filterBox(gtx, t) }),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return u.drawTree(gtx, t, func(f int) string { return stateIcon(m.files[f].State) }, func(row int) bool { return t.rows[row].file >= 0 && t.rows[row].file == m.file })
		}))
	frame(gtx, size)
	return layout.Dimensions{Size: size}
}

// ---------- File tree ----------

// revTree are the files of one commit, for the File tree tab.
type revTree struct {
	rev    string
	list   []git.TreeEntry
	err    error
	sel    int
	doc    *diffDoc
	docErr error
	gen    int
}

// showTree loads the files of the selected commit unless they are there.
func (u *ui) showTree() {
	m := u.m
	rev := ""
	if c := m.commit(); c != nil {
		rev = c.Hash
	} else if m.art != 0 {
		rev = "HEAD"
	}
	if rev == "" || rev == m.tree.rev {
		return
	}
	old := ""
	if t := &m.tree; t.sel >= 0 && t.sel < len(t.list) {
		old = t.list[t.sel].Path
	}
	m.tree = revTree{rev: rev, sel: -1, gen: m.tree.gen + 1}
	gen := m.tree.gen
	m.async(func(ctx context.Context) func() {
		list, err := m.git.ListTree(ctx, rev)
		return func() {
			if gen != m.tree.gen {
				return
			}
			m.tree.list, m.tree.err = list, err
			paths := make([]string, len(list))
			for i, e := range list {
				paths[i] = e.Path
				if e.Path == old {
					defer m.showTreeFile(i)
				}
			}
			if u.m == m {
				u.revFiles.setPaths(paths)
			}
		}
	})
}

func (m *model) showTreeFile(i int) {
	t := &m.tree
	t.sel, t.doc, t.docErr = i, nil, nil
	t.gen++
	gen, rev, e := t.gen, t.rev, t.list[i]
	m.async(func(ctx context.Context) func() {
		doc := newTextDoc(e.Path, "Submodule", false)
		var err error
		if !e.Submodule {
			var c git.FileContent
			c, err = m.git.FileContent(ctx, rev, e.Path)
			doc = newTextDoc(e.Path, fileText(c), !c.Binary && !c.TooLarge)
		}
		return func() {
			if gen == t.gen {
				t.doc, t.docErr = doc, err
			}
		}
	})
}

func (u *ui) treeTab(gtx layout.Context) layout.Dimensions {
	u.showTree()
	m, t := u.m, &u.revFiles
	if len(t.paths) != len(m.tree.list) { // another repository was shown
		paths := make([]string, len(m.tree.list))
		for i, e := range m.tree.list {
			paths[i] = e.Path
		}
		t.setPaths(paths)
	}
	t.sync()
	return u.splitTree.layout(gtx, func(gtx layout.Context) layout.Dimensions {
		size := gtx.Constraints.Max
		for _, e := range t.events(gtx, len(t.rows)) {
			row := e.row
			if e.kind == rowMove && len(t.rows) > 0 {
				row = min(max(t.row(m.tree.sel)+e.row, 0), len(t.rows)-1)
				t.show(row)
			}
			if row < 0 || row >= len(t.rows) || e.kind == rowEnter {
				continue
			}
			f := t.rows[row].file
			if f < 0 {
				if e.kind != rowMove && e.kind != rowContext {
					t.flip(row)
				}
				continue
			}
			if f != m.tree.sel {
				m.showTreeFile(f)
			}
			if e.kind == rowContext {
				items := u.fileMenu(m.tree.rev, m.tree.list[f].Path)
				items = append(items, menuItem{label: tr("Filter in grid"), do: func() {
					t.filter.SetText(m.tree.list[f].Path)
				}})
				u.openMenu(items...)
			}
		}
		layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.filterBox(gtx, t) }),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				if m.tree.err != nil {
					return layout.UniformInset(10).Layout(gtx, u.label(m.tree.err.Error(), colError, font.Normal))
				}
				return u.drawTree(gtx, t, nil, func(row int) bool { return t.rows[row].file >= 0 && t.rows[row].file == m.tree.sel })
			}))
		frame(gtx, size)
		return layout.Dimensions{Size: size}
	}, func(gtx layout.Context) layout.Dimensions {
		size := gtx.Constraints.Max
		fill(gtx, colBg, size)
		u.diffView(gtx, &u.revPane, m.tree.doc, m.tree.docErr, m.tree.sel >= 0)
		frame(gtx, size)
		return layout.Dimensions{Size: size}
	})
}

// ---------- GPG, Output ----------

func (u *ui) gpgTab(gtx layout.Context) layout.Dimensions {
	m := u.m
	hash := ""
	if c := m.commit(); c != nil {
		hash = c.Hash
	}
	if hash != m.signHash {
		m.signHash, m.sign = hash, nil
		if hash != "" {
			m.async(func(ctx context.Context) func() {
				s, err := m.git.Signature(ctx, hash)
				return func() {
					if hash == m.signHash {
						m.sign = newTextDoc("", signText(s, err), false)
					}
				}
			})
		}
	}
	return u.textPane(gtx, &u.signPane, m.sign, hash != "")
}

func signText(s git.Signature, err error) string {
	if err != nil {
		return err.Error()
	}
	if s.Status == "" || s.Status == "N" {
		return tr("This commit is not signed.")
	}
	state := map[string]string{"G": tr("Good signature"), "B": tr("Bad signature"), "U": tr("Good signature, trust unknown"), "X": tr("Good signature that has expired"),
		"Y": tr("Good signature, the key has expired"), "R": tr("Good signature, the key was revoked"), "E": tr("The signature cannot be checked")}[s.Status]
	return fmt.Sprintf("%s\n\n%s: %s\n%s: %s\nFingerprint: %s\nTrust: %s\n\n%s", state, tr("Signer"), s.Signer, tr("Key"), s.Key, s.Fingerprint, s.Trust, s.Output)
}

// outputTab shows the last commands that changed the repository.
func (u *ui) outputTab(gtx layout.Context) layout.Dimensions {
	m := u.m
	if m.op == nil && (m.output == nil || m.outputOp != m.lastOp) {
		m.outputOp = m.lastOp
		m.output = newTextDoc("", outputText(m.lastOp), false)
	}
	return u.textPane(gtx, &u.outPane, m.output, false)
}

func outputText(opID string) string {
	var b strings.Builder
	for _, e := range cmdlog.Since(0).Entries {
		if opID != "" && e.OpID == opID {
			fmt.Fprintf(&b, "$ git %s\n%s\n", strings.Join(e.Args, " "), strings.TrimRight(e.Output, "\n"))
			if e.ExitCode == 0 {
				fmt.Fprintf(&b, "%s (%d ms)\n\n", tr("Done"), e.Duration)
			} else {
				fmt.Fprintf(&b, "%s: %d\n\n", tr("Exit code"), e.ExitCode)
			}
		}
	}
	if b.Len() == 0 {
		return tr("The output of the last command appears here.")
	}
	return b.String()
}

func (u *ui) textPane(gtx layout.Context, p *diffPane, d *diffDoc, loading bool) layout.Dimensions {
	size := gtx.Constraints.Max
	fill(gtx, colBg, size)
	u.diffView(gtx, p, d, nil, loading)
	frame(gtx, size)
	return layout.Dimensions{Size: size}
}
