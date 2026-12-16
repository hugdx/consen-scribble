import { useSyncExternalStore } from 'react'
import { ToggleButton, Tooltip } from '@fluentui/react-components'
import { TextWrapRegular } from '@fluentui/react-icons'
import type { DiffHunk, FileDiff } from '../api'

// "Wrap long lines" preference, shared by every DiffView and persisted.
const WRAP_KEY = 'diff.wrap'
const wrapListeners = new Set<() => void>()
let wrapOn = localStorage.getItem(WRAP_KEY) === '1'
function setDiffWrap(v: boolean) {
  wrapOn = v
  localStorage.setItem(WRAP_KEY, v ? '1' : '0')
  wrapListeners.forEach(l => l())
}
export function useDiffWrap(): [boolean, (v: boolean) => void] {
  const v = useSyncExternalStore(l => { wrapListeners.add(l); return () => { wrapListeners.delete(l) } }, () => wrapOn)
  return [v, setDiffWrap]
}

/** Toolbar toggle for wrapping long diff lines (no horizontal scrollbar). */
export function DiffWrapToggle() {
  const [wrap, setWrap] = useDiffWrap()
  return (
    <Tooltip content={wrap ? 'Wrap long lines: on' : 'Wrap long lines: off'} relationship="label">
      <ToggleButton size="small" appearance="subtle" icon={<TextWrapRegular />} checked={wrap}
                    onClick={() => setWrap(!wrap)} className="diff-wrap-toggle" />
    </Tooltip>
  )
}

/**
 * Renders a FileDiff as a unified diff with line numbers.
 * renderHunkActions lets callers (e.g. the worktree view) add per-hunk buttons
 * such as "Stage hunk".
 */
export function DiffView({ diff, renderHunkActions }: {
  diff: FileDiff | null
  renderHunkActions?: (hunk: DiffHunk, index: number) => React.ReactNode
}) {
  const [wrap] = useDiffWrap()
  if (!diff) return <div className="diff-empty">Select a file to see its changes</div>
  if (diff.binary) return <div className="diff-empty">Binary file {diff.path}</div>
  if (diff.hunks.length === 0) return <div className="diff-empty">No textual changes</div>
  return (
    <div className={wrap ? 'diff diff-wrap' : 'diff'}>
      {diff.hunks.map((h, i) => (
        <div className="diff-hunk" key={i}>
          <div className="diff-hunk-header">
            <span>{h.header}</span>
            {renderHunkActions?.(h, i)}
          </div>
          <table className="diff-table"><tbody>
            {h.lines.map((l, j) => (
              <tr key={j} className={`diff-line diff-${l.kind}`}>
                <td className="ln">{l.oldLine || ''}</td>
                <td className="ln">{l.newLine || ''}</td>
                <td className="sign">{l.kind === 'add' ? '+' : l.kind === 'delete' ? '-' : l.kind === 'noeol' ? '\\' : ' '}</td>
                <td className="code">{l.text}</td>
              </tr>
            ))}
          </tbody></table>
        </div>
      ))}
    </div>
  )
}
