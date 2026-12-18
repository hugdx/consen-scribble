import { useCallback, useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Button, Caption1, MessageBar, MessageBarBody, Textarea } from '@fluentui/react-components'
import { api, errorMessage, onMessagePrompt, onMessagePromptCancel } from '../../api'
import type { MessagePrompt } from '../../api'
import { Dialog } from '../../components/Dialog'
import { TOO_LARGE_CODE } from './messagePrompt'
import './rebase.css'

/** Queues commit message prompts from git (rebase) and shows them one at a time; none is dropped silently. */
export function MessagePromptHost() {
  const [queue, setQueue] = useState<MessagePrompt[]>([])

  useEffect(() => {
    const offPrompt = onMessagePrompt(p => setQueue(q => q.some(x => x.id === p.id) ? q : [...q, p]))
    const offCancel = onMessagePromptCancel(id => setQueue(q => q.filter(x => x.id !== id)))
    return () => { offPrompt(); offCancel() }
  }, [])

  const drop = useCallback((id: string) => setQueue(q => q.filter(x => x.id !== id)), [])

  const head = queue[0]
  return head ? <PromptDialog key={head.id} prompt={head} waiting={queue.length - 1} onDone={() => drop(head.id)} /> : null
}

function PromptDialog({ prompt, waiting, onDone }: { prompt: MessagePrompt; waiting: number; onDone: () => void }) {
  const { t } = useTranslation()
  const [text, setText] = useState(prompt.message)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  const send = async (message: string, cancelled: boolean) => {
    if (busy) return
    setBusy(true); setError('')
    try {
      await api.answerMessage(prompt.id, message, cancelled)
      onDone()
    } catch (e) {
      // An oversized message keeps the prompt open so the text is not lost.
      if (!cancelled && errorMessage(e).startsWith(TOO_LARGE_CODE)) { setError(errorMessage(e).slice(TOO_LARGE_CODE.length).trim()); setBusy(false) }
      else onDone() // prompt expired / unknown on the Go side
    }
  }
  const cancel = () => send('', true)
  const submit = () => { if (text.trim()) void send(text, false) }

  const actions = <>
    <Button onClick={cancel} disabled={busy}>{t('rebase.prompt.stop')}</Button>
    <Button appearance="primary" onClick={submit} disabled={busy || !text.trim()}>{t('common.ok')}</Button>
  </>

  // The closed set of promptTitle (messagePrompt.ts), translated here.
  const title = prompt.action === 'reword' ? t('rebase.prompt.reword', { hash: prompt.hash.slice(0, 8) })
    : prompt.action === 'squash' || prompt.action === 'fixup' || prompt.comments.includes('This is a combination of') ? t('rebase.prompt.combine')
    : t('rebase.prompt.edit')

  return (
    <Dialog wide ignoreBackdropClick title={title} onClose={() => { /* Esc must not stop the rebase; only "Stop rebase here" does */ }} actions={actions}>
      <div className="rebase-prompt-body">
        <Textarea className="rebase-msg" rows={12} autoFocus value={text} readOnly={busy}
          onChange={(_, d) => setText(d.value)}
          onKeyDown={e => { if (e.key === 'Enter' && e.ctrlKey) { e.preventDefault(); submit() } }} />
        {prompt.comments && (
          <details className="rebase-notes"><summary>{t('rebase.prompt.notes')}</summary><pre>{prompt.comments}</pre></details>
        )}
        {waiting > 0 && <Caption1 className="rebase-prompt-count">{t('rebase.prompt.waiting', { n: waiting })}</Caption1>}
        {error && <MessageBar intent="error"><MessageBarBody>{error}</MessageBarBody></MessageBar>}
      </div>
    </Dialog>
  )
}
