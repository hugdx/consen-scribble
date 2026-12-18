import { useEffect, useState } from 'react'

/** Copies text to the clipboard (Clipboard API, falling back to execCommand). */
export async function copyText(text: string): Promise<void> {
  try {
    await navigator.clipboard.writeText(text)
    return
  } catch { /* fall back below */ }
  const ta = document.createElement('textarea')
  ta.value = text
  ta.style.cssText = 'position:fixed;left:-9999px;top:0;opacity:0'
  document.body.appendChild(ta)
  ta.select()
  const ok = document.execCommand('copy')
  ta.remove()
  if (!ok) throw new Error('Copy failed')
}

/**
 * Ctrl+A / Ctrl+C for views that render only part of their text (virtualized
 * or rendered progressively): the browser could only select the lines in the
 * DOM, so Ctrl+A marks the whole text as selected instead (the view shows it
 * with the `select-all` class) and Ctrl+C or Copy puts all of it on the
 * clipboard. A click or Escape cancels; a mouse selection copies as usual.
 *
 * Spread `props` on the focusable element of the view.
 */
export function useSelectAll(getText: () => string, resetKey: unknown, onCopied?: (chars: number) => void) {
  const [all, setAll] = useState(false)
  useEffect(() => { setAll(false) }, [resetKey])

  const copyAll = () => {
    const text = getText()
    void copyText(text).then(() => onCopied?.(text.length), () => {})
  }

  const props = {
    tabIndex: 0,
    onKeyDown: (e: React.KeyboardEvent) => {
      const mod = (e.ctrlKey || e.metaKey) && !e.altKey && !e.shiftKey
      const k = e.key.toLowerCase()
      if (mod && k === 'a') {
        e.preventDefault(); e.stopPropagation()
        window.getSelection()?.removeAllRanges()
        setAll(true)
      } else if (mod && k === 'c' && all) {
        e.preventDefault(); e.stopPropagation()
        copyAll()
      } else if (e.key === 'Escape' && all) {
        e.stopPropagation(); setAll(false)
      }
    },
    onCopy: (e: React.ClipboardEvent) => {
      if (!all) return
      e.preventDefault()
      e.clipboardData.setData('text/plain', getText())
    },
    onMouseDown: (e: React.MouseEvent) => { if (all && e.button === 0) setAll(false) },
  }
  return { all, props, className: all ? ' select-all' : '', clear: () => setAll(false) }
}
