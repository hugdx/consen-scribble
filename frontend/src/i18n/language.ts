/** The Settings value: a fixed language, or 'system' (follow the operating system). */
export type LanguageSetting = 'system' | 'en' | 'vi'
/** A language the app has a catalogue for. */
export type AppLanguage = 'en' | 'vi'
export const LANGUAGES: readonly AppLanguage[] = ['en', 'vi']

function isAppLanguage(s: string): s is AppLanguage {
  return (LANGUAGES as readonly string[]).includes(s)
}

/**
 * The language to show. An explicit setting wins; 'system' takes the first entry of `preferred`
 * (navigator.languages) whose primary subtag is a supported language, else English.
 */
export function resolveLanguage(setting: LanguageSetting, preferred: readonly string[]): AppLanguage {
  if (setting !== 'system') return setting
  for (const tag of preferred) {
    const primary = tag.split(/[-_]/)[0].toLowerCase()
    if (isAppLanguage(primary)) return primary
  }
  return 'en'
}
