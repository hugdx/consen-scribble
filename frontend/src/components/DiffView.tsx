import type { DiffHunk, FileDiff } from '../api'

/**
 * Renders a FileDiff as a unified diff with line numbers.
 * renderHunkActions lets callers (e.g. the worktree view) add per-hunk buttons
 * such as "Stage hunk".
 */
export function DiffView({ diff, renderHunkActions }: {
  diff: FileDiff | null
  renderHunkActions?: (hunk: DiffHunk, index: number) => React.ReactNode
}) {
  if (!diff) return <div className="diff-empty">Select a file to see its changes</div>
  if (diff.binary) return <div className="diff-empty">Binary file {diff.path}</div>
  if (diff.hunks.length === 0) return <div className="diff-empty">No textual changes</div>
  return (
    <div className="diff">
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
