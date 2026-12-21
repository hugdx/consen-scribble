package main

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"strconv"
	"strings"
	"time"

	"consen-scribble/internal/git"
	"consen-scribble/internal/scripts"
	"consen-scribble/internal/settings"
)

// withEvents wraps an operation in the user's scripts for its events. A
// failing before-script stops the operation; after-scripts run in the
// background once it succeeded. u.ctx, not the operation, ends them.
func (u *ui) withEvents(r *git.Runner, before, after string, f opFunc) opFunc {
	return func(ctx context.Context, onLine func(string)) (git.OpResult, error) {
		file, err := store().Peek()
		if err != nil {
			u.post(func() { u.showError("Scripts", err) }) // the operation itself goes on
			return f(ctx, onLine)
		}
		if before != "" && len(scripts.ForEvent(file.Scripts, before)) > 0 {
			vars, err := r.ScriptVars(ctx, nil)
			if err == nil {
				err = scripts.RunBefore(ctx, file.Scripts, before, r.Dir, vars, onLine)
			}
			if err != nil {
				return git.OpResult{}, fmt.Errorf("%s: %s", before, git.RedactURL(err.Error()))
			}
		}
		res, err := f(ctx, onLine)
		if err != nil || res.InProgress || len(res.Conflicts) > 0 || after == "" || len(scripts.ForEvent(file.Scripts, after)) == 0 {
			return res, err
		}
		vars, verr := r.ScriptVars(ctx, nil)
		if verr != nil {
			u.post(func() { u.showError(after, verr) })
			return res, nil
		}
		scripts.StartAfter(u.ctx, file.Scripts, after, r.Dir, vars, func(d scripts.Done) {
			if scripts.Reportable(d, false) {
				u.post(func() { u.scriptDone(d) })
			}
		})
		return res, nil
	}
}

func (u *ui) scriptDone(d scripts.Done) {
	text := trf("Exit code %d", d.ExitCode)
	if d.Err != nil {
		text = d.Err.Error()
	}
	if out := strings.TrimSpace(scripts.Tail(d.Output, 4096)); out != "" {
		text += "\n\n" + out
	}
	u.openDialog(&dialog{title: d.Name, text: git.RedactURL(text)})
}

// scriptItems are the enabled scripts for a menu; hashes are the selected
// commits.
func (u *ui) scriptItems(grid bool, hashes []string) []menuItem {
	f, err := store().Peek()
	if err != nil {
		return nil
	}
	var out []menuItem
	for _, s := range f.Scripts {
		if s.Enabled && (grid && s.InGrid || !grid && s.InMenu) {
			out = append(out, menuItem{label: s.Name, disabled: u.m.op != nil, do: func() { u.startScript(s, hashes) }})
		}
	}
	return out
}

func (u *ui) startScript(s settings.Script, hashes []string) {
	if strings.Contains(s.Command+s.Arguments, "{UserInput}") || strings.Contains(strings.ToLower(s.Command), "consen_userinput") {
		u.ask(s.Name, tr("Input"), "", tr("Run"), func(in string) { u.runScript(s, hashes, in) })
		return
	}
	if s.Confirm {
		u.openDialog(&dialog{title: s.Name, text: trf("Run %s?", s.Command+" "+s.Arguments), ok: tr("Run"), do: func(*dialog) bool { u.runScript(s, hashes, ""); return true }})
		return
	}
	u.runScript(s, hashes, "")
}

func (u *ui) runScript(s settings.Script, hashes []string, input string) {
	m := u.m
	work := func(ctx context.Context, onLine func(string)) (scripts.Result, error) {
		vars, err := m.git.ScriptVars(ctx, hashes)
		if err != nil {
			return scripts.Result{}, err
		}
		vars["UserInput"] = []string{input}
		c, err := scripts.BuildCommandWith(runtime.GOOS, s, vars, m.root, scripts.HostFor(runtime.GOOS))
		if err != nil {
			return scripts.Result{}, err
		}
		return scripts.Run(ctx, c, m.root, onLine)
	}
	if s.Mode == "background" {
		go func() {
			res, err := work(u.ctx, func(string) {})
			if u.ctx.Err() == nil {
				u.post(func() { u.scriptDone(scripts.Done{Name: s.Name, ExitCode: res.ExitCode, Output: res.Output, Err: err}) })
			}
		}()
		return
	}
	var res scripts.Result
	m.run(s.Name, func(ctx context.Context, onLine func(string)) (git.OpResult, error) {
		var err error
		res, err = work(ctx, onLine)
		if err == nil && res.ExitCode != 0 {
			err = errors.New(trf("Exit code %d", res.ExitCode) + "\n\n" + git.RedactURL(scripts.Tail(res.Output, 4096)))
		}
		return git.OpResult{}, err
	}, func() {
		if strings.TrimSpace(res.Output) != "" {
			u.scriptDone(scripts.Done{Name: s.Name, Output: res.Output})
		}
	})
}

// openScripts edits the list of scripts.
func (u *ui) openScripts() {
	u.openPageWin(pageWinW, pageWinH, func(u *ui) page { return u.scriptsTable() })
}

func (u *ui) scriptsTable() *tablePage {
	var list []settings.Script
	p := u.newTable("Scripts", []tableCol{{title: "On", width: 40}, {title: "Name", width: 200}, {title: "Event", width: 160}, {title: "Command", mono: true}},
		func(context.Context) ([]tableRow, error) {
			f, err := store().Peek()
			rows := make([]tableRow, len(f.Scripts))
			for i, s := range f.Scripts {
				rows[i] = tableRow{cells: []string{yes(s.Enabled), s.Name, s.Event, s.Command + " " + s.Arguments}, data: i}
			}
			if err == nil {
				list = f.Scripts
			}
			return rows, err
		})
	save := func(next []settings.Script) error {
		if err := scripts.Validate(next); err != nil {
			return err
		}
		if err := store().SaveScripts(next); err != nil {
			return err
		}
		p.reload()
		return nil
	}
	edit := func(i int) {
		s := settings.Script{ID: strconv.FormatInt(time.Now().UnixNano(), 36), Enabled: true, Mode: "progress", InMenu: true}
		if i >= 0 {
			s = list[i]
		}
		events := &dialogChoice{label: tr("Run on this event"), options: []choice{{"", tr("only by hand")}}, value: s.Event}
		for _, e := range scripts.Events {
			events.options = append(events.options, choice{e, e})
		}
		mode := &dialogChoice{label: tr("How"), options: []choice{{"progress", tr("wait for it")}, {"background", tr("in the background")}}, value: s.Mode}
		u.openDialog(&dialog{title: "Script", ok: tr("Save"), wide: true, text: trf("Placeholders: {%s}. In a shell use the variables CONSEN_<NAME> instead.", strings.Join(scripts.VarNames, "}, {")),
			fields:  []*dialogField{newField(tr("Name"), s.Name), newField(tr("Command"), s.Command), newField(tr("Arguments"), s.Arguments)},
			choices: []*dialogChoice{events, mode},
			checks: []*dialogCheck{newCheck(tr("Enabled"), s.Enabled), newCheck(tr("Run in a shell"), s.Shell), newCheck(tr("In the Tools menu"), s.InMenu),
				newCheck(tr("In the menu of a commit"), s.InGrid), newCheck(tr("Ask before running"), s.Confirm)},
			do: func(d *dialog) bool {
				s.Name, s.Command, s.Arguments = strings.TrimSpace(d.value(0)), strings.TrimSpace(d.value(1)), d.value(2)
				s.Event, s.Mode = events.value, mode.value
				s.Enabled, s.Shell, s.InMenu, s.InGrid, s.Confirm = d.on(0), d.on(1), d.on(2), d.on(3), d.on(4)
				next := append([]settings.Script(nil), list...)
				if i >= 0 {
					next[i] = s
				} else {
					next = append(next, s)
				}
				if err := save(next); err != nil {
					d.err = err.Error()
					return false
				}
				return true
			}})
	}
	p.buttons = func() []button {
		return []button{{id: "script.add", label: tr("Add…"), primary: true, do: func() { edit(-1) }}}
	}
	p.open = func(r tableRow) { edit(r.data.(int)) }
	p.menu = func(r tableRow) []menuItem {
		i := r.data.(int)
		return []menuItem{{label: tr("Edit…"), do: func() { edit(i) }},
			{label: tr("Delete…"), danger: true, do: func() {
				u.confirm(tr("Delete script"), trf("Delete %s?", list[i].Name), tr("Delete"), func() {
					if err := save(append(append([]settings.Script(nil), list[:i]...), list[i+1:]...)); err != nil {
						u.showError(tr("Delete script"), err)
					}
				})
			}}}
	}
	return p
}
