import { useTranslation } from 'react-i18next'
import { Button, MessageBar, MessageBarActions, MessageBarBody } from '@fluentui/react-components'
import { DismissRegular } from '@fluentui/react-icons'
import type { SetupIssue } from '../../api/types'
import { bannerView } from './setupBannerView'

/** The git setup problems found at startup (errors and warnings); Fix… opens Settings › Git config. */
export function SetupBanner({ issues, dismissed, onDismiss, onFix }: {
  issues: SetupIssue[]; dismissed: ReadonlySet<string>; onDismiss: (ids: string[]) => void; onFix: () => void
}) {
  const { t } = useTranslation()
  const view = bannerView(issues, dismissed)
  if (!view) return null
  return (
    <MessageBar intent={view.intent} layout="multiline" className="setup-banner">
      <MessageBarBody>
        {view.issues.map(i => (
          <div key={i.id}>{i.message}{i.fix === 'install-git' ? ' ' + t('settings.setup.download') : ''}</div>
        ))}
      </MessageBarBody>
      <MessageBarActions containerAction={<Button appearance="transparent" size="small" icon={<DismissRegular />} title={t('settings.dismiss')} onClick={() => onDismiss(view.issues.map(i => i.id))} />}>
        {view.canFix && <Button size="small" onClick={onFix}>{t('settings.setup.fix')}</Button>}
      </MessageBarActions>
    </MessageBar>
  )
}
