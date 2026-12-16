/// <reference lib="webworker" />
import { highlightLines } from './hljs'

// Highlights whole files off the UI thread (see useHighlight).
self.onmessage = (e: MessageEvent<{ id: number; text: string; lang: string }>) => {
  const { id, text, lang } = e.data
  let lines: string[] | null = null
  try { lines = highlightLines(text, lang) } catch { /* plain text */ }
  self.postMessage({ id, lines })
}
