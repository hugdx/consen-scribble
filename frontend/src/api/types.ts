// Mirror of backend/internal/git/types.go — keep in sync (JSON field names).

export interface Ref { name: string; fullName: string; kind: 'head' | 'branch' | 'remote' | 'tag' | 'stash' }

export interface Commit {
  hash: string; shortHash: string; parents: string[]
  authorName: string; authorEmail: string; authorDate: number
  committer: string; commitDate: number
  subject: string; body: string; refs: Ref[]
  unreachable?: boolean; notes?: string; path?: string
}

export interface GraphEdge { fromLane: number; toLane: number; color: number }
export interface GraphRow { commit: Commit; lane: number; color: number; edges: GraphEdge[]; lanes: number }

export interface LogOptions {
  skip: number; limit: number; allRefs: boolean
  revision: string; path: string; search: string
  author: string; committer: string; message: string; regex: boolean
  since: string; until: string
  firstParent: boolean; simplifyByDecoration: boolean
  noMerges: boolean; mergesOnly: boolean
  pickaxe: string; pickaxeRegex: boolean
  order: LogOrder; maxCount: number; branchFilter: string
  rawArgs: string[]
  hideRemotes: boolean; hideTags: boolean; hideStashes: boolean
  reflog: boolean; showNotes: boolean; follow: boolean; followExact: boolean
}
export type LogOrder = '' | 'date' | 'author-date' | 'topo' | 'default'
export interface LogPage { rows: GraphRow[]; hasMore: boolean }

export type FileState =
  | 'modified' | 'added' | 'deleted' | 'renamed' | 'copied'
  | 'untracked' | 'ignored' | 'conflicted' | 'typechange'

export interface FileChange {
  path: string; oldPath: string; state: FileState
  binary: boolean; added: number; deleted: number
}

export type RepoState = 'normal' | 'merging' | 'rebasing' | 'cherry-picking' | 'reverting' | 'applying'

export interface Status {
  branch: string; upstream: string; ahead: number; behind: number
  /** upstream is configured but its remote-tracking ref no longer exists */
  upstreamGone: boolean
  detached: boolean; headHash: string
  staged: FileChange[]; unstaged: FileChange[]; conflicts: FileChange[]
  state: RepoState
  operation: OperationInfo
  bisecting: boolean // BISECT_START exists in this worktree
}

export interface OperationInfo {
  kind: RepoState; step: number; total: number; headName: string; onto: string
  action: string; hash: string; subject: string; arg: string
  stopped: 'conflict' | 'edit' | 'exec' | 'break' | 'patch' | ''; remaining: number
}

export interface RebaseOptions {
  upstream: string; onto: string; root: boolean; autosquash: boolean; autostash: boolean
  ignoreDate: boolean; committerDateIsAuthorDate: boolean; updateRefs: boolean
}
export type TodoAction = 'pick' | 'reword' | 'edit' | 'squash' | 'fixup' | 'drop' | 'exec' | 'break' | 'update-ref'
export interface TodoItem {
  action: TodoAction
  /** commit actions only */
  hash: string
  /** display only */
  subject: string
  /** fixup: '' | '-C' | '-c'; exec: command; update-ref: ref */
  arg: string
}
/** A commit message git asks the user to edit during a rebase. */
export interface MessagePrompt { id: string; action: string; hash: string; message: string; comments: string }

export interface GitFeatures { updateRefs: boolean; fixupAmend: boolean; ort: boolean }

export interface DiffLine { kind: 'context' | 'add' | 'delete' | 'noeol'; oldLine: number; newLine: number; text: string; prefix?: string }
export interface DiffHunk {
  header: string; oldStart: number; oldLines: number
  newStart: number; newLines: number; lines: DiffLine[]
}
export interface FileDiff {
  path: string; oldPath: string; state: FileState
  binary: boolean; hunks: DiffHunk[]; raw: string; combined?: boolean
  /** --submodule=log block: no line numbers; hunk and line staging do not apply. */
  submodule?: boolean
}

export interface DiffOptions {
  ignoreWhitespace: '' | 'all' | 'change' | 'eol'
  context: number
  fullFile: boolean
  treatAsText: boolean
  algorithm: '' | 'myers' | 'minimal' | 'patience' | 'histogram'
  submoduleLog: boolean
  parent: number
}

export interface Signature { status: string; signer: string; key: string; fingerprint: string; trust: string; output: string }
export interface Containment { branches: string[]; remotes: string[]; tags: string[]; nearestTag: string; distance: number }
export interface CommitDetail { commit: Commit; files: FileChange[] }
export interface FlaggedFile { path: string; assumeUnchanged: boolean; skipWorktree: boolean }
export interface CleanOptions { directories: boolean; ignoredToo: boolean; onlyIgnored: boolean; paths: string[] }
export interface TreeEntry { path: string; submodule: boolean }
export interface FileContent { path: string; size: number; binary: boolean; tooLarge: boolean; text: string }
export interface Blob { path: string; exists: boolean; size: number; tooLarge: boolean; base64: string }
export interface DifftoolOptions { base: string; target: string; cached: boolean; path: string; oldPath: string; tool: string }
export interface CommitOptions {
  message: string; amend: boolean; signOff: boolean; resetAuthor: boolean
  author: string; date: string; noVerify: boolean; gpgSign: string
}

export interface Branch {
  name: string; fullName: string; isRemote: boolean; isCurrent: boolean
  hash: string; upstream: string; ahead: number; behind: number
  upstreamGone: boolean
  subject: string; commitDate: number
}
export interface BranchDeleteFailure { name: string; error: string; unmerged: boolean }
export interface DeleteBranchesResult { deleted: string[]; failed: BranchDeleteFailure[] }
/** into "" = HEAD; remote "" = local branches only; protected = Go regexp on the short name. */
export interface ObsoleteOptions { into: string; olderThanDays: number; remote: string; protected: string }
export interface ObsoleteBranch { name: string; remote: boolean; hash: string; date: number; author: string; subject: string }
export interface LargeBlob { hash: string; path: string; size: number; diskSize: number }
export interface LargeFilesResult { blobs: LargeBlob[]; truncated: boolean }
export interface BlobCommit { hash: string; shortHash: string; date: number; subject: string }
export interface TrackingSkip { name: string; reason: string }
export interface TrackingResult { created: string[]; skipped: TrackingSkip[] }
export interface TagVerification { valid: boolean; output: string }
export interface Tag { name: string; hash: string; subject: string }
export type TagKind = 'lightweight' | 'annotated' | 'signed' | 'signedKey'
/** message is required unless kind is lightweight; keyId only for signedKey. ref "" = HEAD. */
export interface TagOptions { name: string; ref: string; kind: TagKind; keyId: string; message: string }
export interface StashOptions { message: string; includeUntracked: boolean; keepIndex: boolean; staged: boolean; paths: string[] }
export interface Stash { index: number; ref: string; hash: string; message: string; date: number }

export interface MergeOptions {
  branch: string; noFF: boolean; squash: boolean; noCommit: boolean
  /** '' = git's default strategy */
  strategy: '' | 'ort' | 'resolve' | 'recursive' | 'octopus' | 'ours' | 'subtree'
  /** --strategy-option=<v>, e.g. 'theirs'; '' = none */
  strategyOption: string
  allowUnrelated: boolean
  /** --log=<n>; 0 = off */
  log: number
  message: string
}
export interface CherryPickOptions { commits: string[]; recordOrigin: boolean; noCommit: boolean; mainline: number }
export interface RevertOptions { commits: string[]; noCommit: boolean; mainline: number }
export type ResetMode = 'soft' | 'mixed' | 'hard' | 'merge' | 'keep'
export interface OpResult { success: boolean; conflicts: string[]; output: string; inProgress: boolean; warning?: string }

export type LocalChangesMode = 'keep' | 'merge' | 'stash' | 'reset'
export interface CheckoutOptions { ref: string; localChanges: LocalChangesMode; popStash: boolean }

export interface Remote { name: string; fetchUrl: string; pushUrl: string; pushUrlSet: boolean; fetchRefspecs: string[] }
export interface RemoteHead { name: string; hash: string }
export interface FetchOptions { remote: string; prune: boolean; tags: boolean; unshallow: boolean }
export interface PullOptions {
  remote: string; url: string; branch: string
  mode: '' | 'merge' | 'rebase' | 'ff-only' | 'fetch'
  autostash: boolean; prune: boolean
}
export interface PushRefspec { local: string; remote: string; force: boolean; delete: boolean }
export interface PushOptions {
  remote: string; branch: string; refspecs: PushRefspec[]; allBranches: boolean; allTags: boolean; tagName: string
  setUpstream: boolean; force: boolean; forceIfIncludes: boolean; tags: boolean; recurseSubmodules: '' | 'check' | 'on-demand'
}
export interface CloneOptions { url: string; directory: string; branch: string; depth: number; recursive: boolean; bare: boolean; sshKey: string }
export interface RecentRepoInfo { path: string; branch: string; missing: boolean }

export interface SettingsSnapshot { values: Record<string, unknown>; exists: boolean; readOnly: boolean; warning: string; path: string }
export interface RepoSettingsSnapshot { root: string; path: string; values: Record<string, unknown>; readOnly: boolean; warning: string }

/** Emitted as "repo:refreshed" after a background fetch. */
export interface BackgroundFetchEvent { root: string; changed: boolean; error: string; at: number }

export interface ProgressEvent { opId: string; line: string; percent: number; done: boolean; error: string }

export interface AppInfo {
  name: string; description: string; version: string; commit: string
  buildDate: string; goVersion: string; platform: string
}

/** A command line the window should act on (backend app_cli.go). root is empty for clone, init and on error. */
export interface CLIRequest {
  command: string; root: string; file: string; url: string; dir: string; error: string
}

export interface AskpassPrompt {
  id: string; kind: 'passphrase' | 'hostkey' | 'generic'; text: string
  keyPath: string; canRemember: boolean; verifiable: boolean
}

export interface WorktreePathInfo { exists: boolean; isDir: boolean; full: string }

export interface BlameLine { hash: string; text: string }
export interface BlameCommit { hash: string; author: string; authorEmail: string; authorTime: number; summary: string; filename: string; previous: string; previousFilename: string }
export interface BlameOptions { ignoreWhitespace: boolean; detectMoves: 0 | 1 | 2 | 3 }
export interface GrepOptions { regex: boolean; ignoreCase: boolean }
export interface GrepHit { path: string; line: number; text: string }
export interface GrepResult { hits: GrepHit[]; truncated: boolean }
export interface Blame {
  path: string; binary: boolean; tooLarge: boolean
  lines: BlameLine[]; commits: Record<string, BlameCommit>
}

export interface PatchCommit { hash: string; author: string; email: string; date: string; subject: string; message: string; files: FileDiff[] }
export interface ApplyPatchOptions { am: boolean; signOff: boolean; threeWay: boolean; ignoreWhitespace: boolean }
export interface BisectStartOptions { bad: string; good: string[]; firstParent: boolean; termBad: string; termGood: string }
export type BisectVerdict = 'good' | 'bad' | 'skip'
export interface BisectInfo {
  active: boolean; termBad: string; termGood: string; firstParent: boolean; start: string
  bad: string; good: string[]; skipped: string[]; current: string
  remaining: number; steps: number // -1 unknown
  firstBad: string; candidates: string[]; log: string
}
export interface ArchiveOptions { revision: string; path: string; format: 'zip' | 'tar' | 'tar.gz'; output: string; prefix: string }
export interface FormatPatchOptions { from: string; to: string; single: boolean; outDir: string; outFile: string; coverLetter: boolean; signOff: boolean }

export type ConflictSideName = 'local' | 'remote' | 'base'
export interface ConflictSide { exists: boolean; hash: string; mode: string }
export interface Conflict { path: string; base: ConflictSide; local: ConflictSide; remote: ConflictSide; submodule: boolean }
export interface ConflictFile { path: string; exists: boolean; binary: boolean; tooLarge: boolean; text: string }
export interface MergeChunk { conflict: boolean; text: string; local: string; base: string; remote: string }
export interface MergeDocument { path: string; supported: boolean; reason: string; chunks: MergeChunk[]; conflicts: number; noBase: boolean; executable: boolean }

export interface RangeDiffEntry {
  oldIndex: number; oldHash: string; status: '=' | '!' | '<' | '>'
  newIndex: number; newHash: string; subject: string; patch: string
}

export interface RepoLocation { root: string; gitDir: string; commonDir: string; superproject: string; linkedWorktree: boolean }
export interface Worktree {
  path: string; head: string; branch: string; detached: boolean; bare: boolean
  main: boolean; current: boolean; locked: boolean; lockReason: string
  prunable: boolean; prunableReason: string
}
export type SubmoduleStatus = 'uninitialized' | 'clean' | 'modified' | 'outofdate' | 'conflict'
export interface Submodule {
  name: string; path: string; fullPath: string; parent: string; url: string; branch: string
  hash: string; status: SubmoduleStatus; dirty: boolean
}
export interface AddSubmoduleOptions { url: string; path: string; branch: string }
export interface UpdateSubmodulesOptions { recursive: boolean; remote: boolean; init: boolean; force: boolean; paths: string[] }
export interface AddWorktreeOptions { path: string; branch: string; newBranch: boolean; startPoint: string; detach: boolean }

export interface ObjectCounts {
  loose: number; looseSize: number; inPack: number; packs: number; packSize: number
  garbage: number; garbageSize: number
}
export interface GcOptions { aggressive: boolean; prune: '' | 'now' | 'never' }
export interface GcResult { before: ObjectCounts; after: ObjectCounts }
export interface IndexLockInfo { path: string; exists: boolean; modified: number; size: number }
export interface LostObjectsResult { objects: LostObject[]; truncated: boolean }
export interface LostObject { hash: string; type: 'commit' | 'tag' | 'blob' | 'tree'; date: number; author: string; subject: string }
export interface ObjectPreview { text: string; truncated: boolean }
export type RecoverKind = 'branch' | 'tag'
export interface ReflogEntry { selector: string; hash: string; shortHash: string; action: string; time: number; subject: string }
export type RepoFileKind = 'gitignore' | 'exclude' | 'gitattributes' | 'mailmap' | 'config'
export interface RepoFile { kind: RepoFileKind; path: string; exists: boolean; content: string }
export interface GitProcess { id: number; pid: number; dir: string; args: string[]; opId: string; started: number }
export interface CommandEntry {
  id: number; seq: number; kind: 'git' | 'script' | 'http'; dir: string; args: string[]; opId: string
  started: number; duration: number; exitCode: number; cancelled: boolean; output: string
}
export interface CommandLogPage { entries: CommandEntry[]; seq: number }

export interface Script {
  id: string; name: string; enabled: boolean; command: string; arguments: string; shell: boolean
  mode: 'progress' | 'background'; event: string; inMenu: boolean; inGrid: boolean; hotkey: string; confirm: boolean
}
export interface ScriptRun { exitCode: number; output: string }
export interface ScriptFinished { name: string; event: string; exitCode: number; output: string; error: string }

export interface AuthorCount { name: string; email: string; commits: number }
export interface LinesOptions { extensions: string[]; ignoreDirs: string[] }
export interface LanguageLines { language: string; files: number; lines: number; testLines: number }
export interface ImpactOptions { bucket: 'week' | 'month'; all: boolean; since: string }
export interface ImpactPoint { /** index into ImpactData.buckets */ bucket: number; commits: number; added: number; deleted: number }
export interface ImpactAuthor { name: string; email: string; commits: number; added: number; deleted: number; points: ImpactPoint[] }
export interface ImpactData { buckets: number[]; authors: ImpactAuthor[]; commits: number; truncated: boolean }
export interface ReleaseLine { hash: string; shortHash: string; author: string; date: number; subject: string; body: string }
export interface ReleaseNotesResult { lines: ReleaseLine[]; truncated: boolean }

export type FlowKind = 'feature' | 'release' | 'hotfix'
export interface FlowConfig { initialized: boolean; master: string; develop: string; feature: string; release: string; hotfix: string; support: string; versionTag: string }
export interface FlowFinishOptions { tagMessage: string; noTag: boolean; keepBranch: boolean }

export interface LfsPattern { pattern: string; source: string; lockable: boolean }
export interface LfsInfo { available: boolean; version: string; installed: boolean; patterns: LfsPattern[] }
export interface LfsLock { id: string; path: string; owner: string; lockedAt: string }
export interface SparseInfo { enabled: boolean; cone: boolean; patterns: string[] }

export type ConfigScope = 'global' | 'local' | 'system'
export interface ConfigEntry { key: string; value: string }
export interface ConfigValue { value: string; set: boolean }
export interface SetupIssue { id: string; severity: 'error' | 'warning' | 'info'; message: string; fix: 'install-git' | 'gitconfig' | '' }

export interface Category { name: string; repos: string[] }
export interface Dashboard { categories: Category[]; pinned: string[] }
export interface DashboardData { dashboard: Dashboard; recent: string[]; infos: RecentRepoInfo[]; warning: string; readOnly: boolean }

export type HostKind = 'github' | 'gitlab' | 'azure' | 'bitbucket' | 'gitea'
export interface HostRepo {
  kind: HostKind; host: string; owner: string; project: string; name: string
  webUrl: string; apiUrl: string; enterprise: boolean
}
export interface HostedRemote { remote: string; url: string; repo: HostRepo; api: boolean }
export interface WebTarget { kind: 'repo' | 'commit' | 'branch' | 'tag' | 'file' | 'pulls' | 'newPullRequest'; ref: string; path: string; line: number; base: string }
export interface DefaultHosted { remote: HostedRemote; found: boolean }

export interface RepoInfo {
  fullName: string; owner: string; name: string; description: string; private: boolean; fork: boolean
  defaultBranch: string; cloneUrl: string; sshUrl: string; htmlUrl: string; stars: number; parent: RepoInfo | null
}
export interface RepoPage { items: RepoInfo[]; total: number; hasMore: boolean }
export interface PullRequest {
  number: number; title: string; state: 'open' | 'closed' | 'merged'; draft: boolean; author: string
  head: string; headRepo: string; base: string; url: string; created: number; updated: number; comments: number
}
export interface PullRequestPage { items: PullRequest[]; hasMore: boolean }
export interface PullComment { author: string; body: string; path: string; line: number; created: number; url: string; review: boolean }
export interface PullRequestInfo extends PullRequest {
  body: string; additions: number; deletions: number; changedFiles: number; commits: number
  commentList: PullComment[]; commentsTruncated: boolean
}
export interface PullRequestInput { baseOwner: string; baseName: string; title: string; body: string; head: string; base: string; draft: boolean }
/** A request that changes something on the server; shown for review, then sent as rebuilt by the backend. */
export interface Outgoing { method: string; url: string; body: string }
export interface PullRequestDetail { info: PullRequestInfo; files: FileDiff[]; diffTruncated: boolean; diffError: string }
export interface ForkResult { repo: RepoInfo; remoteName: string; remoteUrl: string; remoteError: string }
export interface UpstreamPlan { name: string; url: string; parent: string; exists: boolean }

export interface AvatarCacheInfo { dir: string; files: number; bytes: number }
export interface AvatarPrefs { provider: 'off' | 'initials' | 'gravatar' | 'custom'; customUrl: string }
export interface HostServer { kind: 'github' | 'gitlab' | 'gitea'; hosts: string[]; webUrl: string; apiUrl: string }
export interface HostAccount { kind: string; origin: string; user: string; login: string }
export type TokenKind = 'github' | 'gitlab' | 'azure' | 'jenkins'
/** Where a token is kept: the system keyring, memory for this session, or '' when there is none. */
export interface TokenStorage { where: 'keyring' | 'session' | ''; note: string }
export interface AccountInput { kind: TokenKind; url: string; user: string; token: string }
/** What the UI may see of a saved account; the token itself never comes back. */
export interface AccountView {
  kind: TokenKind; origin: string; user: string; login: string; hasToken: boolean; storage: TokenStorage
}
export interface LinkRule { name: string; pattern: string; url: string; enabled: boolean }
/** A piece of a text from the revision-link matcher (Go); url is empty for plain text. */
export interface TextSegment { text: string; url: string }
export interface Integrations {
  avatars: AvatarPrefs; servers: HostServer[]; accounts: HostAccount[]
  revisionLinks: LinkRule[]; buildStatus: { enabled: boolean }
}
export interface TerminalPrefs { shell: string; args: string[] }
export interface TerminalOpen { id: string; shell: string }
/** data is base64. */
export interface TerminalData { id: string; data: string }
export interface TerminalExit { id: string; code: number }
/** lastCheck is unix seconds of the last successful check, 0 = never. */
export interface UpdatePrefs { mode: 'ask' | 'on' | 'off'; lastCheck: number; skipped: string }
/** notChecked: no request was sent. skipped: latest equals the skipped version. */
export interface UpdateResult {
  current: string; latest: string; available: boolean; dev: boolean
  name: string; url: string; notes: string; published: string
  noReleases: boolean; skipped: boolean; notChecked: boolean
}
export interface BuildServerConfig {
  type: '' | 'none' | 'github-actions' | 'gitlab' | 'azure' | 'jenkins'
  remote: string; url: string; project: string; job: string; definitions: string
}
export interface RepoIntegrations { buildServer: BuildServerConfig; revisionLinks: LinkRule[] }
export interface RepoIntegrationsSnapshot { root: string; integrations: RepoIntegrations; readOnly: boolean; warning: string }

export type BuildState = 'success' | 'failure' | 'running' | 'pending' | 'cancelled' | 'skipped' | 'unknown'
/** One run of a pipeline for one commit (hashes are always full, lower-case). started and finished are Unix seconds (0 = unknown), like every other time here. */
export interface Build {
  id: string; name: string; hash: string; state: BuildState; description: string; url: string
  started: number; finished: number
}
/** The combined state of the builds of one commit. */
export interface BuildStatus { state: BuildState; summary: string; url: string; count: number }
/** buildStatuses and buildReport take full lower-case hashes (7-64 hex). statuses is keyed by the requested hash; fetched is Unix seconds of the list the page comes from. */
export interface BuildStatusPage { statuses: Record<string, BuildStatus>; running: boolean; fetched: number }
export interface BuildServerInfo { enabled: boolean; type: string; label: string; error: string }
