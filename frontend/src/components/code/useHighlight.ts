import { useEffect, useMemo, useRef, useState } from 'react'
import { useSettings } from '../../state/settings'
import { langFor } from './languages'

/**
 * Syntax highlighting for viewers that render only the lines on screen.
 *
 * - Small texts (≤ SYNC_LINES) are highlighted at once on the UI thread.
 * - Larger ones are highlighted whole in a Web Worker, so a 20k-line file
 *   never blocks the UI. Until the worker answers, the chunks on screen are
 *   highlighted on the UI thread, each with CONTEXT lines before it so that
 *   most multi-line constructs (comments, strings) start inside the slice.
 * - Files over the line limit, or with a very long line (minified code), and
 *   unknown languages stay plain text; so does everything when highlighting is
 *   turned off in Settings.
 *
 * Returns the HTML of line i (escaped by highlight.js), or null for plain text.
 */
export type LineHtml = (i: number) => string | null

const SYNC_LINES = 1500
const CHUNK = 250
const CONTEXT = 250
const NONE: LineHtml = () => null

type Hljs = typeof import('./hljs')
let hljsMod: Hljs | null = null
let hljsLoad: Promise<Hljs> | null = null
function loadHljs(): Promise<Hljs> {
  hljsLoad ??= import('./hljs').then(m => (hljsMod = m))
  return hljsLoad
}

// One worker for the app. A new file supersedes the job in progress: the
// worker is restarted rather than left finishing a file nobody looks at.
let worker: Worker | null = null
let busy = false
let nextId = 1
const waiting = new Map<number, (lines: string[] | null) => void>()
function highlightInWorker(text: string, lang: string): { promise: Promise<string[] | null>; cancel: () => void } {
  if (busy && worker) { worker.terminate(); worker = null; waiting.forEach(r => r(null)); waiting.clear() }
  if (!worker) {
    worker = new Worker(new URL('./hl.worker.ts', import.meta.url), { type: 'module' })
    worker.onmessage = (e: MessageEvent<{ id: number; lines: string[] | null }>) => {
      busy = false
      waiting.get(e.data.id)?.(e.data.lines)
      waiting.delete(e.data.id)
    }
    worker.onerror = () => { busy = false; waiting.forEach(r => r(null)); waiting.clear() }
  }
  const id = nextId++
  const promise = new Promise<string[] | null>(res => waiting.set(id, res))
  busy = true
  worker.postMessage({ id, text, lang })
  return { promise, cancel: () => { waiting.get(id)?.(null); waiting.delete(id) } }
}

/** Whether a text should be highlighted under the current settings (language, size limits). */
export function useHighlightLang(path: string, lines: string[], kind: 'file' | 'diff' = 'file'): string {
  const s = useSettings()
  const on = kind === 'diff' ? s.highlight && s.highlightDiff : s.highlight
  return useMemo(() => {
    if (!on) return ''
    const lang = langFor(path)
    if (!lang || lines.length > s.highlightMaxLines) return ''
    for (const l of lines) if (l.length > s.highlightMaxLineLength) return ''
    return lang
  }, [on, path, lines, s.highlightMaxLines, s.highlightMaxLineLength])
}

/**
 * @param lines the text, split in lines
 * @param lang highlight.js language from useHighlightLang ('' = plain)
 * @param range lines on screen [first, last): highlighted first while the worker runs
 */
export function useHighlight(lines: string[], lang: string, range: [number, number]): LineHtml {
  const [, setTick] = useState(0)
  const [full, setFull] = useState<{ lines: string[]; src: string[] } | null>(null)
  const chunks = useRef(new Map<number, string[]>())
  const chunksFor = useRef<string[] | null>(null)
  const big = lines.length > SYNC_LINES

  if (chunksFor.current !== lines) { chunksFor.current = lines; chunks.current = new Map() }

  // Load highlight.js on the UI thread (small files, visible chunks).
  useEffect(() => { if (lang && !hljsMod) void loadHljs().then(() => setTick(t => t + 1)) }, [lang])

  const small = useMemo(() => {
    if (!lang || big || !hljsMod) return null
    try { return hljsMod.highlightLines(lines.join('\n'), lang) } catch { return null }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [lines, lang, big, hljsMod])

  // Whole file in the worker.
  useEffect(() => {
    if (!lang || !big) return
    const job = highlightInWorker(lines.join('\n'), lang)
    let live = true
    void job.promise.then(res => { if (live && res) setFull({ lines: res, src: lines }) })
    return () => { live = false; job.cancel() }
  }, [lines, lang, big])

  const fullLines = full && full.src === lines ? full.lines : null

  // Visible chunks on the UI thread while the worker runs.
  const [first, last] = range
  useEffect(() => {
    if (!lang || !big || fullLines || !hljsMod) return
    let added = false
    for (let c = Math.floor(first / CHUNK); c * CHUNK < Math.min(last, lines.length); c++) {
      if (chunks.current.has(c)) continue
      const from = Math.max(0, c * CHUNK - CONTEXT), to = Math.min(lines.length, (c + 1) * CHUNK)
      let out: string[] | null = null
      try { out = hljsMod.highlightLines(lines.slice(from, to).join('\n'), lang) } catch { /* plain */ }
      chunks.current.set(c, out ? out.slice(c * CHUNK - from) : [])
      added = true
    }
    if (added) setTick(t => t + 1)
  })

  if (!lang) return NONE
  if (small) return i => small[i] ?? null
  if (fullLines) return i => fullLines[i] ?? null
  return i => chunks.current.get(Math.floor(i / CHUNK))?.[i % CHUNK] ?? null
}
