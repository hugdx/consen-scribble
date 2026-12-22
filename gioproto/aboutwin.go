package main

import (
	"image"
	"runtime"
	"strings"
	"sync/atomic"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"consen-scribble/internal/git"
)

const aboutW, aboutH = unit.Dp(520), unit.Dp(400)
const aboutMinW, aboutMinH = unit.Dp(460), unit.Dp(360)

const (
	aboutRepo = "https://github.com/hugdx/consen-scribble"
	aboutGE   = "https://gitextensions.com"
)

// aboutPage is the body of the About window, laid out like the About box of
// Git Extensions: the logo on the left, the facts on the right, links below
// and OK at the bottom.
type aboutPage struct {
	u      *ui
	gitVer atomic.Pointer[string] // `git --version`, filled in the background
}

func (u *ui) openAbout() {
	root := u.main()
	if w := root.findWin(func(w *win) bool { return w.key == "about" }); w != nil && w.raise != nil {
		w.raise()
		return
	}

	p := &aboutPage{u: root.child()}
	go func() {
		v, err := (&git.Runner{}).Version(root.ctx)
		if err != nil {
			v = tr("not found")
		}
		v = strings.TrimPrefix(strings.TrimSpace(v), "git version ")
		p.gitVer.Store(&v)
		if p.u.invalidate != nil {
			p.u.invalidate()
		}
	}()

	root.openWin(&win{
		u:     p.u,
		owner: root,
		key:   "about",
		title: func() string { return tr("About") + " - Consen - Scribble" },
		w:     aboutW,
		h:     aboutH,
		minW:  aboutMinW,
		minH:  aboutMinH,
		body:  p.layout,
	})
}

// version is the program version with the short commit, e.g. "v1.2.0 (abc1234)".
func (p *aboutPage) version() string {
	v := "v" + strings.TrimPrefix(buildVersion, "v")
	if gitCommit != "" {
		v += " (" + shortHash(gitCommit) + ")"
	}
	return v
}

func (p *aboutPage) git() string {
	if v := p.gitVer.Load(); v != nil {
		return *v
	}
	return tr("Loading…")
}

// facts are the label/value rows shown next to the logo and copied by
// "Copy info".
func (p *aboutPage) facts() [][2]string {
	return [][2]string{
		{tr("Version"), p.version()},
		{tr("Built"), buildTime},
		{"Git", p.git()},
		{tr("System"), runtime.GOOS + "/" + runtime.GOARCH + ", " + runtime.Version()},
	}
}

func (p *aboutPage) info() string {
	var b strings.Builder
	b.WriteString("Consen - Scribble (Gio Edition)\n")
	for _, f := range p.facts() {
		b.WriteString(f[0] + ": " + f[1] + "\n")
	}
	return b.String()
}

func (p *aboutPage) layout(gtx layout.Context) layout.Dimensions {
	u := p.u
	fill(gtx, colBg, gtx.Constraints.Max)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 16, Bottom: 12, Left: 16, Right: 16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(p.head),
					layout.Rigid(layout.Spacer{Height: 14}.Layout),
					layout.Rigid(hline),
					layout.Rigid(layout.Spacer{Height: 10}.Layout),
					layout.Rigid(p.links),
					layout.Rigid(layout.Spacer{Height: 12}.Layout),
					layout.Rigid(u.group(tr("Acknowledgements"), p.credits)),
				)
			})
		}),
		layout.Rigid(hline),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.footer(gtx,
				button{id: "about.copy", label: tr("Copy info"), icon: "doc", do: func() { u.copyText(gtx, p.info()) }},
				button{id: "about.ok", label: "OK", primary: true, do: func() { u.win.close() }},
			)
		}),
	)
}

// head is the logo tile beside the name and the version facts.
func (p *aboutPage) head(gtx layout.Context) layout.Dimensions {
	u := p.u
	return layout.Flex{Alignment: layout.Start}.Layout(gtx,
		layout.Rigid(p.logo),
		layout.Rigid(layout.Spacer{Width: 16}.Layout),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			kids := []layout.FlexChild{
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
						layout.Rigid(u.text("Consen - Scribble", unit.Sp(20), colFg, font.Bold)),
						layout.Rigid(layout.Spacer{Width: 8}.Layout),
						layout.Rigid(u.text("Gio Edition", unit.Sp(12), colMuted, font.Normal)),
					)
				}),
				layout.Rigid(u.text(tr("A git client with the look of Git Extensions."), uiSize, colMuted, font.Normal)),
				layout.Rigid(layout.Spacer{Height: 10}.Layout),
			}
			// Labels in one column, values in the next.
			lw := 0
			for _, f := range p.facts() {
				lw = max(lw, u.measure(gtx, f[0]+":"))
			}
			for _, f := range p.facts() {
				kids = append(kids, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Bottom: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								d := u.oneLine(f[0]+":", colMuted, font.Normal)(gtx)
								d.Size.X = lw + gtx.Dp(10)
								return d
							}),
							layout.Flexed(1, u.oneLine(f[1], colFg, font.Normal)),
						)
					})
				}))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
		}),
	)
}

// logo is the app icon, large, on a rounded tile.
func (p *aboutPage) logo(gtx layout.Context) layout.Dimensions {
	size := gtx.Dp(96)
	r := image.Rectangle{Max: image.Pt(size, size)}
	box := clip.UniformRRect(r, gtx.Dp(10))
	paint.FillShape(gtx.Ops, colBg2, box.Op(gtx.Ops))
	paint.FillShape(gtx.Ops, colBorder, clip.Stroke{Path: box.Path(gtx.Ops), Width: 1}.Op())
	icon := gtx.Dp(64)
	p.u.iconSized(gtx, "app", (size-icon)/2, (size-icon)/2, 64, false)
	return layout.Dimensions{Size: r.Max}
}

// links is a row of clickable links, as in Git Extensions' About box.
func (p *aboutPage) links(gtx layout.Context) layout.Dimensions {
	u := p.u
	list := []struct{ id, label, url string }{
		{"about.repo", tr("Source code"), aboutRepo},
		{"about.issue", tr("Report an issue"), aboutRepo + "/issues"},
		{"about.changes", tr("Changelog"), aboutRepo + "/releases"},
	}
	var kids []layout.FlexChild
	for i, l := range list {
		if i > 0 {
			kids = append(kids, layout.Rigid(layout.Spacer{Width: 18}.Layout))
		}
		kids = append(kids, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.link(gtx, l.id, l.label, func() { openDefault(l.url) })
		}))
	}
	return layout.Flex{}.Layout(gtx, kids...)
}

// credits thanks Git Extensions and states the license.
func (p *aboutPage) credits(gtx layout.Context) layout.Dimensions {
	u := p.u
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		// The Git Extensions mark lives here, as acknowledgement, and nowhere
		// else in the program.
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			sz := gtx.Dp(24)
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					u.iconSized(gtx, "gitext", 0, (sz-gtx.Dp(16))/2, 16, false)
					return layout.Dimensions{Size: image.Pt(sz, sz)}
				}),
				layout.Rigid(layout.Spacer{Width: 8}.Layout),
				layout.Rigid(u.label(tr("Inspired by Git Extensions"), colFg, font.Bold)),
			)
		}),
		layout.Rigid(u.label(tr("Originally developed by Kim Sørensen and contributors."), colMuted, font.Normal)),
		layout.Rigid(layout.Spacer{Height: 2}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.link(gtx, "about.ge", aboutGE, func() { openDefault(aboutGE) })
		}),
		layout.Rigid(layout.Spacer{Height: 10}.Layout),
		layout.Rigid(u.label(tr("Licensed under the MIT License."), colMuted, font.Normal)),
	)
}
