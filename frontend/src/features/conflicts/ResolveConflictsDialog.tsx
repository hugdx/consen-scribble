import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Button, Spinner, Text, Tooltip } from '@fluentui/react-components'
import {
  ArrowSyncRegular, ArrowCounterclockwiseRegular, CheckmarkRegular, DocumentRegular, FolderOpenRegular, HistoryRegular,
  MergeRegular, OpenRegular, SaveRegular, WarningFilled, ArrowLeftRegular, ArrowRightRegular, ArrowUpRegular, BoxRegular,
} from '@fluentui/react-icons'
import { api, errorMessage, type Conflict, type ConflictFile, type ConflictSideName } from '../../api'
import { ContextMenu, SEP, type MenuItem } from '../../components/ContextMenu'
import { Dialog } from '../../components/Dialog'
import { useRepo } from '../../state/repo'
import { getSettings } from '../../state/settings'
import { MergeEditorDialog } from '../mergeeditor/MergeEditorDialog'
import { unsupportedRoute } from '../mergeeditor/mergeRoute'
import { useConfirm, useDontAskAgain } from '../../state/useConfirm'
import { opOutcome } from '../branches/opOutcome'
import { FileHistoryDialog } from '../history/FileHistoryDialog'
import './conflicts.css'
import { DiffWrapToggle, useDiffWrap } from '../../components/DiffView'
import { useHighlight, useHighlightLang } from '../../components/code/useHighlight'
import { useSelectAll } from '../../components/code/useSelectAll'
import '../../components/code/code.css'

type Sub =
  | { kind: 'deleted'; c: Conflict }          // one side deleted the file: delete or keep modified
  | { kind: 'binary'; c: Conflict }           // binary: keep local, remote or base
  | { kind: 'askSolved'; paths: string[] }    // after the merge tool: is the conflict solved?
  | { kind: 'reset' } | { kind: 'reset2' }    // abort conflict resolution (two confirmations)
  | { kind: 'done' }                          // all conflicts resolved: commit / continue?
  | { kind: 'history'; path: string }
  | { kind: 'editor'; path: string }          // the built-in 3-way merge editor
  | null

const MAX_PREVIEW_LINES = 200_000

/**
 * Git Extensions' "Resolve merge conflicts" dialog: the unresolved files, what
 * happened to each (changed on both sides, deleted on one side, created on
 * both), the local / base / remote versions, choosing a side, the merge tool,
 * rescan and reset. Also shows the working file with its conflict markers.
 */
export function ResolveConflictsDialog({ onClose }: { onClose: () => void }) {
  const { t } = useTranslation()
  const { status, run, notify, refresh } = useRepo()
  const rebasing = status?.state === 'rebasing'
  const [conflicts, setConflicts] = useState<Conflict[] | null>(null)
  const [err, setErr] = useState('')
  const [sel, setSel] = useState<Set<string>>(new Set())
  const anchor = useRef('')
  const [tool, setTool] = useState('')
  const [busy, setBusy] = useState(false)
  const [sub, setSub] = useState<Sub>(null)
  const [menu, setMenu] = useState<{ x: number; y: number } | null>(null)
  const [preview, setPreview] = useState<ConflictFile | null>(null)
  const hadConflicts = useRef(false)
  const askReset = useConfirm('resetHard')
  const dontAskReset = useDontAskAgain('resetHard')

  // GE swaps the ours/theirs names while rebasing: "local" is the branch being rebased onto.
  const ours = rebasing ? 'theirs' : 'ours', theirs = rebasing ? 'ours' : 'theirs'
  const sideLabel: Record<ConflictSideName, string> = {
    local: `Local/current (${ours})`, base: 'Base', remote: `Remote/incoming (${theirs})`,
  }
  const sideTip: Record<ConflictSideName, string> = rebasing
    ? { local: 'Take only the changes from the branch you are rebasing onto', remote: 'Take only the changes from the branch you are rebasing', base: 'Take no changes and revert to base content!' }
    : { local: 'Take only the changes from the current branch', remote: 'Take only the changes from the branch you are merging', base: 'Take no changes and revert to base content!' }

  const load = useCallback(async () => {
    try {
      const list = await api.listConflicts()
      setErr('')
      setConflicts(list)
      if (list.length > 0) hadConflicts.current = true
      setSel(prev => {
        const keep = new Set([...prev].filter(p => list.some(c => c.path === p)))
        if (keep.size === 0 && list.length > 0) keep.add(list[0].path)
        return keep
      })
      if (list.length === 0 && hadConflicts.current) setSub({ kind: 'done' })
    } catch (e) { setErr(errorMessage(e)); setConflicts([]) }
  }, [])

  useEffect(() => { void load(); api.mergeToolName().then(setTool).catch(() => setTool('')) }, [load])

  const selected = useMemo(() => (conflicts ?? []).filter(c => sel.has(c.path)), [conflicts, sel])
  const single = selected.length === 1 ? selected[0] : null

  useEffect(() => {
    setPreview(null)
    if (!single || single.submodule) return
    let live = true
    api.readConflictFile(single.path).then(f => live && setPreview(f)).catch(() => live && setPreview(null))
    return () => { live = false }
  }, [single?.path, conflicts]) // eslint-disable-line react-hooks/exhaustive-deps

  /** Runs a mutation, then rescans and refreshes the app. */
  const act = async (fn: () => Promise<unknown>, ok?: string) => {
    setBusy(true)
    const res = await run(async () => { await fn(); return true })
    setBusy(false)
    if (res && ok) notify(ok)
    await load()
  }

  const choose = (side: ConflictSideName, items = selected) => {
    const paths = items.filter(c => side !== 'base' || c.base.exists).map(c => c.path)
    if (paths.length === 0) { notify('There is no base revision for the selected file(s).', 'error'); return }
    void act(() => api.resolveConflictsWith(paths, side))
  }
  const markSolved = (paths = selected.map(c => c.path)) => paths.length && act(() => api.markConflictsResolved(paths))

  const runTool = async (paths: string[]) => {
    if (!tool) { notify('There is no mergetool configured.\nSet one with: git config --global merge.tool <tool>', 'error'); return }
    setBusy(true)
    try { await api.runMergeTool(paths) } catch (e) { notify(errorMessage(e), 'error') }
    setBusy(false)
    const left = (await api.listConflicts().catch(() => [] as Conflict[])).filter(c => paths.length === 0 || paths.includes(c.path))
    refresh()
    await load()
    if (left.length > 0 && paths.length > 0) setSub({ kind: 'askSolved', paths: left.map(c => c.path) })
  }

  /** "Merge" button / double-click: the right action for the kind of conflict (the `mergeEditor` setting decides for text). */
  const merge = (c: Conflict | null) => {
    if (!c) return
    if (!c.local.exists || !c.remote.exists) setSub({ kind: 'deleted', c })
    else if (preview?.binary && preview.path === c.path) setSub({ kind: 'binary', c })
    else if (getSettings().mergeEditor === 'builtin' && !c.submodule) setSub({ kind: 'editor', path: c.path })
    else void runTool([c.path])
  }

  /** "Open in <tool>": always the external tool, except for the deleted and binary dialogs. */
  const openExternal = (c: Conflict | null) => {
    if (!c) return
    if (!c.local.exists || !c.remote.exists) setSub({ kind: 'deleted', c })
    else if (preview?.binary && preview.path === c.path) setSub({ kind: 'binary', c })
    else void runTool([c.path])
  }

  /** The editor found a binary or deleted file: close it and open that conflict's own dialog. */
  const editorPath = sub?.kind === 'editor' ? sub.path : ''
  const editorUnsupported = useCallback((reason: string) => {
    const c = (conflicts ?? []).find(x => x.path === editorPath)
    const route = unsupportedRoute(reason)
    if (c && route === 'binary') setSub({ kind: 'binary', c })
    else if (c && route === 'deleted') setSub({ kind: 'deleted', c })
    else {
      setSub(null)
      notify(t('mergeEditor.conflictGone', { path: editorPath }), 'error')
    }
  }, [conflicts, editorPath, notify, t])

  const describe = (c: Conflict): string => {
    const b = c.base.exists, l = c.local.exists, r = c.remote.exists
    if (b && l && r) return `The file has been changed both locally (${ours}) and remotely (${theirs}). Merge the changes.`
    if (!b && l && r) return `A file with the same name has been created locally (${ours}) and remotely (${theirs}). Choose the file you want to keep or merge the files.`
    if (b && !l && r) return `The file has been deleted locally (${ours}) and modified remotely (${theirs}). Choose to delete the file or keep the modified version.`
    if (b && l && !r) return `The file has been modified locally (${ours}) and deleted remotely (${theirs}). Choose to delete the file or keep the modified version.`
    return 'Select file'
  }

  const sideText = (c: Conflict, side: ConflictSideName) => {
    const s = c[side]
    if (!s.exists) return side === 'base' ? 'no base' : 'deleted'
    return c.submodule ? `${c.path} @${s.hash.slice(0, 8)}` : c.path
  }

  // ---- list selection (click, Ctrl/Cmd+click, Shift+click) ----
  const onRowClick = (e: React.MouseEvent, c: Conflict) => {
    const list = conflicts ?? []
    if (e.shiftKey && anchor.current) {
      const a = list.findIndex(x => x.path === anchor.current), b = list.findIndex(x => x.path === c.path)
      const [lo, hi] = a < b ? [a, b] : [b, a]
      setSel(new Set(list.slice(lo, hi + 1).map(x => x.path)))
      return
    }
    anchor.current = c.path
    if (e.ctrlKey || e.metaKey) setSel(prev => { const n = new Set(prev); if (n.has(c.path)) n.delete(c.path); else n.add(c.path); return n })
    else setSel(new Set([c.path]))
  }

  const onKeyDown = (e: React.KeyboardEvent) => {
    const list = conflicts ?? []
    const mod = e.ctrlKey || e.metaKey
    if (mod && (e.key === '1' || e.key === '2' || e.key === '3')) {
      e.preventDefault()
      choose(e.key === '1' ? 'local' : e.key === '2' ? 'remote' : 'base')
    } else if (mod && e.key.toLowerCase() === 'a') {
      e.preventDefault(); setSel(new Set(list.map(c => c.path)))
    } else if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault()
      const i = list.findIndex(c => c.path === anchor.current || sel.has(c.path))
      const n = list[Math.min(list.length - 1, Math.max(0, i + (e.key === 'ArrowDown' ? 1 : -1)))]
      if (n) { anchor.current = n.path; setSel(new Set([n.path])) }
    } else if (e.key === 'Enter') { e.preventDefault(); merge(single) }
    else if (!mod && !e.altKey && !e.shiftKey) {
      // Git Extensions' FormResolveConflicts keys.
      const k = e.key.toLowerCase()
      if (k === 'l' || k === 'r' || k === 'b') { e.preventDefault(); choose(k === 'l' ? 'local' : k === 'r' ? 'remote' : 'base') }
      else if (k === 'm') { e.preventDefault(); merge(single) }
    }
  }

  // F5 rescans (instead of refreshing the main window) while no sub-dialog is open.
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== 'F5' || sub) return
      e.preventDefault(); e.stopPropagation()
      void load()
    }
    window.addEventListener('keydown', onKey, true)
    return () => window.removeEventListener('keydown', onKey, true)
  }, [sub, load])

  // ---- context menu: Git Extensions' items and order ----
  const menuItems = (): MenuItem[] => {
    const one = !!single
    const has = (side: ConflictSideName) => !!single?.[side].exists
    const sideItems = (verb: string, icon: React.ReactElement, fn: (side: ConflictSideName) => void): MenuItem[] =>
      (['local', 'remote', 'base'] as ConflictSideName[]).map(side => ({
        label: `${verb} ${side}`, icon, disabled: !one || !has(side), onClick: () => fn(side),
      }))
    return [
      { label: 'Merge', icon: <MergeRegular />, bold: true, shortcut: 'M', disabled: !one, onClick: () => merge(single) },
      { label: tool ? `Open in ${tool}` : 'Open in mergetool', icon: <OpenRegular />, disabled: !one, onClick: () => openExternal(single) },
      { label: 'Mark conflict as solved', icon: <CheckmarkRegular />, disabled: selected.length === 0, onClick: () => { void markSolved() } },
      SEP,
      { label: `Choose ${sideLabel.local.toLowerCase()}`, icon: <ArrowLeftRegular />, shortcut: 'L', disabled: selected.length === 0, onClick: () => choose('local') },
      { label: `Choose ${sideLabel.remote.toLowerCase()}`, icon: <ArrowRightRegular />, shortcut: 'R', disabled: selected.length === 0, onClick: () => choose('remote') },
      { label: 'Choose base', icon: <ArrowUpRegular />, shortcut: 'B', disabled: selected.length === 0 || !selected.some(c => c.base.exists), onClick: () => choose('base') },
      SEP,
      ...sideItems('Open', <OpenRegular />, side => { api.openConflictSide(single!.path, side).catch(e => notify(errorMessage(e), 'error')) }),
      SEP,
      ...sideItems('Save', <SaveRegular />, side => {
        api.saveConflictSideAs(single!.path, side).then(f => f && notify(`Saved to ${f}`)).catch(e => notify(errorMessage(e), 'error'))
      }).map(m => ({ ...m, label: m.label + ' as…' })),
      SEP,
      { label: 'Open', icon: <DocumentRegular />, disabled: !one || !preview?.exists, onClick: () => { api.openWorkingFile(single!.path).catch(e => notify(errorMessage(e), 'error')) } },
      { label: 'Show in folder', icon: <FolderOpenRegular />, disabled: !one || !preview?.exists, onClick: () => { api.showInFolder(single!.path).catch(e => notify(errorMessage(e), 'error')) } },
      SEP,
      { label: 'File history', icon: <HistoryRegular />, disabled: !one, onClick: () => setSub({ kind: 'history', path: single!.path }) },
    ]
  }

  const closeSub = () => setSub(null)
  const doReset = async () => {
    // Abort the merge / rebase / cherry-pick / revert in progress, else reset --hard.
    const ok = await run(async () => {
      if (status && status.state !== 'normal') await api.abortOperation()
      else await api.resetTo('HEAD', 'hard')
      return true
    })
    if (ok) { notify('Conflict resolution aborted'); onClose() }
  }
  let subDialog: React.ReactNode = null
  switch (sub?.kind) {
    case 'deleted': {
      const c = sub.c, localMissing = !c.local.exists
      const text = localMissing
        ? `File ${c.path} does not have a local revision.\nThe file has been deleted locally (${ours}) but modified remotely (${theirs}).\n\nChoose to delete the file or keep the modified version.`
        : `File ${c.path} does not have a remote revision.\nThe file has been modified locally (${ours}) but deleted remotely (${theirs}).\n\nChoose to delete the file or keep the modified version.`
      subDialog = (
        <Dialog title="Solve merge conflict" onClose={closeSub} actions={<>
          <Button onClick={closeSub}>Cancel</Button>
          <Button onClick={() => { closeSub(); choose(localMissing ? 'local' : 'remote', [c]) }}>Delete file</Button>
          <Button appearance="primary" onClick={() => { closeSub(); choose(localMissing ? 'remote' : 'local', [c]) }}>Keep modified</Button></>}>
          <Text className="pre-wrap">{text}</Text>
        </Dialog>
      )
      break
    }
    case 'binary': {
      const c = sub.c
      subDialog = (
        <Dialog title="Solve merge conflict" onClose={closeSub} actions={<>
          <Button onClick={closeSub}>Cancel</Button>
          {c.base.exists && <Button onClick={() => { closeSub(); choose('base', [c]) }}>Keep base file</Button>}
          <Button onClick={() => { closeSub(); choose('remote', [c]) }}>Choose remote</Button>
          <Button appearance="primary" onClick={() => { closeSub(); choose('local', [c]) }}>Choose local</Button></>}>
          <Text className="pre-wrap">{`File (${c.path}) appears to be a binary file.\nChoose to keep the local (${ours}), remote (${theirs}) or base file.`}</Text>
        </Dialog>
      )
      break
    }
    case 'askSolved':
      subDialog = (
        <Dialog title="Conflict solved?" onClose={closeSub} actions={<>
          <Button onClick={closeSub}>No</Button>
          <Button appearance="primary" onClick={() => { const p = sub.paths; closeSub(); void markSolved(p) }}>Yes</Button></>}>
          <Text>Is the merge conflict solved?</Text>
        </Dialog>
      )
      break
    case 'reset':
      subDialog = (
        <Dialog title="Reset" onClose={closeSub} actions={<>
          <Button onClick={closeSub}>No</Button>
          <Button appearance="primary" onClick={() => setSub({ kind: 'reset2' })}>Yes</Button></>}>
          <Text className="pre-wrap">{'You can abort the current conflict resolution by resetting hard.\nAll changes since the last commit will be deleted.\n\nDo you want to reset the changes?'}</Text>
        </Dialog>
      )
      break
    case 'reset2':
      subDialog = (
        <Dialog title="WARNING!" onClose={closeSub} actions={<>
          <Button onClick={closeSub}>No</Button>
          <Button appearance="primary" className="btn-danger" onClick={() => { dontAskReset.commit(); closeSub(); void doReset() }}>Yes, delete all changes</Button></>}>
          <Text block className="pre-wrap">{'Are you sure you want to DELETE all changes?\n\nThis action cannot be made undone.'}</Text>
          {dontAskReset.checkbox && <div style={{ marginTop: 10 }}>{dontAskReset.checkbox}</div>}
        </Dialog>
      )
      break
    case 'done': {
      const state = status?.state ?? 'normal'
      const cont = async () => {
        onClose()
        const res = await run(() => api.continueOperation())
        if (res && !res.success) notify(res.conflicts.length ? `${res.conflicts.length} new conflicted file(s).` : (res.output || 'Could not continue'), 'error')
        else if (res && res.conflicts.length > 0) notify(opOutcome(res, 'Continue').text, 'error') // autostash re-apply conflicted
        else if (res) notify(state === 'merging' ? 'Merge committed' : 'Continued')
      }
      const text = state === 'merging' ? 'All merge conflicts are resolved, you can commit.\nDo you want to commit now?'
        : state === 'rebasing' ? 'All merge conflicts are resolved.\nYou are in the middle of a rebase, continue rebase?'
        : state === 'applying' ? 'All merge conflicts are resolved.\nContinue applying patches?'
        : state === 'normal' ? 'All merge conflicts are resolved.'
        : `All merge conflicts are resolved.\nContinue the ${state.replace('-ing', '')}?`
      subDialog = (
        <Dialog title={state === 'merging' ? 'Commit' : 'Conflicts resolved'} onClose={onClose} actions={state === 'normal'
          ? <Button appearance="primary" onClick={onClose}>OK</Button>
          : <><Button onClick={onClose}>Later</Button><Button appearance="primary" onClick={cont}>{state === 'merging' ? 'Commit' : 'Continue'}</Button></>}>
          <Text className="pre-wrap">{text}</Text>
        </Dialog>
      )
      break
    }
    case 'history':
      subDialog = <FileHistoryDialog path={sub.path} isDir={false} rev="HEAD" onClose={closeSub} />
      break
    case 'editor': {
      const p = sub.path
      subDialog = <MergeEditorDialog path={p} onClose={closeSub}
        onSaved={() => { closeSub(); refresh(); void load() }}
        onExternal={() => { closeSub(); void runTool([p]) }}
        onUnsupported={editorUnsupported} />
      break
    }
  }

  const list = conflicts ?? []
  return (
    <Dialog xwide title="Resolve merge conflicts" onClose={onClose} actions={<>
      {busy && <Spinner size="tiny" />}
      <Button icon={<MergeRegular />} disabled={busy || !single} onClick={() => openExternal(single)}>{tool ? `Open in ${tool}` : 'Open in mergetool'}</Button>
      <Button icon={<MergeRegular />} disabled={busy || list.length === 0} onClick={() => runTool([])}>Start mergetool</Button>
      <Button icon={<ArrowSyncRegular />} disabled={busy} title="F5" onClick={() => { void load() }}>Rescan merge conflicts</Button>
      <Button icon={<ArrowCounterclockwiseRegular />} className="btn-danger-text" disabled={busy}
              // Unresolved conflicts are uncommitted changes, so the dirty lock of resetHard always asks here (the two steps stay).
              onClick={() => askReset(() => setSub({ kind: 'reset' }), () => { void doReset() }, true)}>Reset</Button>
      <Button appearance="primary" onClick={onClose}>Close</Button></>}>
      <div className="rc">
        <div className="rc-left">
          <Text weight="semibold">Unresolved merge conflicts</Text>
          <div className="rc-list" tabIndex={0} onKeyDown={onKeyDown}
               onContextMenu={e => { e.preventDefault(); if (selected.length) setMenu({ x: e.clientX, y: e.clientY }) }}>
            {conflicts === null && <div className="rc-empty"><Spinner size="tiny" label="Loading…" /></div>}
            {err && <div className="rc-empty">{err}</div>}
            {conflicts && !err && list.length === 0 && <div className="rc-empty">There are no unresolved merge conflicts.</div>}
            {list.map(c => (
              <div key={c.path} className={`rc-row${sel.has(c.path) ? ' selected' : ''}`} title={c.path}
                   onMouseDown={e => { if (e.button === 0) onRowClick(e, c); else if (e.button === 2 && !sel.has(c.path)) { anchor.current = c.path; setSel(new Set([c.path])) } }}
                   onDoubleClick={() => merge(c)}>
                {c.submodule ? <BoxRegular className="rc-icon" /> : <WarningFilled className="rc-icon rc-warn" />}
                <span className="rc-name">{c.path.slice(c.path.lastIndexOf('/') + 1)}</span>
                <span className="rc-dir">{c.path.includes('/') ? c.path.slice(0, c.path.lastIndexOf('/')) : ''}</span>
                <span className="rc-kind">{kindBadge(c)}</span>
              </div>
            ))}
          </div>
          <div className="rc-detail">
            <div className="rc-desc">
              <WarningFilled className="rc-warn" />
              <Text className="pre-wrap">{single ? describe(single) : selected.length > 1 ? `${selected.length} files selected` : 'Select file'}</Text>
              <Button size="small" appearance="primary" icon={<MergeRegular />} disabled={busy || !single} onClick={() => merge(single)}>Merge</Button>
              <Button size="small" icon={<OpenRegular />} disabled={busy || !single} onClick={() => openExternal(single)}>{tool ? `Open in ${tool}` : 'Open in mergetool'}</Button>
            </div>
            <table className="rc-sides"><tbody>
              {(['local', 'base', 'remote'] as ConflictSideName[]).map(side => (
                <tr key={side}>
                  <th>{sideLabel[side]}</th>
                  <td className={single && !single[side].exists ? 'muted' : undefined}>{single ? sideText(single, side) : ''}</td>
                  <td className="rc-side-actions">
                    <Tooltip content={sideTip[side]} relationship="description">
                      <Button size="small" disabled={busy || selected.length === 0 || (side === 'base' && !selected.some(c => c.base.exists))}
                              onClick={() => choose(side)}>Choose {side}</Button>
                    </Tooltip>
                    <Tooltip content={`Open ${side} version`} relationship="label">
                      <Button size="small" appearance="subtle" icon={<OpenRegular />} disabled={!single || !single[side].exists}
                              onClick={() => { api.openConflictSide(single!.path, side).catch(e => notify(errorMessage(e), 'error')) }} />
                    </Tooltip>
                    <Tooltip content={`Save ${side} version as…`} relationship="label">
                      <Button size="small" appearance="subtle" icon={<SaveRegular />} disabled={!single || !single[side].exists}
                              onClick={() => { api.saveConflictSideAs(single!.path, side).then(f => f && notify(`Saved to ${f}`)).catch(e => notify(errorMessage(e), 'error')) }} />
                    </Tooltip>
                  </td>
                </tr>
              ))}
            </tbody></table>
            <div className="rc-mark">
              <Button size="small" icon={<CheckmarkRegular />} disabled={busy || selected.length === 0} onClick={() => { void markSolved() }}>Mark conflict as solved</Button>
              <span className="muted">Edit the working file by hand (remove the markers), then mark it solved.</span>
            </div>
          </div>
        </div>
        <div className="rc-right">
          <ConflictPreview conflict={single} file={preview} />
        </div>
      </div>
      {menu && <ContextMenu x={menu.x} y={menu.y} items={menuItems()} onClose={() => setMenu(null)} />}
      {subDialog}
    </Dialog>
  )
}

function kindBadge(c: Conflict): string {
  const b = c.base.exists, l = c.local.exists, r = c.remote.exists
  if (b && l && r) return 'both modified'
  if (!b && l && r) return 'both added'
  if (b && !l && r) return 'deleted by us'
  if (b && l && !r) return 'deleted by them'
  if (!l) return 'added by them'
  if (!r) return 'added by us'
  return ''
}

/** The working file with conflict blocks coloured: ours, base (diff3) and theirs. */
function ConflictPreview({ conflict, file }: { conflict: Conflict | null; file: ConflictFile | null }) {
  const lines = useMemo(() => {
    if (!file?.text) return []
    const all = file.text.replace(/\n$/, '').split('\n')
    let zone: '' | 'ours' | 'base' | 'theirs' = ''
    return all.slice(0, MAX_PREVIEW_LINES).map(t => {
      let cls: string = zone
      if (t.startsWith('<<<<<<<')) { zone = 'ours'; cls = 'marker' }
      else if (t.startsWith('|||||||') && zone) { zone = 'base'; cls = 'marker' }
      else if (t.startsWith('=======') && zone) { zone = 'theirs'; cls = 'marker' }
      else if (t.startsWith('>>>>>>>') && zone) { zone = ''; cls = 'marker' }
      return { t, cls }
    })
  }, [file])
  const [wrap] = useDiffWrap()
  const texts = useMemo(() => lines.map(l => l.t), [lines])
  const lang = useHighlightLang(conflict?.path ?? '', texts)
  // Long files are rendered STEP lines at a time (more when the end comes into view).
  const STEP = 1000
  const [limit, setLimit] = useState(STEP)
  const [pendingJump, setPendingJump] = useState(-1)
  useEffect(() => { setLimit(STEP) }, [file])
  const html = useHighlight(texts, lang, [0, Math.min(limit, texts.length)])
  const selAll = useSelectAll(() => file?.text ?? '', file)
  const sentinel = useRef<HTMLDivElement>(null)
  useEffect(() => {
    const el = sentinel.current
    if (!el || limit >= lines.length) return
    const io = new IntersectionObserver(es => { if (es.some(e => e.isIntersecting)) setLimit(l => l + STEP) }, { rootMargin: '600px' })
    io.observe(el)
    return () => io.disconnect()
  }, [limit, lines.length])
  const blocks = useMemo(() => lines.filter(l => l.cls === 'marker' && l.t.startsWith('<<<<<<<')).length, [lines])
  const box = useRef<HTMLDivElement>(null)
  const jump = (dir: 1 | -1) => {
    const el = box.current
    if (!el) return
    const marks = [...el.querySelectorAll<HTMLElement>('.rc-start')]
    const top = el.scrollTop + 4
    const next = dir > 0 ? marks.find(m => m.offsetTop > top) : [...marks].reverse().find(m => m.offsetTop < top - 8)
    if (next) { el.scrollTop = next.offsetTop - 8; return }
    if (dir > 0 && limit < lines.length) {
      // The next conflict is past the rendered lines: render up to it, then scroll.
      const i = lines.findIndex((l, k) => k >= limit && l.cls === 'marker' && l.t.startsWith('<<<<<<<'))
      if (i >= 0) { setLimit(i + STEP); setPendingJump(i) }
    }
  }
  useEffect(() => {
    if (pendingJump < 0) return
    const row = box.current?.querySelector<HTMLElement>(`[data-line="${pendingJump}"]`)
    if (row && box.current) box.current.scrollTop = row.offsetTop - 8
    setPendingJump(-1)
  }, [pendingJump, limit])

  if (!conflict) return <div className="rc-empty">Select a file to see its conflicts</div>
  if (conflict.submodule) return <div className="rc-empty">Submodule {conflict.path}: choose the local or remote commit.</div>
  if (!file) return <div className="rc-empty"><Spinner size="tiny" label="Loading…" /></div>
  if (!file.exists) return <div className="rc-empty">{conflict.path} is deleted in the working directory.</div>
  if (file.tooLarge) return <div className="rc-empty">{conflict.path} is too large to display.</div>
  if (file.binary) return <div className="rc-empty">{conflict.path} is a binary file. Choose the local, remote or base version.</div>
  return (
    <div className="rc-preview">
      <div className="rc-preview-bar">
        <Text size={200} className="mono">{conflict.path}</Text>
        <span className="spacer" />
        <span className="muted">{blocks} conflict{blocks === 1 ? '' : 's'}</span>
        <Button size="small" appearance="subtle" disabled={blocks === 0} onClick={() => jump(-1)}>Previous</Button>
        <Button size="small" appearance="subtle" disabled={blocks === 0} onClick={() => jump(1)}>Next</Button>
        <DiffWrapToggle />
      </div>
      <div className={`rc-code${wrap ? ' wrap' : ''}${selAll.className}`} {...selAll.props} ref={box}>
        {lines.slice(0, limit).map((l, i) => (
          <div key={i} data-line={i} className={`rc-line ${l.cls}${l.cls === 'marker' && l.t.startsWith('<<<<<<<') ? ' rc-start' : ''}`}>
            <span className="rc-ln">{i + 1}</span>
            {l.cls !== 'marker' && html(i) !== null
              ? <span className="rc-t hljs" dangerouslySetInnerHTML={{ __html: html(i) || ' ' }} />
              : <span className="rc-t">{l.t || ' '}</span>}
          </div>
        ))}
        {limit < lines.length && <div ref={sentinel} className="diff-more">Loading more lines… ({limit.toLocaleString()} of {lines.length.toLocaleString()})</div>}
        {lines.length >= MAX_PREVIEW_LINES && <div className="rc-empty">Only the first {MAX_PREVIEW_LINES} lines are shown.</div>}
      </div>
    </div>
  )
}
