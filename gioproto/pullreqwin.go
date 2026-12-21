package main

import (
	"context"
	"strings"

	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"consen-scribble/internal/hosting"
)

// prState holds the state of a create-pull-request (modeless) window.
type prState struct {
	u          *ui
	branch     string
	owner      string
	name       string
	base       string
	repo       widget.Editor
	baseBranch widget.Editor
	title      widget.Editor
	desc       widget.Editor
	draft      widget.Bool
	err        string
	done       bool
	prURL      string
	prNum      int
}

func (u *ui) openPullReqWin() {
	m, branch := u.m, u.m.status.Branch
	subject := ""
	if c := m.commit(); c != nil {
		subject = c.Subject
	}

	ps := &prState{
		u:      u.child(),
		branch: branch,
	}
	ps.repo.SingleLine = true
	ps.baseBranch.SingleLine = true
	ps.title.SingleLine = true

	// Fetch repo info in background.
	m.async(func(ctx context.Context) func() {
		g, h, _, err := u.github(ctx, m)
		if err == nil {
			ps.owner, ps.name = h.Repo.Owner, h.Repo.Name
			var info hosting.RepoInfo
			if info, err = g.Repo(ctx, ps.owner, ps.name); err == nil {
				ps.base = info.DefaultBranch
				if info.Parent != nil {
					ps.owner, ps.name, ps.base = info.Parent.Owner, info.Parent.Name, info.Parent.DefaultBranch
				}
			}
		}
		return func() {
			if ps.owner != "" {
				ps.repo.SetText(ps.owner + "/" + ps.name)
			}
			if ps.base != "" {
				ps.baseBranch.SetText(ps.base)
			}
			ps.title.SetText(subject)
			ps.u.invalidate()
		}
	})

	w := &win{
		u:     ps.u,
		owner: u,
		key:   "pullrequest",
		title: func() string { return tr("Create pull request…") },
		w:     unit.Dp(600),
		h:     unit.Dp(500),
		modal: false,
		body:  ps.body,
	}
	u.openWin(w)
}

func (p *prState) body(gtx layout.Context) layout.Dimensions {
	size := gtx.Constraints.Max
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()

	paint.Fill(gtx.Ops, colBg)

	if p.done {
		layout.UniformInset(20).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical, Spacing: 12}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return p.u.label(trf("#%d was created.", p.prNum), colFg, font.Normal)(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return p.u.label(p.prURL, colPrimary, font.Normal)(gtx)
				}),
			)
		})
		return layout.Dimensions{Size: size}
	}

	// Scrollable form.
	gtx.Constraints.Min.Y = 0
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()

	var list widget.List
	list.Axis = layout.Vertical
	m := material.List(p.u.th, &list)
	m.Layout(gtx, 1, func(gtx layout.Context, _ int) layout.Dimensions {
		return layout.UniformInset(14).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical, Spacing: 10}.Layout(gtx,
				// Info text.
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return p.u.label(trf("From the pushed branch %s", p.branch), colMuted, font.Normal)(gtx)
				}),
				// Repository.
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return p.labelledInput(gtx, &p.repo, tr("Repository"))
				}),
				// Into branch.
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return p.labelledInput(gtx, &p.baseBranch, tr("Into the branch"))
				}),
				// Title.
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return p.labelledInput(gtx, &p.title, tr("Title"))
				}),
				// Description.
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return p.labelledInput(gtx, &p.desc, tr("Description"))
				}),
				// Draft checkbox.
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return p.u.checkbox(&p.draft, tr("Draft"))(gtx)
				}),
				// Error message.
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if p.err != "" {
						return p.u.label(p.err, colError, font.Normal)(gtx)
					}
					return layout.Dimensions{}
				}),
				// Buttons.
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return p.buttons(gtx)
				}),
			)
		})
	})

	return layout.Dimensions{Size: size}
}

// labelledInput draws a label above an input field.
func (p *prState) labelledInput(gtx layout.Context, e *widget.Editor, label string) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical, Spacing: 2}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return p.u.label(label, colMuted, font.Normal)(gtx)
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return p.u.input(e, "")(gtx)
		}),
	)
}

func (p *prState) buttons(gtx layout.Context) layout.Dimensions {
	_, enter := nextKey(gtx, key.Filter{Name: key.NameReturn})
	if enter {
		p.doReview()
	}
	return p.u.buttons(gtx,
		button{id: "pr.cancel", label: tr("Cancel"), do: func() { p.u.win.close() }},
		button{id: "pr.review", label: tr("Review"), primary: true, do: p.doReview},
	)
}

func (p *prState) doReview() {
	repo := strings.TrimSpace(p.repo.Text())
	base := strings.TrimSpace(p.baseBranch.Text())
	title := strings.TrimSpace(p.title.Text())
	body := p.desc.Text()
	draft := p.draft.Value

	o, n, ok := strings.Cut(repo, "/")
	if !ok || title == "" || base == "" {
		p.err = tr("Fill in the repository, the branch and the title.")
		return
	}

	in := hosting.PullRequestInput{
		BaseOwner: o, BaseName: n,
		Base: base, Title: title, Body: body,
		Head: p.branch, Draft: draft,
	}

	// Get github client and plan.
	m := p.u.m
	m.async(func(ctx context.Context) func() {
		g, h, _, err := p.u.github(ctx, m)
		if err != nil {
			return func() { p.err = err.Error(); p.u.invalidate() }
		}
		plan, err := g.PlanPullRequest(h.Repo, in)
		if err != nil {
			return func() { p.err = err.Error(); p.u.invalidate() }
		}

		// Show review dialog.
		return func() {
			p.u.openDialog(&dialog{
				title: tr("Create pull request…"),
				wide:  true,
				text:  tr("This is sent to the server:") + "\n\n" + plan.Method + " " + plan.URL + "\n\n" + plan.Body,
				ok:    tr("Send"),
				do: func(*dialog) bool {
					p.doSend(in, plan, g, h)
					return true
				},
			})
		}
	})
}

func (p *prState) doSend(in hosting.PullRequestInput, plan hosting.Outgoing, g *hosting.GitHubClient, h hosting.HostedRemote) {
	m := p.u.m
	var pr hosting.PullRequest
	m.run("Pull request", simple(func(ctx context.Context) error {
		var err error
		pr, err = g.CreatePullRequest(ctx, h.Repo, in, plan)
		return err
	}), func() {
		if pr.Number > 0 {
			p.prNum = pr.Number
			p.prURL = pr.URL
			p.done = true
		}
		p.u.invalidate()
	})
}
