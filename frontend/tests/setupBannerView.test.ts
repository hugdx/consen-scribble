import { describe, expect, it } from 'vitest'
import { bannerView } from '../src/features/settings/setupBannerView'
import type { SetupIssue } from '../src/api/types'

const issue = (id: string, severity: SetupIssue['severity'], fix: SetupIssue['fix'] = ''): SetupIssue => ({ id, severity, message: id, fix })

describe('bannerView', () => {
  it('shows nothing without issues, or only info', () => {
    expect(bannerView([], new Set())).toBeNull()
    expect(bannerView([issue('merge-tool', 'info', 'gitconfig')], new Set())).toBeNull()
  })
  it('warnings give a warning banner with a fix', () => {
    const v = bannerView([issue('user-name', 'warning', 'gitconfig'), issue('merge-tool', 'info', 'gitconfig')], new Set())
    expect(v?.intent).toBe('warning')
    expect(v?.issues.map(i => i.id)).toEqual(['user-name'])
    expect(v?.canFix).toBe(true)
  })
  it('an error makes it an error banner', () => {
    expect(bannerView([issue('user-name', 'warning', 'gitconfig'), issue('git-old', 'error', 'install-git')], new Set())?.intent).toBe('error')
  })
  it('offers no fix for install-git or config-error', () => {
    expect(bannerView([issue('git-missing', 'error', 'install-git')], new Set())?.canFix).toBe(false)
    expect(bannerView([issue('config-error', 'error', '')], new Set())?.canFix).toBe(false)
  })
  it('hides dismissed issues but shows new ones', () => {
    const list = [issue('user-name', 'warning', 'gitconfig'), issue('user-email', 'warning', 'gitconfig')]
    expect(bannerView(list, new Set(['user-name', 'user-email']))).toBeNull()
    expect(bannerView(list, new Set(['user-name']))?.issues.map(i => i.id)).toEqual(['user-email'])
  })
})
