import { useEffect, useRef, useState, type CSSProperties, type KeyboardEvent, type PointerEvent } from 'react'
import { Button } from '@fluentui/react-components'
import { compactNumber, full, niceTicks, type Series } from './statsModel'
import './stats.css'
import { useTranslation } from 'react-i18next'

const colorOf = (slot: number) => (slot === 0 ? 'var(--series-other)' : `var(--series-${slot})`)

interface Tip { x: number; y: number; title: string; rows: { color?: string; value: string; name?: string }[] }

function useWidth(visible: boolean): [React.RefObject<HTMLDivElement | null>, number] {
  const ref = useRef<HTMLDivElement>(null)
  const [w, setW] = useState(600)
  useEffect(() => {
    const el = ref.current
    if (!el) return
    setW(Math.max(240, Math.floor(el.clientWidth)))
    const ro = new ResizeObserver(() => setW(Math.max(240, Math.floor(el.clientWidth))))
    ro.observe(el)
    return () => ro.disconnect()
  }, [visible])
  return [ref, w]
}

function Tooltip({ tip, boxWidth }: { tip: Tip; boxWidth: number }) {
  const flip = tip.x > boxWidth * 0.6
  const style: CSSProperties = { top: tip.y + 12, ...(flip ? { right: Math.max(0, boxWidth - tip.x + 12) } : { left: tip.x + 12 }) }
  return (
    <div className="viz-tooltip" role="tooltip" style={style}>
      <div className="viz-tip-title">{tip.title}</div>
      {tip.rows.map((r, i) => (
        <div className="viz-tip-row" key={i}>
          {r.color && <span className="viz-tip-key" style={{ background: r.color }} />}
          <span className="viz-tip-value">{r.value}</span>
          {r.name && <span className="viz-tip-name">{r.name}</span>}
        </div>
      ))}
    </div>
  )
}

const tipText = (tip: Tip | null): string =>
  tip ? `${tip.title}: ${tip.rows.map(r => (r.name ? `${r.name} ${r.value}` : r.value)).join(', ')}` : ''

/** Visually hidden live region that announces what the tooltip shows. */
function LiveTip({ tip }: { tip: Tip | null }) {
  return <div className="viz-sr" aria-live="polite" aria-atomic="true">{tipText(tip)}</div>
}

function ModeToggle({ mode, onChange }: { mode: 'chart' | 'table'; onChange: (m: 'chart' | 'table') => void }) {
  const { t } = useTranslation()
  return (
    <div className="viz-head" role="group" aria-label={t('stats.chart.view')}>
      <Button size="small" appearance={mode === 'chart' ? 'primary' : 'subtle'} aria-pressed={mode === 'chart'} onClick={() => onChange('chart')}>{t('stats.chart.chart')}</Button>
      <Button size="small" appearance={mode === 'table' ? 'primary' : 'subtle'} aria-pressed={mode === 'table'} onClick={() => onChange('table')}>{t('stats.chart.table')}</Button>
    </div>
  )
}

/** Path of a bar from x0 to x0+w: 4px rounded data end, square at the baseline. */
function barPath(x0: number, y: number, w: number, h: number): string {
  const r = Math.min(4, w, h / 2)
  if (r <= 0) return ''
  return `M${x0},${y} h${w - r} a${r},${r} 0 0 1 ${r},${r} v${h - 2 * r} a${r},${r} 0 0 1 ${-r},${r} h${-(w - r)} z`
}

const ROW = 28
const BAR = 18

/** Horizontal bars, one series. The value sits at the tip; hover or focus shows the full label and value. */
export function BarChart({ rows, format = full, ariaLabel }: {
  rows: { key: string; label: string; value: number }[]; format?: (n: number) => string; ariaLabel: string
}) {
  const { t } = useTranslation()
  const [mode, setMode] = useState<'chart' | 'table'>('chart')
  const [tip, setTip] = useState<Tip | null>(null)
  const [stop, setStop] = useState(0) // the one bar in the tab order
  const barRefs = useRef<(SVGGElement | null)[]>([])
  const [wrap, width] = useWidth(mode === 'chart')
  const max = rows.reduce((m, r) => Math.max(m, r.value), 0)
  const ticks = niceTicks(max, 4, true)
  const top = ticks[ticks.length - 1] || 1
  const charW = 6.5
  const labelW = Math.min(240, Math.max(60, Math.ceil(rows.reduce((m, r) => Math.max(m, r.label.length), 0) * charW) + 8))
  const valueW = Math.ceil(Math.max(...rows.map(r => format(r.value).length), 1) * charW) + 12
  const plotW = Math.max(40, width - labelW - valueW)
  const height = rows.length * ROW + 22
  const fit = (s: string) => { const n = Math.floor((labelW - 8) / charW); return s.length > n ? `${s.slice(0, Math.max(1, n - 1))}…` : s }

  const show = (r: { label: string; value: number }, e: { clientX: number; clientY: number } | null, i: number) => {
    const box = wrap.current?.getBoundingClientRect()
    const x = e && box ? e.clientX - box.left : labelW + (r.value / top) * plotW
    const y = e && box ? e.clientY - box.top : i * ROW + 20
    setTip({ x, y, title: r.label, rows: [{ value: format(r.value) }] })
  }

  const barKey = (e: KeyboardEvent, i: number) => {
    const to = e.key === 'ArrowDown' ? i + 1 : e.key === 'ArrowUp' ? i - 1 : e.key === 'Home' ? 0 : e.key === 'End' ? rows.length - 1 : null
    if (to === null) return
    e.preventDefault()
    const j = Math.min(rows.length - 1, Math.max(0, to))
    setStop(j); barRefs.current[j]?.focus()
  }
  const tabStop = Math.min(stop, Math.max(0, rows.length - 1))

  return (
    <div className="viz-root">
      <ModeToggle mode={mode} onChange={m => { setMode(m); setTip(null) }} />
      {mode === 'table' ? (
        <div className="maint-tablewrap">
          <table className="maint-table viz-table">
            <thead><tr><th>{t('stats.chart.name')}</th><th className="num">{t('stats.chart.value')}</th></tr></thead>
            <tbody>{rows.map(r => <tr key={r.key}><td>{r.label}</td><td className="num">{format(r.value)}</td></tr>)}</tbody>
          </table>
        </div>
      ) : (
        <div className="viz-plot" ref={wrap} onPointerLeave={() => setTip(null)}>
          <svg role="group" aria-label={t('stats.chart.barsHint', { label: ariaLabel })} width={width} height={height} viewBox={`0 0 ${width} ${height}`}>
            {ticks.map(tick => {
              const x = labelW + (tick / top) * plotW
              return <g key={tick}>
                <line className="viz-grid" x1={x} x2={x} y1={0} y2={rows.length * ROW} />
                <text x={x} y={rows.length * ROW + 14} textAnchor="middle">{compactNumber(tick)}</text>
              </g>
            })}
            {rows.map((r, i) => {
              const y = i * ROW + (ROW - BAR) / 2
              const w = (r.value / top) * plotW
              return (
                <g key={r.key} className="viz-bar" ref={el => { barRefs.current[i] = el }} tabIndex={i === tabStop ? 0 : -1} role="img" aria-label={`${r.label}: ${format(r.value)}`}
                   onPointerMove={(e: PointerEvent) => show(r, e, i)} onFocus={() => { setStop(i); show(r, null, i) }} onBlur={() => setTip(null)}
                   onKeyDown={e => barKey(e, i)}>
                  <rect className="viz-hit" x={0} y={i * ROW} width={width} height={ROW} />
                  <text x={labelW - 8} y={y + BAR / 2 + 4} textAnchor="end">{fit(r.label)}</text>
                  {w > 0 && <path className="viz-mark" d={barPath(labelW, y, w, BAR)} fill={colorOf(1)} />}
                  <text className="viz-value" x={labelW + w + 6} y={y + BAR / 2 + 4}>{format(r.value)}</text>
                </g>
              )
            })}
          </svg>
          {tip && <Tooltip tip={tip} boxWidth={width} />}
          <LiveTip tip={tip} />
        </div>
      )}
    </div>
  )
}

const PLOT_H = 220
const PAD_L = 44
const PAD_B = 22

/** Stacked area over time (columns when there is a single bucket). A crosshair snaps to the nearest label and one tooltip lists every series. */
export function StackedAreaChart({ labels, series, format = full, ariaLabel }: {
  labels: string[]; series: Series[]; format?: (n: number) => string; ariaLabel: string
}) {
  const { t } = useTranslation()
  const [mode, setMode] = useState<'chart' | 'table'>('chart')
  const [active, setActive] = useState<{ i: number; y: number } | null>(null)
  const [wrap, width] = useWidth(mode === 'chart')
  const n = labels.length
  const totals = labels.map((_, i) => series.reduce((s, x) => s + (x.values[i] ?? 0), 0))
  const ticks = niceTicks(Math.max(0, ...totals), 4, true)
  const top = ticks[ticks.length - 1] || 1
  const plotW = Math.max(40, width - PAD_L - 12)
  const xAt = (i: number) => PAD_L + (n === 1 ? plotW / 2 : (i / (n - 1)) * plotW)
  const yAt = (v: number) => PLOT_H - (v / top) * PLOT_H
  const colW = Math.min(24, plotW)

  // Cumulative tops; slot 1 sits at the bottom.
  const cum: number[][] = []
  let run = labels.map(() => 0)
  for (const s of series) {
    const next = run.map((b, i) => b + (s.values[i] ?? 0))
    cum.push(next); run = next
  }
  const areaPath = (k: number) => {
    const upper = cum[k], lower = k === 0 ? labels.map(() => 0) : cum[k - 1]
    const up = upper.map((v, i) => `${i === 0 ? 'M' : 'L'}${xAt(i)},${yAt(v)}`).join(' ')
    const down = lower.map((v, i) => `L${xAt(n - 1 - i)},${yAt(lower[n - 1 - i])}`).join(' ')
    return `${up} ${down} Z`
  }

  const move = (e: PointerEvent<SVGRectElement>) => {
    const box = wrap.current?.getBoundingClientRect()
    if (!box || n === 0) return
    const px = e.clientX - box.left
    const i = n === 1 ? 0 : Math.min(n - 1, Math.max(0, Math.round(((px - PAD_L) / plotW) * (n - 1))))
    setActive({ i, y: e.clientY - box.top })
  }
  const key = (e: KeyboardEvent) => {
    if (n === 0) return
    if (e.key === 'ArrowRight') { e.preventDefault(); setActive(a => ({ i: Math.min(n - 1, (a?.i ?? -1) + 1), y: 20 })) }
    else if (e.key === 'ArrowLeft') { e.preventDefault(); setActive(a => ({ i: Math.max(0, (a?.i ?? 1) - 1), y: 20 })) }
    else if (e.key === 'Escape' && active) { e.stopPropagation(); setActive(null) }
  }
  const tip: Tip | null = active && active.i < n ? {
    x: xAt(active.i), y: active.y, title: labels[active.i],
    rows: [...series].reverse().map((s): Tip['rows'][number] => ({ color: colorOf(s.slot), value: format(s.values[active.i] ?? 0), name: s.label }))
      .concat([{ value: format(totals[active.i]), name: t('stats.chart.total') }]),
  } : null
  const xStep = Math.max(1, Math.ceil(n / Math.max(1, Math.floor(plotW / 80))))

  return (
    <div className="viz-root">
      <ModeToggle mode={mode} onChange={m => { setMode(m); setActive(null) }} />
      {series.length >= 2 && (
        <div className="viz-legend">
          {series.map(s => <span className="viz-legend-item" key={s.key}><span className="viz-swatch" style={{ background: colorOf(s.slot) }} />{s.label}</span>)}
        </div>
      )}
      {mode === 'table' ? (
        <div className="maint-tablewrap">
          <table className="maint-table viz-table">
            <thead><tr><th>{t('stats.chart.period')}</th>{series.map(s => <th className="num" key={s.key}>{s.label}</th>)}<th className="num">{t('stats.chart.total')}</th></tr></thead>
            <tbody>{labels.map((l, i) => (
              <tr key={l}><td>{l}</td>{series.map(s => <td className="num" key={s.key}>{format(s.values[i] ?? 0)}</td>)}<td className="num">{format(totals[i])}</td></tr>
            ))}</tbody>
          </table>
        </div>
      ) : (
        <div className="viz-plot" ref={wrap} onPointerLeave={() => setActive(null)}>
          <svg role="group" aria-label={ariaLabel} width={width} height={PLOT_H + PAD_B} viewBox={`0 0 ${width} ${PLOT_H + PAD_B}`}>
            {ticks.map(tick => <g key={tick}>
              <line className="viz-grid" x1={PAD_L} x2={PAD_L + plotW} y1={yAt(tick)} y2={yAt(tick)} />
              <text x={PAD_L - 6} y={yAt(tick) + 4} textAnchor="end">{compactNumber(tick)}</text>
            </g>)}
            {labels.map((l, i) => i % xStep === 0 && <text key={l} x={xAt(i)} y={PLOT_H + 15} textAnchor="middle">{l}</text>)}
            {n === 1
              ? series.map((s, k) => {
                const y1 = yAt(cum[k][0]), y0 = yAt(k === 0 ? 0 : cum[k - 1][0])
                return y0 - y1 > 0 ? <rect key={s.key} className="viz-area" x={xAt(0) - colW / 2} y={y1} width={colW} height={y0 - y1} fill={colorOf(s.slot)} /> : null
              })
              : series.map((s, k) => <path key={s.key} className="viz-area" d={areaPath(k)} fill={colorOf(s.slot)} fillOpacity={0.9} />)}
            {active && active.i < n && <line className="viz-cross" x1={xAt(active.i)} x2={xAt(active.i)} y1={0} y2={PLOT_H} />}
            <rect className="viz-surface" tabIndex={0} x={PAD_L} y={0} width={plotW} height={PLOT_H} fill="transparent"
                  role="img" aria-label={t('stats.chart.periodsHint', { label: ariaLabel })}
                  onPointerMove={move} onKeyDown={key} onFocus={() => setActive(a => a ?? { i: 0, y: 20 })} onBlur={() => setActive(null)} />
          </svg>
          {tip && <Tooltip tip={tip} boxWidth={width} />}
          <LiveTip tip={tip} />
        </div>
      )}
    </div>
  )
}
