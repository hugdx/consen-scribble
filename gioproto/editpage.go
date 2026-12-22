package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

// editableFile returns the file the editor may read and write for rel, a
// repository-relative path. A repository can contain symbolic links pointing
// anywhere (~/.bashrc, ~/.ssh/...), so the file itself must not be a link and
// its folder, with every link resolved, must stay inside root.
func editableFile(root, rel string) (string, error) {
	native := filepath.FromSlash(rel)
	if rel == "" || filepath.IsAbs(native) || filepath.VolumeName(native) != "" || strings.HasPrefix(rel, "/") {
		return "", errors.New(trf("%s is not a path in the repository.", rel))
	}
	full := filepath.Join(root, native)
	outside := errors.New(trf("%s is outside the repository.", rel))
	if !inside(root, full) {
		return "", outside
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	realDir, err := filepath.EvalSymlinks(filepath.Dir(full))
	if err != nil {
		return "", err
	}
	if !inside(realRoot, realDir) {
		return "", outside
	}
	st, err := os.Lstat(full)
	if err != nil {
		return "", err
	}
	if st.Mode()&os.ModeSymlink != 0 {
		return "", errors.New(trf("%s is a symbolic link; edit the file it points to instead.", rel))
	}
	if !st.Mode().IsRegular() {
		return "", errors.New(trf("%s is not a regular file.", rel))
	}
	return full, nil
}

// inside reports whether p is root or below it (both already cleaned).
func inside(root, p string) bool {
	rel, err := filepath.Rel(root, p)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// editPage is an integrated text editor for repository files.
type editPage struct {
	u       *ui
	path    string
	content string
	dirty   bool
	editor  widget.Editor
	mono    font.Typeface
	err     error
}

func (u *ui) openEdit(path string) {
	u.openPageWin(pageWinWideW, pageWinWideH, func(u *ui) page { return &editPage{u: u, path: path, mono: u.mono} })
}

func (p *editPage) title() string { return trf("Edit: %s", p.path) }

func (p *editPage) reload() {
	m := p.u.m
	m.async(func(ctx context.Context) func() {
		var data []byte
		full, err := editableFile(m.root, p.path)
		if err == nil {
			data, err = os.ReadFile(full)
		}
		return func() {
			p.err = err
			if err != nil {
				return
			}
			// Check if binary: NUL byte in first 8000 bytes
			head := data
			if len(head) > 8000 {
				head = head[:8000]
			}
			if len(data) > 2000000 {
				p.content = trf("%s is too large to edit", p.path)
				return
			}
			if bytes.IndexByte(head, 0) >= 0 {
				p.content = trf("Binary file: %s", p.path)
				return
			}
			p.content = string(data)
		}
	})
}

func (p *editPage) mayClose() bool {
	if p.dirty {
		p.u.confirm(tr("Close"), tr("The file has unsaved changes."), tr("Close without saving"), func() { p.u.closePage(p) })
		return false
	}
	return true
}

func (p *editPage) actions() []button {
	busy := p.u.m.op != nil
	return []button{
		{id: "edit.save", label: tr("Save"), primary: true, disabled: !p.dirty || busy, do: p.save},
	}
}

func (p *editPage) save() {
	m := p.u.m
	text := p.editor.Text()
	// Preserve trailing newline if original had one
	if strings.HasSuffix(p.content, "\n") && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	crlf := strings.Contains(p.content, "\r\n")
	if crlf {
		text = strings.ReplaceAll(text, "\n", "\r\n")
	}
	m.run(tr("Save file"), simple(func(ctx context.Context) error {
		// Checked again at save time: the file may have been replaced by a
		// link since it was loaded.
		full, err := editableFile(m.root, p.path)
		if err != nil {
			return err
		}
		return os.WriteFile(full, []byte(text), 0644)
	}), func() {
		p.content = p.editor.Text()
		if crlf {
			p.content = strings.ReplaceAll(p.content, "\n", "\r\n")
		}
		p.dirty = false
		m.note = trf("Saved %s", p.path)
	})
}

func (p *editPage) layout(gtx layout.Context) layout.Dimensions {
	u := p.u
	size := gtx.Constraints.Max
	fill(gtx, colBg, size)

	// Handle Ctrl+S to save
	for {
		e, ok := nextKey(gtx, keyFilter{Focus: &p.editor, Required: key.ModShortcut, Name: key.Name("S")})
		if !ok {
			break
		}
		if p.dirty {
			p.save()
		}
		_ = e
	}

	// Update editor to detect changes
	for {
		ev, ok := p.editor.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.ChangeEvent); ok {
			if p.editor.Text() != p.content {
				p.dirty = true
			}
		}
	}

	switch {
	case p.err != nil:
		return u.label(p.err.Error(), colError, font.Normal)(gtx)
	case p.content == "":
		return u.label(tr("Loading…"), colMuted, font.Normal)(gtx)
	}

	// Check if content is a warning message (binary/too large)
	if p.content != "" && (strings.HasPrefix(p.content, "Binary") || strings.HasPrefix(p.content, "too large")) {
		return u.label(p.content, colWarn, font.Normal)(gtx)
	}

	p.editor.SetText(p.content)
	p.editor.SingleLine = false
	p.editor.Submit = true

	return layout.UniformInset(4).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = gtx.Constraints.Max
		ed := material.Editor(u.th, &p.editor, tr("Text editor"))
		ed.Font.Typeface = p.mono
		ed.TextSize, ed.HintColor, ed.SelectionColor = uiSize, colMuted, colSelText
		return layoutEditor(gtx, p.u.th.Shaper, ed)
	})
}
