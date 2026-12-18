import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Button, Spinner, Text } from '@fluentui/react-components'
import { api, errorMessage, type RangeDiffEntry } from '../../api'
import { Dialog } from '../../components/Dialog'
import { CodeView } from '../../components/code/CodeView'

const short = (h: string) => h.slice(0, 8)

/** `git range-diff a...b`: how the commits of two versions of a series correspond. */
export function RangeDiffDialog({ a, b, onSelectCommit, onClose }: {
  a: string; b: string; onSelectCommit: (hash: string) => void; onClose: () => void
}) {
  const { t } = useTranslation()
  const [entries, setEntries] = useState<RangeDiffEntry[] | null>(null)
  const [err, setErr] = useState('')
  const [sel, setSel] = useState(-1)

  useEffect(() => {
    let live = true
    api.rangeDiff(a, b).then(e => live && setEntries(e ?? [])).catch(e => live && setErr(errorMessage(e)))
    return () => { live = false }
  }, [a, b])

  const open = async (e: RangeDiffEntry) => {
    const h = e.newHash || e.oldHash
    if (!h) return
    try { onSelectCommit(await api.resolveCommit(h)); onClose() } catch (x) { setErr(errorMessage(x)) }
  }
  const idx = (n: number) => (n > 0 ? String(n) : '-')
  const cur = sel >= 0 && entries ? entries[sel] : null

  return (
    <Dialog xwide title={t('history.rangeDiff.title', { a: short(a), b: short(b) })} onClose={onClose} actions={<Button onClick={onClose}>{t('common.close')}</Button>}>
      <div className="rd">
        <Text size={200} className="muted">{t('history.rangeDiff.legend', { a: short(a), b: short(b) })}</Text>
        {err && <div className="history-details-empty">{err}</div>}
        {!err && !entries && <div className="history-details-empty"><Spinner size="tiny" label={t('common.loading')} /></div>}
        {entries && (
          <div className="rd-body">
            <div className="rd-list">
              {entries.length === 0 && <div className="history-details-empty">{t('history.rangeDiff.noCommits')}</div>}
              {entries.map((e, i) => (
                <div key={i} className={`rd-row${i === sel ? ' selected' : ''}`} onClick={() => setSel(i)} onDoubleClick={() => void open(e)}>
                  <span className="rd-idx">{idx(e.oldIndex)}: {e.oldHash ? short(e.oldHash) : '--------'}</span>
                  <span className={`rd-status rd-${e.status === '=' ? 'eq' : e.status === '!' ? 'ne' : e.status === '<' ? 'lt' : 'gt'}`}>{e.status}</span>
                  <span className="rd-idx">{idx(e.newIndex)}: {e.newHash ? short(e.newHash) : '--------'}</span>
                  <span className="rd-subject">{e.subject}</span>
                </div>
              ))}
            </div>
            <div className="rd-detail">
              {cur?.status === '!' && cur.patch
                ? <CodeView text={cur.patch} path="x.diff" />
                : <div className="history-details-empty">{t('history.rangeDiff.noInterdiff')}</div>}
            </div>
          </div>
        )}
      </div>
    </Dialog>
  )
}
