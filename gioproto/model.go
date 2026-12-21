package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"consen-scribble/internal/git"
)

const (
	pageSize  = 500
	maxSeek   = 20000 // commits loaded at most to find one
	maxReload = 5000  // commits reloaded at most by a refresh
)

// refs are the branches, tags, stashes and remotes of the repository.
type refs struct {
	branches  []git.Branch
	tags      []git.Tag
	stashes   []git.Stash
	remotes   []git.Remote
	worktrees []git.Worktree
	subs      []git.Submodule
}

// operation is the running git command that changes the repository. Only one
// runs at a time.
type operation struct {
	id      string
	title   string
	line    string
	percent int
	cancel  context.CancelFunc
	lines   []string  // output so far
	started time.Time // first frame after the start
	shown   bool      // its window was drawn
}

// model holds the data of one repository. Git runs in goroutines; their
// results are applied on the UI goroutine by apply, so the fields need no
// locking.
type model struct {
	ctx        context.Context
	stop       context.CancelFunc
	git        *git.Runner
	root       string
	invalidate func()
	results    chan func()
	onError    func(title string, err error)
	onDone     func(op *operation) // after a success

	search       string
	searchKind   string // "" = message or author:name, author, committer, diff
	branches     string // "" = all, current, filtered
	branchFilter string
	rowsGen      int // bumped when rows change
	info         gridInfo
	art          int      // selected artificial row; 0 = none
	visits       []string // commits looked at, for back and forward
	visitAt      int
	rows         []git.GraphRow
	graph        git.GraphState
	lanes        int
	hasMore      bool
	loading      bool
	logGen       int
	logErr       error
	selected     int
	seekHash     string // commit being looked for by seek
	seekDone     func(found bool)
	wantHash     string // commit to select once the list is loaded

	detail           *git.Commit // with the full message
	starts           []int       // first file against every parent
	links            []linkText  // found in the message of linkHash
	linkHash         string
	linkGen          int
	files            []git.FileChange
	file             int
	kids             []string // loaded children of the selected commit
	contained        *git.Containment
	tree             revTree
	sign             *diffDoc
	signHash         string
	output           *diffDoc // of the last operation
	outputOp, lastOp string
	diff             *diffDoc
	diffErr          error
	diffReverse      bool        // true: show parent vs current instead of current vs parent
	compareRev       string      // non-empty: compare comparePath at this rev with working directory
	comparePath      string
	gen              int // bumped by every selection: late results are dropped
	stopDiff         context.CancelFunc

	status    git.Status
	statusGen int
	work      *diffDoc // diff of the file selected in the Commit tab
	workErr   error
	workGen   int
	workPath  string
	workSide  bool // staged

	committer string // name and email for commits
	refs      refs
	op        *operation
	note      string // last result, shown in the status bar

	term      *term // nil until the Terminal tab is opened
	onRefresh func()
	busy      atomic.Bool // op != nil, for other goroutines
}

func newModel(ctx context.Context, root string, invalidate func()) *model {
	ctx, stop := context.WithCancel(ctx)
	return &model{ctx: ctx, stop: stop, git: &git.Runner{Dir: root}, root: root, invalidate: invalidate,
		results: make(chan func(), 64), selected: -1, hasMore: true, lanes: 1, onError: func(string, error) {}, onDone: func(*operation) {}, onRefresh: func() {}}
}

// apply runs the pending results; called at the start of every frame.
func (m *model) apply() {
	for {
		select {
		case f := <-m.results:
			f()
		default:
			return
		}
	}
}

// post hands f to the UI goroutine. Never call it from the UI goroutine.
func (m *model) post(f func()) {
	select {
	case m.results <- f:
		m.invalidate()
	case <-m.ctx.Done(): // another repository was opened
	}
}

// refresh reloads everything; the selection and the loaded pages survive.
func (m *model) refresh() {
	m.reloadLog(true)
	m.reloadStatus()
	m.reloadRefs()
	m.onRefresh()
}

// ---------- history ----------

// reloadLog starts the commit list over. keep reloads as many commits as were
// shown and selects the same one again.
func (m *model) reloadLog(keep bool) {
	m.logGen++
	m.hasMore = true
	limit := pageSize
	if keep {
		limit = min(max(pageSize, len(m.rows)), maxReload)
		if c := m.commit(); c != nil && m.wantHash == "" {
			m.wantHash = c.Hash
		}
	}
	m.load(0, limit)
}

func (m *model) loadMore() {
	if !m.loading && m.hasMore {
		m.load(len(m.rows), pageSize)
	}
}

// seek loads pages until the commit is in the list, then runs found.
func (m *model) seek(hash string, found, missing func()) {
	m.seekHash = hash
	m.seekDone = func(ok bool) {
		if ok {
			found()
		} else {
			missing()
		}
	}
	m.reloadLog(true)
}

// seekOn continues a seek after a page was loaded.
func (m *model) seekOn() {
	if m.seekHash == "" {
		return
	}
	ok := m.find(m.seekHash) >= 0
	if !ok && m.hasMore && len(m.rows) < maxSeek {
		m.load(len(m.rows), 5000)
		return
	}
	done := m.seekDone
	m.seekHash, m.seekDone = "", nil
	done(ok)
}

func (m *model) load(skip, limit int) {
	m.loading = true
	var st git.GraphState
	if skip > 0 {
		st = m.graph // only one page loads at a time
	}
	gen, opts := m.logGen, git.LogOptions{Skip: skip, Limit: limit, AllRefs: m.branches != "current", Order: prefs.Order, FirstParent: prefs.FirstParent,
		Reflog: prefs.ShowReflog, HideRemotes: !prefs.ShowRemotes, HideTags: !prefs.ShowTags, HideStashes: !prefs.ShowStashes}
	switch m.searchKind {
	case "author":
		opts.Author = m.search
	case "committer":
		opts.Committer = m.search
	case "diff":
		opts.Pickaxe = m.search
	default:
		opts.Search = m.search
	}
	if m.branches == "filtered" {
		opts.BranchFilter = m.branchFilter
	}
	go func() {
		page, err := m.git.LogWithState(m.ctx, opts, &st)
		for i := range page.Rows {
			slim(&page.Rows[i].Commit)
		}
		m.post(func() {
			if gen != m.logGen {
				return
			}
			m.loading, m.logErr = false, err
			if err != nil {
				m.hasMore = false
				return
			}
			if skip == 0 {
				m.rows, m.lanes, m.selected = nil, 1, -1
			}
			m.graph, m.hasMore = st, page.HasMore
			m.rows = append(m.rows, page.Rows...)
			m.rowsGen++
			for i := range page.Rows {
				m.lanes = max(m.lanes, page.Rows[i].Lanes)
			}
			m.reselect()
			m.seekOn()
		})
	}()
}

// slim drops what the list does not show and copies the rest, so that a row
// does not keep the whole git output alive.
func slim(c *git.Commit) {
	c.Body, c.Notes = "", ""
	for _, s := range []*string{&c.Hash, &c.ShortHash, &c.AuthorName, &c.AuthorEmail, &c.Committer, &c.Subject} {
		*s = strings.Clone(*s)
	}
	for i := range c.Parents {
		c.Parents[i] = strings.Clone(c.Parents[i])
	}
}

func (m *model) reselect() {
	if m.wantHash != "" {
		i := m.find(m.wantHash)
		m.wantHash = ""
		if i >= 0 {
			m.selectCommit(i)
			return
		}
	}
	if m.art != 0 && m.artificial() >= 0 {
		return
	}
	if m.selected < 0 { // start at HEAD, as Git Extensions does
		m.art = 0
		m.selectCommit(max(m.grid().head, 0))
	}
	if len(m.rows) == 0 {
		m.detail, m.files, m.diff = nil, nil, nil
	}
}

func (m *model) find(hash string) int {
	return slices.IndexFunc(m.rows, func(r git.GraphRow) bool { return r.Commit.Hash == hash })
}

func (m *model) commit() *git.Commit {
	if m.selected < 0 || m.selected >= len(m.rows) {
		return nil
	}
	return &m.rows[m.selected].Commit
}

func (m *model) selectCommit(i int) {
	if i < 0 || i >= len(m.rows) || i == m.selected {
		return
	}
	m.selected, m.art = i, 0
	hash := m.rows[i].Commit.Hash
	m.visit(hash)
	m.kids = nil
	for k := i - 1; k >= max(0, i-5000); k-- {
		if slices.Contains(m.rows[k].Commit.Parents, hash) {
			m.kids = append(m.kids, m.rows[k].Commit.Hash)
		}
	}
	if m.detail != nil && m.detail.Hash == hash {
		return // after a refresh: the content of a commit never changes
	}
	m.detail, m.files, m.file, m.diff, m.diffErr, m.contained = nil, nil, 0, nil, nil, nil
	ctx, gen := m.restart()
	all := prefs.AllParents
	go func() {
		d, err := m.git.CommitDetail(ctx, hash)
		starts := []int{0}
		for n := 2; all && err == nil && n <= len(d.Commit.Parents); n++ {
			var more []git.FileChange
			if more, err = m.git.CommitFiles(ctx, hash, n); err == nil {
				starts = append(starts, len(d.Files))
				d.Files = append(d.Files, more...)
			}
		}
		m.post(func() {
			if gen != m.gen {
				return
			}
			if m.diffErr = err; err != nil {
				return
			}
			m.detail, m.files, m.starts = &d.Commit, d.Files, starts
			m.selectFile(0)
		})
		if err != nil {
			return
		}
		if c, err := m.git.ContainedIn(m.ctx, hash); err == nil {
			m.post(func() {
				if m.detail != nil && m.detail.Hash == hash {
					m.contained = &c
				}
			})
		}
	}()
}

// visit remembers a commit for going back.
func (m *model) visit(hash string) {
	if m.visitAt < len(m.visits) && m.visits[m.visitAt] == hash {
		return
	}
	m.visits = append(m.visits[:min(m.visitAt+1, len(m.visits))], hash)
	if len(m.visits) > 200 {
		m.visits = slices.Clone(m.visits[100:])
	}
	m.visitAt = len(m.visits) - 1
}

// selectArt selects the working directory or the index.
func (m *model) selectArt(art int) {
	if m.art == art {
		return
	}
	m.art, m.selected = art, -1
	m.detail, m.files, m.file, m.diff, m.diffErr, m.contained = nil, nil, 0, nil, nil, nil
	m.restart()
	m.loadArt()
}

// loadArt shows the changed files of the selected artificial row.
func (m *model) loadArt() {
	old := ""
	if m.file < len(m.files) {
		old = m.files[m.file].Path
	}
	m.files = m.changes(m.art == artIndex)
	i := slices.IndexFunc(m.files, func(f git.FileChange) bool { return f.Path == old })
	if len(m.files) == 0 {
		m.diff, m.diffErr = nil, nil
		m.restart()
		return
	}
	m.selectFile(max(i, 0))
}

// changed counts the files with changes.
func (m *model) changed() int {
	return len(m.status.Staged) + len(m.status.Unstaged) + len(m.status.Conflicts)
}

func (m *model) selectFile(i int) {
	m.selectFileWith(i, false)
}

func (m *model) selectFileWithReverse(i int, reverse bool) {
	m.diffReverse = reverse
	m.selectFileWith(i, reverse)
}

func (m *model) selectFileWith(i int, reverse bool) {
	if i < 0 || i >= len(m.files) || m.detail == nil && m.art == 0 {
		return
	}
	if i != m.file || m.art == 0 {
		m.diff = nil
	}
	m.file, m.diffErr = i, nil
	ctx, gen := m.restart()
	hash, path, art, opts := "", m.files[i].Path, m.art, diffOptions()
	base, old := "", m.files[i].OldPath
	if art == 0 {
		hash = m.detail.Hash
		for k, at := range m.starts {
			if k > 0 && i >= at {
				base = m.detail.Parents[k]
			}
		}
		// Swap base and hash for reverse diff
		if reverse && base != "" {
			base, hash = hash, base
		}
	}
	go func() {
		var d git.FileDiff
		var err error
		if art != 0 {
			d, err = m.git.WorkingDiffWith(ctx, path, art == artIndex, opts)
		} else if base != "" {
			d, err = m.git.CompareFileDiff(ctx, base, hash, path, old, opts)
		} else {
			d, err = m.git.CommitFileDiffWith(ctx, hash, path, opts)
		}
		doc := newDiffDoc(d)
		doc.src.Raw = "" // only needed to stage parts
		m.post(func() {
			if gen != m.gen {
				return
			}
			if m.diffErr = err; err == nil {
				m.diff = doc
			}
		})
	}()
}

// openCompareFile compares path at rev with the working directory.
func (m *model) openCompareFile(rev, path, target string) {
	m.compareRev = rev
	m.comparePath = path
	m.file = -1 // deselect
	m.diff = nil
	m.diffErr = nil
	ctx, gen := m.restart()
	opts := diffOptions()
	go func() {
		d, err := m.git.CompareFileDiff(ctx, rev, "", path, "", opts)
		doc := newDiffDoc(d)
		doc.src.Raw = ""
		m.post(func() {
			if gen != m.gen {
				return
			}
			if m.diffErr = err; err == nil {
				m.diff = doc
			}
		})
	}()
}

// restart cancels the git command of the previous selection.
func (m *model) restart() (context.Context, int) {
	if m.stopDiff != nil {
		m.stopDiff()
	}
	ctx, stop := context.WithCancel(m.ctx)
	m.stopDiff = stop
	m.gen++
	return ctx, m.gen
}

// ---------- working directory ----------

func (m *model) reloadStatus() {
	m.statusGen++
	gen := m.statusGen
	go func() {
		st, err := m.git.Status(m.ctx)
		m.post(func() {
			if gen != m.statusGen {
				return
			}
			if err != nil {
				m.note = err.Error()
				return
			}
			m.status = st
			if m.art != 0 {
				m.loadArt()
			}
			m.reloadWork()
		})
	}()
}

// changes lists one side of the Commit tab; conflicts come first among the
// unstaged files.
func (m *model) changes(staged bool) []git.FileChange {
	if staged {
		return m.status.Staged
	}
	if len(m.status.Conflicts) == 0 {
		return m.status.Unstaged
	}
	return slices.Concat(m.status.Conflicts, m.status.Unstaged)
}

// reloadWork refreshes the open worktree diff; it closes when the file left
// the list.
func (m *model) reloadWork() {
	if m.workPath == "" {
		return
	}
	if !slices.ContainsFunc(m.changes(m.workSide), func(f git.FileChange) bool { return f.Path == m.workPath }) {
		m.workPath, m.work, m.workErr = "", nil, nil
		m.workGen++
		return
	}
	m.openWork(m.workPath, m.workSide)
}

func (m *model) openWork(path string, staged bool) {
	if path != m.workPath || staged != m.workSide {
		m.work = nil
	}
	m.workPath, m.workSide, m.workErr = path, staged, nil
	m.workGen++
	gen, opts := m.workGen, diffOptions()
	go func() {
		d, err := m.git.WorkingDiffWith(m.ctx, path, staged, opts)
		doc := newDiffDoc(d)
		m.post(func() {
			if gen != m.workGen {
				return
			}
			if m.workErr = err; err == nil {
				m.work = doc
			}
		})
	}()
}

func (m *model) reloadRefs() {
	go func() {
		var r refs
		var errs [6]error
		r.branches, errs[0] = m.git.ListBranches(m.ctx)
		r.tags, errs[1] = m.git.ListTags(m.ctx)
		r.stashes, errs[2] = m.git.ListStashes(m.ctx)
		r.remotes, errs[3] = m.git.ListRemotes(m.ctx)
		r.worktrees, errs[4] = m.git.ListWorktrees(m.ctx)
		if _, err := os.Stat(filepath.Join(m.root, ".gitmodules")); err == nil { // else git would look for nothing
			r.subs, errs[5] = m.git.ListSubmodules(m.ctx)
		}
		name, _ := m.git.GitConfigGet(m.ctx, "", "user.name")
		mail, _ := m.git.GitConfigGet(m.ctx, "", "user.email")
		err := errors.Join(errs[:]...)
		m.post(func() {
			m.committer = name.Value + " <" + mail.Value + ">"
			if m.refs = r; err != nil {
				m.note = err.Error()
			}
		})
	}()
}

// ---------- operations ----------

type opFunc func(ctx context.Context, onLine func(string)) (git.OpResult, error)

// run executes a command that changes the repository, then reloads. then (may
// be nil) runs on success.
func (m *model) run(title string, f opFunc, then func()) {
	if m.op != nil {
		m.note = tr("Another operation is still running")
		return
	}
	ctx, cancel := context.WithCancel(m.ctx)
	op := &operation{id: "gio-" + strconv.FormatInt(time.Now().UnixNano(), 36), title: title, percent: -1, cancel: cancel}
	m.op, m.note = op, ""
	m.busy.Store(true)
	ctx = git.WithOpID(ctx, op.id)
	// The latest lines; git may print thousands.
	var mu sync.Mutex
	var lines []string
	fresh := make(chan struct{}, 1)
	onLine := func(line string) {
		mu.Lock()
		if n := len(lines); n > 0 && git.ParsePercent(line) >= 0 && git.ParsePercent(lines[n-1]) >= 0 {
			lines[n-1] = line // progress of the same step
		} else if lines = append(lines, line); n > 400 {
			lines = slices.Clone(lines[200:])
		}
		mu.Unlock()
		select {
		case fresh <- struct{}{}:
		default:
		}
	}
	done := make(chan struct{})
	go func() {
		for {
			select {
			case <-fresh:
				mu.Lock()
				now := slices.Clone(lines)
				mu.Unlock()
				m.post(func() {
					op.lines, op.line = now, now[len(now)-1]
					if p := git.ParsePercent(op.line); p >= 0 {
						op.percent = p
					}
				})
				time.Sleep(50 * time.Millisecond)
			case <-done:
				return
			}
		}
	}()
	go func() {
		res, err := f(ctx, onLine)
		close(done)
		err = git.AuthHint(err)
		cancelled := ctx.Err() != nil
		cancel()
		m.post(func() {
			m.op, m.lastOp = nil, op.id
			m.busy.Store(false)
			switch {
			case err != nil && cancelled:
				m.note = trf("%s: cancelled", title)
			case err != nil:
				m.onError(title, err)
			case len(res.Conflicts) > 0:
				m.onError(title, errors.New(trf("Stopped by conflicts in:\n%s\n\nResolve them, stage the files, then continue.", strings.Join(res.Conflicts, "\n"))))
			case res.Warning != "":
				m.onError(title, errors.New(res.Warning))
			default:
				m.note = trf("%s: done", title)
				m.onDone(op)
				if then != nil {
					then()
				}
			}
			m.refresh()
		})
	}()
}

// simple adapts a command without progress or conflicts.
func simple(f func(ctx context.Context) error) opFunc {
	return func(ctx context.Context, _ func(string)) (git.OpResult, error) {
		return git.OpResult{Success: true}, f(ctx)
	}
}
