package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"

	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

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
		full := filepath.Join(m.root, filepath.FromSlash(p.path))
		data, err := os.ReadFile(full)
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
	full := filepath.Join(m.root, filepath.FromSlash(p.path))
	crlf := strings.Contains(p.content, "\r\n")
	if crlf {
		text = strings.ReplaceAll(text, "\n", "\r\n")
	}
	m.run(tr("Save file"), simple(func(ctx context.Context) error {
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
		return ed.Layout(gtx)
	})
}
