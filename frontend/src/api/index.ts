// Typed wrappers over the Go bindings (methods on the Go `App` struct).
// Wails v3 calls them by name, `main.App.<Method>`, through Call.ByName; each
// returns a Promise that rejects with the Go error message string.
import { Application, Call, Clipboard, Events, Window } from '@wailsio/runtime'
import type * as T from './types'
export type * from './types'

function call<R>(method: string, ...args: unknown[]): Promise<R> {
  // A Go error arrives as a RuntimeError whose message is err.Error(); callers expect the plain text.
  return Call.ByName('main.App.' + method, ...args).catch((e: unknown) => {
    throw e instanceof Error ? e.message : e
  }) as Promise<R>
}

/** Normalise a rejected binding call to a readable string. */
export function errorMessage(e: unknown): string {
  if (typeof e === 'string') return e
  if (e instanceof Error) return e.message
  return JSON.stringify(e)
}

export const DEFAULT_DIFF_OPTIONS: T.DiffOptions = {
  ignoreWhitespace: '', context: 0, fullFile: false, treatAsText: false, algorithm: '', submoduleLog: false, parent: 0,
}

/** Empty values for the optional LogOptions filter fields. */
export const EMPTY_LOG_FILTERS = {
  author: '', committer: '', message: '', regex: false, since: '', until: '',
  firstParent: false, simplifyByDecoration: false, noMerges: false, mergesOnly: false,
  pickaxe: '', pickaxeRegex: false, order: '' as T.LogOrder, maxCount: 0, branchFilter: '',
  rawArgs: [] as string[],
  hideRemotes: false, hideTags: false, hideStashes: false,
  reflog: false, showNotes: false, follow: false, followExact: false,
}

/** Empty values for RebaseOptions. */
export const EMPTY_REBASE: T.RebaseOptions = {
  upstream: '', onto: '', root: false, autosquash: false, autostash: false,
  ignoreDate: false, committerDateIsAuthorDate: false, updateRefs: false,
}

export const api = {
  // repository (app.go)
  appInfo: () => call<T.AppInfo>('GetAppInfo'),
  /** Pending command-line requests, oldest first; waits for startup to finish. Never null. */
  takeCliRequests: () => call<T.CLIRequest[]>('TakeCLIRequests'),
  gitVersion: () => call<string>('GitVersion'),
  gitFeatures: () => call<T.GitFeatures>('GitFeatures'),
  // git config scopes and setup check (app_gitconfig.go); scope '' = effective (get/list only)
  gitConfigGet: (scope: T.ConfigScope | '', key: string) => call<T.ConfigValue>('GitConfigGet', scope, key),
  gitConfigSet: (scope: T.ConfigScope, key: string, value: string) => call<void>('GitConfigSet', scope, key, value),
  gitConfigUnset: (scope: T.ConfigScope, key: string) => call<void>('GitConfigUnset', scope, key),
  gitConfigList: (scope: T.ConfigScope | '') => call<T.ConfigEntry[]>('GitConfigList', scope),
  checkSetup: () => call<T.SetupIssue[]>('CheckSetup'),
  openRepository: (path: string) => call<string>('OpenRepository', path),
  initRepository: (path: string, bare: boolean) => call<string>('InitRepository', path, bare),
  currentRepository: () => call<string>('CurrentRepository'),
  closeRepository: () => call<void>('CloseRepository'),
  pickDirectory: (title: string) => call<string>('PickDirectory', title),
  recentRepositories: () => call<string[]>('RecentRepositories'),
  recentRepositoryInfos: () => call<T.RecentRepoInfo[]>('RecentRepositoryInfos'),
  removeRecentRepository: (path: string) => call<void>('RemoveRecentRepository', path),
  dashboardData: () => call<T.DashboardData>('DashboardData'),
  saveDashboard: (d: T.Dashboard) => call<void>('SaveDashboard', d),
  pickFile: (title: string, dir: string) => call<string>('PickFile', title, dir),
  homeDir: () => call<string>('HomeDir'),

  // settings (app_settings.go)
  loadSettings: () => call<T.SettingsSnapshot>('LoadSettings'),
  saveSettings: (values: Record<string, unknown>) => call<void>('SaveSettings', values),
  loadRepoSettings: () => call<T.RepoSettingsSnapshot>('LoadRepoSettings'),
  saveRepoSettings: (root: string, values: Record<string, unknown>) => call<void>('SaveRepoSettings', root, values),

  // integrations (app_integrations.go)
  getIntegrations: () => call<T.Integrations>('GetIntegrations'),
  saveIntegrations: (i: T.Integrations) => call<void>('SaveIntegrations', i),
  avatarCacheInfo: () => call<T.AvatarCacheInfo>('AvatarCacheInfo'),
  clearAvatarCache: () => call<void>('ClearAvatarCache'),
  // platform settings (app_platform.go)
  getTerminalSettings: () => call<T.TerminalPrefs>('GetTerminalSettings'),
  saveTerminalSettings: (t: T.TerminalPrefs) => call<void>('SaveTerminalSettings', t),
  terminalStart: (root: string, cols: number, rows: number) => call<T.TerminalOpen>('TerminalStart', root, cols, rows),
  terminalInput: (id: string, dataB64: string) => call<void>('TerminalInput', id, dataB64),
  terminalResize: (id: string, cols: number, rows: number) => call<void>('TerminalResize', id, cols, rows),
  terminalAck: (id: string, n: number) => call<void>('TerminalAck', id, n),
  terminalClose: (id: string) => call<void>('TerminalClose', id),
  terminalCloseAll: () => call<void>('TerminalCloseAll'),
  terminalDefaultShell: () => call<string>('TerminalDefaultShell'),
  // The Wails runtime clipboard: navigator.clipboard is not available in every web view (WebKitGTK is no secure context).
  clipboardGetText: async (): Promise<string> => {
    try {
      return await Clipboard.Text()
    } catch (e) {
      if (navigator.clipboard?.readText) return navigator.clipboard.readText()
      throw e
    }
  },
  clipboardSetText: async (text: string): Promise<void> => {
    try {
      await Clipboard.SetText(text)
    } catch (e) {
      if (navigator.clipboard?.writeText) return navigator.clipboard.writeText(text)
      throw e
    }
  },
  getUpdateSettings: () => call<T.UpdatePrefs>('GetUpdateSettings'),
  setUpdateMode: (mode: 'ask' | 'on' | 'off') => call<void>('SetUpdateMode', mode),
  skipUpdateVersion: (v: string) => call<void>('SkipUpdateVersion', v),
  checkForUpdates: (opId: string, manual: boolean) => call<T.UpdateResult>('CheckForUpdates', opId, manual),
  getRepoIntegrations: () => call<T.RepoIntegrationsSnapshot>('GetRepoIntegrations'),
  saveRepoIntegrations: (root: string, ri: T.RepoIntegrations) => call<void>('SaveRepoIntegrations', root, ri),

  // revision links (app_revlinks.go)
  revisionLinks: (text: string) => call<T.TextSegment[]>('RevisionLinks', text),
  testRevisionLinks: (rules: T.LinkRule[], text: string) => call<T.TextSegment[]>('TestRevisionLinks', rules, text),

  // hosting tokens (app_tokens.go)
  hostAccounts: () => call<T.AccountView[]>('HostAccounts'),
  setHostToken: (opId: string, input: T.AccountInput) => call<T.AccountView>('SetHostToken', opId, input),
  removeHostToken: (kind: T.TokenKind, origin: string) => call<string>('RemoveHostToken', kind, origin),
  retryKeyring: () => call<void>('RetryKeyring'),

  // build status (app_buildserver.go)
  buildServerInfo: () => call<T.BuildServerInfo>('BuildServerInfo'),
  buildStatuses: (root: string, hashes: string[], force: boolean) => call<T.BuildStatusPage>('BuildStatuses', root, hashes, force),
  buildReport: (opId: string, root: string, hash: string) => call<T.Build[]>('BuildReport', opId, root, hash),

  setWindowBackground: (dark: boolean) => call<void>('SetWindowBackground', dark),

  // scripts (app_scripts.go)
  getScripts: () => call<T.Script[]>('GetScripts'),
  saveScripts: (list: T.Script[]) => call<void>('SaveScripts', list),
  runScript: (opId: string, id: string, hashes: string[], input: string) => call<T.ScriptRun>('RunScript', opId, id, hashes, input),
  startScript: (id: string, hashes: string[], input: string) => call<void>('StartScript', id, hashes, input),

  // history (app_history.go)
  getLog: (opts: T.LogOptions) => call<T.LogPage>('GetLog', opts),
  getUserEmail: () => call<string>('GetUserEmail'),
  getCommitDetail: (hash: string) => call<T.CommitDetail>('GetCommitDetail', hash),
  getCommitFileDiff: (hash: string, path: string, opts: T.DiffOptions = DEFAULT_DIFF_OPTIONS) => call<T.FileDiff>('GetCommitFileDiff', hash, path, opts),
  getSignature: (hash: string) => call<T.Signature>('GetSignature', hash),
  getNotes: (hash: string) => call<string>('GetNotes', hash),
  setNote: (hash: string, text: string) => call<void>('SetNote', hash, text),
  removeNote: (hash: string) => call<void>('RemoveNote', hash),
  containedIn: (hash: string) => call<T.Containment>('ContainedIn', hash),
  getCommitFiles: (hash: string, parent: number) => call<T.FileChange[]>('GetCommitFiles', hash, parent),
  compareFiles: (base: string, target: string) => call<T.FileChange[]>('CompareFiles', base, target),
  compareFileDiff: (base: string, target: string, path: string, oldPath: string, opts: T.DiffOptions = DEFAULT_DIFF_OPTIONS) => call<T.FileDiff>('CompareFileDiff', base, target, path, oldPath, opts),
  mergeBase: (a: string, b: string) => call<string>('MergeBase', a, b),
  rangeDiff: (a: string, b: string) => call<T.RangeDiffEntry[]>('RangeDiff', a, b),
  getTree: (rev: string) => call<T.TreeEntry[]>('GetTree', rev),
  getBlob: (rev: string, path: string, withData: boolean) => call<T.Blob>('GetBlob', rev, path, withData),
  listDifftools: () => call<string[]>('ListDifftools'),
  runDifftool: (opts: T.DifftoolOptions) => call<void>('RunDifftool', opts),
  getFileContent: (rev: string, path: string) => call<T.FileContent>('GetFileContent', rev, path),

  // file tree context menu (app_filetree.go)
  worktreePathInfo: (path: string) => call<T.WorktreePathInfo>('GetWorktreePathInfo', path),
  getBlame: (rev: string, path: string, opts: T.BlameOptions = { ignoreWhitespace: false, detectMoves: 0 }) => call<T.Blame>('GetBlame', rev, path, opts),
  grepFiles: (rev: string, pattern: string, opts: T.GrepOptions) => call<T.GrepResult>('GrepFiles', rev, pattern, opts),
  resetPathToRevision: (rev: string, path: string) => call<void>('ResetPathToRevision', rev, path),
  saveRevisionFileAs: (rev: string, path: string) => call<string>('SaveRevisionFileAs', rev, path),
  openRevisionFile: (rev: string, path: string) => call<void>('OpenRevisionFile', rev, path),
  showInFolder: (path: string) => call<void>('ShowInFolder', path),
  pickSaveFile: (title: string, defaultName: string, filterName: string, pattern: string) =>
    call<string>('PickSaveFile', title, defaultName, filterName, pattern),
  archive: (opts: T.ArchiveOptions) => call<void>('Archive', opts),

  // patches (app_patch.go)
  applyPatches: (paths: string[], opts: T.ApplyPatchOptions) => call<T.OpResult>('ApplyPatches', paths, opts),
  formatPatch: (opId: string, opts: T.FormatPatchOptions) => call<string[]>('FormatPatch', opId, opts),
  listPatchFiles: (dir: string) => call<string[]>('ListPatchFiles', dir),
  parsePatchFile: (path: string) => call<T.PatchCommit[]>('ParsePatchFile', path),
  amCurrentPatch: () => call<T.PatchCommit[]>('AmCurrentPatch'),
  pickFiles: (title: string, filterName: string, pattern: string) =>
    call<string[]>('PickFiles', title, filterName, pattern),

  // bisect (app_bisect.go)
  bisectStart: (opts: T.BisectStartOptions) => call<string>('BisectStart', opts),
  bisectMark: (rev: string, verdict: T.BisectVerdict) => call<string>('BisectMark', rev, verdict),
  bisectRun: (opId: string, script: string, args: string[]) => call<string>('BisectRun', opId, script, args),
  bisectReset: () => call<void>('BisectReset'),
  bisectState: () => call<T.BisectInfo>('BisectState'),

  // merge conflicts (app_conflicts.go)
  listConflicts: () => call<T.Conflict[]>('ListConflicts'),
  resolveCommit: (rev: string) => call<string>('ResolveCommit', rev),
  checkoutRemoteBranch: (ref: string, local: string, mode: 'create' | 'reset' | 'detach') => call<void>('CheckoutRemoteBranch', ref, local, mode),
  resolveConflictsWith: (paths: string[], side: T.ConflictSideName) => call<void>('ResolveConflictsWith', paths, side),
  markConflictsResolved: (paths: string[]) => call<void>('MarkConflictsResolved', paths),
  readConflictFile: (path: string) => call<T.ConflictFile>('ReadConflictFile', path),
  openConflictSide: (path: string, side: T.ConflictSideName) => call<void>('OpenConflictSide', path, side),
  saveConflictSideAs: (path: string, side: T.ConflictSideName) => call<string>('SaveConflictSideAs', path, side),
  mergeToolName: () => call<string>('MergeToolName'),
  runMergeTool: (paths: string[]) => call<void>('RunMergeTool', paths),
  openWorkingFile: (path: string) => call<void>('OpenWorkingFile', path),
  mergeDocument: (root: string, path: string) => call<T.MergeDocument>('MergeDocument', root, path),
  saveMergeResult: (root: string, path: string, text: string, markResolved: boolean) => call<void>('SaveMergeResult', root, path, text, markResolved),

  // working tree (app_worktree.go)
  getStatus: () => call<T.Status>('GetStatus'),
  getWorkingDiff: (path: string, staged: boolean, opts: T.DiffOptions = DEFAULT_DIFF_OPTIONS) => call<T.FileDiff>('GetWorkingDiff', path, staged, opts),
  stage: (paths: string[]) => call<void>('Stage', paths),
  stageIgnored: (paths: string[]) => call<void>('StageIgnored', paths),
  listIgnored: () => call<T.FileChange[]>('ListIgnored'),
  unstage: (paths: string[]) => call<void>('Unstage', paths),
  stageAll: () => call<void>('StageAll'),
  unstageAll: () => call<void>('UnstageAll'),
  discard: (paths: string[]) => call<void>('Discard', paths),
  resetToHead: (paths: string[]) => call<void>('ResetToHead', paths),
  deleteFiles: (paths: string[]) => call<void>('DeleteFiles', paths),
  setAssumeUnchanged: (paths: string[], on: boolean) => call<void>('SetAssumeUnchanged', paths, on),
  setSkipWorktree: (paths: string[], on: boolean) => call<void>('SetSkipWorktree', paths, on),
  listFlaggedFiles: () => call<T.FlaggedFile[]>('ListFlaggedFiles'),
  cleanPreview: (opts: T.CleanOptions) => call<string[]>('CleanPreview', opts),
  clean: (opts: T.CleanOptions) => call<void>('Clean', opts),
  addIgnorePatterns: (patterns: string[], exclude: boolean) => call<void>('AddIgnorePatterns', patterns, exclude),
  applyPatch: (patch: string, cached: boolean, reverse: boolean) => call<void>('ApplyPatch', patch, cached, reverse),
  moveFile: (oldPath: string, newPath: string) => call<void>('MoveFile', oldPath, newPath),
  stopTracking: (paths: string[]) => call<void>('StopTracking', paths),
  checkoutFileFromRevision: (rev: string, path: string) => call<void>('CheckoutFileFromRevision', rev, path),
  commit: (opts: T.CommitOptions) => call<string>('Commit', opts),
  lastCommitMessage: () => call<string>('LastCommitMessage'),
  recentCommitMessages: (n: number) => call<string[]>('RecentCommitMessages', n),
  commitTemplate: () => call<string>('CommitTemplate'),
  undoLastCommit: () => call<string>('UndoLastCommit'),

  // branches / merge / stash (app_branches.go)
  listBranches: () => call<T.Branch[]>('ListBranches'),
  listTags: () => call<T.Tag[]>('ListTags'),
  createBranch: (name: string, startPoint: string, checkout: boolean) => call<void>('CreateBranch', name, startPoint, checkout),
  checkout: (ref: string) => call<void>('Checkout', ref),
  checkoutWith: (opts: T.CheckoutOptions) => call<T.OpResult>('CheckoutWith', opts),
  createOrphanBranch: (name: string, start: string, clear: boolean) => call<void>('CreateOrphanBranch', name, start, clear),
  deleteBranch: (name: string, force: boolean) => call<void>('DeleteBranch', name, force),
  setUpstream: (branch: string, upstream: string) => call<void>('SetUpstream', branch, upstream),
  unsetUpstream: (branch: string) => call<void>('UnsetUpstream', branch),
  deleteBranches: (names: string[], force: boolean) => call<T.DeleteBranchesResult>('DeleteBranches', names, force),
  obsoleteBranches: (opts: T.ObsoleteOptions) => call<T.ObsoleteBranch[]>('ObsoleteBranches', opts),
  largeFiles: (opId: string, minBytes: number) => call<T.LargeFilesResult>('LargeFiles', opId, minBytes),
  authorStats: (all: boolean, noMerges: boolean) => call<T.AuthorCount[]>('AuthorStats', all, noMerges),
  linesByLanguage: (opts: T.LinesOptions) => call<T.LanguageLines[]>('LinesByLanguage', opts),
  impact: (opId: string, opts: T.ImpactOptions) => call<T.ImpactData>('Impact', opId, opts),
  releaseNotes: (from: string, to: string, noMerges: boolean) => call<T.ReleaseNotesResult>('ReleaseNotes', from, to, noMerges),
  latestTag: () => call<string>('LatestTag'),
  flowGetConfig: () => call<T.FlowConfig>('FlowGetConfig'),
  flowInit: (cfg: T.FlowConfig) => call<void>('FlowInit', cfg),
  flowStart: (kind: T.FlowKind, name: string, base: string) => call<string>('FlowStart', kind, name, base),
  flowFinish: (kind: T.FlowKind, name: string, opts: T.FlowFinishOptions) => call<T.OpResult>('FlowFinish', kind, name, opts),
  lfsInfo: () => call<T.LfsInfo>('LfsInfo'),
  lfsAvailable: () => call<boolean>('LfsAvailable'),
  lfsInstall: () => call<void>('LfsInstall'),
  lfsTrack: (patterns: string[], lockable: boolean) => call<void>('LfsTrack', patterns, lockable),
  lfsUntrack: (patterns: string[]) => call<void>('LfsUntrack', patterns),
  lfsLocks: (opId: string) => call<T.LfsLock[]>('LfsLocks', opId),
  lfsLock: (opId: string, path: string) => call<void>('LfsLock', opId, path),
  lfsUnlock: (opId: string, path: string, force: boolean) => call<void>('LfsUnlock', opId, path, force),
  lfsFetch: (opId: string, all: boolean) => call<void>('LfsFetch', opId, all),
  lfsPull: (opId: string) => call<void>('LfsPull', opId),
  sparseList: () => call<T.SparseInfo>('SparseList'),
  sparseSet: (patterns: string[], cone: boolean) => call<string>('SparseSet', patterns, cone),
  sparseDisable: () => call<void>('SparseDisable'),
  gourcePath: () => call<string>('GourcePath'),
  runGource: (extraArgs: string) => call<void>('RunGource', extraArgs),
  blobCommits: (hash: string, limit: number) => call<T.BlobCommit[]>('BlobCommits', hash, limit),
  deleteMergedBranches: (into: string, names: string[]) => call<T.DeleteBranchesResult>('DeleteMergedBranches', into, names),
  createTrackingBranches: (remote: string) => call<T.TrackingResult>('CreateTrackingBranches', remote),
  mergedBranches: (into: string) => call<string[]>('MergedBranches', into),
  verifyTag: (name: string) => call<T.TagVerification>('VerifyTag', name),
  renameBranch: (oldName: string, newName: string) => call<void>('RenameBranch', oldName, newName),
  merge: (opts: T.MergeOptions) => call<T.OpResult>('Merge', opts),
  rebase: (opts: T.RebaseOptions) => call<T.OpResult>('Rebase', opts),
  getRebaseTodo: (opts: T.RebaseOptions) => call<T.TodoItem[]>('GetRebaseTodo', opts),
  startInteractiveRebase: (opts: T.RebaseOptions, todo: T.TodoItem[]) => call<T.OpResult>('StartInteractiveRebase', opts, todo),
  rewordCommit: (hash: string, message: string) => call<T.OpResult>('RewordCommit', hash, message),
  editCommit: (hash: string) => call<T.OpResult>('EditCommit', hash),
  createFixupCommit: (hash: string, kind: 'fixup' | 'squash' | 'amend', message: string) => call<string>('CreateFixupCommit', hash, kind, message),
  amendCommit: (hash: string) => call<T.OpResult>('AmendCommit', hash),
  cherryPick: (opts: T.CherryPickOptions) => call<T.OpResult>('CherryPick', opts),
  revert: (opts: T.RevertOptions) => call<T.OpResult>('Revert', opts),
  continueOperation: () => call<T.OpResult>('ContinueOperation'),
  abortOperation: () => call<void>('AbortOperation'),
  skipOperation: () => call<T.OpResult>('SkipOperation'),
  resetTo: (hash: string, mode: T.ResetMode) => call<void>('ResetTo', hash, mode),
  createTag: (opts: T.TagOptions) => call<void>('CreateTag', opts),
  deleteTag: (name: string) => call<void>('DeleteTag', name),
  listStashes: () => call<T.Stash[]>('ListStashes'),
  stashSave: (opts: T.StashOptions) => call<void>('StashSave', opts),
  stashApply: (index: number, pop: boolean, restoreIndex: boolean) => call<T.OpResult>('StashApply', index, pop, restoreIndex),
  stashBranch: (index: number, name: string) => call<T.OpResult>('StashBranch', index, name),
  stashRename: (index: number, message: string) => call<void>('StashRename', index, message),
  stashClear: () => call<void>('StashClear'),
  stashDrop: (index: number) => call<void>('StashDrop', index),

  // remotes (app_remote.go)
  listRemotes: () => call<T.Remote[]>('ListRemotes'),
  addRemote: (name: string, url: string) => call<void>('AddRemote', name, url),
  removeRemote: (name: string) => call<void>('RemoveRemote', name),
  setRemoteURL: (name: string, url: string) => call<void>('SetRemoteURL', name, url),

  // hosting (app_hosting.go)
  hostedRemotes: () => call<T.HostedRemote[]>('HostedRemotes'),
  defaultHostedRemote: () => call<T.DefaultHosted>('DefaultHostedRemote'),
  webUrl: (remote: string, t: T.WebTarget) => call<string>('WebURL', remote, t),
  openUrl: (url: string) => call<void>('OpenURL', url),
  // GitHub (app_hosting.go). The create and fork calls take the reviewed plan back only to be compared with the one the backend rebuilds.
  repositoryInfo: (opId: string, remote: string) => call<T.RepoInfo>('RepositoryInfo', opId, remote),
  listPullRequests: (opId: string, remote: string, repo: string, state: string, page: number) =>
    call<T.PullRequestPage>('ListPullRequests', opId, remote, repo, state, page),
  getPullRequest: (opId: string, remote: string, repo: string, number: number) =>
    call<T.PullRequestDetail>('GetPullRequest', opId, remote, repo, number),
  planPullRequest: (remote: string, input: T.PullRequestInput) => call<T.Outgoing>('PlanPullRequest', remote, input),
  createPullRequest: (opId: string, remote: string, input: T.PullRequestInput, reviewed: T.Outgoing) =>
    call<T.PullRequest>('CreatePullRequest', opId, remote, input, reviewed),
  planFork: (remote: string, organization: string) => call<T.Outgoing>('PlanFork', remote, organization),
  forkRepository: (opId: string, remote: string, organization: string, remoteName: string, reviewed: T.Outgoing) =>
    call<T.ForkResult>('ForkRepository', opId, remote, organization, remoteName, reviewed),
  searchRepositories: (opId: string, apiUrl: string, query: string, page: number) =>
    call<T.RepoPage>('SearchRepositories', opId, apiUrl, query, page),
  userRepositories: (opId: string, apiUrl: string, page: number) => call<T.RepoPage>('UserRepositories', opId, apiUrl, page),
  upstreamPlan: (opId: string, remote: string) => call<T.UpstreamPlan>('UpstreamPlan', opId, remote),
  fetchPullRequest: (opId: string, remote: string, source: string, number: number, branch: string) =>
    call<void>('FetchPullRequest', opId, remote, source, number, branch),
  renameRemote: (oldName: string, newName: string) => call<void>('RenameRemote', oldName, newName),
  setRemotePushURL: (name: string, url: string) => call<void>('SetRemotePushURL', name, url),
  setRemoteFetchRefspecs: (name: string, refspecs: string[]) => call<void>('SetRemoteFetchRefspecs', name, refspecs),
  pruneRemote: (opId: string, remote: string) => call<void>('PruneRemote', opId, remote),
  isShallowRepository: () => call<boolean>('IsShallowRepository'),
  listRemoteBranches: (opId: string, remote: string) => call<T.RemoteHead[]>('ListRemoteBranches', opId, remote),
  fetch: (opId: string, opts: T.FetchOptions) => call<void>('Fetch', opId, opts),
  pull: (opId: string, opts: T.PullOptions) => call<T.OpResult>('Pull', opId, opts),
  push: (opId: string, opts: T.PushOptions) => call<void>('Push', opId, opts),
  pushTag: (opId: string, remote: string, name: string) => call<void>('PushTag', opId, remote, name),
  deleteRemoteTag: (opId: string, remote: string, name: string) => call<void>('DeleteRemoteTag', opId, remote, name),
  deleteRemoteBranches: (opId: string, names: string[]) => call<void>('DeleteRemoteBranches', opId, names),
  clone: (opId: string, opts: T.CloneOptions) => call<string>('Clone', opId, opts),
  cancelOperation: (opId: string) => call<void>('CancelOperation', opId),

  // maintenance (app_maintenance.go)
  countObjects: () => call<T.ObjectCounts>('CountObjects'),
  gc: (opId: string, opts: T.GcOptions) => call<T.GcResult>('Gc', opId, opts),
  indexLock: () => call<T.IndexLockInfo>('IndexLock'),
  deleteIndexLock: () => call<void>('DeleteIndexLock'),
  runningGitProcesses: () => call<T.GitProcess[]>('RunningGitProcesses'),
  killGitProcesses: () => call<number>('KillGitProcesses'),
  commandLog: (seq: number) => call<T.CommandLogPage>('CommandLog', seq),
  clearCommandLog: () => call<number>('ClearCommandLog'),
  lostObjects: (opId: string) => call<T.LostObjectsResult>('LostObjects', opId),
  objectPreview: (hash: string) => call<T.ObjectPreview>('ObjectPreview', hash),
  recoverObject: (hash: string, kind: T.RecoverKind, name: string) => call<void>('RecoverObject', hash, kind, name),
  saveLostBlob: (hash: string, dest: string) => call<void>('SaveLostBlob', hash, dest),
  reflog: (ref: string, skip: number, limit: number) => call<T.ReflogEntry[]>('Reflog', ref, skip, limit),

  // repository files and .gitignore templates (app_repofiles.go)
  readRepoFile: (kind: T.RepoFileKind) => call<T.RepoFile>('ReadRepoFile', kind),
  writeRepoFile: (kind: T.RepoFileKind, content: string, original: string) => call<void>('WriteRepoFile', kind, content, original),
  gitignoreTemplates: () => call<string[]>('GitignoreTemplates'),
  gitignoreTemplate: (name: string) => call<string>('GitignoreTemplate', name),

  // commit message prompts during rebases (app_editor.go)
  answerMessage: (id: string, message: string, cancelled: boolean) => call<void>('AnswerMessage', id, message, cancelled),

  // ssh askpass prompts
  answerPrompt: (id: string, answer: string, remember: boolean, cancelled: boolean) =>
    call<void>('AnswerPrompt', id, answer, remember, cancelled),
  listSavedPassphrases: () => call<string[]>('ListSavedPassphrases'),
  forgetPassphrase: (path: string) => call<void>('ForgetPassphrase', path),
  forgetAllPassphrases: () => call<void>('ForgetAllPassphrases'),
  repositoryLocation: () => call<T.RepoLocation>('RepositoryLocation'),
  listWorktrees: () => call<T.Worktree[]>('ListWorktrees'),
  addWorktree: (opts: T.AddWorktreeOptions) => call<string>('AddWorktree', opts),
  removeWorktree: (path: string, force: boolean) => call<void>('RemoveWorktree', path, force),
  moveWorktree: (from: string, to: string) => call<void>('MoveWorktree', from, to),
  lockWorktree: (path: string, reason: string) => call<void>('LockWorktree', path, reason),
  unlockWorktree: (path: string) => call<void>('UnlockWorktree', path),
  pruneWorktrees: (dryRun: boolean) => call<string[]>('PruneWorktrees', dryRun),
  changedSubmodules: (from: string, to: string) => call<string[]>('ChangedSubmodules', from, to),
  listSubmodules: () => call<T.Submodule[]>('ListSubmodules'),
  initSubmodules: (paths: string[]) => call<void>('InitSubmodules', paths),
  syncSubmodules: (paths: string[]) => call<void>('SyncSubmodules', paths),
  removeSubmodule: (path: string, force: boolean) => call<void>('RemoveSubmodule', path, force),
  addSubmodule: (opId: string, opts: T.AddSubmoduleOptions) => call<void>('AddSubmodule', opId, opts),
  updateSubmodules: (opId: string, opts: T.UpdateSubmodulesOptions) => call<void>('UpdateSubmodules', opId, opts),
  setBackgroundFetch: (minutes: number, prune: boolean) => call<void>('SetBackgroundFetch', minutes, prune),
}

/** The frameless window's own controls (the Wails runtime window calls). */
export const appWindow = {
  minimise: (): Promise<void> => Window.Minimise().catch(warn),
  toggleMaximise: (): Promise<void> => Window.ToggleMaximise().catch(warn),
  isMaximised: (): Promise<boolean> => Window.IsMaximised().catch((e) => { warn(e); return false }),
  quit: (): Promise<void> => Application.Quit().catch(warn),
}

/** Window controls are fire-and-forget for callers: log a failed runtime call instead of leaving it unhandled. */
function warn(e: unknown): void {
  console.warn(errorMessage(e))
}

/** Subscribe to a Go->JS event; returns an unsubscribe function. The callback gets the event's data, not the event. */
function on<T>(name: string, cb: (data: T) => void): () => void {
  return Events.On(name, (e) => cb(e.data as T))
}

/** Subscribe to "git:progress" events. Returns an unsubscribe function. */
export function onProgress(cb: (e: T.ProgressEvent) => void): () => void {
  return on('git:progress', cb)
}

/** Subscribe to "cli:request" events (a forwarded command line is waiting: call api.takeCliRequests). */
export function onCliRequest(cb: () => void): () => void {
  return on('cli:request', cb)
}

/** Subscribe to "repo:refreshed" events (a background fetch finished). */
export function onRepoRefreshed(cb: (e: T.BackgroundFetchEvent) => void): () => void {
  return on('repo:refreshed', cb)
}

/** Subscribe to "bg:waiting" events (a remote change waits for / stopped waiting for a background fetch). */
export function onBgWaiting(cb: (waiting: boolean) => void): () => void {
  return on('bg:waiting', cb)
}

/** Subscribe to "terminal:data" events (base64 output of a Console session). */
export function onTerminalData(cb: (e: T.TerminalData) => void): () => void {
  return on('terminal:data', cb)
}

/** Subscribe to "terminal:exit" events (the shell of a Console session ended). */
export function onTerminalExit(cb: (e: T.TerminalExit) => void): () => void {
  return on('terminal:exit', cb)
}

/** Subscribe to "askpass:prompt" events (ssh asking for a passphrase / host-key confirmation). */
export function onAskpassPrompt(cb: (p: T.AskpassPrompt) => void): () => void {
  return on('askpass:prompt', cb)
}

/** Subscribe to "askpass:cancel" events (prompt withdrawn on the Go side). */
export function onAskpassCancel(cb: (id: string) => void): () => void {
  return on<{ id: string }>('askpass:cancel', (e) => cb(e.id))
}

/** Subscribe to "editor:prompt" events (git asks for a commit message). */
export function onMessagePrompt(cb: (p: T.MessagePrompt) => void): () => void {
  return on('editor:prompt', cb)
}

/** Subscribe to "editor:cancel" events (prompt withdrawn on the Go side). */
export function onMessagePromptCancel(cb: (id: string) => void): () => void {
  return on<{ id: string }>('editor:cancel', (e) => cb(e.id))
}

/** Subscribe to "script:finished" events (a background script or an after-event script ended). */
export function onScriptFinished(cb: (e: T.ScriptFinished) => void): () => void {
  return on('script:finished', cb)
}

let opCounter = 0
export function newOpId(prefix = 'op'): string { return `${prefix}-${Date.now()}-${++opCounter}` }
