import { useState } from 'react'
import { Button, Menu, MenuDivider, MenuItem, MenuList, MenuPopover, MenuTrigger, Tooltip } from '@fluentui/react-components'
import { CloudRegular } from '@fluentui/react-icons'
import type { HostedRemote, WebTarget } from '../../api/types'
import { useRepo } from '../../state/repo'
import { openSettingsPage } from '../../state/settingsNav'
import { HOST_LABEL } from './hostingText'
import { openInBrowser } from './OpenInBrowser'
import { AddUpstreamDialog } from './AddUpstreamDialog'
import { CreatePullRequestDialog } from './CreatePullRequestDialog'
import { ForkDialog } from './ForkDialog'
import { PullRequestsDialog } from './PullRequestsDialog'
import { useHostedRemotes } from './useHostedRemotes'
import { useTranslation } from 'react-i18next'

const remoteTitle = (h: HostedRemote) => `${h.remote} (${HOST_LABEL[h.repo.kind]}: ${h.repo.owner ? h.repo.owner + '/' : ''}${h.repo.name})`

/** An action on the repository's host: one item, or a submenu of the hosted remotes when there are several. */
function RemoteAction({ label, list, current, disabled, onPick }: {
  label: string; list: HostedRemote[]; current: HostedRemote | null; disabled?: boolean; onPick: (remote: string) => void
}) {
  const { t } = useTranslation()
  if (list.length <= 1 || !current) {
    return <MenuItem disabled={disabled || !current} title={current ? undefined : t('hosting.menu.noHost')} onClick={() => current && onPick(current.remote)}>{label}</MenuItem>
  }
  return (
    <Menu>
      <MenuTrigger disableButtonEnhancement><MenuItem disabled={disabled}>{label}</MenuItem></MenuTrigger>
      <MenuPopover>
        <MenuList>
          {list.map(h => <MenuItem key={h.remote} onClick={() => onPick(h.remote)}>{remoteTitle(h)}</MenuItem>)}
        </MenuList>
      </MenuPopover>
    </Menu>
  )
}

/** Toolbar "Hosting" menu: open the repository, its pull requests or a new pull request in the browser; Hosting settings. */
export function HostingMenu() {
  const { t } = useTranslation()
  const { status, notify } = useRepo()
  const { list, current } = useHostedRemotes()
  const open = (remote: string, target: WebTarget) => { void openInBrowser(remote, target, notify) }
  const head = status && !status.detached ? status.branch : ''
  const [dialog, setDialog] = useState<'' | 'prs' | 'create' | 'fork' | 'upstream'>('')
  const apiRemote = list.some(h => h.repo.kind === 'github' && h.api)
  return (
    <>
    <Menu>
      <MenuTrigger disableButtonEnhancement>
        <Tooltip content={t('hosting.menu.hosting')} relationship="label">
          <Button appearance="subtle" icon={<CloudRegular />} aria-label={t('hosting.menu.hosting')} />
        </Tooltip>
      </MenuTrigger>
      <MenuPopover>
        <MenuList>
          <RemoteAction label={t('hosting.menu.openRepo')} list={list} current={current}
                        onPick={r => open(r, { kind: 'repo', ref: '', path: '', line: 0, base: '' })} />
          <RemoteAction label={t('hosting.menu.openPulls')} list={list} current={current}
                        onPick={r => open(r, { kind: 'pulls', ref: '', path: '', line: 0, base: '' })} />
          <RemoteAction label={t('hosting.menu.createInBrowser')} list={list} current={current} disabled={!head}
                        onPick={r => open(r, { kind: 'newPullRequest', ref: head, path: '', line: 0, base: '' })} />
          {apiRemote && <>
            <MenuDivider />
            <MenuItem onClick={() => setDialog('prs')}>{t('hosting.menu.pulls')}</MenuItem>
            <MenuItem onClick={() => setDialog('create')}>{t('hosting.menu.create')}</MenuItem>
            <MenuItem onClick={() => setDialog('fork')}>{t('hosting.menu.fork')}</MenuItem>
            <MenuItem onClick={() => setDialog('upstream')}>{t('hosting.menu.upstream')}</MenuItem>
          </>}
          <MenuDivider />
          <MenuItem onClick={() => openSettingsPage('hosting')}>{t('hosting.menu.settings')}</MenuItem>
        </MenuList>
      </MenuPopover>
    </Menu>
    {dialog === 'prs' && <PullRequestsDialog onClose={() => setDialog('')} />}
    {dialog === 'create' && <CreatePullRequestDialog onClose={() => setDialog('')} />}
    {dialog === 'fork' && <ForkDialog onClose={() => setDialog('')} />}
    {dialog === 'upstream' && <AddUpstreamDialog onClose={() => setDialog('')} />}
    </>
  )
}
