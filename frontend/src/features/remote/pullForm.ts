import type { PullOptions } from '../../api/types'

export type PullMode = PullOptions['mode']
export interface PullForm {
  source: 'remote' | 'url'
  remote: string
  url: string
  branch: string
  mode: PullMode
  autostash: boolean
  prune: boolean
}

export const DEFAULT_PULL_FORM: PullForm = { source: 'remote', remote: '', url: '', branch: '', mode: '', autostash: false, prune: false }

/** Remote and URL are mutually exclusive: the unused one is sent empty. */
export function pullOptions(f: PullForm): PullOptions {
  return {
    remote: f.source === 'remote' ? f.remote.trim() : '',
    url: f.source === 'url' ? f.url.trim() : '',
    branch: f.branch.trim(), mode: f.mode, autostash: f.autostash, prune: f.prune,
  }
}

export function pullFormError(f: PullForm): string | null {
  return f.source === 'url' && !f.url.trim() ? 'Enter the URL to pull from' : null
}

export function pullTitle(mode: PullMode): string {
  return mode === 'fetch' ? 'Fetch' : 'Pull'
}
