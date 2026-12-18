import { useMemo, useState } from 'react'
import { Button, Checkbox, Field, Input, MessageBar, MessageBarBody, Select, Spinner, Text } from '@fluentui/react-components'
import { api, errorMessage } from '../../api'
import type { ForkResult, Outgoing } from '../../api/types'
import { Dialog } from '../../components/Dialog'
import { enterToSubmit } from '../../components/textEntry'
import { useRepo } from '../../state/repo'
import { useDefaultRemote } from '../remote/useDefaultRemote'
import { accountForApi, accountLabel, forkOwner, forkRemoteName, remoteNameProblem } from './hostingText'
import { useAccounts, useCancellableOp, useCloseOnRootChange } from './hostingHooks'
import { OutgoingPreview } from './OutgoingPreview'
import { useHostedRemotes } from './useHostedRemotes'
import './hosting.css'
import { Trans, useTranslation } from 'react-i18next'

/** Fork the repository of a GitHub remote: options, the exact request for review, then the result. */
export function ForkDialog({ onClose }: { onClose: () => void }) {
  const { t } = useTranslation()
  const { notify, run } = useRepo()
  useCloseOnRootChange(onClose)
  const { list, current } = useHostedRemotes()
  const { remotes: remoteNames } = useDefaultRemote()
  const { accounts, loaded, error: accountsError } = useAccounts()
  const github = useMemo(() => list.filter(h => h.repo.kind === 'github' && h.api), [list])
  const [remoteSel, setRemoteSel] = useState('')
  const hosted = github.find(h => h.remote === remoteSel) ?? github.find(h => h.remote === current?.remote) ?? github[0] ?? null
  const remote = hosted?.remote ?? ''
  const account = hosted ? accountForApi(accounts, hosted.repo.apiUrl) : null

  const [organization, setOrganization] = useState('')
  const [addRemote, setAddRemote] = useState(true)
  const [nameSel, setNameSel] = useState<string | null>(null)
  const remoteName = nameSel ?? forkRemoteName(forkOwner(organization, account), remoteNames)

  // What the user reviewed is frozen here; Fork sends exactly this.
  const [plan, setPlan] = useState<{ outgoing: Outgoing; remote: string; organization: string; remoteName: string } | null>(null)
  const [error, setError] = useState('')
  const [planning, setPlanning] = useState(false)
  const [result, setResult] = useState<ForkResult | null>(null)
  const op = useCancellableOp()

  const canNext = !!remote && loaded && !planning && (!addRemote || !!remoteName.trim())
  const next = async () => {
    if (!canNext) return
    const problem = addRemote ? remoteNameProblem(remoteName, remoteNames) : ''
    if (problem) { setError(problem); return }
    setError(''); setPlanning(true)
    try { setPlan({ outgoing: await api.planFork(remote, organization), remote, organization, remoteName: addRemote ? remoteName.trim() : '' }) } catch (e) { setError(errorMessage(e)) } finally { setPlanning(false) }
  }
  const fork = async () => {
    if (!plan || op.busy) return
    setError('')
    const go = () => op.send('fork', opId => api.forkRepository(opId, plan.remote, plan.organization, plan.remoteName, plan.outgoing))
    // Adding the remote changes the git config: that goes through the busy gate.
    const res = plan.remoteName ? await run(go) : await go()
    if (!res) return // refused while another command runs (already shown)
    if (res.ok) setResult(res.value)
    else setError(res.error)
  }
  const open = (url: string) => { api.openUrl(url).catch(e => notify(errorMessage(e), 'error')) }

  if (result) {
    return (
      <Dialog title={t('hosting.fork.doneTitle')} ignoreBackdropClick onClose={onClose} actions={<>
        {result.repo.htmlUrl && <Button onClick={() => open(result.repo.htmlUrl)}>{t('hosting.openInBrowser')}</Button>}
        <Button appearance="primary" onClick={onClose}>{t('common.close')}</Button></>}>
        <Text><Trans i18nKey="hosting.fork.forkedAs" values={{ name: result.repo.fullName }} components={[<b key="name" />]} /></Text>
        {result.remoteName && !result.remoteError && <Text><Trans i18nKey="hosting.fork.remoteAdded" values={{ name: result.remoteName }} components={[<b key="name" />]} /></Text>}
        {result.remoteError && <MessageBar intent="warning"><MessageBarBody className="remote-error">{t('hosting.fork.remoteNotAdded', { error: result.remoteError })}</MessageBarBody></MessageBar>}
      </Dialog>
    )
  }

  if (plan) {
    const noToken = loaded && !account
    return (
      <Dialog title={t('hosting.fork.reviewTitle')} ignoreBackdropClick onClose={op.busy ? () => {} : onClose} actions={<>
        {op.busy && <Spinner size="tiny" />}
        {op.busy ? <Button onClick={op.cancel}>{t('common.cancel')}</Button> : <Button onClick={() => { setPlan(null); setError('') }}>{t('hosting.back')}</Button>}
        <Button appearance="primary" disabled={op.busy || !account} onClick={fork}
                title={noToken ? t('hosting.addTokenFirstTip') : undefined}>{t('hosting.fork.fork')}</Button></>}>
        <Text>{t('hosting.fork.sentToGithub')}</Text>
        <OutgoingPreview outgoing={plan.outgoing} account={account ? accountLabel(account) : ''} />
        {plan.remoteName && <Text><Trans i18nKey="hosting.fork.thenAdds" values={{ name: plan.remoteName }} components={[<b key="name" />]} /></Text>}
        {noToken && <MessageBar intent="warning"><MessageBarBody>{t('hosting.addTokenFirst')}</MessageBarBody></MessageBar>}
        {accountsError && <MessageBar intent="warning"><MessageBarBody className="remote-error">{accountsError}</MessageBarBody></MessageBar>}
        {error && <MessageBar intent="error"><MessageBarBody className="remote-error">{error}</MessageBarBody></MessageBar>}
      </Dialog>
    )
  }

  return (
    <Dialog title={t('hosting.fork.title')} ignoreBackdropClick onClose={planning ? () => {} : onClose} actions={<>
      <Button disabled={planning} onClick={onClose}>{t('common.cancel')}</Button>
      <Button appearance="primary" disabled={!canNext} onClick={next}>{t('hosting.next')}</Button></>}>
      <div className="remote-form">
        {github.length === 0 && <MessageBar intent="info"><MessageBarBody>{t('hosting.noGithubRemote')}</MessageBarBody></MessageBar>}
        <Field label={t('hosting.fork.repoOfRemote')}>
          <Select value={remote} onChange={(_, d) => setRemoteSel(d.value)}>
            {github.map(h => <option key={h.remote} value={h.remote}>{`${h.remote} (${h.repo.owner}/${h.repo.name})`}</option>)}
          </Select>
        </Field>
        <Field label={t('hosting.fork.organisation')} hint={t('hosting.fork.organisationHint')}>
          <Input autoFocus value={organization} onChange={(_, d) => setOrganization(d.value)} onKeyDown={enterToSubmit(next)} />
        </Field>
        <Checkbox label={t('hosting.fork.addRemote')} checked={addRemote} onChange={(_, d) => setAddRemote(!!d.checked)} />
        {addRemote && (
          <Field label={t('hosting.fork.remoteName')}>
            <Input value={remoteName} onChange={(_, d) => setNameSel(d.value)} onKeyDown={enterToSubmit(next)} />
          </Field>
        )}
        {error && <MessageBar intent="error"><MessageBarBody className="remote-error">{error}</MessageBarBody></MessageBar>}
      </div>
    </Dialog>
  )
}
