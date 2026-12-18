import { clearRepoSettings, REPO_KEYS, setGlobalSettings, setRepoSettings, useSettingsLayers, type Settings } from '../../state/settings'

export type Scope = 'global' | 'repo'

/**
 * One setting bound to the scope chosen in the Settings dialog.
 * Repository scope edits the override for REPO_KEYS (value falls back to the global one); other keys are disabled.
 */
export function useSettingField<K extends keyof Settings>(key: K, scope: Scope): {
  value: Settings[K]; set: (v: Settings[K]) => void; overridden: boolean; reset: () => void; disabled: boolean
} {
  const { global, repo, root } = useSettingsLayers()
  if (scope === 'repo' && root) {
    if (!REPO_KEYS.includes(key)) {
      return { value: global[key], set: () => {}, overridden: false, reset: () => {}, disabled: true }
    }
    const overridden = repo[key] !== undefined
    return {
      value: (overridden ? repo[key] : global[key]) as Settings[K],
      set: v => setRepoSettings({ [key]: v } as Partial<Settings>),
      overridden,
      reset: () => clearRepoSettings([key]),
      disabled: false,
    }
  }
  return {
    value: global[key], set: v => setGlobalSettings({ [key]: v } as Partial<Settings>),
    overridden: false, reset: () => {}, disabled: false,
  }
}
