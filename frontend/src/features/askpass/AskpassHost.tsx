import { useCallback, useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Button, Caption1, Checkbox, Input, MessageBar, MessageBarBody } from '@fluentui/react-components'
import { api, errorMessage, onAskpassCancel, onAskpassPrompt } from '../../api'
import type { AskpassPrompt } from '../../api'
import { Dialog } from '../../components/Dialog'
import './askpass.css'

const WRONG_PASSPHRASE = 'wrong passphrase' // i18n-ignore: sentinel compared with the Go error text, never shown

/** Queues ssh askpass prompts and shows them one at a time. */
export function AskpassHost() {
  const [queue, setQueue] = useState<AskpassPrompt[]>([])

  useEffect(() => {
    const offPrompt = onAskpassPrompt(p => setQueue(q => q.some(x => x.id === p.id) ? q : [...q, p]))
    const offCancel = onAskpassCancel(id => setQueue(q => q.filter(x => x.id !== id)))
    return () => { offPrompt(); offCancel() }
  }, [])

  const drop = useCallback((id: string) => setQueue(q => q.filter(x => x.id !== id)), [])

  const head = queue[0]
  return head ? <PromptDialog key={head.id} prompt={head} onDone={() => drop(head.id)} /> : null
}

function PromptDialog({ prompt, onDone }: { prompt: AskpassPrompt; onDone: () => void }) {
  const { t } = useTranslation()
  const [value, setValue] = useState('')
  const [remember, setRemember] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const inputRef = useRef<HTMLInputElement>(null)
  const { kind } = prompt

  const send = async (answer: string, cancelled: boolean) => {
    if (busy) return
    setBusy(true); setError('')
    try {
      await api.answerPrompt(prompt.id, answer, remember && prompt.canRemember && !cancelled, cancelled)
      onDone()
    } catch (e) {
      if (!cancelled && errorMessage(e) === WRONG_PASSPHRASE) {
        setError(t('askpass.wrong')); setValue(''); setBusy(false)
        setTimeout(() => inputRef.current?.focus(), 0)
      } else {
        onDone() // prompt expired / unknown on the Go side
      }
    }
  }
  const cancel = () => send('', true)
  const submit = () => send(kind === 'hostkey' ? 'yes' : value, false)

  const onEnter = (e: React.KeyboardEvent) => { if (e.key === 'Enter') { e.preventDefault(); submit() } }
  const secret = kind === 'passphrase' || /password|passphrase|\bpin\b/i.test(prompt.text)

  const actions = <>
    <Button onClick={cancel} disabled={busy}>{t('common.cancel')}</Button>
    <Button appearance="primary" onClick={submit} disabled={busy}>{kind === 'hostkey' ? t('askpass.trust') : t('common.ok')}</Button>
  </>

  return (
    <Dialog title={kind === 'passphrase' ? t('askpass.passphraseTitle') : kind === 'hostkey' ? t('askpass.hostTitle') : t('askpass.authTitle')}
      onClose={cancel} actions={actions}>
      <div className="askpass-body">
        {kind === 'hostkey' ? (
          <pre className="askpass-pre">{prompt.text}</pre>
        ) : (
          <>
            <div className="askpass-text">
              {kind === 'passphrase' ? t('askpass.passphraseFor', { key: prompt.keyPath }) : prompt.text}
            </div>
            <Input ref={inputRef} autoFocus type={secret ? 'password' : 'text'} value={value}
              onChange={(_, d) => setValue(d.value)} onKeyDown={onEnter} readOnly={busy} />
            {kind === 'passphrase' && prompt.canRemember && (
              <Checkbox label={t('askpass.remember')} checked={remember}
                onChange={(_, d) => setRemember(!!d.checked)} />
            )}
            {kind === 'passphrase' && !prompt.verifiable && (
              <Caption1 className="askpass-note">{t('askpass.cannotVerify')}</Caption1>
            )}
          </>
        )}
        {error && <MessageBar intent="error"><MessageBarBody>{error}</MessageBarBody></MessageBar>}
      </div>
    </Dialog>
  )
}
