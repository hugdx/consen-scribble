import { useCallback, useEffect, useMemo, useRef, useState, type ReactElement } from 'react'
import { Trans, useTranslation } from 'react-i18next'
import {
  Button, Checkbox, Field, Input, Radio, RadioGroup, Spinner, Text, Tooltip,
} from '@fluentui/react-components'
import {
  ArrowRedoRegular, ArrowResetRegular, ArrowUpRegular, ArrowSortUpLinesRegular, ArrowUndoRegular, BranchForkRegular, BranchRegular,
  BranchCompareRegular, CloudRegular, CopyRegular, DeleteRegular, DismissRegular, MergeRegular, NoteRegular, PlayRegular, TagRegular, CheckmarkRegular, WrenchRegular,
  OpenRegular, WarningRegular,
} from '@fluentui/react-icons'
import { api, errorMessage, type Commit, type GitFeatures, type ResetMode, type GraphRow, type Ref, type RebaseOptions, type TodoItem } from '../../api'
import { requestSubmoduleAutoUpdate } from '../submodules/SubmodulesShared'
import { useRepo } from '../../state/repo'
import { useConfirm, useDontAskAgain } from '../../state/useConfirm'
import { Dialog } from '../../components/Dialog'
import { CheckoutCommitDialog, ResetDialog, useCheckoutCommit } from './CommitActionDialogs'
import { RebaseDialog } from '../rebase/RebaseDialog'
import { InteractiveRebaseDialog } from '../rebase/InteractiveRebaseDialog'
import { RewordDialog } from '../rebase/RewordDialog'
import { FixupMessageDialog } from '../rebase/FixupMessageDialog'
import { rewriteBase } from '../rebase/rebaseForm'
import { MergeDialog } from '../../components/MergeDialog'
import { GraphCell, LANE_W, ROW_H } from './GraphCell'
import { CommitDetails } from './CommitDetails'
import { BuildStatusIcon } from '../buildstatus/BuildStatusIcon'
import { STATE_LABEL } from '../buildstatus/buildModel'
import { useIntegrations } from '../hosting/integrationsStore'
import { useBuildStatuses } from '../buildstatus/useBuildStatuses'
import { DeleteBranchDialog, useDeleteBranchOpener } from '../branches/DeleteBranchDialog'
import { CreateBranchDialog } from '../branches/CreateBranchDialog'
import { useCheckout } from '../branches/checkoutStore'
import { CreateTagDialog } from './CreateTagDialog'
import { PushDialog } from '../remote/PushDialog'
import { RefLabels } from './RefLabel'
import { DeleteTagDialog } from '../branches/DeleteTagDialog'
import { RenameBranchDialog } from '../branches/RenameBranchDialog'
import { VerifyTagDialog } from '../branches/VerifyTagDialog'
import { Splitter, useSplitSize } from '../../components/Splitter'
import { ContextMenu, type MenuItem } from '../../components/ContextMenu'
import { useOp } from '../branches/useOp'
import { mergeOutcome } from '../branches/opOutcome'
import { CherryPickDialog, RevertDialog } from './PickDialogs'
import { rangeHashes } from './selection'
import { setScriptSelection } from '../scripts/scriptSelection'
import { requestScriptRun, useScripts } from '../scripts/scriptStore'
import { keyName, useCommand } from '../../state/hotkeys'
import { useSettings, viewPrefs } from '../../state/settings'
import { relativeDate } from './dateText'
import { ComparePanel } from './ComparePanel'
import { FormatPatchDialog } from '../patch/FormatPatchDialog'
import { pickedRange } from '../patch/patchForm'
import { ArchiveDialog } from './FileTreeDialogs'
import { BisectStartDialog } from '../bisect/BisectStartDialog'
import { BisectRunDialog } from '../bisect/BisectRunDialog'
import { BisectResetConfirm, useBisectInfo, useBisectMark, useStopBisect } from '../bisect/BisectShared'
import { bisectMenuModel, type BisectMenuId } from '../bisect/bisectText'
import { browserTargets } from '../hosting/hostingText'
import { openInBrowser } from '../hosting/OpenInBrowser'
import { useHostedRemotes } from '../hosting/useHostedRemotes'
import { useHistoryJump, type JumpRequest } from '../../state/historyJump'
import { clearSelectedIf, setSelected as setTabSelected } from '../tabs/tabsModel'
import { updateTabs } from '../tabs/tabsStore'
import { RangeDiffDialog } from './RangeDiffDialog'
import { HistoryFilterBar } from './HistoryFilterBar'
import { Avatar } from '../hosting/Avatar'
import { buildLogOptions, EMPTY_ADVANCED, EMPTY_QUICK, type AdvancedFilter, type QuickFilter } from './logFilter'
import { findRow, relativesOf } from './quickSearch'
import './history.css'

const short8 = (h: string) => h.slice(0, 8)
const PAGE = 500
const OVERSCAN = 10

type Dlg =
  | { kind: 'branch'; hash: string } | { kind: 'tag'; hash: string } | { kind: 'push'; hash: string }
  | { kind: 'reset'; hash: string }
  | { kind: 'cherryPick'; commits: Commit[] }
  | { kind: 'revert'; commits: Commit[] }
  | { kind: 'merge'; target: string; label: string }
  | { kind: 'deleteBranch'; name: string; remote: boolean; autoStart: boolean }
  | { kind: 'deleteTag'; tag: string }
  | { kind: 'renameBranch'; branch: string }
  | { kind: 'verifyTag'; tag: string }
  | { kind: 'rebase'; upstream: string }
  | { kind: 'interactive'; opts: RebaseOptions; todo: TodoItem[]; title: string }
  | { kind: 'reword'; hash: string }
  | { kind: 'fixupMsg'; hash: string; fixup: 'squash' | 'amend' }
  | { kind: 'checkoutRemote'; ref: string }
  | { kind: 'checkoutCommit'; hash: string }
  | { kind: 'dropStash'; index: number; ref: string }
  | { kind: 'goto' }
  | { kind: 'rangeDiff'; a: string; b: string }
  | { kind: 'formatPatch'; from: string; to: string; single: boolean; label: string }
  | { kind: 'archive'; rev: string }
  | { kind: 'bisectStart'; bad: string; good: string } | { kind: 'bisectRun' } | { kind: 'bisectReset' }
  | null

export function HistoryView() {
  const { t } = useTranslation()
  const { root, revision, run, notify, status, tabId } = useRepo()
  const [rows, setRows] = useState<GraphRow[]>([])
  const [hasMore, setHasMore] = useState(false)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [quick, setQuick] = useState<QuickFilter>(EMPTY_QUICK)
  // Debounced copy of `quick` that actually drives the query.
  const [quickApplied, setQuickApplied] = useState<QuickFilter>(EMPTY_QUICK)
  const [adv, setAdv] = useState<AdvancedFilter>(EMPTY_ADVANCED)
  const settings = useSettings()
  // Memoized by value so unrelated settings changes do not reload the graph.
  const viewJson = JSON.stringify(viewPrefs(settings))
  const view = useMemo(() => JSON.parse(viewJson) as ReturnType<typeof viewPrefs>, [viewJson])
  const [allRefs, setAllRefs] = useState(true)
  // "Filter file in grid" (File tree tab): only commits touching this path.
  const [pathFilter, setPathFilter] = useState('')
  const [selected, setSelected] = useState<string | null>(null)
  // Shift+click range (grid order) for cherry-pick / revert of several commits; the selection itself is unchanged.
  const [multi, setMulti] = useState<string[]>([])
  const [maxLanes, setMaxLanes] = useState(1)
  const [scrollTop, setScrollTop] = useState(0)
  const [viewH, setViewH] = useState(400)
  // `prev`: the commit that was selected before the right-click moved the selection.
  const [menu, setMenu] = useState<{ x: number; y: number; row: GraphRow; prev: string | null } | null>(null)
  // Set only by a right-button mousedown; undefined when the contextmenu has another origin (Ctrl+click on macOS).
  const ctxPrev = useRef<string | null | undefined>(undefined)
  // Compare mode: two revisions (target '' = working tree) shown instead of the commit details.
  const [compare, setCompare] = useState<{ base: string; target: string } | null>(null)
  // Resolved merge base while the panel is in "From merge base" mode (shown in the chip).
  const [mergeBaseShown, setMergeBaseShown] = useState<string | null>(null)
  // Any compare change invalidates a pending merge-base lookup.
  const cmpReq = useRef(0)
  const setCmp = (c: { base: string; target: string } | null) => { cmpReq.current++; setCompare(c) }
  const [dlg, setDlg] = useState<Dlg>(null)
  const bisect = useBisectInfo()
  const hosted = useHostedRemotes()
  const markBisect = useBisectMark()
  const stopBisect = useStopBisect()
  const askCheckoutCommit = useCheckoutCommit()
  const askDropStash = useConfirm('dropStash')
  const dontAskDrop = useDontAskAgain('dropStash', dlg?.kind === 'dropStash')
  const openDeleteBranch = useDeleteBranchOpener((name, remote, autoStart) => setDlg({ kind: 'deleteBranch', name, remote, autoStart }))
  const dropStash = (index: number, ref: string) => { void run(async () => { await api.stashDrop(index); notify(t('history.stash.dropped', { ref })) }) }
  const [features, setFeatures] = useState<GitFeatures>({ updateRefs: false, fixupAmend: false, ort: false })
  // Quick search: typed text in the focused grid selects the next matching loaded row.
  const [qs, setQs] = useState('')
  const [qsMiss, setQsMiss] = useState(false)
  const qsRef = useRef('')
  const lastQs = useRef('')
  const qsTimer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined)
  const qsRecorded = useRef(false)
  const [myEmail, setMyEmail] = useState('')
  const [bottomH, setBottomH, bottomInit] = useSplitSize('layout.historyDetailsHeight', 320)

  const scroller = useRef<HTMLDivElement>(null)
  const gen = useRef(0)
  const loadingRef = useRef(false)
  const rowsRef = useRef<GraphRow[]>([])
  rowsRef.current = rows
  const hasMoreRef = useRef(false)
  const searchRef = useRef<HTMLInputElement>(null)
  const listRef = useRef<HTMLDivElement>(null)
  // Navigation history of selected commits (Alt+Left / Alt+Right).
  const navBack = useRef<string[]>([])
  const navFwd = useRef<string[]>([])
  const selectedRef = useRef<string | null>(null)
  selectedRef.current = selected

  // Reports the selected commit to its tab (debounced 200 ms). The pending {tab id, hash} lives in a ref: the id is
  // captured when the selection changes, so a tab switch inside the delay still writes to the tab it belongs to.
  const pendingSel = useRef<{ id: string; hash: string } | null>(null)
  const selTimer = useRef<ReturnType<typeof setTimeout>>(undefined)
  const flushSel = useCallback(() => {
    clearTimeout(selTimer.current)
    const p = pendingSel.current
    pendingSel.current = null
    if (p) updateTabs(s => setTabSelected(s, p.id, p.hash))
  }, [])
  useEffect(() => {
    if (!selected) return
    pendingSel.current = { id: tabId, hash: selected }
    clearTimeout(selTimer.current)
    selTimer.current = setTimeout(flushSel, 200)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [selected])
  useEffect(() => flushSel, [flushSel]) // unmount: a report still waiting is applied, not dropped

  // Another repository (a tab switch) has its own selection: drop this one so it is not shown or reported for the wrong tab.
  const shownRoot = useRef(root)
  useEffect(() => {
    if (shownRoot.current === root) return
    shownRoot.current = root
    flushSel() // the old tab's selection first
    selectedRef.current = null
    setSelected(null)
    setMulti([])
    navBack.current = []
    navFwd.current = []
    // Filters name branches, revisions and paths of the old repository: in
    // the new one they fail ("unknown revision") or hide everything. Its rows
    // must not stay clickable while the new log loads either.
    setQuick(EMPTY_QUICK)
    setQuickApplied(EMPTY_QUICK)
    setAdv(EMPTY_ADVANCED)
    setPathFilter('')
    setError('')
    rowsRef.current = []
    setRows([])
    setHasMore(false)
    hasMoreRef.current = false
  }, [root, flushSel])

  useEffect(() => {
    setMyEmail('')
    if (!root) return
    let alive = true
    api.getUserEmail().then(e => { if (alive) setMyEmail((e ?? '').trim().toLowerCase()) }, () => {})
    return () => { alive = false }
  }, [root])
  useEffect(() => () => clearTimeout(qsTimer.current), [])
  useEffect(() => {
    if (!root) return
    let alive = true
    api.gitFeatures().then(f => { if (alive) setFeatures(f) }, () => {})
    return () => { alive = false }
  }, [root])

  useEffect(() => {
    const timer = setTimeout(() => setQuickApplied(quick), 250)
    return () => clearTimeout(timer)
  }, [quick])

  // On a plain refresh (same filters) reload as many rows as are already shown
  // so scroll position and loaded pages survive (capped to keep it cheap).
  const filterKey = useRef('')
  const fetchPage = useCallback(async (reset: boolean, keepRows = 0) => {
    const g = reset ? ++gen.current : gen.current
    if (!reset && loadingRef.current) return
    loadingRef.current = true
    setLoading(true)
    try {
      const skip = reset ? 0 : rowsRef.current.length
      const limit = reset ? Math.min(Math.max(PAGE, keepRows), 5000) : PAGE
      let opts
      try {
        opts = buildLogOptions({ skip, limit, allRefs, path: pathFilter, quick: quickApplied, adv, view })
      } catch (e) {
        if (g === gen.current) { setError(errorMessage(e)); setHasMore(false); setRows([]); rowsRef.current = [] }
        return
      }
      const page = await api.getLog(opts)
      if (g !== gen.current) return
      setError('')
      setHasMore(page.hasMore)
      hasMoreRef.current = page.hasMore
      const next = reset ? page.rows : [...rowsRef.current, ...page.rows]
      rowsRef.current = next
      setRows(next)
      const ml = page.rows.reduce((m, r) => Math.max(m, r.lanes), 1)
      setMaxLanes(prev => Math.max(reset ? 1 : prev, ml))
    } catch (e) {
      if (g === gen.current) {
        setError(errorMessage(e)); setHasMore(false)
        if (reset) { setRows([]); rowsRef.current = [] }
      }
    } finally {
      if (g === gen.current) { loadingRef.current = false; setLoading(false) }
    }
  }, [allRefs, quickApplied, adv, view, pathFilter])

  // Reload from scratch on repo refresh / filters.
  useEffect(() => {
    if (!root) return
    loadingRef.current = false
    let optKey: string
    try {
      const { skip: _s, limit: _l, ...rest } = buildLogOptions({ skip: 0, limit: 0, allRefs, path: pathFilter, quick: quickApplied, adv, view })
      optKey = JSON.stringify(rest)
    } catch (e) { optKey = String(e) }
    const key = `${root}\0${optKey}`
    const same = filterKey.current === key
    const keep = same ? rowsRef.current.length : 0
    filterKey.current = key
    // A window-focus refresh must keep the range; a filter / scope / repo change invalidates it.
    if (!same) setMulti([])
    fetchPage(true, keep)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [root, revision, fetchPage])

  useEffect(() => {
    const el = scroller.current
    if (!el) return
    const ro = new ResizeObserver(() => setViewH(el.clientHeight))
    ro.observe(el); setViewH(el.clientHeight)
    return () => ro.disconnect()
  }, [])

  const total = rows.length * ROW_H
  const first = Math.max(0, Math.floor(scrollTop / ROW_H) - OVERSCAN)
  const last = Math.min(rows.length, Math.ceil((scrollTop + viewH) / ROW_H) + OVERSCAN)
  const visibleHashes = useMemo(() => rows.slice(first, last).map(r => r.commit.hash), [rows, first, last])
  const build = useBuildStatuses(visibleHashes)
  const buildOn = !!build.info?.enabled
  const globalBuildOn = useIntegrations()?.buildStatus.enabled ?? false
  const buildProblem = globalBuildOn && !!build.info?.error ? t('history.build.serverSetting', { message: build.info.error }) : build.error ? t('history.build.status', { message: build.error }) : ''
  // The grid's Build cell asks the details panel to show its Build tab.
  const [tabReq, setTabReq] = useState<{ tab: 'build'; seq: number } | null>(null)
  const [buildMenu, setBuildMenu] = useState<{ x: number; y: number } | null>(null)

  useEffect(() => {
    if (hasMore && !loading && scrollTop + viewH > total - ROW_H * 60) fetchPage(false)
  }, [hasMore, loading, scrollTop, viewH, total, fetchPage])

  const selIndex = useMemo(() => rows.findIndex(r => r.commit.hash === selected), [rows, selected])
  const relatives = useMemo(
    () => (settings.graphGrayNonRelatives && selected ? relativesOf(rows, selected) : null), [settings.graphGrayNonRelatives, rows, selected])

  /** Selects a commit (recorded in the navigation history unless navigating it). */
  const choose = useCallback((hash: string, record = true) => {
    const cur = selectedRef.current
    if (record && cur && cur !== hash) {
      navBack.current.push(cur)
      if (navBack.current.length > 200) navBack.current.shift()
      navFwd.current = []
    }
    selectedRef.current = hash
    setSelected(hash)
    setMulti(m => (m.length ? [] : m))
  }, [])

  const select = useCallback((hash: string, record = true) => {
    choose(hash, record)
    const i = rowsRef.current.findIndex(r => r.commit.hash === hash)
    const el = scroller.current
    if (i < 0 || !el) return
    const top = i * ROW_H
    if (top < el.scrollTop) el.scrollTop = top
    else if (top + ROW_H > el.scrollTop + el.clientHeight) el.scrollTop = top + ROW_H - el.clientHeight
  }, [])

  /** Selects a commit, loading more history pages until it is found. */
  const goTo = async (hash: string, record = true, quiet = false) => {
    const startRoot = shownRoot.current
    const id = tabId
    // A quiet restore does not page far for a commit that may be gone.
    for (let n = 0; n < (quiet ? 5 : 40) && shownRoot.current === startRoot && !rowsRef.current.some(r => r.commit.hash === hash) && hasMoreRef.current; n++) {
      loadingRef.current = false
      await fetchPage(false)
    }
    if (shownRoot.current !== startRoot) return // another repository was shown while paging: this answer is stale
    if (rowsRef.current.some(r => r.commit.hash === hash)) select(hash, record)
    else if (quiet) {
      // Gone (amend, rebase, filters): forget it so it is not retried on every switch. With more history left (the page cap
      // was hit) it may still exist: keep it.
      if (!hasMoreRef.current) updateTabs(s => clearSelectedIf(s, id, hash))
    }
    else notify(t('history.goTo.notShown', { hash: hash.slice(0, 10) }), 'error')
  }

  // "Show in history" from the bisect banner: waits until rows are loaded (the view may have just mounted).
  const [jumpTarget, setJumpTarget] = useState<JumpRequest | null>(null)
  useHistoryJump(setJumpTarget)
  useEffect(() => {
    if (!jumpTarget || loading || rows.length === 0) return
    setJumpTarget(null)
    void goTo(jumpTarget.hash, true, jumpTarget.quiet)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [jumpTarget, loading, rows.length])

  const cur = selIndex >= 0 ? rows[selIndex] : null
  const curBranch = status && !status.detached ? status.branch : ''
  useCommand('goToParent', () => { const p = cur?.commit.parents[0]; if (p) void goTo(p) })
  useCommand('goToChild', () => {
    if (!cur) return
    // The nearest child above the selection (rows are newest first).
    for (let i = selIndex - 1; i >= 0; i--) if (rows[i].commit.parents.includes(cur.commit.hash)) { select(rows[i].commit.hash); return }
  })
  useCommand('goToCommit', () => setDlg({ kind: 'goto' }))
  useCommand('selectCurrentRevision', () => { if (status?.headHash) void goTo(status.headHash) })
  useCommand('navigateBack', () => {
    const h = navBack.current.pop()
    if (!h) return
    if (selectedRef.current) navFwd.current.push(selectedRef.current)
    void goTo(h, false)
  })
  useCommand('navigateForward', () => {
    const h = navFwd.current.pop()
    if (!h) return
    if (selectedRef.current) navBack.current.push(selectedRef.current)
    void goTo(h, false)
  })
  useCommand('showAllBranches', () => setAllRefs(true))
  useCommand('showCurrentBranchOnly', () => setAllRefs(false))
  useCommand('resetPathFilter', () => setPathFilter(''))
  useCommand('resetRevisionFilter', () => { setQuick(EMPTY_QUICK); setAdv(EMPTY_ADVANCED) })
  useCommand('focusFilter', () => { searchRef.current?.focus(); searchRef.current?.select() })
  useCommand('focusPane1', () => listRef.current?.focus())
  const target = () => cur?.commit.hash ?? status?.headHash ?? ''
  useCommand('createBranch', () => { const h = target(); if (h) setDlg({ kind: 'branch', hash: h }) })
  useCommand('createTag', () => { const h = target(); if (h) setDlg({ kind: 'tag', hash: h }) })
  useCommand('rebase', status?.state === 'normal' && cur ? () => setDlg({ kind: 'rebase', upstream: cur.commit.hash }) : null)

  /** Delete: delete a branch (else a tag) of the selected commit, after confirmation. */
  const deleteRef = () => {
    const refs = cur?.commit.refs ?? []
    const b = refs.find(r => (r.kind === 'branch' && r.name !== curBranch) || (r.kind === 'remote' && !r.name.endsWith('/HEAD')))
    if (b) { openDeleteBranch(b.name, b.kind === 'remote'); return }
    const tagRef = refs.find(r => r.kind === 'tag')
    if (tagRef) setDlg({ kind: 'deleteTag', tag: tagRef.name })
  }

  const setQuery = (v: string) => {
    qsRef.current = v
    setQs(v)
    clearTimeout(qsTimer.current)
    if (v) { lastQs.current = v; qsTimer.current = setTimeout(() => { qsRef.current = ''; qsRecorded.current = false; setQs(''); setQsMiss(false) }, 1500) }
    else { qsRecorded.current = false; setQsMiss(false) }
  }
  // `record`: add the previous selection to the Alt+Left history (once per search, not per keystroke).
  const jump = (q: string, dir: 1 | -1, inclusive: boolean, record: boolean) => {
    const i = findRow(rows, q, selIndex < 0 ? 0 : selIndex, dir, inclusive)
    setQsMiss(i < 0)
    if (i >= 0) { select(rows[i].commit.hash, record); if (record) qsRecorded.current = true }
  }

  const onKeyDown = (e: React.KeyboardEvent) => {
    const kn = keyName(e)
    if (kn === 'Delete') { e.preventDefault(); deleteRef(); return }
    if (kn === 'Alt+Down' || kn === 'Alt+Up') {
      e.preventDefault()
      const q = qsRef.current || lastQs.current
      if (q) { if (qsRef.current) setQuery(qsRef.current); jump(q, kn === 'Alt+Down' ? 1 : -1, false, true) }
      return
    }
    if (e.key === 'Escape' && qsRef.current) { e.preventDefault(); setQuery(''); return }
    if (e.key === 'Escape' && multi.length) { e.preventDefault(); setMulti([]); return }
    if (e.key === 'Escape' && compare) { e.preventDefault(); setCmp(null); return }
    if (e.key === 'Backspace' && qsRef.current) {
      e.preventDefault()
      const v = qsRef.current.slice(0, -1)
      setQuery(v)
      if (v) jump(v, 1, true, false)
      return
    }
    if (e.key.length === 1 && !e.ctrlKey && !e.altKey && !e.metaKey) {
      e.preventDefault()
      const v = qsRef.current + e.key
      setQuery(v)
      jump(v, 1, true, !qsRecorded.current)
      return
    }
    if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return
    e.preventDefault()
    if (rows.length === 0) return
    const next = selIndex < 0 ? 0 : Math.min(rows.length - 1, Math.max(0, selIndex + (e.key === 'ArrowDown' ? 1 : -1)))
    select(rows[next].commit.hash)
  }

  const op = useOp()
  const checkout = useCheckout()

  const compareItem = (row: GraphRow, prev: string | null): MenuItem => {
    const h = row.commit.hash
    const other = prev && prev !== h ? prev : null
    const items: MenuItem[] = [
      { label: t('history.menu.compareWorking'), onClick: () => setCmp({ base: h, target: '' }) },
    ]
    if (other) items.push({ label: t('history.menu.compareSelected', { hash: other.slice(0, 8) }), onClick: () => setCmp({ base: other, target: h }) })
    items.push({ label: t('history.menu.diffMergeBase'), onClick: () => {
      const n = ++cmpReq.current
      api.mergeBase(h, 'HEAD').then(mb => { if (n === cmpReq.current) setCmp({ base: mb, target: h }) },
        e => { if (n === cmpReq.current) notify(errorMessage(e), 'error') })
    } })
    if (other) items.push({ label: t('history.menu.rangeDiffSelected'), onClick: () => setDlg({ kind: 'rangeDiff', a: other, b: h }) })
    return { label: t('history.menu.compare'), icon: <BranchCompareRegular />, onClick: () => {}, children: items }
  }

  const advancedItem = (row: GraphRow, sep: MenuItem): MenuItem => {
    const c = row.commit, h = c.hash, s = c.shortHash
    const normal = status?.state === 'normal'
    const isMerge = c.parents.length >= 2
    const staged = normal && (status?.staged?.length ?? 0) > 0
    return {
      label: t('history.menu.advanced'), icon: <WrenchRegular />, onClick: () => {},
      children: [
        { label: t('history.menu.interactiveRebase'), disabled: !normal, onClick: () => {
          const opts = rewriteBase(c)
          void run(() => api.getRebaseTodo({ ...opts, autostash: false }), false).then(todo => {
            if (todo) setDlg({ kind: 'interactive', opts: { ...opts, autostash: false }, todo, title: t('history.menu.interactiveRebaseTitle', { hash: s }) })
          })
        } },
        { label: t('history.menu.reword'), disabled: !normal || isMerge, onClick: () => setDlg({ kind: 'reword', hash: h }) },
        { label: t('history.menu.editCommit'), disabled: !normal || isMerge, onClick: () => { void op(() => api.editCommit(h), 'Edit commit') } }, // English: opOutcome builds an English sentence
        sep,
        { label: t('history.menu.createFixup'), disabled: !staged, onClick: () => {
          void run(() => api.createFixupCommit(h, 'fixup', '')).then(r => { if (r !== undefined) notify(t('history.menu.fixupCreated')) })
        } },
        { label: t('history.menu.createSquash'), disabled: !staged, onClick: () => setDlg({ kind: 'fixupMsg', hash: h, fixup: 'squash' }) },
        ...(features.fixupAmend ? [{ label: t('history.menu.createAmend'), disabled: !normal, onClick: () => setDlg({ kind: 'fixupMsg', hash: h, fixup: 'amend' }) }] : []),
        { label: t('history.menu.amendStaged'), disabled: !staged || isMerge, onClick: () => { void op(() => api.amendCommit(h), 'Amend commit') } }, // English: opOutcome builds an English sentence
      ],
    }
  }

  const bisectItem = (row: GraphRow, range: { from: string; to: string } | null): MenuItem => {
    const h = row.commit.hash
    const act: Record<string, () => void> = {
      start: () => setDlg({ kind: 'bisectStart', bad: range ? range.to : h, good: range ? range.from : '' }),
      good: () => { void markBisect(h, 'good') },
      bad: () => { void markBisect(h, 'bad') },
      skip: () => { void markBisect(h, 'skip') },
      run: () => setDlg({ kind: 'bisectRun' }),
      reset: () => stopBisect(() => setDlg({ kind: 'bisectReset' })),
    }
    const terms = bisect ?? { termBad: 'bad', termGood: 'good' }
    const labels: Record<BisectMenuId, string> = {
      start: t('bisect.menu.start'), good: t('bisect.markAs', { term: terms.termGood }), bad: t('bisect.markAs', { term: terms.termBad }),
      skip: t('bisect.skip'), run: t('bisect.menu.run'), reset: t('bisect.menu.reset'),
    }
    return {
      label: t('history.menu.bisect'), onClick: () => {},
      children: bisectMenuModel(!!status?.bisecting, bisect, status?.state ?? 'normal')
        .map(i => ({ label: labels[i.id], disabled: i.disabled, onClick: act[i.id] })),
    }
  }

  // "Open in browser" submenu: the commit, each branch and each tag on the row (only with a remote on a known host).
  const browserItem = (row: GraphRow): MenuItem[] => {
    const targets = browserTargets(row.commit.refs ?? [], row.commit.hash, hosted.list, hosted.current?.remote ?? '')
    if (targets.length === 0) return []
    return [{
      label: t('history.menu.openInBrowser'), icon: <OpenRegular />, onClick: () => {},
      children: targets.map(tg => ({ label: tg.label, onClick: () => { void openInBrowser(tg.remote, tg.target, notify) } })),
    }]
  }

  const menuItems = (row: GraphRow, prev: string | null): MenuItem[] => {
    const h = row.commit.hash, s = row.commit.shortHash
    const sep: MenuItem = { label: '', sep: true, onClick: () => {} }
    // Git Extensions' order: "Checkout branch…" right after Copy when branches
    // point at the commit; "Checkout this commit…" with the commit actions.
    const stash = row.commit.refs?.find(r => r.kind === 'stash' && /^stash@\{\d+\}$/.test(r.name))
    const sn = stash ? Number(/\d+/.exec(stash.name)![0]) : -1
    const stashItems: MenuItem[] = stash ? [
      { label: t('history.menu.applyStash'), onClick: () => { void op(() => api.stashApply(sn, false, false), 'Apply stash') } }, // English: opOutcome builds an English sentence
      { label: t('history.menu.popStash'), onClick: () => { void op(() => api.stashApply(sn, true, false), 'Pop stash') } }, // English: opOutcome builds an English sentence
      { label: t('history.menu.dropStash'), icon: <DeleteRegular />, danger: true, onClick: () => askDropStash(() => setDlg({ kind: 'dropStash', index: sn, ref: stash.name }), () => dropStash(sn, stash.name)) },
      sep,
    ] : []
    const normal = status?.state === 'normal'
    const picked = multi.length > 1 && multiSet.has(h) ? rows.filter(r => multiSet.has(r.commit.hash) && !r.commit.unreachable && !r.commit.refs?.some(x => x.kind === 'stash')).map(r => r.commit) : []
    const range = picked.length > 1 ? pickedRange(picked) : null
    const multiItems: MenuItem[] = range ? [
      { label: t('history.menu.cherryPickMany', { count: picked.length }), icon: <ArrowRedoRegular />, disabled: !normal, onClick: () => setDlg({ kind: 'cherryPick', commits: picked }) },
      { label: t('history.menu.revertMany', { count: picked.length }), icon: <ArrowUndoRegular />, disabled: !normal, onClick: () => setDlg({ kind: 'revert', commits: picked }) },
      { label: t('history.menu.formatPatches', { from: short8(range.from), to: short8(range.to) }), onClick: () => {
        const { from, to } = range
        setDlg({ kind: 'formatPatch', from, to, single: false, label: t('history.menu.patchRangeLabel', { from: short8(from), to: short8(to) }) })
      } },
      sep,
    ] : []
    return [
      ...multiItems,
      ...stashItems,
      copyItem(row),
      ...browserItem(row),
      compareItem(row, prev),
      ...checkoutBranchItem(row),
      sep,
      mergeItem(row),
      { label: t('history.menu.rebaseOnto'), icon: <ArrowSortUpLinesRegular />, disabled: !normal, onClick: () => setDlg({ kind: 'rebase', upstream: h }) },
      { label: t('history.menu.resetHere'), icon: <ArrowResetRegular />, danger: true, disabled: !normal, onClick: () => setDlg({ kind: 'reset', hash: h }) },
      advancedItem(row, sep),
      bisectItem(row, range),
      ...runScriptItem(row),
      sep,
      { label: t('history.menu.createBranch'), icon: <BranchForkRegular />, shortcut: 'Ctrl+B', onClick: () => setDlg({ kind: 'branch', hash: h }) },
      { label: t('history.menu.createTag'), icon: <TagRegular />, shortcut: 'Ctrl+T', onClick: () => setDlg({ kind: 'tag', hash: h }) },
      { label: t('history.menu.push'), icon: <ArrowUpRegular />, onClick: () => setDlg({ kind: 'push', hash: h }) },
      { label: t('history.menu.formatPatch'), onClick: () => setDlg({ kind: 'formatPatch', from: '', to: h, single: true, label: `${s} ${row.commit.subject}` }) },
      { label: t('history.menu.archiveRevision'), onClick: () => setDlg({ kind: 'archive', rev: h }) },
      sep,
      { label: t('history.menu.checkoutCommit', { hash: s }), icon: <CheckmarkRegular />, disabled: status?.headHash === h && !!status?.detached, onClick: () => askCheckoutCommit(h, () => setDlg({ kind: 'checkoutCommit', hash: h })) },
      { label: t('history.menu.revertCommit'), icon: <ArrowUndoRegular />, disabled: !normal, onClick: () => setDlg({ kind: 'revert', commits: [row.commit] }) },
      { label: t('history.menu.cherryPickCommit'), icon: <ArrowRedoRegular />, disabled: !normal, onClick: () => setDlg({ kind: 'cherryPick', commits: [row.commit] }) },
      sep,
      ...renameItem(row),
      ...deleteItem(row),
      ...verifyTagItem(row),
      ...deleteTagItem(row),
    ]
  }

  // "Checkout branch…" submenu: the local and remote branches pointing at the
  // commit, except the checked-out one and remote HEAD aliases. A local
  // branch is checked out at once; a remote one asks how (local tracking
  // branch, reset the local branch, or detached).
  const checkoutBranchItem = (row: GraphRow): MenuItem[] => {
    const cur = status && !status.detached ? status.branch : ''
    const refs = (row.commit.refs ?? []).filter(r =>
      (r.kind === 'branch' && r.name !== cur) || (r.kind === 'remote' && !r.name.endsWith('/HEAD')))
    if (refs.length === 0) return []
    return [{
      label: t('history.menu.checkoutBranch'), icon: <BranchRegular />, onClick: () => {},
      children: [...refs].sort((a, b) => (a.kind === b.kind ? 0 : a.kind === 'branch' ? -1 : 1)).map(r => ({
        label: r.name, icon: r.kind === 'remote' ? <CloudRegular /> : <BranchRegular />,
        onClick: () => {
          if (r.kind === 'branch') checkout(r.name, () => notify(t('history.switchedTo', { name: r.name })))
          else setDlg({ kind: 'checkoutRemote', ref: r.name })
        },
      })),
    }]
  }

  // Branches pointing at the row's commit (minus the checked-out one) can be
  // merged by name, so the merge commit message names the branch.
  const mergeItem = (row: GraphRow): MenuItem => {
    const c = row.commit
    const cur = status && !status.detached ? status.branch : ''
    const branches = (c.refs ?? []).filter(r => (r.kind === 'branch' || r.kind === 'remote') && !(r.kind === 'branch' && r.name === cur))
    const label = t('history.menu.mergeInto')
    const commitItem: MenuItem = { label: t('history.menu.commitShort', { hash: c.shortHash }), onClick: () => setDlg({ kind: 'merge', target: c.hash, label: c.shortHash }) }
    if (branches.length === 0) return { ...commitItem, label, icon: <MergeRegular /> }
    return {
      label, icon: <MergeRegular />, onClick: () => {},
      children: [
        ...branches.map(r => ({ label: r.name, icon: <BranchRegular />, onClick: () => setDlg({ kind: 'merge', target: r.name, label: r.name }) })),
        { label: '', sep: true, onClick: () => {} },
        commitItem,
      ],
    }
  }

  // "Delete branch" submenu: the local and remote branches pointing at the
  // row's commit, except the checked-out branch and remote HEAD aliases.
  const deleteItem = (row: GraphRow): MenuItem[] => {
    const cur = status && !status.detached ? status.branch : ''
    const refs = (row.commit.refs ?? []).filter(r =>
      (r.kind === 'branch' && r.name !== cur) || (r.kind === 'remote' && !r.name.endsWith('/HEAD')))
    if (refs.length === 0) return []
    return [{
      label: t('history.menu.deleteBranch'), icon: <DeleteRegular />, danger: true, onClick: () => {},
      children: refs.map(r => ({
        label: r.name, icon: r.kind === 'remote' ? <CloudRegular /> : <BranchRegular />,
        onClick: () => openDeleteBranch(r.name, r.kind === 'remote'),
      })),
    }]
  }

  // "Copy to clipboard" submenu (Git Extensions' layout): the branch and tag
  // names on the commit, numbered, then hash, message, author and date(s).
  // Each label shows the value it copies, shortened to 40 characters.
  const copyItem = (row: GraphRow): MenuItem => {
    const c = row.commit
    const copy = (what: string, text: string) => () => {
      navigator.clipboard?.writeText(text).then(() => notify(t('history.tree.copied', { what })), () => notify(t('history.copyFailed'), 'error'))
    }
    const short = (v: string) => { const one = v.replace(/\s+/g, ' ').trim(); return one.length > 40 ? one.slice(0, 39) + '…' : one }
    const value = (label: string, v: string, preview = v): MenuItem => ({ label: `${label}:   ${short(preview)}`, onClick: copy(label, v) })
    const sep: MenuItem = { label: '', sep: true, onClick: () => {} }
    let n = 0
    const refGroup = (title: string, kinds: Ref["kind"][], icon: ReactElement): MenuItem[] => {
      const refs = (c.refs ?? []).filter(r => kinds.includes(r.kind) && !r.name.endsWith('/HEAD'))
      if (refs.length === 0) return []
      return [
        { label: title, disabled: true, onClick: () => {} },
        ...refs.map(r => { n++; return { label: n <= 10 ? `${n % 10}:   ${r.name}` : r.name, icon, onClick: copy(r.name, r.name) } }),
        sep,
      ]
    }
    const date = (sec: number) => new Date(sec * 1000).toLocaleString()
    return {
      label: t('history.copy.title'), icon: <CopyRegular />, onClick: () => {},
      children: [
        ...refGroup(t('history.copy.branches'), ['branch', 'remote'], <BranchRegular />),
        ...refGroup(t('history.copy.tags'), ['tag'], <TagRegular />),
        value(t('history.copy.hash'), c.hash, c.shortHash), // the full hash is copied
        value(t('history.copy.message'), c.body ? `${c.subject}\n\n${c.body}` : c.subject),
        value(t('history.copy.author'), `${c.authorName} <${c.authorEmail}>`),
        ...(c.authorDate === c.commitDate
          ? [value(t('history.copy.date'), date(c.authorDate))]
          : [value(t('history.copy.authorDate'), date(c.authorDate)), value(t('history.copy.commitDate'), date(c.commitDate))]),
      ],
    }
  }

  // "Rename branch…" submenu: the local branches pointing at the row's commit.
  const renameItem = (row: GraphRow): MenuItem[] => {
    const refs = (row.commit.refs ?? []).filter(r => r.kind === 'branch')
    if (refs.length === 0) return []
    return [{
      label: t('history.menu.renameBranch'), icon: <BranchRegular />, onClick: () => {},
      children: refs.map(r => ({ label: r.name, icon: <BranchRegular />, onClick: () => setDlg({ kind: 'renameBranch', branch: r.name }) })),
    }]
  }

  // "Verify signature…" submenu: the tags on the row's commit.
  const verifyTagItem = (row: GraphRow): MenuItem[] => {
    const tags = (row.commit.refs ?? []).filter(r => r.kind === 'tag')
    if (tags.length === 0) return []
    return [{
      label: t('history.menu.verifySignature'), icon: <TagRegular />, onClick: () => {},
      children: tags.map(r => ({ label: r.name, icon: <TagRegular />, onClick: () => setDlg({ kind: 'verifyTag', tag: r.name }) })),
    }]
  }

  // "Delete tag" submenu: the tags on the row's commit (Git Extensions style).
  const deleteTagItem = (row: GraphRow): MenuItem[] => {
    const tags = (row.commit.refs ?? []).filter(r => r.kind === 'tag')
    if (tags.length === 0) return []
    return [{
      label: t('history.menu.deleteTag'), icon: <DeleteRegular />, danger: true, onClick: () => {},
      children: tags.map(r => ({ label: r.name, icon: <TagRegular />, onClick: () => setDlg({ kind: 'deleteTag', tag: r.name }) })),
    }]
  }

  const own = (r: GraphRow) => settings.graphHighlightOwn && myEmail !== '' && r.commit.authorEmail.toLowerCase() === myEmail

  const multiSet = useMemo(() => new Set(multi), [multi])

  // What a script run gets: the Shift+click range, else the selected row (stash rows are not commits to run on).
  const scripts = useScripts()
  const stashHashes = useMemo(() => new Set(rows.filter(r => r.commit.refs?.some(x => x.kind === 'stash')).map(r => r.commit.hash)), [rows])
  const scriptHashes = useMemo(() => {
    const picked = multi.length > 1 ? multi : selected ? [selected] : []
    return picked.filter(h => !stashHashes.has(h))
  }, [multi, selected, stashHashes])
  useEffect(() => {
    setScriptSelection(root, scriptHashes)
    return () => setScriptSelection(root, [])
  }, [root, scriptHashes])
  const runScriptItem = (row: GraphRow): MenuItem[] => {
    const list = scripts.filter(x => x.enabled && x.inGrid)
    if (list.length === 0 || stashHashes.has(row.commit.hash)) return []
    const h = row.commit.hash
    const hashes = multi.length > 1 && multiSet.has(h) ? scriptHashes : [h]
    return [{ label: t('history.menu.runScript'), icon: <PlayRegular />, onClick: () => {}, children: list.map(x => ({ label: x.name, shortcut: x.hotkey || undefined, onClick: () => requestScriptRun(x, hashes) })) }]
  }
  const graphW = Math.min(maxLanes, 24) * LANE_W + 4

  return (
    <div className="history">
      <HistoryFilterBar quick={quick} onQuick={setQuick} adv={adv} onAdv={setAdv} allRefs={allRefs} onAllRefs={setAllRefs}
                        pathFilter={pathFilter} onPathFilter={setPathFilter} onClearPath={() => setPathFilter('')}
                        loading={loading} inputRef={searchRef}
                        compareChip={compare && (
                          <span className="history-compare-chip" title={t('history.chip.title')}>
                            <BranchCompareRegular /> {t('history.chip.comparing', {
                              base: mergeBaseShown ? t('history.compare.mergeBaseAt', { hash: mergeBaseShown.slice(0, 8) }) : compare.base.slice(0, 8),
                              target: compare.target ? compare.target.slice(0, 8) : t('history.compare.workingDirectory'),
                            })}
                            <Button size="small" appearance="transparent" icon={<DismissRegular />} aria-label={t('history.chip.dismiss')} onClick={() => setCmp(null)} />
                          </span>)} />
      <div className="history-list" tabIndex={0} onKeyDown={onKeyDown} ref={listRef}>
        <div className="history-header">
          <div style={{ width: graphW }}>{t('history.header.graph')}</div>
          {(buildOn || buildProblem) && (
            <div className="history-c-build" role="img" aria-label={t('history.build.label')} onContextMenu={e => { if (buildOn) { e.preventDefault(); setBuildMenu({ x: e.clientX, y: e.clientY }) } }}>
              {buildProblem
                ? <Tooltip content={buildProblem} relationship="description">
                    <button type="button" className="build-warn" aria-label={t('history.build.problemRefresh', { problem: buildProblem })} onClick={build.refresh}><WarningRegular /></button>
                  </Tooltip>
                : <span title={t('history.build.label')} />}
            </div>)}
          <div className="history-c-subject">{t('history.header.message')}</div>
          <div className="history-c-author">{t('history.header.author')}</div><div className="history-c-date">{t('history.header.date')}</div><div className="history-c-hash">{t('history.header.hash')}</div>
        </div>
        <div className="history-scroll" ref={scroller} onScroll={e => setScrollTop(e.currentTarget.scrollTop)}>
          {error && <div className="history-empty">{error}</div>}
          {!error && !loading && rows.length === 0 && <div className="history-empty">{t('history.rangeDiff.noCommits')}</div>}
          <div style={{ height: total, position: 'relative' }}>
            {rows.slice(first, last).map((r, k) => {
              const i = first + k, c = r.commit
              const date = new Date(c.authorDate * 1000).toLocaleString()
              return (
                <div key={c.hash} className={`history-row${c.hash === selected ? ' selected' : ''}${multiSet.has(c.hash) ? ' multi' : ''}${compare && c.hash === compare.target ? ' compare' : ''}${own(r) ? ' own' : ''}${relatives && !relatives.has(c.hash) ? ' nonrel' : ''}${c.unreachable ? ' unreachable' : ''}`}
                     style={{ top: i * ROW_H, height: ROW_H }}
                     onMouseDown={e => {
                       ctxPrev.current = e.button === 2 ? selectedRef.current : undefined
                       if (e.button === 0 && e.shiftKey && selectedRef.current) {
                         setMulti(rangeHashes(rowsRef.current, selectedRef.current, c.hash)); return
                       }
                       if (e.button === 2 && multiSet.has(c.hash) && multi.length > 1) return // keep the range for its menu
                       if (e.button === 0 && (e.ctrlKey || e.metaKey) && selectedRef.current && selectedRef.current !== c.hash) {
                         setCmp({ base: selectedRef.current, target: c.hash }); return
                       }
                       if (e.button === 0) setCmp(null)
                       if (e.button === 0 || e.button === 2) choose(c.hash)
                     }}
                     onContextMenu={e => {
                       e.preventDefault()
                       const prev = ctxPrev.current !== undefined ? ctxPrev.current : selectedRef.current
                       ctxPrev.current = undefined
                       if (!(multiSet.has(c.hash) && multi.length > 1)) choose(c.hash)
                       setMenu({ x: e.clientX, y: e.clientY, row: r, prev })
                     }}>
                  <div style={{ width: graphW, flex: 'none', overflow: 'hidden' }}><GraphCell row={r} width={Math.max(graphW, r.lanes * LANE_W)} dim={c.unreachable} /></div>
                  {(buildOn || buildProblem) && (() => {
                    const bs = build.statuses[c.hash]
                    return (
                      <div className="history-c-build" title={bs ? `${t(`build.state.${bs.state in STATE_LABEL ? bs.state : 'unknown'}`)}${bs.summary ? `: ${bs.summary}` : ''}` : undefined}
                           onClick={e => { if (buildOn && !(e.shiftKey || e.ctrlKey || e.metaKey)) { setTabReq(q => ({ tab: 'build', seq: (q?.seq ?? 0) + 1 })) } }}>
                        {bs && buildOn && <BuildStatusIcon state={bs.state} />}
                      </div>)
                  })()}
                  <div className="history-c-subject" title={c.body ? `${c.subject}\n\n${c.body}` : c.subject}>
                    <RefLabels refs={c.refs} currentBranch={status && !status.detached ? status.branch : undefined} />
                    <span className="history-subject">{c.subject}</span>
                    {c.notes && <span className="history-note" title={c.notes}><NoteRegular /></span>}
                  </div>
                  <div className="history-c-author"><Avatar name={c.authorName} email={c.authorEmail} px={16} /><span className="history-c-author-name">{c.authorName}</span></div>
                  <div className="history-c-date" title={date}>{settings.relativeDates ? relativeDate(c.authorDate, Date.now()) : date}</div>
                  <div className="history-c-hash">{c.shortHash}</div>
                </div>
              )
            })}
          </div>
        </div>
        {qs && <div className={`history-quicksearch${qsMiss ? ' miss' : ''}`}>{t('history.quickSearch', { text: qs })}</div>}
      </div>
      <Splitter dir="row" size={bottomH} onChange={setBottomH} initial={bottomInit} min={120} minRest={140} after />
      <div className="history-bottom" style={{ height: bottomH }}>{compare
        ? <ComparePanel key={`${compare.base}\0${compare.target}`} base={compare.base} target={compare.target} onSelectHash={select} onClose={() => setCmp(null)} onMergeBase={setMergeBaseShown}
                        onSwap={() => setCmp({ base: compare.target, target: compare.base })}
                        onRangeDiff={() => setDlg({ kind: 'rangeDiff', a: compare.base, b: compare.target })} />
        : <CommitDetails hash={selected} onSelectHash={select} onFilterPath={setPathFilter}
                       buildEnabled={buildOn} tabRequest={tabReq} onBuildRefresh={build.refresh} />}</div>

      {buildMenu && <ContextMenu x={buildMenu.x} y={buildMenu.y} onClose={() => setBuildMenu(null)}
                                items={[{ label: t('history.build.refresh'), icon: <ArrowResetRegular />, onClick: build.refresh }]} />}
      {menu && <ContextMenu x={menu.x} y={menu.y} items={menuItems(menu.row, menu.prev)} onClose={() => setMenu(null)} />}
      {dlg?.kind === 'branch' && <CreateBranchDialog start={dlg.hash} onClose={() => setDlg(null)} />}
      {dlg?.kind === 'tag' && <CreateTagDialog hash={dlg.hash} onClose={() => setDlg(null)} />}
      {dlg?.kind === 'push' && <PushDialog initial={{ commit: dlg.hash }} onClose={() => setDlg(null)} />}
      {/* English: opOutcome builds an English sentence (the `Merge …` label of op) */}
      {dlg?.kind === 'merge' && <MergeDialog branch={dlg.target} label={dlg.label} current={status?.detached ? undefined : status?.branch}
        onClose={() => setDlg(null)} onSubmit={o => { setDlg(null); void op(() => api.merge(o), `Merge ${dlg.label}`, res => mergeOutcome(res, dlg.label, o.noCommit || o.squash)) }} />}
      {dlg?.kind === 'cherryPick' && <CherryPickDialog commits={dlg.commits} onClose={() => setDlg(null)} onDone={() => setMulti([])} />}
      {dlg?.kind === 'revert' && <RevertDialog commits={dlg.commits} onClose={() => setDlg(null)} onDone={() => setMulti([])} />}
      {dlg?.kind === 'reset' && <ResetDialog hash={dlg.hash} onClose={() => setDlg(null)} />}
      {dlg?.kind === 'deleteBranch' && <DeleteBranchDialog name={dlg.name} remote={dlg.remote} autoStart={dlg.autoStart} onClose={() => setDlg(null)} />}
      {dlg?.kind === 'deleteTag' && <DeleteTagDialog tag={dlg.tag} onClose={() => setDlg(null)} />}
      {dlg?.kind === 'renameBranch' && <RenameBranchDialog branch={dlg.branch} onClose={() => setDlg(null)} />}
      {dlg?.kind === 'verifyTag' && <VerifyTagDialog tag={dlg.tag} onClose={() => setDlg(null)} />}
      {dlg?.kind === 'rebase' && <RebaseDialog initialTarget={dlg.upstream} onClose={() => setDlg(null)} />}
      {dlg?.kind === 'interactive' && <InteractiveRebaseDialog opts={dlg.opts} todo={dlg.todo} title={dlg.title} fixupAmend={features.fixupAmend} onClose={() => setDlg(null)} />}
      {dlg?.kind === 'reword' && <RewordDialog hash={dlg.hash} onClose={() => setDlg(null)} />}
      {dlg?.kind === 'fixupMsg' && <FixupMessageDialog hash={dlg.hash} kind={dlg.fixup} onClose={() => setDlg(null)} />}
      {dlg?.kind === 'checkoutRemote' && <CheckoutRemoteDialog remoteRef={dlg.ref} onClose={() => setDlg(null)} />}
      {dlg?.kind === 'checkoutCommit' && <CheckoutCommitDialog hash={dlg.hash} onClose={() => setDlg(null)} />}
      {dlg?.kind === 'dropStash' && (
        <Dialog title={t('history.stash.dropTitle')} onClose={() => setDlg(null)} actions={<>
          <Button onClick={() => setDlg(null)}>{t('common.cancel')}</Button>
          <Button appearance="primary" className="btn-danger" onClick={() => {
            const { index, ref } = dlg; setDlg(null)
            dontAskDrop.commit()
            dropStash(index, ref)
          }}>{t('history.stash.dropButton')}</Button></>}>
          <Text block>{t('history.stash.dropConfirm', { ref: dlg.ref })}</Text>
          {dontAskDrop.checkbox && <div style={{ marginTop: 10 }}>{dontAskDrop.checkbox}</div>}
        </Dialog>
      )}
      {dlg?.kind === 'rangeDiff' && <RangeDiffDialog a={dlg.a} b={dlg.b} onClose={() => setDlg(null)}
        onSelectCommit={h => { setCmp(null); void goTo(h) }} />}
      {dlg?.kind === 'formatPatch' && <FormatPatchDialog from={dlg.from} to={dlg.to} single={dlg.single} label={dlg.label} onClose={() => setDlg(null)} />}
      {dlg?.kind === 'bisectStart' && <BisectStartDialog bad={dlg.bad} good={dlg.good} onClose={() => setDlg(null)} />}
      {dlg?.kind === 'bisectRun' && <BisectRunDialog termBad={bisect?.termBad ?? 'bad'} termGood={bisect?.termGood ?? 'good'} onClose={() => setDlg(null)} />}
      {dlg?.kind === 'bisectReset' && <BisectResetConfirm start={bisect?.start ?? ''} onClose={() => setDlg(null)} />}
      {dlg?.kind === 'archive' && <ArchiveDialog rev={dlg.rev} path="" onClose={() => setDlg(null)} />}
      {dlg?.kind === 'goto' && <GoToCommitDialog onClose={() => setDlg(null)} onGo={h => { setDlg(null); void goTo(h) }} />}
    </div>
  )
}

/** Ctrl+Shift+G: select a commit by hash, branch, tag or any revision expression. */
function GoToCommitDialog({ onClose, onGo }: { onClose: () => void; onGo: (hash: string) => void }) {
  const { t } = useTranslation()
  const [rev, setRev] = useState('')
  const [err, setErr] = useState('')
  const go = async () => {
    if (!rev.trim()) return
    try { onGo(await api.resolveCommit(rev)) } catch (e) { setErr(errorMessage(e)) }
  }
  return (
    <Dialog title={t('history.goTo.title')} onClose={onClose} actions={<>
      <Button onClick={onClose}>{t('common.cancel')}</Button>
      <Button appearance="primary" disabled={!rev.trim()} onClick={() => void go()}>{t('history.goTo.go')}</Button></>}>
      <Field label={t('history.goTo.label')} validationMessage={err || undefined}>
        <Input autoFocus value={rev} onChange={(_, d) => { setRev(d.value); setErr('') }} onKeyDown={e => e.key === 'Enter' && void go()} />
      </Field>
    </Dialog>
  )
}

/**
 * Checkout of a remote-tracking branch (Git Extensions' "Checkout remote
 * branch"): create a local branch tracking it (name editable), reset the
 * existing local branch to it, or check it out detached.
 */
function CheckoutRemoteDialog({ remoteRef, onClose }: { remoteRef: string; onClose: () => void }) {
  const { t } = useTranslation()
  const { run, notify, status } = useRepo()
  const checkout = useCheckout()
  const defName = remoteRef.slice(remoteRef.indexOf('/') + 1)
  const [locals, setLocals] = useState<string[] | null>(null)
  const [name, setName] = useState(defName)
  const [mode, setMode] = useState<'create' | 'reset' | 'detach' | 'switch'>('create')
  useEffect(() => {
    api.listBranches().then(bs => {
      const l = bs.filter(b => !b.isRemote).map(b => b.name)
      setLocals(l)
      // An existing local branch of that name: switch to it by default.
      if (l.includes(defName)) setMode('switch')
    }).catch(() => setLocals([]))
  }, [defName])
  const exists = !!locals?.includes(name.trim())
  const ok = locals !== null && (mode === 'detach' || mode === 'switch' || (name.trim() !== '' && (mode === 'reset' || !exists)))
  const go = () => {
    if (!ok) return
    onClose()
    const n = name.trim()
    if (mode === 'switch') { checkout(defName, () => notify(t('history.switchedTo', { name: defName }))); return }
    const before = status?.headHash ?? ''
    void run(async () => {
      await api.checkoutRemoteBranch(remoteRef, n, mode)
      requestSubmoduleAutoUpdate(before)
      notify(mode === 'detach' ? t('history.checkout.detached', { hash: remoteRef }) : t('history.switchedTo', { name: n }))
    })
  }
  return (
    <Dialog title={t('history.remoteCheckout.title', { ref: remoteRef })} onClose={onClose} actions={<>
      <Button onClick={onClose}>{t('common.cancel')}</Button>
      <Button appearance="primary" disabled={!ok} onClick={go}>{t('history.checkout.checkout')}</Button></>}>
      {locals === null ? <Spinner size="tiny" label={t('common.loading')} /> : <>
        <RadioGroup value={mode} onChange={(_, d) => setMode(d.value as typeof mode)}>
          {locals.includes(defName) && <Radio value="switch" label={<Trans i18nKey="history.remoteCheckout.existing" values={{ name: defName }} components={[<b key="name" />]} />} />}
          <Radio value="create" label={t('history.remoteCheckout.create')} />
          <Radio value="reset" label={<Trans i18nKey="history.remoteCheckout.reset" components={[<span key="note" className="muted" />]} />} />
          <Radio value="detach" label={t('history.remoteCheckout.detach')} />
        </RadioGroup>
        {(mode === 'create' || mode === 'reset') && (
          <Field label={t('history.remoteCheckout.localName')} required
                 validationMessage={mode === 'create' && exists ? t('history.remoteCheckout.exists', { name: name.trim() }) : undefined}>
            <Input autoFocus value={name} onChange={(_, d) => setName(d.value)} onKeyDown={e => e.key === 'Enter' && go()} />
          </Field>
        )}
      </>}
    </Dialog>
  )
}
