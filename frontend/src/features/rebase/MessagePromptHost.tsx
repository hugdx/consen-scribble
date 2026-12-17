import { useCallback, useEffect, useState } from 'react'
import { Button, Caption1, MessageBar, MessageBarBody, Textarea } from '@fluentui/react-components'
import { api, errorMessage, onMessagePrompt, onMessagePromptCancel } from '../../api'
import type { MessagePrompt } from '../../api'
import { Dialog } from '../../components/Dialog'
import { promptTitle, TOO_LARGE_CODE } from './messagePrompt'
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
    <Button onClick={cancel} disabled={busy}>Stop rebase here</Button>
    <Button appearance="primary" onClick={submit} disabled={busy || !text.trim()}>OK</Button>
  </>

  return (
    <Dialog wide ignoreBackdropClick title={promptTitle(prompt)} onClose={() => { /* Esc must not stop the rebase; only "Stop rebase here" does */ }} actions={actions}>
      <div className="rebase-prompt-body">
        <Textarea className="rebase-msg" rows={12} autoFocus value={text} readOnly={busy}
          onChange={(_, d) => setText(d.value)}
          onKeyDown={e => { if (e.key === 'Enter' && e.ctrlKey) { e.preventDefault(); submit() } }} />
        {prompt.comments && (
          <details className="rebase-notes"><summary>Git's notes</summary><pre>{prompt.comments}</pre></details>
        )}
        {waiting > 0 && <Caption1 className="rebase-prompt-count">{waiting} more message(s) waiting</Caption1>}
        {error && <MessageBar intent="error"><MessageBarBody>{error}</MessageBarBody></MessageBar>}
      </div>
    </Dialog>
  )
}
