import type { Ref } from '../../api'

/**
 * A ref label drawn like Git Extensions' revision grid (RevisionGridRefRenderer,
 * dark theme, outline mode): a hollow capsule whose frame is the ref colour
 * blended 50% into the window colour and whose text is the colour 25% darker.
 * Tags point left; branches are rounded rectangles. The checked-out branch
 * (or a detached HEAD) is bold with a filled arrow. On a selected row the
 * interior is painted with the window colour so the label stands out of the
 * selection highlight; otherwise the row background shows through.
 *
 * The frame is the outer element's background and the interior an inner
 * element inset by 1px, so the pointed tag shape can be clipped as well.
 */
export function RefLabel({ r, current }: { r: Ref; current?: boolean }) {
  const kind = r.kind === 'tag' ? 'tag' : r.kind === 'branch' ? 'branch' : r.kind === 'remote' ? 'remote' : 'other'
  return (
    <span className={`ref-label ref-${kind}${current ? ' ref-current' : ''}`} title={r.fullName}>
      <span className="ref-label-in">
        {current && <svg className="ref-arrow" viewBox="0 0 6 8" aria-hidden><path d="M0 0L6 4L0 8Z" /></svg>}
        {r.name}
      </span>
    </span>
  )
}

/**
 * The labels to show for a commit: the symbolic "HEAD" is dropped when a branch
 * is checked out (that branch gets the bold arrow instead, as in Git
 * Extensions); a detached HEAD keeps its own label, marked current.
 */
export function RefLabels({ refs, currentBranch }: { refs?: Ref[]; currentBranch?: string }) {
  const list = refs ?? []
  const attached = !!currentBranch && list.some(r => r.kind === 'branch' && r.name === currentBranch)
  return <>
    {list.filter(r => !(r.kind === 'head' && attached)).map(r => (
      <RefLabel key={r.fullName} r={r}
                current={r.kind === 'head' ? !currentBranch : r.kind === 'branch' && r.name === currentBranch} />
    ))}
  </>
}
