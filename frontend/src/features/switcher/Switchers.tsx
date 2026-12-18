import { useTranslation } from 'react-i18next'
import { Button, Caption1 } from '@fluentui/react-components'
import {
  BranchRegular, CheckmarkRegular, ChevronDownRegular, CopyRegular, DismissRegular, FolderOpenRegular, FolderRegular, WarningRegular,
} from '@fluentui/react-icons'
import { api, errorMessage } from '../../api'
import { i18n } from '../../i18n'
import { QuickPicker } from '../../components/QuickPicker'
import { useRepo } from '../../state/repo'
import type { OpenMode } from '../tabs/tabsModel'
import { useCheckout } from '../branches/checkoutStore'
import './switcher.css'

/** Shows the folder chooser and opens the chosen repository. */
export async function pickAndOpenRepo(openRepo: (p: string, mode?: OpenMode) => Promise<void>, mode: OpenMode = 'current') {
  const dir = await api.pickDirectory(i18n.t('app.pickRepository')).catch(() => '')
  if (dir) await openRepo(dir, mode)
}

/** Toolbar dropdown: switch to a recent repository (with its branch), open or close one. */
export function RepoSwitcher() {
  const { t } = useTranslation()
  const { root, openRepo, closeRepo } = useRepo()
  const name = root.split(/[\\/]/).pop()
  return (
    <QuickPicker
      placeholder={t('switcher.searchRepos')} numbered emptyText={t('switcher.noRecent')}
      trigger={
        <Button appearance="subtle" className="switcher-btn switcher-repo" icon={<FolderRegular />} title={root}>
          <span className="switcher-label">{name}</span><ChevronDownRegular className="switcher-chevron" />
        </Button>
      }
      load={async () => (await api.recentRepositoryInfos()).map(r => ({
        key: r.path, primary: r.path, current: r.path === root, disabled: r.missing,
        secondary: r.missing ? t('switcher.missing') : r.branch,
        icon: r.missing ? <WarningRegular /> : r.path === root ? <CheckmarkRegular /> : undefined,
      }))}
      onPick={it => { if (it.key !== root) void openRepo(it.key) }}
      actions={[
        { key: 'open', label: t('switcher.open'), icon: <FolderOpenRegular />, shortcut: 'Ctrl+O', onClick: () => void pickAndOpenRepo(openRepo) },
        { key: 'openNew', label: t('switcher.openInNewTab'), icon: <FolderOpenRegular />, onClick: () => void pickAndOpenRepo(openRepo, 'new') },
        { key: 'close', label: t('switcher.close'), icon: <DismissRegular />, shortcut: 'Ctrl+W', onClick: () => void closeRepo() },
      ]}
    />
  )
}

/** Toolbar dropdown: check out another local branch. */
export function BranchSwitcher() {
  const { t } = useTranslation()
  const { status, notify } = useRepo()
  const checkout = useCheckout()
  if (!status) return null
  const label = status.detached ? t('switcher.detachedAt', { hash: status.headHash.slice(0, 7) }) : status.branch
  return (
    <QuickPicker
      placeholder={t('switcher.searchBranches')} emptyText={t('switcher.noBranches')} width={420} command="checkoutBranch"
      trigger={
        <Button appearance="subtle" className="switcher-btn switcher-branch" icon={<BranchRegular />} title={t('switcher.switchBranch')}>
          <span className="switcher-label">{label}</span>
          {status.upstreamGone
            ? <Caption1 className="muted">{t('switcher.upstreamGone')}</Caption1>
            : (status.ahead > 0 || status.behind > 0) && <Caption1 className="muted">↑{status.ahead} ↓{status.behind}</Caption1>}
          <ChevronDownRegular className="switcher-chevron" />
        </Button>
      }
      load={async () => {
        try {
          const bs = (await api.listBranches()).filter(b => !b.isRemote)
          return bs.map(b => ({
            key: b.name, primary: b.name, current: b.isCurrent,
            secondary: b.ahead || b.behind ? `↑${b.ahead} ↓${b.behind}` : b.upstream,
            icon: b.isCurrent ? <CheckmarkRegular /> : <BranchRegular />,
          }))
        } catch (e) { notify(errorMessage(e), 'error'); return [] }
      }}
      onPick={it => { if (!it.current) checkout(it.key) }}
      actions={status.detached ? [] : [{
        key: 'copy', label: t('switcher.copyBranchName'), icon: <CopyRegular />,
        onClick: () => { navigator.clipboard?.writeText(status.branch).then(() => notify(t('switcher.copied', { name: status.branch })), () => notify(t('switcher.copyFailed'), 'error')) },
      }]}
    />
  )
}
