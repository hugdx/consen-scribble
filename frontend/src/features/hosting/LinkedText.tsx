import { useEffect, useState, type KeyboardEvent, type ReactElement } from 'react'
import { api, errorMessage } from '../../api'
import type { TextSegment } from '../../api/types'
import { useRepo } from '../../state/repo'
import { useRevisionLinksVersion } from './integrationsStore'
import { hasLinks, isActivateKey } from './linkRuleForm'
import './hosting.css'
import { useTranslation } from 'react-i18next'

/** The segments in order: plain text as text nodes (whitespace untouched), links as keyboard-reachable spans (never <a href>). */
export function SegmentsView({ segs, onOpen }: { segs: TextSegment[]; onOpen?: (url: string) => void }): ReactElement {
  return <>{segs.map((s, i) => {
    if (!s.url) return s.text
    const open = () => onOpen?.(s.url)
    return (
      <span key={i} role="link" tabIndex={0} className="rev-link" title={s.url} onClick={open}
            onKeyDown={(e: KeyboardEvent) => { if (isActivateKey(e.key)) { e.preventDefault(); open() } }}>
        {s.text}
      </span>
    )
  })}</>
}

/**
 * Text with revision links (issue numbers, ticket keys) as links. Go finds the matches; this component only renders
 * the segments. Plain text shows until Go answers; on a failure the plain text stays with a caption.
 * Returns a fragment, so it can sit inside a <pre>.
 */
export function LinkedText({ text, revision = '' }: { text: string; revision?: string }): ReactElement {
  const { t } = useTranslation()
  const { root, notify } = useRepo()
  const version = useRevisionLinksVersion()
  const [state, setState] = useState<{ key: string; segs: TextSegment[]; error: string } | null>(null)
  const key = JSON.stringify([root, revision, version, text])

  useEffect(() => {
    let alive = true
    api.revisionLinks(text)
      .then(segs => { if (alive) setState({ key, segs: segs ?? [], error: '' }) })
      .catch(e => { if (alive) setState({ key, segs: [], error: errorMessage(e) }) })
    return () => { alive = false }
    // key covers root, revision, version and text
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key])

  const open = (url: string) => {
    api.openUrl(url).catch(e => notify(errorMessage(e), 'error'))
  }
  const cur = state && state.key === key ? state : null // an answer for another commit or repository is never shown
  if (!cur || cur.error || !hasLinks(cur.segs)) {
    return <>{text}{cur?.error && <span className="rev-links-error">{t('hosting.revisionLinksFailed', { error: cur.error })}</span>}</>
  }
  return <SegmentsView segs={cur.segs} onOpen={open} />
}
