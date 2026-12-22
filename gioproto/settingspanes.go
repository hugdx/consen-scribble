package main

import (
	"context"
	"errors"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"gioui.org/font"
	"gioui.org/layout"

	"consen-scribble/internal/settings"
)

// ---------- widgets bound to the draft ----------

func (p *settingsPage) bind(f func() error) { p.binds = append(p.binds, f) }

func (p *settingsPage) flag(label string, v *bool) dialogItem {
	c := newCheck(label, *v)
	p.bind(func() error { *v = c.value.Value; return nil })
	return check(c)
}

// column is a flag for something that is hidden when the preference is set.
func (p *settingsPage) column(label string, hide *bool) dialogItem {
	c := newCheck(label, !*hide)
	p.bind(func() error { *hide = !c.value.Value; return nil })
	return check(c)
}

func (p *settingsPage) text(label string, v *string) *dialogField {
	f := newField(label, *v)
	p.bind(func() error { *v = strings.TrimSpace(f.text()); return nil })
	return f
}

// pick chooses one of several values in a drop-down list.
func (p *settingsPage) pick(label string, v *string, options ...choice) dialogItem {
	shown := ""
	for _, o := range options {
		if o.value == *v {
			shown = o.label
		}
	}
	f := newCombo(label, shown, true, func() (out []string) {
		for _, o := range options {
			out = append(out, o.label)
		}
		return out
	})
	p.bind(func() error {
		for _, o := range options {
			if o.label == f.text() {
				*v = o.value
			}
		}
		return nil
	})
	return field(f)
}

func (p *settingsPage) number(label string, v *int, least, most int, common ...int) dialogItem {
	f := newCombo(label, strconv.Itoa(*v), false, func() (out []string) {
		for _, n := range common {
			out = append(out, strconv.Itoa(n))
		}
		return out
	})
	p.bind(func() error {
		n, err := strconv.Atoi(strings.TrimSpace(f.text()))
		if err != nil || n < least || n > most {
			return errors.New(trf("%s: enter a number from %d to %d.", label, least, most))
		}
		*v = n
		return nil
	})
	return field(f)
}

func (p *settingsPage) folder(label string, v *string) dialogItem {
	f := p.text(label, v)
	f.browse = p.u.browse(f)
	return field(f)
}

func (p *settingsPage) patterns(label string, v *string) dialogItem {
	f := p.text(label, v)
	p.bind(func() error { _, err := priorities(f.text()); return err })
	return field(f)
}

// ---------- widgets bound to the git configuration ----------

func fixedKey(k string) func() string { return func() string { return k } }

func (p *settingsPage) confField(key func() string, f *dialogField) dialogItem {
	p.conf.items = append(p.conf.items, &confItem{key: key, get: f.text, set: f.set})
	f.disable = func() bool { return p.conf.readOnly() || key() == "" }
	return field(f)
}

func (p *settingsPage) confFlag(label, key string) dialogItem {
	c := newCheck(label, false)
	c.disable = p.conf.readOnly
	it := &confItem{key: fixedKey(key)}
	on := func(s string) bool {
		return !slices.Contains([]string{"", "false", "no", "off", "0"}, strings.ToLower(s))
	}
	it.get = func() string {
		if c.value.Value == on(it.shown) {
			return it.shown // also "not set" and words such as merges
		}
		return strconv.FormatBool(c.value.Value)
	}
	it.set = func(s string) { c.value.Value = on(s) }
	p.conf.items = append(p.conf.items, it)
	return check(c)
}

// ---------- pages ----------

var mergeTools = []string{"vscode", "kdiff3", "meld", "p4merge", "bc", "winmerge", "tortoisemerge", "vimdiff"}

func (p *settingsPage) build() {
	u, m, d := p.u, p.u.m, &p.draft
	p.binds, p.saves, p.conf.items, p.panes = nil, nil, nil, nil
	note := func(s string) dialogItem { return dialogItem{text: s} }
	add := func(depth int, id, icon, title string, items ...dialogItem) *pane {
		x := &pane{id: id, icon: icon, title: title, depth: depth, items: items}
		p.panes = append(p.panes, x)
		return x
	}
	table := func(depth int, id, icon, title string, t *tablePage) {
		add(depth, id, icon, title).table = t
		t.reload()
	}
	add(0, "app", "app", "Consen - Scribble").draw = p.checklist

	add(1, "general", "house", tr("General"),
		group(tr("Performance"),
			p.flag(tr("Show number of changed files on commit button"), &d.ShowCommitCount),
			p.flag(tr("Show number of changed files for artificial commits"), &d.ShowArtCount),
			p.flag(tr("Show stash count on the toolbar"), &d.ShowStashCount),
			p.flag(tr("Show ahead and behind information on the toolbar"), &d.ShowAheadBehind)),
		group(tr("Behaviour"),
			p.flag(tr("Close Process dialog when process succeeds"), &d.CloseProcess),
			p.flag(tr("Include untracked files in stash"), &d.StashUntracked),
			p.flag(tr("Open last working directory on startup"), &d.OpenLast),
			p.folder(tr("Default clone destination"), &d.CloneDir),
			p.pick(tr("Default pull action"), &d.PullAction, pullActions()...)))

	add(1, "appearance", "palette", tr("Appearance"),
		group(tr("General"), p.flag(tr("Show relative date instead of full date"), &d.RelativeDates)),
		group(tr("Author images"),
			p.column(tr("Show author's avatar column in the commit graph"), &d.HideAvatar),
			p.column(tr("Show author's avatar in the commit info view"), &d.HideInfoAvatar)),
		group(tr("Language"), p.pick(tr("Language"), &d.Language, choice{"system", tr("like the system")}, choice{"en", "English"}, choice{"vi", "Tiếng Việt"})))

	add(2, "sorting", "sort", tr("Sorting"),
		note(tr("Sorting revisions may delay rendering of the revision graph.")),
		p.pick(tr("Sort revisions by"), &d.Order, choice{"", tr("standard")}, choice{"date", tr("commit date")}, choice{"author-date", tr("author date")}, choice{"topo", tr("by branch")}),
		p.pick(tr("Sort branches by"), &d.BranchSort, choice{"", tr("Name")}, choice{"date", tr("commit date")}),
		p.pick(tr("Order branches"), &d.BranchOrder, choice{"", tr("Ascending")}, choice{"desc", tr("Descending")}),
		note(tr("Regular expressions for the names that come first in the left panel, separated by ';'.")),
		p.patterns(tr("Prioritized branches"), &d.PrioBranches),
		p.patterns(tr("Prioritized remotes"), &d.PrioRemotes))

	theme := &dialogChoice{options: []choice{{"light", tr("light")}, {"dark", tr("dark")}, {"system", tr("like the system")}}, value: d.Theme, inline: true}
	p.bind(func() error { d.Theme = theme.value; return nil })
	add(2, "colors", "colors", tr("Colors"),
		group(tr("Revision graph"),
			p.flag(tr("Multicolor branches"), &d.MultiColor),
			p.flag(tr("Draw alternate background"), &d.AltRows),
			p.flag(tr("Draw non relatives graph gray"), &d.GrayOthers),
			p.flag(tr("Draw non relatives text gray"), &d.GrayText),
			p.flag(tr("Highlight authored revisions"), &d.HighlightMine),
			p.flag(tr("Fill git ref labels"), &d.FillRefs)),
		group(tr("Theme"), radios(theme)))

	fonts := func(list []family) []choice {
		out := []choice{{"", tr("Default")}}
		for _, n := range installed(list) {
			out = append(out, choice{n, n})
		}
		return out
	}
	add(2, "fonts", "font", tr("Fonts"),
		group(tr("Fonts (restart required)"),
			p.pick(tr("Application font"), &d.UIFont, fonts(uiFamilies)...),
			p.pick(tr("Code font"), &d.CodeFont, fonts(codeFamilies)...)),
		group(tr("Code"), p.number(tr("Font size"), &d.CodeFontSize, 9, 24, 10, 11, 12, 13, 14, 16, 18, 20)))

	table(1, "links", "link", tr("Revision links"), u.linksTable())
	table(1, "scripts", "console", tr("Scripts"), u.scriptsTable())
	table(1, "hotkeys", "hotkey", tr("Hotkeys"), p.hotkeyTable())

	add(1, "advanced", "tools", tr("Advanced"),
		group("Checkout", p.flag(tr("Always show checkout dialog"), &d.CheckoutDialog)),
		group(tr("General"),
			p.flag(tr("Auto normalise branch name"), &d.Normalise),
			p.pick(tr("Symbol to use:"), &d.NormaliseWith, choice{"", "_"}, choice{"-", "-"}, choice{"none", tr("(none)")})),
		group("Commit", p.flag(tr("Push forced with lease when Commit & push is used to amend"), &d.PushLease)))
	add(2, "confirm", "ok", tr("Confirmations"),
		note(tr("Ask before these actions:")),
		group(tr("Branches:"),
			p.flag(tr("Checkout branch using left panel"), &d.AskCheckout),
			p.flag(tr("Fetch and prune branches"), &d.AskPrune)),
		group(tr("Commits:"),
			p.flag(tr("Amend last commit"), &d.AskAmend),
			p.flag(tr("Undo last commit"), &d.AskUndo),
			p.flag(tr("Commit when no branch is currently checked out (headless state)"), &d.AskDetached)),
		group("Stash:", p.flag(tr("Drop stash"), &d.AskDrop)),
		group(tr("Rebase / conflict resolution:"), p.flag(tr("Abort a merge or rebase"), &d.AskAbort)))

	add(1, "detailed", "gear", tr("Detailed"))
	f, _ := store().Peek()
	shell, args := newField(tr("Default shell"), f.Terminal.Shell), newField(tr("Arguments"), strings.Join(f.Terminal.Args, " "))
	p.saves = append(p.saves, func() error {
		t := settings.TerminalPrefs{Shell: strings.TrimSpace(shell.text()), Args: strings.Fields(args.text())}
		if t.Shell == f.Terminal.Shell && slices.Equal(t.Args, f.Terminal.Args) {
			return nil
		}
		if err := store().SaveTerminal(t); err != nil {
			return err
		}
		f.Terminal = t
		return nil
	})
	add(2, "browse", "layout", tr("Browse repository window"),
		group(tr("Tabs"),
			p.column(tr("Show the Console tab"), &d.HideConsole),
			p.column(tr("Show GPG information"), &d.HideGPG),
			p.column(tr("Show output history as tab"), &d.HideOutput)),
		group("Console", field(shell), field(args), note(tr("Empty: the standard shell of the system."))))
	add(2, "commitdlg", "commit", tr("Commit dialog"),
		group(tr("Behaviour"),
			p.flag(tr("Close the window after a commit"), &d.CloseCommit),
			p.flag(tr("Remember 'Amend commit' checkbox after a commit"), &d.RememberAmend),
			p.flag(tr("Ensure the second line of commit message is empty"), &d.SecondLine),
			p.number(tr("Number of previous messages in commit dialog"), &d.Messages, 1, 100, 6, 12, 24)))
	d.DiffContext = max(d.DiffContext, 3)
	add(2, "diffview", "diff", tr("Diff viewer"),
		group(tr("General"),
			p.pick(tr("Ignore whitespace"), &d.DiffWhitespace, choice{"", tr("Do not ignore")}, choice{"eol", tr("At the end of lines")}, choice{"change", tr("Changes in the amount")}, choice{"all", tr("All whitespace")}),
			p.number(tr("Number of context lines"), &d.DiffContext, 1, 9999, 3, 5, 10, 25, 50),
			p.flag(tr("Show entire file"), &d.DiffFull),
			p.flag(tr("Show syntax highlighting"), &d.HighlightDiff),
			p.flag(tr("Show file differences for all parents in browse dialog"), &d.AllParents),
			p.number(tr("Tab width"), &d.TabSize, 1, 16, 2, 4, 8)))
	moves := strconv.Itoa(d.BlameMoves)
	blame := p.pick(tr("Detect moved or copied lines"), &moves, choice{"0", tr("off")}, choice{"1", tr("in the file")}, choice{"2", tr("from changed files")}, choice{"3", tr("from all files")})
	p.bind(func() error { d.BlameMoves, _ = strconv.Atoi(moves); return nil })
	add(2, "blameview", "book", tr("Blame viewer"), group(tr("Blame settings"), p.flag(tr("Ignore whitespace"), &d.BlameWhitespace), blame))

	ssh := &dialogChoice{options: []choice{{"", "OpenSSH"}, {"other", tr("Other ssh client")}}}
	if d.SSH != "" {
		ssh.value = "other"
	}
	client := newField(tr("Path to the ssh client"), d.SSH)
	client.disable = func() bool { return ssh.value == "" }
	p.bind(func() error {
		d.SSH = ""
		if ssh.value == "" {
			return nil
		}
		if d.SSH = strings.Trim(strings.TrimSpace(client.text()), `"`); !isFile(d.SSH) {
			return errors.New(trf("SSH client not found: %s.", d.SSH))
		}
		return nil
	})
	add(1, "ssh", "key", "SSH", group(tr("Specify which ssh client to use"), radios(ssh), field(client),
		note(tr("For PuTTY choose plink.exe; pageant has to run with your key."))))

	add(0, "git", "branch", "Git")
	gitPath := newField(tr("Command used to run git"), d.GitPath)
	p.bind(func() error {
		d.GitPath = strings.Trim(strings.TrimSpace(gitPath.text()), `"`)
		if d.GitPath != "" && !isFile(d.GitPath) {
			return errors.New(trf("Git was not found at %s.", d.GitPath))
		}
		return nil
	})
	add(1, "paths", "folder", tr("Paths"),
		group(tr("Paths"),
			note(tr("Empty: git is looked for in the path and in the usual folders.")),
			field(gitPath),
			p.folder(tr("Path to linux tools (sh)"), &d.ToolsPath),
			dialogItem{buttons: []button{{id: "set.git", label: tr("Download Git"), icon: "link", do: func() { p.openURL("https://git-scm.com/downloads") }}}}),
		group(tr("Environment"),
			note(tr("The global config file is in the folder of the variable HOME, unless GIT_CONFIG_GLOBAL is set. Change HOME only if you have problems.")),
			note(envText("HOME")+"\n"+envText("GIT_CONFIG_GLOBAL")),
			p.folder(tr("Change HOME"), &d.Home)))

	tool := func(kind string) dialogItem {
		name := newCombo(tr("Name"), "", false, func() []string { return mergeTools })
		key := func(part string) func() string {
			return func() string {
				if n := strings.TrimSpace(name.text()); n != "" {
					return kind + "tool." + n + "." + part
				}
				return ""
			}
		}
		path, cmd := newField(tr("Path"), ""), newField(tr("Command"), "")
		return group(strings.ToUpper(kind[:1])+kind[1:]+"tool", p.confField(fixedKey(kind+".tool"), name), p.confField(key("path"), path), p.confField(key("cmd"), cmd))
	}
	eol := &dialogChoice{options: []choice{{"true", tr("Checkout Windows-style, commit Unix-style line endings (\"core.autocrlf\" is set to \"true\")")},
		{"input", tr("Checkout as-is, commit Unix-style line endings (\"core.autocrlf\" is set to \"input\")")},
		{"false", tr("Checkout as-is, commit as-is (\"core.autocrlf\" is set to \"false\")")}, {"", tr("Not set")}}}
	eol.disable = p.conf.readOnly
	p.conf.items = append(p.conf.items, &confItem{key: fixedKey("core.autocrlf"), get: func() string { return eol.value }, set: func(s string) { eol.value = s }})
	add(1, "gitconfig", "house", tr("Config"),
		group(tr("User"), p.confField(fixedKey("user.name"), newField(tr("User name"), "")), p.confField(fixedKey("user.email"), newField(tr("User email"), ""))),
		group("Git", p.confField(fixedKey("core.editor"), newCombo("Editor", "", false, func() []string { return []string{"notepad", "code --wait", "vim", "nano"} })),
			p.confField(fixedKey("commit.template"), newField(tr("Path to commit template"), "")),
			p.confField(fixedKey("credential.helper"), newCombo("Credential helper", "", false, func() []string { return []string{"manager", "store", "cache"} }))),
		tool("merge"), tool("diff"),
		group(tr("Line endings"), radios(eol))).scoped = true
	add(1, "gitadvanced", "tools", tr("Advanced"),
		p.confFlag(tr("Rebase local branch when pulling (instead of merge)"), "pull.rebase"),
		p.confFlag(tr("Prune remote branches during fetch"), "fetch.prune"),
		p.confFlag(tr("Automatically stash before doing a rebase"), "rebase.autostash"),
		p.confFlag(tr("Automatically stash before doing a merge"), "merge.autostash"),
		p.confFlag(tr("Automatically squash commits when doing an interactive rebase"), "rebase.autosquash"),
		p.confFlag(tr("Rebase also dependent branches"), "rebase.updaterefs"),
		p.confFlag(tr("Reuse recorded resolution of conflicted merges"), "rerere.enabled"),
		p.confFlag(tr("Automatically apply recorded resolution of conflicted merges"), "rerere.autoupdate")).scoped = true
	if m != nil {
		table(1, "all-global", "files", tr("All entries (global)"), u.configTable("global"))
		table(1, "all-local", "files", tr("All entries (this repository)"), u.configTable("local"))
	}

	add(0, "plugins", "puzzle", tr("Plugins"))
	if m != nil {
		table(1, "github", "github", "GitHub", u.accountsTable())
	}
	add(1, "fetch", "refresh", tr("Periodic background fetch"),
		p.number(tr("Fetch every … minutes (0 = off)"), &d.FetchMinutes, 0, 1440, 0, 5, 10, 15, 30, 60),
		p.flag(tr("Remove branches deleted on the remote (prune)"), &d.FetchPrune))
	if !slices.ContainsFunc(p.panes, func(x *pane) bool { return x.id == p.at }) {
		p.at = "general"
	}
}

func pullActions() []choice {
	return []choice{{"", tr("as git is configured")}, {"dialog", tr("Open pull dialog")}, {"merge", "Pull - merge"}, {"rebase", "Pull - rebase"},
		{"ff-only", tr("Pull (fast-forward only)")}, {"fetch", "Fetch"}, {"prune", tr("Fetch and prune")}}
}

func isFile(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.Mode().IsRegular()
}

func envText(name string) string {
	if v := os.Getenv(name); v != "" {
		return trf("%s is set to: %s", name, v)
	}
	return trf("%s is not set.", name)
}

func (p *settingsPage) openURL(url string) {
	if err := openDefault(url); err != nil {
		p.u.showError(url, err)
	}
}

// priorities compiles the list of patterns for names that come first.
func priorities(s string) (out []*regexp.Regexp, err error) {
	for _, x := range strings.Split(s, ";") {
		if x = strings.TrimSpace(x); x == "" {
			continue
		}
		re, err := regexp.Compile("^(?:" + x + ")$")
		if err != nil {
			return nil, err
		}
		out = append(out, re)
	}
	return out, nil
}

// checklist tells what is missing for work with git.
func (p *settingsPage) checklist(gtx layout.Context) layout.Dimensions {
	u, c := p.u, &p.conf
	if !c.ready {
		return u.label(tr("Loading…"), colMuted, font.Normal)(gtx)
	}
	all := c.loaded[""]
	type row struct {
		ok         bool
		text, page string
	}
	var rows []row
	add := func(ok bool, good, bad, page string) {
		if !ok {
			good = bad
		}
		rows = append(rows, row{ok, good, page})
	}
	merge, diff := all["merge.tool"], all["diff.tool"]
	add(c.version != "", trf("Git %s is found on your computer.", strings.TrimPrefix(c.version, "git version ")), tr("Git not found. To solve this problem you can set the correct path in settings."), "paths")
	add(all["user.name"] != "" && all["user.email"] != "", tr("A username and an email address are configured."), tr("You need to configure a username and an email address."), "gitconfig")
	add(merge != "", trf("There is a mergetool configured: %s", merge), tr("There is no mergetool. Conflicts can still be solved in this program."), "gitconfig")
	add(diff != "", trf("There is a difftool configured: %s", diff), tr("You should configure a diff tool to show file diff in external program."), "gitconfig")
	if prefs.SSH == "" {
		add(true, tr("Default SSH client, OpenSSH, will be used."), "", "ssh")
	} else {
		add(isFile(prefs.SSH), trf("Other SSH client configured: %s.", prefs.SSH), trf("SSH client not found: %s.", prefs.SSH), "ssh")
	}
	kids := []layout.FlexChild{layout.Rigid(u.label(tr("The checklist below validates the basic settings needed to work properly."), colFg, font.Normal)), layout.Rigid(layout.Spacer{Height: 10}.Layout)}
	for i, r := range rows {
		kids = append(kids, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					bg := colAdd
					if !r.ok {
						bg = colDel
					}
					return background(gtx, bg, func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						return layout.UniformInset(8).Layout(gtx, u.label(r.text, colFg, font.Normal))
					})
				}),
				layout.Rigid(layout.Spacer{Width: 8}.Layout),
				layout.Rigid(u.button(button{id: "set.repair." + strconv.Itoa(i), label: tr("Repair"), disabled: r.ok, do: func() { p.at = r.page }})))
		}), layout.Rigid(layout.Spacer{Height: 8}.Layout))
	}
	if c.gitErr != nil {
		kids = append(kids, layout.Rigid(u.label(c.gitErr.Error(), colError, font.Normal)))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
}

// ---------- revision links ----------

// linkGen changes with the rules: links are looked for again.
var linkGen int

// linksTable edits the rules that turn parts of a commit message into links.
func (u *ui) linksTable() *tablePage {
	var list []settings.LinkRule
	p := u.newTable(tr("Revision links"), []tableCol{{title: "On", width: 50}, {title: "Name", width: 130}, {title: "Search pattern", width: 180, mono: true}, {title: "URL", mono: true}},
		func(context.Context) ([]tableRow, error) {
			f, err := store().Peek()
			rows := make([]tableRow, len(f.Integrations.RevisionLinks))
			for i, r := range f.Integrations.RevisionLinks {
				rows[i] = tableRow{cells: []string{yes(r.Enabled), r.Name, r.Pattern, r.URL}, data: i}
			}
			list = f.Integrations.RevisionLinks
			return rows, err
		})
	save := func(next []settings.LinkRule) error {
		if err := store().SaveIntegrations(func(i *settings.Integrations) error { i.RevisionLinks = next; return nil }); err != nil {
			return err
		}
		linkGen++
		p.reload()
		return nil
	}
	edit := func(i int, r settings.LinkRule) {
		u.openDialog(&dialog{title: tr("Revision link"), ok: tr("Save"), wide: true,
			text:   tr("{0} is the whole match, {1} to {9} are its groups and {RepoWebUrl} is the page of the repository."),
			fields: []*dialogField{newField(tr("Name"), r.Name), newField(tr("Search pattern"), r.Pattern), newField("URL", r.URL)}, checks: []*dialogCheck{newCheck(tr("Enabled"), r.Enabled)},
			do: func(d *dialog) bool {
				r, err := settings.ValidateLinkRule(settings.LinkRule{Name: strings.TrimSpace(d.value(0)), Pattern: d.value(1), URL: strings.TrimSpace(d.value(2)), Enabled: d.on(0)})
				if err == nil {
					next := slices.Clone(list)
					if i >= 0 {
						next[i] = r
					} else {
						next = append(next, r)
					}
					err = save(next)
				}
				if err != nil {
					d.err = err.Error()
				}
				return err == nil
			}})
	}
	p.buttons = func() []button {
		return []button{{id: "link.github", label: trf("Add %s template", "GitHub"), do: func() {
			edit(-1, settings.LinkRule{Name: "Issue", Pattern: `#(\d+)`, URL: "{RepoWebUrl}/issues/{1}", Enabled: true})
		}},
			{id: "link.add", label: tr("Add…"), primary: true, do: func() { edit(-1, settings.LinkRule{Enabled: true}) }}}
	}
	p.open = func(r tableRow) { edit(r.data.(int), list[r.data.(int)]) }
	p.menu = func(r tableRow) []menuItem {
		i := r.data.(int)
		return []menuItem{{label: tr("Edit…"), do: func() { edit(i, list[i]) }}, {label: tr("Delete"), danger: true, do: func() {
			if err := save(slices.Delete(slices.Clone(list), i, i+1)); err != nil {
				u.showError(tr("Delete"), err)
			}
		}}}
	}
	return p
}

// ---------- hotkeys ----------

func (p *settingsPage) hotkeyTable() *tablePage {
	u, d := p.u, &p.draft
	t := u.newTable(tr("Hotkeys"), []tableCol{{title: "Command"}, {title: "Key", width: 160}, {title: "Default", width: 160}}, nil)
	fill := func() {
		t.all = nil
		for _, h := range hotkeys {
			t.all = append(t.all, tableRow{cells: []string{tr(h.label), keyOf(d.Hotkeys, h.keys), h.keys}, data: h})
		}
		t.applyFilter()
		if t.sel < 0 && len(t.rows) > 0 {
			t.sel = 0
		}
	}
	fill()
	t.static = true
	set := func(h hotkey, keys string) {
		if d.Hotkeys == nil {
			d.Hotkeys = map[string]string{}
		}
		if d.Hotkeys[h.keys] = keys; keys == h.keys {
			delete(d.Hotkeys, h.keys)
		}
		fill()
	}
	edit := func(h hotkey) {
		u.openDialog(&dialog{title: tr(h.label), ok: "OK", text: tr("Such as Ctrl+Shift+B, Alt+Left or F8. Empty: no key."), fields: []*dialogField{newField(tr("Key"), keyOf(d.Hotkeys, h.keys))}, do: func(x *dialog) bool {
			s := strings.TrimSpace(x.value(0))
			if s != "" {
				k, err := parseKeys(s)
				if err != nil {
					x.err = err.Error()
					return false
				}
				s = k.String()
				for _, o := range hotkeys {
					if o.keys != h.keys && keyOf(d.Hotkeys, o.keys) == s {
						x.err = trf("%s is already used by: %s", s, tr(o.label))
						return false
					}
				}
			}
			set(h, s)
			return true
		}})
	}
	t.buttons = func() []button {
		return []button{{id: "keys.reset", label: tr("Reset all hotkeys to defaults"), do: func() { d.Hotkeys = nil; fill() }},
			{id: "keys.edit", label: tr("Edit…"), primary: true, do: func() {
				if r, ok := t.selected(); ok {
					edit(r.data.(hotkey))
				}
			}}}
	}
	t.open = func(r tableRow) { edit(r.data.(hotkey)) }
	t.menu = func(r tableRow) []menuItem {
		h := r.data.(hotkey)
		return []menuItem{{label: tr("Edit…"), do: func() { edit(h) }}, {label: tr("Clear"), do: func() { set(h, "") }}, {label: tr("Default"), do: func() { set(h, h.keys) }}}
	}
	return t
}
