import type { SetupIssue } from '../../api/types'

export interface BannerView { intent: 'error' | 'warning'; issues: SetupIssue[]; canFix: boolean }

/** What the setup banner shows: issues above `info` that were not dismissed; null when there are none. */
export function bannerView(issues: SetupIssue[], dismissed: ReadonlySet<string>): BannerView | null {
  const shown = issues.filter(i => i.severity !== 'info' && !dismissed.has(i.id))
  if (shown.length === 0) return null
  return {
    intent: shown.some(i => i.severity === 'error') ? 'error' : 'warning',
    issues: shown,
    canFix: shown.some(i => i.fix === 'gitconfig'),
  }
}
