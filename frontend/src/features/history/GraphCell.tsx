import type { GraphRow } from '../../api'

export const ROW_H = 22
export const LANE_W = 14

const laneColor = (c: number) => `var(--lane-${((c % 8) + 8) % 8})`
const lx = (lane: number) => lane * LANE_W + LANE_W / 2

/**
 * Draws one graph row. Edge convention (see backend/internal/git/graph.go):
 *  - fromLane === toLane       : full-height pass-through line
 *  - toLane === -1             : top half, (x(from),0) -> dot
 *  - fromLane === -1           : bottom half, dot -> (x(to),H)
 */
export function GraphCell({ row, width, dim }: { row: GraphRow; width: number; dim?: boolean }) {
  const H = ROW_H, mid = H / 2, dx = lx(row.lane)
  return (
    <svg width={width} height={H} className="history-graph" style={{ display: 'block', opacity: dim ? 0.5 : undefined }}>
      {(row.edges ?? []).map((e, i) => {
        let d: string
        if (e.toLane === -1) d = `M${lx(e.fromLane)},0 L${dx},${mid}`
        else if (e.fromLane === -1) d = `M${dx},${mid} L${lx(e.toLane)},${H}`
        else d = `M${lx(e.fromLane)},0 L${lx(e.toLane)},${H}`
        return <path key={i} d={d} stroke={laneColor(e.color)} strokeWidth={2} fill="none" strokeLinecap="round" />
      })}
      <circle cx={dx} cy={mid} r={4} fill={row.commit.parents.length > 1 ? 'var(--bg)' : laneColor(row.color)}
              stroke={laneColor(row.color)} strokeWidth={2} />
    </svg>
  )
}
