package git

import "strings"

// Shared DTOs. These are serialised to the frontend by Wails; the TypeScript
// mirror lives in frontend/src/api/types.ts and MUST be kept in sync.
// Field names: JSON tags are camelCase.

// ---------- History / graph ----------

type Commit struct {
	Hash        string   `json:"hash"`
	ShortHash   string   `json:"shortHash"`
	Parents     []string `json:"parents"`
	AuthorName  string   `json:"authorName"`
	AuthorEmail string   `json:"authorEmail"`
	AuthorDate  int64    `json:"authorDate"` // unix seconds
	Committer   string   `json:"committer"`
	CommitDate  int64    `json:"commitDate"`
	Subject     string   `json:"subject"`
	Body        string   `json:"body"`
	Refs        []Ref    `json:"refs"` // decorations pointing at this commit

	Unreachable bool   `json:"unreachable,omitempty"` // reflog-only commit (no branch, tag, remote or stash reaches it)
	Notes       string `json:"notes,omitempty"`       // git notes text (only with LogOptions.ShowNotes / CommitDetail)
	Path        string `json:"path,omitempty"`        // followed file's path in this commit (LogOptions.Follow)
}

type RefKind string

const (
	RefHead         RefKind = "head"   // HEAD pointer
	RefLocalBranch  RefKind = "branch" // refs/heads/*
	RefRemoteBranch RefKind = "remote" // refs/remotes/*
	RefTag          RefKind = "tag"    // refs/tags/*
	RefStash        RefKind = "stash"
)

type Ref struct {
	Name     string  `json:"name"` // short name, e.g. "main", "origin/main", "v1.0"
	FullName string  `json:"fullName"`
	Kind     RefKind `json:"kind"`
}

// GraphEdge is a line segment drawn in a row's graph column area,
// from lane FromLane at the top of the row to lane ToLane at the bottom.
type GraphEdge struct {
	FromLane int `json:"fromLane"`
	ToLane   int `json:"toLane"`
	Color    int `json:"color"` // palette index
}

// GraphRow is one commit in the log plus how to draw its graph cell.
type GraphRow struct {
	Commit Commit      `json:"commit"`
	Lane   int         `json:"lane"`  // column of the commit dot
	Color  int         `json:"color"` // palette index of the dot
	Edges  []GraphEdge `json:"edges"`
	Lanes  int         `json:"lanes"` // total lanes in use in this row (for width)
}

type LogOptions struct {
	Skip     int    `json:"skip"`
	Limit    int    `json:"limit"`    // 0 = default (500)
	AllRefs  bool   `json:"allRefs"`  // --all (branches, remotes, tags)
	Revision string `json:"revision"` // optional rev/range, overrides AllRefs
	Path     string `json:"path"`     // optional path filter
	Search   string `json:"search"`   // optional --grep / author filter

	Author    string `json:"author"`    // --author=
	Committer string `json:"committer"` // --committer=
	Message   string `json:"message"`   // --grep=
	// Regex: false matches Author/Committer/Message as fixed strings, true as
	// extended regular expressions (always case-insensitive).
	Regex                bool     `json:"regex"`
	Since                string   `json:"since"`                // --since= (git date syntax)
	Until                string   `json:"until"`                // --until=
	FirstParent          bool     `json:"firstParent"`          // --first-parent; Parents truncated to the first
	SimplifyByDecoration bool     `json:"simplifyByDecoration"` // --simplify-by-decoration
	NoMerges             bool     `json:"noMerges"`             // --no-merges
	MergesOnly           bool     `json:"mergesOnly"`           // --merges
	Pickaxe              string   `json:"pickaxe"`              // -S<v>, or -G<v> when PickaxeRegex
	PickaxeRegex         bool     `json:"pickaxeRegex"`
	Order                string   `json:"order"`        // "", "date", "author-date", "topo", "default"
	MaxCount             int      `json:"maxCount"`     // 0 = unlimited; total cap across pages
	BranchFilter         string   `json:"branchFilter"` // with AllRefs: --branches=<v> replaces the ref set
	RawArgs              []string `json:"rawArgs"`      // validated by ValidateLogArgs

	HideRemotes bool `json:"hideRemotes"` // AllRefs without remote branches (labels and commits)
	HideTags    bool `json:"hideTags"`    // AllRefs without tags (labels and commits)
	HideStashes bool `json:"hideStashes"` // no stash entries (labels and commits)
	Reflog      bool `json:"reflog"`      // add --reflog; reflog-only commits are marked Unreachable
	ShowNotes   bool `json:"showNotes"`   // fill Commit.Notes
	Follow      bool `json:"follow"`      // --follow Path (single file, across renames)
	FollowExact bool `json:"followExact"` // with Follow: only exact (100%) renames
}

// Filtered reports whether the query restricts commits in a way that makes
// the graph meaningless (rows are then laid out linearly).
func (o LogOptions) Filtered() bool {
	return strings.TrimSpace(o.Search) != "" || o.Author != "" || o.Committer != "" || o.Message != "" ||
		o.Pickaxe != "" || o.Follow || o.NoMerges || o.MergesOnly || len(o.RawArgs) > 0
}

type LogPage struct {
	Rows    []GraphRow `json:"rows"`
	HasMore bool       `json:"hasMore"`
}

// ---------- Working tree / diff ----------

type FileState string

const (
	StateModified   FileState = "modified"
	StateAdded      FileState = "added"
	StateDeleted    FileState = "deleted"
	StateRenamed    FileState = "renamed"
	StateCopied     FileState = "copied"
	StateUntracked  FileState = "untracked"
	StateIgnored    FileState = "ignored"
	StateConflicted FileState = "conflicted"
	StateTypeChange FileState = "typechange"
)

type FileChange struct {
	Path    string    `json:"path"`    // repo-relative, always '/' separated
	OldPath string    `json:"oldPath"` // for renames/copies
	State   FileState `json:"state"`
	Binary  bool      `json:"binary"`
	Added   int       `json:"added"`   // numstat, -1 if unknown/binary
	Deleted int       `json:"deleted"` // numstat, -1 if unknown/binary
}

type Status struct {
	Branch       string       `json:"branch"`   // "" when detached
	Upstream     string       `json:"upstream"` // e.g. "origin/main"
	Ahead        int          `json:"ahead"`
	Behind       int          `json:"behind"`
	UpstreamGone bool         `json:"upstreamGone"` // upstream configured but its ref no longer exists
	Detached     bool         `json:"detached"`
	HeadHash     string       `json:"headHash"`
	Staged       []FileChange `json:"staged"`
	Unstaged     []FileChange `json:"unstaged"` // includes untracked
	Conflicts    []FileChange `json:"conflicts"`
	State        RepoState    `json:"state"`
	// Operation details the operation in progress (set when State != RepoClean).
	Operation OperationInfo `json:"operation"`
	Bisecting bool          `json:"bisecting"` // BISECT_START exists (this worktree); not a RepoState
}

type RepoState string

const (
	RepoClean      RepoState = "normal"
	RepoMerging    RepoState = "merging"
	RepoRebasing   RepoState = "rebasing"
	RepoCherryPick RepoState = "cherry-picking"
	RepoReverting  RepoState = "reverting"
	RepoApplying   RepoState = "applying" // git am stopped (rebase-apply/applying exists)
)

type DiffLineKind string

const (
	LineContext DiffLineKind = "context"
	LineAdd     DiffLineKind = "add"
	LineDelete  DiffLineKind = "delete"
	LineNoEOL   DiffLineKind = "noeol" // "\ No newline at end of file"
)

type DiffLine struct {
	Kind    DiffLineKind `json:"kind"`
	OldLine int          `json:"oldLine"`          // 0 if not applicable
	NewLine int          `json:"newLine"`          // 0 if not applicable
	Text    string       `json:"text"`             // without the leading +/-/space, CR stripped
	Prefix  string       `json:"prefix,omitempty"` // combined diffs: one +/-/space column per parent
}

type DiffHunk struct {
	Header   string     `json:"header"` // full "@@ -a,b +c,d @@ ctx" line
	OldStart int        `json:"oldStart"`
	OldLines int        `json:"oldLines"`
	NewStart int        `json:"newStart"`
	NewLines int        `json:"newLines"`
	Lines    []DiffLine `json:"lines"`
}

type FileDiff struct {
	Path     string     `json:"path"`
	OldPath  string     `json:"oldPath"`
	State    FileState  `json:"state"`
	Binary   bool       `json:"binary"`
	Hunks    []DiffHunk `json:"hunks"`
	Raw      string     `json:"raw"`                // the raw unified patch for this file
	Combined bool       `json:"combined,omitempty"` // "diff --cc" output of a merge commit
	// Submodule marks a --submodule=log block: one hunk per "Submodule ..." line,
	// no line numbers; it cannot be staged by hunk or line.
	Submodule bool `json:"submodule,omitempty"`
}

// PatchCommit is one message of a patch file (or the whole of a plain diff).
type PatchCommit struct {
	Hash    string     `json:"hash"`   // from the "From <hash> Mon Sep 17 …" line; "" for plain diffs
	Author  string     `json:"author"` // decoded name
	Email   string     `json:"email"`
	Date    string     `json:"date"`    // Date header as written
	Subject string     `json:"subject"` // leading [PATCH …] groups removed
	Message string     `json:"message"` // body before '---' (without the subject), trimmed
	Files   []FileDiff `json:"files"`   // never nil
}

type CommitDetail struct {
	Commit Commit       `json:"commit"`
	Files  []FileChange `json:"files"` // vs first parent (or empty tree for root)
}

type CommitOptions struct {
	Message     string `json:"message"`
	Amend       bool   `json:"amend"`
	SignOff     bool   `json:"signOff"`
	ResetAuthor bool   `json:"resetAuthor"` // --reset-author (requires Amend)
	Author      string `json:"author"`      // "" or "Name <email>" -> --author=<v>
	Date        string `json:"date"`        // "" or any git date -> --date=<v> (author date)
	NoVerify    bool   `json:"noVerify"`    // --no-verify
	GPGSign     string `json:"gpgSign"`     // "" = git config; "default" = --gpg-sign; other = --gpg-sign=<keyID>
}

// ---------- Branches / merge / rebase / stash ----------

type Branch struct {
	Name         string `json:"name"` // short name
	FullName     string `json:"fullName"`
	IsRemote     bool   `json:"isRemote"`
	IsCurrent    bool   `json:"isCurrent"`
	Hash         string `json:"hash"`
	Upstream     string `json:"upstream"`
	Ahead        int    `json:"ahead"`
	Behind       int    `json:"behind"`
	UpstreamGone bool   `json:"upstreamGone"` // %(upstream:track) == "[gone]"
	Subject      string `json:"subject"`
	CommitDate   int64  `json:"commitDate"`
}

type Tag struct {
	Name    string `json:"name"`
	Hash    string `json:"hash"` // peeled commit hash
	Subject string `json:"subject"`
}

type Stash struct {
	Index   int    `json:"index"` // stash@{Index}
	Ref     string `json:"ref"`
	Hash    string `json:"hash"`
	Message string `json:"message"`
	Date    int64  `json:"date"`
}

// StashOptions mirrors Git Extensions' Stash changes dialog.
type StashOptions struct {
	Message          string   `json:"message"`
	IncludeUntracked bool     `json:"includeUntracked"` // -u
	KeepIndex        bool     `json:"keepIndex"`        // --keep-index
	Staged           bool     `json:"staged"`           // --staged (git 2.35+)
	Paths            []string `json:"paths"`            // only these paths
}

// MergeOptions mirrors Git Extensions' Merge branches dialog.
type MergeOptions struct {
	Branch         string `json:"branch"`
	NoFF           bool   `json:"noFF"`           // --no-ff: always create a merge commit
	Squash         bool   `json:"squash"`         // --squash
	NoCommit       bool   `json:"noCommit"`       // --no-commit: stop before committing
	Strategy       string `json:"strategy"`       // --strategy=<s> ("" = git's default)
	StrategyOption string `json:"strategyOption"` // --strategy-option=<v>, e.g. "theirs"
	AllowUnrelated bool   `json:"allowUnrelated"` // --allow-unrelated-histories
	Log            int    `json:"log"`            // --log=<n> (0 = off)
	Message        string `json:"message"`        // "" = git's default message
}

// CherryPickOptions configures a cherry-pick of one or more commits.
type CherryPickOptions struct {
	Commits      []string `json:"commits"`      // applied in this order
	RecordOrigin bool     `json:"recordOrigin"` // -x
	NoCommit     bool     `json:"noCommit"`     // -n
	Mainline     int      `json:"mainline"`     // 0 = none, n >= 1 -> --mainline=<n>
}

// RevertOptions configures a revert of one or more commits.
type RevertOptions struct {
	Commits  []string `json:"commits"`
	NoCommit bool     `json:"noCommit"`
	Mainline int      `json:"mainline"`
}

// OpResult is returned by operations that may stop with conflicts.
type OpResult struct {
	Success   bool     `json:"success"`
	Conflicts []string `json:"conflicts"` // paths with conflicts, if stopped
	Output    string   `json:"output"`
	// InProgress is true when an operation is still in progress after the call.
	InProgress bool `json:"inProgress"`
	// Warning is set when the operation itself succeeded but a follow-up step
	// failed without conflicts (checkout: the stash could not be re-applied and
	// is kept). Shown as an error; the dialog that started it can close.
	Warning string `json:"warning,omitempty"`
}

// CheckoutOptions controls CheckoutWith. LocalChanges is "keep" (default, git's
// own behaviour), "merge", "stash" or "reset" (discard local changes).
type CheckoutOptions struct {
	Ref          string `json:"ref"`
	LocalChanges string `json:"localChanges"`
	PopStash     bool   `json:"popStash"` // stash only: apply the stash again after switching
}

// OperationInfo describes the merge / rebase / cherry-pick / revert / am in progress.
type OperationInfo struct {
	Kind      RepoState `json:"kind"`      // RepoClean when nothing is in progress
	Step      int       `json:"step"`      // rebase: rebase-merge/msgnum (rebase-apply/next); am: rebase-apply/next; 0 unknown
	Total     int       `json:"total"`     // rebase: rebase-merge/end (rebase-apply/last); am: rebase-apply/last
	HeadName  string    `json:"headName"`  // rebase: short branch from head-name; "" when detached
	Onto      string    `json:"onto"`      // rebase: full hash from onto
	Action    string    `json:"action"`    // rebase: last done command word; "apply" for am; "pick" / "revert" / "merge" otherwise
	Hash      string    `json:"hash"`      // that command's commit / CHERRY_PICK_HEAD / REVERT_HEAD / first MERGE_HEAD; "" if none
	Subject   string    `json:"subject"`   // subject of Hash ("" if none)
	Arg       string    `json:"arg"`       // exec command / update-ref ref / fixup flag
	Stopped   string    `json:"stopped"`   // "conflict" | "edit" | "exec" | "break" | "patch" | ""
	Remaining int       `json:"remaining"` // non-comment lines left in the rebase / sequencer todo
}

// ApplyPatchOptions are the options of ApplyPatches.
type ApplyPatchOptions struct {
	Am               bool `json:"am"`      // git am (one commit per patch); false = git apply
	SignOff          bool `json:"signOff"` // am only
	ThreeWay         bool `json:"threeWay"`
	IgnoreWhitespace bool `json:"ignoreWhitespace"`
}

// FormatPatchOptions are the options of FormatPatch.
type FormatPatchOptions struct {
	From        string `json:"from"`        // oldest commit included; "" = from the root; must be "" with Single
	To          string `json:"to"`          // newest commit; required
	Single      bool   `json:"single"`      // only To (-1)
	OutDir      string `json:"outDir"`      // one file per commit in this folder (created if missing)
	OutFile     string `json:"outFile"`     // all patches in this one file
	CoverLetter bool   `json:"coverLetter"` // --cover-letter
	SignOff     bool   `json:"signOff"`     // --signoff
}

// ---------- Remotes ----------

type Remote struct {
	Name     string `json:"name"`
	FetchURL string `json:"fetchUrl"`
	PushURL  string `json:"pushUrl"`
	// PushURLSet is true when remote.<name>.pushurl is configured.
	PushURLSet bool `json:"pushUrlSet"`
	// FetchRefspecs are the remote.<name>.fetch values in config order; never nil.
	FetchRefspecs []string `json:"fetchRefspecs"`
}

// RemoteHead is a branch on a remote as listed by ls-remote.
type RemoteHead struct {
	Name string `json:"name"` // branch name without refs/heads/
	Hash string `json:"hash"`
}

type FetchOptions struct {
	Remote string `json:"remote"` // "" = all remotes
	Prune  bool   `json:"prune"`
	Tags   bool   `json:"tags"`
	// Unshallow adds --unshallow (convert a shallow clone to a full one).
	Unshallow bool `json:"unshallow"`
}

type PullOptions struct {
	Remote    string `json:"remote"`    // remote name; "" = git's default
	URL       string `json:"url"`       // pull from this URL instead of a remote
	Branch    string `json:"branch"`    // remote branch; "" = upstream / git's default
	Mode      string `json:"mode"`      // "" | "merge" | "rebase" | "ff-only" | "fetch"
	Autostash bool   `json:"autostash"` // --autostash (not in fetch mode)
	Prune     bool   `json:"prune"`     // --prune
}

// PushRefspec is one <src>:<dst> pair of a push.
type PushRefspec struct {
	Local  string `json:"local"`  // branch, tag, commit or HEAD; ignored when Delete
	Remote string `json:"remote"` // remote branch name or full ref; "" = same as Local
	Force  bool   `json:"force"`  // --force-with-lease=<dst>
	Delete bool   `json:"delete"` // delete <dst> on the remote
}

// PushOptions selects what to push; at most one of Branch, Refspecs,
// AllBranches, AllTags and TagName may be set.
type PushOptions struct {
	Remote            string        `json:"remote"` // remote name or URL; "" = upstream remote / origin
	Branch            string        `json:"branch"` // one local branch
	Refspecs          []PushRefspec `json:"refspecs"`
	AllBranches       bool          `json:"allBranches"` // --all
	AllTags           bool          `json:"allTags"`     // only tags: --tags
	TagName           string        `json:"tagName"`     // refs/tags/<name>
	SetUpstream       bool          `json:"setUpstream"`
	Force             bool          `json:"force"`             // --force-with-lease (every ref)
	ForceIfIncludes   bool          `json:"forceIfIncludes"`   // --force-if-includes
	Tags              bool          `json:"tags"`              // also push all tags with the branch / refspecs
	RecurseSubmodules string        `json:"recurseSubmodules"` // "" | "check" | "on-demand"
}

// TagKind selects what `git tag` makes.
type TagKind string

const (
	TagLightweight TagKind = "lightweight" // a plain ref, no message
	TagAnnotated   TagKind = "annotated"   // -a
	TagSigned      TagKind = "signed"      // -s: the default GPG key
	TagSignedKey   TagKind = "signedKey"   // -u <KeyID>
)

type TagOptions struct {
	Name    string  `json:"name"`
	Ref     string  `json:"ref"` // commit to tag; "" = HEAD
	Kind    TagKind `json:"kind"`
	KeyID   string  `json:"keyId"`   // TagSignedKey only
	Message string  `json:"message"` // required unless lightweight
}

type CloneOptions struct {
	URL       string `json:"url"`
	Directory string `json:"directory"` // destination path (OS-native)
	Branch    string `json:"branch"`
	Depth     int    `json:"depth"`
	Recursive bool   `json:"recursive"`
	Bare      bool   `json:"bare"` // --bare: no working directory
	// SSHKey is an optional private key file for SSH URLs. It is used for the
	// clone and saved as core.sshCommand in the new repository, so later
	// fetch/pull/push use the same key.
	SSHKey string `json:"sshKey"`
}

// ProgressEvent is emitted on the Wails event "git:progress" during long ops.
type ProgressEvent struct {
	OpID    string `json:"opId"`
	Line    string `json:"line"`
	Percent int    `json:"percent"` // -1 if unknown
	Done    bool   `json:"done"`
	Error   string `json:"error"`
}

// ---------- File tree ----------

// TreeEntry is one file (blob) or submodule (commit) in a revision's tree.
// Directories are implied by the '/'-separated paths.
type TreeEntry struct {
	Path      string `json:"path"`
	Submodule bool   `json:"submodule"`
}

// FileContent is a file's content at a revision.
type FileContent struct {
	Path     string `json:"path"`
	Size     int64  `json:"size"`
	Binary   bool   `json:"binary"`
	TooLarge bool   `json:"tooLarge"` // Text is empty when the file exceeds the size cap
	Text     string `json:"text"`
}

// FlaggedFile is a tracked file whose index entry carries the assume-unchanged
// and/or skip-worktree flag.
type FlaggedFile struct {
	Path            string `json:"path"`
	AssumeUnchanged bool   `json:"assumeUnchanged"`
	SkipWorktree    bool   `json:"skipWorktree"`
}

// CleanOptions mirrors `git clean` (preview with -n, delete with -f).
type CleanOptions struct {
	Directories bool     `json:"directories"` // -d
	IgnoredToo  bool     `json:"ignoredToo"`  // -x
	OnlyIgnored bool     `json:"onlyIgnored"` // -X
	Paths       []string `json:"paths"`       // preview: optional scope; Clean: required, exactly what to delete
}

// RangeDiffEntry is one line of `git range-diff`.
type RangeDiffEntry struct {
	OldIndex int    `json:"oldIndex"` // 0 when the commit exists only on the b side
	OldHash  string `json:"oldHash"`  // "" when absent
	Status   string `json:"status"`   // "=" same, "!" changed, "<" only in a, ">" only in b
	NewIndex int    `json:"newIndex"`
	NewHash  string `json:"newHash"`
	Subject  string `json:"subject"`
	Patch    string `json:"patch"` // the indented interdiff of "!" entries, 4-space indent removed
}

// Blob describes one side of a file for image/binary previews.
type Blob struct {
	Path     string `json:"path"`
	Exists   bool   `json:"exists"`
	Size     int64  `json:"size"`
	TooLarge bool   `json:"tooLarge"` // > MaxBlobData: no data
	Base64   string `json:"base64"`   // only when withData
}

// DifftoolOptions selects what an external diff tool opens.
type DifftoolOptions struct {
	Base    string `json:"base"`    // "" with Target "" = index vs working tree
	Target  string `json:"target"`  // "" = working tree
	Cached  bool   `json:"cached"`  // --cached (staged changes vs HEAD); Base/Target ignored
	Path    string `json:"path"`    // "" = whole diff with --dir-diff
	OldPath string `json:"oldPath"` // added as a second pathspec for renames
	Tool    string `json:"tool"`    // "" = --gui (configured default)
}

// Signature is the GPG verification result of a commit (`%G?` and friends).
type Signature struct {
	Status      string `json:"status"`      // %G?: G B U X Y R E N
	Signer      string `json:"signer"`      // %GS
	Key         string `json:"key"`         // %GK
	Fingerprint string `json:"fingerprint"` // %GF
	Trust       string `json:"trust"`       // %GT ("undefined" when unsigned)
	Output      string `json:"output"`      // %GG, trailing newlines trimmed
}

// Containment lists the refs that contain a commit and its nearest tag.
type Containment struct {
	Branches   []string `json:"branches"` // local short names
	Remotes    []string `json:"remotes"`  // e.g. origin/main, */HEAD skipped
	Tags       []string `json:"tags"`
	NearestTag string   `json:"nearestTag"` // describe --tags --long; "" when none
	Distance   int      `json:"distance"`   // commits since NearestTag
}

// GrepOptions tunes GrepFiles.
type GrepOptions struct {
	Regex      bool `json:"regex"`
	IgnoreCase bool `json:"ignoreCase"`
}

// GrepHit is one matching line.
type GrepHit struct {
	Path string `json:"path"`
	Line int    `json:"line"`
	Text string `json:"text"`
}

// GrepResult is the outcome of GrepFiles; Truncated means more hits exist.
type GrepResult struct {
	Hits      []GrepHit `json:"hits"`
	Truncated bool      `json:"truncated"`
}

// RebaseOptions are the options of a rebase.
type RebaseOptions struct {
	Upstream                  string `json:"upstream"` // rebase onto / exclusive start of a range; "" only with Root
	Onto                      string `json:"onto"`     // --onto=<v>
	Root                      bool   `json:"root"`     // --root
	Autosquash                bool   `json:"autosquash"`
	Autostash                 bool   `json:"autostash"`
	IgnoreDate                bool   `json:"ignoreDate"`                // --ignore-date
	CommitterDateIsAuthorDate bool   `json:"committerDateIsAuthorDate"` // --committer-date-is-author-date
	UpdateRefs                bool   `json:"updateRefs"`                // --update-refs (git >= 2.38)
}

// TodoItem is one line of an interactive rebase todo list.
type TodoItem struct {
	Action  string `json:"action"`  // pick reword edit squash fixup drop exec break update-ref
	Hash    string `json:"hash"`    // commit actions only
	Subject string `json:"subject"` // display only, never written
	Arg     string `json:"arg"`     // fixup: "" | "-C" | "-c"; exec: command; update-ref: ref
}

// BranchDeleteFailure is one branch DeleteBranches could not delete.
type BranchDeleteFailure struct {
	Name     string `json:"name"`
	Error    string `json:"error"`
	Unmerged bool   `json:"unmerged"` // git said "not fully merged"; force delete would work
}

type DeleteBranchesResult struct {
	Deleted []string              `json:"deleted"` // never nil
	Failed  []BranchDeleteFailure `json:"failed"`  // never nil
}

type TagVerification struct {
	Valid  bool   `json:"valid"`
	Output string `json:"output"` // stdout + stderr, trimmed
}

type BisectStartOptions struct {
	Bad         string   `json:"bad"`         // "" = mark later
	Good        []string `json:"good"`        // needs Bad
	FirstParent bool     `json:"firstParent"` // --first-parent
	TermBad     string   `json:"termBad"`     // "" = bad
	TermGood    string   `json:"termGood"`    // "" = good
}

// BisectInfo is the state of a bisect session in this worktree.
type BisectInfo struct {
	Active      bool     `json:"active"`
	TermBad     string   `json:"termBad"`     // BISECT_TERMS line 1, default "bad"
	TermGood    string   `json:"termGood"`    // line 2, default "good"
	FirstParent bool     `json:"firstParent"` // BISECT_FIRST_PARENT exists
	Start       string   `json:"start"`       // BISECT_START: where reset returns
	Bad         string   `json:"bad"`         // full hash of refs/bisect/<termBad>; ""
	Good        []string `json:"good"`        // refs/bisect/<termGood>-*; never nil
	Skipped     []string `json:"skipped"`     // refs/bisect/skip-*; never nil
	Current     string   `json:"current"`     // HEAD full hash
	Remaining   int      `json:"remaining"`   // bisect_nr; -1 unknown
	Steps       int      `json:"steps"`       // bisect_steps; -1 unknown
	FirstBad    string   `json:"firstBad"`
	Candidates  []string `json:"candidates"` // only skipped commits left; never nil
	Log         string   `json:"log"`        // BISECT_LOG
}
