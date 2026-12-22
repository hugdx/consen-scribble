package main

import (
	"context"
	"errors"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"consen-scribble/internal/git"
	"consen-scribble/internal/openfile"
)

// ask opens a dialog with one field.
func (u *ui) ask(title, label, value, ok string, do func(string)) {
	u.openDialog(&dialog{title: title, ok: ok, fields: []*dialogField{newField(label, value)}, do: func(d *dialog) bool {
		s := strings.TrimSpace(d.value(0))
		if s == "" {
			return false
		}
		do(s)
		return true
	}})
}

// runSimple runs a repository command without progress.
func (u *ui) runSimple(title string, f func(ctx context.Context) error) {
	u.m.run(title, simple(f), nil)
}

// openText shows text in a page of its own.
func (u *ui) openText(title, path string, load func(ctx context.Context) (string, error)) {
	u.openPageWin(pageWinWideW, pageWinWideH, func(u *ui) page {
		p := u.newTable(title, []tableCol{{title: "Path"}}, func(context.Context) ([]tableRow, error) {
			return []tableRow{{cells: []string{path}}}, nil
		})
		p.static, p.fraction = true, 0.18
		p.detail = func(ctx context.Context, _ tableRow) (*diffDoc, error) {
			s, err := load(ctx)
			return newTextDoc(path, s, true), err
		}
		return p
	})
}

func fileText(c git.FileContent) string {
	switch {
	case c.Binary:
		return trf("Binary file: %s", c.Path)
	case c.TooLarge:
		return trf("%s is too large to show", c.Path)
	}
	return c.Text
}

// openTree lists the files of a commit.
func (u *ui) openTree(rev string) {
	u.openPageWin(pageWinWideW, pageWinWideH, func(u *ui) page {
		m := u.m
		p := u.newTable(trf("Files at %s", short(rev)), []tableCol{{title: "Path"}}, func(ctx context.Context) ([]tableRow, error) {
			list, err := m.git.ListTree(ctx, rev)
			rows := make([]tableRow, len(list))
			for i, e := range list {
				rows[i] = tableRow{cells: []string{e.Path}, data: e}
			}
			return rows, err
		})
		p.static = true
		p.detail = func(ctx context.Context, r tableRow) (*diffDoc, error) {
			e := r.data.(git.TreeEntry)
			if e.Submodule {
				return newTextDoc(e.Path, "Submodule", false), nil
			}
			c, err := m.git.FileContent(ctx, rev, e.Path)
			return newTextDoc(e.Path, fileText(c), true), err
		}
		p.menu = func(r tableRow) []menuItem { return u.fileMenu(rev, r.data.(git.TreeEntry).Path) }
		return p
	})
}

// fileMenu are the actions on a file of a commit.
func (u *ui) fileMenu(rev, file string) []menuItem {
	m, busy := u.m, u.m.op != nil
	return []menuItem{
		{label: tr("File history"), do: func() { u.openFileHistory(rev, file) }},
		{label: "Blame", do: func() { u.openBlame(rev, file) }},
		{label: tr("Show the whole file"), do: func() {
			u.openText(trf("%s at %s", path.Base(file), short(rev)), file, func(ctx context.Context) (string, error) {
				c, err := m.git.FileContent(ctx, rev, file)
				return fileText(c), err
			})
		}},
		menuSep,
		{label: tr("Save as…"), do: func() {
			u.ask(tr("Save as…"), tr("File"), filepath.Join(filepath.Dir(m.root), path.Base(file)), tr("Save"), func(dest string) {
				if _, err := os.Stat(dest); err == nil {
					u.confirm(tr("Save as…"), trf("%s already exists. Overwrite it?", dest), tr("Overwrite"), func() {
						u.runSimple(tr("Save as…"), func(ctx context.Context) error { return m.git.SaveBlob(ctx, rev, file, dest) })
					})
					return
				}
				u.runSimple(tr("Save as…"), func(ctx context.Context) error { return m.git.SaveBlob(ctx, rev, file, dest) })
			})
		}},
		{label: tr("Restore this version of the file…"), disabled: busy, danger: true, do: func() {
			u.confirm(tr("Restore file"), trf("%s in the working directory is replaced by its version at %s.", file, short(rev)), tr("Restore"), func() {
				u.runSimple(tr("Restore file"), func(ctx context.Context) error { return m.git.CheckoutPathFromRevision(ctx, rev, file) })
			})
		}},
		menuSep,
		{label: tr("Copy path"), do: func() { u.clip = file }},
	}
}

// diffToolMenu provides advanced diff options for a file in the diff tab.
func (u *ui) diffToolMenu(rev string, fileIdx int, path string) []menuItem {
	m := u.m
	return []menuItem{
		{label: tr("Diff reverse"), do: func() {
			// Reverse the diff: show parent vs current instead of current vs parent
			m.selectFileWithReverse(fileIdx, true)
		}},
		{label: tr("Diff to working directory"), do: func() {
			// Compare the file at rev with the working directory version
			m.openCompareFile(rev, path, "")
		}},
		{label: tr("Show in file tree"), do: func() {
			// Switch to file tree tab and select the file
			u.bottom = bottomTree
			m.showTreeFile(fileIdx)
		}},
	}
}

func (u *ui) openFileHistory(rev, file string) {
	u.openPageWin(pageWinW, pageWinH, func(u *ui) page {
		m := u.m
		const limit = 2000
		p := u.newTable(trf("History of %s", file), []tableCol{{title: "Commit", width: 80}, {title: "Date", width: 130}, {title: "Author", width: 150}, {title: "Subject"}},
			func(ctx context.Context) ([]tableRow, error) {
				list, _, err := m.git.LogCommits(ctx, git.LogOptions{Revision: rev, Path: file, Follow: true, Limit: limit})
				rows := make([]tableRow, len(list))
				for i, c := range list {
					slim(&c)
					rows[i] = tableRow{cells: []string{shortHash(c.Hash), shortDate(c.AuthorDate), c.AuthorName, c.Subject}, data: c}
				}
				return rows, err
			})
		p.static = true
		at := func(r tableRow) (string, string) {
			c := r.data.(git.Commit)
			if c.Path != "" {
				return c.Hash, c.Path // the name before a rename
			}
			return c.Hash, file
		}
		p.detail = func(ctx context.Context, r tableRow) (*diffDoc, error) {
			h, f := at(r)
			d, err := m.git.CommitFileDiffWith(ctx, h, f, git.DiffOptions{})
			return newDiffDoc(d), err
		}
		p.open = func(r tableRow) { u.goTo(r.data.(git.Commit).Hash) }
		p.menu = func(r tableRow) []menuItem {
			h, f := at(r)
			return append([]menuItem{{label: tr("Show in the history"), do: func() { u.goTo(h) }}}, u.fileMenu(h, f)...)
		}
		return p
	})
}

// goTo selects a commit in the History tab, loading further pages or leaving
// the search as needed.
func (u *ui) goTo(hash string) {
	m := u.m
	show := func() {
		u.leavePages(func() {
			if i := m.find(hash); i >= 0 {
				m.selectCommit(i)
				u.showRow(i)
			}
		})
	}
	if m.find(hash) >= 0 {
		show()
		return
	}
	u.search.SetText("")
	m.search = ""
	m.seek(hash, show, func() { m.note = trf("%s is not in the first %d commits of the history", shortHash(hash), maxSeek) })
}

func (u *ui) openBlame(rev, file string) {
	u.openPageWin(pageWinWideW, pageWinWideH, func(u *ui) page {
		m := u.m
		p := u.newTable(trf("Blame of %s", file), []tableCol{{title: "Commit", width: 76}, {title: "Date", width: 84}, {title: "Author", width: 120}, {title: "Line", width: 50}, {title: "Text", mono: true}},
			func(ctx context.Context) ([]tableRow, error) {
				b, err := m.git.BlameWith(ctx, rev, file, git.BlameOptions{IgnoreWhitespace: prefs.BlameWhitespace, DetectMoves: prefs.BlameMoves})
				if err == nil && (b.Binary || b.TooLarge) {
					err = errors.New(tr("This file is binary or too large for blame."))
				}
				rows := make([]tableRow, len(b.Lines))
				last := ""
				for i, l := range b.Lines {
					c := b.Commits[l.Hash]
					cells := []string{"", "", "", strconv.Itoa(i + 1), l.Text}
					if l.Hash != last { // only the first line of a block names the commit
						if strings.Trim(l.Hash, "0") == "" {
							cells[0] = tr("not committed")
						} else {
							cells[0], cells[1], cells[2] = shortHash(l.Hash), shortDate(c.AuthorTime)[:10], c.Author
						}
					}
					last = l.Hash
					rows[i] = tableRow{cells: cells, data: c}
				}
				return rows, err
			})
		p.static = true
		p.menu = func(r tableRow) []menuItem {
			c := r.data.(git.BlameCommit)
			gone := strings.Trim(c.Hash, "0") == ""
			return []menuItem{
				{label: c.Summary, disabled: true}, menuSep,
				{label: tr("Show in the history"), disabled: gone, do: func() { u.goTo(c.Hash) }},
				{label: tr("Blame the version before this commit"), disabled: c.Previous == "", do: func() { u.openBlame(c.Previous, c.PreviousFilename) }},
				{label: tr("Copy hash"), disabled: gone, do: func() { u.clip = c.Hash }},
			}
		}
		p.open = func(r tableRow) {
			if c := r.data.(git.BlameCommit); strings.Trim(c.Hash, "0") != "" {
				u.goTo(c.Hash)
			}
		}
		return p
	})
}

// askGrep searches the text of the files at rev ("" = working directory).
func (u *ui) askGrep(rev string) {
	m := u.m
	u.openDialog(&dialog{title: tr("Search in files"), text: short(rev), ok: tr("Search"), fields: []*dialogField{newField(tr("Text"), "")},
		checks: []*dialogCheck{newCheck(tr("Regular expression"), false), newCheck(tr("Ignore case"), true)},
		do: func(d *dialog) bool {
			want, o := d.value(0), git.GrepOptions{Regex: d.on(0), IgnoreCase: d.on(1)}
			if want == "" {
				return false
			}
			u.openPageWin(pageWinWideW, pageWinWideH, func(u *ui) page {
				p := u.newTable(trf("Search in files: %s", want), []tableCol{{title: "Path", width: 320}, {title: "Line", width: 60}, {title: "Text", mono: true}}, nil)
				p.load = func(ctx context.Context) ([]tableRow, error) {
					res, err := m.git.GrepFiles(ctx, rev, want, o)
					rows := make([]tableRow, len(res.Hits))
					for i, h := range res.Hits {
						rows[i] = tableRow{cells: []string{h.Path, strconv.Itoa(h.Line), h.Text}, data: h}
					}
					return rows, err
				}
				p.static = true
				p.menu = func(r tableRow) []menuItem {
					at := rev
					if at == "" {
						at = "HEAD"
					}
					return u.fileMenu(at, r.data.(git.GrepHit).Path)
				}
				return p
			})
			return true
		}})
}

// openCompare shows the files changed from base to target ("" = working
// directory).
func (u *ui) openCompare(base, target string) {
	u.openPageWin(pageWinWideW, pageWinWideH, func(u *ui) page {
		m := u.m
		to := short(target)
		if to == "" {
			to = tr("working directory")
		}
		return u.filesPage(trf("%s compared with %s", to, short(base)),
			func(ctx context.Context) ([]git.FileChange, error) { return m.git.CompareFiles(ctx, base, target) },
			func(ctx context.Context, f git.FileChange) (git.FileDiff, error) {
				return m.git.CompareFileDiff(ctx, base, target, f.Path, f.OldPath, git.DiffOptions{})
			})
	})
}

// ---------- files in the working directory ----------

// isSubmodulePath checks if any of the paths is a submodule root.
func isSubmodulePath(subs []git.Submodule, paths []string) (int, git.Submodule) {
	for i, s := range subs {
		for _, p := range paths {
			if p == s.Path || strings.HasPrefix(p, s.Path+"/") || strings.HasPrefix(p, "\\"+s.Path+"\\"+string(os.PathSeparator)) {
				return i, s
			}
		}
	}
	return -1, git.Submodule{}
}

func (u *ui) workFileMenu(paths []string) []menuItem {
	m, busy := u.m, u.m.op != nil
	one := len(paths) == 1
	first := paths[0]
	full := filepath.Join(m.root, filepath.FromSlash(first))
	tell := func(err error) {
		if err != nil {
			u.showError(first, err)
		}
	}
	menu := []menuItem{
		{label: tr("File history"), disabled: !one, do: func() { u.openFileHistory("HEAD", first) }},
		{label: "Blame", disabled: !one, do: func() { u.openBlame("", first) }},
		{label: tr("Edit the file"), disabled: !one, do: func() { u.openEdit(first) }},
		{label: tr("Open the file"), disabled: !one, do: func() { tell(openFile(full)) }},
		{label: tr("Show in folder"), disabled: !one, do: func() { tell(showInFolder(full)) }},
		menuSep,
		{label: tr("Add to .gitignore…"), disabled: busy, do: func() { u.askIgnore(paths) }},
		{label: tr("Stop tracking"), disabled: busy, do: func() {
			u.confirm(tr("Stop tracking"), tr("The files stay on disk. The next commit removes them from the repository.")+"\n\n"+strings.Join(paths, "\n"), tr("Stop tracking"), func() {
				u.runSimple(tr("Stop tracking"), func(ctx context.Context) error { return m.git.StopTracking(ctx, paths) })
			})
		}},
		{label: tr("Ignore local changes (assume unchanged)"), disabled: busy, do: func() {
			u.runSimple("Assume unchanged", func(ctx context.Context) error { return m.git.SetAssumeUnchanged(ctx, paths, true) })
		}},
		{label: tr("Rename or move…"), disabled: busy || !one, do: func() {
			u.ask(tr("Rename or move…"), tr("New path"), first, tr("Move"), func(to string) {
				u.runSimple(tr("Move"), func(ctx context.Context) error { return m.git.MoveFile(ctx, first, to) })
			})
		}},
		{label: tr("Delete the file…"), disabled: busy, danger: true, do: func() {
			u.confirm(tr("Delete the file…"), tr("These files are deleted from disk. This cannot be undone.")+"\n\n"+strings.Join(paths, "\n"), tr("Delete"), func() {
				u.runSimple(tr("Delete"), func(context.Context) error { return m.git.DeleteFiles(paths) })
			})
		}},
	}
	// Add submodule submenu if the selected file(s) belong to a submodule.
	if _, s := isSubmodulePath(m.refs.subs, paths); s.Path != "" {
		nested := s.Parent != ""
		menu = append(menu,
			menuSep,
			menuItem{label: tr("Submodule"), sub: func() []menuItem {
				return []menuItem{
					{label: tr("Open as repository"), disabled: s.Status == git.SubUninitialized, do: func() { u.openOrExplain(s.FullPath) }},
					{label: tr("Update"), disabled: busy || nested, do: func() {
						m.run(tr("Update submodule"), func(ctx context.Context, onLine func(string)) (git.OpResult, error) {
							return git.OpResult{}, m.git.UpdateSubmodules(ctx, git.UpdateSubmodulesOptions{Init: true, Paths: []string{s.Path}}, onLine)
						}, nil)
					}},
					{label: tr("Update to the newest remote commit"), disabled: busy || nested, do: func() {
						m.run(tr("Update submodule (remote)"), func(ctx context.Context, onLine func(string)) (git.OpResult, error) {
							return git.OpResult{}, m.git.UpdateSubmodules(ctx, git.UpdateSubmodulesOptions{Init: true, Remote: true, Paths: []string{s.Path}}, onLine)
						}, nil)
					}},
					{label: tr("Copy the URL from .gitmodules (sync)"), disabled: busy || nested, do: func() {
						u.runSimple("Submodule sync", func(ctx context.Context) error { return m.git.SyncSubmodules(ctx, []string{s.Path}) })
					}},
				}
			}},
		)
	}
	return menu
}

func (u *ui) askIgnore(paths []string) {
	m := u.m
	list := slices.Clone(paths)
	for i := range list {
		list[i] = "/" + list[i]
	}
	u.openDialog(&dialog{title: ".gitignore", ok: tr("Add"), fields: []*dialogField{newText(tr("Patterns, one per line"), strings.Join(list, "\n"))},
		checks: []*dialogCheck{newCheck(tr("Only on this computer (.git/info/exclude)"), false)},
		do: func(d *dialog) bool {
			lines, exclude := strings.Split(d.value(0), "\n"), d.on(0)
			u.runSimple(".gitignore", func(ctx context.Context) error { return m.git.AddIgnorePatterns(ctx, lines, exclude) })
			return true
		}})
}

// openFile opens a file with its default program. Programs and scripts from
// the repository are refused: opening would run them.
func openFile(file string) error {
	real, err := filepath.EvalSymlinks(file)
	if err != nil {
		return err
	}
	st, err := os.Stat(real)
	if err != nil {
		return err
	}
	for _, f := range []string{file, real} {
		if openfile.Runnable(f, st.Mode(), runtime.GOOS, os.Getenv("PATHEXT")) {
			return errors.New(trf("%s is a program or script and would run instead of opening.", filepath.Base(f)))
		}
	}
	return openDefault(file)
}
