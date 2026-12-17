import { Button, MessageBar, MessageBarActions, MessageBarBody } from '@fluentui/react-components'
import { DismissRegular } from '@fluentui/react-icons'
import type { SetupIssue } from '../../api/types'
import { bannerView } from './setupBanner'

/** The git setup problems found at startup (errors and warnings); Fix… opens Settings › Git config. */
export function SetupBanner({ issues, dismissed, onDismiss, onFix }: {
  issues: SetupIssue[]; dismissed: ReadonlySet<string>; onDismiss: (ids: string[]) => void; onFix: () => void
}) {
  const view = bannerView(issues, dismissed)
  if (!view) return null
  return (
    <MessageBar intent={view.intent} layout="multiline" className="setup-banner">
      <MessageBarBody>
        {view.issues.map(i => (
          <div key={i.id}>{i.message}{i.fix === 'install-git' ? ' Download it from https://git-scm.com.' : ''}</div>
        ))}
      </MessageBarBody>
      <MessageBarActions containerAction={<Button appearance="transparent" size="small" icon={<DismissRegular />} title="Dismiss" onClick={() => onDismiss(view.issues.map(i => i.id))} />}>
        {view.canFix && <Button size="small" onClick={onFix}>Fix…</Button>}
      </MessageBarActions>
    </MessageBar>
  )
}
